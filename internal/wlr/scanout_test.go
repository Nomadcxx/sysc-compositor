package wlr

import (
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestScanoutLogWaitsForASettledState: a state is reported once it has held for
// half a second, and only while a fullscreen window is shown or has just gone.
func TestScanoutLogWaitsForASettledState(t *testing.T) {
	log := scanoutLog{what: "direct scanout"}
	start := time.Unix(0, 0)
	for _, step := range []struct {
		ms             int
		reason, window string
		want           string
	}{
		{0, "composited", "", ""},
		{900, "composited", "", ""},
		{1000, "composited", "game", ""},
		{1400, "active", "game", ""},
		{1899, "active", "game", ""},
		{1900, "active", "game", "direct scanout on (\"game\")"},
		{2500, "active", "game", ""},
		{2600, "composited", "game", ""},
		{2700, "active", "game", ""}, // an overlay came and went
		{3300, "active", "game", ""},
		{3400, "color", "game", ""},
		{3900, "color", "game", "direct scanout off: color (\"game\")"},
		{4000, "composited", "", ""},
		{4500, "composited", "", "direct scanout off"},
		{5100, "no_candidate", "", ""},
	} {
		line, ok := log.observe(start.Add(time.Duration(step.ms)*time.Millisecond), step.reason, step.window)
		if line != step.want || ok != (step.want != "") {
			t.Errorf("%d ms, %s, %q: logged %q, %t, want %q", step.ms, step.reason, step.window, line, ok, step.want)
		}
	}
}

// fullscreenOnHeadless gives steps a window that is fullscreen on a headless
// output, which shows a client's SHM buffers directly; a real one refuses them.
// scanout returns why the output's last frame was composited, or "active".
func fullscreenOnHeadless(t *testing.T, steps func(c *Compositor, client *testclient.ToplevelClient,
	view *toplevelView, area layout.Bounds, scanout func() string)) {
	t.Helper()
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true},
		Layout: &LayoutOptions{BackgroundColor: config.Color{R: 0.2, G: 0.4, B: 0.6, A: 1}}})
	backend, err := addHeadlessTestOutput(c, 640, 480)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(backend.destroy)
	runTouchClients(t, c, 1, func(clients []*testclient.ToplevelClient, views []*toplevelView) {
		var name string
		var scene unsafe.Pointer
		var area layout.Bounds
		onCompositor(t, c, func() {
			for output, candidate := range c.sceneOutputs {
				if strings.HasPrefix(outputName(output), "HEADLESS") {
					name, scene = outputName(output), unsafe.Pointer(candidate)
				}
			}
			if !requestFullscreenOnOutputForTest(c, views[0], name) {
				t.Errorf("could not request fullscreen on %q", name)
				return
			}
			c.applyFullscreen(views[0])
			clearFullscreenOutputForTest(views[0])
			c.FocusMonitor(name) // a layer surface opens where the pointer is
			area, _ = c.outputLayoutBounds(name)
		})
		if err := clients[0].AcknowledgeConfigure(); err != nil {
			t.Error(err)
		}
		if t.Failed() {
			return
		}
		steps(c, clients[0], views[0], area, func() (reason string) {
			onCompositor(t, c, func() { reason = scanoutReason(scene) })
			return reason
		})
	})
}

// expectScanout draws frames until the output has reported want for five in a row.
func expectScanout(t *testing.T, stage, want string, scanout func() string, paint func(frame uint32) error) {
	t.Helper()
	got, held := "", 0
	for i := uint32(1); i <= 60 && held < 5; i++ {
		if err := paint(i); err != nil {
			t.Error(err)
			return
		}
		time.Sleep(20 * time.Millisecond)
		if got = scanout(); got == "unknown" {
			got = "composited" // the stock SceneFX gives no reason
		}
		if got == want {
			held++
		} else {
			held = 0
		}
	}
	if held < 5 {
		t.Errorf("%s: %q, want %q", stage, got, want)
	}
}

// TestOverlayKeepsAFullscreenWindowOffTheScreen: a surface over a fullscreen
// window costs it direct scanout even when every pixel is transparent, as a
// notification host with nothing to show is; unmapping the surface gives it back.
func TestOverlayKeepsAFullscreenWindowOffTheScreen(t *testing.T) {
	fullscreenOnHeadless(t, func(c *Compositor, client *testclient.ToplevelClient, _ *toplevelView, area layout.Bounds, scanout func() string) {
		paint := func(frame uint32) error { return client.Paint(frame, area.Width, area.Height) }
		expectScanout(t, "fullscreen window alone", "active", scanout, paint)
		overlay, err := testclient.StartOverlayClient(c.SocketName(), 0)
		if err != nil {
			t.Error(err)
			return
		}
		defer overlay.Close()
		expectScanout(t, "transparent overlay", "composited", scanout, paint)
		if err := overlay.Unmap(); err != nil {
			t.Error(err)
		}
		expectScanout(t, "overlay gone", "active", scanout, paint)
	})
}

// TestFullscreenWindowHidesWhatIsBehindIt: as Niri and xdg-shell have it, only
// black shows through a fullscreen window or around a smaller one, which is
// centred. The wallpaper then costs neither of them direct scanout.
func TestFullscreenWindowHidesWhatIsBehindIt(t *testing.T) {
	fullscreenOnHeadless(t, func(c *Compositor, client *testclient.ToplevelClient, view *toplevelView, area layout.Bounds, scanout func() string) {
		expectAt := func(stage string, x, y int, backdrop bool) {
			t.Helper()
			onCompositor(t, c, func() {
				if gotX, gotY := view.treePosition(); gotX != x || gotY != y {
					t.Errorf("%s: window at %d,%d, want %d,%d", stage, gotX, gotY, x, y)
				}
				if got := view.fullscreenBackdrop != nil && sceneFXNodeEnabled(view.fullscreenBackdrop); got != backdrop {
					t.Errorf("%s: black behind the window = %v, want %v", stage, got, backdrop)
				}
			})
		}
		// The scene misses a buffer that turns see-through at an unchanged size.
		if err := client.PaintAlpha(0x80000000, 200, 150); err != nil {
			t.Error(err)
		}
		expectScanout(t, "see-through window", "active", scanout, func(frame uint32) error {
			return client.PaintAlpha(0x80000000|frame, area.Width, area.Height)
		})
		expectAt("see-through window", area.X, area.Y, true)
		expectScanout(t, "smaller window", "active", scanout, func(frame uint32) error {
			return client.Paint(frame, area.Width-100, area.Height-60)
		})
		expectAt("smaller window", area.X+50, area.Y+30, true)
		if t.Failed() {
			return
		}
		onCompositor(t, c, func() {
			width, height := sceneFXRectSize(view.fullscreenBackdrop)
			x, y := sceneFXNodePosition(view.fullscreenBackdrop)
			if width != area.Width || height != area.Height || x != -50 || y != -30 {
				t.Errorf("black is %dx%d at %d,%d of the window, want the whole output", width, height, x, y)
			}
			if surface, _, _ := c.surfaceAt(float64(area.X+10), float64(area.Y+10)); surface != nil {
				t.Error("the pointer reaches a surface through the black")
			}
			// Sliding away, the black still shows after the window has left.
			for shift, off := range map[int]bool{area.Width - 10: false, area.Width: true} {
				c.setViewScenePosition(view, area.X-shift, area.Y)
				if got := c.viewOffOutput(view); got != off {
					t.Errorf("moved left by %d: off the output = %v, want %v", shift, got, off)
				}
			}
			c.setViewScenePosition(view, area.X, area.Y)
			c.SetFullscreen(view.id, false)
		})
		if err := client.Paint(1, 200, 150); err != nil {
			t.Error(err)
		}
		onCompositor(t, c, func() {
			x, y := view.layoutPosition()
			if gotX, gotY := view.treePosition(); gotX != x || gotY != y {
				t.Errorf("tiled again: window at %d,%d, its place is %d,%d", gotX, gotY, x, y)
			}
			if sceneFXNodeEnabled(view.fullscreenBackdrop) {
				t.Error("tiled again: black stayed behind the window")
			}
		})
	})
}
