package wlr

import (
	"image/color"
	"os/exec"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestWindowRuleSaturationChangesItsBlurOnly: background-effect saturation 0
// greys what shows through one window. A reload that takes the rule away gives
// it the blur section's again.
func TestWindowRuleSaturationChangesItsBlurOnly(t *testing.T) {
	if !sceneFXOwnBlurEffects() {
		t.Skip("this SceneFX has blur effects for the whole scene only")
	}
	on, grey := true, 0.0
	options := func(saturation *float64) Options {
		return Options{Animations: config.Animations{Off: true},
			Blur: config.Blur{Passes: 1, Offset: 1, Saturation: 1},
			WindowRules: []config.WindowRule{{BackgroundEffect: config.BackgroundEffectRule{
				Blur: &on, Saturation: saturation}}}}
	}
	c := newNestedWith(t, options(&grey))
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		var output, background unsafe.Pointer
		onCompositor(t, c, func() {
			for output = range c.sceneOutputs {
			}
			box := c.outputLayoutBox(output)
			background = sceneFXCreateRect(unsafe.Pointer(c.layerTrees[layerBackground]),
				box.Dx(), box.Dy(), [4]float32{0.8, 0.2, 0.1, 1})
			sceneFXNodeSetPosition(background, box.Min.X, box.Min.Y)
		})
		defer onCompositor(t, c, func() { sceneFXNodeDestroy(background) })
		client, err := testclient.StartToplevelClient(c.SocketName(), time.Hour)
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		if err := client.PaintAlpha(0, 200, 150); err != nil {
			t.Error(err)
			return
		}
		middle := func() (pixel color.NRGBA) {
			onCompositor(t, c, func() {
				for _, view := range c.views {
					x, y := sceneFXNodePosition(unsafe.Pointer(&view.tree.node))
					frame, err := c.captureOutput(output)
					if err != nil {
						t.Error(err)
						return
					}
					box := c.outputLayoutBox(output)
					pixel = frame.NRGBAAt(x-box.Min.X+100, y-box.Min.Y+75)
				}
			})
			return pixel
		}
		if got := middle(); got.R != got.G || got.G != got.B || got.R == 0 {
			t.Errorf("window with saturation 0 shows %v, want a grey", got)
		}
		onCompositor(t, c, func() {
			if err := c.Reconfigure(options(nil)); err != nil {
				t.Error(err)
			}
		})
		if got := middle(); int(got.R)-int(got.G) < 100 {
			t.Errorf("window without the rule shows %v, want the red background", got)
		}
	})
}
