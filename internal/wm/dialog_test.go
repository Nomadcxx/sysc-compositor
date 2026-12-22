package wm

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

func dialogModel(t *testing.T) *Model {
	t.Helper()
	m := New()
	m.AddOutput("one", layout.Bounds{Width: 1000, Height: 600}, 400, 10)
	return m
}

func windowByID(t *testing.T, m *Model, id uint64) WindowSnapshot {
	t.Helper()
	for _, window := range m.Snapshot().Windows {
		if window.ID == id {
			return window
		}
	}
	t.Fatalf("window %d is not in the snapshot", id)
	return WindowSnapshot{}
}

// TestDialogOpensOverItsParentWithoutSwitchingWorkspace: a dialog of a window
// on another workspace opens there, over its parent, and moves neither the
// active workspace nor its focus, as Niri's AddWindowTarget::NextTo.
func TestDialogOpensOverItsParentWithoutSwitchingWorkspace(t *testing.T) {
	m := dialogModel(t)
	m.MapWindow(1, "one")
	m.MapWindow(2, "one")
	parent := windowByID(t, m, 1)
	m.FocusWorkspaceDownOn("one")
	m.MapWindow(3, "one")
	active, _ := m.ActiveWindow()

	if !m.MapWindowNextTo(4, 1, false) {
		t.Fatal("MapWindowNextTo = false")
	}
	if !m.SetWindowFloating(4, true, layout.Bounds{Width: 100, Height: 80}) || !m.CenterWindowOver(4, 1) {
		t.Fatal("the dialog did not float over its parent")
	}
	if got, _ := m.ActiveWindow(); got != active {
		t.Errorf("active window = %d, want %d", got, active)
	}
	dialog := windowByID(t, m, 4)
	if dialog.WorkspaceID != parent.WorkspaceID {
		t.Errorf("dialog workspace = %d, want its parent's %d", dialog.WorkspaceID, parent.WorkspaceID)
	}
	if got := windowByID(t, m, 1).Tile; got.X != parent.Tile.X {
		t.Errorf("the dialog scrolled its parent from x=%d to %d", parent.Tile.X, got.X)
	}
	wantX, wantY := parent.Tile.X+(parent.Tile.Width-100)/2, parent.Tile.Y+(parent.Tile.Height-80)/2
	if dialog.Tile.X != wantX || dialog.Tile.Y != wantY {
		t.Errorf("dialog at (%d,%d), want (%d,%d)", dialog.Tile.X, dialog.Tile.Y, wantX, wantY)
	}
	for _, workspace := range m.Snapshot().Workspaces {
		if workspace.ID == parent.WorkspaceID && (workspace.ActiveWindowID == nil || *workspace.ActiveWindowID != 2) {
			t.Errorf("active window on the parent's workspace = %v, want 2", workspace.ActiveWindowID)
		}
	}
}

// TestDialogStaysInsideTheWorkingArea: a dialog bigger than the room around
// its parent is moved inside, the top left corner first.
func TestDialogStaysInsideTheWorkingArea(t *testing.T) {
	m := dialogModel(t)
	m.MapWindow(1, "one")
	m.MapWindowNextTo(2, 1, true)
	m.SetWindowFloating(2, true, layout.Bounds{Width: 700, Height: 900})
	m.CenterWindowOver(2, 1)
	if got := windowByID(t, m, 2).Tile; got.X != 0 || got.Y != 0 {
		t.Errorf("dialog at (%d,%d), want (0,0)", got.X, got.Y)
	}
	if got, _ := m.ActiveWindow(); got != 2 {
		t.Errorf("active window = %d, want the dialog", got)
	}
}

// TestTiledDialogOpensRightOfItsParent: with open-floating false the dialog
// takes the column after its parent's, and the focused column stays in place.
func TestTiledDialogOpensRightOfItsParent(t *testing.T) {
	m := dialogModel(t)
	for id := uint64(1); id <= 3; id++ {
		m.MapWindow(id, "one")
	}
	before := windowByID(t, m, 3).Tile.X
	m.MapWindowNextTo(4, 1, false)
	for id, column := range map[uint64]uint32{1: 0, 4: 1, 2: 2, 3: 3} {
		if got := windowByID(t, m, id).Column; got != column {
			t.Errorf("window %d in column %d, want %d", id, got, column)
		}
	}
	if got, _ := m.ActiveWindow(); got != 3 {
		t.Errorf("active window = %d, want 3", got)
	}
	if got := windowByID(t, m, 3).Tile.X; got != before {
		t.Errorf("focused window moved from x=%d to %d", before, got)
	}
}

// TestReturningFocusKeepsTheFloatingStack: a window that moves to a workspace
// without the focus stays over the one focused there, and the parent recorded
// for a dialog goes with it.
func TestReturningFocusKeepsTheFloatingStack(t *testing.T) {
	m := dialogModel(t)
	bounds := layout.Bounds{X: 10, Y: 10, Width: 100, Height: 80}
	m.MapWindow(1, "one")
	m.SetWindowFloating(1, true, bounds)
	target := windowByID(t, m, 1).WorkspaceID
	m.FocusWorkspaceDownOn("one")
	m.MapWindow(2, "one")
	m.SetWindowFloating(2, true, bounds)
	if !m.SetWindowParent(2, 1) {
		t.Fatal("SetWindowParent = false")
	}
	if !m.MoveWindowToWorkspace(2, target, false) {
		t.Fatal("MoveWindowToWorkspace = false")
	}
	m.FocusWindow(1)
	var stack []uint64
	for _, window := range m.Snapshot().Windows {
		if window.WorkspaceID == target {
			stack = append(stack, window.ID)
		}
	}
	if len(stack) != 2 || stack[0] != 1 || stack[1] != 2 {
		t.Fatalf("floating windows, bottom first = %v, want the dialog 2 over 1", stack)
	}
}
