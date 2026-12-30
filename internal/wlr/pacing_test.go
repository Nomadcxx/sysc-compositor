package wlr

import (
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// appliedCommit is a commit that became a surface's content.
type appliedCommit struct {
	at    time.Duration
	frame uint32 // the frames its output had drawn by then
}

// runPacedClient gives steps a window that can queue frames, and take, which
// waits for count more commits to be applied and returns them.
func runPacedClient(t *testing.T, steps func(c *Compositor, view *toplevelView, client *testclient.ToplevelClient,
	pacing *testclient.Pacing, output unsafe.Pointer, take func(count int, limit time.Duration) []appliedCommit)) {
	t.Helper()
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true}})
	runTouchClients(t, c, 1, func(clients []*testclient.ToplevelClient, views []*toplevelView) {
		pacing, err := clients[0].StartPacing()
		if err != nil {
			t.Error(err)
			return
		}
		var output unsafe.Pointer
		applied := make(chan appliedCommit, 100)
		onCompositor(t, c, func() {
			for output = range c.sceneOutputs {
			}
			surface := views[0].toplevel.base.surface
			commit := AddListener(unsafe.Pointer(&surface.events.commit), func(unsafe.Pointer) {
				applied <- appliedCommit{pacingNow(), outputFramesForTest(output)}
			})
			var destroy *Listener
			destroy = AddListener(unsafe.Pointer(&surface.events.destroy), func(unsafe.Pointer) {
				c.drop(commit)
				c.drop(destroy)
			})
			c.keep(commit, destroy)
		})
		take := func(count int, limit time.Duration) (got []appliedCommit) {
			timeout := time.After(limit)
			for len(got) < count {
				select {
				case commit := <-applied:
					got = append(got, commit)
				case <-timeout:
					return got
				}
			}
			return got
		}
		steps(c, views[0], clients[0], pacing, output, take)
	})
}

// framesApart counts the neighbours with a drawn frame between them.
func framesApart(commits []appliedCommit) (apart int) {
	for i := 1; i < len(commits); i++ {
		if commits[i].frame != commits[i-1].frame {
			apart++
		}
	}
	return apart
}

// TestFifoDrawsEveryFrame: frames queued at once each get a refresh of their
// own, with or without damage. Without fifo only the last would be seen.
func TestFifoDrawsEveryFrame(t *testing.T) {
	runPacedClient(t, func(_ *Compositor, _ *toplevelView, _ *testclient.ToplevelClient, pacing *testclient.Pacing,
		_ unsafe.Pointer, take func(int, time.Duration) []appliedCommit) {
		const count = 10
		queue := func(frames ...testclient.Frame) []appliedCommit {
			t.Helper()
			var all []testclient.Frame
			for range count {
				all = append(all, frames...)
			}
			if err := pacing.Queue(all...); err != nil {
				t.Error(err)
			}
			got := take(len(all), 2*time.Second)
			if len(got) != len(all) {
				t.Errorf("%d of %d commits applied", len(got), len(all))
			}
			return got
		}
		if apart := framesApart(queue(testclient.Frame{Draw: true})); apart > 1 {
			t.Errorf("without fifo %d frames were drawn in between; the check below proves nothing", apart)
		}
		if apart := framesApart(queue(testclient.Frame{Set: true, Wait: true, Draw: true})); apart != count-1 {
			t.Errorf("%d of %d frames drawn", apart+1, count)
		}
		if apart := framesApart(queue(testclient.Frame{Set: true, Wait: true})); apart != count-1 {
			t.Errorf("without damage: %d of %d frames drawn", apart+1, count)
		}
		// NVIDIA and Mesa follow each frame with a commit that only waits.
		got := queue(testclient.Frame{Set: true, Wait: true, Draw: true}, testclient.Frame{Wait: true})
		var frames []appliedCommit
		for i := 0; i < len(got); i += 2 {
			frames = append(frames, got[i])
		}
		if apart := framesApart(frames); apart != count-1 {
			t.Errorf("with commits that only wait: %d of %d frames drawn", apart+1, count)
		}
		if err := pacing.Queue(testclient.Frame{Set: true, Wait: true, Draw: true}, testclient.Frame{Set: true, Wait: true, Draw: true}); err != nil {
			t.Error(err)
		}
		if err := pacing.Drop(); err != nil {
			t.Error(err)
		}
		if got := take(2, time.Second); len(got) != 2 {
			t.Errorf("%d of 2 commits applied after the fifo went", len(got))
		}
	})
}

// TestFifoMovesOnWhileHidden: about once a second a hidden window's queue is
// let through, all of it, so the client is never held for longer. With
// offscreen-fps its frames keep to that rate, and it is back at full speed as
// soon as it shows.
func TestFifoMovesOnWhileHidden(t *testing.T) {
	runPacedClient(t, func(c *Compositor, view *toplevelView, _ *testclient.ToplevelClient, pacing *testclient.Pacing,
		_ unsafe.Pointer, take func(int, time.Duration) []appliedCommit) {
		workspace := func(move func() bool) {
			t.Helper()
			onCompositor(t, c, func() {
				if !move() {
					t.Error("the workspace did not change")
				}
				c.applyWorkspaceModel()
			})
		}
		// round queues count frames and returns how long they took.
		round := func(stage string, count int, limit time.Duration) time.Duration {
			t.Helper()
			start := pacingNow()
			var frames []testclient.Frame
			for range count {
				frames = append(frames, testclient.Frame{Set: true, Wait: true, Draw: true})
			}
			if err := pacing.Queue(frames...); err != nil {
				t.Error(err)
			}
			got := take(count, limit)
			if len(got) != count {
				t.Errorf("%s: %d of %d frames applied in %v", stage, len(got), count, limit)
				return limit
			}
			return got[count-1].at - start
		}
		workspace(c.model.FocusWorkspaceDown)
		round("hidden", 4, 1300*time.Millisecond)
		if spent := round("hidden", 4, 1300*time.Millisecond); spent < 700*time.Millisecond {
			t.Errorf("hidden: a second queue was through after %v, want about a second", spent)
		}
		fps := 10.0
		onCompositor(t, c, func() { view.appearance.OffscreenFPS = &fps })
		round("offscreen-fps", 2, 1300*time.Millisecond) // the second waits for its timer to start
		if spent := round("offscreen-fps", 10, 1500*time.Millisecond); spent < 700*time.Millisecond {
			t.Errorf("offscreen-fps 10: ten frames in %v", spent)
		}
		onCompositor(t, c, func() { view.appearance.OffscreenFPS = nil })
		round("hidden", 1, 1300*time.Millisecond)
		workspace(c.model.FocusWorkspaceUp)
		round("shown again", 10, 500*time.Millisecond)
	})
}

// TestFifoInTheOverview: the overview draws a copy of the window, at full speed.
func TestFifoInTheOverview(t *testing.T) {
	runPacedClient(t, func(c *Compositor, _ *toplevelView, _ *testclient.ToplevelClient, pacing *testclient.Pacing,
		_ unsafe.Pointer, take func(int, time.Duration) []appliedCommit) {
		onCompositor(t, c, func() {
			if !c.ToggleOverview() {
				t.Error("the overview did not open")
			}
		})
		var frames []testclient.Frame
		for range 10 {
			frames = append(frames, testclient.Frame{Set: true, Wait: true, Draw: true})
		}
		if err := pacing.Queue(frames...); err != nil {
			t.Error(err)
		}
		if got := take(10, time.Second); len(got) != 10 || framesApart(got) != 9 {
			t.Errorf("%d of 10 frames applied in a second, %d drawn", len(got), framesApart(got)+1)
		}
	})
}

// TestCommitTiming: a frame waits for its time, and those behind it for it.
func TestCommitTiming(t *testing.T) {
	runPacedClient(t, func(c *Compositor, _ *toplevelView, _ *testclient.ToplevelClient, pacing *testclient.Pacing,
		output unsafe.Pointer, take func(int, time.Duration) []appliedCommit) {
		var refresh time.Duration
		onCompositor(t, c, func() { refresh = c.screenClock(output).refresh })
		if refresh <= 0 {
			t.Fatal("the output has no refresh rate")
		}
		for _, busy := range []bool{false, true} {
			start := pacingNow()
			target := start + 150*time.Millisecond
			frames := []testclient.Frame{{Draw: true, At: target}, {Draw: true}}
			if busy {
				// The output draws all the while.
				for range 5 {
					frames = append([]testclient.Frame{{Set: true, Wait: true, Draw: true}}, frames...)
				}
			}
			if err := pacing.Queue(frames...); err != nil {
				t.Error(err)
			}
			got := take(len(frames), time.Second)
			if len(got) != len(frames) {
				t.Errorf("busy=%v: %d of %d commits applied", busy, len(got), len(frames))
				return
			}
			// Drawn one refresh ahead, it shows at the target or right after.
			timed := got[len(got)-2].at
			if timed < target-refresh-time.Millisecond || timed > target+refresh {
				t.Errorf("busy=%v: applied %v after its time, want within a refresh (%v)", busy, timed-target, refresh)
			}
			if got[len(got)-1].at < timed {
				t.Errorf("busy=%v: the next frame overtook it", busy)
			}
		}
		now := pacingNow()
		if err := pacing.Queue(testclient.Frame{Draw: true, At: now - time.Second}); err != nil {
			t.Error(err)
		}
		if got := take(1, time.Second); len(got) != 1 || got[0].at-now > 50*time.Millisecond {
			t.Errorf("a time that has passed held the frame: %v", got)
		}
		// Both at once, as the drivers use them.
		start := pacingNow()
		var frames []testclient.Frame
		for i := range 5 {
			frames = append(frames, testclient.Frame{Set: true, Wait: true, Draw: true, At: start + time.Duration(i+1)*40*time.Millisecond})
		}
		if err := pacing.Queue(frames...); err != nil {
			t.Error(err)
		}
		got := take(5, time.Second)
		if len(got) != 5 || framesApart(got) != 4 || got[4].at-start < 200*time.Millisecond-refresh-time.Millisecond {
			t.Errorf("fifo with times: %d frames, %d apart, over %v", len(got), framesApart(got), got[len(got)-1].at-start)
		}
	})
}

// TestPacingErrors: misuse ends the client with the error the protocols name.
func TestPacingErrors(t *testing.T) {
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true}})
	cases := []struct {
		name, want string
		do         func(*testclient.Pacing) error
	}{
		{"second fifo", "error 0 on wp_fifo_manager_v1", func(p *testclient.Pacing) error { return p.Again(false) }},
		{"second timer", "error 0 on wp_commit_timing_manager_v1", func(p *testclient.Pacing) error { return p.Again(true) }},
		{"two times", "error 1 on wp_commit_timer_v1", func(p *testclient.Pacing) error { return p.Timestamps(1, 2) }},
		{"not a time", "error 0 on wp_commit_timer_v1", func(p *testclient.Pacing) error { return p.Timestamps(1_000_000_000) }},
		{"fifo without its surface", "error 0 on wp_fifo_v1", func(p *testclient.Pacing) error { return p.Orphan(false) }},
		{"timer without its surface", "error 2 on wp_commit_timer_v1", func(p *testclient.Pacing) error { return p.Orphan(true) }},
	}
	runTouchClients(t, c, len(cases)+1, func(clients []*testclient.ToplevelClient, _ []*toplevelView) {
		for i, test := range cases {
			pacing, err := clients[i].StartPacing()
			if err != nil {
				t.Errorf("%s: %v", test.name, err)
				continue
			}
			if err := test.do(pacing); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("%s: %v, want %s", test.name, err, test.want)
			}
		}
		// One that leaves with frames still queued.
		last := clients[len(cases)]
		pacing, err := last.StartPacing()
		if err != nil {
			t.Error(err)
			return
		}
		frame := testclient.Frame{Set: true, Wait: true, Draw: true}
		timed := testclient.Frame{Set: true, Wait: true, Draw: true, At: pacingNow() + time.Hour}
		if err := pacing.Queue(frame, frame, timed, frame); err != nil {
			t.Error(err)
		}
		time.Sleep(50 * time.Millisecond)
		last.Close()
		for i := 0; ; i++ {
			var surfaces, held int
			onCompositor(t, c, func() { surfaces, held = len(c.pacing.surfaces), len(c.pacing.timed) })
			if surfaces == 0 && held == 0 {
				break
			}
			if i == 50 {
				t.Errorf("%d surfaces and %d frames stayed behind", surfaces, held)
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
}
