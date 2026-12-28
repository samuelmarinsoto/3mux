package wm

import "testing"

func TestMousePaneMoveSwap(t *testing.T) {
	u := newTestUniverse()
	u.helpBar = false
	u.SetRenderRect(0, 0, 80, 24)
	u.AddPane()
	w := u.workspaces[0]
	root := w.contents
	if len(root.elements) != 2 {
		t.Fatalf("expected two panes: %s", w.serialize())
	}
	p0 := root.elements[0].contents
	p1 := root.elements[1].contents
	r0 := p0.GetRenderRect()
	r1 := p1.GetRenderRect()
	x0, y0 := r0.X+r0.W/2, r0.Y+r0.H/2
	x1, y1 := r1.X+r1.W/2, r1.Y+r1.H/2

	if !u.BeginPaneDrag(x0, y0, true) {
		t.Fatal("begin move drag failed")
	}
	if !u.UpdatePaneDrag(x1, y1) {
		t.Fatal("update move drag failed")
	}
	if !u.EndPaneDrag(x1, y1) {
		t.Fatal("end move drag failed")
	}
	if root.elements[0].contents != p1 || root.elements[1].contents != p0 {
		t.Fatalf("panes were not swapped: %s", w.serialize())
	}
	if u.getSelectedNode() != p0 {
		t.Fatal("selection should follow the moved pane")
	}
	if r := p0.GetRenderRect(); r != r1 {
		t.Fatalf("moved pane rect = %+v, want %+v", r, r1)
	}
}

func TestMousePaneResize(t *testing.T) {
	u := newTestUniverse()
	u.helpBar = false
	u.SetRenderRect(0, 0, 80, 24)
	u.AddPane()
	w := u.workspaces[0]
	root := w.contents
	if len(root.elements) != 2 || root.verticallyStacked {
		t.Fatalf("expected horizontal split: %s", w.serialize())
	}
	r0 := root.elements[0].contents.GetRenderRect()
	x0, y0 := r0.X+r0.W/2, r0.Y+r0.H/2
	before0 := root.elements[0].size
	before1 := root.elements[1].size

	if !u.BeginPaneDrag(x0, y0, false) {
		t.Fatal("begin resize drag failed")
	}
	if !u.UpdatePaneDrag(x0+8, y0) {
		t.Fatal("update resize drag failed")
	}
	if !u.EndPaneDrag(x0+8, y0) {
		t.Fatal("end resize drag failed")
	}
	if root.elements[0].size <= before0 {
		t.Fatalf("left pane did not grow: %v -> %v", before0, root.elements[0].size)
	}
	if root.elements[1].size >= before1 {
		t.Fatalf("right pane did not shrink: %v -> %v", before1, root.elements[1].size)
	}
	if sum := root.elements[0].size + root.elements[1].size; sum < 0.999 || sum > 1.001 {
		t.Fatalf("sizes not normalized: %v", sum)
	}

	// Vertical resize on a stacked split.
	u.NewWorkspace()
	u.CycleLayout()
	u.AddPaneTmux(true)
	root = u.workspaces[1].contents
	if len(root.elements) != 2 || !root.verticallyStacked {
		t.Fatalf("expected vertical split: %s", u.workspaces[1].serialize())
	}
	rTop := root.elements[0].contents.GetRenderRect()
	xt, yt := rTop.X+rTop.W/2, rTop.Y+rTop.H/2
	beforeTop := root.elements[0].size
	if !u.BeginPaneDrag(xt, yt, false) || !u.UpdatePaneDrag(xt, yt+5) {
		t.Fatal("vertical resize drag failed")
	}
	u.EndPaneDrag(xt, yt+5)
	if root.elements[0].size <= beforeTop {
		t.Fatalf("top pane did not grow: %v -> %v", beforeTop, root.elements[0].size)
	}
}
