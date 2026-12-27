package wlr

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestDragResizeFollowsThePointer: a resize by pointer animates nothing, as
// in Niri, and the edge across from the dragged one stays where it is while
// the client has yet to draw at the new size.
// The tile the drag resizes holds the window's border.
func TestDragResizeFollowsThePointer(t *testing.T) {
	t.Run("without a border", func(t *testing.T) { testDragResize(t, config.BorderRule{Off: true}) })
	width := 6.0
	t.Run("with a border", func(t *testing.T) { testDragResize(t, config.BorderRule{On: true, Width: &width}) })
}

func testDragResize(t *testing.T, border config.BorderRule) {
	animations := laptopAnimations()
	animations.WindowOpen.Off = true
	c := newNestedWith(t, Options{Animations: animations, WindowRules: []config.WindowRule{
		{Decorations: config.Decorations{Border: border}}}})
	runTouchClients(t, c, 2, func(clients []*testclient.ToplevelClient, views []*toplevelView) {
		view, neighbour := views[0], views[1]
		var pointer *fakePointer
		var keyboard *fakeKeyboard
		defer onCompositor(t, c, func() {
			pointer.remove()
			keyboard.remove()
		})
		still := func(when string) {
			t.Helper()
			for _, v := range views {
				w, h := c.resizeKeys(v)
				if v.resizeSnapshot != nil || c.hasAnimation(w) || c.hasAnimation(h) {
					t.Errorf("%s: window %d springs to its size", when, v.id)
				}
				for _, property := range []string{"x", "y"} {
					if c.hasAnimation(animationKey{owner: v.id, property: property}) {
						t.Errorf("%s: window %d springs along %s", when, v.id, property)
					}
				}
			}
		}
		settle := func() {
			t.Helper()
			for range 3 {
				for _, client := range clients {
					if err := client.SyncInput(); err != nil {
						t.Fatal(err)
					}
					if err := client.AcknowledgeConfigure(); err != nil {
						t.Fatal(err)
					}
					if w, h, _ := client.ConfiguredState(); w > 0 && h > 0 {
						if err := client.Paint(0xff336699, w, h); err != nil {
							t.Fatal(err)
						}
					}
				}
				onCompositor(t, c, func() {})
			}
		}
		onCompositor(t, c, func() {
			pointer, keyboard = c.addFakePointer(), c.addFakeKeyboard()
			c.animationConfig.Off = true
			c.model.FocusWindow(view.id)
			c.applyWorkspaceModel()
		})
		settle()
		// A press on a window that has yet to draw its size moves nothing.
		onCompositor(t, c, func() {
			c.model.SetWindowHeightFor(view.id, layout.SizeChange{Fixed: 200})
			c.applyWorkspaceModel()
			x, y := view.treePosition()
			keyboard.key(c.modKeycode(), true)
			pointer.moveTo(float64(x+2), float64(y+2))
			pointer.button(buttonRight, true)
			if nowX, nowY := view.treePosition(); c.pointerGrab == nil || nowX != x || nowY != y {
				t.Errorf("the press moved the window from (%d, %d) to (%d, %d), grab %+v", x, y, nowX, nowY, c.pointerGrab)
			}
			pointer.button(buttonRight, false)
			keyboard.key(c.modKeycode(), false)
			view.resizeClick = resizeClick{}
			c.model.ResetWindowHeightFor(view.id)
			c.applyWorkspaceModel()
		})
		settle()
		var right, width int
		onCompositor(t, c, func() {
			c.animationConfig.Off = false
			if got := view.borderWidth() > 0; got != border.On {
				t.Fatalf("the window has a border: %v, want %v", got, border.On)
			}
			x, y := view.treePosition()
			geometry := view.geometry()
			right, width = x+geometry.w, geometry.w
			keyboard.key(c.modKeycode(), true)
			pointer.moveTo(float64(x+2), float64(y+geometry.h/2))
			pointer.button(buttonRight, true)
			if c.pointerGrab == nil || c.pointerGrab.edges&edgeLeft == 0 {
				t.Fatalf("Mod+right press by the left edge started grab %+v", c.pointerGrab)
			}
			for dx := 10; dx <= 60; dx += 10 {
				pointer.moveTo(float64(x+2+dx), float64(y+geometry.h/2))
				still("mid-drag")
				if x, _ := view.treePosition(); x+view.geometry().w != right {
					t.Errorf("the right edge moved from %d to %d before the client drew", right, x+view.geometry().w)
				}
			}
			pointer.button(buttonRight, false)
			keyboard.key(c.modKeycode(), false)
			c.applyWorkspaceModel()
			w, h := c.resizeKeys(view)
			if view.resizeSnapshot != nil || c.hasAnimation(w) || c.hasAnimation(h) {
				t.Error("letting go animated the size the drag had asked for")
			}
		})
		settle()
		onCompositor(t, c, func() {
			if got := view.geometry().w; got != width-60 {
				t.Errorf("the window is %d wide after the drag, want %d", got, width-60)
			}
			if !neighbour.mapped {
				t.Error("the neighbour went away")
			}
		})
	})
}
