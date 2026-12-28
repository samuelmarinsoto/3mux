package wm

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/aaronjanse/3mux/ecma48"
)

type testRenderer struct {
	cells map[[2]int]rune
}

func (r *testRenderer) HandleCh(ch ecma48.PositionedChar) {
	if r.cells == nil {
		r.cells = map[[2]int]rune{}
	}
	r.cells[[2]int{ch.X, ch.Y}] = ch.Rune
}
func (r *testRenderer) SetCursor(x, y int) {}
func (r *testRenderer) HardRefresh()       { r.cells = map[[2]int]rune{} }

func (r *testRenderer) row(y, x0, w int) string {
	out := make([]rune, w)
	for x := 0; x < w; x++ {
		if ch, ok := r.cells[[2]int{x0 + x, y}]; ok {
			out[x] = ch
		} else {
			out[x] = ' '
		}
	}
	return string(out)
}

type testPane struct {
	id       int
	title    string
	cwd      string
	rect     Rect
	dead     bool
	renderer ecma48.Renderer
	death    func(error)
	paused   bool
}

func (p *testPane) SetRenderRect(fullscreen bool, x, y, w, h int) {
	p.rect = Rect{X: x, Y: y, W: w, H: h}
}
func (p *testPane) GetRenderRect() Rect                            { return p.rect }
func (p *testPane) Serialize() string                              { return fmt.Sprintf("P%d", p.id) }
func (p *testPane) SetPaused(paused bool)                          { p.paused = paused }
func (p *testPane) SetDeathHandler(fn func(error))                 { p.death = fn }
func (p *testPane) Kill()                                          { p.dead = true }
func (p *testPane) IsDead() bool                                   { return p.dead }
func (p *testPane) UpdateSelection(sel bool)                       {}
func (p *testPane) ToggleSearch()                                  {}
func (p *testPane) ScrollUp()                                      {}
func (p *testPane) ScrollDown()                                    {}
func (p *testPane) HandleStdin(ecma48.Output)                      {}
func (p *testPane) Title() string                                  { return p.title }
func (p *testPane) WorkingDir() string                             { return p.cwd }
func (p *testPane) SetRenderer(r ecma48.Renderer)                  { p.renderer = r }
func (p *testPane) SetActivityHandler(fn func())                   {}
func (p *testPane) HandleMouse(x, y int, event ecma48.Parsed) bool { return false }

var nextID int

func newTestPane(r ecma48.Renderer, startDir string) Node {
	nextID++
	return &testPane{id: nextID, cwd: startDir, renderer: r, title: fmt.Sprintf("p%d", nextID)}
}

func newTestUniverse() *Universe {
	nextID = 0
	deadCh := make(chan error, 1)
	return NewUniverse(&testRenderer{}, true, true, func(err error) { deadCh <- err }, Rect{W: 80, H: 24}, newTestPane)
}

func paneIDs(w *workspace) []int {
	ids := []int{}
	for _, n := range w.contents.collectPanes() {
		ids = append(ids, n.(*testPane).id)
	}
	return ids
}

func TestWorkspaceLifecycle(t *testing.T) {
	u := newTestUniverse()
	if len(u.workspaces) != 1 || u.workspaces[0].number != 1 {
		t.Fatalf("initial workspaces: %+v", u.Serialize())
	}
	u.NewWorkspace()
	if len(u.workspaces) != 2 || u.selectionIdx != 1 {
		t.Fatalf("after NewWorkspace: %s", u.Serialize())
	}
	if u.workspaces[1].number != 2 {
		t.Fatalf("expected number 2")
	}
	u.NewWorkspace()
	if u.workspaces[2].number != 3 {
		t.Fatalf("expected number 3")
	}
	u.NextWorkspace()
	if u.selectionIdx != 0 {
		t.Fatalf("next should wrap to 0, got %d", u.selectionIdx)
	}
	u.PrevWorkspace()
	if u.selectionIdx != 2 {
		t.Fatalf("prev should wrap to 2, got %d", u.selectionIdx)
	}
	u.SelectWorkspaceNumber(2)
	if u.selectionIdx != 1 {
		t.Fatalf("select 2 gave idx %d", u.selectionIdx)
	}
	u.SelectWorkspaceNumber(99)
	if u.selectionIdx != 1 {
		t.Fatalf("invalid select changed idx")
	}
}

func TestMoveWorkspaceReorder(t *testing.T) {
	u := newTestUniverse()
	u.NewWorkspace()
	u.NewWorkspace()
	// workspaces 1,2,3; active 3
	u.MoveWorkspace(Left)
	// window 3 swapped with 2: order should be 1(ws1), 2(old3), 3(old2)
	if len(u.workspaces) != 3 {
		t.Fatal("wrong count")
	}
	for i, w := range u.workspaces {
		if w.number != i+1 {
			t.Fatalf("not sorted: %s", u.Serialize())
		}
	}
	if u.selectionIdx != 1 {
		t.Fatalf("expected idx 1, got %d", u.selectionIdx)
	}
	// move ws2 (at idx1) left across ws1: it takes number 1, ws1 gets 2
	u.MoveWorkspace(Left)
	if u.workspaces[0].number != 1 || u.workspaces[1].number != 2 {
		t.Fatalf("expected sorted numbers 1,2: got idx0=%d idx1=%d", u.workspaces[0].number, u.workspaces[1].number)
	}
	if u.selectionIdx != 0 {
		t.Fatalf("expected idx 0, got %d", u.selectionIdx)
	}
	before := u.Serialize()
	u.MoveWorkspace(Left)
	if u.Serialize() != before {
		t.Fatalf("move at edge should be no-op: %s vs %s", before, u.Serialize())
	}
}

func TestMovePaneToNewWorkspace(t *testing.T) {
	u := newTestUniverse()
	u.AddPane()
	u.AddPane()
	// active workspace has 3 panes; selected is last
	idsBefore := paneIDs(u.workspaces[0])
	if len(idsBefore) != 3 {
		t.Fatalf("expected 3 panes, got %v", idsBefore)
	}
	selectedID := idsBefore[2]
	u.MovePaneToNewWorkspace()
	if len(u.workspaces) != 2 {
		t.Fatalf("expected 2 workspaces, got %s", u.Serialize())
	}
	if u.selectionIdx != 0 {
		t.Fatalf("focus should stay in source workspace, got %d", u.selectionIdx)
	}
	if got := paneIDs(u.workspaces[0]); len(got) != 2 {
		t.Fatalf("source should have 2 panes, got %v", got)
	}
	if _, ok := u.findWorkspaceByNumber(2); !ok {
		t.Fatalf("expected workspace 2: %s", u.Serialize())
	}
	idx2, _ := u.findWorkspaceByNumber(2)
	ids2 := paneIDs(u.workspaces[idx2])
	if len(ids2) != 1 || ids2[0] != selectedID {
		t.Fatalf("moved workspace should contain pane %d, got %v", selectedID, ids2)
	}
	if p := u.getSelectedNode(); p == nil {
		t.Fatal("source should have selection")
	}
}

func TestMovePaneToExistingRespawn(t *testing.T) {
	u := newTestUniverse()
	u.NewWorkspace()
	// active workspace 2; move its only pane to workspace 1
	u.MovePaneToWorkspace(1)
	if len(u.workspaces) != 2 {
		t.Fatalf("workspace count changed: %s", u.Serialize())
	}
	if u.selectionIdx != 1 {
		t.Fatalf("focus should stay in source workspace 2, got %d", u.selectionIdx)
	}
	// source workspace 2 must have been respawned with a fresh pane
	if got := paneIDs(u.workspaces[1]); len(got) != 1 {
		t.Fatalf("source should respawn shell, got %v", got)
	}
	// destination workspace 1 now has 2 panes
	if got := paneIDs(u.workspaces[0]); len(got) != 2 {
		t.Fatalf("destination should have 2 panes, got %v", got)
	}
	// moving to nonexistent / same workspace no-op
	before := u.Serialize()
	u.MovePaneToWorkspace(9)
	u.MovePaneToWorkspace(2)
	if u.Serialize() != before {
		t.Fatalf("no-op move changed state: %s vs %s", before, u.Serialize())
	}
}

func TestPromptMovePane(t *testing.T) {
	u := newTestUniverse()
	u.AddPane()
	u.NewWorkspace() // workspace 2, active
	// need a pane in ws2; it has one
	u.RequestMovePaneToWorkspace()
	if !u.IsPrompting() {
		t.Fatal("expected prompt")
	}
	if len(u.prompt.candidates) != 1 || u.prompt.candidates[0] != 1 {
		t.Fatalf("candidates: %v", u.prompt.candidates)
	}
	u.HandlePromptEvent(ecma48.Output{Parsed: ecma48.CtrlChar{Char: 'M'}})
	if u.IsPrompting() {
		t.Fatal("prompt should close")
	}
	if len(u.workspaces) != 2 {
		t.Fatal("count changed")
	}
	// ws1 had 2 panes + 1 moved = 3; ws2 respawned 1
	if len(paneIDs(u.workspaces[0])) != 3 {
		t.Fatalf("dest panes: %v", paneIDs(u.workspaces[0]))
	}
	if len(paneIDs(u.workspaces[1])) != 1 {
		t.Fatalf("source panes: %v", paneIDs(u.workspaces[1]))
	}
	// escape cancels
	u.RequestMovePaneToWorkspace()
	u.HandlePromptEvent(ecma48.Output{Parsed: ecma48.Esc{}})
	if u.IsPrompting() {
		t.Fatal("esc should cancel")
	}
}

func TestKillWorkspaceConfirm(t *testing.T) {
	u := newTestUniverse()
	u.NewWorkspace()
	u.NewWorkspace()
	// active ws3
	u.RequestKillWorkspace()
	if !u.IsPrompting() {
		t.Fatal("expected confirm prompt")
	}
	// 'n' cancels
	u.HandlePromptEvent(ecma48.Output{Parsed: ecma48.Char{Rune: 'n'}})
	if u.IsPrompting() || len(u.workspaces) != 3 {
		t.Fatal("n should cancel")
	}
	u.RequestKillWorkspace()
	u.HandlePromptEvent(ecma48.Output{Parsed: ecma48.Char{Rune: 'y'}})
	if len(u.workspaces) != 2 {
		t.Fatalf("expected 2 workspaces: %s", u.Serialize())
	}
	// killed active ws3; focus should clamp to idx1 (ws2)
	if u.selectionIdx != 1 || u.workspaces[1].number != 2 {
		t.Fatalf("expected focus on ws2: %s", u.Serialize())
	}
	// verifying killed pane marked dead
	// create fresh workspace -> lowest free should be 3
	u.NewWorkspace()
	if _, ok := u.findWorkspaceByNumber(3); !ok {
		t.Fatalf("expected reused number 3: %s", u.Serialize())
	}
}

func TestPromotePanes(t *testing.T) {
	u := newTestUniverse()
	u.AddPane()
	u.AddPane() // 3 panes, selected index 2
	selected := u.getSelectedNode().(*testPane)
	u.PromotePanes()
	if len(u.workspaces) != 3 {
		t.Fatalf("expected 3 workspaces: %s", u.Serialize())
	}
	for i, w := range u.workspaces {
		if w.number != i+1 {
			t.Fatalf("numbers wrong: %s", u.Serialize())
		}
		if len(paneIDs(w)) != 1 {
			t.Fatalf("workspace should hold 1 pane: %s", u.Serialize())
		}
	}
	if got := u.getSelectedNode(); got != selected {
		t.Fatalf("focus should be on old selected pane")
	}
	// single pane promote no-op
	before := u.Serialize()
	u.PromotePanes()
	if u.Serialize() != before {
		t.Fatalf("promote single pane should be no-op")
	}
}

func TestPaneDeathClosesWorkspace(t *testing.T) {
	u := newTestUniverse()
	u.NewWorkspace() // ws2 active
	// simulate pane death in active ws2
	p := u.getSelectedNode().(*testPane)
	p.dead = true
	p.death(nil)
	// handleChildDeath calls into split -> workspaceDied; may need wait? synchronous call chain
	if len(u.workspaces) != 1 {
		t.Fatalf("expected ws closed on last pane death: %s", u.Serialize())
	}
	if u.selectionIdx != 0 {
		t.Fatalf("selection idx: %d", u.selectionIdx)
	}
	// last workspace death ends universe
	last := u.getSelectedNode().(*testPane)
	last.dead = true
	last.death(nil)
	if len(u.workspaces) != 0 {
		t.Fatalf("expected no workspaces: %s", u.Serialize())
	}
}

func TestStatusBarClick(t *testing.T) {
	u := newTestUniverse()
	u.NewWorkspace()
	u.NewWorkspace()
	u.SelectWorkspaceNumber(1) // back to idx0, gated active
	if len(u.statusTabs) != 3 {
		t.Fatalf("tabs: %+v", u.statusTabs)
	}
	tab := u.statusTabs[2]
	if !u.SelectWorkspaceAtCoords(tab.x0, u.contentRect().H+1) {
		t.Fatal("click not handled")
	}
	if u.selectionIdx != 2 {
		t.Fatalf("click select idx %d", u.selectionIdx)
	}
	// click blank status row is swallowed
	if !u.SelectWorkspaceAtCoords(0, u.contentRect().H+1) {
		t.Fatal("blank status click not handled")
	}
}

func TestTitleAndCwdInheritance(t *testing.T) {
	u := newTestUniverse()
	orig := u.getSelectedNode().(*testPane)
	orig.cwd = "/tmp/foo"
	orig.title = "vim"
	u.refreshTitlesLocked()
	if u.workspaces[0].title != "vim" {
		t.Fatalf("title %q", u.workspaces[0].title)
	}
	if got := u.workspaces[0].label(); got != "1:vim" {
		t.Fatalf("label %q", got)
	}
	u.NewWorkspace()
	// new pane should inherit cwd
	np := u.getSelectedNode().(*testPane)
	if np.cwd != "/tmp/foo" {
		t.Fatalf("expected inherited cwd, got %q", np.cwd)
	}
	u.AddPane()
	np2 := u.getSelectedNode().(*testPane)
	if np2.cwd != "/tmp/foo" {
		t.Fatalf("split pane should inherit cwd, got %q", np2.cwd)
	}
}

func TestStatusBarSessionClockAndClick(t *testing.T) {
	u := newTestUniverse()
	u.helpBar = false
	u.hostname = "host"
	u.now = func() time.Time { return time.Date(2026, 12, 27, 3, 5, 0, 0, time.UTC) }
	u.SetRenderRect(0, 0, 80, 24)
	u.SetSessionName("main")

	r := u.renderer.(*testRenderer)
	row := r.row(23, 0, 80)
	if !strings.HasPrefix(row, "[main] ") {
		t.Fatalf("missing session label: %q", row)
	}
	right := "host 03:05 2026-12-27"
	if !strings.HasSuffix(row, right) {
		t.Fatalf("missing right info %q in %q", right, row)
	}
	if !strings.Contains(row, "1:p1*") {
		t.Fatalf("missing active workspace tab: %q", row)
	}
	// Session label and right info are not clickable tabs.
	for _, tab := range u.statusTabs {
		if tab.x0 < len("[main] ") || tab.x1 >= 80-len(right) {
			t.Fatalf("tab outside middle area: %+v row=%q", tab, row)
		}
	}
	if !u.SelectWorkspaceAtCoords(1, 23) {
		t.Fatal("session label click should be consumed")
	}
	if u.selectionIdx != 0 {
		t.Fatalf("session label click changed workspace: %d", u.selectionIdx)
	}

	u.now = func() time.Time { return time.Date(2026, 12, 27, 3, 6, 0, 0, time.UTC) }
	u.RefreshStatusClock()
	row = r.row(23, 0, 80)
	if !strings.HasSuffix(row, "host 03:06 2026-12-27") {
		t.Fatalf("clock did not refresh: %q", row)
	}
}

func TestStatusBarCapsAndTruncation(t *testing.T) {
	u := newTestUniverse()
	u.helpBar = false
	u.hostname = strings.Repeat("h", 60)
	u.now = func() time.Time { return time.Date(2026, 12, 27, 3, 5, 0, 0, time.UTC) }
	u.SetSessionName(strings.Repeat("s", 20))
	u.SetRenderRect(0, 0, 80, 24)

	r := u.renderer.(*testRenderer)
	row := r.row(23, 0, 80)
	left := []rune(row)[:10]
	if string(left) != "[ssssss..." {
		t.Fatalf("left cap wrong: %q", string(left))
	}
	rightRaw := "[3] " + strings.Repeat("h", 60) + " 03:05 2026-12-27"
	expectedRight := string([]rune(rightRaw)[:37]) + "..."
	if got := string([]rune(row)[40:]); got != expectedRight {
		t.Fatalf("right cap wrong: %q", got)
	}

	// Extremely narrow: right takes what it can, left is truncated to leftover.
	u.SetRenderRect(0, 0, 35, 24)
	row = r.row(23, 0, 35)
	if len([]rune(row)) != 35 {
		t.Fatalf("narrow row width %d", len([]rune(row)))
	}
	if !strings.HasSuffix(row, "...") {
		t.Fatalf("narrow right not truncated: %q", row)
	}
}

func TestStatusBarOverflowMarkers(t *testing.T) {
	entries := []statusTabEntry{
		{number: 1, label: "1:aaa"},
		{number: 2, label: "2:bbb"},
		{number: 3, label: "3:ccc"},
		{number: 4, label: "4:ddd"},
		{number: 5, label: "5:eee"},
	}
	lo, hi, lm, rm, labels := layoutStatusTabs(entries, 2, 11)
	if hi-lo+1 >= len(entries) {
		t.Fatalf("expected clipping: lo=%d hi=%d", lo, hi)
	}
	if !lm || !rm {
		t.Fatalf("expected both markers: lm=%v rm=%v", lm, rm)
	}
	if lo > 2 || hi < 2 {
		t.Fatalf("active tab not visible: %d..%d", lo, hi)
	}
	w := 0
	if lm {
		w++
	}
	if rm {
		w++
	}
	for i := lo; i <= hi; i++ {
		w += runeLen(labels[i])
		if i > lo {
			w++
		}
	}
	if w > 11 {
		t.Fatalf("layout exceeds avail: %d", w)
	}

	// The active tab alone gets truncated if it cannot fit.
	long := []statusTabEntry{
		{number: 1, label: "1:verylongname"},
		{number: 2, label: "2:otherlongname"},
	}
	lo, hi, _, _, labels = layoutStatusTabs(long, 0, 8)
	if lo != 0 || hi != 0 || !strings.HasSuffix(labels[0], "...") || runeLen(labels[0]) > 7 {
		t.Fatalf("expected truncated active tab: %d..%d %q", lo, hi, labels[0])
	}
}

func TestStatusBarShowsMarkersInRow(t *testing.T) {
	u := newTestUniverse()
	u.helpBar = false
	u.hostname = "h"
	u.now = func() time.Time { return time.Date(2026, 12, 27, 3, 5, 0, 0, time.UTC) }
	u.SetSessionName("s")
	for i := 0; i < 7; i++ {
		u.NewWorkspace()
	}
	u.SelectWorkspaceNumber(4)
	u.SetRenderRect(0, 0, 45, 24)

	r := u.renderer.(*testRenderer)
	row := r.row(23, 0, 45)
	if !strings.Contains(row, "<") || !strings.Contains(row, ">") {
		t.Fatalf("expected overflow markers: %q", row)
	}
	if !strings.Contains(row, "4:") || !strings.Contains(row, "*") {
		t.Fatalf("expected active workspace visible: %q", row)
	}
}

func TestStatusBarLayoutIndicatorAndCycle(t *testing.T) {
	u := newTestUniverse()
	u.helpBar = false
	u.hostname = "host"
	u.now = func() time.Time { return time.Date(2026, 12, 27, 3, 5, 0, 0, time.UTC) }
	u.SetSessionName("s")
	u.SetRenderRect(0, 0, 80, 24)
	r := u.renderer.(*testRenderer)

	row := r.row(23, 0, 80)
	if !strings.Contains(row, "[3] host 03:05 2026-12-27") {
		t.Fatalf("missing i3 indicator: %q", row)
	}
	u.CycleLayout()
	row = r.row(23, 0, 80)
	if !strings.Contains(row, "[d] host 03:05 2026-12-27") {
		t.Fatalf("missing dwindle indicator: %q", row)
	}
	u.CycleLayout()
	row = r.row(23, 0, 80)
	if !strings.Contains(row, "[b] host 03:05 2026-12-27") {
		t.Fatalf("missing bsp indicator: %q", row)
	}
	u.CycleLayout()
	row = r.row(23, 0, 80)
	if !strings.Contains(row, "[3] host 03:05 2026-12-27") {
		t.Fatalf("missing wrapped i3 indicator: %q", row)
	}
}

func TestCycleLayoutRetilePreservesPanesAndSelection(t *testing.T) {
	u := newTestUniverse()
	u.AddPane()
	u.AddPane() // three panes
	before := paneIDs(u.workspaces[0])
	selected := u.getSelectedNode()
	if selected == nil {
		t.Fatal("no selection")
	}
	u.CycleLayout() // dwindle
	if u.workspaces[0].layout != LayoutDwindle {
		t.Fatalf("expected dwindle layout")
	}
	after := paneIDs(u.workspaces[0])
	if len(after) != len(before) {
		t.Fatalf("panes changed: %v -> %v", before, after)
	}
	if u.getSelectedNode() != selected {
		t.Fatal("selection not preserved")
	}
	root := u.workspaces[0].contents
	if len(root.elements) != 2 {
		t.Fatalf("dwindle root should be binary: %s", u.workspaces[0].serialize())
	}
	if _, ok := root.elements[1].contents.(*split); !ok {
		t.Fatalf("dwindle tree should nest the later panes: %s", u.workspaces[0].serialize())
	}

	u.CycleLayout() // bsp
	if u.workspaces[0].layout != LayoutBSP {
		t.Fatal("expected bsp layout")
	}
	if u.getSelectedNode() != selected {
		t.Fatal("selection not preserved across bsp")
	}
	root = u.workspaces[0].contents
	if len(root.elements) != 2 || root.verticallyStacked {
		t.Fatalf("bsp root should be horizontal binary: %s", u.workspaces[0].serialize())
	}
	sub, ok := root.elements[1].contents.(*split)
	if !ok || !sub.verticallyStacked || len(sub.elements) != 2 {
		t.Fatalf("bsp second level should be vertical binary: %s", u.workspaces[0].serialize())
	}

	u.CycleLayout() // i3
	if u.workspaces[0].layout != LayoutI3 {
		t.Fatal("expected i3 layout")
	}
	root = u.workspaces[0].contents
	if root.verticallyStacked || len(root.elements) != 3 {
		t.Fatalf("i3 should flatten into one horizontal row: %s", u.workspaces[0].serialize())
	}
}

func TestDefaultLayoutAddPane(t *testing.T) {
	u := newTestUniverse()
	u.SetDefaultLayout(LayoutBSP)
	u.NewWorkspace()
	if u.workspaces[1].layout != LayoutBSP {
		t.Fatal("new workspace should inherit default layout")
	}
	u.AddPane()
	u.AddPane()
	root := u.workspaces[1].contents
	if len(root.elements) != 2 || root.verticallyStacked {
		t.Fatalf("bsp root: %s", u.workspaces[1].serialize())
	}
	sub, ok := root.elements[1].contents.(*split)
	if !ok || !sub.verticallyStacked {
		t.Fatalf("bsp depth1 should be vertical: %s", u.workspaces[1].serialize())
	}
}

func TestParseLayoutAndIndicators(t *testing.T) {
	cases := []struct {
		in   string
		want Layout
		ind  string
	}{
		{"", LayoutI3, "[3]"},
		{"i3", LayoutI3, "[3]"},
		{"dwindle", LayoutDwindle, "[d]"},
		{"Dwindle", LayoutDwindle, "[d]"},
		{"bsp", LayoutBSP, "[b]"},
	}
	for _, tc := range cases {
		got, err := ParseLayout(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ParseLayout(%q) = %v, %v", tc.in, got, err)
		}
		if got.Indicator() != tc.ind {
			t.Fatalf("indicator for %v = %q", got, got.Indicator())
		}
	}
	if _, err := ParseLayout("unknown"); err == nil {
		t.Fatal("expected error for unknown layout")
	}
}
