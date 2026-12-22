package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <wlr/types/wlr_cursor.h>
#include <wlr/types/wlr_seat.h>
*/
import "C"

import (
	"strings"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

// WarpAfterAction is warpAfter for a niri-ipc action name.
func (c *Compositor) WarpAfterAction(ipcName string) func() {
	return c.warpAfter(kebabName(ipcName))
}

// warpAfter returns what moves the pointer to the focused window once the named
// action has run, for warp-mouse-to-focus.
func (c *Compositor) warpAfter(action string) func() {
	if c.warpMouseToFocus == nil || c.model == nil || !warpsPointer(action) {
		return func() {}
	}
	output := c.model.Snapshot().FocusedOutput
	return func() { c.warpPointerToFocus(c.model.Snapshot().FocusedOutput != output) }
}

// warpsPointer reports whether Niri warps after an action. Resizing, centering
// and moving whole workspaces on their own output do not.
func warpsPointer(action string) bool {
	switch action {
	case bind.ActionMoveWindowToFloating, bind.ActionMoveWindowToTiling:
		return false
	case bind.ActionExpelWindowFromColumn, bind.ActionToggleColumnTabbedDisplay,
		bind.ActionSetColumnDisplay, bind.ActionSwitchFocusFloatingAndTiling:
		return true
	}
	for _, prefix := range []string{"focus-", "move-column-", "move-window-", "move-workspace-to-monitor",
		"consume-or-expel-window-", "swap-window-"} {
		if strings.HasPrefix(action, prefix) {
			return true
		}
	}
	return false
}

// warpPointerToFocus moves the pointer into the focused window and reports
// whether it did. centered is for a focus that changed output.
func (c *Compositor) warpPointerToFocus(centered bool) bool {
	view := c.focusedView
	if c.warpMouseToFocus == nil || c.model == nil || c.pointerGrab != nil || c.tabletInRange ||
		c.model.OverviewOpen() || view == nil || c.keyboardFocusedView() != view {
		return false
	}
	for _, window := range c.model.Snapshot().Windows {
		if window.ID != view.id {
			continue
		}
		output, ok := c.outputLayoutBounds(window.Output)
		if !ok {
			return false
		}
		target := intersectBounds(output, layout.Bounds{X: window.Tile.X, Y: window.Tile.Y,
			Width: window.Tile.Width, Height: window.Tile.Height})
		mode := c.warpMouseToFocus.Mode
		x, y, move := warpPoint(target, float64(c.cursor.x), float64(c.cursor.y),
			centered || mode != "", mode == "center-xy-always")
		if !move {
			return false
		}
		C.wlr_cursor_warp_closest(c.cursor, nil, C.double(x), C.double(y))
		c.damageCapturePointers()
		c.refocusPointer(nowMsec())
		return true
	}
	return false
}

func intersectBounds(a, b layout.Bounds) layout.Bounds {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return layout.Bounds{X: x, Y: y,
		Width: min(a.X+a.Width, b.X+b.Width) - x, Height: min(a.Y+a.Height, b.Y+b.Height) - y}
}

// warpPoint is Niri's move_cursor_to_rect: only the axis that is outside the
// target moves, unless both asks for the two, or always for a warp from inside.
func warpPoint(target layout.Bounds, x, y float64, both, always bool) (float64, float64, bool) {
	if target.Width <= 0 || target.Height <= 0 {
		return x, y, false
	}
	left, top := float64(target.X), float64(target.Y)
	width, height := float64(target.Width), float64(target.Height)
	insideX, insideY := x >= left && x <= left+width, y >= top && y <= top+height
	if insideX && insideY && !always {
		return x, y, false
	}
	if both || always || !insideX {
		x = left + width/2
	}
	if both || always || !insideY {
		y = top + height/2
	}
	return x, y, true
}

// pointerTarget is what the pointer is over, as far as focus goes.
type pointerTarget struct {
	output string
	view   *toplevelView
	layer  *layerSurface
}

func (c *Compositor) pointerTarget() pointerTarget {
	x, y := float64(c.cursor.x), float64(c.cursor.y)
	surface, _, _ := c.surfaceAt(x, y)
	target := pointerTarget{output: c.outputNameAt(x, y), view: c.viewForSurface(surface)}
	if surface != nil && target.view == nil {
		target.layer = c.layerSurfaceForSurface(surface)
	}
	return target
}

// mouseMayMoveFocus reports whether focus-follows-mouse applies now.
func (c *Compositor) mouseMayMoveFocus() bool {
	return c.focusFollowsMouse != nil && c.model != nil && c.pointerGrab == nil && c.tiledMove == nil &&
		c.pan == nil && c.overviewDrag == nil &&
		len(c.pressedPointerButtons) == 0 && !bool(C.wlr_seat_pointer_has_grab(c.seat)) && !c.sessionLocked &&
		!c.switcher.isOpen() && !c.exitDialog.open && c.shotUI == nil && c.pickWindow == nil && c.pickColor == nil
}

// focusFollowsPointer focuses what the pointer has just entered.
func (c *Compositor) focusFollowsPointer(before pointerTarget) {
	now := c.pointerTarget()
	if now.output != "" && now.output != before.output && c.model.FocusOutput(now.output) {
		c.activateWorkspaceFocus()
	}
	if now.view != nil && now.view != before.view && !c.overviewShown() {
		scroll, ok := c.model.FocusFollowsMouseOn(now.view.id)
		if limit := c.focusFollowsMouse.MaxScrollAmount; ok && (limit == nil || scroll <= *limit) {
			c.focusViewWithoutRaising(now.view)
		}
	}
	if now.layer != nil && now.layer != before.layer {
		c.focusLayerSurface(now.layer)
	}
}

// pointerHiding is cursor hide-when-typing and hide-after-inactive-ms.
type pointerHiding struct {
	whenTyping bool
	after      *time.Duration
	hidden     bool
	active     time.Time
	timer      *time.Timer
	generation uint64
}

func (c *Compositor) configurePointerHiding(whenTyping bool, after *time.Duration) {
	h := &c.pointerHiding
	h.whenTyping = whenTyping
	if h.timer != nil {
		h.timer.Stop()
		h.timer = nil
	}
	h.generation++
	h.after, h.active = after, time.Now()
	c.schedulePointerHide()
}

// schedulePointerHide keeps one timer running rather than one per event.
func (c *Compositor) schedulePointerHide() {
	h := &c.pointerHiding
	if h.after == nil || h.timer != nil {
		return
	}
	generation := h.generation
	h.timer = time.AfterFunc(*h.after-time.Since(h.active), func() {
		_ = c.Post(func() {
			if h.generation != generation {
				return
			}
			h.timer = nil
			if time.Since(h.active) < *h.after {
				c.schedulePointerHide()
				return
			}
			c.hidePointer()
		})
	})
}

func (c *Compositor) hidePointerForTyping() {
	if c.pointerHiding.whenTyping && !c.tabletInRange {
		c.hidePointer()
	}
}

func (c *Compositor) hidePointer() {
	if c.pointerHiding.hidden {
		return
	}
	c.pointerHiding.hidden = true
	C.wlr_cursor_unset_image(c.cursor)
	c.damageCapturePointers()
}

// pointerActivity shows the pointer again and restarts the time to its hiding.
func (c *Compositor) pointerActivity() {
	h := &c.pointerHiding
	h.active = time.Now()
	c.schedulePointerHide()
	if !h.hidden {
		return
	}
	h.hidden = false
	if c.drawnImage == "" {
		c.restoreCursorImage()
	} else {
		c.showCursorImage(c.drawnImage)
	}
	c.damageCapturePointers()
}
