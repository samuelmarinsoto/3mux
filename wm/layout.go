package wm

import (
	"fmt"
	"strings"
)

type Layout int

const (
	LayoutI3 Layout = iota
	LayoutDwindle
	LayoutBSP
)

func (l Layout) String() string {
	switch l {
	case LayoutDwindle:
		return "dwindle"
	case LayoutBSP:
		return "bsp"
	default:
		return "i3"
	}
}

func ParseLayout(name string) (Layout, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "i3":
		return LayoutI3, nil
	case "dwindle":
		return LayoutDwindle, nil
	case "bsp":
		return LayoutBSP, nil
	default:
		return LayoutI3, fmt.Errorf("unknown layout %q (expected dwindle, i3, or bsp)", name)
	}
}

func (l Layout) Indicator() string {
	switch l {
	case LayoutDwindle:
		return "[d]"
	case LayoutBSP:
		return "[b]"
	default:
		return "[3]"
	}
}

func nextLayout(l Layout) Layout {
	switch l {
	case LayoutI3:
		return LayoutDwindle
	case LayoutDwindle:
		return LayoutBSP
	case LayoutBSP:
		return LayoutI3
	default:
		return LayoutI3
	}
}

func (u *Universe) CycleLayout() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if len(u.workspaces) == 0 {
		return
	}
	w := u.activeWorkspace()
	u.setWorkspaceLayoutLocked(w, nextLayout(w.layout))
	u.refreshTitlesLocked()
	u.refreshRenderRect()
	u.updateSelection()
}

func (u *Universe) setWorkspaceLayoutLocked(w *workspace, layout Layout) {
	if w.layout == layout {
		return
	}
	if w.doFullscreen {
		w.setFullscreen(false)
	}
	panes := w.contents.collectPanes()
	var selected Node
	if len(panes) > 1 {
		selected = w.contents.getSelectedNode()
	}
	w.layout = layout
	if len(panes) <= 1 {
		return
	}
	w.contents = buildLayoutTree(w, layout, panes, w.renderRect)
	setSelectionPath(w.contents, selected)
}

func buildLayoutTree(w *workspace, layout Layout, panes []Node, rect Rect) *split {
	switch layout {
	case LayoutDwindle:
		return buildDwindleTree(w, panes, rect)
	case LayoutBSP:
		return buildBSPTree(w, panes, rect, 0)
	default:
		return newSplit(w.renderer, w.u, w, w.handleChildDeath, rect, false, 0, panes, w.newPane, "")
	}
}

func halfRect(rect Rect, verticallyStacked bool, second bool) Rect {
	if verticallyStacked {
		h1 := rect.H / 2
		if h1 < 1 {
			h1 = 1
		}
		h2 := rect.H - h1
		if h2 < 1 {
			h2 = 1
		}
		if second {
			return Rect{X: rect.X, Y: rect.Y + h1, W: rect.W, H: h2}
		}
		return Rect{X: rect.X, Y: rect.Y, W: rect.W, H: h1}
	}
	w1 := rect.W / 2
	if w1 < 1 {
		w1 = 1
	}
	w2 := rect.W - w1
	if w2 < 1 {
		w2 = 1
	}
	if second {
		return Rect{X: rect.X + w1, Y: rect.Y, W: w2, H: rect.H}
	}
	return Rect{X: rect.X, Y: rect.Y, W: w1, H: rect.H}
}

func buildDwindleTree(w *workspace, panes []Node, rect Rect) *split {
	if len(panes) == 1 {
		return newSplit(w.renderer, w.u, w, w.handleChildDeath, rect, false, 0, panes, w.newPane, "")
	}
	vert := rect.H > rect.W
	var children []Node
	if len(panes) == 2 {
		children = panes
	} else {
		nested := buildDwindleTree(w, panes[1:], halfRect(rect, vert, true))
		children = []Node{panes[0], nested}
	}
	return newSplit(w.renderer, w.u, w, w.handleChildDeath, rect, vert, 0, children, w.newPane, "")
}

func buildBSPTree(w *workspace, panes []Node, rect Rect, depth int) *split {
	if len(panes) == 1 {
		return newSplit(w.renderer, w.u, w, w.handleChildDeath, rect, false, 0, panes, w.newPane, "")
	}
	vert := depth%2 == 1
	var children []Node
	if len(panes) == 2 {
		children = panes
	} else {
		nested := buildBSPTree(w, panes[1:], halfRect(rect, vert, true), depth+1)
		children = []Node{panes[0], nested}
	}
	return newSplit(w.renderer, w.u, w, w.handleChildDeath, rect, vert, 0, children, w.newPane, "")
}

func setSelectionPath(s *split, target Node) bool {
	if target == nil {
		return false
	}
	for i, e := range s.elements {
		if e.contents == target {
			s.selectionIdx = i
			return true
		}
		if sub, ok := e.contents.(*split); ok {
			if setSelectionPath(sub, target) {
				s.selectionIdx = i
				return true
			}
		}
	}
	return false
}

func (s *split) selectedLeafInfo(depth int) (parent *split, idx int, leaf Node, parentDepth int, ok bool) {
	if len(s.elements) == 0 {
		return nil, 0, nil, 0, false
	}
	idx = s.selectionIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s.elements) {
		idx = len(s.elements) - 1
	}
	child := s.elements[idx].contents
	if sub, ok := child.(*split); ok && len(sub.elements) > 0 {
		if p, i, l, d, ok := sub.selectedLeafInfo(depth + 1); ok {
			return p, i, l, d, true
		}
	}
	return s, idx, child, depth, true
}

func (s *split) addPaneBinary(layout Layout) {
	parent, idx, leaf, depth, ok := s.selectedLeafInfo(0)
	if !ok {
		return
	}
	created := s.newPane(s.renderer, leaf.WorkingDir())
	var vert bool
	if layout == LayoutDwindle {
		rect := leaf.GetRenderRect()
		vert = rect.H > rect.W
	} else if len(parent.elements) == 1 {
		vert = depth%2 == 1
	} else {
		vert = (depth+1)%2 == 1
	}

	if len(parent.elements) == 1 {
		parent.verticallyStacked = vert
		parent.elements[0].size = 0.5
		created.SetDeathHandler(parent.handleChildDeath)
		parent.elements = append(parent.elements, SizedNode{size: 0.5, contents: created})
		parent.selectionIdx = 1
		return
	}
	wrapped := newSplit(s.renderer, s.u, s.w, parent.handleChildDeath, leaf.GetRenderRect(), vert, 1, []Node{leaf, created}, s.newPane, "")
	parent.elements[idx].contents = wrapped
	parent.selectionIdx = idx
}
