package wm

import (
	"math"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

func gestureModel(t *testing.T, windows int) (*Model, uint64) {
	t.Helper()
	m := New()
	m.AddOutput("DP-1", layout.Bounds{Width: 1000, Height: 800}, 400, 10)
	for id := uint64(1); id <= uint64(windows); id++ {
		if !m.MapWindow(id, "DP-1") {
			t.Fatalf("MapWindow(%d) failed", id)
		}
	}
	return m, m.Snapshot().Workspaces[0].ID
}

func TestViewGestureFollowsThePointerAndSnaps(t *testing.T) {
	m, workspace := gestureModel(t, 5)
	strip := m.workspaceByID(workspace).strip
	start := strip.ViewOffset()
	if !m.BeginViewGesture(workspace, false) || m.ViewGestureWorkspace() != workspace {
		t.Fatal("BeginViewGesture failed")
	}
	m.UpdateViewGesture(-100, 0, 1, false)
	if got := strip.ViewOffset(); got != start-100 {
		t.Errorf("view at %d after a 100 px drag, want %d", got, start-100)
	}
	m.UpdateViewGesture(-100, 10*time.Millisecond, 0.5, false)
	if got := strip.ViewOffset(); got != start-300 {
		t.Errorf("view at %d after 100 px at half zoom, want %d", got, start-300)
	}
	// Held still past the tracker's history: no momentum.
	if !m.EndViewGesture(time.Second, false) {
		t.Error("the released view did not snap")
	}
	// 1050-300 = 750 is closest to column 3's left edge at 810, where column 4
	// is the last one in view.
	if id, _ := m.ActiveWindow(); strip.ViewOffset() != 810 || id != 4 {
		t.Errorf("settled at %d on window %d, want 810 on 4", strip.ViewOffset(), id)
	}
	if m.ViewGestureWorkspace() != 0 || m.EndViewGesture(2*time.Second, false) {
		t.Error("the gesture outlived its end")
	}
}

func TestWorkspacePanMovesOneWorkspacePerOutputHeight(t *testing.T) {
	m, first := gestureModel(t, 1)
	if !m.BeginWorkspacePan("DP-1", 800) {
		t.Fatal("BeginWorkspacePan failed")
	}
	m.UpdateWorkspaceGesture(440, 0, 1)
	if offset, _ := m.WorkspaceRenderOffset("DP-1"); math.Abs(offset-0.5) > 1e-9 {
		t.Errorf("offset %v after half an output and its gap, want 0.5", offset)
	}
	m.UpdateWorkspaceGesture(100, 10*time.Millisecond, 1)
	if _, _, _, ok := m.EndWorkspaceGesture(time.Second, 1); !ok || m.Snapshot().Workspaces[0].IsActive {
		t.Errorf("workspace %d stayed active past half way", first)
	}
}

// TestTouchpadViewSwipeScalesAndSnaps: 1200 px on the touchpad scroll one working
// area, and the view settles on a column. A mouse drag cannot drive the swipe.
func TestTouchpadViewSwipeScalesAndSnaps(t *testing.T) {
	m, workspace := gestureModel(t, 5)
	strip := m.workspaceByID(workspace).strip
	start := strip.ViewOffset()
	if !m.BeginViewGesture(workspace, true) {
		t.Fatal("BeginViewGesture failed")
	}
	if m.UpdateViewGesture(-100, 0, 1, false) || m.EndViewGesture(0, false) {
		t.Error("the mouse drove a touchpad swipe")
	}
	m.UpdateViewGesture(-120, 0, 1, true)
	if got := strip.ViewOffset(); got != start-100 {
		t.Errorf("view at %d after a 120 px swipe, want %d", got, start-100)
	}
	m.UpdateViewGesture(-120, 10*time.Millisecond, 0.5, true)
	if got := strip.ViewOffset(); got != start-300 {
		t.Errorf("view at %d after 120 px at half zoom, want %d", got, start-300)
	}
	if !m.EndViewGesture(time.Second, true) {
		t.Error("the released view did not snap")
	}
	if id, _ := m.ActiveWindow(); strip.ViewOffset() != 810 || id != 4 {
		t.Errorf("settled at %d on window %d, want 810 on 4", strip.ViewOffset(), id)
	}
}
