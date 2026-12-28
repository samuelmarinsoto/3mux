package main

import "fmt"

func showHelp() {
	fmt.Print(helpText)
}

const helpText = `3mux
The terminal multiplexer inspired by i3

USAGE:
    3mux                  Create a new auto-named session and attach
    3mux ls               List session names (has alias '3mux ps')
    3mux attach <name>    Attach to a session
    3mux detach           Detach from the current session
    3mux new [name]       Create a new session (auto-named if omitted)
    3mux rename <old> <new>  Rename a session
    3mux kill <name>      Kill a session

SHORTCUTS:
	Alt+Enter         Create new workspace
	Alt+N             Create new pane
	Alt+Shift+Q       Close pane
	Alt+Shift+W       Close workspace
	Alt+Shift+F       Make pane fullscreen
	Alt+R             Enter resize mode (arrows or hjkl)
	Alt+T             Cycle tiling layout (i3/dwindle/bsp)
	Alt+Shift+Arrow   Move pane
	Alt+Arrow         Move selection
	Alt+[ / Alt+]     Previous / next workspace
	Alt+1..9          Jump to workspace
	Alt+W             Promote all panes to workspaces
	Alt+Shift+N       Move pane to new workspace
	Alt+Shift+M       Move pane to existing workspace
	Alt+{ / Alt+}     Move workspace left / right
	Alt+/             Toggle search
`
