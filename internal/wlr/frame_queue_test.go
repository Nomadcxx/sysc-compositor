package wlr

import (
	"slices"
	"testing"
	"time"
)

// fakeSurface applies commits in order, as wlroots does: one that is locked
// stops those behind it.
type fakeSurface struct {
	queue   frameQueue
	seq     uint32
	cached  []uint32
	locks   map[uint32]int
	applied []uint32
}

func newFakeSurface() *fakeSurface {
	s := &fakeSurface{locks: map[uint32]int{}}
	s.queue.release = s.unlock
	return s
}

func (s *fakeSurface) commit(set, wait, timed bool) uint32 {
	s.seq++
	seq := s.seq
	if s.queue.add(seq, set, wait) {
		s.locks[seq]++
	}
	if timed {
		s.locks[seq]++
	}
	s.cached = append(s.cached, seq)
	s.flush()
	return seq
}

func (s *fakeSurface) unlock(seq uint32) {
	s.locks[seq]--
	s.flush()
}

func (s *fakeSurface) flush() {
	for len(s.cached) > 0 && s.locks[s.cached[0]] == 0 {
		seq := s.cached[0]
		s.cached = s.cached[1:]
		s.applied = append(s.applied, seq)
		s.queue.applied(seq, true, time.Time{})
	}
}

func TestFrameQueue(t *testing.T) {
	expect := func(t *testing.T, s *fakeSurface, stage string, want ...uint32) {
		t.Helper()
		if !slices.Equal(s.applied, want) {
			t.Errorf("%s: applied %v, want %v", stage, s.applied, want)
		}
	}
	t.Run("one frame a refresh", func(t *testing.T) {
		s := newFakeSurface()
		for range 3 {
			s.commit(true, true, false)
		}
		expect(t, s, "queued", 1)
		s.queue.drawn()
		expect(t, s, "drawn", 1, 2)
		s.queue.drawn()
		s.queue.drawn()
		expect(t, s, "all drawn", 1, 2, 3)
		s.commit(true, true, false)
		expect(t, s, "nothing to wait for", 1, 2, 3, 4)
	})
	t.Run("a commit that only waits", func(t *testing.T) {
		s := newFakeSurface()
		s.commit(true, true, false)
		s.commit(false, true, false)
		s.commit(true, true, false)
		s.commit(true, true, false)
		expect(t, s, "queued", 1)
		s.queue.drawn()
		expect(t, s, "drawn", 1, 2, 3)
	})
	t.Run("a commit that waits for nothing keeps its place", func(t *testing.T) {
		s := newFakeSurface()
		s.commit(true, true, false)
		s.commit(true, true, false)
		s.commit(false, false, false)
		expect(t, s, "queued", 1)
		s.queue.drawn()
		expect(t, s, "drawn", 1, 2, 3)
	})
	t.Run("behind a frame that waits for its time", func(t *testing.T) {
		s := newFakeSurface()
		timed := s.commit(true, true, true)
		s.commit(true, true, false)
		expect(t, s, "queued")
		s.queue.drawn()
		expect(t, s, "the screen refreshed meanwhile")
		s.unlock(timed)
		expect(t, s, "its time came", 1)
		s.queue.drawn()
		expect(t, s, "drawn", 1, 2)
	})
	t.Run("released, then waits for its time", func(t *testing.T) {
		s := newFakeSurface()
		s.commit(true, true, false)
		timed := s.commit(true, true, true)
		s.commit(true, true, false)
		s.queue.drawn()
		s.queue.drawn()
		expect(t, s, "held by its time", 1)
		s.unlock(timed)
		expect(t, s, "its time came", 1, 2)
		s.queue.drawn()
		expect(t, s, "drawn", 1, 2, 3)
	})
	t.Run("skipped while nobody sees them", func(t *testing.T) {
		s := newFakeSurface()
		s.commit(true, true, false)
		s.commit(true, true, false)
		s.commit(false, true, false)
		timed := s.commit(true, true, true)
		s.commit(true, true, false)
		s.queue.skip()
		expect(t, s, "up to the one that waits for its time", 1, 2, 3)
		s.unlock(timed)
		expect(t, s, "its time came", 1, 2, 3, 4)
		s.queue.skip()
		expect(t, s, "skipped", 1, 2, 3, 4, 5)
		s.commit(true, true, false)
		expect(t, s, "the next waits for nothing", 1, 2, 3, 4, 5, 6)
	})
	t.Run("not mapped", func(t *testing.T) {
		var q frameQueue
		q.release = func(uint32) {}
		q.add(1, true, false)
		if q.applied(1, false, time.Time{}) || q.barrier {
			t.Error("an unmapped surface set the barrier")
		}
	})
}

func TestScreenClock(t *testing.T) {
	const ms = time.Millisecond
	fixed := screenClock{last: 100 * ms, refresh: 10 * ms}
	for _, step := range []struct {
		clock             screenClock
		target, now, want time.Duration
	}{
		{fixed, 90 * ms, 101 * ms, 0},
		{fixed, 110 * ms, 101 * ms, 0},                // the next refresh
		{fixed, 110*ms + 400_000, 101 * ms, 0},        // rounding
		{fixed, 111 * ms, 101 * ms, 111*ms + 250_000}, // drawn after 110, shows at 120
		{fixed, 120 * ms, 101 * ms, 111*ms + 250_000},
		{fixed, 145 * ms, 101 * ms, 141*ms + 250_000},
		{fixed, 125 * ms, 119 * ms, 121*ms + 250_000},
		{screenClock{last: 100 * ms}, 145 * ms, 101 * ms, 145 * ms}, // VRR
		{screenClock{last: 100 * ms}, 101 * ms, 101 * ms, 0},
		{screenClock{refresh: 10 * ms}, 105 * ms, 101 * ms, 0}, // nothing shown yet
	} {
		if got := step.clock.drawAt(step.target, step.now); got != step.want {
			t.Errorf("%+v: target %v at %v: draw at %v, want %v", step.clock, step.target, step.now, got, step.want)
		}
	}
}
