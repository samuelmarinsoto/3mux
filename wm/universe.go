package wm

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aaronjanse/3mux/ecma48"
)

type statusTab struct {
	number int
	x0, x1 int
}

type promptKind int

const (
	promptNone promptKind = iota
	promptKillWorkspace
	promptMovePaneToWorkspace
)

type promptState struct {
	kind        promptKind
	candidates  []int
	highlighted int
}

// A Universe contains workspaces
type Universe struct {
	workspaces   []*workspace
	selectionIdx int
	renderRect   Rect
	renderer     ecma48.Renderer

	onDeath func(error)
	dead    bool

	helpBar         bool
	enableStatusBar bool

	statusTabs    []statusTab
	prompt        *promptState
	activityCh    chan struct{}
	sessionName   string
	hostname      string
	statusClock   string
	now           func() time.Time
	defaultLayout Layout
	paneDrag      *paneDragState

	newPane   NewPaneFunc
	wmOpMutex *sync.Mutex
}

func NewUniverse(renderer ecma48.Renderer, helpBar bool, enableStatusBar bool, onDeath func(error), renderRect Rect, newPane NewPaneFunc) *Universe {
	hostname, _ := os.Hostname()
	u := &Universe{
		selectionIdx:    0,
		renderRect:      renderRect,
		onDeath:         onDeath,
		renderer:        renderer,
		helpBar:         helpBar,
		enableStatusBar: enableStatusBar,
		activityCh:      make(chan struct{}, 1),
		hostname:        hostname,
		wmOpMutex:       &sync.Mutex{},
	}
	u.newPane = func(renderer ecma48.Renderer, startDir string) Node {
		n := newPane(renderer, startDir)
		n.SetActivityHandler(u.NotifyPaneActivity)
		return n
	}
	w := makeWorkspace(renderer, u, 1, u.contentRect(), nil, "", u.newPane)
	w.renderer.active.Store(true)
	u.workspaces = []*workspace{w}
	u.updateSelection()
	u.refreshTitlesLocked()
	u.refreshRenderRect()
	return u
}

func (u *Universe) ActivityChan() <-chan struct{} {
	return u.activityCh
}

func (u *Universe) NotifyPaneActivity() {
	select {
	case u.activityCh <- struct{}{}:
	default:
	}
}

func (u *Universe) Serialize() string {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	out := fmt.Sprintf("Universe[%d]", u.selectionIdx)

	out += "("
	for i, e := range u.workspaces {
		if i != 0 {
			out += ", "
		}
		out += e.serialize()
	}
	out += ")"

	return out
}

func (u *Universe) IsDead() bool {
	return u.dead
}

// setRenderRect updates the Split's renderRect cache after which it calls refreshRenderRect
// this for when a split is reshaped
func (u *Universe) SetRenderRect(x, y, w, h int) {
	u.renderRect = Rect{x, y, w, h}

	// NOTE: should we clear the screen?
	rect := u.contentRect()
	for _, ws := range u.workspaces {
		ws.setRenderRect(rect.X, rect.Y, rect.W, rect.H)
	}
	if u.helpBar {
		u.drawHelpBar()
	}
	u.redrawAllLines()
	u.drawSelectionBorder()
	u.drawStatusBar()
}

func (u *Universe) getRenderRect() Rect {
	return u.renderRect
}

func (u *Universe) contentRect() Rect {
	r := Rect{X: u.renderRect.X, Y: u.renderRect.Y, W: u.renderRect.W, H: u.renderRect.H}
	if u.helpBar || u.enableStatusBar {
		r.H -= 2
	}
	if r.H < 1 {
		r.H = 1
	}
	return r
}

func (u *Universe) setPaused(pause bool) {
	for _, n := range u.workspaces {
		n.contents.SetPaused(pause)
	}
}

func (u *Universe) redrawAllLines() {
	if len(u.workspaces) == 0 {
		return
	}
	w := u.workspaces[u.selectionIdx]
	if !w.doFullscreen {
		w.contents.redrawLines()
	}
}

// refreshRenderRect recalculates the coordinates of a Split's elements and calls setRenderRect on each of its children
// this is for when one or more of a split's children are reshaped
func (u *Universe) refreshRenderRect() {
	if len(u.workspaces) == 0 {
		return
	}
	rect := u.contentRect()
	w := u.workspaces[u.selectionIdx]
	w.setRenderRect(rect.X, rect.Y, rect.W, rect.H)
	if u.helpBar {
		u.drawHelpBar()
	}
	u.redrawAllLines()
	u.drawSelectionBorder()
	u.drawStatusBar()
}

func (u *Universe) activeWorkspace() *workspace {
	return u.workspaces[u.selectionIdx]
}

func (u *Universe) focusedWorkingDir() string {
	if len(u.workspaces) == 0 {
		return ""
	}
	n := u.activeWorkspace().contents.getSelectedNode()
	if n == nil {
		return ""
	}
	return n.WorkingDir()
}

func (u *Universe) indexOfWorkspace(target *workspace) int {
	for i, w := range u.workspaces {
		if w == target {
			return i
		}
	}
	return -1
}

func (u *Universe) findWorkspaceByNumber(number int) (int, bool) {
	for i, w := range u.workspaces {
		if w.number == number {
			return i, true
		}
	}
	return -1, false
}

func (u *Universe) lowestFreeWorkspaceNumber() int {
	n := 1
	for {
		found := false
		for _, w := range u.workspaces {
			if w.number == n {
				found = true
				break
			}
		}
		if !found {
			return n
		}
		n++
	}
}

func (u *Universe) insertWorkspaceSorted(w *workspace) int {
	var active *workspace
	if len(u.workspaces) > 0 && u.selectionIdx >= 0 && u.selectionIdx < len(u.workspaces) {
		active = u.workspaces[u.selectionIdx]
	}
	idx := sort.Search(len(u.workspaces), func(i int) bool {
		return u.workspaces[i].number >= w.number
	})
	u.workspaces = append(u.workspaces, nil)
	copy(u.workspaces[idx+1:], u.workspaces[idx:])
	u.workspaces[idx] = w
	if active != nil {
		u.selectionIdx = u.indexOfWorkspace(active)
	} else {
		u.selectionIdx = 0
	}
	return idx
}

func (u *Universe) refreshTitlesLocked() bool {
	changed := false
	for _, w := range u.workspaces {
		title := w.currentTitle()
		if title != w.title {
			w.title = title
			changed = true
		}
	}
	return changed
}

// RefreshWorkspaceTitles updates the cached foreground-process titles shown in
// the status bar.
func (u *Universe) RefreshWorkspaceTitles() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if u.refreshTitlesLocked() {
		u.drawStatusBar()
	}
}

func (u *Universe) usingNow() time.Time {
	if u.now != nil {
		return u.now()
	}
	return time.Now()
}

func (u *Universe) clockString() string {
	return u.usingNow().Format("15:04")
}

func (u *Universe) SetDefaultLayout(layout Layout) {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	u.defaultLayout = layout
	for _, w := range u.workspaces {
		w.layout = layout
	}
	u.drawStatusBar()
}

func (u *Universe) SetSessionName(name string) {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	if u.sessionName == name {
		return
	}
	u.sessionName = name
	u.drawStatusBar()
}

func (u *Universe) RefreshStatusClock() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()
	clock := u.clockString()
	changed := clock != u.statusClock
	u.statusClock = clock
	if changed && u.enableStatusBar {
		u.drawStatusBar()
	}
}

func (u *Universe) blankScreenLocked() {
	for y := 0; y < u.renderRect.H; y++ {
		for x := 0; x < u.renderRect.W; x++ {
			u.renderer.HandleCh(ecma48.PositionedChar{
				Rune: ' ',
				Cursor: ecma48.Cursor{
					X: u.renderRect.X + x,
					Y: u.renderRect.Y + y,
				},
			})
		}
	}
}

func (u *Universe) showWorkspaceIndexLocked(idx int, old *workspace) {
	if old != nil {
		old.renderer.active.Store(false)
	}
	u.renderer.HardRefresh()
	u.blankScreenLocked()
	u.selectionIdx = idx
	u.workspaces[idx].renderer.active.Store(true)
	u.updateSelection()
	u.refreshTitlesLocked()
	u.refreshRenderRect()
}

type statusTabEntry struct {
	number int
	label  string
}

func runeLen(s string) int {
	return len([]rune(s))
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 3 {
		return string(r[:max])
	}
	return string(r[:max-3]) + "..."
}

func layoutStatusTabs(entries []statusTabEntry, active, avail int) (lo, hi int, leftMarker, rightMarker bool, labels []string) {
	labels = make([]string, len(entries))
	for i := range entries {
		labels[i] = entries[i].label
	}
	if len(entries) == 0 || avail <= 0 {
		return 0, -1, false, false, labels
	}
	if active < 0 || active >= len(entries) {
		active = 0
	}
	lo, hi = active, active
	markerCount := func(lo, hi int) int {
		m := 0
		if lo > 0 {
			m++
		}
		if hi < len(entries)-1 {
			m++
		}
		return m
	}
	rangeWidth := func(lo, hi int) int {
		w := markerCount(lo, hi)
		for i := lo; i <= hi; i++ {
			w += runeLen(labels[i])
		}
		w += hi - lo
		return w
	}
	if rangeWidth(lo, hi) > avail {
		maxLabel := avail - markerCount(lo, hi)
		if maxLabel < 1 {
			if avail < 1 {
				return 0, -1, false, false, labels
			}
			labels[lo] = truncateRunes(labels[lo], avail)
			return lo, hi, false, false, labels
		}
		labels[lo] = truncateRunes(labels[lo], maxLabel)
		return lo, hi, lo > 0, hi < len(entries)-1, labels
	}
	for {
		grew := false
		if hi+1 < len(entries) && rangeWidth(lo, hi+1) <= avail {
			hi++
			grew = true
			continue
		}
		if lo-1 >= 0 && rangeWidth(lo-1, hi) <= avail {
			lo--
			grew = true
		}
		if !grew {
			break
		}
	}
	return lo, hi, lo > 0, hi < len(entries)-1, labels
}

func (u *Universe) drawStatusBar() {
	if u.renderRect.W <= 0 || u.renderRect.H <= 0 {
		u.statusTabs = nil
		return
	}
	y := u.renderRect.Y + u.renderRect.H - 1
	baseStyle := ecma48.Style{
		Fg: ecma48.Color{
			ColorMode: ecma48.ColorBit3Normal,
			Code:      0,
		},
		Bg: ecma48.Color{
			ColorMode: ecma48.ColorBit3Normal,
			Code:      2,
		},
	}

	rowStart := u.renderRect.X
	rowWidth := u.renderRect.W
	maxX := rowStart + rowWidth
	for x := rowStart; x < maxX; x++ {
		u.renderer.HandleCh(ecma48.PositionedChar{
			Rune: ' ',
			Cursor: ecma48.Cursor{
				X:     x,
				Y:     y,
				Style: baseStyle,
			},
		})
	}

	u.statusTabs = nil
	if u.prompt != nil {
		u.drawPrompt(y, baseStyle)
		return
	}
	if !u.enableStatusBar {
		return
	}

	writeAt := func(x int, text string, style ecma48.Style) {
		for _, r := range text {
			if x >= maxX {
				return
			}
			u.renderer.HandleCh(ecma48.PositionedChar{
				Rune: r,
				Cursor: ecma48.Cursor{
					X:     x,
					Y:     y,
					Style: style,
				},
			})
			x++
		}
	}

	now := u.usingNow()
	clock := now.Format("15:04")
	u.statusClock = clock
	date := now.Format("2006-01-02")
	indicator := LayoutI3.Indicator()
	if len(u.workspaces) > 0 {
		indicator = u.activeWorkspace().layout.Indicator()
	}
	rightRaw := strings.TrimSpace(indicator + " " + u.hostname + " " + clock + " " + date)
	rightMax := 40
	if rightMax > rowWidth {
		rightMax = rowWidth
	}
	right := truncateRunes(rightRaw, rightMax)
	rightX := rowStart + rowWidth - runeLen(right)
	if len(right) > 0 {
		writeAt(rightX, right, baseStyle)
	}

	leftRaw := ""
	if u.sessionName != "" {
		leftRaw = "[" + u.sessionName + "] "
	}
	leftAvail := rightX - rowStart
	if leftAvail < 0 {
		leftAvail = 0
	}
	leftMax := 10
	if leftMax > leftAvail {
		leftMax = leftAvail
	}
	left := truncateRunes(leftRaw, leftMax)
	if left != "" {
		writeAt(rowStart, left, baseStyle)
	}

	tabsStart := rowStart + runeLen(left)
	tabsEnd := rightX
	if tabsEnd < tabsStart {
		tabsEnd = tabsStart
	}
	avail := tabsEnd - tabsStart
	if avail <= 0 || len(u.workspaces) == 0 {
		return
	}
	entries := make([]statusTabEntry, len(u.workspaces))
	active := u.selectionIdx
	if active < 0 {
		active = 0
	}
	if active >= len(entries) {
		active = len(entries) - 1
	}
	for i, ws := range u.workspaces {
		label := ws.label()
		if i == u.selectionIdx {
			label += "*"
		}
		entries[i] = statusTabEntry{number: ws.number, label: label}
	}
	lo, hi, leftMarker, rightMarker, labels := layoutStatusTabs(entries, active, avail)
	if hi < lo {
		return
	}
	x := tabsStart
	if leftMarker {
		writeAt(x, "<", baseStyle)
		x++
	}
	for i := lo; i <= hi; i++ {
		if i > lo {
			x++
		}
		startX := x
		writeAt(x, labels[i], baseStyle)
		x += runeLen(labels[i])
		if x > startX {
			u.statusTabs = append(u.statusTabs, statusTab{
				number: entries[i].number,
				x0:     startX,
				x1:     x - 1,
			})
		}
	}
	if rightMarker {
		writeAt(x, ">", baseStyle)
	}
}

func (u *Universe) workspaceLabelByNumber(number int) string {
	if idx, ok := u.findWorkspaceByNumber(number); ok {
		return u.workspaces[idx].label()
	}
	return fmt.Sprintf("%d", number)
}

func (u *Universe) drawPrompt(y int, baseStyle ecma48.Style) {
	if u.prompt == nil {
		return
	}
	x := u.renderRect.X
	maxX := u.renderRect.X + u.renderRect.W
	writeText := func(text string, style ecma48.Style) {
		for _, r := range text {
			if x >= maxX {
				return
			}
			u.renderer.HandleCh(ecma48.PositionedChar{
				Rune: r,
				Cursor: ecma48.Cursor{
					X:     x,
					Y:     y,
					Style: style,
				},
			})
			x++
		}
	}

	switch u.prompt.kind {
	case promptKillWorkspace:
		if len(u.workspaces) == 0 {
			return
		}
		writeText(fmt.Sprintf("kill-workspace %s? (y/n)", u.activeWorkspace().label()), baseStyle)
	case promptMovePaneToWorkspace:
		writeText("move pane to workspace:", baseStyle)
		if len(u.prompt.candidates) == 0 {
			return
		}
		if u.prompt.highlighted >= len(u.prompt.candidates) {
			u.prompt.highlighted = len(u.prompt.candidates) - 1
		}
		if u.prompt.highlighted < 0 {
			u.prompt.highlighted = 0
		}
		for i, number := range u.prompt.candidates {
			if x >= maxX {
				break
			}
			x++
			label := u.workspaceLabelByNumber(number)
			if i == u.prompt.highlighted {
				label += "*"
			}
			writeText(label, baseStyle)
		}
	}
}

func (u *Universe) drawHelpBar() {
	for _, hb := range helpBar {
		if helpBarMinLen(hb[0]) > u.renderRect.W {
			continue
		}

		widthStr := hb[0]
		widthStr = strings.ReplaceAll(widthStr, "{", "")
		widthStr = strings.ReplaceAll(widthStr, "}", "")

		space := " "
		for {
			test := strings.ReplaceAll(widthStr, "\t", space+" ")
			if len(test) >= u.renderRect.W {
				break
			}
			space += " "
		}

		style := ecma48.Style{}

		for line := 0; line < 2; line++ {
			x := 0
			for _, r := range strings.ReplaceAll(hb[line], "\t", space) {
				// log.Printf("%q", r)
				switch r {
				case '{':
					style.Reverse = true
				case '}':
					style.Reverse = false
				default:
					u.renderer.HandleCh(ecma48.PositionedChar{
						Rune: r,
						Cursor: ecma48.Cursor{
							X: x, Y: u.renderRect.H - 2 + line,
							Style: style,
						},
					})
					x++
				}
			}
		}

		break
	}
}

func (u *Universe) HideHelpBar() {
	u.wmOpMutex.Lock()
	defer u.wmOpMutex.Unlock()

	u.helpBar = false
	for i := 0; i < u.renderRect.W; i++ {
		u.renderer.HandleCh(ecma48.PositionedChar{
			Rune: ' ',
			Cursor: ecma48.Cursor{
				X: i, Y: u.renderRect.H - 2,
				Style: ecma48.Style{},
			},
		})
	}
	u.refreshRenderRect()
}

func helpBarMinLen(str string) int {
	var x string
	x = strings.ReplaceAll(str, "{", "")
	x = strings.ReplaceAll(x, "}", "")
	x = strings.ReplaceAll(x, "\t", " ")
	return len(x)
}

var helpBar [][2]string = [][2]string{
	{
		"Alt+...      \t{Enter} New Workspace\t{[ ]} Cycle\t{1-9} Jump\t{/} Search\t{\\} Hide Help",
		"Alt+Shift+...\t{N} New Pane\t{Q} Close Pane\t{Arrow} Move\t{W} Promote\t{F} Fullscreen",
	},
	{
		"Alt+...      \t{Enter} New Workspace\t{[ ]} Cycle\t{/} Search\t{\\} Hide Help",
		"Alt+Shift+...\t{N} New Pane\t{Q} Close Pane\t{Arrow} Move\t{F} Fullscreen",
	},
	{
		"Alt+...      \t{Enter} New\t{[ ]} Cycle\t{\\} Hide Help",
		"Alt+Shift+...\t{Q} Close\t{Arrow} Move",
	},
	{
		"",
		"{Alt+X}       Hide Help",
	},
	{
		"",
		"",
	},
}
