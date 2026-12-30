package wm

import "testing"

// TestWindowOutputMatchesTheSnapshot: the direct lookup names the output the
// snapshot does, wherever the window is.
func TestWindowOutputMatchesTheSnapshot(t *testing.T) {
	m := scratchpadModel()
	m.MapWindow(3, "DP-2")
	check := func(step string) {
		t.Helper()
		listed := map[uint64]bool{}
		for _, window := range m.Snapshot().Windows {
			listed[window.ID] = true
			if got, ok := m.WindowOutput(window.ID); !ok || got != window.Output {
				t.Errorf("%s: window %d on %q, %t, want %q", step, window.ID, got, ok, window.Output)
			}
		}
		for id := uint64(1); id <= 4; id++ {
			if _, ok := m.WindowOutput(id); ok != listed[id] {
				t.Errorf("%s: window %d found %t, listed %t", step, id, ok, listed[id])
			}
		}
	}
	check("mapped")
	m.MoveWindowToOutput(1, "DP-2", false)
	m.MoveToScratchpad(2, "")
	check("moved and hidden")
	m.RemoveOutput("DP-2")
	check("unplugged")
	m.RemoveOutput("DP-1")
	check("no outputs")
}
