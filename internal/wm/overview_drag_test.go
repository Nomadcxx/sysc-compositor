package wm

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

// dragInOverview drags window id to (x, y) and drops it with its corner there.
func dragInOverview(t *testing.T, m *Model, id uint64, x, y float64) WindowDragTarget {
	t.Helper()
	if !m.BeginOverviewWindowDrag(id, x-20, y) {
		t.Fatal("BeginOverviewWindowDrag failed")
	}
	if _, started := m.UpdateOverviewWindowDrag(x-13, y, "DP-1", 0.5); started {
		t.Fatal("the drag started before eight pixels")
	}
	drag, started := m.UpdateOverviewWindowDrag(x, y, "DP-1", 0.5)
	if !started || drag.Target == nil {
		t.Fatal("the drag has no target")
	}
	if !m.CommitOverviewWindowDrag(x, y, 0.5) {
		t.Fatal("CommitOverviewWindowDrag failed")
	}
	return *drag.Target
}

func windowsByWorkspace(m *Model) [][]uint64 {
	var out [][]uint64
	for _, workspace := range m.Snapshot().Workspaces {
		out = append(out, workspace.WindowIDs)
	}
	return out
}

// At half zoom the first workspace is at (250, 200), 500 by 400, and the rows
// are 440 apart.
func TestOverviewDragMovesToTheWorkspaceUnderThePointer(t *testing.T) {
	m, first := gestureModel(t, 2)
	m.OpenOverview()
	target := dragInOverview(t, m, 1, 400, 700)
	if target.WorkspaceID == 0 || target.WorkspaceID == first {
		t.Errorf("target %+v, want the second workspace", target)
	}
	got := windowsByWorkspace(m)
	if len(got) != 3 || len(got[0]) != 1 || got[0][0] != 2 || len(got[1]) != 1 || got[1][0] != 1 {
		t.Errorf("windows by workspace %v, want [[2] [1] []]", got)
	}
	if snapshot := m.Snapshot(); !snapshot.OverviewOpen || !snapshot.Workspaces[0].IsActive {
		t.Error("the drop closed the overview or switched the workspace")
	}
}

func TestOverviewDragBetweenWorkspacesMakesOne(t *testing.T) {
	m, first := gestureModel(t, 2)
	m.MapWindowToWorkspace(3, m.Snapshot().Workspaces[1].ID)
	m.FocusWorkspaceID(first)
	m.OpenOverview()
	target := dragInOverview(t, m, 1, 400, 620)
	if target.WorkspaceID != 0 || target.NewIndex != 1 {
		t.Fatalf("target %+v, want a new workspace at 1", target)
	}
	if target.Hint != (layout.Bounds{X: 312, Y: 604, Width: 375, Height: 32}) {
		t.Errorf("hint %+v, want it inside the gap", target.Hint)
	}
	got := windowsByWorkspace(m)
	if len(got) != 4 || len(got[1]) != 1 || got[1][0] != 1 || len(got[2]) != 1 || got[2][0] != 3 {
		t.Errorf("windows by workspace %v, want [[2] [1] [3] []]", got)
	}
	if !m.Snapshot().Workspaces[0].IsActive {
		t.Error("the drop switched the workspace")
	}
	// Above the first one: a new first workspace, and the shown one is kept.
	dragInOverview(t, m, 3, 400, 150)
	got = windowsByWorkspace(m)
	if len(got) != 4 || len(got[0]) != 1 || got[0][0] != 3 || !m.Snapshot().Workspaces[1].IsActive {
		t.Errorf("windows by workspace %v after a drop above the first", got)
	}
}

func TestOverviewDragPlacesAFloatingWindow(t *testing.T) {
	m, _ := gestureModel(t, 2)
	m.SetWindowFloating(1, true, layout.Bounds{X: 100, Y: 100, Width: 300, Height: 200})
	m.OpenOverview()
	// (300, 690) is 50 and 50 into the second row: 100 and 100 unzoomed.
	dragInOverview(t, m, 1, 350, 690)
	for _, window := range m.Snapshot().Windows {
		if window.ID != 1 {
			continue
		}
		if !window.Tile.Floating || window.Tile.X != 200 || window.Tile.Y != 100 || window.Tile.Width != 300 {
			t.Errorf("dropped at %+v, want floating at (200, 100)", window.Tile)
		}
		if window.WorkspaceID != m.Snapshot().Workspaces[1].ID {
			t.Error("the floating window did not change workspace")
		}
	}
}
