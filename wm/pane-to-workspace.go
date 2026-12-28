package wm

func (u *Universe) respawnIfEmptyLocked(w *workspace, startDir string) {
	if len(w.contents.elements) > 0 {
		return
	}
	fresh := w.newPane(w.renderer, startDir)
	w.contents = newSplit(w.renderer, u, w, w.handleChildDeath, w.renderRect, false, 0, []Node{fresh}, w.newPane, "")
}

func (s *split) detachSelectedPane() Node {
	if len(s.elements) == 0 {
		return nil
	}
	if s.selectionIdx < 0 {
		s.selectionIdx = 0
	}
	if s.selectionIdx >= len(s.elements) {
		s.selectionIdx = len(s.elements) - 1
	}
	child := s.elements[s.selectionIdx].contents
	if sub, ok := child.(*split); ok {
		p := sub.detachSelectedPane()
		if len(sub.elements) == 0 {
			s.popElement(s.selectionIdx)
		}
		return p
	}
	s.popElement(s.selectionIdx)
	return child
}

func (s *split) collectPanes() []Node {
	out := []Node{}
	for _, e := range s.elements {
		if sub, ok := e.contents.(*split); ok {
			out = append(out, sub.collectPanes()...)
		} else {
			out = append(out, e.contents)
		}
	}
	return out
}

func (s *split) appendExistingPane(p Node) {
	if len(s.elements) == 0 {
		s.elements = []SizedNode{{size: 1, contents: p}}
		s.selectionIdx = 0
		return
	}
	n := len(s.elements)
	newSize := float32(1) / float32(n+1)
	scale := float32(1) - newSize
	for i := range s.elements {
		s.elements[i].size *= scale
	}
	s.elements = append(s.elements, SizedNode{size: newSize, contents: p})
	s.selectionIdx = len(s.elements) - 1
}

func (w *workspace) appendPane(p Node) {
	p.SetRenderer(w.renderer)
	p.SetDeathHandler(w.contents.handleChildDeath)
	w.contents.appendExistingPane(p)
}

func (u *Universe) MovePaneToNewWorkspace() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	u.movePaneToNewWorkspaceLocked()
}

func (u *Universe) movePaneToNewWorkspaceLocked() {
	if len(u.workspaces) == 0 {
		return
	}
	src := u.activeWorkspace()
	if src.doFullscreen {
		src.setFullscreen(false)
	}
	moved := src.contents.detachSelectedPane()
	if moved == nil {
		return
	}
	startDir := moved.WorkingDir()
	u.respawnIfEmptyLocked(src, startDir)

	number := u.lowestFreeWorkspaceNumber()
	gate := &workspaceRenderer{parent: u.renderer}
	moved.SetRenderer(gate)
	nw := makeWorkspaceWithRenderer(u, number, u.contentRect(), gate, []Node{moved})
	nw.title = moved.Title()
	u.insertWorkspaceSorted(nw)
	u.simplify()
	u.prompt = nil
	u.refreshTitlesLocked()
	u.refreshRenderRect()
	u.updateSelection()
}

func (u *Universe) MovePaneToWorkspace(number int) {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	idx, ok := u.findWorkspaceByNumber(number)
	if !ok || idx == u.selectionIdx {
		return
	}
	u.moveSelectedPaneToWorkspaceLocked(idx)
}

func (u *Universe) moveSelectedPaneToWorkspaceLocked(destIdx int) {
	if len(u.workspaces) == 0 {
		return
	}
	src := u.activeWorkspace()
	if destIdx < 0 || destIdx >= len(u.workspaces) {
		return
	}
	dest := u.workspaces[destIdx]
	if dest == src || dest.doFullscreen {
		return
	}
	if src.doFullscreen {
		src.setFullscreen(false)
	}
	moved := src.contents.detachSelectedPane()
	if moved == nil {
		return
	}
	startDir := moved.WorkingDir()
	u.respawnIfEmptyLocked(src, startDir)

	moved.SetRenderer(dest.renderer)
	dest.appendPane(moved)
	u.simplify()
	u.prompt = nil
	u.refreshTitlesLocked()
	u.refreshRenderRect()
	u.updateSelection()
}

func (u *Universe) PromotePanes() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	if len(u.workspaces) == 0 {
		return
	}
	src := u.activeWorkspace()
	if src.doFullscreen {
		src.setFullscreen(false)
	}
	panes := src.contents.collectPanes()
	if len(panes) <= 1 {
		return
	}
	selected := src.contents.getSelectedNode()
	idx := u.selectionIdx

	src.renderer.active.Store(false)
	disableDeathHandlers(src.contents)
	u.workspaces = append(u.workspaces[:idx], u.workspaces[idx+1:]...)
	u.prompt = nil
	if len(u.workspaces) == 0 {
		u.selectionIdx = 0
	} else if idx >= len(u.workspaces) {
		u.selectionIdx = len(u.workspaces) - 1
	} else {
		u.selectionIdx = idx
	}

	var focusWorkspace *workspace
	for _, p := range panes {
		number := u.lowestFreeWorkspaceNumber()
		gate := &workspaceRenderer{parent: u.renderer}
		p.SetRenderer(gate)
		nw := makeWorkspaceWithRenderer(u, number, u.contentRect(), gate, []Node{p})
		nw.title = p.Title()
		u.insertWorkspaceSorted(nw)
		if p == selected {
			focusWorkspace = nw
		}
	}

	for _, w := range u.workspaces {
		w.renderer.active.Store(false)
	}
	focusIdx := u.indexOfWorkspace(focusWorkspace)
	if focusIdx < 0 {
		focusIdx = 0
	}
	u.showWorkspaceIndexLocked(focusIdx, nil)
}
