package layout

import "testing"

func gestureStrip(t *testing.T, count int) *Workspace {
	t.Helper()
	w := NewWorkspace(Bounds{Width: 1000, Height: 800}, 400, 10)
	for id := uint64(1); id <= uint64(count); id++ {
		w.AddWindow(id)
	}
	return w
}

// Columns of 400 with gaps of 10 start at 0, 410, 820, 1230 and 1640.
func TestSettleViewSnapsAndFocusesAsNiri(t *testing.T) {
	for _, test := range []struct {
		name            string
		target          float64
		forward         bool
		offset, focused int
	}{
		// Column 3's left edge, less the padding; column 4 fits beside it.
		{"left edge, forwards", 805, true, 810, 3},
		{"left edge, backwards", 805, false, 810, 2},
		// Column 4's right edge: 1230 + 400 + 10 - 1000.
		{"right edge, forwards", 650, true, 640, 3},
		{"right edge, backwards", 650, false, 640, 2},
		{"before the first column", -900, false, -10, 0},
		{"past the last column", 5000, true, 1050, 4},
	} {
		w := gestureStrip(t, 5)
		w.SettleView(test.target, test.forward)
		if w.viewOffset != test.offset || w.focused != test.focused {
			t.Errorf("%s: offset %d focus %d, want %d and %d", test.name, w.viewOffset, w.focused, test.offset, test.focused)
		}
	}
}

func TestSettleViewCentersWhenTheFocusedColumnAlwaysIs(t *testing.T) {
	w := gestureStrip(t, 3)
	w.SetCenterFocusedColumn(CenterFocusedColumnAlways)
	w.SettleView(150, true)
	if w.viewOffset != 110 || w.focused != 1 {
		t.Errorf("offset %d focus %d, want the second column centered at 110", w.viewOffset, w.focused)
	}
}

func TestSettleViewWithNoColumns(t *testing.T) {
	w := NewWorkspace(Bounds{Width: 1000, Height: 800}, 400, 10)
	if w.SettleView(300, true) || w.viewOffset != 0 {
		t.Errorf("an empty strip settled at %d", w.viewOffset)
	}
}
