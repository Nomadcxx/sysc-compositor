package wm

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

func scratchpadModel() *Model {
	m := New()
	m.AddOutput("DP-1", layout.Bounds{Width: 1600, Height: 1000}, 800, 0)
	m.AddOutput("DP-2", layout.Bounds{X: 1600, Width: 800, Height: 500}, 400, 0)
	m.MapWindow(1, "DP-1")
	m.MapWindow(2, "DP-1")
	return m
}

func windowPlace(m *Model, id uint64) (WindowSnapshot, bool) {
	for _, window := range m.Snapshot().Windows {
		if window.ID == id {
			return window, true
		}
	}
	return WindowSnapshot{}, false
}

func wantActive(t *testing.T, m *Model, step string, want uint64) {
	t.Helper()
	if got, _ := m.ActiveWindow(); got != want {
		t.Errorf("%s: window %d has the focus, want %d", step, got, want)
	}
}

// TestScratchpadHidesAndShows: a window goes out of the layout, comes back
// floating in the middle of the focused output, and keeps the place it is
// given there.
func TestScratchpadHidesAndShows(t *testing.T) {
	m := scratchpadModel()
	if !m.MoveToScratchpad(2, "") || !m.InHiddenScratchpad(2) {
		t.Fatal("the window did not go into the scratchpad")
	}
	if _, ok := windowPlace(m, 2); ok {
		t.Error("the hidden window still has a place")
	}
	wantActive(t, m, "hidden", 1)

	if !m.ToggleScratchpad("") {
		t.Fatal("nothing to show")
	}
	window, ok := windowPlace(m, 2)
	if want := (layout.Bounds{X: 200, Y: 125, Width: 1200, Height: 750}); !ok || !window.Tile.Floating ||
		window.Tile.X != want.X || window.Tile.Y != want.Y || window.Tile.Width != want.Width || window.Tile.Height != want.Height {
		t.Errorf("shown at %+v, want floating at %+v", window.Tile, want)
	}
	wantActive(t, m, "shown", 2)

	moved := layout.Bounds{X: 100, Y: 100, Width: 600, Height: 400}
	m.SetFloatingGeometry(2, moved)
	m.FocusWindow(1)
	m.ToggleScratchpad("") // hides it although another window has the focus
	if !m.InHiddenScratchpad(2) {
		t.Error("a second toggle did not hide the window")
	}
	m.ToggleScratchpad("")
	if window, _ := windowPlace(m, 2); window.Tile.X != 100 || window.Tile.Y != 100 || window.Tile.Width != 600 || window.Tile.Height != 400 {
		t.Errorf("came back at %+v, want %+v", window.Tile, moved)
	}
}

// TestScratchpadGoesRoundItsWindows, one at a time, and named ones apart.
func TestScratchpadGoesRoundItsWindows(t *testing.T) {
	m := scratchpadModel()
	m.MapWindow(3, "DP-1")
	m.MoveToScratchpad(1, "")
	m.MoveToScratchpad(2, "")
	m.MoveToScratchpad(3, "term")
	for i, want := range []uint64{1, 0, 2, 0, 1} {
		m.ToggleScratchpad("")
		wantActive(t, m, "toggle "+string(rune('1'+i)), want)
	}
	m.ToggleScratchpad("term")
	wantActive(t, m, "named", 3)
	if m.ToggleScratchpad("other") {
		t.Error("an empty scratchpad reported a window")
	}
}

// TestScratchpadFollowsTheFocus: a window shown on another workspace or output
// comes to the focused one instead of hiding.
func TestScratchpadFollowsTheFocus(t *testing.T) {
	m := scratchpadModel()
	m.MoveToScratchpad(2, "")
	m.ToggleScratchpad("")
	m.FocusWorkspaceDown()
	m.ToggleScratchpad("")
	wantActive(t, m, "other workspace", 2)
	m.FocusOutput("DP-2")
	m.ToggleScratchpad("")
	wantActive(t, m, "other output", 2)
	if window, _ := windowPlace(m, 2); window.Output != "DP-2" {
		t.Errorf("shown on %q, want DP-2", window.Output)
	}
	// Hidden there, it comes back scaled to the output it is shown on.
	m.ToggleScratchpad("")
	m.FocusOutput("DP-1")
	m.ToggleScratchpad("")
	if window, _ := windowPlace(m, 2); window.Output != "DP-1" || window.Tile.X < 0 || window.Tile.X >= 1600 {
		t.Errorf("back on %q at %+v", window.Output, window.Tile)
	}
}

// TestScratchpadLetsGo of a window that is tiled, closed or given a new ID,
// and shows a hidden one that is focused.
func TestScratchpadLetsGo(t *testing.T) {
	m := scratchpadModel()
	m.MoveToScratchpad(2, "")
	if !m.FocusWindow(2) || m.InHiddenScratchpad(2) {
		t.Error("focusing a hidden window did not show it")
	}
	wantActive(t, m, "focused", 2)
	m.SetWindowFloating(2, false, layout.Bounds{})
	if m.ToggleScratchpad("") {
		t.Error("a tiled window is still in the scratchpad")
	}
	m.MoveToScratchpad(2, "")
	m.RemoveWindow(2) // its client unmapped it while hidden
	if m.ToggleScratchpad("") {
		t.Error("an unmapped window was shown")
	}
	m.RemapWindow(2, 5, "DP-1")
	if !m.ToggleScratchpad("") || !m.InHiddenScratchpad(5) {
		t.Error("the remapped window left the scratchpad")
	}
	m.DestroyWindow(5)
	if m.ToggleScratchpad("") {
		t.Error("a closed window is still in the scratchpad")
	}
}

// TestScratchpadTakesFullscreenAndMaximizedWindows, which come back floating.
func TestScratchpadTakesFullscreenAndMaximizedWindows(t *testing.T) {
	for name, prepare := range map[string]func(*Model){
		"fullscreen": func(m *Model) { m.SetFullscreen(2, true) },
		"maximized":  func(m *Model) { m.SetMaximized(2, true) },
	} {
		m := scratchpadModel()
		prepare(m)
		if !m.MoveToScratchpad(2, "") {
			t.Errorf("%s: not taken", name)
			continue
		}
		m.ToggleScratchpad("")
		if window, _ := windowPlace(m, 2); !window.Tile.Floating || window.Fullscreen || m.IsMaximized(2) {
			t.Errorf("%s: came back as %+v", name, window)
		}
	}
}
