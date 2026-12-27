package wm

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

// pinnedModel has tiled windows 1 to 3 on DP-1's first workspace, 4 on its
// second, and window 5 pinned on the first, which has the focus.
func pinnedModel(t *testing.T) *Model {
	t.Helper()
	m := New()
	m.AddOutput("DP-1", layout.Bounds{Width: 1600, Height: 1000}, 800, 0)
	m.AddOutput("DP-2", layout.Bounds{X: 1600, Width: 800, Height: 500}, 400, 0)
	m.MapWindow(4, "DP-1")
	m.MoveWindowToWorkspaceDown(false)
	for id := uint64(1); id <= 3; id++ {
		m.MapWindow(id, "DP-1")
	}
	m.MapWindow(5, "DP-1")
	m.SetWindowFloating(5, true, layout.Bounds{X: 100, Y: 50, Width: 300, Height: 200})
	if !m.SetWindowPinned(5, true) {
		t.Fatal("the window was not pinned")
	}
	return m
}

func activeWorkspace(m *Model, output string) WorkspaceSnapshot {
	for _, workspace := range m.Snapshot().Workspaces {
		if workspace.Output == output && workspace.IsActive {
			return workspace
		}
	}
	return WorkspaceSnapshot{}
}

func wantPinned(t *testing.T, m *Model, step string) {
	t.Helper()
	window, _ := windowPlace(m, 5)
	if window.WorkspaceID != activeWorkspace(m, "DP-1").ID || !window.Pinned || !window.Tile.Floating || window.Tile.X != 100 || window.Tile.Y != 50 {
		t.Errorf("%s: pinned window on workspace %d (active %d): %+v", step, window.WorkspaceID, activeWorkspace(m, "DP-1").ID, window)
	}
}

// TestPinnedWindowStaysWithTheActiveWorkspace, takes no focus there, and
// leaves the view of the tiled windows alone.
func TestPinnedWindowStaysWithTheActiveWorkspace(t *testing.T) {
	m := pinnedModel(t)
	m.FocusWindow(2)
	before, _ := windowPlace(m, 2)
	wantPinned(t, m, "pinned")
	m.FocusWorkspaceDown()
	wantPinned(t, m, "down")
	wantActive(t, m, "down", 4)
	m.FocusWorkspaceUp()
	wantPinned(t, m, "up")
	wantActive(t, m, "up", 2)
	if after, _ := windowPlace(m, 2); after.Tile != before.Tile {
		t.Errorf("the tiled window moved from %+v to %+v", before.Tile, after.Tile)
	}
}

// TestFocusedPinnedWindowKeepsTheFocus across a switch.
func TestFocusedPinnedWindowKeepsTheFocus(t *testing.T) {
	m := pinnedModel(t)
	m.FocusWindow(5)
	m.FocusWorkspaceDown()
	wantActive(t, m, "down", 5)
	m.FocusWorkspaceUp()
	wantActive(t, m, "up", 5)
}

// TestPinnedWindowDoesNotFillAWorkspace: an empty workspace that shows it is
// still the empty one at the end.
func TestPinnedWindowDoesNotFillAWorkspace(t *testing.T) {
	m := pinnedModel(t)
	count := func() (n int) {
		for _, workspace := range m.Snapshot().Workspaces {
			if workspace.Output == "DP-1" {
				n++
			}
		}
		return n
	}
	m.FocusWindow(2)
	before := count()
	for range 4 {
		m.FocusWorkspaceDown()
	}
	wantPinned(t, m, "last")
	if got := count(); got != before {
		t.Errorf("%d workspaces, want %d", got, before)
	}
	if id, ok := m.ActiveWindow(); ok {
		t.Errorf("window %d has the focus on the empty workspace", id)
	}
}

// TestPinnedWindowLetsGo when it is unpinned or tiled, moves to another
// output, survives its output, and stays pinned through a scratchpad.
func TestPinnedWindowLetsGo(t *testing.T) {
	m := pinnedModel(t)
	first := activeWorkspace(m, "DP-1").ID
	m.SetWindowPinned(5, false)
	m.FocusWorkspaceDown()
	if window, _ := windowPlace(m, 5); window.WorkspaceID != first || window.Pinned {
		t.Errorf("unpinned: %+v", window)
	}

	m = pinnedModel(t)
	m.SetWindowFloating(5, false, layout.Bounds{})
	if window, _ := windowPlace(m, 5); window.Pinned {
		t.Error("a tiled window is still pinned")
	}
	if m.SetWindowPinned(5, true) {
		t.Error("a tiled window was pinned")
	}

	m = pinnedModel(t)
	m.FocusWindow(5)
	m.MoveWindowToOutput(5, "DP-2", true)
	if window, _ := windowPlace(m, 5); window.Output != "DP-2" || !window.Pinned {
		t.Errorf("moved to DP-2: %+v", window)
	}

	m = pinnedModel(t)
	m.FocusWorkspaceDown()
	m.RemoveOutput("DP-1")
	if window, ok := windowPlace(m, 5); !ok || window.WorkspaceID != activeWorkspace(m, "DP-2").ID {
		t.Errorf("after its output left: %+v, active %d", window, activeWorkspace(m, "DP-2").ID)
	}

	m = pinnedModel(t)
	m.MoveToScratchpad(5, "")
	m.FocusWorkspaceDown()
	m.ToggleScratchpad("")
	m.FocusWorkspaceUp()
	wantPinned(t, m, "through the scratchpad")
}

// TestPinnedWindowComesBackFromFullscreenPinned.
func TestPinnedWindowComesBackFromFullscreenPinned(t *testing.T) {
	m := pinnedModel(t)
	m.FocusWindow(5)
	first := activeWorkspace(m, "DP-1").ID
	m.SetFullscreen(5, true)
	m.FocusWorkspaceDown()
	if window, _ := windowPlace(m, 5); window.WorkspaceID != first {
		t.Errorf("the fullscreen window followed to workspace %d", window.WorkspaceID)
	}
	m.SetFullscreen(5, false)
	wantPinned(t, m, "left fullscreen")
}
