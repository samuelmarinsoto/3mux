package vterm

import (
	"testing"

	"github.com/aaronjanse/3mux/ecma48"
)

func TestEncodeMouseSGR(t *testing.T) {
	v := &VTerm{}
	if got := v.EncodeMouse(0, 0, ecma48.MouseDown{}); got != nil {
		t.Fatalf("mouse reporting disabled should return nil, got %q", got)
	}
	v.mouseNormal = true
	v.mouseSGR = true

	if got := string(v.EncodeMouse(4, 2, ecma48.MouseDown{Button: 0})); got != "\x1b[<0;5;3M" {
		t.Fatalf("left down = %q", got)
	}
	if got := string(v.EncodeMouse(4, 2, ecma48.MouseUp{Button: 0})); got != "\x1b[<0;5;3m" {
		t.Fatalf("left up = %q", got)
	}
	if got := string(v.EncodeMouse(4, 2, ecma48.MouseDown{Button: 2, Shift: true})); got != "\x1b[<6;5;3M" {
		t.Fatalf("right shift down = %q", got)
	}
	if got := string(v.EncodeMouse(4, 2, ecma48.ScrollUp{})); got != "\x1b[<64;5;3M" {
		t.Fatalf("scroll up = %q", got)
	}
	if got := string(v.EncodeMouse(4, 2, ecma48.ScrollDown{})); got != "\x1b[<65;5;3M" {
		t.Fatalf("scroll down = %q", got)
	}
	if got := v.EncodeMouse(4, 2, ecma48.MouseDrag{Button: 0}); got != nil {
		t.Fatalf("drag without 1002/1003 should be ignored, got %q", got)
	}
	v.mouseButton = true
	if got := string(v.EncodeMouse(4, 2, ecma48.MouseDrag{Button: 0})); got != "\x1b[<32;5;3M" {
		t.Fatalf("drag = %q", got)
	}
}

func TestEncodeMouseLegacy(t *testing.T) {
	v := &VTerm{}
	v.mouseNormal = true
	got := v.EncodeMouse(2, 1, ecma48.MouseDown{Button: 0})
	want := []byte{0x1b, '[', 'M', 32, 35, 34}
	if string(got) != string(want) {
		t.Fatalf("legacy down = %v want %v", got, want)
	}
	got = v.EncodeMouse(2, 1, ecma48.MouseUp{Button: 0})
	want = []byte{0x1b, '[', 'M', 35, 35, 34}
	if string(got) != string(want) {
		t.Fatalf("legacy up = %v want %v", got, want)
	}
}
