package wlr

import (
	"image"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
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

// TestPartlyVisibleColumnStaysOffTheNextOutput: the part of a column past the
// edge of its output is neither drawn nor clickable on the output that lies
// there, border and shadow included.
func TestPartlyVisibleColumnStaysOffTheNextOutput(t *testing.T) {
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true}})
	if !sceneFXCanClipNodes() {
		t.Skip("this SceneFX has no wlr_scene_node_set_clip_box")
	}
	headless, err := addHeadlessTestOutput(c, 800, 600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(headless.destroy)
	runTouchClients(t, c, 2, func(clients []*testclient.ToplevelClient, views []*toplevelView) {
		var own string
		onCompositor(t, c, func() { own = c.outputNameForView(views[0]) })
		for i, client := range clients {
			var size image.Point
			onCompositor(t, c, func() {
				area, _ := c.outputLayoutBounds(own)
				size = image.Pt(area.Width*2/3, area.Height/2)
				c.FocusWindow(views[i].id)
				c.SetColumnWidth(layout.SizeChange{Fixed: size.X})
				c.applyWorkspaceModel()
			})
			if err := client.Paint(0xff3498db, size.X, size.Y); err != nil {
				t.Error(err)
			}
		}
		onCompositor(t, c, func() {
			view := views[0] // the other output lies to the left
			area, _ := c.outputLayoutBounds(own)
			edge := area.X
			x, y := view.treePosition()
			g := view.geometry()
			if x+20 >= edge || x+g.w <= edge+20 || c.outputNameAt(float64(edge-5), float64(y)) == "" {
				t.Errorf("the first column spans %d to %d, which does not cross onto an output at %d", x, x+g.w, edge)
				return
			}
			middle := y + g.h/2
			if surface, _, _ := c.surfaceAt(float64(edge+5), float64(middle)); c.viewForSurface(surface) != view {
				t.Error("the column cannot be clicked on its own output")
			}
			if surface, _, _ := c.surfaceAt(float64(edge-5), float64(middle)); surface != nil {
				t.Error("the column can be clicked on the next output")
			}
			for output := range c.sceneOutputs {
				frame, err := c.captureOutput(output)
				if err != nil {
					t.Error(err)
					continue
				}
				if box := c.outputLayoutBox(output); box.Min.X == area.X {
					if got := frame.NRGBAAt(5, middle-area.Y); got.B != 0xdb {
						t.Errorf("the column is not drawn on its own output: %v", got)
					}
					continue
				}
				empty, drawn := frame.NRGBAAt(0, 0), 0
				for py := range frame.Bounds().Dy() {
					for px := range frame.Bounds().Dx() {
						if frame.NRGBAAt(px, py) != empty {
							drawn++
						}
					}
				}
				if drawn > 0 {
					t.Errorf("%d pixels of the column are drawn on the next output", drawn)
				}
			}
		})
	})
}

// TestOverviewShowsColumnsPastTheEdge: a column scrolled wholly off its output is
// not drawn there, yet is part of the strip that the overview shows.
func TestOverviewShowsColumnsPastTheEdge(t *testing.T) {
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true}})
	runTouchClients(t, c, 4, func(clients []*testclient.ToplevelClient, views []*toplevelView) {
		for _, client := range clients {
			if err := client.Paint(0xff3498db, 700, 300); err != nil {
				t.Error(err)
			}
		}
		onCompositor(t, c, func() {
			for _, view := range views {
				c.FocusWindow(view.id)
				c.SetColumnWidth(layout.SizeChange{Fixed: 700})
			}
		})
		onCompositor(t, c, func() {
			if !views[0].offOutput {
				t.Error("the first column is still in view")
			}
			c.ToggleOverview()
			shown := map[*toplevelView]bool{}
			for _, projection := range c.overviewProjections {
				shown[projection.view] = true
			}
			for i, view := range views {
				if !shown[view] {
					t.Errorf("the overview lacks window %d", i)
				}
			}
		})
	})
}
