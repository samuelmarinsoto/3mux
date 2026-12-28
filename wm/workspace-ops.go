package wm

func makeWorkspaceWithRenderer(u *Universe, number int, rect Rect, gate *workspaceRenderer, children []Node) *workspace {
	w := &workspace{
		number:     number,
		layout:     u.defaultLayout,
		newPane:    u.newPane,
		renderer:   gate,
		renderRect: rect,
		u:          u,
	}
	w.contents = newSplit(gate, u, w, w.handleChildDeath, rect, false, 0, children, u.newPane, "")
	return w
}

func (u *Universe) NewWorkspace() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	if len(u.workspaces) == 0 {
		return
	}
	old := u.activeWorkspace()
	startDir := u.focusedWorkingDir()
	number := u.lowestFreeWorkspaceNumber()
	w := makeWorkspace(u.renderer, u, number, u.contentRect(), nil, startDir, u.newPane)
	w.title = w.currentTitle()
	u.insertWorkspaceSorted(w)
	idx := u.indexOfWorkspace(w)
	u.prompt = nil
	u.showWorkspaceIndexLocked(idx, old)
}

func (u *Universe) NextWorkspace() {
	u.cycleWorkspace(1)
}

func (u *Universe) PrevWorkspace() {
	u.cycleWorkspace(-1)
}

func (u *Universe) cycleWorkspace(delta int) {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	if len(u.workspaces) <= 1 {
		return
	}
	u.prompt = nil
	old := u.activeWorkspace()
	idx := (u.selectionIdx + delta + len(u.workspaces)) % len(u.workspaces)
	u.showWorkspaceIndexLocked(idx, old)
}

func (u *Universe) SelectWorkspaceNumber(number int) {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	idx, ok := u.findWorkspaceByNumber(number)
	if !ok || idx == u.selectionIdx {
		return
	}
	u.prompt = nil
	old := u.activeWorkspace()
	u.showWorkspaceIndexLocked(idx, old)
}

func (u *Universe) MoveWorkspace(dir Direction) {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	if len(u.workspaces) <= 1 {
		return
	}
	delta := 0
	switch dir {
	case Left, Up:
		delta = -1
	case Right, Down:
		delta = 1
	default:
		return
	}
	target := u.selectionIdx + delta
	if target < 0 || target >= len(u.workspaces) {
		return
	}
	cur := u.workspaces[u.selectionIdx]
	other := u.workspaces[target]
	cur.number, other.number = other.number, cur.number
	u.workspaces[u.selectionIdx], u.workspaces[target] = other, cur
	u.selectionIdx = target
	u.prompt = nil
	u.refreshTitlesLocked()
	u.refreshRenderRect()
}

func (u *Universe) SelectWorkspaceAtCoords(x, y int) bool {
	if u.renderRect.W <= 0 || u.renderRect.H <= 0 {
		return false
	}
	if y != u.renderRect.Y+u.renderRect.H-1 {
		return false
	}
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	if u.prompt != nil {
		return true
	}
	if !u.enableStatusBar {
		return false
	}
	for _, tab := range u.statusTabs {
		if x >= tab.x0 && x <= tab.x1 {
			if idx, ok := u.findWorkspaceByNumber(tab.number); ok && idx != u.selectionIdx {
				old := u.activeWorkspace()
				u.showWorkspaceIndexLocked(idx, old)
			}
			return true
		}
	}
	return true
}

func (u *Universe) removeWorkspaceAtIndexLocked(idx int, killPanes bool) {
	if idx < 0 || idx >= len(u.workspaces) {
		return
	}
	w := u.workspaces[idx]
	wasActive := idx == u.selectionIdx
	if killPanes {
		disableDeathHandlers(w.contents)
		w.contents.Kill()
	}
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

	if wasActive {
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

func (u *Universe) RequestKillWorkspace() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if len(u.workspaces) == 0 {
		return
	}
	u.refreshTitlesLocked()
	u.prompt = &promptState{kind: promptKillWorkspace}
	u.drawStatusBar()
}

func (u *Universe) KillActiveWorkspace() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if len(u.workspaces) == 0 {
		return
	}
	u.removeWorkspaceAtIndexLocked(u.selectionIdx, true)
}
