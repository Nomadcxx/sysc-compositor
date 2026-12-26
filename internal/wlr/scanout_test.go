package wlr

import (
	"testing"
	"time"
)

// TestScanoutLogWaitsForASettledState: a state is reported once it has held for
// half a second, and only while a fullscreen window is shown or has just gone.
func TestScanoutLogWaitsForASettledState(t *testing.T) {
	var log scanoutLog
	start := time.Unix(0, 0)
	for _, step := range []struct {
		ms             int
		reason, window string
		want           string
	}{
		{0, "composited", "", ""},
		{900, "composited", "", ""},
		{1000, "composited", "game", ""},
		{1400, "active", "game", ""},
		{1899, "active", "game", ""},
		{1900, "active", "game", "direct scanout on (\"game\")"},
		{2500, "active", "game", ""},
		{2600, "composited", "game", ""},
		{2700, "active", "game", ""}, // an overlay came and went
		{3300, "active", "game", ""},
		{3400, "color", "game", ""},
		{3900, "color", "game", "direct scanout off: color (\"game\")"},
		{4000, "composited", "", ""},
		{4500, "composited", "", "direct scanout off"},
		{5100, "no_candidate", "", ""},
	} {
		line, ok := log.observe(start.Add(time.Duration(step.ms)*time.Millisecond), step.reason, step.window)
		if line != step.want || ok != (step.want != "") {
			t.Errorf("%d ms, %s, %q: logged %q, %t, want %q", step.ms, step.reason, step.window, line, ok, step.want)
		}
	}
}
