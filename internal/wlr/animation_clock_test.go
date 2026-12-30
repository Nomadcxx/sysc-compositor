package wlr

import (
	"math"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// Each frame shows an animation as it is when the output shows that frame, so
// it moves evenly at whatever rate the output refreshes.
func TestAnimationsFollowTheOutput(t *testing.T) {
	const length, distance = 1500 * time.Millisecond, 600
	c := newNested(t)
	rect := sceneFXCreateRect(unsafe.Pointer(c.layerTrees[layerOverlay]), 20, 20, [4]float32{0, 1, 0, 1})
	defer sceneFXNodeDestroy(rect)
	c.animationConfig.Off = false
	var progress float64
	var frames, off int
	var worst time.Duration
	var began time.Duration
	key := animationKey{property: "test"}
	c.frameTimed = func(frame drawnFrame, missed int, took time.Duration) {
		if began == 0 || c.animations[key] == nil || missed > 0 {
			return
		}
		shown := frame.started + took - began
		apart := shown - time.Duration(progress*float64(length))
		frames++
		if worst = max(worst, apart.Abs()); apart.Abs() > 3*time.Millisecond {
			off++
		}
	}
	start := time.AfterFunc(500*time.Millisecond, func() {
		_ = c.Post(func() {
			began = pacingNow()
			c.animateValue(key, config.Animation{Easing: &config.EasingConfig{DurationMS: uint32(length / time.Millisecond), Curve: "linear"}},
				0, 1, 0, func(value float64) {
					progress = value
					sceneFXNodeSetPosition(rect, int(math.Round(value*distance)), 0)
				}, c.Terminate)
		})
	})
	defer start.Stop()
	watchdog := time.AfterFunc(20*time.Second, c.Terminate)
	defer watchdog.Stop()
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d frames, %d off, worst %v", frames, off, worst)
	if frames < 45 {
		t.Errorf("only %d frames in %v", frames, length)
	}
	if off > frames/10 {
		t.Errorf("%d of %d frames showed another moment than theirs, by up to %v", off, frames, worst)
	}
	if len(c.animations) != 0 || c.animationTimer != nil {
		t.Error("the clock still runs after the animation")
	}
}

// An animation goes on when its steps change nothing on any output, which then
// draws no frame to drive it.
func TestAnimationsEndWithoutFrames(t *testing.T) {
	c := newNested(t)
	c.animationConfig.Off = false
	watchdog := time.AfterFunc(10*time.Second, func() { t.Error("the animation never ended"); c.Terminate() })
	defer watchdog.Stop()
	c.animateValue(animationKey{property: "test"}, config.Animation{Easing: &config.EasingConfig{DurationMS: 300, Curve: "linear"}},
		0, 1, 0, func(float64) {}, c.Terminate)
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestShowsAt(t *testing.T) {
	const ms = time.Millisecond
	last := screenClock{last: 100 * ms, refresh: 10 * ms}
	for name, step := range map[string]struct {
		clock     screenClock
		vrr       bool
		now, want time.Duration
	}{
		"next refresh":                    {last, false, 101 * ms, 110 * ms},
		"a later refresh":                 {last, false, 125 * ms, 130 * ms},
		"VRR at full speed":               {last, true, 101 * ms, 110 * ms},
		"VRR after a pause shows at once": {last, true, 125 * ms, 125 * ms},
		"no refresh rate":                 {screenClock{last: 100 * ms}, false, 125 * ms, 125 * ms},
	} {
		if got := step.clock.showsAt(step.now, step.vrr); got != step.want {
			t.Errorf("%s: %v, want %v", name, got, step.want)
		}
	}
}
