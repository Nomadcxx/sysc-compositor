package wm

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

func windowWidth(m *Model, id uint64) int {
	window, _ := windowPlace(m, id)
	return window.Tile.Width
}

// TestWorkspaceMode: a named workspace's own, else its output's, else the
// config's, and above them the one chosen while running.
func TestWorkspaceMode(t *testing.T) {
	master, scrolling, share := layout.ModeMaster, layout.ModeScrolling, 0.7
	m := New(WorkspaceConfig{Name: "work", Layout: &WorkspaceLayout{Mode: &scrolling}})
	m.AddOutput("DP-1", layout.Bounds{Width: 1000, Height: 600}, 300, 0)
	m.SetMode(layout.ModeScrolling, 0.5)
	m.SetOutputLayout("DP-1", &WorkspaceLayout{Mode: &master, MasterWidth: &share})
	work, _ := m.WorkspaceIDByName("work")
	m.FocusWorkspaceID(work)
	m.MapWindow(1, "DP-1")
	m.MapWindow(2, "DP-1")
	if window, _ := windowPlace(m, 1); window.WorkspaceID != work || windowWidth(m, 1) != 300 {
		t.Fatalf("on the scrolling workspace: %+v", window)
	}
	if !m.SetWorkspaceMode(0, layout.ModeMaster) || windowWidth(m, 1) != 700 || windowWidth(m, 2) != 300 {
		t.Errorf("chosen master: widths %d and %d", windowWidth(m, 1), windowWidth(m, 2))
	}
	m.SetStruts(layout.Struts{})
	m.SetMode(layout.ModeScrolling, 0.4)
	m.SetOutputLayout("DP-1", nil)
	if windowWidth(m, 1) != 400 {
		t.Errorf("after a reload: width %d, want 400", windowWidth(m, 1))
	}
	if !m.SetWorkspaceMode(0, layout.ModeMaster, layout.ModeScrolling) || windowWidth(m, 1) != 300 {
		t.Errorf("the next mode: width %d, want 300", windowWidth(m, 1))
	}
	m.SetWorkspaceMode(0, layout.ModeMaster, layout.ModeScrolling)
	if windowWidth(m, 1) != 400 || m.SetWorkspaceMode(0, layout.ModeMaster) {
		t.Errorf("round again: width %d, want 400", windowWidth(m, 1))
	}
	if !m.ChangeMasterCount(1, true) || windowWidth(m, 1) != 1000 {
		t.Errorf("two in the master column: width %d", windowWidth(m, 1))
	}
	if !m.ChangeMasterCount(1, false) || m.ChangeMasterCount(-1, true) {
		t.Error("the count did not go back to one and stay there")
	}
}

// TestPreviewInMasterMode is the place a window will get beside the others,
// and leaves them alone.
func TestPreviewInMasterMode(t *testing.T) {
	m := New()
	m.AddOutput("DP-1", layout.Bounds{Width: 1000, Height: 600}, 300, 0)
	m.SetMode(layout.ModeMaster, 0.6)
	m.MapWindow(1, "DP-1")
	m.MapWindow(2, "DP-1")
	m.FocusWindow(1)
	before := m.Snapshot()
	tile, ok := m.PreviewWindow(before.Workspaces[0].ID, func(*layout.Workspace, uint64) {})
	if !ok || tile.Width != 400 || tile.Height != 300 || tile.X != 600 || tile.Y != 0 {
		t.Errorf("preview %+v", tile)
	}
	for _, id := range []uint64{1, 2} {
		window, _ := windowPlace(m, id)
		if window.Tile.Height != 600 {
			t.Errorf("window %d changed: %+v", id, window.Tile)
		}
	}
	m.MapWindow(3, "DP-1")
	if window, _ := windowPlace(m, 3); window.Tile.Width != tile.Width || window.Tile.Height != tile.Height || window.Tile.Y != tile.Y {
		t.Errorf("opened at %+v, previewed %+v", window.Tile, tile)
	}
}

// TestMasterWidthSurvivesAnotherOutput: a window's remembered width belongs to
// the scrolling mode.
func TestMasterWidthSurvivesAnotherOutput(t *testing.T) {
	m := New()
	m.AddOutput("DP-1", layout.Bounds{Width: 1000, Height: 600}, 300, 0)
	m.MapWindow(1, "DP-1")
	m.ResizeWindow(1, 0, 0, 900, 600, layout.ResizeOptions{ResizeWidth: true})
	m.RemoveWindow(1)
	m.SetMode(layout.ModeMaster, 0.6)
	m.MapWindow(2, "DP-1")
	m.MapWindow(1, "DP-1")
	if windowWidth(m, 2) != 600 {
		t.Errorf("master width %d, want 600", windowWidth(m, 2))
	}
}
