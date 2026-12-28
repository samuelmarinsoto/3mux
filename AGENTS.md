# AGENTS.md

## Project

`3mux` is a terminal multiplexer (Go module `github.com/aaronjanse/3mux`) with i3-like tiling, search, scrollback, and mouse support. It is Unix/Linux/macOS only: it relies on ptys, Unix domain sockets, file-descriptor passing (`SCM_RIGHTS`), `stty`, raw terminal mode, and raw syscalls.

`main_test.go` covers session auto-naming, rename logic and config merging; `wm/workspace_test.go` covers workspace behavior, status bar layout and layouts; `wm/pane_drag_test.go` covers Alt+mouse pane move/resize; `vterm/mouse_test.go` covers mouse encoding. Validation is by building, running `go test ./...`, and running the fuzzers in `fuzz/`.

## Documentation Requirement

- Every new feature or user-visible behavior added to this fork MUST be documented in `features.md` under "Added in This Fork", in addition to updating `README.md`, `help.go`, and this file where relevant.

## Commands

```sh
go build ./...                     # builds root binary and fuzz/main.go
go build -o 3mux .                 # build the 3mux binary
go vet ./...                       # clean
go test ./...                      # unit tests (root CLI + wm status bar/workspace tests)
gofmt -l .                         # formatting check
cd fuzz && go run . wm             # or: go run *.go wm
cd fuzz && go run . vterm
cd fuzz && go run . ecma48
```

- The fuzzers are infinite loops; stop with Ctrl-C. On shutdown they print operation counts. On panic they print the sequence of WM states and operation names leading up to the failure. `wm` runs operations concurrently (4 goroutines per iteration) to stress locking.
- Release builds set `CGO_ENABLED=1` (`.github/workflows/release.yml`).
- `flake.nix` builds with `buildGoModule` and excludes the `fuzz` package.
- Running the binary requires a real TTY (`3mux` with no args creates and attaches a new auto-numbered session; `3mux new [name]` creates a named or auto-named session).

## Architecture and Data Flow

### Session / process model (`main.go`, `serve.go`, `attach.go`)

- The CLI executable is both client and server:
  - `3mux new <name>` initializes metadata and re-execs itself daemonized as `new-server-internal-only <name>` (via `sevlyar/go-daemon`), then falls through to `attach`.
  - `attach` waits up to 0.5s for the server's `fd.sock`, puts the terminal in raw mode, enables alternate screen/mouse modes, connects to `fd.sock`, and sends its stdin/stdout file descriptors using `syscall.UnixRights`/`Sendmsg`. The server then owns the PTYs and hosts the rendering loop.
  - `detach` connects to `detach-server.sock`; the server drops the client (`renderer.UpdateOut(-1)`), kills the client connection via `kill-client.sock`, and keeps running.
  - `kill` connects to `kill-server.sock` and removes the session directory.
- Session metadata lives in `$TMPDIR/3mux/<uuid>/` (`/tmp/3mux` if `TMPDIR` is unset):
  - `name` file with session name; the directory name is a 16-char lowercase alphanumeric UUID.
  - Unix sockets: `fd.sock`, `resize.sock`, `detach-server.sock`, `kill-client.sock`, `kill-server.sock`, `rename.sock`.
  - `logs-server.txt` receives server logs.
- Bare `3mux` (outside a session) and `3mux new` without a name choose the lowest unused non-negative integer session name (`lowestFreeSessionName` in `main.go`) and create/attach; there is no interactive startup picker. `3mux rename <old> <new>` atomically rewrites the `name` file (via `name.tmp`) and dials `rename.sock` so the running server updates its status bar via `Universe.SetSessionName`.
- `resize.sock` accepts a 4-byte big-endian `(width, height)` payload.
- Nesting is refused when `THREEMUX` is set. Note: despite the README saying `THREEMUX=1`, panes are actually given `THREEMUX=<session-uuid>` (`pane/pane.go`); code only checks non-empty.

### Input path

1. Host stdin -> `ecma48.NewParser(true)` (keyboard mode) -> `chan ecma48.Output` in `serve()`.
2. `humanify()` (`input.go`) turns parsed events into key strings like `Alt+Shift+Left`, `Ctrl+B`, `Tab`.
3. `serve()` dispatches in order: hardcoded `Ctrl+Q` quits the server -> `seiveMouseEvents` -> `seiveConfigEvents` -> otherwise `u.HandleStdin` to the selected pane.
4. Selected `pane.Pane.HandleStdin` either feeds search mode or writes `vterm.ProcessStdin` bytes to the pane's PTY master.

Keybinding matching is string-based against lowercased names compiled from config (`compileBindings` lowercases key names in TOML; `seiveConfigEvents` lowercases `humanify` output).

### Child output / terminal emulation (`vterm/`, `pane/`)

- Each pane owns a PTY (`github.com/aaronjanse/pty`), a shell (`$SHELL`, falling back to `/etc/passwd` lookup), and a `vterm.VTerm`. Environment sets `TERM=xterm-256color` and `THREEMUX=<session-uuid>`.
- `Pane.SetRenderRect` lazily starts `vterm.ProcessStdout` on the first layout ("born" flag); it also resizes the PTY and VT screen on every layout change.
- `VTerm.ProcessStdout` consumes output from `ecma48.NewParser(false)`, updates `Screen`/`Scrollback`, and emits styled cells through `ecma48.Renderer.HandleCh`. It supports alternate screen, scrolling regions, scrollback offset (`ScrollbackPos`), and switches between fast refresh and a 250ms slow-refresh ticker when the parser lags behind the VT.
- `ProcessStdin` rewrites arrow-key `CursorMovement` events to `\x1bO[A-D` and passes all other raw bytes through.
- Search state lives on `Pane` (`pane/search.go`); while `searchMode` is true, `HandleStdin` is intercepted instead of being written to the PTY. The first normal input resets scrollback position.

### Window manager (`wm/`)

- Layouts (`wm/layout.go`): each `workspace` has a `Layout` (`LayoutI3` default, `LayoutDwindle`, `LayoutBSP`). `i3` uses the existing n-ary split insertion; `dwindle` binary-splits the focused pane along its longer side; `bsp` binary-splits alternating horizontal/vertical by tree depth. `cycle-layout` (`Alt+T`, tmux mode space) calls `Universe.CycleLayout`, which rebuilds the workspace tree from `collectPanes()` order while preserving focus. `[general] layout` sets the default for new workspaces via `Universe.SetDefaultLayout`; the active workspace layout indicator appears in the status bar right section (`[3]`, `[d]`, `[b]`).
- Mouse forwarding: host mouse events are parsed with buttons/modifiers in `ecma48/parser.go`; `VTerm` tracks DEC modes 9/1000/1002/1003/1006 and `vterm/mouse.go` encodes SGR/legacy sequences for pane-local coordinates. `input.go` still handles workspace tab clicks and divider drags (`Universe.OnDivider`/`SelectAtCoords`/`DragBorder`), but forwards non-divider clicks, drags, releases and wheel events through `Universe.ForwardMouse`/`Node.HandleMouse` when the target pane's app has mouse reporting enabled; otherwise wheel events scroll 3mux scrollback. `Alt`+left-drag starts `Universe.BeginPaneDrag`/`UpdatePaneDrag`/`EndPaneDrag` (`wm/pane-drag.go`) to move/swap panes on drop; `Alt`+right-drag uses the same methods in resize mode to adjust split fractions with clamping.
- Tree: `Universe` -> `workspaces []*workspace` -> `split` tree of `SizedNode{size float32, contents Node}`. Multiple numbered workspaces exist; `workspaces` is always kept sorted ascending by `workspace.number`, numbers are stable except when reordering swaps adjacent numbers, and new workspaces reuse the lowest free number. A split is either `verticallyStacked` or horizontal; its children's `size` fractions sum to 1.0, and dividers occupy one cell between children.
- Each workspace owns a `workspaceRenderer` gate (`wm/workspace.go`) wrapping the shared renderer; only the active workspace's gate forwards `HandleCh`/`SetCursor`/`HardRefresh`. Hidden workspaces keep processing output into their VT screens/scrollback. Switching workspaces deactivates the old gate, hard-refreshes and blanks the screen, activates the new gate, then relayouts/redraws the active workspace.
- Workspace actions live in `wm/workspace-ops.go` (create/select/cycle/reorder/kill), `wm/workspace-prompt.go` (kill confirmation and move-pane-to-workspace prompt state/key handling, routed in `serve.go` before mouse/config dispatch), `wm/pane-to-workspace.go` (move pane to new/existing workspace, promote panes; moving the last pane out respawns a fresh shell in the source workspace), and `wm/universe.go` (`RefreshWorkspaceTitles` + status-bar tab drawing/click hit regions). Pane titles/working directories come from `Node.Title()`/`Node.WorkingDir()` (implemented in `pane/` by querying the PTY foreground process group via platform helpers in `pane/proc_*.go`).
- `NewPaneFunc` takes `(renderer, startDir)`; new panes/workspaces inherit the focused pane's working directory when available. `Pane.SetRenderer` swaps the pane's rendering target safely via `pane/renderer.go` when moving panes between workspaces. Workspace titles refresh on pane output activity (`Universe.NotifyPaneActivity` via `VTerm.OnOutput`/`Pane.SetActivityHandler`) plus the 500ms fallback ticker, so new shell titles appear immediately; `Pane.Title` suppresses the transient pre-exec comm of the forked child.
- Status bar (bottom row when `enable-status-bar`) is tmux-style: plain left `[session] ` capped at 10 columns, middle workspace tabs (`N:title` / `N:title*`, asterisk only, no style highlight; same marker in the move-pane prompt) clipped to remaining width with `<`/`>` overflow markers keeping the active tab visible, and right-aligned `[layout] hostname HH:MM YYYY-MM-DD` capped at 40 columns, local time refreshed by `Universe.RefreshStatusClock` (1s ticker, redraws only when the minute changes). Layout indicators: `i3` → `[3]`, `dwindle` → `[d]`, `bsp` → `[b]`. Prompts replace the status row. Click hit regions (`statusTabs`) contain only visible workspace tabs; the session label and right info are not clickable. `Alt+W` promote removes the vacated source workspace; moving out the last pane respawns a shell. Pane exit closes its workspace (session exits when none remain).
- Interfaces are in `wm/tiling.go`: `Node` (pane-like leaf: render rect, pause, kill, selection, search, scroll, stdin) and `Container` (split-like operations: add/kill pane, fullscreen, mouse coords, drag border, move/resize/cycle selection, simplify, plus `Node`). `NewPaneFunc func(ecma48.Renderer, string) Node` is injected so the fuzzer can substitute `FakePane`.
- Container methods return `bubble bool` (and sometimes `superBubble`) to propagate unmatched selection/move/resize requests up the tree, mirroring i3-style directional behavior.
- `simplify()` (`wm/simplify.go`) flattens nested splits of the same orientation, removes empty splits, and renormalizes sizes. It is called after structural changes (add/kill/move pane). `AddPane` caps siblings per split at 8.
- Mutating operations take `u.wmOpMutex`; when adding new operations, follow that locking pattern and call `refreshRenderRect`/`updateSelection` as the existing operations do.
- Pane death is callback-driven: every node gets `SetDeathHandler`; `split.handleChildDeath` removes dead elements and either refreshes or, if empty/has error, propagates death to `Universe.handleChildDeath`, which invokes `onDeath` (in `serve.go` this feeds the `shutdown` channel and ends the process; panics include stack traces). Terminal children dying on normal exit are treated as nil errors, but an empty split still shuts down the server (`FIXME: only supports one workspace`).
- Fullscreen (`wm/fullscreen.go`) renders the selected pane at the full workspace rect and pauses all other panes via `SetPaused`; adding/moving panes while fullscreen returns an error.
- Coordinates are 0-based terminal cells. Mouse release drags resize split boundaries (`wm/mouse.go`); parser already converts SGR 1-based mouse coordinates to 0-based.
- The layout reserves 2 bottom rows for the status/help bar when enabled (`Universe.refreshRenderRect`).

### Rendering (`render/`, `ecma48/`)

- `render.Renderer` implements `ecma48.Renderer` and writes raw ANSI directly to the output fd supplied by the attached client (`OutFd == -1` means detached/no output).
- Two modes: a bounded channel queue of `PositionedChar` (capacity 4000) and frame-buffer mode switched in when the queue is ~2/3 full (`RenderViaQueue`). `render/cursor.go` computes minimal escape sequences (`deltaMarkup`) between successive cell cursors/styles.
- `ecma48` is the ANSI parser and shared type layer: `Parser` is a state machine with keyboard mode (splits ESC/Alt using buffered input) and output mode; `parsed.go` defines all parsed event types; `Style`/`Color`/`ColorMode` represent SGR attributes; wide characters are tracked with `IsWide`/`PrevWide` using `go-runewidth`.
- `VTerm` treats alternate-screen enter/exit (DEC 1049/1047/47) as full screen-buffer switches and repaints immediately; `handleEraseInDisplay`/`handleEraseInLine` clear using `v.w`/`v.h` bounds; slow-refresh mode always does a final full redraw when switching back to fast refresh; cursor positions are clamped to the pane bounds before reaching the renderer. The renderer skips `PrevWide` cells in queue mode so wide glyphs are not overwritten by a trailing space.
- `vterm/stdout.go` defines an unused legacy `Parser`/`State` type; the real parser is `ecma48.Parser`.

## Configuration

- TOML config is loaded from the XDG config dir (`3mux/config.toml` via `github.com/BurntSushi/xdg`), falling back to `~/.config/3mux/config.toml`; on first run `defaultConfig` in `config.go` is written there.
- Settings: `[general]` (`enable-help-bar`, `enable-status-bar`, `layout` with `i3`/`dwindle`/`bsp`), `[keys]` (`ACTION = ['KeyName', ...]`), and `[modes.NAME]` with `mode-start`, `mode-sticky`, and per-mode `ACTION = ['Key']` bindings.
- `loadOrGenerateConfig` merges missing actions from `defaultConfig` into user keys/modes (skipping keys already bound by the user, preserving explicit empty lists, and only merging into modes the user already defines), so newly added default bindings work in existing configs.
- Action names are validated against `wm.FuncNames` (`wm/tiling.go`). Adding a new keybinding action requires adding an entry to `wm.FuncNames`; an unknown action name in config panics in `compileBindings`. Changing the default bindings also means updating `defaultConfig` and `help.go`/README.
- Mode state is a package-level mutable `mode` variable in `config.go` with no locking; non-sticky modes exit after one key (or unrecognized key). Mode starter keys are matched only when `mode == ""`.
- Mouse handling and `Ctrl+Q` (server quit) are hardcoded and bypass config.

## Conventions and Gotchas

- Error handling is deliberately panic-heavy in rendering/VT paths; panics in pane goroutines are recovered, marked dead, and forwarded with `debug.Stack()`. Config says `FIXME: we should panic less often!`.
- `Universe` workspace actions guard against an empty `workspaces` slice (the fuzzer runs multiple actions concurrently and a pane kill can close the last workspace mid-iteration).
- The repository uses conventional-ish commit subjects with issue/PR references (e.g. `fix: ... (#131)`), plus occasional lowercase/imperative messages.
- `pane/` imports `wm` for layout types/interfaces while `wm` does not import `pane`; keep that dependency direction and wire real panes only through `NewPaneFunc` in `serve.go`.
- Session/PTY/renderer code is inherently stateful and terminal-oriented; prefer the `fuzz` harness (`wm`, `vterm`, `ecma48` modes) for automated signal when changing the parser, VT, or WM.
- `Serialize()` on WM nodes is used by the fuzzer for failure diagnostics; keep it in sync when adding node types/fields.
- High-level rendering mutations must go through `ecma48.Renderer.HandleCh`/`SetCursor`; bounds are checked in `render.Renderer.HandleCh`, but coordinates are absolute screen coordinates after pane offsets are added.
