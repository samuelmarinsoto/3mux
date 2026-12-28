package vterm

import (
	"time"
)

/*
https://github.com/tmux/tmux/issues/849#issuecomment-291828893

When we are lagging far behind, we should periodically refresh over a greater period of time than usual.

Otherwise, we should refresh as often as reasonably possible.
*/

func (v *VTerm) useSlowRefresh() {
	if v.usingSlowRefresh {
		return
	}

	v.usingSlowRefresh = true

	go func() {
		ticker := time.NewTicker(time.Millisecond * 250)
		defer ticker.Stop()

		for range ticker.C {
			if !v.usingSlowRefresh {
				return
			}
			if v.IsPaused {
				continue
			}

			v.forceRedrawWindow()
			v.forceRefreshCursor()
		}
	}()
}

func (v *VTerm) useFastRefresh() {
	if !v.usingSlowRefresh {
		return
	}
	v.usingSlowRefresh = false
	v.forceRedrawWindow()
	v.forceRefreshCursor()
}
