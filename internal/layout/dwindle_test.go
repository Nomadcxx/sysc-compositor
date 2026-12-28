package layout

import (
	"slices"
	"testing"
)

// dwindleStrip is 1010x610 with a gap of 10, windows 1 to n each opened from
// the one before, and window 1 focused. The windows have 990x590.
func dwindleStrip(t *testing.T, n int) *Workspace {
	t.Helper()
	w := NewWorkspace(Bounds{Width: 1010, Height: 610}, 400, 10)
	w.SetMode(ModeDwindle, DefaultMasterWidth)
	for id := 1; id <= n; id++ {
		w.AddWindow(uint64(id))
	}
	w.FocusWindow(1)
	return w
}

func TestDwindleSplitsTheFocusedWindow(t *testing.T) {
	w := dwindleStrip(t, 4)
	wantBounds(t, w, "spiral", 1, Bounds{X: 10, Y: 10, Width: 490, Height: 590})
	wantBounds(t, w, "spiral", 2, Bounds{X: 510, Y: 10, Width: 490, Height: 290})
	wantBounds(t, w, "spiral", 3, Bounds{X: 510, Y: 310, Width: 240, Height: 290})
	wantBounds(t, w, "spiral", 4, Bounds{X: 760, Y: 310, Width: 240, Height: 290})
	w.AddWindow(5)
	wantBounds(t, w, "from the first", 1, Bounds{X: 10, Y: 10, Width: 490, Height: 290})
	wantBounds(t, w, "from the first", 5, Bounds{X: 10, Y: 310, Width: 490, Height: 290})
	wantMasterFocus(t, w, "from the first", 5)
	w.RemoveWindow(5)
	w.RemoveWindow(2)
	wantBounds(t, w, "closed", 1, Bounds{X: 10, Y: 10, Width: 490, Height: 590})
	// The space is taller than wide now.
	wantBounds(t, w, "closed", 3, Bounds{X: 510, Y: 10, Width: 490, Height: 290})
	wantBounds(t, w, "closed", 4, Bounds{X: 510, Y: 310, Width: 490, Height: 290})
	w.AddWindowNextTo(6, 1, false)
	wantBounds(t, w, "next to the first", 6, Bounds{X: 10, Y: 310, Width: 490, Height: 290})
}

func TestDwindleFocusAndMoveByDirection(t *testing.T) {
	w := dwindleStrip(t, 4)
	for _, step := range []struct {
		name string
		move func() bool
		want uint64
	}{
		{"right", w.FocusRight, 2}, {"down", w.FocusWindowDown, 3}, {"right", w.FocusRight, 4},
		{"up", w.FocusWindowUp, 2}, {"left", w.FocusLeft, 1}, {"last", w.FocusLast, 4}, {"first", w.FocusFirst, 1},
		{"third", func() bool { return w.FocusColumn(3) }, 3},
		{"top", w.FocusWindowTop, 2}, {"bottom", w.FocusWindowBottom, 3},
	} {
		if !step.move() {
			t.Errorf("%s did nothing", step.name)
		}
		wantMasterFocus(t, w, step.name, step.want)
	}
	if w.FocusWindowDown() {
		t.Error("moved down from the bottom")
	}
	w.MoveLeft()
	wantOrder(t, w, "moved left", 3, 2, 1, 4)
	wantMasterFocus(t, w, "moved left", 3)
	if w.MoveLeft() || w.MoveWindowDown() {
		t.Error("moved past the edge")
	}
	w.MoveLast()
	wantOrder(t, w, "moved last", 4, 2, 1, 3)
	w.MoveWindowUp()
	wantOrder(t, w, "moved up", 4, 3, 1, 2)
	w.MoveColumnToIndex(3)
	wantOrder(t, w, "moved to index 3", 4, 1, 3, 2)
	wantBounds(t, w, "moved to index 3", 3, Bounds{X: 510, Y: 310, Width: 240, Height: 290})
}

func TestDwindleResize(t *testing.T) {
	w := dwindleStrip(t, 4)
	w.SetColumnWidth(SizeChange{Fixed: 590})
	wantBounds(t, w, "wider", 1, Bounds{X: 10, Y: 10, Width: 590, Height: 590})
	wantBounds(t, w, "wider", 2, Bounds{X: 610, Y: 10, Width: 390, Height: 290})
	w.SetColumnWidth(SizeChange{Proportion: 50})
	wantBounds(t, w, "half", 1, Bounds{X: 10, Y: 10, Width: 490, Height: 590})
	// The left edge of 3 is the border beside 1, and 4 keeps its width.
	w.ResizeWindow(3, 410, 310, 340, 290, ResizeOptions{ResizeWidth: true, AnchorRight: true})
	wantBounds(t, w, "left edge", 1, Bounds{X: 10, Y: 10, Width: 390, Height: 590})
	wantBounds(t, w, "left edge", 3, Bounds{X: 410, Y: 310, Width: 340, Height: 290})
	wantBounds(t, w, "left edge", 4, Bounds{X: 760, Y: 310, Width: 240, Height: 290})
	w.ResizeWindow(3, 410, 310, 290, 290, ResizeOptions{ResizeWidth: true})
	wantBounds(t, w, "right edge", 4, Bounds{X: 710, Y: 310, Width: 290, Height: 290})
	w.SetWindowHeight(3, SizeChange{Fixed: 390})
	wantBounds(t, w, "taller", 2, Bounds{X: 410, Y: 10, Width: 590, Height: 190})
	w.ResetWindowHeight(3)
	wantBounds(t, w, "reset", 2, Bounds{X: 410, Y: 10, Width: 590, Height: 290})
	if w.SetWindowHeight(1, SizeChange{Fixed: 100}) {
		t.Error("a window of the full height was resized")
	}
	w.SetWindowSizeHints(1, 600, 0, 0, 0)
	if p, _ := w.Placement(2); p.X != 620 {
		t.Errorf("window 2 at %d, want 620, past the least width of 1", p.X)
	}
}

func TestDwindleFullscreenComesBackToItsPlace(t *testing.T) {
	w := dwindleStrip(t, 4)
	w.FocusWindow(3)
	w.SetFullscreen(3, true)
	wantBounds(t, w, "fullscreen", 3, Bounds{Width: 1010, Height: 610})
	w.FocusLeft()
	wantBounds(t, w, "without it", 4, Bounds{X: 510, Y: 310, Width: 490, Height: 290})
	w.FocusWindow(3)
	w.SetFullscreen(3, false)
	w.FocusWindow(1)
	// Wide enough for the right side to split differently, had it been new.
	w.SetColumnWidth(SizeChange{Fixed: 300})
	before := w.Placements()
	w.FocusWindow(3)
	w.SetFullscreen(3, true)
	w.SetFullscreen(3, false)
	w.FocusWindow(1)
	for i, p := range w.Placements() {
		p.Active, before[i].Active = false, false
		if p != before[i] {
			t.Errorf("came back to %+v, was at %+v", p, before[i])
		}
	}
}

func TestDwindleDrop(t *testing.T) {
	drop := func(id uint64, x, y float64) *Workspace {
		w := dwindleStrip(t, 3)
		w.MoveWindowToPosition(w, id, w.InsertionPositionAt(x, y))
		wantMasterFocus(t, w, "dropped", id)
		return w
	}
	w := drop(3, 200, 50)
	wantOrder(t, w, "top of the first", 3, 1, 2)
	wantBounds(t, w, "top of the first", 1, Bounds{X: 10, Y: 310, Width: 490, Height: 290})
	wantOrder(t, drop(3, 200, 500), "bottom of the first", 1, 3, 2)
	wantOrder(t, drop(1, 600, 100), "left of the second", 1, 2, 3)
	wantOrder(t, drop(1, 900, 100), "right of the second", 2, 1, 3)
	wantOrder(t, drop(2, 600, 100), "onto itself", 1, 2, 3)
	w = dwindleStrip(t, 1)
	if got := w.InsertHintBounds(w.InsertionPositionAt(900, 300)); got != (Bounds{X: 505, Y: 10, Width: 495, Height: 590}) {
		t.Errorf("hint %+v", got)
	}
	other := NewWorkspace(Bounds{Width: 1010, Height: 610}, 400, 10)
	other.AddWindow(9)
	other.MoveWindowToPosition(w, 9, w.InsertionPositionAt(100, 300))
	wantOrder(t, w, "from another workspace", 9, 1)
}

// TestDwindleBetweenModes keeps the order and the focus, and a preview leaves
// the workspace alone.
func TestDwindleBetweenModes(t *testing.T) {
	w := dwindleStrip(t, 4)
	w.FocusWindow(3)
	before := w.Placements()
	preview := w.ForPreview()
	preview.AddWindow(9)
	preview.SetColumnWidth(SizeChange{Fixed: 100})
	if !slices.Equal(before, w.Placements()) {
		t.Error("the preview changed the workspace")
	}
	for _, mode := range []Mode{ModeMaster, ModeDwindle, ModeScrolling, ModeDwindle} {
		w.SetMode(mode, 0.5)
		wantOrder(t, w, "switched", 1, 2, 3, 4)
		wantMasterFocus(t, w, "switched", 3)
	}
	if !slices.Equal(before, w.Placements()) {
		t.Errorf("got %+v, want %+v", w.Placements(), before)
	}
}
