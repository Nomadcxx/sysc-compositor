package layout

import (
	"reflect"
	"testing"
)

// TestReplaceWindowKeepsThePlace: in every mode, tiled in a shared column,
// floating or fullscreen, the new window has the old one's place, size and
// focus, and swapping back gives the layout there was.
func TestReplaceWindowKeepsThePlace(t *testing.T) {
	for _, mode := range []Mode{ModeScrolling, ModeMaster, ModeDwindle} {
		for name, prepare := range map[string]func(*Workspace){
			"tiled":      func(w *Workspace) {},
			"floating":   func(w *Workspace) { w.SetWindowFloating(2, true, Bounds{X: 30, Y: 40, Width: 300, Height: 200}) },
			"fullscreen": func(w *Workspace) { w.SetFullscreen(2, true) },
		} {
			w := NewWorkspace(Bounds{Width: 1600, Height: 1000}, 500, 10)
			w.SetMode(mode, 0.5)
			for id := uint64(1); id <= 4; id++ {
				w.AddWindow(id)
			}
			w.FocusWindow(2)
			prepare(w)
			before := w.Placements()
			if !w.ReplaceWindow(2, 9) {
				t.Fatalf("%v %s: not replaced", mode, name)
			}
			after := w.Placements()
			for i := range after {
				if after[i].ID == 9 {
					after[i].ID = 2
				}
			}
			if !reflect.DeepEqual(after, before) {
				t.Errorf("%v %s: placements\n%+v\nwant\n%+v", mode, name, after, before)
			}
			if got, _ := w.FocusedWindow(); got != 9 {
				t.Errorf("%v %s: focus on %d, want 9", mode, name, got)
			}
			w.ReplaceWindow(9, 2)
			if got := w.Placements(); !reflect.DeepEqual(got, before) {
				t.Errorf("%v %s: swapped back %+v, want %+v", mode, name, got, before)
			}
			if w.ReplaceWindow(7, 8) || w.ReplaceWindow(2, 3) {
				t.Errorf("%v %s: replaced a missing window, or by one already there", mode, name)
			}
		}
	}
}
