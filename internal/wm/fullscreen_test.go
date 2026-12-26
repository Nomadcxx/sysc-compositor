package wm

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

var (
	fullscreenOutput = layout.Bounds{Width: 1000, Height: 840}
	fullscreenUsable = layout.Bounds{Y: 40, Width: 1000, Height: 800}
)

func fullscreenModel(t *testing.T, windows uint64) *Model {
	t.Helper()
	m := New()
	m.AddOutput("DP-1", fullscreenUsable, 400, 10)
	m.SetOutputArea("DP-1", fullscreenOutput)
	for id := uint64(1); id <= windows; id++ {
		m.MapWindow(id, "DP-1")
	}
	return m
}

func wantCoversOutput(t *testing.T, m *Model, id uint64, area layout.Bounds) {
	t.Helper()
	w, _ := windowSnapshot(m, id)
	if got := (layout.Bounds{X: w.Tile.X, Y: w.Tile.Y, Width: w.Tile.Width, Height: w.Tile.Height}); !w.Fullscreen || got != area {
		t.Errorf("window %d: fullscreen %t at %+v, want it to cover %+v", id, w.Fullscreen, got, area)
	}
}

func TestFullscreenWindowCoversTheOutputAndKeepsItsNeighbours(t *testing.T) {
	m := fullscreenModel(t, 3)
	m.FocusWindow(2)
	m.SetFullscreen(2, true)
	wantCoversOutput(t, m, 2, fullscreenOutput)
	m.SetOutputGeometry("DP-1", fullscreenUsable, 400, 10)
	wantCoversOutput(t, m, 2, fullscreenOutput)
	m.FocusColumnRight()
	if id, _ := m.ActiveWindow(); id != 3 {
		t.Fatalf("focus right of fullscreen = %d, want 3", id)
	}
	if w, _ := windowSnapshot(m, 3); !w.Tile.Visible || w.Tile.X < 0 || w.Tile.X+w.Tile.Width > 1000 {
		t.Errorf("focused neighbour = %+v, want it in view", w.Tile)
	}
	m.FocusColumnLeft()
	wantCoversOutput(t, m, 2, fullscreenOutput)
}

func TestTabsGoFullscreenTogether(t *testing.T) {
	m := fullscreenModel(t, 2)
	m.ConsumeOrExpelWindowLeft(nil)
	m.SetColumnDisplay(layout.ColumnDisplayTabbed)
	m.SetFullscreen(2, true)
	wantCoversOutput(t, m, 1, fullscreenOutput)
	wantCoversOutput(t, m, 2, fullscreenOutput)
	m.SetFullscreen(1, false)
	if w, _ := windowSnapshot(m, 2); w.Fullscreen {
		t.Error("the other tab stayed fullscreen")
	}
}

func TestFullscreenFollowsTheWindow(t *testing.T) {
	m := fullscreenModel(t, 2)
	other := layout.Bounds{X: 1000, Width: 1920, Height: 1080}
	m.AddOutput("DP-2", other, 600, 10)
	m.SetFullscreen(2, true)
	m.MoveWindowToOutput(2, "DP-2", true)
	wantCoversOutput(t, m, 2, other)

	// A client that unmaps and maps again is still fullscreen.
	m.RemoveWindow(2)
	m.RemapWindow(2, 9, "DP-1")
	wantCoversOutput(t, m, 9, fullscreenOutput)
	m.SetFullscreen(9, false)
	if w, _ := windowSnapshot(m, 9); w.Fullscreen {
		t.Error("window could not leave fullscreen after it mapped again")
	}
}
