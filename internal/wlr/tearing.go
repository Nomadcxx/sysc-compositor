package wlr

/*
#cgo pkg-config: wlroots-0.20
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <wlr/types/wlr_output.h>
#include <wlr/types/wlr_tearing_control_v1.h>
#include <wlr/types/wlr_xdg_shell.h>
*/
import "C"

import (
	"fmt"
	"os"
	"time"
	"unsafe"
)

// A refused torn frame costs a test with the driver, and a driver refuses for
// as long as the hardware pointer moves or the output cannot tear at all.
const (
	tearingFirstRetry = 16 * time.Millisecond
	tearingLastRetry  = time.Second
)

// tearing is how one output's torn frames go.
type tearing struct {
	log   scanoutLog
	wait  time.Duration
	retry time.Time
}

// tearingWindow is the window whose frames may reach an output without waiting
// for its next refresh, or nil.
func (c *Compositor) tearingWindow(output unsafe.Pointer) *toplevelView {
	section := c.outputConfig(output)
	if section == nil || !section.AllowTearing || c.sessionLocked {
		return nil
	}
	view := c.windowAboveTopLayer(outputName(output))
	if view == nil {
		return nil
	}
	asked := C.wlr_tearing_control_manager_v1_surface_hint_from_surface(
		c.tearingControl, view.toplevel.base.surface) == C.WP_TEARING_CONTROL_V1_PRESENTATION_HINT_ASYNC
	if rule := view.appearance.AllowTearing; rule != nil {
		asked = *rule
	}
	if !asked {
		return nil
	}
	return view
}

// wantTearing says whether to ask for the next frame of an output to tear.
func (c *Compositor) wantTearing(output unsafe.Pointer) bool {
	view, state := c.tearingWindow(output), c.tearing[output]
	if view == nil {
		if state != nil {
			c.logTearing(output, state, "", nil)
		}
		return false
	}
	return state == nil || !time.Now().Before(state.retry)
}

// tearingAnswered takes the driver's answer to a torn frame.
func (c *Compositor) tearingAnswered(output unsafe.Pointer, accepted bool) {
	state := c.tearing[output]
	if state == nil {
		state = &tearing{log: scanoutLog{what: "tearing"}}
		if c.tearing == nil {
			c.tearing = map[unsafe.Pointer]*tearing{}
		}
		c.tearing[output] = state
	}
	reason := "active"
	if accepted {
		state.wait = 0
	} else {
		reason = "refused by the driver"
		state.wait = min(max(2*state.wait, tearingFirstRetry), tearingLastRetry)
		state.retry = time.Now().Add(state.wait)
	}
	c.logTearing(output, state, reason, c.tearingWindow(output))
}

func (c *Compositor) logTearing(output unsafe.Pointer, state *tearing, reason string, view *toplevelView) {
	window := ""
	if view != nil {
		window = windowLogName(view)
	}
	if line, ok := state.log.observe(time.Now(), reason, window); ok {
		fmt.Fprintf(os.Stderr, "sysc-compositor: output %s: %s\n", outputName(output), line)
	}
}
