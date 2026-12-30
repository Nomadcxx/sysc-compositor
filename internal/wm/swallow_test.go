package wm

import "testing"

func wantPlace(t *testing.T, m *Model, step string, id uint64, want WindowSnapshot) {
	t.Helper()
	got, ok := windowPlace(m, id)
	want.ID, want.Tile.ID = id, id
	if !ok || got != want {
		t.Errorf("%s: window %d is at %+v, want %+v", step, id, got, want)
	}
}

// TestSwallowTakesThePlaceAndGivesItBack: the new window has the terminal's
// place and focus; the terminal returns when it closes, wherever it is by then.
func TestSwallowTakesThePlaceAndGivesItBack(t *testing.T) {
	m := scratchpadModel()
	m.FocusWindow(1)
	place, _ := windowPlace(m, 1)
	if !m.SwallowWindow(1, 9) || !m.IsHidden(1) || m.SwallowedBy(1) != 9 {
		t.Fatal("window 9 did not swallow 1")
	}
	wantPlace(t, m, "swallowed", 9, place)
	wantActive(t, m, "swallowed", 9)
	if _, ok := windowPlace(m, 1); ok {
		t.Error("the terminal still has a place")
	}
	if m.SwallowWindow(1, 10) || m.SwallowWindow(2, 9) || m.SwallowWindow(77, 11) {
		t.Error("swallowed a hidden or missing window, or with one that has a place")
	}

	m.MoveWindowToOutput(9, "DP-2", true)
	place, _ = windowPlace(m, 9)
	m.DestroyWindow(9)
	wantPlace(t, m, "closed", 1, place)
	wantActive(t, m, "closed", 1)
	if m.IsHidden(1) {
		t.Error("the terminal is still hidden")
	}
}

// TestSwallowedTerminalDoesNotReturnFullscreen: a video that closes while
// fullscreen gives back the window the terminal was.
func TestSwallowedTerminalDoesNotReturnFullscreen(t *testing.T) {
	m := scratchpadModel()
	place, _ := windowPlace(m, 2)
	m.SwallowWindow(2, 9)
	m.SetFullscreen(9, true)
	m.RemoveWindow(9)
	wantPlace(t, m, "closed", 2, place)

	m.SetFullscreen(2, true)
	m.SwallowWindow(2, 10)
	m.RemoveWindow(10)
	if window, _ := windowPlace(m, 2); !window.Fullscreen {
		t.Error("a fullscreen terminal lost it")
	}
}

// TestSwallowedTerminalGoesAlone: when the terminal goes first, closing the
// other window brings nothing back.
func TestSwallowedTerminalGoesAlone(t *testing.T) {
	m := scratchpadModel()
	m.SwallowWindow(2, 9)
	m.DestroyWindow(2)
	if _, ok := windowPlace(m, 9); !ok || m.SwallowedBy(2) != 0 {
		t.Fatal("the window went with its terminal")
	}
	m.DestroyWindow(9)
	if _, ok := windowPlace(m, 2); ok {
		t.Error("a destroyed terminal came back")
	}
	wantActive(t, m, "both gone", 1)
}

// TestSwallowInAScratchpad: the scratchpad has the window in the terminal's
// place, and the terminal when it closes, hidden or shown.
func TestSwallowInAScratchpad(t *testing.T) {
	m := scratchpadModel()
	m.ShowInScratchpad(2, "")
	place, _ := windowPlace(m, 2)
	m.SwallowWindow(2, 9)
	wantPlace(t, m, "swallowed", 9, place)
	m.ToggleScratchpad("")
	if _, ok := windowPlace(m, 2); ok || !m.InHiddenScratchpad(9) || !m.IsHidden(2) {
		t.Error("hiding the window showed the terminal")
	}
	m.DestroyWindow(9)
	if !m.InHiddenScratchpad(2) {
		t.Fatal("the terminal did not take the hidden window's place")
	}
	m.ToggleScratchpad("")
	wantPlace(t, m, "shown", 2, place)
}
