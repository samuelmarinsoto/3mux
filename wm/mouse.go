package wm

import "github.com/aaronjanse/3mux/ecma48"

func (u *Universe) SelectAtCoords(x, y int) {
	if len(u.workspaces) == 0 || u.workspaces[u.selectionIdx].doFullscreen {
		return
	}

	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	u.workspaces[u.selectionIdx].selectAtCoords(x, y)
	u.updateSelection()
	u.drawSelectionBorder()
}

func (s *workspace) selectAtCoords(x, y int) {
	if !s.doFullscreen {
		s.contents.selectAtCoords(x, y)
	}
}

func (s *split) selectAtCoords(x, y int) {
	for idx, n := range s.elements {
		r := n.contents.GetRenderRect()

		vertValid := r.Y <= y && y < r.Y+r.H
		horizValid := r.X <= x && x < r.X+r.W
		if vertValid && horizValid {
			switch child := n.contents.(type) {
			case Container:
				child.selectAtCoords(x, y)
			}
			s.selectionIdx = idx
			return
		}
	}
}

func (u *Universe) DragBorder(x1, y1, x2, y2 int) {
	if len(u.workspaces) == 0 || u.workspaces[u.selectionIdx].doFullscreen {
		return
	}

	u.workspaces[u.selectionIdx].dragBorder(x1, y1, x2, y2)
	u.redrawAllLines()
	u.drawSelectionBorder()
}

func (s *workspace) dragBorder(x1, y1, x2, y2 int) {
	s.contents.dragBorder(x1, y1, x2, y2)
}

func (s *split) dragBorder(x1, y1, x2, y2 int) {
	for idx, n := range s.elements {
		r := n.contents.GetRenderRect()

		// test if we're at a divider
		horiz := !s.verticallyStacked && x1 == r.X+r.W
		vert := s.verticallyStacked && y1 == r.Y+r.H
		if horiz || vert {
			firstRec := s.elements[idx].contents.GetRenderRect()
			secondRec := s.elements[idx+1].contents.GetRenderRect()

			var combinedSize int
			if s.verticallyStacked {
				combinedSize = firstRec.H + secondRec.H
			} else {
				combinedSize = firstRec.W + secondRec.W
			}

			var wantedRelativeBorderPos int
			if s.verticallyStacked {
				wantedRelativeBorderPos = y2 - firstRec.Y
			} else {
				wantedRelativeBorderPos = x2 - firstRec.X
			}

			wantedBorderRatio := float32(wantedRelativeBorderPos) / float32(combinedSize)
			totalProportion := s.elements[idx].size + s.elements[idx+1].size

			if wantedBorderRatio > 1 { // user did an impossible drag
				return
			}

			s.elements[idx].size = wantedBorderRatio * totalProportion
			s.elements[idx+1].size = (1 - wantedBorderRatio) * totalProportion
			s.refreshRenderRect(false)
			return
		}

		// test if we're within a child
		withinVert := r.Y <= y1 && y1 < r.Y+r.H
		withinHoriz := r.X <= x1 && x1 < r.X+r.W
		if withinVert && withinHoriz {
			switch child := n.contents.(type) {
			case Container:
				child.dragBorder(x1, y1, x2, y2)
			}
			return
		}
	}
}

func (s *split) nodeAtCoords(x, y int) (Node, int, int) {
	for _, e := range s.elements {
		r := e.contents.GetRenderRect()
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			if sub, ok := e.contents.(*split); ok {
				return sub.nodeAtCoords(x, y)
			}
			return e.contents, x - r.X, y - r.Y
		}
	}
	return nil, 0, 0
}

func (s *split) onDivider(x, y int) bool {
	for idx, e := range s.elements {
		r := e.contents.GetRenderRect()
		if !s.verticallyStacked {
			if idx+1 < len(s.elements) && x == r.X+r.W && y >= r.Y && y < r.Y+r.H {
				return true
			}
		} else {
			if idx+1 < len(s.elements) && y == r.Y+r.H && x >= r.X && x < r.X+r.W {
				return true
			}
		}
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			if sub, ok := e.contents.(*split); ok && sub.onDivider(x, y) {
				return true
			}
		}
	}
	return false
}

func (u *Universe) OnDivider(x, y int) bool {
	if len(u.workspaces) == 0 {
		return false
	}
	w := u.activeWorkspace()
	if w.doFullscreen {
		return false
	}
	return w.contents.onDivider(x, y)
}

func (u *Universe) ForwardMouse(x, y int, event ecma48.Parsed) bool {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if len(u.workspaces) == 0 {
		return false
	}
	w := u.activeWorkspace()
	var node Node
	var lx, ly int
	if w.doFullscreen {
		node = w.getSelectedNode()
		if node == nil {
			return false
		}
		r := node.GetRenderRect()
		lx, ly = x-r.X, y-r.Y
	} else {
		node, lx, ly = w.contents.nodeAtCoords(x, y)
	}
	if node == nil || lx < 0 || ly < 0 {
		return false
	}
	return node.HandleMouse(lx, ly, event)
}
