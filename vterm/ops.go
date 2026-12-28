package vterm

import (
	"github.com/aaronjanse/3mux/ecma48"
)

func (v *VTerm) ScrollbackReset() {
	if v.ScrollbackPos != 0 {
		v.ScrollbackPos = 0
		v.RedrawWindow()
	}
}

// ScrollbackUp shifts the screen contents up, with scrollback
func (v *VTerm) ScrollbackUp() {
	if v.UsingAltScreen {
		return
	}

	if v.ScrollbackPos-5 >= 0 {
		v.ScrollbackPos -= 5
		v.RedrawWindow()
	}
}

// ScrollbackDown shifts the screen contents down, with scrollback
func (v *VTerm) ScrollbackDown() {
	if v.UsingAltScreen {
		return
	}

	if len(v.Scrollback) == 0 {
		return
	}

	if v.ScrollbackPos+5 < len(v.Scrollback) {
		v.ScrollbackPos += 5
		v.RedrawWindow()
	}
}

// RefreshCursor refreshes the ncurses cursor position
func (v *VTerm) RefreshCursor() {
	if !v.usingSlowRefresh {
		v.forceRefreshCursor()
	}
}

func (v *VTerm) forceRefreshCursor() {
	if v.IsPaused {
		return
	}
	x := v.Cursor.X
	y := v.Cursor.Y
	if x >= v.w {
		x = v.w - 1
	}
	if y >= v.h {
		y = v.h - 1
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	v.parentSetCursor(x, y)
}

// scrollUp shifts screen contents up and adds blank lines to the bottom of the screen.
// Lines pushed out of view are put in the scrollback.
func (v *VTerm) scrollUp(n int) {
	if !v.UsingAltScreen {
		var rows [][]ecma48.StyledChar
		if v.scrollingRegion.top+n >= v.scrollingRegion.bottom {
			rows = v.Screen[v.scrollingRegion.top:]
			blankLines := make([][]ecma48.StyledChar, v.scrollingRegion.top+n-v.scrollingRegion.bottom+1)
			rows = append(rows, blankLines...)
		} else {
			rows = v.Screen[v.scrollingRegion.top : v.scrollingRegion.top+n]
		}
		v.Scrollback = append(v.Scrollback, rows...)
	}

	if v.scrollingRegion.top+n >= v.scrollingRegion.bottom {
		n = v.scrollingRegion.bottom - v.scrollingRegion.top
	}

	newLines := make([][]ecma48.StyledChar, n)
	for i := range newLines {
		newLines[i] = make([]ecma48.StyledChar, v.w)
		for x := range newLines[i] {
			newLines[i][x].Style = v.Cursor.Style
		}
	}

	v.Screen = append(append(append(
		v.Screen[:v.scrollingRegion.top],
		v.Screen[v.scrollingRegion.top+n:v.scrollingRegion.bottom]...),
		newLines...),
		v.Screen[v.scrollingRegion.bottom:]...)

	if !v.usingSlowRefresh {
		v.RedrawWindow()
	}
}

// scrollDown shifts the screen content down and adds blank lines to the top.
// It does neither modifies nor reads scrollback
func (v *VTerm) scrollDown(n int) {
	newLines := make([][]ecma48.StyledChar, n)
	for i := range newLines {
		newLines[i] = make([]ecma48.StyledChar, v.w)
	}

	if n > v.scrollingRegion.bottom-v.scrollingRegion.top {
		n = v.scrollingRegion.bottom - v.scrollingRegion.top
	}

	v.Screen =
		append(v.Screen[:v.scrollingRegion.top],
			append(newLines,
				append(v.Screen[v.scrollingRegion.top:v.scrollingRegion.bottom-n],
					v.Screen[v.scrollingRegion.bottom:]...)...)...)

	if !v.usingSlowRefresh {
		v.RedrawWindow()
	}
}

func (v *VTerm) setCursorPos(x, y int) {
	// TODO: account for scrolling positon

	if x < 0 {
		v.Cursor.X = 0
	} else if x >= v.w {
		v.Cursor.X = v.w - 1
	} else {
		v.Cursor.X = x
	}

	if y <= v.h && y >= len(v.Screen) {
		for y := 0; y <= v.h; y++ {
			if y >= len(v.Screen) {
				v.Screen = append(v.Screen, make([]ecma48.StyledChar, v.w))
			}
		}
	}

	if y < 0 {
		v.Cursor.Y = 0
	} else if y >= v.h {
		v.Cursor.Y = v.h - 1
	} else {
		v.Cursor.Y = y
	}

	v.RefreshCursor()
}

func (v *VTerm) setCursorX(x int) {
	v.setCursorPos(x, v.Cursor.Y)
}

func (v *VTerm) setCursorY(y int) {
	v.setCursorPos(v.Cursor.X, y)
}

func (v *VTerm) shiftCursorX(diff int) {
	v.setCursorPos(v.Cursor.X+diff, v.Cursor.Y)
}

func (v *VTerm) shiftCursorY(diff int) {
	v.setCursorPos(v.Cursor.X, v.Cursor.Y+diff)
}

func (v *VTerm) setChar(x, y int, r rune) {
	if x < 0 || x >= v.w {
		return
	}
	if y < 0 || y >= v.h {
		return
	}
	for len(v.Screen) <= y {
		v.Screen = append(v.Screen, blankRow(v.w))
	}
	for len(v.Screen[y]) <= x {
		v.Screen[y] = append(v.Screen[y], ecma48.StyledChar{Rune: ' '})
	}
	v.Screen[y][x] = ecma48.StyledChar{Rune: r, Style: v.Cursor.Style}
	if !v.usingSlowRefresh {
		v.renderer.HandleCh(ecma48.PositionedChar{
			Cursor: ecma48.Cursor{X: x + v.x, Y: y + v.y, Style: v.Cursor.Style}, Rune: r,
		})
	}
}

// putChar renders as given character using the cursor stored in vterm
func (v *VTerm) putChar(ch rune, wide bool) {
	var rWidth int
	if wide {
		rWidth = 2
	} else {
		rWidth = 1
	}

	if v.Cursor.X >= v.w-rWidth+1 {
		v.setCursorX(0)
		if v.Cursor.Y < v.scrollingRegion.bottom-1 {
			v.shiftCursorY(1)
		} else {
			v.scrollUp(1)
		}
	}

	if v.Cursor.Y >= v.h || v.Cursor.Y < 0 || v.Cursor.X >= v.w || v.Cursor.X < 0 {
		return
	}

	char := ecma48.StyledChar{
		Rune:   ch,
		IsWide: rWidth > 1,
		Style:  v.Cursor.Style,
	}

	for len(v.Screen) <= v.Cursor.Y {
		v.Screen = append(v.Screen, blankRow(v.w))
	}
	for len(v.Screen[v.Cursor.Y]) <= v.Cursor.X+rWidth-1 {
		v.Screen[v.Cursor.Y] = append(v.Screen[v.Cursor.Y], ecma48.StyledChar{Rune: ' '})
	}

	v.Screen[v.Cursor.Y][v.Cursor.X] = char
	if rWidth > 1 { // WARN: assumes max width of two
		v.Screen[v.Cursor.Y][v.Cursor.X+1] = ecma48.StyledChar{PrevWide: true, Style: v.Cursor.Style}
	}

	positionedChar := ecma48.PositionedChar{
		Rune:   ch,
		IsWide: rWidth > 1,
		Cursor: v.Cursor,
	}

	positionedChar.Cursor.X += v.x
	positionedChar.Cursor.Y += v.y

	// TODO: print to the window based on scrolling position
	if !v.usingSlowRefresh {
		v.renderer.HandleCh(positionedChar)
	}

	if v.Cursor.X < v.w {
		v.Cursor.X += rWidth
	}

	v.RefreshCursor()
}

// RedrawWindow redraws the screen into ncurses from scratch.
// This should be reserved for operations not yet formalized into a generic, efficient function.
func (v *VTerm) RedrawWindow() {
	if !v.usingSlowRefresh {
		v.forceRedrawWindow()
	}
}

func (v *VTerm) forceRedrawWindow() {
	scrollPos := v.ScrollbackPos
	if v.UsingAltScreen {
		scrollPos = 0
	}
	if scrollPos < v.h {
		for y := 0; y < v.h-scrollPos; y++ {
			for x := 0; x < v.w; x++ {
				var line []ecma48.StyledChar
				if y < len(v.Screen) {
					line = v.Screen[y]
				} else {
					line = make([]ecma48.StyledChar, v.w)
					for x := range line {
						line[x].Style = v.Cursor.Style
					}
				}

				var ch ecma48.PositionedChar
				if x < len(line) {
					ch = ecma48.PositionedChar{
						Rune:     line[x].Rune,
						IsWide:   line[x].IsWide,
						PrevWide: line[x].PrevWide,
						Cursor: ecma48.Cursor{
							X: v.x + x, Y: v.y + y + scrollPos, Style: line[x].Style,
						},
					}
					v.renderer.HandleCh(ch)
				} else {
					ch = ecma48.PositionedChar{
						Rune: ' ',
						Cursor: ecma48.Cursor{
							X: v.x + x, Y: v.y + y + scrollPos, Style: ecma48.Style{},
						},
					}
					v.renderer.HandleCh(ch)
				}

			}
		}
	}

	if !v.usingSlowRefresh {
		v.RefreshCursor()
	}

	if !v.UsingAltScreen && scrollPos > 0 {
		numLinesVisible := scrollPos
		if scrollPos > v.h {
			numLinesVisible = v.h
		}
		for y := 0; y < numLinesVisible; y++ {
			for x := 0; x < v.w; x++ {
				idx := len(v.Scrollback) - scrollPos + y - 1

				if x < len(v.Scrollback[idx]) {
					ch := ecma48.PositionedChar{
						Rune:     v.Scrollback[idx][x].Rune,
						IsWide:   v.Scrollback[idx][x].IsWide,
						PrevWide: v.Scrollback[idx][x].PrevWide,
						Cursor: ecma48.Cursor{
							X: v.x + x, Y: v.y + y, Style: v.Scrollback[idx][x].Style,
						},
					}
					v.renderer.HandleCh(ch)
				} else {
					ch := ecma48.PositionedChar{
						Rune: ' ',
						Cursor: ecma48.Cursor{
							X: v.x + x, Y: v.y + y, Style: ecma48.Style{},
						},
					}
					v.renderer.HandleCh(ch)
				}
			}
		}
	}
}
