`3mux` is a terminal multiplexer with out-of-the-box support for search, mouse-controlled scrollback, and i3-like keybindings. Imagine `tmux` with a smaller learning curve and more user-friendly defaults.

[<img src="./demo.gif" width="800"/>](https://streamable.com/m2r57p)

<!--TODO: GIF!-->

### Features

* batteries included
* i3-like keybindings
* workspaces (like tmux windows / sway workspaces)
  * numbered, auto-titled tabs in the status bar
  * switch by key or click, move panes between workspaces
* tiling layouts: i3, dwindle and bsp (switch with <kbd>Alt+T</kbd>, indicator in status bar)
* mouse support inside panes for mouse-aware applications (nnn, micro, etc.)
* session management
  * tmux-style auto-numbered sessions
  * rename, list, attach, detach and kill from the CLI
* tmux-style status bar with session name, workspace tabs, hostname and clock/date
* search
* scrollback
* mouse support
  * drag to resize panes
  * click to select pane
  * scrollwheel

### Sessions

3mux supports multiple named sessions, each with its own workspaces and panes running in a background daemon:

| Command | Description
|--------:|:------------
|`3mux` | Create a new session (lowest available number: `0`, `1`, `2`, ...) and attach
|`3mux new [name]` | Create a new session with the given name, or auto-name it if omitted
|`3mux rename <old> <new>` | Rename a session (updates attached status bars live)
|`3mux ls` / `3mux ps` | List sessions
|`3mux attach <name>` | Attach to a session
|`3mux detach` | Detach from the current session
|`3mux kill <name>` | Kill a session

Running bare `3mux` from inside a 3mux pane asks whether to detach. The status bar shows `[session]` on the left, workspace tabs in the middle, and `hostname HH:MM YYYY-MM-DD` on the right (updating every minute).

### Key Bindings

| Key(s) | Description
|-------:|:------------
|<kbd>Alt+Enter</kbd> | Create a new workspace
|<kbd>Alt+N</kbd> | Create a new pane
|<kbd>Alt+Shift+Q</kbd> | Close the selected pane
|<kbd>Alt+Shift+W</kbd> | Close the current workspace (prompts y/n)
|<kbd>Alt+[</kbd> / <kbd>Alt+]</kbd> | Previous / next workspace
|<kbd>Alt+1</kbd>..<kbd>Alt+9</kbd> | Jump to workspace number
|<kbd>Alt+{</kbd> / <kbd>Alt+}</kbd> | Move workspace left / right in the tab list
|<kbd>Alt+W</kbd> | Promote every pane in the workspace to its own workspace
|<kbd>Alt+Shift+N</kbd> | Move selected pane to a new workspace
|<kbd>Alt+Shift+M</kbd> | Move selected pane to an existing workspace (pick with <kbd>[</kbd>/<kbd>]</kbd> or digits, Enter confirms, Esc cancels)
|<kbd>Alt+Shift+F</kbd> | Make the selected pane fullscreen. Useful for copying text
|<kbd>Alt+T</kbd> | Cycle workspace layout: i3 → dwindle → bsp (indicator `[3]`/`[d]`/`[b]` left of hostname)
|<kbd>Alt+&larr;/&darr;/&uarr;/&rarr;</kbd><br><kbd>Alt+h/j/k/l</kbd> | Select an adjacent pane
|<kbd>Alt+Shift+&larr;/&darr;/&uarr;/&rarr;</kbd><br><kbd>Alt+Shift+h/j/k/l</kbd> | Move the selected pane
|<kbd>Alt+R</kbd> | Enter resize mode. Resize selected pane with arrow keys or <kbd>h/j/k/l</kbd>. Exit using any other key(s)
|<kbd>Alt+/</kbd> | Enter search mode. Type query, navigate between results with arrow keys or <kbd>n/N</kbd>
|<kbd>Scroll</kbd> | Move through scrollback
|<kbd>Shift</kbd> | Many terminal emulators support selecting text while pressing this key


### Supported tmux Bindings

| Key(s) | Description
|-------:|:------------
|<kbd>Ctrl+b "</kbd> | Split horizontally
|<kbd>Ctrl+b %</kbd> | Split vertically
|<kbd>Ctrl+b {</kbd> | Move pane left
|<kbd>Ctrl+b }</kbd> | Move pane right
|<kbd>Ctrl+b c</kbd> | Create a new workspace
|<kbd>Ctrl+b n</kbd> / <kbd>Ctrl+b p</kbd> | Next / previous workspace
|<kbd>Ctrl+b &amp;</kbd> | Close the current workspace (prompts y/n)
|<kbd>Ctrl+b 1</kbd>..<kbd>Ctrl+b 9</kbd> | Jump to workspace number

### Supported screen Bindings

| Key(s) | Description
|-------:|:------------
|<kbd>Ctrl+a \|</kbd> | Split horizontally
|<kbd>Ctrl+a S</kbd> | Split vertically
|<kbd>Ctrl+a Tab</kbd> | Cycle forward through panes

### Installation Instructions

###### Using Homebrew

```
brew update
brew install 3mux
```

###### Using Nix flakes (requires Nix 2.4+)

```
nix run github:aaronjanse/3mux
```

###### Package manager

[![Packages for 3mux](https://repology.org/badge/vertical-allrepos/3mux.svg)](https://repology.org/project/3mux/versions)

###### Building from source
1. Install Golang
2. `go get github.com/aaronjanse/3mux`
3. Run `3mux` to launch the terminal multiplexer

To update `3mux`, run `go get -u github.com/aaronjanse/3mux`

#### Terminal.app
_**Warning: Arrow-key-controlled pane management is currently unsupported on Terminal.app. Please use the default vim-like keybindings instead.**_  
Preferences > Profiles > Keyboard > Use Option as Meta Key  

#### iTerm2
Preferences > Profiles > Keys > Option Key > Esc+

### Miscellaneous

3mux searches `XDG_CONFIG_HOME` to find its config. If it cannot, it writes a config to `~/.config/3mux/config.toml` upon the first run. Modifiers in shortcuts (e.g. `Alt`) are case-insensitive. Existing config files are not merged with new defaults, so add the new workspace bindings manually if you already have a `config.toml`. The default layout is set with `layout = 'i3'` under `[general]` (values: `i3`, `dwindle`, `bsp`); `cycle-layout` in `[keys]` or `[modes.tmux]` switches it. Mouse clicks and wheel events are forwarded to applications that enable mouse reporting (such as nnn and micro); otherwise they select panes, resize borders and scroll scrollback as before.

You can detect if you're running a script inside 3mux by checking if `THREEMUX` is equal to `1`.

### Contributing
All help is welcome! You can help the project by filing issues recording what works well, what doesn't work well, and/or a feature you want. Pull Requests would be very much appreciated.

### Related Projects
* [tmux-tilish](https://github.com/jabirali/tmux-tilish)
