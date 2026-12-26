package wlr

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestScrolledColumnStaysOffTheNextOutput: a column scrolled wholly past the
// edge of its output is not drawn on the output that lies there, and is drawn
// again once it is back.
func TestScrolledColumnStaysOffTheNextOutput(t *testing.T) {
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true}})
	headless, err := addHeadlessTestOutput(c, 800, 600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(headless.destroy)
	runTouchClients(t, c, 4, func(clients []*testclient.ToplevelClient, views []*toplevelView) {
		for _, client := range clients {
			if err := client.Paint(0xff3498db, 400, 300); err != nil {
				t.Error(err)
			}
		}
		for _, focus := range []int{0, 3, 0} {
			onCompositor(t, c, func() { c.FocusWindow(views[focus].id) })
			onCompositor(t, c, func() {
				for i, view := range views {
					own := c.outputNameForView(view)
					area, _ := c.outputLayoutBounds(own)
					x, y := view.treePosition()
					g := view.geometry()
					if inside := x+g.w > area.X && x < area.X+area.Width; inside && !bool(view.tree.node.enabled) {
						t.Errorf("focus %d: window %d is in view and not drawn", focus, i)
					}
					for _, output := range c.OutputSnapshot() {
						if output.Name == own || output.Logical == nil {
							continue
						}
						l := output.Logical
						if bool(view.tree.node.enabled) && x+g.w <= area.X && x < int(l.X)+int(l.Width) && x+g.w > int(l.X) && y < int(l.Y)+int(l.Height) && y+g.h > int(l.Y) {
							t.Errorf("focus %d: window %d of %s is drawn on %s", focus, i, own, output.Name)
						}
					}
				}
			})
		}
	})
}
