package wlr

import (
	"testing"
	"time"
)

// A surface that keeps changing stops costing a copy per commit; one that
// changes now and then never reaches that state.
func TestRendererBackupPace(t *testing.T) {
	start := time.Now()
	for _, tc := range []struct {
		name    string
		gap     time.Duration
		commits int
		want    bool
	}{
		{"two quick commits", 16 * time.Millisecond, 2, false},
		{"video", 16 * time.Millisecond, 30, true},
		{"blinking cursor", 500 * time.Millisecond, 30, false},
	} {
		var pace commitPace
		var streaming bool
		for i := range tc.commits {
			streaming = pace.streaming(start.Add(time.Duration(i) * tc.gap))
		}
		if streaming != tc.want {
			t.Errorf("%s: streaming %v, want %v", tc.name, streaming, tc.want)
		}
	}
}

// The SHM backup patches in only what a commit damaged, in buffer pixels,
// and falls back to a full copy when the buffer changed shape.
func TestRendererBackupCopiesOnlyDamage(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		width, sourceWidth, scale int
		buffer, surface           rect
		want                      int
	}{
		{"buffer damage", 8, 8, 1, rect{1, 0, 2, 1}, rect{}, 2},
		{"surface damage at scale 2", 8, 8, 2, rect{}, rect{0, 1, 1, 1}, 4},
		{"no damage", 8, 8, 1, rect{}, rect{}, 0},
		{"damage past the buffer", 8, 8, 1, rect{6, 3, 5, 5}, rect{}, 2},
		{"resized buffer", 8, 6, 1, rect{0, 0, 1, 1}, rect{}, -1},
	} {
		if got := patchBufferPixelsForTest(tc.width, 4, tc.sourceWidth, tc.scale, tc.buffer, tc.surface); got != tc.want {
			t.Errorf("%s: %d pixels changed, want %d", tc.name, got, tc.want)
		}
	}
}
