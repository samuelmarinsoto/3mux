package wm

func (u *Universe) Kill() {
	for _, n := range u.workspaces {
		n.contents.Kill()
	}
}

func (s *split) Kill() {
	for _, n := range s.elements {
		n.contents.Kill()
	}
	s.Dead = true
}

func (s *split) handleChildDeath(err error) {
	if s.w != nil {
		s.w.notifyDeath()
	}
	for idx := len(s.elements) - 1; idx >= 0; idx-- {
		if s.elements[idx].contents.IsDead() {
			s.popElement(idx)
		}
	}
	if len(s.elements) == 0 || err != nil {
		s.Dead = true
		s.onDeath(err)
	} else {
		s.refreshRenderRect(false)
		s.elements[s.selectionIdx].contents.UpdateSelection(s.selected)
	}
}

func disableDeathHandlers(n Node) {
	if n == nil {
		return
	}
	n.SetDeathHandler(func(error) {})
	if s, ok := n.(*split); ok {
		for _, e := range s.elements {
			disableDeathHandlers(e.contents)
		}
	}
}

func (u *Universe) workspaceDied(w *workspace, err error) {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	if err != nil {
		u.dead = true
		u.onDeath(err)
		return
	}

	idx := u.indexOfWorkspace(w)
	if idx < 0 {
		return
	}
	winner := idx == u.selectionIdx
	w.renderer.active.Store(false)
	u.workspaces = append(u.workspaces[:idx], u.workspaces[idx+1:]...)
	u.prompt = nil

	if len(u.workspaces) == 0 {
		u.selectionIdx = 0
		u.dead = true
		u.onDeath(nil)
		return
	}

	if idx < u.selectionIdx {
		u.selectionIdx--
	} else if u.selectionIdx >= len(u.workspaces) {
		u.selectionIdx = len(u.workspaces) - 1
	}

	if winner {
		u.renderer.HardRefresh()
		u.blankScreenLocked()
		u.workspaces[u.selectionIdx].renderer.active.Store(true)
		u.updateSelection()
		u.refreshTitlesLocked()
		u.refreshRenderRect()
	} else {
		u.refreshTitlesLocked()
		u.drawStatusBar()
	}
}
