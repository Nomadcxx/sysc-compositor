package wlr

import (
	"slices"
	"time"
)

// frameQueue decides when the frames a client queued on one surface with fifo-v1
// may be applied. A frame can set a barrier, which stands until an output has
// drawn that frame, and can wait for the barrier before it.
type frameQueue struct {
	barrier bool
	since   time.Time
	// commits are, in order, those held back and those that will set the
	// barrier once something else, such as a timestamp, lets them through.
	commits []queuedCommit
	release func(seq uint32)
}

type queuedCommit struct {
	seq       uint32
	set, held bool
}

// add takes a commit before it is applied and reports whether to hold it back.
// It waits for a frame that is itself still queued too: applied right behind
// that frame, it would replace it unseen.
func (q *frameQueue) add(seq uint32, set, wait bool) bool {
	hold := wait && (q.barrier || slices.ContainsFunc(q.commits, func(c queuedCommit) bool { return c.set }))
	if set || hold {
		q.commits = append(q.commits, queuedCommit{seq, set, hold})
	}
	return hold
}

// applied takes the commit the surface shows now and reports whether it set
// the barrier. A surface that is not mapped has nothing to wait for.
func (q *frameQueue) applied(seq uint32, mapped bool, now time.Time) bool {
	set := false
	q.commits = slices.DeleteFunc(q.commits, func(c queuedCommit) bool {
		done := int32(c.seq-seq) <= 0
		set = set || done && c.set
		return done
	})
	if set && mapped {
		q.barrier, q.since = true, now
		return true
	}
	q.next()
	return false
}

// drawn clears the barrier and lets the next frame through.
func (q *frameQueue) drawn() {
	q.barrier = false
	q.next()
}

// skip lets everything through that only waits for frames to be drawn.
func (q *frameQueue) skip() {
	for q.barrier {
		q.drawn()
	}
}

// next releases held commits up to the first that sets the barrier again.
// Releasing one may apply it at once, which comes back here through applied.
func (q *frameQueue) next() {
	for !q.barrier && len(q.commits) > 0 && q.commits[0].held {
		commit := q.commits[0]
		if commit.set {
			q.commits[0].held = false
		} else {
			q.commits = slices.Delete(q.commits, 0, 1)
		}
		q.release(commit.seq)
	}
}

// presentSlack is how much too early a frame may show: clients work out their
// timestamps from rounded refresh times, and strictness would cost them a
// whole refresh.
const presentSlack = 500 * time.Microsecond

// screenClock predicts when an output shows what it draws. The times are
// CLOCK_MONOTONIC. A refresh of 0 means whenever it is drawn, as with VRR.
type screenClock struct {
	last, refresh time.Duration
}

// next is when a frame drawn now shows.
func (s screenClock) next(now time.Duration) time.Duration {
	if s.refresh <= 0 {
		return now
	}
	if s.last <= 0 || s.last > now {
		return now + s.refresh
	}
	return s.last + ((now-s.last)/s.refresh+1)*s.refresh
}

// showsAt is when a frame drawn now shows, on an output whose clock is that of
// its full refresh rate. With VRR it shows at once, but not sooner than a
// refresh after the last one.
func (s screenClock) showsAt(now time.Duration, vrr bool) time.Duration {
	if vrr && now-s.last > s.refresh {
		return now
	}
	return s.next(now)
}

// drawAt is when to draw a frame for it to show at target or right after, or 0
// for now.
func (s screenClock) drawAt(target, now time.Duration) time.Duration {
	next := s.next(now)
	if target <= next+presentSlack {
		return 0
	}
	if s.refresh <= 0 {
		return target
	}
	refreshes := (target - presentSlack - next + s.refresh - 1) / s.refresh
	// A little after the refresh before, so as not to be ready for that one.
	return next + (refreshes-1)*s.refresh + s.refresh/8
}
