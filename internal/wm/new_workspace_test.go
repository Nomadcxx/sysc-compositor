package wm

import (
	"slices"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

// placed lists the windows of each of the output's workspaces, top to bottom,
// and the index of the active one.
func placed(m *Model, output string) ([][]uint64, int) {
	snapshot := m.Snapshot()
	var windows [][]uint64
	active := -1
	for _, workspace := range snapshot.Workspaces {
		if workspace.Output != output {
			continue
		}
		if workspace.IsActive {
			active = len(windows)
		}
		var ids []uint64
		for _, window := range snapshot.Windows {
			if window.WorkspaceID == workspace.ID {
				ids = append(ids, window.ID)
			}
		}
		slices.Sort(ids)
		windows = append(windows, ids)
	}
	return windows, active
}

// newWorkspaceModel has windows 1 and 2 on the first workspace of eDP-1 with 2
// focused, 3 on the second, and 4 on DP-1.
func newWorkspaceModel() *Model {
	m := New()
	m.AddOutput("eDP-1", layout.Bounds{Width: 1000, Height: 800}, 500, 16)
	m.AddOutput("DP-1", layout.Bounds{X: 1000, Width: 1000, Height: 800}, 500, 16)
	m.MapWindow(4, "DP-1")
	m.FocusWorkspace("eDP-1", 2)
	m.MapWindow(1, "eDP-1")
	m.FocusWorkspace("eDP-1", 2)
	m.MapWindow(3, "eDP-1")
	m.FocusWorkspace("eDP-1", 1)
	m.MapWindow(2, "eDP-1")
	return m
}

// TestMoveToNewWorkspace is Niri's move-window-to-new-workspace-above and
// -below: a workspace is added beside the reference, or beside the active one
// without a reference, and the focused window or column goes there.
func TestMoveToNewWorkspace(t *testing.T) {
	const here = 0
	for _, tc := range []struct {
		name         string
		output       string // of the reference; its index is reference
		reference    int
		below        bool
		follow       bool
		wantWindows  [][]uint64
		wantActive   int
		wantOnOutput string
	}{
		{"below, followed", "", here, true, true, [][]uint64{{1}, {2}, {3}, nil}, 1, "eDP-1"},
		{"below, left alone", "", here, true, false, [][]uint64{{1}, {2}, {3}, nil}, 0, "eDP-1"},
		{"above, followed", "", here, false, true, [][]uint64{{2}, {1}, {3}, nil}, 0, "eDP-1"},
		{"above, left alone", "", here, false, false, [][]uint64{{2}, {1}, {3}, nil}, 1, "eDP-1"},
		{"below another workspace", "eDP-1", 1, true, true, [][]uint64{{1}, {3}, {2}, nil}, 2, "eDP-1"},
		{"above one on another output", "DP-1", 0, false, true, [][]uint64{{2}, {4}, nil}, 0, "DP-1"},
	} {
		for _, column := range []bool{false, true} {
			m := newWorkspaceModel()
			var reference uint64
			if tc.output != "" {
				index := 0
				for _, workspace := range m.Snapshot().Workspaces {
					if workspace.Output == tc.output {
						if index == tc.reference {
							reference = workspace.ID
						}
						index++
					}
				}
			}
			if !m.MoveToNewWorkspace(reference, column, tc.below, tc.follow) {
				t.Errorf("%s (column %t): nothing moved", tc.name, column)
				continue
			}
			windows, active := placed(m, tc.wantOnOutput)
			if !slices.EqualFunc(windows, tc.wantWindows, slices.Equal[[]uint64]) || active != tc.wantActive {
				t.Errorf("%s (column %t): workspaces %v with %d active, want %v with %d active",
					tc.name, column, windows, active, tc.wantWindows, tc.wantActive)
			}
		}
	}
}

// TestMoveToNewWorkspaceLeavesNoStrayWorkspace: without a focused window, or
// with a reference that is gone, nothing is added.
func TestMoveToNewWorkspaceLeavesNoStrayWorkspace(t *testing.T) {
	m := newWorkspaceModel()
	if m.MoveToNewWorkspace(9999, false, true, true) {
		t.Error("moved beside a workspace that does not exist")
	}
	m.FocusWorkspace("eDP-1", 3)
	before, _ := placed(m, "eDP-1")
	if m.MoveToNewWorkspace(0, false, false, true) {
		t.Error("moved a window from an empty workspace")
	}
	if after, _ := placed(m, "eDP-1"); len(after) != len(before) {
		t.Errorf("workspaces = %d, want still %d", len(after), len(before))
	}
}
