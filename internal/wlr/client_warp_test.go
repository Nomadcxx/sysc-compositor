package wlr

import (
	"math"
	"os/exec"
	"testing"
	"time"
)

// TestClientWarpsThePointerInsideItsWindow through pointer-warp-v1, and only
// while it has the pointer, with a serial it was given and no lock.
func TestClientWarpsThePointerInsideItsWindow(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		client := startIdentified(t, c, "warp.app")
		if client == nil {
			return
		}
		defer client.Close()
		var pointer *fakePointer
		var startX, startY, originX, originY, width, height float64
		onCompositor(t, c, func() {
			pointer = c.addFakePointer()
			view := c.viewByAppID("warp.app")
			if view == nil {
				t.Error("the client window is missing")
				return
			}
			startX, startY = c.viewCenter(view)
			pointer.moveTo(startX, startY)
			originX, originY = float64(c.focusOriginX), float64(c.focusOriginY)
			surface := view.toplevel.base.surface
			width, height = float64(surface.current.width), float64(surface.current.height)
		})
		defer onCompositor(t, c, func() { pointer.remove() })
		if t.Failed() || !client.WaitPointerEnter(2*time.Second) {
			t.Error("the pointer never entered the window")
			return
		}
		// Each warp starts from the middle of the window unless setup moves on.
		check := func(name string, x, y float64, serialOffset uint32, wantMove bool, setup func()) {
			t.Helper()
			onCompositor(t, c, func() {
				pointer.moveTo(startX, startY)
				if setup != nil {
					setup()
				}
			})
			var beforeX, beforeY float64
			onCompositor(t, c, func() { beforeX, beforeY = float64(c.cursor.x), float64(c.cursor.y) })
			if err := client.WarpPointer(x, y, serialOffset); err != nil {
				t.Errorf("%s: %v", name, err)
				return
			}
			onCompositor(t, c, func() {
				wantX, wantY := beforeX, beforeY
				if wantMove {
					wantX, wantY = originX+x, originY+y
				}
				if math.Abs(float64(c.cursor.x)-wantX) > 0.5 || math.Abs(float64(c.cursor.y)-wantY) > 0.5 {
					t.Errorf("%s: pointer at (%v,%v), want (%v,%v)", name, c.cursor.x, c.cursor.y, wantX, wantY)
				}
				if wantMove && (math.Abs(float64(c.seat.pointer_state.sx)-x) > 0.5 || math.Abs(float64(c.seat.pointer_state.sy)-y) > 0.5) {
					t.Errorf("%s: the client was told (%v,%v), want (%v,%v)", name, c.seat.pointer_state.sx, c.seat.pointer_state.sy, x, y)
				}
			})
		}
		check("inside", 12, 9, 0, true, nil)
		if t.Failed() {
			return
		}
		check("a serial it never got", 12, 9, 100000, false, nil)
		check("left of the surface", -3, 9, 0, false, nil)
		check("past the right edge", width, 9, 0, false, nil)
		check("below the surface", 12, height+5, 0, false, nil)
		check("with a button held", 14, 11, 0, true, func() { pointer.button(buttonLeft, true) })
		onCompositor(t, c, func() { pointer.button(buttonLeft, false) })
		check("without the pointer", 12, 9, 0, false, func() {
			box := c.layoutBox()
			pointer.moveTo(float64(box.x)+1, float64(box.y+box.h)-1)
			if c.seat.pointer_state.focused_surface != nil {
				t.Error("the pointer is still on a surface in the corner")
			}
		})
		onCompositor(t, c, func() { pointer.moveTo(startX, startY) })
		if err := client.LockPointer(); err != nil || !client.WaitPointerLocked(2*time.Second) {
			t.Errorf("the pointer lock was not activated: %v", err)
			return
		}
		check("while locked", 12, 9, 0, false, nil)
	})
}
