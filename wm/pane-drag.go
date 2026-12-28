package wm

type paneDragKind int

const (
	paneDragMove paneDragKind = iota
	paneDragResize
)

type paneDragState struct {
	kind         paneDragKind
	pane         Node
	lastX, lastY int
}

type splitPathStep struct {
	split *split
	idx   int
}

func leafPath(s *split, target Node) ([]splitPathStep, bool) {
	for i, e := range s.elements {
		if e.contents == target {
			return []splitPathStep{{split: s, idx: i}}, true
		}
		if sub, ok := e.contents.(*split); ok {
			if path, ok := leafPath(sub, target); ok {
				return append([]splitPathStep{{split: s, idx: i}}, path...), true
			}
		}
	}
	return nil, false
}

func (u *Universe) BeginPaneDrag(x, y int, move bool) bool {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if len(u.workspaces) == 0 {
		return false
	}
	w := u.activeWorkspace()
	if w.doFullscreen {
		return false
	}
	node, _, _ := w.contents.nodeAtCoords(x, y)
	if node == nil {
		return false
	}
	if _, ok := leafPath(w.contents, node); !ok {
		return false
	}
	setSelectionPath(w.contents, node)
	u.updateSelection()
	u.drawSelectionBorder()
	kind := paneDragResize
	if move {
		kind = paneDragMove
	}
	u.paneDrag = &paneDragState{kind: kind, pane: node, lastX: x, lastY: y}
	return true
}

func (u *Universe) UpdatePaneDrag(x, y int) bool {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if u.paneDrag == nil || len(u.workspaces) == 0 {
		return false
	}
	d := u.paneDrag
	w := u.activeWorkspace()
	if _, ok := leafPath(w.contents, d.pane); !ok {
		u.paneDrag = nil
		return false
	}
	switch d.kind {
	case paneDragMove:
		d.lastX, d.lastY = x, y
		return true
	case paneDragResize:
		dx := x - d.lastX
		dy := y - d.lastY
		d.lastX, d.lastY = x, y
		if dx == 0 && dy == 0 {
			return true
		}
		if w.doFullscreen {
			return true
		}
		u.resizePaneByMouseLocked(w, d.pane, dx, dy)
		return true
	}
	return false
}

func (u *Universe) EndPaneDrag(x, y int) bool {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if u.paneDrag == nil {
		return false
	}
	d := u.paneDrag
	u.paneDrag = nil
	if len(u.workspaces) == 0 || d.kind != paneDragMove {
		return true
	}
	w := u.activeWorkspace()
	if w.doFullscreen {
		return true
	}
	if _, ok := leafPath(w.contents, d.pane); !ok {
		return true
	}
	target, _, _ := w.contents.nodeAtCoords(x, y)
	if target == nil || target == d.pane {
		return true
	}
	if swapPaneNodes(w.contents, d.pane, target) {
		setSelectionPath(w.contents, d.pane)
		u.refreshRenderRect()
		u.updateSelection()
	}
	return true
}

func swapPaneNodes(root *split, a, b Node) bool {
	pa, ia, ok := findPanePosition(root, a)
	if !ok {
		return false
	}
	pb, ib, ok := findPanePosition(root, b)
	if !ok {
		return false
	}
	if pa == pb && ia == ib {
		return false
	}
	pa.elements[ia].contents, pb.elements[ib].contents = pb.elements[ib].contents, pa.elements[ia].contents
	a.SetDeathHandler(pb.handleChildDeath)
	b.SetDeathHandler(pa.handleChildDeath)
	return true
}

func findPanePosition(root *split, target Node) (*split, int, bool) {
	for i, e := range root.elements {
		if e.contents == target {
			return root, i, true
		}
		if sub, ok := e.contents.(*split); ok {
			if parent, idx, ok := findPanePosition(sub, target); ok {
				return parent, idx, true
			}
		}
	}
	return nil, 0, false
}

func deepestSplitForAxis(root *split, target Node, verticallyStacked bool) (*split, int) {
	path, ok := leafPath(root, target)
	if !ok {
		return nil, 0
	}
	for i := len(path) - 1; i >= 0; i-- {
		step := path[i]
		if step.split.verticallyStacked == verticallyStacked && len(step.split.elements) > 1 {
			return step.split, step.idx
		}
	}
	return nil, 0
}

func (s *split) resizeChildFraction(idx int, delta float32, area int) {
	if len(s.elements) <= 1 || area <= 0 || idx < 0 || idx >= len(s.elements) {
		return
	}
	minSize := float32(1) / float32(area)
	cur := s.elements[idx].size
	remainingOld := float32(1) - cur
	if remainingOld <= 0 {
		return
	}
	newSize := cur + delta
	if newSize < minSize {
		newSize = minSize
	}
	maxSize := float32(1) - minSize*float32(len(s.elements)-1)
	if maxSize < minSize {
		maxSize = minSize
	}
	if newSize > maxSize {
		newSize = maxSize
	}
	if newSize == cur {
		return
	}
	scale := (float32(1) - newSize) / remainingOld
	for i := range s.elements {
		if i != idx && s.elements[i].size*scale < minSize {
			return
		}
	}
	for i := range s.elements {
		if i != idx {
			s.elements[i].size *= scale
		}
	}
	s.elements[idx].size = newSize
}

func (u *Universe) resizePaneByMouseLocked(w *workspace, pane Node, dx, dy int) {
	if dx != 0 {
		if s, idx := deepestSplitForAxis(w.contents, pane, false); s != nil {
			if s.renderRect.W > 0 {
				s.resizeChildFraction(idx, float32(dx)/float32(s.renderRect.W), s.renderRect.W)
			}
		}
	}
	if dy != 0 {
		if s, idx := deepestSplitForAxis(w.contents, pane, true); s != nil {
			if s.renderRect.H > 0 {
				s.resizeChildFraction(idx, float32(dy)/float32(s.renderRect.H), s.renderRect.H)
			}
		}
	}
	u.refreshRenderRect()
	u.updateSelection()
}
