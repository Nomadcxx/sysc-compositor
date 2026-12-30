package wlr

import (
	"errors"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestAutoHDRFollowsContent: each switch blanks the monitor, so a window that
// flickers between SDR and HDR must not switch it back and forth.
func TestAutoHDRFollowsContent(t *testing.T) {
	var policy hdrPolicy
	start := time.Unix(100, 0)
	for _, step := range []struct {
		ms      int
		mode    config.HDRMode
		content bool
		want    bool
	}{
		{0, config.HDRAuto, false, false},
		{100, config.HDRAuto, true, true},
		{5000, config.HDRAuto, true, true},
		{5100, config.HDRAuto, false, true},
		{6900, config.HDRAuto, false, true},
		{6950, config.HDRAuto, true, true},  // back within two seconds
		{8900, config.HDRAuto, false, true}, // the wait starts when it is seen to be gone
		{10890, config.HDRAuto, false, true},
		{10900, config.HDRAuto, false, false},
		{11000, config.HDRAuto, false, false},
		{11100, config.HDRAuto, true, true},
		{11200, config.HDROff, true, false},
		{11300, config.HDRAuto, false, false}, // off forgets
		{11400, config.HDROn, false, true},
		{11500, config.HDRAuto, false, false},
	} {
		if got := policy.want(start.Add(time.Duration(step.ms)*time.Millisecond), step.mode, step.content); got != step.want {
			t.Errorf("%d ms, %v, content %t: %t, want %t", step.ms, step.mode, step.content, got, step.want)
		}
	}
}

// colorTest runs drive with a window on an output that takes HDR, and a
// function that sets the HDR mode of that output. That is unset until then, or
// what start says.
func colorTest(t *testing.T, drive func(c *Compositor, output unsafe.Pointer, view *toplevelView,
	client *testclient.ToplevelClient, mode func(config.HDRMode)), start ...config.HDRMode) {
	t.Helper()
	c := newNested(t)
	backend, output, err := addHDRTestOutput(c, 640, 480)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(backend.destroy)
	if reason := c.hdrSupport(output).missing(); reason != "" {
		t.Skip(reason)
	}
	watchdog := time.AfterFunc(20*time.Second, c.Terminate)
	t.Cleanup(func() { watchdog.Stop() })
	views := make(chan *toplevelView, 1)
	c.viewMapped = func(view *toplevelView) {
		select {
		case views <- view:
		default:
		}
	}
	name := outputName(output)
	configure := func(modes ...config.HDRMode) {
		options := Options{Animations: config.Animations{Off: true}}
		for _, mode := range modes {
			options.Outputs = []config.OutputConfig{{Name: name, HDR: config.HDRConfig{Mode: mode, SDRWhite: 203}}}
		}
		if err := c.Reconfigure(options); err != nil {
			t.Error(err)
		}
	}
	configure(start...)
	mode := func(mode config.HDRMode) { onCompositor(t, c, func() { configure(mode) }) }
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
		select {
		case view := <-views:
			onCompositor(t, c, func() { c.MoveWindowToMonitor(&view.id, name) })
			drive(c, output, view, client, mode)
		case <-time.After(2 * time.Second):
			t.Error("the toplevel never mapped")
		}
	}()
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	<-done
}

// eventually waits for a condition on the compositor thread, and returns how
// long that took.
func eventually(t *testing.T, c *Compositor, limit time.Duration, what string, met func() bool) time.Duration {
	t.Helper()
	start := time.Now()
	for time.Since(start) < limit {
		var ok bool
		onCompositor(t, c, func() { ok = met() })
		if ok {
			return time.Since(start)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("%s: not within %v", what, limit)
	return time.Since(start)
}

// TestColorManagerIsHiddenWithoutHDR: a client that finds the global offers
// HDR, which an output with hdr off would only turn back into SDR.
func TestColorManagerIsHiddenWithoutHDR(t *testing.T) {
	colorTest(t, func(c *Compositor, output unsafe.Pointer, view *toplevelView,
		client *testclient.ToplevelClient, mode func(config.HDRMode)) {
		if _, err := client.BindColor(); !errors.Is(err, testclient.ErrNoColorManagement) {
			t.Errorf("with hdr off, BindColor() = %v, want no global", err)
		}
		mode(config.HDRAuto)
		eventually(t, c, time.Second, "the global with hdr auto", func() bool { return c.colorManager != nil })
		color, err := client.BindColor()
		if err != nil {
			t.Error(err)
			return
		}
		color.Close()
	}, config.HDROff)
}

// TestWindowTurnsAutoHDROn follows one window on an output without an output
// section, for which auto is the default: it hears of HDR while the output
// is still SDR, turns it on only when it shows HDR in fullscreen, keeps it
// while scrolled out of view, and lets go of it on a desktop where nothing else draws.
func TestWindowTurnsAutoHDROn(t *testing.T) {
	colorTest(t, func(c *Compositor, output unsafe.Pointer, view *toplevelView,
		client *testclient.ToplevelClient, mode func(config.HDRMode)) {
		inHDR := func() bool { return outputSignalNow(output).HDR }
		stays := func(what string, want bool) {
			t.Helper()
			onCompositor(t, c, func() { scheduleFramesForTest(c) })
			time.Sleep(200 * time.Millisecond)
			onCompositor(t, c, func() {
				if inHDR() != want {
					t.Errorf("%s: in HDR %t, want %t", what, !want, want)
				}
			})
		}
		eventually(t, c, time.Second, "the global", func() bool { return c.colorManager != nil })
		color, err := client.BindColor()
		if err != nil {
			t.Error(err)
			return
		}
		defer color.Close()
		prefers := func(what string, function, primaries int) {
			t.Helper()
			if got, err := color.Preferred(); err != nil || got.TransferFunction != function || got.Primaries != primaries {
				t.Errorf("%s: the window should draw in %+v (%v), want %d and %d", what, got, err, function, primaries)
			}
		}
		stays("no HDR content", false)
		prefers("an SDR output on auto", 11, 6)

		if err := color.Describe(true); err != nil {
			t.Error(err)
			return
		}
		eventually(t, c, time.Second, "HDR content in the scene", func() bool { return drawnAsHDRForTest(view) })
		stays("HDR content in a tiled window", false)

		onCompositor(t, c, func() { c.SetFullscreen(view.id, true) })
		eventually(t, c, time.Second, "HDR for a fullscreen window", inHDR)

		// A second window takes the focus and scrolls the first one away.
		second, err := testclient.StartToplevelClient(c.SocketName(), time.Hour)
		if err != nil {
			t.Error(err)
			return
		}
		defer second.Close()
		beside := func() (id uint64) {
			for _, other := range c.views {
				if other != nil && other.mapped && other != view {
					id = other.id
				}
			}
			return id
		}
		eventually(t, c, 2*time.Second, "the second window", func() bool { return beside() != 0 })
		onCompositor(t, c, func() {
			id := beside()
			c.MoveWindowToMonitor(&id, outputName(output))
			c.FocusWindow(id)
		})
		eventually(t, c, time.Second, "the window scrolled away", func() bool { return !view.coversOutput })
		time.Sleep(hdrLinger)
		stays("scrolled out of view", true)

		if err := color.Describe(false); err != nil {
			t.Error(err)
			return
		}
		if took := eventually(t, c, 4*time.Second, "SDR on an idle desktop", func() bool { return !inHDR() }); took < 1500*time.Millisecond {
			t.Errorf("HDR went off after %v, want about %v", took, hdrLinger)
		}

		mode(config.HDROff)
		stays("hdr off", false)
		prefers("hdr off", 2, 1)
	})
}

// TestPicturesOfHDRAreSDR: what leaves the compositor as a picture is SDR, and a
// window that shows PQ is converted, not copied. 148 of 255 in PQ is 203 cd/m²,
// which is SDR white here; highlights roll off below it, which makes that 243.
func TestPicturesOfHDRAreSDR(t *testing.T) {
	colorTest(t, func(c *Compositor, output unsafe.Pointer, view *toplevelView,
		client *testclient.ToplevelClient, mode func(config.HDRMode)) {
		mode(config.HDROn)
		eventually(t, c, time.Second, "HDR", func() bool { return outputSignalNow(output).HDR })
		color, err := client.BindColor()
		if err != nil {
			t.Error(err)
			return
		}
		defer color.Close()
		onCompositor(t, c, func() { c.SetFullscreen(view.id, true) })
		pictures := func(what string, want int) {
			t.Helper()
			time.Sleep(200 * time.Millisecond)
			onCompositor(t, c, func() {
				near := func(name string, got uint8) {
					if int(got) < want-3 || int(got) > want+3 {
						t.Errorf("%s: the %s shows %d, want %d", what, name, got, want)
					}
				}
				screen, err := c.captureOutput(output)
				if err != nil {
					t.Error(err)
					return
				}
				near("screenshot", screen.NRGBAAt(screen.Rect.Dx()/2, screen.Rect.Dy()/2).G)
				window, err := c.renderWindowCapture(view, config.CaptureScreen)
				if err != nil {
					t.Error(err)
					return
				}
				near("window's picture", window.RGBAAt(window.Rect.Dx()/2, window.Rect.Dy()/2).G)
			})
		}
		if err := client.Paint(0xff808080, 640, 480); err != nil {
			t.Error(err)
			return
		}
		pictures("an SDR window", 128)
		if err := color.Describe(true); err != nil {
			t.Error(err)
			return
		}
		if err := client.Paint(0xff949494, 640, 480); err != nil {
			t.Error(err)
			return
		}
		pictures("an HDR window", 243)
		onCompositor(t, c, func() {
			if !outputSignalNow(output).HDR {
				t.Error("taking pictures ended HDR")
			}
		})
	})
}
