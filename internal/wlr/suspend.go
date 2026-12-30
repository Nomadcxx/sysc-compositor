package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <wlr/types/wlr_xdg_shell.h>
*/
import "C"

import (
	"time"
	"unsafe"
)

// suspendTicks is how many times in a row the fallback timer has to find a
// window hidden before it is told so: three seconds, as in Niri and Mutter, so
// that a look at another workspace costs its clients nothing.
const suspendTicks = 3

// suspendHiddenWindows tells the windows that nobody has seen for a while
// that they are suspended, so that they can stop working on their contents. It
// runs with the fallback timer and wakes nothing itself.
func (c *Compositor) suspendHiddenWindows() {
	for _, view := range c.views {
		if view.suspended || !view.mapped || view.tree == nil {
			continue
		}
		if offscreenFPS(view) > 0 || c.viewSeen(view) {
			view.hiddenTicks = 0
		} else if view.hiddenTicks++; view.hiddenTicks >= suspendTicks {
			view.suspended = true
			C.wlr_xdg_toplevel_set_suspended(view.toplevel, true)
		}
	}
}

// resumeSeenWindows undoes it, before an output draws a window that has come
// into view.
func (c *Compositor) resumeSeenWindows() {
	for _, view := range c.views {
		if view.suspended && view.mapped && view.tree != nil && (offscreenFPS(view) > 0 || c.viewSeen(view)) {
			view.suspended, view.hiddenTicks = false, 0
			C.wlr_xdg_toplevel_set_suspended(view.toplevel, false)
		}
	}
}

// viewSeen reports whether an output shows a window, itself or as a copy in
// the overview, the window switcher or a workspace switch, or a capture records
// it.
func (c *Compositor) viewSeen(view *toplevelView) bool {
	if sceneFXTreeOnOutput(unsafe.Pointer(view.tree)) {
		return true
	}
	if c.switcher.previews[view.id] != nil {
		return true
	}
	for _, projection := range c.overviewProjections {
		if projection.view == view {
			return true
		}
	}
	if c.capture != nil {
		for _, source := range c.capture.sources {
			if source.view == view && source.started > 0 {
				return true
			}
		}
	}
	return false
}

func offscreenFPS(view *toplevelView) float64 {
	if fps := view.appearance.OffscreenFPS; fps != nil {
		return *fps
	}
	return 0
}

// startOffscreenTimer answers the frame callbacks of hidden windows whose
// offscreen-fps rule asks for more than the fallback timer gives. It runs while
// there is such a window, at the highest rate asked for.
func (c *Compositor) startOffscreenTimer() {
	highest := 0.0
	for _, view := range c.views {
		if view.mapped {
			highest = max(highest, offscreenFPS(view))
		}
	}
	if highest <= 0 || c.offscreenTimer != nil {
		return
	}
	c.offscreenTimer = time.AfterFunc(time.Duration(float64(time.Second)/highest), func() {
		_ = c.Post(func() {
			if c.offscreenTimer == nil {
				return
			}
			c.offscreenTimer = nil
			now := time.Now()
			for _, view := range c.views {
				fps := offscreenFPS(view)
				if fps <= 0 || !view.mapped || view.tree == nil {
					continue
				}
				// A millisecond less, so that the timer's own rate does not
				// miss every other turn.
				if now.Sub(view.offscreenFrame) >= time.Duration(float64(time.Second)/fps)-time.Millisecond {
					view.offscreenFrame = now
					sceneFXSendFallbackFrameDone(unsafe.Pointer(&view.tree.node))
					c.clearWindowBarriers(view)
				}
			}
			c.startOffscreenTimer()
		})
	})
}
