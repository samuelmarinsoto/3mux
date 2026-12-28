package vterm

import (
	"fmt"

	"github.com/aaronjanse/3mux/ecma48"
)

func (v *VTerm) MouseReportingEnabled() bool {
	return v.mouseNormal || v.mouseButton || v.mouseAny
}

func mouseModBits(shift, alt, ctrl bool) int {
	bits := 0
	if shift {
		bits |= 4
	}
	if alt {
		bits |= 8
	}
	if ctrl {
		bits |= 16
	}
	return bits
}

func (v *VTerm) EncodeMouse(x, y int, event ecma48.Parsed) []byte {
	if !v.MouseReportingEnabled() {
		return nil
	}

	var pb int
	var release, motion bool
	switch e := event.(type) {
	case ecma48.MouseDown:
		pb = (e.Button & 3) | mouseModBits(e.Shift, e.Alt, e.Ctrl)
	case ecma48.MouseUp:
		pb = (e.Button & 3) | mouseModBits(e.Shift, e.Alt, e.Ctrl)
		release = true
	case ecma48.MouseDrag:
		if !v.mouseButton && !v.mouseAny {
			return nil
		}
		pb = (e.Button & 3) | mouseModBits(e.Shift, e.Alt, e.Ctrl)
		motion = true
	case ecma48.ScrollUp:
		pb = 64 | mouseModBits(e.Shift, e.Alt, e.Ctrl)
	case ecma48.ScrollDown:
		pb = 65 | mouseModBits(e.Shift, e.Alt, e.Ctrl)
	default:
		return nil
	}
	if motion {
		pb |= 32
	}

	px := x + 1
	py := y + 1
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}

	if v.mouseSGR {
		final := byte('M')
		if release {
			final = 'm'
		}
		return []byte(fmt.Sprintf("\x1b[<%d;%d;%d%c", pb, px, py, final))
	}

	if px > 223 || py > 223 {
		return nil
	}
	if release {
		pb = 3
	}
	return []byte{0x1b, '[', 'M', byte(32 + pb), byte(32 + px), byte(32 + py)}
}
