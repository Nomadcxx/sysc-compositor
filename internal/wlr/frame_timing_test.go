package wlr

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestDrawnFrameCountsTheRefreshesItMissed(t *testing.T) {
	const ms = time.Millisecond
	clock := screenClock{last: 100 * ms, refresh: 10 * ms}
	for name, step := range map[string]struct {
		clock          screenClock
		started, shown time.Duration
		missed         int
		timed          bool
	}{
		"on time":              {clock, 101 * ms, 110 * ms, 0, true},
		"a little early":       {clock, 101 * ms, 110*ms - 200_000, 0, true},
		"a little late":        {clock, 101 * ms, 110*ms + 200_000, 0, true},
		"one refresh late":     {clock, 101 * ms, 120 * ms, 1, true},
		"three refreshes late": {clock, 101 * ms, 140 * ms, 3, true},
		"drawn late in one":    {clock, 109 * ms, 110 * ms, 0, true},
		"after a pause":        {clock, 1005 * ms, 1020 * ms, 1, true},
		"shown at once":        {clock, 101 * ms, 101 * ms, 0, true}, // headless
		"VRR":                  {screenClock{last: 100 * ms}, 101 * ms, 125 * ms, 0, false},
		"nothing shown before": {screenClock{refresh: 10 * ms}, 101 * ms, 125 * ms, 0, false},
	} {
		missed, timed := drawnFrame{started: step.started, clock: step.clock}.missed(step.shown)
		if missed != step.missed || timed != step.timed {
			t.Errorf("%s: missed %d, timed %v, want %d, %v", name, missed, timed, step.missed, step.timed)
		}
	}
}

// Each frame an output draws is matched with the moment it showed.
func TestShownFramesAreTimed(t *testing.T) {
	c := newNested(t)
	const want = 10
	var timed atomic.Int32
	c.frameTimed = func(_ drawnFrame, _ int, took time.Duration) {
		if took < 0 || took > time.Second {
			t.Errorf("a frame took %v to show", took)
		}
		timed.Add(1)
	}
	runClient(t, c, []string{"weston-simple-shm"}, []string{"WAYLAND_DEBUG=client"}, func(string) bool {
		return timed.Load() >= want
	})
	if got := timed.Load(); got < want {
		t.Fatalf("%d frames were timed before the run ended, want %d", got, want)
	}
}
