package wm

import (
	"slices"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

func TestOutputLayoutMergesBeforeWorkspaceLayout(t *testing.T) {
	gaps, wide, narrow := 30, 600, 300
	m := New(WorkspaceConfig{Name: "own", Layout: &WorkspaceLayout{FixedColumnWidth: &narrow}})
	m.AddOutput("DP-1", layout.Bounds{Width: 1920, Height: 1080}, 400, 10)
	m.SetOutputLayout("DP-1", &WorkspaceLayout{Gaps: &gaps, FixedColumnWidth: &wide})
	own, _ := m.WorkspaceIDByName("own")
	m.MapWindowToWorkspace(1, own)
	for _, w := range m.Snapshot().Windows {
		if w.Tile.Width != narrow || w.Tile.X != gaps {
			t.Fatalf("workspace layout = %+v", w.Tile)
		}
	}
	m.FocusWorkspace("DP-1", 2)
	m.MapWindow(2, "DP-1")
	for _, w := range m.Snapshot().Windows {
		if w.ID == 2 && (w.Tile.Width != wide || w.Tile.X != gaps) {
			t.Fatalf("output layout = %+v", w.Tile)
		}
	}
	m.SetOutputLayout("DP-1", nil)
	for _, w := range m.Snapshot().Windows {
		if w.ID == 2 && w.Tile.Width != 400 {
			t.Fatalf("global layout not restored: %+v", w.Tile)
		}
	}
}

func TestWorkspaceTabSpaceReloadIsNotLost(t *testing.T) {
	first := &WorkspaceLayout{TabSpace: &layout.TabSpace{Size: 4}}
	m := New(WorkspaceConfig{Name: "own", Layout: first})
	m.AddOutput("DP-1", layout.Bounds{Width: 1000, Height: 800}, 500, 16)
	if !m.SetWorkspaceConfig([]WorkspaceConfig{{Name: "own", Layout: &WorkspaceLayout{TabSpace: &layout.TabSpace{Size: 10}}}}) {
		t.Fatal("tab space change was mistaken for an unchanged layout")
	}
}

func TestOutputTabSpaceMergesWorkspaceFields(t *testing.T) {
	base := config.TabIndicator{Width: 8, Gap: 1, PlaceWithinColumn: true, Position: config.TabIndicatorBottom}
	global := config.TabIndicator{Width: 4, Gap: 1, PlaceWithinColumn: true, Position: config.TabIndicatorLeft}
	gap := 2.0
	merged := (&WorkspaceLayout{ConfigTabIndicator: &base}).merged(&WorkspaceLayout{ConfigTabIndicator: &global, TabIndicatorPart: config.TabIndicatorPart{Gap: &gap}})
	if merged.TabSpace == nil || merged.TabSpace.Size != 10 || merged.TabSpace.Side != layout.TabBottom {
		t.Fatalf("merged tab space = %+v", merged.TabSpace)
	}
}

// TestOutputKeepsItsOwnEmptyWorkspaceAboveFirst: an output's setting wins over
// the config's either way, and only on that output.
func TestOutputKeepsItsOwnEmptyWorkspaceAboveFirst(t *testing.T) {
	shape := func(m *Model, output string) (windows []int) {
		for _, workspace := range m.Snapshot().Workspaces {
			if workspace.Output == output {
				windows = append(windows, len(workspace.WindowIDs))
			}
		}
		return windows
	}
	for _, global := range []bool{false, true} {
		m := New()
		m.SetEmptyWorkspaceAboveFirst(global)
		for i, name := range []string{"DP-1", "DP-2"} {
			m.AddOutput(name, layout.Bounds{X: i * 1000, Width: 1000, Height: 800}, 400, 10)
			m.MapWindow(uint64(i+1), name)
		}
		own := !global
		m.SetOutputLayout("DP-1", &WorkspaceLayout{EmptyWorkspaceAboveFirst: &own})
		above, plain := "DP-1", "DP-2"
		if global {
			above, plain = plain, above
		}
		if got := shape(m, above); !slices.Equal(got, []int{0, 1, 0}) {
			t.Errorf("config %v: %s has %v windows per workspace, want an empty one on top", global, above, got)
		}
		if got := shape(m, plain); !slices.Equal(got, []int{1, 0}) {
			t.Errorf("config %v: %s has %v windows per workspace, want none on top", global, plain, got)
		}
	}
}

// TestWindowsChooseWidthMerges: the last layout that sets a default column width
// decides, and an empty block counts as setting it.
func TestWindowsChooseWidthMerges(t *testing.T) {
	fixed := 300
	choose, set := &WorkspaceLayout{WindowsChooseWidth: true}, &WorkspaceLayout{FixedColumnWidth: &fixed}
	for _, test := range []struct {
		global            bool
		output, workspace *WorkspaceLayout
		want              bool
	}{
		{false, nil, nil, false},
		{true, nil, nil, true},
		{true, set, nil, false},
		{false, choose, nil, true},
		{false, choose, set, false},
		{false, set, choose, true},
		{true, &WorkspaceLayout{}, &WorkspaceLayout{}, true},
	} {
		m := New(WorkspaceConfig{Name: "own", Layout: test.workspace})
		m.SetWindowsChooseWidth(test.global)
		m.AddOutput("DP-1", layout.Bounds{Width: 1000, Height: 800}, 400, 10)
		m.SetOutputLayout("DP-1", test.output)
		own, _ := m.WorkspaceIDByName("own")
		if got := m.WindowsChooseWidth(own); got != test.want {
			t.Errorf("config %v, output %+v, workspace %+v: %v, want %v", test.global, test.output, test.workspace, got, test.want)
		}
	}
}
