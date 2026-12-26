package layout

import "testing"

// fullscreenStrip is viewStrip on an output with a panel of 40 pixels on top
// and one of 60 on the left.
func fullscreenStrip(count uint64) (*Workspace, Bounds) {
	output := Bounds{Width: 1060, Height: 840}
	w := NewWorkspace(Bounds{X: 60, Y: 40, Width: 1000, Height: 800}, 400, 10)
	w.SetFullscreenBounds(output)
	for id := uint64(1); id <= count; id++ {
		w.AddWindow(id)
	}
	return w, output
}

func wantCovers(t *testing.T, w *Workspace, id uint64, area Bounds) {
	t.Helper()
	p, _ := w.Placement(id)
	if got := (Bounds{X: p.X, Y: p.Y, Width: p.Width, Height: p.Height}); !p.Fullscreen || got != area {
		t.Fatalf("window %d: fullscreen %t at %+v, want it to cover %+v", id, p.Fullscreen, got, area)
	}
}

func TestFullscreenColumnCoversTheOutputBetweenItsNeighbours(t *testing.T) {
	w, output := fullscreenStrip(3)
	w.FocusWindow(2)
	if !w.SetFullscreen(2, true) || w.SetFullscreen(2, true) {
		t.Fatal("fullscreen should change once")
	}
	wantCovers(t, w, 2, output)
	if got, want := windowX(t, w, 1), output.X-10-400; got != want {
		t.Errorf("left neighbour at %d, want %d", got, want)
	}
	if got, want := windowX(t, w, 3), output.X+output.Width+10; got != want {
		t.Errorf("right neighbour at %d, want %d", got, want)
	}
}

func TestFocusLeavesAFullscreenColumnAndComesBack(t *testing.T) {
	w, output := fullscreenStrip(3)
	w.FocusWindow(2)
	w.SetFullscreen(2, true)
	w.FocusRight()
	wantFocus(t, w, 3)
	if x := windowX(t, w, 3); x < 60 || x+400 > 1060 {
		t.Errorf("focused neighbour at %d is not in view", x)
	}
	if !w.IsFullscreen(2) {
		t.Error("window 2 lost fullscreen with the focus")
	}
	w.FocusLeft()
	wantCovers(t, w, 2, output)
}

func TestLeavingFullscreenRestoresTheViewAndTheMode(t *testing.T) {
	w, output := fullscreenStrip(4)
	w.FocusWindow(3)
	x := windowX(t, w, 3)
	w.SetFullscreen(3, true)
	w.SetFullscreen(3, false)
	if got := windowX(t, w, 3); got != x {
		t.Fatalf("window came back at %d, want %d", got, x)
	}
	w.SetMaximized(3, true)
	w.SetFullscreen(3, true)
	wantCovers(t, w, 3, output)
	w.SetFullscreen(3, false)
	if !w.IsMaximized(3) {
		t.Fatal("window lost the maximized state it had before fullscreen")
	}
	w.SetMaximized(3, false)
	if got := windowX(t, w, 3); got != x {
		t.Fatalf("window came back from maximized at %d, want %d", got, x)
	}
}

func TestFullscreenTakesAWindowOutOfAStack(t *testing.T) {
	w, output := fullscreenStrip(2)
	w.ConsumeOrExpelWindowLeft(nil)
	w.SetFullscreen(2, true)
	wantCovers(t, w, 2, output)
	if a, _ := w.Placement(1); a.Fullscreen || a.Column != 0 {
		t.Errorf("window 1 = %+v, want its own column", a)
	}
}

func TestTabbedColumnIsFullscreenAsAGroup(t *testing.T) {
	w, output := fullscreenStrip(2)
	w.SetTabSpace(TabSpace{Side: TabTop, Size: 20})
	w.ConsumeOrExpelWindowLeft(nil)
	w.SetColumnDisplay(ColumnDisplayTabbed)
	w.SetFullscreen(2, true)
	wantCovers(t, w, 1, output)
	wantCovers(t, w, 2, output)
	w.SetColumnDisplay(ColumnDisplayNormal)
	if w.IsFullscreen(1) || w.IsFullscreen(2) {
		t.Error("stacked windows stayed fullscreen")
	}
}

func TestAWindowThatJoinsAFullscreenColumnEndsIt(t *testing.T) {
	last := uint64(3)
	for name, join := range map[string]func(*Workspace){
		"consume": func(w *Workspace) { w.ConsumeWindowIntoColumn() },
		"move":    func(w *Workspace) { w.ConsumeOrExpelWindowLeft(&last) },
		"drop": func(w *Workspace) {
			w.MoveWindowToPosition(w, 3, InsertPosition{Column: 1, Tile: 1, InColumn: true})
		},
	} {
		for mode, set := range map[string]func(*Workspace, uint64, bool) bool{
			"fullscreen": (*Workspace).SetFullscreen, "maximized": (*Workspace).SetMaximized,
		} {
			t.Run(name+" "+mode, func(t *testing.T) {
				w, _ := fullscreenStrip(3)
				w.FocusWindow(2)
				set(w, 2, true)
				join(w)
				if w.IsFullscreen(2) || w.IsMaximized(2) {
					t.Error("the column kept its state with two windows stacked in it")
				}
			})
		}
	}
}

func TestClosingAWindowOpenedFromFullscreenReturnsToIt(t *testing.T) {
	w, output := fullscreenStrip(2)
	w.SetFullscreen(2, true)
	w.AddWindow(9)
	wantFocus(t, w, 9)
	w.RemoveWindow(9)
	wantFocus(t, w, 2)
	wantCovers(t, w, 2, output)
}

func TestMovedWindowKeepsFullscreenAndMaximized(t *testing.T) {
	w, _ := fullscreenStrip(2)
	target, _ := fullscreenStrip(0)
	other := Bounds{X: 2000, Width: 1920, Height: 1080}
	target.SetFullscreenBounds(other)
	w.SetMaximized(2, true)
	w.SetFullscreen(2, true)
	w.MoveWindowTo(target, 2)
	wantCovers(t, target, 2, other)
	if !target.IsMaximized(2) {
		t.Error("window lost the maximized state beneath fullscreen")
	}
}

func TestSizingLeavesFullscreenAlone(t *testing.T) {
	w, output := fullscreenStrip(2)
	w.SetFullscreen(2, true)
	w.SetWindowWidth(2, SizeChange{Proportion: 50})
	wantCovers(t, w, 2, output)
	w.SetFullscreen(2, false)
	if p, _ := w.Placement(2); p.Width != 485 {
		t.Errorf("width after fullscreen = %d, want the 485 set during it", p.Width)
	}
}

func TestFloatingAFullscreenWindowUsesItsColumnsSize(t *testing.T) {
	w, _ := fullscreenStrip(2)
	w.SetFullscreen(2, true)
	w.SetWindowFloating(2, true, Bounds{})
	if p, _ := w.Placement(2); !p.Floating || p.Fullscreen || p.Width != 400 {
		t.Errorf("floated window = %+v, want its column's width of 400", p)
	}
}

func TestAWindowThatReturnsToItsStackEndsFullscreenThere(t *testing.T) {
	w, _ := fullscreenStrip(2)
	w.ConsumeOrExpelWindowLeft(nil)
	w.SetWindowFloating(2, true, Bounds{})
	w.SetFullscreen(1, true)
	w.SetWindowFloating(2, false, Bounds{})
	if w.IsFullscreen(1) || w.IsFullscreen(2) {
		t.Error("two stacked windows are fullscreen")
	}
}

func TestFloatingWindowsHideBehindAFocusedFullscreenColumn(t *testing.T) {
	w, _ := fullscreenStrip(3)
	w.SetWindowFloating(3, true, Bounds{})
	w.FocusTiling()
	w.FocusWindow(2)
	shown := func(when string, want bool) {
		t.Helper()
		if p, _ := w.Placement(3); p.Visible != want {
			t.Errorf("%s: floating window visible = %t, want %t", when, p.Visible, want)
		}
	}
	shown("before", true)
	w.SetFullscreen(2, true)
	shown("under fullscreen", false)
	w.FocusFloating()
	shown("with the focus", true)
	w.FocusTiling()
	shown("focus back on fullscreen", false)
	w.FocusLeft()
	shown("neighbour focused", true)
}

func TestModeOfAColumnToTheLeftKeepsTheFocusedOneInPlace(t *testing.T) {
	w, _ := fullscreenStrip(3)
	x := windowX(t, w, 3)
	for name, set := range map[string]func(*Workspace, uint64, bool) bool{
		"fullscreen": (*Workspace).SetFullscreen, "maximized": (*Workspace).SetMaximized,
	} {
		for _, on := range []bool{true, false} {
			set(w, 1, on)
			if got := windowX(t, w, 3); got != x {
				t.Errorf("%s %t: focused window moved from %d to %d", name, on, x, got)
			}
		}
	}
}
