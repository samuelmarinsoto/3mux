package main

import (
	"fmt"

	"github.com/aaronjanse/3mux/ecma48"
	"github.com/aaronjanse/3mux/wm"
)

var mouseDownX, mouseDownY int
var mouseDownOnStatus bool
var mouseDownOnDivider bool
var mouseDraggingPane bool

// seiveMouseEvents processes mouse events and returns true if the data should *not* be passed downstream
func seiveMouseEvents(u *wm.Universe, human string, obj ecma48.Output) bool {
	switch ev := obj.Parsed.(type) {
	case ecma48.MouseDown:
		mouseDownX = ev.X
		mouseDownY = ev.Y
		mouseDownOnStatus = false
		mouseDownOnDivider = false
		mouseDraggingPane = false
		if u.SelectWorkspaceAtCoords(ev.X, ev.Y) {
			mouseDownOnStatus = true
			return true
		}
		if u.OnDivider(ev.X, ev.Y) {
			mouseDownOnDivider = true
			return true
		}
		if ev.Alt && (ev.Button == 0 || ev.Button == 2) {
			if u.BeginPaneDrag(ev.X, ev.Y, ev.Button == 0) {
				mouseDraggingPane = true
				return true
			}
		}
		u.SelectAtCoords(ev.X, ev.Y)
		u.ForwardMouse(ev.X, ev.Y, ev)
	case ecma48.MouseUp:
		if mouseDraggingPane {
			u.EndPaneDrag(ev.X, ev.Y)
			mouseDraggingPane = false
		} else if mouseDownOnStatus {
			mouseDownOnStatus = false
		} else if mouseDownOnDivider {
			u.DragBorder(mouseDownX, mouseDownY, ev.X, ev.Y)
			mouseDownOnDivider = false
		} else {
			u.ForwardMouse(ev.X, ev.Y, ev)
		}
	case ecma48.MouseDrag:
		if mouseDraggingPane {
			u.UpdatePaneDrag(ev.X, ev.Y)
		} else if !mouseDownOnStatus && !mouseDownOnDivider {
			u.ForwardMouse(ev.X, ev.Y, ev)
		}
	case ecma48.ScrollUp:
		if !u.ForwardMouse(ev.X, ev.Y, ev) {
			u.ScrollUp()
		}
	case ecma48.ScrollDown:
		if !u.ForwardMouse(ev.X, ev.Y, ev) {
			u.ScrollDown()
		}
	default:
		return false
	}

	return true
}

func humanify(obj ecma48.Output) string {
	humanCode := ""
	switch x := obj.Parsed.(type) {
	case ecma48.Char:
		humanCode = string(x.Rune)
	case ecma48.CtrlChar:
		humanCode = fmt.Sprintf("Ctrl+%s", humanifyRune(x.Char))
	case ecma48.AltChar:
		humanCode = fmt.Sprintf("Alt+%s", humanifyRune(x.Char))
	case ecma48.AltShiftChar:
		humanCode = fmt.Sprintf("Alt+Shift+%s", humanifyRune(x.Char))
	case ecma48.Tab:
		humanCode = "Tab"
	case ecma48.CursorMovement:
		if x.Ctrl {
			humanCode += "Ctrl+"
		}
		if x.Alt {
			humanCode += "Alt+"
		}
		if x.Shift {
			humanCode += "Shift+"
		}
		switch x.Direction {
		case ecma48.Up:
			humanCode += "Up"
		case ecma48.Down:
			humanCode += "Down"
		case ecma48.Left:
			humanCode += "Left"
		case ecma48.Right:
			humanCode += "Right"
		}
	}
	return humanCode
}

func humanifyRune(r rune) string {
	switch r {
	case '\n', '\r':
		return "Enter"
	default:
		return string(r)
	}
}
