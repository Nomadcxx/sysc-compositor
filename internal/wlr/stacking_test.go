package wlr

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// A resize, open or close snapshot stands in for a window hidden underneath,
// so it must draw over the border fill of a client-decorated window.
func TestAnimationSnapshotsDrawAboveBorders(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c, destroy := newStackingTestCompositor()
	if c == nil {
		t.Fatal("creating the stacking trees")
	}
	defer destroy()
	if !c.windowTreesStackedForTest() {
		t.Fatal("want shadows, borders, animation snapshots, then windows, bottom first")
	}
}

func TestFloatingDecorationsDrawWithTheirWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c, destroy := newStackingTestCompositor()
	if c == nil {
		t.Fatal("creating the stacking trees")
	}
	defer destroy()

	floating := c.newStackingTestView()
	floating.floating = true
	floating.decorations = viewDecorations{
		shadow:         config.Shadow{On: true, Softness: 8},
		ring:           config.FocusRing{Width: 3},
		border:         config.FocusRing{Off: true},
		withBackground: true,
	}
	sceneFXNodeSetPosition(floating.sceneNode(), 30, 60)
	c.createViewDecorations(floating, rect{w: 120, h: 100})

	tiled := c.newStackingTestView()
	tiledLayer := &tiled.tree.node.parent.node
	floatingLayer := &floating.tree.node.parent.node
	if tiledLayer == floatingLayer || !sceneNodeBefore(tiledLayer, floatingLayer) {
		t.Fatal("the floating window's layer must draw above tiled windows")
	}
	if !sceneFXNodeBefore(floating.shadowNode, floating.borderNode) ||
		!sceneFXNodeBefore(floating.borderNode, floating.resizeSnapshot) ||
		!sceneFXNodeBefore(floating.resizeSnapshot, floating.sceneNode()) {
		t.Fatal("want the floating shadow, border, resize snapshot, and window in the same stack, bottom first")
	}
	if x, y := sceneFXNodePosition(floating.sceneNode()); x != 30 || y != 60 {
		t.Fatalf("moving the view to the floating layer changed its position to (%d, %d)", x, y)
	}

	floating.floating = false
	c.syncViewStacking(floating)
	if floating.tree.node.parent != tiled.tree.node.parent ||
		sceneFXNodeBefore(floating.resizeSnapshot, floating.sceneNode()) {
		t.Fatal("returning to tiling must restore the tiled window and animation layers")
	}
}

// TestFloatingWindowsStackInModelOrder: each floating window draws over the
// ones before it, with its decorations, and under a closing window's snapshot.
func TestFloatingWindowsStackInModelOrder(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c, destroy := newStackingTestCompositor()
	if c == nil {
		t.Fatal("creating the stacking trees")
	}
	defer destroy()

	c.views = make(map[unsafe.Pointer]*toplevelView)
	views := make(map[uint64]*toplevelView)
	for id := uint64(1); id <= 3; id++ {
		view := c.newStackingTestView()
		view.id, view.floating = id, true
		c.syncViewStacking(view)
		views[id], c.views[unsafe.Pointer(view.tree)] = view, view
	}
	closing := c.newStackingTestView()
	closing.floating = true
	c.syncViewStacking(closing)

	for _, order := range [][]uint64{{1, 2, 3}, {2, 3, 1}, {3, 1, 2}} {
		c.stackFloatingViews(order)
		for i, id := range order {
			view := views[id]
			if !sceneFXNodeBefore(view.resizeSnapshot, view.sceneNode()) {
				t.Fatalf("order %v: window %d draws under its own snapshot", order, id)
			}
			if i > 0 && !sceneFXNodeBefore(views[order[i-1]].sceneNode(), view.resizeSnapshot) {
				t.Fatalf("order %v: window %d does not draw over window %d", order, id, order[i-1])
			}
			if !sceneFXNodeBefore(view.sceneNode(), closing.sceneNode()) {
				t.Fatalf("order %v: window %d draws over a node outside the order", order, id)
			}
		}
	}
}
