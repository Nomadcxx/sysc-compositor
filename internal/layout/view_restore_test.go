package layout

import (
	"math/rand"
	"testing"
)

// viewStrip has count columns of 400 pixels in a view of 1000, the last focused.
func viewStrip(count uint64) *Workspace {
	w := NewWorkspace(Bounds{Width: 1000, Height: 800}, 400, 10)
	for id := uint64(1); id <= count; id++ {
		w.AddWindow(id)
	}
	return w
}

func windowX(t *testing.T, w *Workspace, id uint64) int {
	t.Helper()
	placement, ok := w.Placement(id)
	if !ok {
		t.Fatalf("window %d is not placed", id)
	}
	return placement.X
}

func wantFocus(t *testing.T, w *Workspace, want uint64) {
	t.Helper()
	if got, _ := w.FocusedWindow(); got != want {
		t.Fatalf("focused window %d, want %d", got, want)
	}
}

func TestClosingANewWindowReturnsToTheOneBefore(t *testing.T) {
	w := viewStrip(4)
	w.FocusWindow(2)
	x := windowX(t, w, 2)
	w.AddWindow(9)
	w.RemoveWindow(9)
	wantFocus(t, w, 2)
	if got := windowX(t, w, 2); got != x {
		t.Fatalf("window 2 came back at %d, want %d", got, x)
	}
}

func TestFocusChangeForgetsTheWindowBefore(t *testing.T) {
	for name, leave := range map[string]func(*Workspace){
		"focus and back": func(w *Workspace) { w.FocusLeft(); w.FocusRight() },
		"click and back": func(w *Workspace) { w.FocusWindow(1); w.FocusWindow(9) },
		"left removed":   func(w *Workspace) { w.RemoveWindow(2) },
	} {
		t.Run(name, func(t *testing.T) {
			w := viewStrip(4)
			w.FocusWindow(2)
			w.AddWindow(9)
			leave(w)
			w.RemoveWindow(9)
			wantFocus(t, w, 3)
		})
	}
}

func TestMovingANewColumnAwayReturnsToTheOneBefore(t *testing.T) {
	w, target := viewStrip(3), viewStrip(0)
	w.FocusWindow(1)
	w.AddWindow(9)
	w.MoveFocusedColumnTo(target)
	wantFocus(t, w, 1)
	wantFocus(t, target, 9)
}

func TestFloatingANewWindowLeavesTheOneBeforeActive(t *testing.T) {
	w := viewStrip(3)
	w.FocusWindow(1)
	w.AddWindow(9)
	w.SetWindowFloating(9, true, Bounds{})
	w.FocusTiling()
	wantFocus(t, w, 1)
}

func TestClosingAnExpelledWindowReturnsToItsColumn(t *testing.T) {
	w := viewStrip(3)
	w.FocusWindow(2)
	w.ConsumeOrExpelWindowLeft(nil)
	w.ConsumeOrExpelWindowRight(nil)
	wantFocus(t, w, 2)
	w.RemoveWindow(2)
	wantFocus(t, w, 1)
}

func TestRemovingAColumnToTheLeftKeepsTheFocusedOneInPlace(t *testing.T) {
	w := viewStrip(4)
	x := windowX(t, w, 4)
	w.RemoveWindow(1)
	wantFocus(t, w, 4)
	if got := windowX(t, w, 4); got != x {
		t.Fatalf("focused window moved from %d to %d", x, got)
	}
}

func TestUnmaximizingRestoresTheView(t *testing.T) {
	for name, restore := range map[string]func(*Workspace){
		"set":           func(w *Workspace) { w.SetMaximized(3, false) },
		"toggle column": func(w *Workspace) { w.ToggleMaximizeColumn() },
	} {
		t.Run(name, func(t *testing.T) {
			w := viewStrip(4)
			w.FocusWindow(3)
			x := windowX(t, w, 3)
			w.SetMaximized(3, true)
			restore(w)
			if got := windowX(t, w, 3); got != x {
				t.Fatalf("window came back at %d, want %d", got, x)
			}
		})
	}
}

func TestFocusChangeForgetsTheViewBeforeMaximizing(t *testing.T) {
	w := viewStrip(4)
	w.FocusWindow(3)
	w.SetMaximized(3, true)
	w.FocusLeft()
	w.FocusRight()
	w.SetMaximized(3, false)
	if got := windowX(t, w, 3); got != 0 && got != 10 {
		t.Fatalf("a view from before the focus change came back: x = %d", got)
	}
}

// TestRandomOperationsKeepTheViewConsistent runs seeded random operations, as
// Niri's layout tests do, and checks what must hold after each one.
func TestRandomOperationsKeepTheViewConsistent(t *testing.T) {
	for seed := range int64(300) {
		r := rand.New(rand.NewSource(seed))
		w, other := viewStrip(0), viewStrip(2)
		next := uint64(100)
		pick := func() uint64 {
			ids := w.floatingIDs()
			for _, column := range w.columns {
				for _, tile := range column.tiles {
					ids = append(ids, tile.id)
				}
			}
			if len(ids) == 0 {
				return 0
			}
			return ids[r.Intn(len(ids))]
		}
		ops := []func(){
			func() { next++; w.AddWindow(next) },
			func() { next++; w.AddWindowNextTo(next, pick(), r.Intn(2) == 0) },
			func() { w.RemoveWindow(pick()) },
			func() { w.FocusLeft() },
			func() { w.FocusRight() },
			func() { w.FocusWindow(pick()) },
			func() { w.MoveLeft() },
			func() { w.MoveRight() },
			func() { w.MoveColumnToIndex(r.Intn(5)) },
			func() { w.ConsumeOrExpelWindowLeft(nil) },
			func() { w.ConsumeOrExpelWindowRight(nil) },
			func() { w.ConsumeWindowIntoColumn() },
			func() { w.ExpelWindowFromColumn() },
			func() { w.ToggleMaximizeWindowToEdges(pick()) },
			func() { w.ToggleMaximizeColumn() },
			func() { w.SetFullscreen(pick(), r.Intn(3) != 0) },
			func() { w.ToggleColumnTabbedDisplay() },
			func() { w.SetWindowFloating(pick(), r.Intn(2) == 0, Bounds{}) },
			func() { w.SettleView(float64(r.Intn(2000)-500), r.Intn(2) == 0) },
			func() { w.MoveFocusedColumnTo(other) },
		}
		for step := range 60 {
			op := r.Intn(len(ops))
			ops[op]()
			for _, column := range w.columns {
				if len(column.tiles) > 1 && column.display != ColumnDisplayTabbed && (column.fullscreen || column.maximized) {
					t.Fatalf("seed %d step %d op %d: a stack is fullscreen or maximized", seed, step, op)
				}
			}
			if len(w.columns) == 0 {
				if w.focused != -1 || w.returnView != nil || w.restoreView != nil {
					t.Fatalf("seed %d step %d op %d: an empty strip kept focus %d or a saved view", seed, step, op, w.focused)
				}
				continue
			}
			if w.focused < 0 || w.focused >= len(w.columns) {
				t.Fatalf("seed %d step %d op %d: focus %d of %d columns", seed, step, op, w.focused, len(w.columns))
			}
			column := w.columns[w.focused]
			if column.active < 0 || column.active >= len(column.tiles) {
				t.Fatalf("seed %d step %d op %d: active tile %d of %d", seed, step, op, column.active, len(column.tiles))
			}
			if w.returnView != nil && w.focused == 0 {
				t.Fatalf("seed %d step %d op %d: the first column has a column to return to", seed, step, op)
			}
			if w.restoreView != nil && !column.maximized && !column.fullscreen {
				t.Fatalf("seed %d step %d op %d: a view to restore without a maximized or fullscreen column", seed, step, op)
			}
		}
	}
}
