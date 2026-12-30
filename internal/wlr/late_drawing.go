package wlr

import (
	"slices"
	"time"
)

const (
	// lateSamples is how many frames the slowest is taken from.
	lateSamples = 128
	// lateMargin covers what isn't measured: waking up, and the driver taking
	// the frame.
	lateMargin = 1500 * time.Microsecond
	// lateWorth is the shortest wait worth a timer.
	lateWorth = 500 * time.Microsecond
	// latePatience is how many frames have to make their refresh before the
	// room taken after a miss shrinks. Each miss doubles it.
	latePatience    = 600
	latePatienceMax = 16 * latePatience
	// lateExtraMax leaves no refresh time to wait at 25 Hz or more.
	lateExtraMax = 40 * time.Millisecond
)

// lateDrawing learns how long an output's drawing can wait, for a frame to
// hold the newest content and still make its refresh.
type lateDrawing struct {
	costs            [lateSamples]time.Duration // the last frames, in a ring
	seen             int
	extra            time.Duration // room taken after misses
	patience, onTime int
}

// shown takes how a frame went: what drawing it took, and the refreshes it
// missed. Only a frame that waited says anything about waiting too long.
func (l *lateDrawing) shown(cost time.Duration, missed int, waited bool) {
	l.costs[l.seen%lateSamples] = cost
	l.seen++
	switch {
	case missed > 0:
		l.onTime = 0
		if waited {
			l.extra = min(2*l.extra+2*lateMargin, lateExtraMax)
			l.patience = min(max(2*l.patience, latePatience), latePatienceMax)
		}
	case l.extra > 0:
		if l.onTime++; l.onTime >= l.patience {
			l.onTime = 0
			if l.extra = l.extra * 3 / 4; l.extra < lateMargin/4 {
				l.extra = 0
			}
		}
	}
}

// budget is how long before a refresh drawing has to start to make it.
func (l *lateDrawing) budget() time.Duration {
	return slices.Max(l.costs[:]) + lateMargin + l.extra
}

// drawAt is when to draw a frame asked for now, or 0 for at once.
func (l *lateDrawing) drawAt(clock screenClock, now time.Duration) time.Duration {
	// The prediction drifts while an output shows nothing.
	if l.seen < lateSamples || clock.refresh <= 0 || clock.last <= 0 || now-clock.last > time.Second {
		return 0
	}
	at := clock.next(now) - l.budget()
	if at < now+lateWorth {
		return 0
	}
	return at
}
