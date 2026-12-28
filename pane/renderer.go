package pane

import (
	"sync"

	"github.com/aaronjanse/3mux/ecma48"
)

// rendererSwap is a stable ecma48.Renderer handle whose target renderer can be
// changed safely when a pane moves between workspaces.
type rendererSwap struct {
	mu     sync.RWMutex
	target ecma48.Renderer
}

func (r *rendererSwap) HandleCh(ch ecma48.PositionedChar) {
	r.mu.RLock()
	t := r.target
	r.mu.RUnlock()
	if t != nil {
		t.HandleCh(ch)
	}
}

func (r *rendererSwap) SetCursor(x, y int) {
	r.mu.RLock()
	t := r.target
	r.mu.RUnlock()
	if t != nil {
		t.SetCursor(x, y)
	}
}

func (r *rendererSwap) HardRefresh() {
	r.mu.RLock()
	t := r.target
	r.mu.RUnlock()
	if t != nil {
		t.HardRefresh()
	}
}

func (r *rendererSwap) set(target ecma48.Renderer) {
	r.mu.Lock()
	r.target = target
	r.mu.Unlock()
}
