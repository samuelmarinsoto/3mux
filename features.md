# 3mux Features

## Added in This Fork (on top of upstream `aaronjanse/3mux`)

### Workspaces (like tmux windows / sway workspaces)

- Top-level workspaces above the pane tree: each workspace is a full-screen tiling layout with its own pane tree, split sizes, focused pane, scrollback positions, fullscreen state, search state, layout mode, and number.
- Multiple workspaces per session, unlike upstream's single tiling area.
- Stable, sorted workspace numbering:
  - Numbers are positive integers displayed in ascending order.
  - New workspaces take the lowest unused positive number (reusing gaps left by closed workspaces).
  - Closing a workspace does not renumber the remaining workspaces.
  - Reordering swaps the numbers of adjacent workspaces so display order and number order stay aligned.
- Hidden workspaces keep running and buffering output; switching back restores the exact pane tree, sizes, selection, scrollback, fullscreen/zoom, and search state.
- Workspace renderer gating prevents background workspaces from drawing over the active one while letting their virtual terminals continue processing output.
- Workspace creation/management:
  - `new-workspace` (`Alt+Enter`): create a workspace with a fresh shell pane, inheriting the focused pane's working directory, and switch to it.
  - `next-workspace` / `prev-workspace` (`Alt+]` / `Alt+[`): cycle workspaces with wrap-around.
  - `select-workspace-1` … `select-workspace-9` (`Alt+1` … `Alt+9`): jump to the workspace with that exact number.
  - `move-workspace-left` / `move-workspace-right` (`Alt+{` / `Alt+}`): reorder the current workspace by swapping numbers with its neighbor.
  - `kill-workspace` (`Alt+Shift+W`): y/n confirmation prompt, then closes all panes in the workspace; closing the last workspace exits the session cleanly.
  - `move-pane-to-new-workspace` (`Alt+Shift+N`): detach the selected pane into a new single-pane workspace while keeping focus in the source workspace; if the source becomes empty it is kept and respawns a fresh shell.
  - `move-pane-to-workspace` (`Alt+Shift+M`): prompt listing other workspaces; navigate with `[`/`]` or Left/Right, jump with digits, confirm with Enter, cancel with Esc/Ctrl+C; selected candidate is marked with `*`. Focus stays in the source workspace and an emptied source respawns a shell.
  - `move-pane-to-workspace-1` … `move-pane-to-workspace-9`: direct actions exposed in `wm.FuncNames`, unbound by default.
  - `promote-panes` (`Alt+W`): converts every pane in the current workspace into its own workspace (preserving layout order), removes the vacated source workspace, and focuses the workspace containing the previously selected pane.
- Pane exit semantics: a pane exiting closes its workspace when it was the last pane; focus moves to the next workspace (else previous), and the session exits when no workspaces remain. Moving a pane out is distinct: it respawns a fresh shell in the source workspace.
- tmux-mode preset additions: `c` (new workspace), `n`/`p` (next/previous workspace), `&` (kill workspace with confirmation), `1`…`9` (select workspace), and `Space` (cycle layout).
- Workspace focus/selection, click-to-select workspace tabs, and pane moves between workspaces preserve pane state and safely rebind pane renderers to the destination workspace.

### Sessions and CLI

- Bare `3mux` (outside a session) now creates and attaches a new session named with the lowest unused non-negative integer string (`0`, `1`, `2`, …), like tmux's default new-session behavior; the upstream interactive startup picker was removed.
- `3mux new` without a name auto-names the session the same way; `3mux new <name>` still accepts an explicit name.
- Bare `3mux` inside a pane keeps the detach prompt (`You're in session ... Would you like to detach? [Y/n]`).
- New `3mux rename <old> <new>` command:
  - Validates that `<old>` exists, rejects empty names, and rejects names already used by another session (same-name is a no-op).
  - Updates the session `name` file atomically via `name.tmp` + rename.
  - Notifies the running session server over a new `rename.sock`, so attached status bars update immediately.
- Session name displayed in the status bar.
- Existing session commands remain: `3mux ls`/`3mux ps`, `3mux attach <name>`, `3mux detach`, `3mux kill <name>`.

### Status Bar

- Replaced the simple `3mux` status text with a tmux-style status bar:
  - Left: plain `[session] ` label, not clickable, capped at 10 columns and truncated with `...` when longer.
  - Middle: clickable workspace tabs in `N:title` / `N:title*` form (`*` marks the active workspace, no reverse/bold highlight), separated by spaces; clipped to the remaining width with `<`/`>` overflow markers while keeping the active workspace visible.
  - Right: right-aligned `[layout] hostname HH:MM YYYY-MM-DD` capped at 40 columns and truncated with `...` when longer; uses local time, `os.Hostname()`, and ISO date.
- Layout indicator single-character brackets to the left of the hostname: `[3]` for i3, `[d]` for dwindle, `[b]` for bsp.
- Fixed automatic clock refresh (1-second ticker; redraws only when the displayed `HH:MM` changes).
- Session name and layout changes redraw the status bar immediately; prompts/confirmations replace the status row as before.
- Only visible workspace tabs are clickable; clicking the session label, layout/host/clock section, or empty status areas is swallowed without changing focus.
- Status bar remains controlled by `[general] enable-status-bar`.

### Tiling Layouts

- Three selectable per-workspace layouts:
  - `i3`: existing 3mux behavior; panes append into the current split container as siblings, with explicit horizontal/vertical tmux splits still available.
  - `dwindle` (Hyprland-style spiral): every new pane binary-splits the focused pane in half along its longer side (ties split horizontally), placing the new pane on the right/bottom half.
  - `bsp` (bspwm-style binary space partition): every new pane binary-splits the focused pane, alternating split orientation by tree depth.
- Configuration default: `[general] layout = 'i3'` in `config.toml`; accepted values `i3`, `dwindle`, `bsp`; invalid values are rejected at config load.
- New workspaces inherit the configured default layout.
- Keybind: `cycle-layout` (`Alt+T` by default, also `Space` in `[modes.tmux]`) cycles i3 → dwindle → bsp → i3.
- Changing layout re-tiles existing panes into the new layout while preserving pane state, order, and the focused pane.
- Status bar layout indicator reflects the active workspace's layout.
- Help bar and help text updated with layout/workspace hints.

### Application Mouse Support

- Full SGR mouse parsing in `ecma48`: left/middle/right buttons, release events, drag/motion flag, wheel up/down, and Shift/Alt/Ctrl modifier bits.
- Multi-parameter DEC private mode parsing (e.g. `\x1b[?1006;1000h`), which previously failed to parse.
- VTerm tracks mouse-reporting DEC modes: `9`/`1000` (normal), `1002` (button-event), `1003` (any-event), and `1006` (SGR encoding), plus recognizes common non-mouse private modes without noisy logging.
- Mouse events are encoded in SGR or legacy X10 format with pane-local 1-based coordinates and forwarded to the application in the pane under the cursor when it has enabled mouse reporting.
- Clicking, dragging, releasing, and scrolling work inside mouse-aware programs such as nnn and micro.
- Window-manager style pane dragging (Hyprland/bspwm-like):
  - `Alt` + left-button drag moves the pane under the cursor; dropping it on another pane swaps their positions and focus follows the moved pane.
  - `Alt` + right-button drag resizes the focused pane continuously along the horizontal/vertical split axes (moving right/down grows the pane, left/up shrinks it), clamped to keep neighboring panes at least one cell; PTYs and workspaces relayout live during the drag.
  - Keyboard equivalents remain available: `Alt+Shift+Arrows` / `Alt+Shift+h/j/k/l` move panes, and `Alt+R` enters resize mode (`Arrows` or `h/j/k/l`).
- 3mux's own mouse behavior remains for non-mouse applications and chrome:
  - Clicking a pane selects it.
  - Dragging a pane divider resizes the split.
  - Mouse wheel scrolls pane scrollback when the app has not enabled mouse reporting.
  - Clicking status bar workspace tabs switches workspaces; prompts cancel on mouse events.
- Divider clicks and status bar clicks are detected separately so they are not forwarded as application clicks.

### Terminal Titles and Working Directory

- Auto-titles from the focused pane's foreground process name (tmux `automatic-rename` style), shown in workspace tabs (`N:title`), falling back to the workspace number when unavailable.
- Platform-specific process inspection:
  - Linux: PTY foreground process group via `TIOCGPGRP`, `/proc/<pid>/comm`, `/proc/<pid>/cwd`.
  - macOS: `TIOCGPGRP` plus `ps`/`lsof` process name and cwd helpers.
  - Other Unix: graceful empty fallbacks.
- Instant title updates driven by pane output activity (`VTerm.OnOutput` → throttled `Pane` activity callback → `Universe.ActivityChan()`), plus a 500ms fallback ticker and title refresh on workspace/focus changes.
- Suppression of the transient pre-exec process name (`3mux`) so the initial title doesn't flash the parent binary name.
- New panes and workspaces inherit the focused pane's current working directory (tmux-style), including split panes and shells respawned after moving the last pane out of a workspace.

### Rendering and Terminal Emulation Fixes

- Alternate screen (`DEC 1049/1047/47`) now saves and restores the screen and cursor, blanks on enter, resets scrolling regions, and forces a full repaint on enter/exit, fixing leftover artifacts after closing full-screen apps like nnn.
- VTerm cursor coordinates are clamped to pane bounds before reaching the renderer, preventing wrap-pending cursor drift and indentation artifacts in full-width TUIs.
- Erase-in-display and erase-in-line bounds/behavior fixed (including missing current-line clearing for ED directive 1); `setChar` bounds hardened.
- Screen reshape now resizes rows/columns correctly, preserves alternate-screen/backup buffers separately, and avoids corrupting scrollback during alt-screen resize.
- Slow-refresh mode now performs a final full redraw when returning to fast refresh and no longer exits on pause.
- Renderer skips `PrevWide` cells in queue mode so wide glyphs are not overwritten by trailing spaces.
- Added `HardRefresh` to the shared `ecma48.Renderer` interface and threaded it through workspace/renderer gates and fuzz/test renderers.
- Status bar moved to the visible bottom row (H-1) instead of the off-screen row, with prompt/confirm rendering on the same row.
- Cursor and terminal state are preserved/repainted across workspace switches and layout retilings.

### Configuration, Keybindings, and Developer Tooling

- Existing user configs are merged with newly added default bindings by action name (missing actions receive default keys unless that key is already bound by the user; explicit empty binding lists are respected; new modes are not added if the user did not define them), so features like `cycle-layout = ['Alt+T']` work after upgrading without regenerating `config.toml`.
- New config options/actions:
  - `[general] layout = 'i3'` (or `dwindle`/`bsp`).
  - Key actions added to `wm.FuncNames`: `new-workspace`, `kill-workspace`, `next-workspace`, `prev-workspace`, `select-workspace-1..9`, `move-workspace-left/right`, `move-pane-to-new-workspace`, `move-pane-to-workspace`, `move-pane-to-workspace-1..9`, `promote-panes`, `cycle-layout`.
  - Default keybindings added/reassigned: `Alt+Enter` (new workspace), `Alt+N` (new pane only), `Alt+[`/`Alt+]`, `Alt+1..9`, `Alt+Shift+N`, `Alt+Shift+M`, `Alt+W`, `Alt+Shift+W`, `Alt+{`/`Alt+}`, `Alt+T`; tmux mode `c`, `n`, `p`, `&`, `1..9`, `Space`.
- Updated generated default config, README, in-app help text, and help bar hints for workspaces, layouts, mouse forwarding, session auto-naming, rename, and the new status bar.
- Added `AGENTS.md` with architecture, commands, conventions, and gotchas.
- Added unit tests:
  - `main_test.go`: session auto-naming, rename validation/atomic update, default config parsing, invalid layout rejection, legacy-config default binding merging/conflict handling.
  - `wm/workspace_test.go`: workspace lifecycle/moves/prompts/promotion/death, status bar session/clock/caps/overflow markers/clicks, layout indicators/cycle/retiling, default layout insertion, layout parsing.
  - `wm/pane_drag_test.go`: Alt+mouse pane move/swap and horizontal/vertical resize behavior.
  - `vterm/mouse_test.go`: SGR and legacy mouse encoding with modifiers/drag/wheel modes.
- Fixed the two pre-existing `go vet` warnings so `go vet ./...` and `go test ./...` pass cleanly.
- Updated fuzz fakes for the new `Node` methods and actions.

## Upstream Features (original `aaronjanse/3mux` before this fork)

Upstream 3mux was a smaller i3-inspired terminal multiplexer. Compared with tmux, it covered sessions, panes, search/scrollback, mouse selection/resizing, configuration and terminal emulation, but did not have tmux-style windows/workspaces, in-client session switching, session rename, status bar metadata (session/hostname/clock), selectable layout algorithms, or app-level mouse-event forwarding.

### Sessions (tmux sessions, without in-client switching)

- Multiple named sessions, each backed by its own daemonized server process that survives detach/reattach.
- Session metadata and sockets under `$TMPDIR/3mux/<uuid>/` plus per-session `logs-server.txt`.
- CLI: `3mux ls`/`3mux ps`, `3mux new <name>`, `3mux attach <name>`, `3mux detach`, `3mux kill <name>`, and interactive session chooser/name prompt when running bare `3mux` (the fork replaced this with tmux-like auto-numbered new sessions).
- Bare `3mux` inside a session offered to detach; nesting was refused via the `THREEMUX` environment variable (set in child panes).
- `Ctrl+Q` ended the session server cleanly; client/server terminal handoff used Unix sockets and `SCM_RIGHTS` fd passing.

### Panes and Tiling (tmux panes, i3-style split tree)

- Terminal panes with real PTYs running `$SHELL` (falling back to `/etc/passwd` shell) with `TERM=xterm-256color`.
- Binary/n-ary nested split tree (`HSplit`/`VSplit`) with proportional sizes and one-cell dividers.
- Create panes (`Alt+N`/`Alt+Enter`), close pane (`Alt+Shift+Q`), and explicit horizontal/vertical splits via tmux/screen presets.
- Select adjacent panes (`Alt+arrows`, `Alt+h/j/k/l`) and cycle selection actions.
- Move panes (`Alt+Shift+arrows`, `Alt+Shift+h/j/k/l`) with i3-like bubble behavior, including swapping/flipping splits.
- Resize mode (`Alt+R`) using arrows or `h/j/k/l` to resize the selected pane; mouse divider drag also resized.
- Fullscreen/zoom toggle (`Alt+Shift+F`) for the selected pane, pausing other panes and redrawing appropriately.
- Keyboard and mouse pane selection, pane death handling/collapse of empty splits, and session exit when the last pane died.

### Search and Scrollback (tmux copy-mode search/search-in-scrollback analog)

- Per-pane scrollback buffer with mouse-wheel scrolling and keyboard scrollback position handling.
- Search mode (`Alt+/`) across scrollback and active screen, with query typing, backspace, match highlighting, and `n`/`N` next/previous navigation.

### Mouse Support (upstream subset)

- SGR mouse reporting enabled on the host terminal (`?1006h`, `?1002h`).
- Click a pane to select it.
- Drag pane borders to resize splits.
- Mouse wheel scrolls the active pane's scrollback.
- Mouse events were consumed by 3mux and not forwarded to applications inside panes.

### Terminal Emulation (ECMA-48/VT parser and VTerm)

- Built-in ECMA-48/VT escape parser and virtual terminal emulator between the PTY and renderer.
- Cursor movement and absolute positioning (CUP, VPA, CHA, CNL, CPL, cursor save/restore), erase operations (ED, EL, ECH), insert/delete characters and lines, scroll up/down, scrolling regions (DECSTBM), reverse index, tab handling, and carriage-return/backspace/newline handling.
- Alternate-screen buffer support (`DEC 1049/1047/47`), scrollback accumulation, and scrollback offset scrolling.
- SGR styles: bold, faint, italic, underline, reverse, conceal, crossed-out, and style reset.
- Color support: default, 3-bit normal/bright, 8-bit/256-color, and 24-bit truecolor foreground/background.
- Unicode/wide-character width handling via `go-runewidth`.
- Pause/resume support for fullscreen-hidden panes and slow/fast refresh modes under heavy output.

### Rendering (tmux-like terminal drawing loop)

- Custom ncurses-inspired renderer with two modes:
  - Low-latency queue mode for interactive input/output.
  - Frame-based mode for high-throughput output, switching automatically when the character queue backs up.
- Incremental delta rendering: only changed cells are written, minimizing cursor movement and style escape sequences.
- Hard refresh on resize/attach; terminal resize via `SIGWINCH` and a 4-byte Unix socket message; raw terminal mode, alternate screen, and cursor synchronization.
- Cursor/style state tracked per cell; cells include bold/color/wide metadata.

### Configuration, Modes, and Self-Documenting UI

- TOML configuration discovered via `XDG_CONFIG_HOME` (`3mux/config.toml`) with fallback to `~/.config/3mux/config.toml`; a default config is written on first run.
- `[general]` settings: `enable-help-bar`, `enable-status-bar`.
- `[keys]` action-to-keycode maps validated against `wm.FuncNames` (unknown actions panic); key names are case-insensitive.
- `[modes.NAME]` custom modal keymaps with `mode-start`, `mode-sticky`, and per-mode action bindings; includes built-in presets:
  - Resize mode (`Alt+R`, sticky).
  - tmux-style prefix mode (`Ctrl+B`): `"` split horizontally, `%` split vertically, `{`/`}` move pane left/right.
  - Screen-style preset documented/commented in default config (`Ctrl+A`: `|`, `S`, `Tab`).
- Optional help bar (toggle `Alt+\` or config) with width-adaptive two-line key hints.
- Simple status bar (a green row showing `3mux`).
- Built-in CLI usage/help text and error messages with bug-report URL for session failures.

### Build, Packaging, and Fuzzing

- Go module with Unix-specific implementation (ptys, raw syscalls, Unix sockets).
- Nix flake (`nix run github:aaronjanse/3mux`, `buildGoModule`, fuzz package excluded).
- Homebrew package instructions and Repology package-manager badge.
- GitHub release workflow building Linux binaries (`amd64`, `arm64`, `arm`) with `CGO_ENABLED=1`.
- Fuzz harness in `fuzz/` with `wm`, `vterm`, and `ecma48` modes that stress WM operations concurrently and print WM serialized state/operation history on panic.
- Existing unit-test-free testing strategy based on `go build`, `go vet`, and the fuzz harness.
