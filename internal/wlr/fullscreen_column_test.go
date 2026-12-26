package wlr

import (
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestFullscreenWindowIsAColumnOfTheStrip: the focus moves off a fullscreen
// window to its neighbour and back, and the window stays fullscreen.
func TestFullscreenWindowIsAColumnOfTheStrip(t *testing.T) {
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true}})
	runTouchClients(t, c, 3, func(clients []*testclient.ToplevelClient, views []*toplevelView) {
		for _, client := range clients {
			if err := client.Paint(0xff3498db, 400, 300); err != nil {
				t.Error(err)
			}
		}
		check := func(stage string, covers bool) {
			t.Helper()
			onCompositor(t, c, func() {
				view := views[1]
				area, _ := c.outputLayoutBounds(c.outputNameForView(view))
				x, y := view.treePosition()
				if covered := x == area.X && y == area.Y; covered != covers {
					t.Errorf("%s: fullscreen window at %d,%d, covers the output = %v, want %v", stage, x, y, covered, covers)
				}
				if got := c.rendersAboveTopLayer(c.outputNameForView(view)); got != covers {
					t.Errorf("%s: drawn above the Top layer = %v, want %v", stage, got, covers)
				}
				if !view.fullscreen || !bool(view.toplevel.scheduled.fullscreen) ||
					int(view.toplevel.scheduled.width) != area.Width || int(view.toplevel.scheduled.height) != area.Height {
					t.Errorf("%s: window lost fullscreen", stage)
				}
			})
		}
		onCompositor(t, c, func() {
			c.FocusWindow(views[1].id)
			c.SetFullscreen(views[1].id, true)
		})
		check("fullscreen", true)
		onCompositor(t, c, func() { c.FocusColumnRight() })
		check("neighbour focused", false)
		onCompositor(t, c, func() {
			if !views[2].presentationVisible || !bool(views[2].tree.node.enabled) {
				t.Error("the focused neighbour is not drawn")
			}
			c.FocusColumnLeft()
		})
		check("back", true)
	})
}

// TestClientsHearWhenTheirColumnChangesFullscreen: the other tab of a
// fullscreen column, and a window whose column takes in another one.
func TestClientsHearWhenTheirColumnChangesFullscreen(t *testing.T) {
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true}})
	runTouchClients(t, c, 2, func(_ []*testclient.ToplevelClient, views []*toplevelView) {
		fullscreen := func(stage string, want bool) {
			t.Helper()
			for i, view := range views {
				if got := bool(view.toplevel.scheduled.fullscreen); got != want {
					t.Errorf("%s: window %d told fullscreen = %v, want %v", stage, i, got, want)
				}
			}
		}
		onCompositor(t, c, func() {
			c.ConsumeOrExpelWindowLeft(nil)
			c.SetColumnDisplay(layout.ColumnDisplayTabbed)
			c.SetFullscreen(views[1].id, true)
			fullscreen("tabs", true)
			c.SetColumnDisplay(layout.ColumnDisplayNormal)
			fullscreen("stacked", false)
		})
	})
}

// TestWindowOpenedBehindFullscreenLeavesItAlone: a window that opens while
// another is fullscreen does not take the focus, and the fullscreen one neither
// moves nor stops covering its output, so a game keeps its direct scanout.
func TestWindowOpenedBehindFullscreenLeavesItAlone(t *testing.T) {
	c := newNestedWith(t, Options{Animations: laptopAnimations()})
	runTouchClients(t, c, 1, func(_ []*testclient.ToplevelClient, views []*toplevelView) {
		game := views[0]
		mapped := make(chan struct{}, 1)
		onCompositor(t, c, func() {
			c.SetFullscreen(game.id, true)
			c.tickAnimations(time.Now().Add(time.Minute))
			c.viewMapped = func(*toplevelView) {
				area, _ := c.outputLayoutBounds(c.outputNameForView(game))
				if x, y := game.treePosition(); x != area.X || y != area.Y {
					t.Errorf("the fullscreen window moved to %d,%d", x, y)
				}
				if !c.rendersAboveTopLayer(c.outputNameForView(game)) {
					t.Error("the fullscreen window stopped covering its output")
				}
				if id, _ := c.model.ActiveWindow(); id != game.id {
					t.Errorf("focus went to window %d", id)
				}
				mapped <- struct{}{}
			}
		})
		other, err := testclient.StartToplevelClient(c.SocketName(), time.Hour)
		if err != nil {
			t.Error(err)
			return
		}
		defer other.Close()
		select {
		case <-mapped:
		case <-time.After(2 * time.Second):
			t.Error("the second window never mapped")
		}
	})
}
