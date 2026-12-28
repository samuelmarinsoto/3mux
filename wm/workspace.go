package wm

import (
	"fmt"
	"strconv"
	"sync/atomic"

	"github.com/aaronjanse/3mux/ecma48"
)

// workspaceRenderer lets background workspaces keep processing output without
// drawing to the shared screen renderer.
type workspaceRenderer struct {
	parent ecma48.Renderer
	active atomic.Bool
}

func (r *workspaceRenderer) HandleCh(ch ecma48.PositionedChar) {
	if r.active.Load() && r.parent != nil {
		r.parent.HandleCh(ch)
	}
}

func (r *workspaceRenderer) SetCursor(x, y int) {
	if r.active.Load() && r.parent != nil {
		r.parent.SetCursor(x, y)
	}
}

func (r *workspaceRenderer) HardRefresh() {
	if r.active.Load() && r.parent != nil {
		r.parent.HardRefresh()
	}
}

// A workspace is a desktop
type workspace struct {
	number       int
	title        string
	layout       Layout
	contents     *split
	doFullscreen bool
	renderer     *workspaceRenderer

	Dead       bool
	newPane    NewPaneFunc
	renderRect Rect
	u          *Universe
}

func makeWorkspace(renderer ecma48.Renderer, u *Universe, number int, renderRect Rect, children []Node, startDir string, newPane NewPaneFunc) *workspace {
	gate := &workspaceRenderer{parent: renderer}
	w := &workspace{
		number:       number,
		layout:       u.defaultLayout,
		doFullscreen: false,
		newPane:      newPane,
		renderer:     gate,
		renderRect:   renderRect,
		u:            u,
	}
	w.contents = newSplit(gate, u, w, w.handleChildDeath, renderRect, false, 0, children, newPane, startDir)
	return w
}

func (s *workspace) serialize() string {
	return fmt.Sprintf("Workspace[%d:%s](%s)", s.number, s.layout.String(), s.contents.Serialize())
}

func (s *workspace) setRenderRect(x, y, w, h int) {
	s.renderRect = Rect{X: x, Y: y, W: w, H: h}
	if s.doFullscreen {
		s.getSelectedNode().SetRenderRect(true, x, y, w, h)
	} else {
		s.contents.SetRenderRect(s.doFullscreen, x, y, w, h)
	}
}

func (s *workspace) handleChildDeath(err error) {
	s.u.workspaceDied(s, err)
}

func (s *workspace) notifyDeath() {
	if s.doFullscreen && s.getSelectedNode().IsDead() {
		s.setFullscreen(false)
	}
}

func (s *workspace) label() string {
	if s.title == "" {
		return strconv.Itoa(s.number)
	}
	return fmt.Sprintf("%d:%s", s.number, s.title)
}

func (s *workspace) currentTitle() string {
	n := s.contents.getSelectedNode()
	if n == nil {
		return ""
	}
	return n.Title()
}
