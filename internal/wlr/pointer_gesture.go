package wlr

/*
#include <linux/input-event-codes.h>
#include <wlr/types/wlr_cursor.h>
#include <wlr/types/wlr_scene.h>
#include <wlr/types/wlr_seat.h>
*/
import "C"

import (
	"math"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

// doubleClickTime is Niri's DOUBLE_CLICK_TIME.
const doubleClickTime = 400 * time.Millisecond

// panThreshold is how far the pointer moves before a pan picks its axis.
const panThreshold = 8.0

// pointerPan is Niri's SpatialMovementGrab: a held button drags a workspace's
// view sideways, or its output's workspaces up and down. It holds the pointer
// until every button is up.
type pointerPan struct {
	pointerSwipeState
	startX, startY float64
	lastX, lastY   float64
	// dx and dy are the device's motion since the last update. It goes on
	// where the pointer stops at the edge of the layout.
	dx, dy float64
	moved  bool
}

// move adds a device's motion, if there is a pan to take it.
func (p *pointerPan) move(dx, dy float64) {
	if p != nil {
		p.dx, p.dy, p.moved = p.dx+dx, p.dy+dy, true
	}
}

// startModPan starts Niri's Mod+middle pan over the workspace under the
// pointer in the overview, else over the one its output shows. The window
// under the pointer is not focused, which would scroll to it.
func (c *Compositor) startModPan(timeMsec uint32) bool {
	if c.sessionLocked || c.model == nil || len(c.pressedPointerButtons) != 1 {
		return false
	}
	output := c.outputNameAt(float64(c.cursor.x), float64(c.cursor.y))
	workspace := c.workspaceUnderGesture(output)
	return workspace != 0 && c.startPan(output, workspace, wm.SwipeAxisNone, timeMsec)
}

func (c *Compositor) startPan(output string, workspace uint64, axis wm.SwipeAxis, timeMsec uint32) bool {
	if axis == wm.SwipeAxisHorizontal && !c.model.BeginViewGesture(workspace, false) {
		return false
	}
	x, y := float64(c.cursor.x), float64(c.cursor.y)
	c.pan = &pointerPan{
		pointerSwipeState: pointerSwipeState{lastTimeMsec: timeMsec, axis: axis, output: output, workspaceID: workspace},
		startX:            x, startY: y, lastX: x, lastY: y,
	}
	C.wlr_seat_pointer_notify_clear_focus(c.seat)
	c.focusOutputUnderPointer(output)
	c.showCursorImage("all-scroll")
	return true
}

// focusOutputUnderPointer focuses output and the window it has active.
func (c *Compositor) focusOutputUnderPointer(output string) {
	if output != "" && c.model.Snapshot().FocusedOutput != output && c.model.FocusOutput(output) {
		c.activateWorkspaceFocus()
	}
}

// movePan follows the pointer with the pan, and reports whether there is one.
func (c *Compositor) movePan(timeMsec uint32) bool {
	pan := c.pan
	if pan == nil {
		return false
	}
	x, y := float64(c.cursor.x), float64(c.cursor.y)
	dx, dy := x-pan.lastX, y-pan.lastY
	if pan.moved {
		dx, dy = pan.dx, pan.dy
	}
	pan.lastX, pan.lastY, pan.dx, pan.dy, pan.moved = x, y, 0, 0, false
	timestamp := pan.advanceGestureTime(timeMsec)
	if pan.axis == wm.SwipeAxisNone {
		dx, dy = x-pan.startX, y-pan.startY
		if dx*dx+dy*dy < panThreshold*panThreshold {
			return true
		}
		if math.Abs(dx) > math.Abs(dy) {
			pan.axis = wm.SwipeAxisHorizontal
			c.model.BeginViewGesture(pan.workspaceID, false)
		} else {
			pan.axis = wm.SwipeAxisVertical
			bounds, _ := c.outputLayoutBounds(pan.output)
			c.cancelAnimation(workspaceSwitchKey(pan.output))
			c.model.BeginWorkspacePan(pan.output, bounds.Height)
		}
	}
	if pan.axis == wm.SwipeAxisVertical {
		c.updateWorkspaceGesture(-dy, timestamp)
	} else if c.model.UpdateViewGesture(-dx, timestamp, c.model.OverviewZoom(c.overviewConfig.Zoom), false) {
		c.applyWorkspaceModel()
	}
	return true
}

// endPan lets the pan go: the view snaps to a column, or the workspaces settle
// on one.
func (c *Compositor) endPan(timeMsec uint32) {
	pan := c.pan
	if pan == nil {
		return
	}
	c.pan = nil
	timestamp := pan.advanceGestureTime(timeMsec)
	switch pan.axis {
	case wm.SwipeAxisHorizontal:
		c.endViewGesture(timestamp, false)
	case wm.SwipeAxisVertical:
		c.endWorkspaceGesture(timestamp)
	}
	c.restoreCursorImage()
}

// endViewGesture snaps the view a gesture let go of to a column.
func (c *Compositor) endViewGesture(timestamp time.Duration, touchpad bool) {
	c.model.EndViewGesture(timestamp, touchpad)
	c.applyWorkspaceModel()
	c.activateWorkspaceFocus()
}

// startWindowMove starts a move of view with button: a tiled window is dragged
// to a new place in the layout, a floating one goes with the pointer.
func (c *Compositor) startWindowMove(view *toplevelView, button uint32) bool {
	if !c.startPointerGrab(view, grabMove, 0, button) {
		return false
	}
	if c.model != nil && !c.windowIsFloating(view.id) &&
		c.model.BeginWindowDrag(view.id, float64(c.cursor.x), float64(c.cursor.y)) {
		c.tiledMove = &tiledWindowMoveState{view: view, button: button}
	}
	return true
}

// panFromTitleBar turns a title bar drag that starts out sideways into a pan
// of the window's workspace.
func (c *Compositor) panFromTitleBar(timeMsec uint32) bool {
	move, grab := c.tiledMove, c.pointerGrab
	dx, dy := float64(c.cursor.x)-grab.cursorX, float64(c.cursor.y)-grab.cursorY
	if !move.pansView || math.Abs(dx) <= math.Abs(dy) {
		return false
	}
	c.cancelTiledWindowMove()
	if !c.startPan(move.view.outputName, move.view.workspaceID, wm.SwipeAxisHorizontal, timeMsec) {
		return false
	}
	c.pan.move(dx, dy)
	return c.movePan(timeMsec)
}

// toggleMoveFloating is Niri's second button in a window move: right while the
// left button moves, or left while another does, switches the window between
// tiled and floating and goes on moving it.
func (c *Compositor) toggleMoveFloating(button uint32) bool {
	toggles := func(held uint32) bool {
		if held == uint32(C.BTN_LEFT) {
			return button == uint32(C.BTN_RIGHT)
		}
		return button == uint32(C.BTN_LEFT)
	}
	if c.model == nil {
		return false
	}
	if drag := c.overviewDrag; drag != nil {
		if !toggles(drag.button) {
			return false
		}
		c.model.StartWindowDrag()
		c.SetWindowFloating(drag.view.id, !c.windowIsFloating(drag.view.id))
		c.moveOverviewDrag()
		return true
	}
	grab, view := c.pointerGrab, c.grabView
	if grab == nil || view == nil || grab.mode != grabMove || c.grabButton == 0 || !toggles(c.grabButton) {
		return false
	}
	x, y := float64(c.cursor.x), float64(c.cursor.y)
	left, top := view.layoutPosition()
	size := view.geometry()
	acrossX := (x - float64(left)) / float64(max(size.w, 1))
	acrossY := (y - float64(top)) / float64(max(size.h, 1))
	floating := c.windowIsFloating(view.id)
	if c.tiledMove != nil {
		c.model.CancelWindowDrag()
		c.tiledMove = nil
		c.syncInsertHint()
	}
	if !c.SetWindowFloating(view.id, !floating) {
		return true
	}
	c.cancelAnimation(animationKey{owner: view.id, property: "x"})
	c.cancelAnimation(animationKey{owner: view.id, property: "y"})
	grab.floated = !floating
	if grab.floated {
		if window, ok := c.windowActionSnapshot(&view.id); ok {
			size.w, size.h = window.Tile.Width, window.Tile.Height
		}
	} else if c.model.BeginWindowDrag(view.id, x, y) {
		c.model.StartWindowDrag()
		c.tiledMove = &tiledWindowMoveState{view: view, button: c.grabButton, started: true}
	}
	grab.cursorX, grab.cursorY = x, y
	grab.x, grab.y = int(math.Round(x-acrossX*float64(size.w))), int(math.Round(y-acrossY*float64(size.h)))
	grab.width, grab.height = size.w, size.h
	c.placeView(view, grab.x, grab.y)
	c.showCursorImage("grabbing")
	c.processCursorMotion(nowMsec())
	return true
}

// resizeClick is when, and by which edges, a resize of a window last started.
type resizeClick struct {
	at    time.Time
	edges uint32
}

// doubleResizeClick is Niri's double click with the resize button: by a side
// it toggles the column's full width, by the top or bottom it gives the window
// its automatic height back. A third click resizes, and a floating window has
// neither.
func (c *Compositor) doubleResizeClick(view *toplevelView, edges uint32) bool {
	last := view.resizeClick
	view.resizeClick = resizeClick{at: time.Now(), edges: edges}
	if c.model == nil || c.windowIsFloating(view.id) {
		view.resizeClick = resizeClick{}
		return false
	}
	if last.at.IsZero() || view.resizeClick.at.Sub(last.at) > doubleClickTime {
		return false
	}
	view.resizeClick = resizeClick{}
	c.focusView(view)
	common := edges & last.edges
	if common&(edgeLeft|edgeRight) != 0 {
		c.model.ToggleMaximizeColumn()
	}
	if common&(edgeTop|edgeBottom) != 0 {
		c.model.ResetWindowHeightFor(view.id)
	}
	c.applyWorkspaceModel()
	return true
}

// overviewDrag is a window held in the overview. Until the pointer has moved
// eight pixels it is a click, which selects the window when it is let go.
type overviewDrag struct {
	view    *toplevelView
	button  uint32
	started bool
	// acrossX and acrossY are where in the window the pointer holds it, as
	// parts of its size.
	acrossX, acrossY float64
	tree             *C.struct_wlr_scene_tree
}

// holds reports whether the drag draws the window with this ID itself.
func (d *overviewDrag) holds(id uint64) bool {
	return d != nil && d.started && d.view.id == id
}

// overviewPress is a button press on the open overview, off layer surfaces:
// left holds the window under the pointer, right pans the workspace, and any
// other press selects the empty workspace it lands on.
func (c *Compositor) overviewPress(button, timeMsec uint32) {
	x, y := float64(c.cursor.x), float64(c.cursor.y)
	output := c.outputNameAt(x, y)
	if !c.model.OverviewOpen() || output == "" {
		return
	}
	if c.touchUI != nil {
		// A finger has no gestures of its own here: it selects.
		if !c.overviewSelectAt(x, y) {
			c.CloseOverview()
		}
		return
	}
	alone := len(c.pressedPointerButtons) == 1
	if button == uint32(C.BTN_RIGHT) && alone {
		if workspace := c.workspaceUnderGesture(output); workspace != 0 {
			c.startPan(output, workspace, wm.SwipeAxisHorizontal, timeMsec)
			return
		}
	}
	zoom := c.model.OverviewZoom(c.overviewConfig.Zoom)
	hit, ok := c.model.OverviewHitTest(output, x, y, zoom)
	switch {
	case !ok:
		c.focusOutputUnderPointer(output)
	case hit.WindowID == 0:
		c.overviewSelectAt(x, y)
	case button == uint32(C.BTN_LEFT) && alone:
		c.holdOverviewWindow(output, hit.WindowID, x, y, zoom)
	}
}

func (c *Compositor) holdOverviewWindow(output string, id uint64, x, y, zoom float64) {
	frame, _ := c.model.OverviewFrame(output, zoom)
	for _, view := range c.views {
		if view.id != id || !view.mapped {
			continue
		}
		drag := &overviewDrag{view: view, button: uint32(C.BTN_LEFT)}
		for _, workspace := range frame.Workspaces {
			for _, window := range workspace.Windows {
				if window.ID == id {
					drag.acrossX = (x - float64(window.Bounds.X)) / float64(max(window.Bounds.Width, 1))
					drag.acrossY = (y - float64(window.Bounds.Y)) / float64(max(window.Bounds.Height, 1))
				}
			}
		}
		if c.model.BeginOverviewWindowDrag(id, x, y) {
			c.overviewDrag = drag
		}
		return
	}
}

// moveOverviewDrag follows the pointer with the held window, and reports
// whether there is one.
func (c *Compositor) moveOverviewDrag() bool {
	drag := c.overviewDrag
	if drag == nil {
		return false
	}
	if !c.model.OverviewOpen() {
		c.cancelOverviewDrag()
		return false
	}
	x, y := float64(c.cursor.x), float64(c.cursor.y)
	_, started := c.model.UpdateOverviewWindowDrag(x, y, c.outputNameAt(x, y), c.model.OverviewZoom(c.overviewConfig.Zoom))
	if !started {
		return true
	}
	if !drag.started {
		drag.started = true
		if drag.view.fullscreen {
			c.SetFullscreen(drag.view.id, false)
		}
		c.showCursorImage("grabbing")
		c.syncOverviewScene()
	}
	c.syncInsertHint()
	c.syncOverviewDrag()
	return true
}

// overviewDragOrigin is where the held window's top left corner is drawn.
func (c *Compositor) overviewDragOrigin(zoom float64) (x, y float64) {
	size := c.overviewDrag.view.geometry()
	return float64(c.cursor.x) - c.overviewDrag.acrossX*float64(size.w)*zoom,
		float64(c.cursor.y) - c.overviewDrag.acrossY*float64(size.h)*zoom
}

// syncOverviewDrag draws the held window at the pointer, over the overview and
// its insert hint.
func (c *Compositor) syncOverviewDrag() {
	drag := c.overviewDrag
	if drag == nil || !drag.started {
		return
	}
	drag.drop()
	C.wlr_scene_node_place_above(&c.insertHintTree.node, &c.overviewTree.node)
	zoom := c.model.OverviewZoom(c.overviewConfig.Zoom)
	x, y := c.overviewDragOrigin(zoom)
	c.rememberCaptureNodes(drag.view)
	drag.tree = projectViewPreview(&c.scene.tree, drag.view, int(math.Round(x)), int(math.Round(y)), zoom)
	if drag.tree != nil {
		c.rememberCaptureTree(unsafe.Pointer(drag.tree), drag.view.captureIdentity)
		C.wlr_scene_node_place_above(&drag.tree.node, &c.insertHintTree.node)
	}
}

func (d *overviewDrag) drop() {
	if d.tree != nil {
		C.wlr_scene_node_destroy(&d.tree.node)
		d.tree = nil
	}
}

// finishOverviewDrag drops the held window where the pointer is, or selects it
// if the pointer never moved.
func (c *Compositor) finishOverviewDrag() {
	drag := c.overviewDrag
	if !drag.started {
		c.cancelOverviewDrag()
		if c.model.OverviewOpen() {
			c.overviewSelect(func() bool { return c.model.SelectOverviewWindow(drag.view.id) })
		}
		return
	}
	zoom := c.model.OverviewZoom(c.overviewConfig.Zoom)
	x, y := c.overviewDragOrigin(zoom)
	c.overviewDrag = nil
	drag.drop()
	c.model.CommitOverviewWindowDrag(x, y, zoom)
	c.syncInsertHint()
	c.restoreCursorImage()
	c.applyWorkspaceModel()
	c.activateWorkspaceFocus()
}

// cancelOverviewDrag puts the held window back.
func (c *Compositor) cancelOverviewDrag() {
	drag := c.overviewDrag
	if drag == nil {
		return
	}
	c.overviewDrag = nil
	drag.drop()
	c.model.CancelWindowDrag()
	if drag.started {
		c.syncInsertHint()
		c.restoreCursorImage()
		c.syncOverviewScene()
	}
}
