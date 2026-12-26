package wlr

import (
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestPinchAndHoldReachTheClient: a client under the pointer gets the pinch
// and hold gestures of a touchpad, which is how browsers zoom.
func TestPinchAndHoldReachTheClient(t *testing.T) {
	c := newNested(t)
	runTouchClients(t, c, 1, func(clients []*testclient.ToplevelClient, views []*toplevelView) {
		client := clients[0]
		var pointer *fakePointer
		defer onCompositor(t, c, func() {
			if pointer != nil {
				pointer.remove()
			}
		})
		onCompositor(t, c, func() {
			pointer = c.addFakePointer()
			pointer.moveTo(c.viewCenter(views[0]))
		})
		if !client.WaitPointerEnter(2 * time.Second) {
			t.Error("the pointer never entered the toplevel")
			return
		}
		if err := client.BindGestures(); err != nil {
			t.Error(err)
			return
		}
		onCompositor(t, c, func() {
			pointer.pinch(2, 3, -4, 1.5, 10, false)
			pointer.hold(3, true)
		})
		got, err := client.Gestures()
		if err != nil {
			t.Error(err)
			return
		}
		want := "pinch begin 2;pinch update 3 -4 1.5 10;pinch end 0;hold begin 3;hold end 1;"
		if got != want {
			t.Errorf("gestures = %q, want %q", got, want)
		}
	})
}
