package vterm

import (
	"log"

	"github.com/aaronjanse/3mux/ecma48"
)

func (v *VTerm) handleEraseInDisplay(directive int) {
	switch directive {
	case 0: // clear from Cursor to end of screen
		if v.Cursor.Y >= 0 && v.Cursor.Y < v.h {
			for i := v.Cursor.X; i < v.w; i++ {
				v.setChar(i, v.Cursor.Y, ' ')
			}
			for j := v.Cursor.Y + 1; j < v.h; j++ {
				for i := 0; i < v.w; i++ {
					v.setChar(i, j, ' ')
				}
			}
		}
	case 1: // clear from Cursor to beginning of screen
		if v.Cursor.Y >= 0 && v.Cursor.Y < v.h {
			for i := 0; i <= v.Cursor.X && i < v.w; i++ {
				v.setChar(i, v.Cursor.Y, ' ')
			}
			for j := 0; j < v.Cursor.Y; j++ {
				for i := 0; i < v.w; i++ {
					v.setChar(i, j, ' ')
				}
			}
		}
	case 2: // clear entire screen (and move Cursor to top left?)
		for j := 0; j < v.h; j++ {
			for i := 0; i < v.w; i++ {
				v.setChar(i, j, ' ')
			}
		}
		v.setCursorPos(0, 0)
	case 3: // clear entire screen and delete all lines saved in scrollback buffer
		v.Scrollback = [][]ecma48.StyledChar{}
		for j := 0; j < v.h; j++ {
			for i := 0; i < v.w; i++ {
				v.setChar(i, j, ' ')
			}
		}
		v.setCursorPos(0, 0)
	default:
		log.Printf("Unrecognized erase in display directive: %d", directive)
	}
	v.RedrawWindow()
}

func (v *VTerm) handleEraseInLine(directive int) {
	if v.Cursor.Y < 0 || v.Cursor.Y >= v.h {
		return
	}
	min, max := 0, 0
	switch directive {
	case 0: // clear from Cursor to end of line
		min = v.Cursor.X
		max = v.w
	case 1: // clear from Cursor to beginning of line
		min = 0
		max = v.Cursor.X + 1
	case 2: // clear entire line; Cursor position remains the same
		min = 0
		max = v.w
	default:
		log.Printf("Unrecognized erase in line directive: %d", directive)
		return
	}
	if min < 0 {
		min = 0
	}
	if max > v.w {
		max = v.w
	}
	for i := min; i < max; i++ {
		v.setChar(i, v.Cursor.Y, ' ')
	}
}
