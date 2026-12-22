package wlr

import (
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

func windowTile(c *Compositor, id uint64) (layout.Placement, uint64) {
	for _, window := range c.model.Snapshot().Windows {
		if window.ID == id {
			return window.Tile, window.WorkspaceID
		}
	}
	return layout.Placement{}, 0
}

// overviewSpots are the centre of a window in the open overview and of the
// row below its own.
func overviewSpots(t *testing.T, c *Compositor, id uint64) (window, below layout.Bounds) {
	t.Helper()
	frame, ok := c.model.OverviewFrame(c.FocusedOutputName(), c.model.OverviewZoom(c.overviewConfig.Zoom))
	for index, row := range frame.Workspaces {
		for _, candidate := range row.Windows {
			if candidate.ID == id && index+1 < len(frame.Workspaces) {
				window, below = candidate.Bounds, frame.Workspaces[index+1].Bounds
			}
		}
	}
	if !ok || window.Width == 0 || below.Width == 0 {
		t.Error("the window has no place in the overview, or no workspace below it")
	}
	return window, below
}

func middle(b layout.Bounds) (float64, float64) {
	return float64(b.X + b.Width/2), float64(b.Y + b.Height/2)
}

// TestOverviewLeftDragMovesTheWindow: a press alone selects nothing; a drag
// draws the window at the pointer and drops it on the workspace there, with
// the overview still open; a click selects when it is let go.
func TestOverviewLeftDragMovesTheWindow(t *testing.T) {
	pointerBindHarness(t, "binds {}\n", func(c *Compositor, _ *testclient.ToplevelClient,
		pointer *fakePointer, _ *fakeKeyboard, view *toplevelView) {
		onCompositor(t, c, func() {
			if !c.model.MapWindow(1000, c.FocusedOutputName()) {
				t.Error("could not map a second column")
				return
			}
			c.applyWorkspaceModel()
			c.animationConfig.Off = true
			if !c.OpenOverview() {
				t.Error("could not open the overview")
				return
			}
			_, first := windowTile(c, view.id)
			window, below := overviewSpots(t, c, view.id)
			pointer.moveTo(middle(window))
			pointer.button(buttonLeft, true)
			if !c.model.OverviewOpen() || c.overviewDrag == nil || c.overviewDrag.started {
				t.Error("the press selected the window, or did not hold it")
				return
			}
			x, y := middle(below)
			pointer.moveTo(x, y)
			if !c.overviewDrag.started || c.overviewDrag.tree == nil || c.drawnImage != "grabbing" {
				t.Errorf("the drag draws nothing at the pointer (image %q)", c.drawnImage)
			}
			if c.insertHintNode == nil {
				t.Error("the drag shows no insert hint")
			}
			pointer.button(buttonLeft, false)
			_, moved := windowTile(c, view.id)
			if moved == first || !c.model.OverviewOpen() || focusedWorkspaceID(c) != first {
				t.Errorf("after the drop: workspace %d (from %d), overview open %v, focused workspace %d",
					moved, first, c.model.OverviewOpen(), focusedWorkspaceID(c))
			}
			if c.overviewDrag != nil || c.insertHintNode != nil || c.drawnImage != "default" {
				t.Error("the drop left the drag, its hint or its image behind")
			}

			window = layout.Bounds{}
			frame, _ := c.model.OverviewFrame(c.FocusedOutputName(), c.model.OverviewZoom(c.overviewConfig.Zoom))
			for _, row := range frame.Workspaces {
				for _, candidate := range row.Windows {
					if candidate.ID == view.id {
						window = candidate.Bounds
					}
				}
			}
			pointer.moveTo(middle(window))
			pointer.button(buttonLeft, true)
			pointer.button(buttonLeft, false)
			if c.model.OverviewOpen() || focusedWorkspaceID(c) != moved || c.focusedView != view {
				t.Error("a click on the window did not select it")
			}
		})
	})
}

// TestOverviewRightDragPansTheWorkspace: the view follows the pointer at the
// overview's zoom and settles on a column; no window is moved.
func TestOverviewRightDragPansTheWorkspace(t *testing.T) {
	pointerBindHarness(t, "binds {}\n", func(c *Compositor, _ *testclient.ToplevelClient,
		pointer *fakePointer, _ *fakeKeyboard, view *toplevelView) {
		onCompositor(t, c, func() {
			for id := uint64(1000); id < 1004; id++ {
				c.model.MapWindow(id, c.FocusedOutputName())
			}
			c.applyWorkspaceModel()
			c.animationConfig.Off = true
			if !c.OpenOverview() {
				t.Error("could not open the overview")
				return
			}
			bounds, _ := c.outputLayoutBounds(c.FocusedOutputName())
			x, y := middle(bounds)
			before, _ := windowTile(c, 1003)
			pointer.moveTo(x, y)
			pointer.button(buttonRight, true)
			if c.pan == nil || c.drawnImage != "all-scroll" {
				t.Errorf("right press started no pan (image %q)", c.drawnImage)
				return
			}
			pointer.moveTo(x+50, y)
			after, _ := windowTile(c, 1003)
			want := int(50 / c.model.OverviewZoom(c.overviewConfig.Zoom))
			if got := after.X - before.X; got < want-1 || got > want+1 {
				t.Errorf("a 50 px pan moved the view by %d, want %d", got, want)
			}
			pointer.button(buttonRight, false)
			if c.pan != nil || c.model.ViewGestureWorkspace() != 0 || !c.model.OverviewOpen() || c.drawnImage != "default" {
				t.Error("the release did not end the pan, or closed the overview")
			}
		})
	})
}

// TestModMiddleDragPans: Mod+middle picks its axis after eight pixels, a
// column view sideways and the output's workspaces up and down.
func TestModMiddleDragPans(t *testing.T) {
	pointerBindHarness(t, "binds {}\n", func(c *Compositor, client *testclient.ToplevelClient,
		pointer *fakePointer, keyboard *fakeKeyboard, view *toplevelView) {
		onCompositor(t, c, func() {
			for id := uint64(1000); id < 1004; id++ {
				c.model.MapWindow(id, c.FocusedOutputName())
			}
			c.applyWorkspaceModel()
			c.animationConfig.Off = true
			first := focusedWorkspaceID(c)
			output := c.FocusedOutputName()
			bounds, _ := c.outputLayoutBounds(output)
			x, y := middle(bounds)
			before, _ := windowTile(c, 1003)
			keyboard.key(c.modKeycode(), true)
			pointer.moveTo(x, y)
			pointer.button(buttonMiddle, true)
			pointer.moveTo(x+6, y)
			if after, _ := windowTile(c, 1003); after.X != before.X {
				t.Error("the pan started before eight pixels")
			}
			pointer.moveTo(x+60, y+5)
			if after, _ := windowTile(c, 1003); after.X-before.X < 58 || after.X-before.X > 62 {
				t.Errorf("a 60 px pan moved the view by %d", after.X-before.X)
			}
			pointer.button(buttonMiddle, false)

			// From low on the output, so that the drag passes half a workspace,
			// gap included, with no momentum to help it.
			y = float64(bounds.Y) + float64(bounds.Height)*0.9
			pointer.moveTo(x, y)
			pointer.button(buttonMiddle, true)
			pointer.moveTo(x, y-float64(bounds.Height)*0.45)
			if offset, ok := c.model.WorkspaceRenderOffset(output); !ok || offset < 0.35 || offset > 0.45 {
				t.Errorf("workspace offset %v (%v) after 0.45 of the output", offset, ok)
			}
			pointer.moveTo(x, float64(bounds.Y+1))
			pointer.button(buttonMiddle, false)
			if focusedWorkspaceID(c) == first {
				t.Error("a drag up by most of the output did not switch the workspace")
			}
			keyboard.key(c.modKeycode(), false)
			c.model.FocusWorkspaceID(first)
			c.applyWorkspaceModel()
		})
	})
}

// TestDoubleResizeClick: a second Mod+right within 400 ms toggles the full
// width from a side and resets the height from the top or bottom, and a third
// resizes. A slow second click resizes too.
func TestDoubleResizeClick(t *testing.T) {
	pointerBindHarness(t, "binds {}\n", func(c *Compositor, _ *testclient.ToplevelClient,
		pointer *fakePointer, keyboard *fakeKeyboard, view *toplevelView) {
		onCompositor(t, c, func() {
			c.animationConfig.Off = true
			c.model.SetWindowHeightFor(view.id, layout.SizeChange{Fixed: 200})
			c.applyWorkspaceModel()
			before, _ := windowTile(c, view.id)
			keyboard.key(c.modKeycode(), true)
			x, y := view.treePosition()
			pointer.moveTo(float64(x+1), float64(y+1))
			click := func() (resized bool) {
				pointer.button(buttonRight, true)
				resized = c.pointerGrab != nil
				pointer.button(buttonRight, false)
				return resized
			}
			if !click() {
				t.Error("the first click did not resize")
			}
			if click() {
				t.Error("the second click resized")
			}
			after, _ := windowTile(c, view.id)
			if after.Width <= before.Width || after.Height <= before.Height {
				t.Errorf("a double click in the corner: %dx%d from %dx%d, want full width and height",
					after.Width, after.Height, before.Width, before.Height)
			}
			x, y = view.treePosition()
			pointer.moveTo(float64(x+1), float64(y+1))
			if !click() {
				t.Error("the third click did not resize")
			}
			view.resizeClick.at = view.resizeClick.at.Add(-time.Second)
			if !click() {
				t.Error("a slow second click did not resize")
			}
			keyboard.key(c.modKeycode(), false)
		})
	})
}

// TestRightClickInAMoveTogglesFloating: right while Mod+left moves a window
// makes it float at the pointer, and again puts it back in the layout.
func TestRightClickInAMoveTogglesFloating(t *testing.T) {
	pointerBindHarness(t, "binds {}\n", func(c *Compositor, _ *testclient.ToplevelClient,
		pointer *fakePointer, keyboard *fakeKeyboard, view *toplevelView) {
		onCompositor(t, c, func() {
			c.animationConfig.Off = true
			x, y := c.viewCenter(view)
			keyboard.key(c.modKeycode(), true)
			pointer.moveTo(x, y)
			pointer.button(buttonLeft, true)
			pointer.button(buttonRight, true)
			pointer.button(buttonRight, false)
			if !c.windowIsFloating(view.id) || c.tiledMove != nil || c.pointerGrab == nil {
				t.Error("the right click did not turn the move into a floating one")
				return
			}
			left, top := view.treePosition()
			pointer.moveTo(x+30, y+20)
			if nowLeft, nowTop := view.treePosition(); nowLeft-left != 30 || nowTop-top != 20 {
				t.Errorf("the floating window moved by (%d, %d), want (30, 20)", nowLeft-left, nowTop-top)
			}
			pointer.button(buttonRight, true)
			pointer.button(buttonRight, false)
			if c.windowIsFloating(view.id) || c.tiledMove == nil || !c.tiledMove.started {
				t.Error("a second right click did not put the window back in the layout")
			}
			pointer.button(buttonRight, true)
			pointer.button(buttonRight, false)
			pointer.button(buttonLeft, false)
			keyboard.key(c.modKeycode(), false)
			left, top = view.treePosition()
			if tile, _ := windowTile(c, view.id); !tile.Floating || tile.X != left || tile.Y != top || c.pointerGrab != nil {
				t.Errorf("after the release: %+v, window drawn at (%d, %d)", tile, left, top)
			}
		})
	})
}
