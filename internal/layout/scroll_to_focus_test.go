package layout

import "testing"

func TestScrollToFocusIsThePartOfTheViewThatMoves(t *testing.T) {
	ws := NewWorkspace(Bounds{Width: 1000, Height: 800}, 600, 0)
	ws.AddWindow(1)
	ws.AddWindow(2)
	before := ws.viewOffset
	if got := ws.ScrollToFocus(2); got != 0 {
		t.Errorf("focused column scrolls by %v, want 0", got)
	}
	// Columns 0-600 and 600-1200; the view shows 200-1200.
	if got := ws.ScrollToFocus(1); got != 0.2 {
		t.Errorf("first column scrolls by %v, want 0.2", got)
	}
	if ws.viewOffset != before || ws.focused != 1 {
		t.Errorf("asking moved the view to %d or the focus to %d", ws.viewOffset, ws.focused)
	}
}
