package wlr

import (
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestTearingHintKeepsVsyncPresentation: a focused fullscreen window that asks
// for async presentation, which other compositors tear for after an opt-in,
// has its hint recorded, and its output keeps committing vsynced frames, as
// Niri's always are. Destroying the control drops the hint.
func TestTearingHintKeepsVsyncPresentation(t *testing.T) {
	c := newNested(t)
	if len(c.sceneOutputs) != 1 {
		t.Fatal("tearing check requires one initial output")
	}
	var output unsafe.Pointer
	for o := range c.sceneOutputs {
		output = o
	}
	var commits, torn atomic.Int32
	observer := observeTearingCommitsForTest(output, func(tore bool) {
		commits.Add(1)
		if tore {
			torn.Add(1)
		}
	})
	c.keep(observer)
	watchdog := time.AfterFunc(10*time.Second, c.Terminate)
	t.Cleanup(func() { watchdog.Stop() })
	views := make(chan *toplevelView, 1)
	c.viewMapped = func(view *toplevelView) {
		select {
		case views <- view:
		default:
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer c.Terminate()
		client, err := testclient.StartToplevelClient(c.SocketName(), time.Hour)
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		var view *toplevelView
		select {
		case view = <-views:
		case <-time.After(2 * time.Second):
			t.Error("the toplevel never mapped")
			return
		}
		var fullscreen, focused bool
		onCompositor(t, c, func() {
			fullscreen = c.SetFullscreen(view.id, true)
			focused = c.keyboardFocusedView() == view
		})
		if !fullscreen || !focused {
			t.Errorf("fullscreen=%v focused=%v, want the focused fullscreen case", fullscreen, focused)
			return
		}
		if err := client.SetTearingHint(1); err != nil {
			t.Error(err)
			return
		}
		var hint uint32
		onCompositor(t, c, func() { hint = tearingHintForTest(c, view) })
		if hint != 1 {
			t.Errorf("recorded presentation hint %d, want async (1)", hint)
			return
		}
		// Each paint is its own frame: paints sent together share one commit.
		for i, color := range []uint32{0xffdc2828, 0xff28dc28, 0xff2828dc} {
			before := commits.Load()
			if err := client.Paint(color, 200+i, 150); err != nil {
				t.Error(err)
				return
			}
			deadline := time.Now().Add(2 * time.Second)
			for commits.Load() == before && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			if commits.Load() == before {
				t.Errorf("paint %d produced no output commit", i)
				return
			}
		}
		if n := torn.Load(); n != 0 {
			t.Errorf("%d output commits tore for an async hint", n)
			return
		}
		if err := client.DestroyTearingControl(); err != nil {
			t.Error(err)
			return
		}
		onCompositor(t, c, func() { hint = tearingHintForTest(c, view) })
		if hint != 0 {
			t.Errorf("hint %d outlived its tearing control, want vsync (0)", hint)
		}
	}()
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	<-done
}

// TestTearing: an output that allows it tears for a fullscreen window that asks,
// or that a rule picks, and draws in step with the screen for everything else
// and while the driver refuses.
func TestTearing(t *testing.T) {
	fullscreenOnHeadless(t, func(c *Compositor, client *testclient.ToplevelClient, view *toplevelView, area layout.Bounds, _ func() string) {
		var output unsafe.Pointer
		var commits, torn atomic.Int32
		var observer *Listener
		onCompositor(t, c, func() {
			for candidate := range c.sceneOutputs {
				if outputName(candidate) == view.outputName {
					output = candidate
				}
			}
			makeTestMonitor(output)
			observer = observeTearingCommitsForTest(output, func(tore bool) {
				commits.Add(1)
				if tore {
					torn.Add(1)
				}
			})
			c.keep(observer)
		})
		defer onCompositor(t, c, func() {
			refuseTearingForTest(false)
			c.drop(observer) // before the output goes
		})
		configure := func(allow bool, rule *bool) {
			onCompositor(t, c, func() {
				scale := 1.0
				options := Options{Animations: config.Animations{Off: true},
					Outputs: []config.OutputConfig{{Name: outputName(output), Scale: &scale, AllowTearing: allow}}}
				if rule != nil {
					options.WindowRules = []config.WindowRule{{AllowTearing: rule}}
				}
				if err := c.Reconfigure(options); err != nil {
					t.Error(err)
				}
			})
		}
		// expect draws until five frames in a row did what they should.
		expect := func(stage string, want bool) {
			t.Helper()
			held := 0
			for i := uint32(1); i <= 60 && held < 5; i++ {
				drawn, tore := commits.Load(), torn.Load()
				if err := client.Paint(0xff000000|i, area.Width, area.Height); err != nil {
					t.Error(err)
					return
				}
				time.Sleep(20 * time.Millisecond)
				if commits.Load() > drawn && (torn.Load() > tore) == want {
					held++
				} else {
					held = 0
				}
			}
			if held < 5 {
				t.Errorf("%s: want tearing %v; %d of %d frames tore", stage, want, torn.Load(), commits.Load())
			}
		}
		yes, no := true, false
		if err := client.SetTearingHint(1); err != nil {
			t.Error(err)
			return
		}
		expect("asked for, not allowed", false)
		configure(true, nil)
		expect("asked for and allowed", true)
		configure(true, &no)
		expect("a rule forbids it", false)
		refuseTearingForTest(true)
		configure(true, nil)
		expect("the driver refuses", false)
		refuseTearingForTest(false)
		expect("the driver accepts again", true)
		if err := client.SetTearingHint(0); err != nil {
			t.Error(err)
			return
		}
		expect("not asked for", false)
		configure(true, &yes)
		expect("a rule picks the window", true)
		onCompositor(t, c, func() {
			c.sessionLocked = true
			if c.tearingWindow(output) != nil {
				t.Error("tears while the session is locked")
			}
			c.sessionLocked = false
			c.SetFullscreen(view.id, false)
		})
		expect("not fullscreen", false)
	})
}
