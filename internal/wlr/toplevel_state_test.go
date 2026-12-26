package wlr

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestClientHearsOfAResizeAndTheCapabilities: a client draws no minimize button
// when the compositor cannot minimize, and it hears of a resize for as long as
// the pointer drags its edge.
func TestClientHearsOfAResizeAndTheCapabilities(t *testing.T) {
	c := newNested(t)
	runTouchClients(t, c, 1, func(clients []*testclient.ToplevelClient, views []*toplevelView) {
		client := clients[0]
		resizing := func(when string, want bool) {
			if got, err := client.Resizing(); err != nil || got != want {
				t.Errorf("%s: resizing = %v (%v), want %v", when, got, err, want)
			}
		}
		// xdg_toplevel.wm_capabilities: maximize is 2, fullscreen 3.
		if got := client.Capabilities(); got != 1<<2|1<<3 {
			t.Errorf("capabilities = %b, want maximize and fullscreen", got)
		}
		resizing("before", false)
		onCompositor(t, c, func() { c.startPointerGrab(views[0], grabMove, 0, 272) })
		resizing("while moving", false)
		onCompositor(t, c, func() {
			c.clearPointerGrab()
			c.startPointerGrab(views[0], grabResize, edgeRight, 272)
		})
		resizing("while resizing", true)
		onCompositor(t, c, c.clearPointerGrab)
		resizing("after", false)
	})
}
