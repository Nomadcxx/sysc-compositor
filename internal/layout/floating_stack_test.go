package layout

import (
	"slices"
	"testing"
)

// floatingStack returns a workspace with floating windows 1 to 4, bottom first.
func floatingStack(t *testing.T) *Workspace {
	t.Helper()
	w := NewWorkspace(Bounds{Width: 1000, Height: 600}, 400, 10)
	for id := uint64(1); id <= 4; id++ {
		w.AddWindow(id)
		if !w.SetWindowFloating(id, true, Bounds{X: 10, Y: int(id) * 50, Width: 100, Height: 80}) {
			t.Fatalf("window %d did not float", id)
		}
	}
	return w
}

func wantStack(t *testing.T, w *Workspace, want ...uint64) {
	t.Helper()
	if got := w.WindowOrder(); !slices.Equal(got, want) {
		t.Fatalf("floating windows, bottom first = %v, want %v", got, want)
	}
}

func TestFocusRaisesFloatingWindow(t *testing.T) {
	w := floatingStack(t)
	w.FocusWindow(2)
	wantStack(t, w, 1, 3, 4, 2)
	// Window 3 is the next one down, 4 the lowest, 1 the highest on screen.
	w.FocusWindowDown()
	wantStack(t, w, 1, 4, 2, 3)
	w.FocusWindowTop()
	wantStack(t, w, 4, 2, 3, 1)
}

func TestFocusWithoutRaisingKeepsTheStack(t *testing.T) {
	w := floatingStack(t)
	if !w.FocusWindowWithoutRaising(2) {
		t.Fatal("FocusWindowWithoutRaising = false")
	}
	if got, _ := w.FocusedWindow(); got != 2 {
		t.Fatalf("focused window = %d, want 2", got)
	}
	wantStack(t, w, 1, 2, 3, 4)
	w.FocusWindow(2)
	wantStack(t, w, 1, 3, 4, 2)
}

// TestFocusRaisesDialogsWithTheirWindow: a dialog and a dialog of that dialog
// stay over their window, in the order they had.
func TestFocusRaisesDialogsWithTheirWindow(t *testing.T) {
	w := floatingStack(t)
	w.SetWindowParent(2, 1)
	w.SetWindowParent(3, 2)
	w.FocusWindow(4)
	wantStack(t, w, 1, 2, 3, 4)
	w.FocusWindow(1)
	wantStack(t, w, 4, 1, 2, 3)
	w.FocusWindow(2)
	wantStack(t, w, 4, 1, 2, 3)
}

// TestNewParentBringsUpItsDialog: a window that becomes a dialog moves just
// over its parent, not over the whole stack.
func TestNewParentBringsUpItsDialog(t *testing.T) {
	w := floatingStack(t)
	if !w.SetWindowParent(1, 3) {
		t.Fatal("SetWindowParent = false for a new parent")
	}
	wantStack(t, w, 2, 3, 1, 4)
	if w.SetWindowParent(1, 3) {
		t.Fatal("SetWindowParent = true for the same parent")
	}
}

func TestFloatingAWindowKeepsItUnderItsDialog(t *testing.T) {
	w := floatingStack(t)
	w.AddWindow(5)
	w.SetWindowParent(2, 5)
	w.SetWindowFloating(5, true, Bounds{Width: 200, Height: 200})
	wantStack(t, w, 1, 3, 4, 5, 2)
}

func TestClosingAFloatingWindowFocusesTheTopmost(t *testing.T) {
	w := floatingStack(t)
	w.FocusWindowWithoutRaising(1)
	w.RemoveWindow(1)
	if got, _ := w.FocusedWindow(); got != 4 {
		t.Fatalf("focused window = %d, want the topmost, 4", got)
	}
}
