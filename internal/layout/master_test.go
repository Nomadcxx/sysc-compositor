package layout

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// masterStrip is 1000x600 with a gap of 10, windows 1 to n and window 1 focused.
// The two columns have 970 between them.
func masterStrip(t *testing.T, n int) *Workspace {
	t.Helper()
	w := NewWorkspace(Bounds{Width: 1000, Height: 600}, 400, 10)
	w.SetMode(ModeMaster, 0.5)
	for id := 1; id <= n; id++ {
		w.AddWindow(uint64(id))
	}
	w.FocusWindow(1)
	return w
}

func wantOrder(t *testing.T, w *Workspace, step string, want ...uint64) {
	t.Helper()
	if got := w.WindowOrder(); !slices.Equal(got, want) {
		t.Errorf("%s: order %v, want %v", step, got, want)
	}
}

func wantBounds(t *testing.T, w *Workspace, step string, id uint64, want Bounds) {
	t.Helper()
	p, _ := w.Placement(id)
	if got := (Bounds{X: p.X, Y: p.Y, Width: p.Width, Height: p.Height}); got != want {
		t.Errorf("%s: window %d at %+v, want %+v", step, id, got, want)
	}
}

func wantMasterFocus(t *testing.T, w *Workspace, step string, want uint64) {
	t.Helper()
	if got, _ := w.FocusedWindow(); got != want {
		t.Errorf("%s: window %d has the focus, want %d", step, got, want)
	}
}

func TestMasterPlacesOneWindowBesideAStack(t *testing.T) {
	w := masterStrip(t, 1)
	wantBounds(t, w, "one", 1, Bounds{X: 10, Y: 10, Width: 980, Height: 580})
	w = masterStrip(t, 3)
	wantBounds(t, w, "master", 1, Bounds{X: 10, Y: 10, Width: 485, Height: 580})
	wantBounds(t, w, "stack", 2, Bounds{X: 505, Y: 10, Width: 485, Height: 285})
	wantBounds(t, w, "stack", 3, Bounds{X: 505, Y: 305, Width: 485, Height: 285})
	w.RemoveWindow(1)
	wantOrder(t, w, "master closed", 2, 3)
	wantBounds(t, w, "master closed", 2, Bounds{X: 10, Y: 10, Width: 485, Height: 580})
	w.RemoveWindow(3)
	wantBounds(t, w, "last one", 2, Bounds{X: 10, Y: 10, Width: 980, Height: 580})
}

func TestMasterFocusAndMove(t *testing.T) {
	w := masterStrip(t, 3)
	w.FocusRight()
	w.FocusWindowBottom()
	wantMasterFocus(t, w, "right and down", 3)
	w.FocusLeft()
	wantMasterFocus(t, w, "left", 1)
	w.FocusRight()
	wantMasterFocus(t, w, "right again", 3)
	if !w.MoveLeft() {
		t.Error("the stack window did not move to the master area")
	}
	wantOrder(t, w, "moved left", 3, 2, 1)
	wantMasterFocus(t, w, "moved left", 3)
	if w.MoveLeft() {
		t.Error("the master moved further left")
	}
	w.MoveLast()
	wantOrder(t, w, "moved last", 1, 2, 3)
	w.MoveWindowUp()
	wantOrder(t, w, "moved up", 1, 3, 2)
	w.MoveColumnToIndex(1)
	wantOrder(t, w, "moved to index 1", 3, 1, 2)
}

func TestMasterResize(t *testing.T) {
	w := masterStrip(t, 3)
	w.SetColumnWidth(SizeChange{Proportion: 10, Relative: true})
	p, _ := w.Placement(1)
	if p.Width != 584 {
		t.Errorf("master width %d, want 584", p.Width)
	}
	w.FocusWindow(2)
	w.SetColumnWidth(SizeChange{Proportion: 50})
	wantBounds(t, w, "stack at half", 1, Bounds{X: 10, Y: 10, Width: 485, Height: 580})
	w.ResizeWindow(2, 405, 10, 585, 285, ResizeOptions{ResizeWidth: true, AnchorRight: true})
	wantBounds(t, w, "dragged", 1, Bounds{X: 10, Y: 10, Width: 385, Height: 580})
	wantBounds(t, w, "dragged", 2, Bounds{X: 405, Y: 10, Width: 585, Height: 285})
	w.SetWindowHeight(2, SizeChange{Fixed: 100})
	wantBounds(t, w, "shorter", 3, Bounds{X: 405, Y: 120, Width: 585, Height: 470})
	w.SetWindowHeight(3, SizeChange{Fixed: 100})
	wantBounds(t, w, "no gap at the bottom", 3, Bounds{X: 405, Y: 305, Width: 585, Height: 285})
	w.SetColumnWidth(SizeChange{Proportion: 500})
	if p, _ := w.Placement(1); p.Width < 40 {
		t.Errorf("the master area went down to %d", p.Width)
	}
}

func TestMasterCount(t *testing.T) {
	w := masterStrip(t, 4)
	w.SetMasterCount(2)
	wantBounds(t, w, "two", 2, Bounds{X: 10, Y: 305, Width: 485, Height: 285})
	wantBounds(t, w, "two", 3, Bounds{X: 505, Y: 10, Width: 485, Height: 285})
	w.SetMasterCount(0)
	if w.MasterCount() != 1 {
		t.Errorf("count %d, want at least 1", w.MasterCount())
	}
	w.SetMasterCount(4)
	wantBounds(t, w, "no stack", 1, Bounds{X: 10, Y: 10, Width: 980, Height: 137})
}

// TestMasterFullscreenComesBackToItsPlace, and the others fill the space
// while it is away.
func TestMasterFullscreenComesBackToItsPlace(t *testing.T) {
	for name, states := range map[string][2]func(*Workspace) bool{
		"fullscreen": {func(w *Workspace) bool { return w.SetFullscreen(1, true) }, func(w *Workspace) bool { return w.SetFullscreen(1, false) }},
		"to edges":   {func(w *Workspace) bool { return w.SetMaximized(1, true) }, func(w *Workspace) bool { return w.SetMaximized(1, false) }},
		"column":     {(*Workspace).ToggleMaximizeColumn, (*Workspace).ToggleMaximizeColumn},
	} {
		w := masterStrip(t, 3)
		if !states[0](w) {
			t.Fatalf("%s: refused", name)
		}
		wantMasterFocus(t, w, name, 1)
		want := Bounds{Width: 1000, Height: 600}
		if name == "column" {
			want = Bounds{X: 10, Y: 10, Width: 980, Height: 580}
		}
		wantBounds(t, w, name, 1, want)
		w.FocusLeft()
		w.FocusLeft()
		wantMasterFocus(t, w, name+" left", 2)
		wantBounds(t, w, name+" left", 2, Bounds{X: 10, Y: 10, Width: 485, Height: 580})
		if p, _ := w.Placement(1); p.X < 1000 {
			t.Errorf("%s: the window that lost the focus is still in view at %d", name, p.X)
		}
		w.FocusWindow(1)
		if !states[1](w) {
			t.Fatalf("%s: would not end", name)
		}
		wantOrder(t, w, name+" ended", 1, 2, 3)
		wantMasterFocus(t, w, name+" ended", 1)
		wantBounds(t, w, name+" ended", 1, Bounds{X: 10, Y: 10, Width: 485, Height: 580})
	}
}

func TestMasterDrop(t *testing.T) {
	drop := func(id uint64, x, y float64) *Workspace {
		w := masterStrip(t, 3)
		w.MoveWindowToPosition(w, id, w.InsertionPositionAt(x, y))
		return w
	}
	wantOrder(t, drop(3, 100, 20), "onto the master", 3, 1, 2)
	wantOrder(t, drop(3, 100, 580), "under the master", 3, 1, 2)
	wantOrder(t, drop(1, 700, 20), "onto the stack", 2, 1, 3)
	wantOrder(t, drop(1, 700, 580), "under the stack", 2, 3, 1)
	wantOrder(t, drop(2, 700, 580), "within the stack", 1, 3, 2)
	one := masterStrip(t, 1)
	other := NewWorkspace(Bounds{Width: 1000, Height: 600}, 400, 10)
	other.AddWindow(9)
	other.MoveWindowToPosition(one, 9, one.InsertionPositionAt(900, 300))
	wantOrder(t, one, "right of a lone window", 1, 9)
}

func TestMasterFloatsAndReturns(t *testing.T) {
	w := masterStrip(t, 3)
	w.SetWindowFloating(1, true, Bounds{})
	wantBounds(t, w, "floated", 2, Bounds{X: 10, Y: 10, Width: 485, Height: 580})
	w.SetWindowFloating(1, false, Bounds{})
	wantOrder(t, w, "back", 1, 2, 3)
	wantMasterFocus(t, w, "back", 1)
}

func TestSwitchingModes(t *testing.T) {
	w := NewWorkspace(Bounds{Width: 1000, Height: 600}, 400, 10)
	for id := uint64(1); id <= 4; id++ {
		w.AddWindow(id)
	}
	w.ConsumeOrExpelWindowLeft(nil)
	w.SetColumnDisplay(ColumnDisplayTabbed)
	w.SetMode(ModeMaster, 0.5)
	wantOrder(t, w, "master", 1, 2, 3, 4)
	wantMasterFocus(t, w, "master", 4)
	for _, p := range w.Placements() {
		if !p.Visible {
			t.Errorf("window %d is hidden", p.ID)
		}
	}
	w.SetMode(ModeScrolling, 0.5)
	wantMasterFocus(t, w, "scrolling", 4)
	for index, p := range w.Placements() {
		if int(p.Column) != index || p.Width != 400 {
			t.Errorf("scrolling: %+v", p)
		}
	}
}

// TestMasterMovesBetweenWorkspaces of either mode, with its fullscreen state.
func TestMasterMovesBetweenWorkspaces(t *testing.T) {
	w := masterStrip(t, 3)
	w.FocusWindow(3)
	scrolling := NewWorkspace(Bounds{Width: 1000, Height: 600}, 400, 10)
	if ids := w.FocusedColumnWindowIDs(); !slices.Equal(ids, []uint64{3}) {
		t.Errorf("the column to move is %v", ids)
	}
	w.MoveFocusedColumnTo(scrolling)
	wantOrder(t, w, "left", 1, 2)
	wantOrder(t, scrolling, "moved", 3)
	scrolling.SetFullscreen(3, true)
	scrolling.MoveWindowTo(w, 3)
	if !w.IsFullscreen(3) {
		t.Error("it is not fullscreen any more")
	}
	w.SetFullscreen(3, false)
	if got := w.WindowOrder(); len(got) != 3 || got[0] != 1 {
		t.Errorf("order %v", got)
	}
}

func TestMasterIgnoresColumnActions(t *testing.T)  { ignoresColumnActions(t, masterStrip(t, 3)) }
func TestDwindleIgnoresColumnActions(t *testing.T) { ignoresColumnActions(t, dwindleStrip(t, 3)) }

func ignoresColumnActions(t *testing.T, w *Workspace) {
	t.Helper()
	for name, action := range map[string]func() bool{
		"consume": w.ConsumeWindowIntoColumn, "expel": w.ExpelWindowFromColumn, "tabbed": w.ToggleColumnTabbedDisplay,
		"consume or expel": func() bool { return w.ConsumeOrExpelWindowRight(nil) },
		"center":           w.CenterColumn, "center visible": w.CenterVisibleColumns, "expand": w.ExpandColumnToAvailableWidth,
		"scroll": func() bool { return w.ScrollBy(50) }, "view": func() bool { return w.SetViewOffset(50) },
	} {
		if action() {
			t.Errorf("%s did something", name)
		}
	}
	wantOrder(t, w, "after them", 1, 2, 3)
}

// TestMasterHoldsAfterAnyActions: whatever is done, no window is lost, the
// tiled ones fill the area without overlapping and one keeps the focus.
func TestMasterHoldsAfterAnyActions(t *testing.T)  { holdsAfterAnyActions(t, ModeMaster) }
func TestDwindleHoldsAfterAnyActions(t *testing.T) { holdsAfterAnyActions(t, ModeDwindle) }

func holdsAfterAnyActions(t *testing.T, mode Mode) {
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 1))
		area := Bounds{Width: 1000, Height: 600}
		w, other := NewWorkspace(area, 400, 10), NewWorkspace(area, 400, 10)
		w.SetMode(mode, 0.55)
		alive := map[uint64]bool{}
		next := uint64(1)
		var log []int
		for range 60 {
			any := func() uint64 {
				order := append(w.WindowOrder(), 0)
				return order[r.IntN(len(order))]
			}
			id := any()
			action := r.IntN(28)
			log = append(log, action)
			switch action {
			case 0, 1, 2:
				if len(alive) < 8 {
					w.AddWindow(next)
					alive[next] = true
					next++
				}
			case 3:
				w.RemoveWindow(id)
				delete(alive, id)
			case 4:
				w.FocusWindow(id)
			case 5:
				w.FocusLeft()
			case 6:
				w.FocusRight()
			case 7:
				w.MoveLeft()
			case 8:
				w.MoveRight()
			case 9:
				w.MoveWindowDown()
				w.FocusWindowUp()
			case 10:
				w.SetFullscreen(id, r.IntN(2) == 0)
			case 11:
				w.SetMaximized(id, r.IntN(2) == 0)
			case 12:
				w.ToggleMaximizeColumn()
			case 13:
				w.SetWindowFloating(id, r.IntN(2) == 0, Bounds{})
			case 14:
				w.SetWindowWidth(id, SizeChange{Proportion: float64(r.IntN(80) - 40), Relative: true})
			case 15:
				w.SetWindowHeight(id, SizeChange{Fixed: 50 + r.IntN(600)})
			case 16:
				w.MoveWindowToPosition(w, id, w.InsertionPositionAt(float64(r.IntN(1000)), float64(r.IntN(600))))
			case 17:
				w.SetMasterCount(1 + r.IntN(3))
			case 18:
				w.SwapWindowLeft()
			case 19:
				w.MoveWindowTo(other, id)
				other.SetFullscreen(id, r.IntN(2) == 0)
				other.MoveWindowTo(w, id)
			case 20:
				w.SetMode(ModeScrolling, 0.55)
				w.ConsumeOrExpelWindowLeft(nil)
				w.ToggleColumnTabbedDisplay()
				w.SetMode(mode, 0.55)
			case 21:
				w.SwitchPresetColumnWidth(r.IntN(2) == 0)
			case 22:
				w.MoveFirst()
			case 23:
				w.MoveLast()
			case 24:
				w.AddWindowNextTo(next, id, false)
				if len(w.WindowOrder()) > len(alive) {
					alive[next] = true
					next++
				}
			case 25:
				w.MaximizeColumn(id)
			case 26:
				w.SettleView(float64(r.IntN(900)), r.IntN(2) == 0)
			case 27:
				w.FocusTiling()
			}
			checkMaster(t, w, area, alive)
			if t.Failed() {
				t.Fatalf("seed %d after %v", seed, log)
			}
		}
	}
}

func checkMaster(t *testing.T, w *Workspace, area Bounds, alive map[uint64]bool) {
	t.Helper()
	order := w.WindowOrder()
	if len(order) != len(alive) {
		t.Errorf("windows %v, want %d of them", order, len(alive))
	}
	for i, id := range order {
		if !alive[id] || slices.Contains(order[:i], id) {
			t.Errorf("windows %v", order)
		}
	}
	if _, ok := w.FocusedWindow(); !ok && len(order) > 0 {
		t.Error("no window has the focus")
	}
	var inView []Placement
	covered := 0
	for _, p := range w.Placements() {
		if p.Floating || p.X+p.Width <= area.X || p.X >= area.X+area.Width {
			continue
		}
		for _, q := range inView {
			if p.X < q.X+q.Width && q.X < p.X+p.Width && p.Y < q.Y+q.Height && q.Y < p.Y+p.Height {
				t.Errorf("%+v overlaps %+v", p, q)
			}
		}
		if p.X < 0 || p.Y < 0 || p.X+p.Width > area.Width || p.Y+p.Height > area.Height || p.Height < 1 {
			t.Errorf("%+v is not inside the area", p)
		}
		inView = append(inView, p)
		covered += (p.Width + 10) * (p.Height + 10)
	}
	tiled := 0
	for _, column := range w.columns {
		tiled += len(column.tiles)
	}
	full := len(inView) == 1 && inView[0].Width == area.Width
	if tiled > 0 && !full && covered < 990*590 {
		t.Errorf("only %d of the area is used: %+v", covered, inView)
	}
}

// TestMasterKeepsTheActiveWindow of a column that gets another without the focus.
func TestMasterKeepsTheActiveWindow(t *testing.T) {
	w := masterStrip(t, 3)
	w.SetWindowFloating(2, true, Bounds{})
	w.AddWindow(4) // the stack is 4, 3
	w.FocusWindow(3)
	w.FocusWindow(1)
	w.SetWindowFloating(2, false, Bounds{})
	wantOrder(t, w, "tiled again", 1, 2, 4, 3)
	wantMasterFocus(t, w, "tiled again", 1)
	w.FocusRight()
	wantMasterFocus(t, w, "right", 3)
}
