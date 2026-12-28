package wm

import (
	"github.com/aaronjanse/3mux/ecma48"
)

func (u *Universe) IsPrompting() bool {
	return u.prompt != nil
}

func (u *Universe) CancelPrompt() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if u.prompt == nil {
		return
	}
	u.prompt = nil
	u.drawStatusBar()
}

func (u *Universe) RequestMovePaneToWorkspace() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	if len(u.workspaces) < 2 {
		return
	}
	u.refreshTitlesLocked()
	activeNumber := u.activeWorkspace().number
	candidates := []int{}
	for _, w := range u.workspaces {
		if w.number != activeNumber {
			candidates = append(candidates, w.number)
		}
	}
	if len(candidates) == 0 {
		return
	}
	u.prompt = &promptState{
		kind:        promptMovePaneToWorkspace,
		candidates:  candidates,
		highlighted: 0,
	}
	u.drawStatusBar()
}

func (u *Universe) HandlePromptEvent(obj ecma48.Output) {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	if u.prompt == nil {
		return
	}
	p := u.prompt
	cancel := func() {
		u.prompt = nil
		u.drawStatusBar()
	}
	moveHighlight := func(delta int) {
		if len(p.candidates) == 0 {
			cancel()
			return
		}
		p.highlighted = (p.highlighted + delta + len(p.candidates)) % len(p.candidates)
		u.drawStatusBar()
	}

	switch p.kind {
	case promptKillWorkspace:
		if ch, ok := obj.Parsed.(ecma48.Char); ok && (ch.Rune == 'y' || ch.Rune == 'Y') {
			u.prompt = nil
			u.removeWorkspaceAtIndexLocked(u.selectionIdx, true)
			return
		}
		cancel()
	case promptMovePaneToWorkspace:
		confirm := func() {
			if len(p.candidates) == 0 || p.highlighted < 0 || p.highlighted >= len(p.candidates) {
				cancel()
				return
			}
			number := p.candidates[p.highlighted]
			u.prompt = nil
			if idx, ok := u.findWorkspaceByNumber(number); ok {
				u.moveSelectedPaneToWorkspaceLocked(idx)
			} else {
				u.drawStatusBar()
			}
		}
		switch x := obj.Parsed.(type) {
		case ecma48.CarriageReturn, ecma48.Newline:
			confirm()
		case ecma48.CtrlChar:
			if x.Char == 'M' || x.Char == 'J' {
				confirm()
			} else {
				cancel()
			}
		case ecma48.Char:
			switch {
			case x.Rune == '[':
				moveHighlight(-1)
			case x.Rune == ']':
				moveHighlight(1)
			case '0' <= x.Rune && x.Rune <= '9':
				number := int(x.Rune - '0')
				for i, c := range p.candidates {
					if c == number {
						p.highlighted = i
						u.drawStatusBar()
						break
					}
				}
			default:
				cancel()
			}
		case ecma48.CursorMovement:
			switch x.Direction {
			case ecma48.Left:
				moveHighlight(-1)
			case ecma48.Right:
				moveHighlight(1)
			default:
				cancel()
			}
		default:
			cancel()
		}
	}
}
