package wlr

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

const lateRefresh = 10 * time.Millisecond

// lateAt100 is an output that showed a frame at 100 ms.
var lateAt100 = screenClock{last: 100 * time.Millisecond, refresh: lateRefresh}

func learned(costs ...time.Duration) *lateDrawing {
	late := &lateDrawing{}
	for range lateSamples {
		late.shown(costs[0], 0, false)
	}
	for _, cost := range costs[1:] {
		late.shown(cost, 0, false)
	}
	return late
}

func TestLateDrawingWaitsForWhatDrawingNeeds(t *testing.T) {
	const ms, now = time.Millisecond, 100*time.Millisecond + 200*time.Microsecond
	refresh := 110 * ms
	for name, step := range map[string]struct {
		late  *lateDrawing
		clock screenClock
		now   time.Duration
		want  time.Duration
	}{
		"quick drawing":            {learned(ms), lateAt100, now, refresh - ms - lateMargin},
		"the slowest one counts":   {learned(ms, 4*ms, ms, ms), lateAt100, now, refresh - 4*ms - lateMargin},
		"no time to spare":         {learned(9 * ms), lateAt100, now, 0},
		"already late enough":      {learned(ms), lateAt100, 109 * ms, 0},
		"too few frames to know":   {&lateDrawing{}, lateAt100, now, 0},
		"VRR":                      {learned(ms), screenClock{last: 100 * ms}, now, 0},
		"nothing shown yet":        {learned(ms), screenClock{refresh: lateRefresh}, now, 0},
		"shown too long ago to go": {learned(ms), lateAt100, 100*ms + 2*time.Second, 0},
	} {
		if got := step.late.drawAt(step.clock, step.now); got != step.want {
			t.Errorf("%s: draw at %v, want %v", name, got, step.want)
		}
	}
}

func TestLateDrawingForgetsAnOldSlowFrame(t *testing.T) {
	late := learned(time.Millisecond, 6*time.Millisecond)
	for range lateSamples {
		late.shown(time.Millisecond, 0, false)
	}
	if got, want := late.budget(), time.Millisecond+lateMargin; got != want {
		t.Errorf("budget %v, want %v", got, want)
	}
}

// A miss after a delay costs the delay most of its room at once, which comes
// back in small steps, later each time.
func TestLateDrawingBacksOffAfterAMiss(t *testing.T) {
	late := learned(time.Millisecond)
	start := late.budget()
	late.shown(time.Millisecond, 1, false)
	if late.budget() != start {
		t.Error("a frame drawn at once took room from the delay by missing")
	}
	late.shown(time.Millisecond, 1, true)
	missed := late.budget()
	if missed < start+lateMargin {
		t.Fatalf("budget %v after a miss, %v before", missed, start)
	}
	calm := func() (frames int) {
		for before := late.budget(); late.budget() == before; frames++ {
			late.shown(time.Millisecond, 0, true)
		}
		return frames
	}
	first := calm()
	if late.budget() < start || late.budget() >= missed {
		t.Errorf("budget %v after a calm stretch, want less than %v", late.budget(), missed)
	}
	late.shown(time.Millisecond, 1, true)
	if second := calm(); second <= first {
		t.Errorf("waited %d frames after the second miss, %d after the first", second, first)
	}
	for range 100 {
		late.shown(time.Millisecond, 1, true)
	}
	if got := late.drawAt(lateAt100, 100*time.Millisecond+200*time.Microsecond); got != 0 {
		t.Errorf("still draws late, at %v, on an output that only misses", got)
	}
	for range 100 * latePatienceMax {
		late.shown(time.Millisecond, 0, true)
	}
	if got := late.budget(); got != start {
		t.Errorf("budget %v long after the last miss, want %v", got, start)
	}
}

// An output with late-drawing starts its frames shortly before the refresh once
// it knows what drawing takes, through a config reload and a lost renderer.
func TestLateDrawingOutput(t *testing.T) {
	c := newNested(t)
	watchdog := time.AfterFunc(20*time.Second, c.Terminate)
	t.Cleanup(func() { watchdog.Stop() })
	var frames, waited atomic.Int32
	c.frameTimed = func(frame drawnFrame, _ int, _ time.Duration) {
		frames.Add(1)
		if frame.waited == 0 {
			return
		}
		waited.Add(1)
		if frame.started < frame.waited {
			t.Errorf("a frame was drawn %v before its time", frame.waited-frame.started)
		}
		for _, late := range c.pacing.late {
			if left := frame.clock.next(frame.waited) - frame.waited; left > late.budget() {
				t.Errorf("drawing was to start %v before the refresh, and takes %v", left, late.budget())
			}
		}
	}
	go func() {
		defer c.Terminate()
		client, err := testclient.StartToplevelClient(c.SocketName(), time.Hour)
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		configure := func(late bool) {
			onCompositor(t, c, func() {
				scale, name := 1.0, ""
				for output := range c.sceneOutputs {
					name = outputName(output)
				}
				if err := c.Reconfigure(Options{Animations: config.Animations{Off: true},
					Outputs: []config.OutputConfig{{Name: name, Scale: &scale, LateDrawing: late}}}); err != nil {
					t.Error(err)
				}
			})
		}
		// expect paints for a while and checks whether the frames waited.
		color := uint32(0xff000000)
		expect := func(stage string, want bool) {
			t.Helper()
			drawnBefore, waitedBefore := frames.Load(), waited.Load()
			for range 20 {
				color++
				if err := client.Paint(color, 200, 200); err != nil {
					t.Error(err)
					return
				}
				time.Sleep(25 * time.Millisecond)
			}
			drawn, late := frames.Load()-drawnBefore, waited.Load()-waitedBefore
			if drawn < 10 || (late > 0) != want {
				t.Errorf("%s: %d of %d frames waited, want waiting %v", stage, late, drawn, want)
			}
		}
		expect("off", false)
		configure(true)
		expect("before it knows what drawing takes", false)
		learn := func() {
			onCompositor(t, c, func() {
				for output, late := range c.pacing.late {
					seen := late.seen
					c.learnFromFrame(output, drawnFrame{}, 0, 0)
					if late.seen != seen {
						t.Error("learned from a frame that no refresh showed")
					}
					for range lateSamples {
						late.shown(time.Millisecond, 0, false)
					}
					late.extra = 0
				}
			})
		}
		learn()
		expect("on", true)
		onCompositor(t, c, func() { forceRendererLossForTest(c) })
		time.Sleep(200 * time.Millisecond)
		learn() // replacing the renderer makes for a slow frame
		expect("after the renderer was lost", true)
		configure(false)
		expect("off again", false)
	}()
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
}
