package wlr

/*
#cgo pkg-config: wlroots-0.20 scenefx-0.5
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <stdlib.h>
#include <wlr/types/wlr_output.h>
#include <scenefx/types/wlr_scene.h>

static void *sysc_draw_timer_create(void) {
	return calloc(1, sizeof(struct wlr_scene_timer));
}

// What the last frame took on the CPU and the GPU, or -1 if that isn't known.
static int64_t sysc_draw_timer_read(void *timer) {
	return wlr_scene_timer_get_duration_ns(timer);
}

static void sysc_draw_timer_reset(void *timer) {
	wlr_scene_timer_finish(timer);
	*(struct wlr_scene_timer *)timer = (struct wlr_scene_timer){0};
}
*/
import "C"

import (
	"time"
	"unsafe"
)

// lateOutput is an output that draws as late as it safely can.
type lateOutput struct {
	lateDrawing
	timer unsafe.Pointer // a wlr_scene_timer
	at    time.Duration  // when the frame that waits is drawn, or 0
}

// syncLateDrawing follows the output's config and returns its state, nil when
// it draws at once.
func (c *Compositor) syncLateDrawing(output unsafe.Pointer) *lateOutput {
	late, section := c.pacing.late[output], c.outputConfig(output)
	switch wanted := section != nil && section.LateDrawing; {
	case wanted && late == nil:
		late = &lateOutput{timer: C.sysc_draw_timer_create()}
		c.pacing.late[output] = late
	case !wanted && late != nil:
		c.stopLateDrawing(output)
		late = nil
	}
	return late
}

func (c *Compositor) stopLateDrawing(output unsafe.Pointer) {
	if late := c.pacing.late[output]; late != nil {
		delete(c.pacing.late, output)
		C.sysc_draw_timer_reset(late.timer)
		C.free(late.timer)
	}
}

// releaseDrawTimers runs before the renderer goes, which the timers belong to.
func (c *Compositor) releaseDrawTimers() {
	for _, late := range c.pacing.late {
		C.sysc_draw_timer_reset(late.timer)
	}
}

// postponeFrame says whether the frame an output is ready for waits for its
// timer. A torn frame has no refresh to wait for.
func (c *Compositor) postponeFrame(output unsafe.Pointer) bool {
	late := c.syncLateDrawing(output)
	if late == nil {
		return false
	}
	if late.at != 0 {
		return true
	}
	if c.tearingWindow(output) != nil {
		return false
	}
	late.at = late.drawAt(c.screenClock(output), pacingNow())
	if late.at == 0 {
		return false
	}
	c.setPacingTimer()
	return true
}

// drawPostponed draws the frames whose time has come.
func (c *Compositor) drawPostponed(now time.Duration) {
	var due []unsafe.Pointer
	for output, late := range c.pacing.late {
		if late.at != 0 && late.at <= now {
			due = append(due, output)
		}
	}
	for _, output := range due {
		// Drawing for one output can take another away.
		if late := c.pacing.late[output]; late != nil {
			at := late.at
			late.at = 0
			if (*C.struct_wlr_output)(output).enabled {
				c.drawOutput(output, at)
			}
		}
	}
}

// drawTimer is what the scene times an output's next frame with, or nil.
func (c *Compositor) drawTimer(output unsafe.Pointer) unsafe.Pointer {
	if late := c.pacing.late[output]; late != nil {
		return late.timer
	}
	return nil
}

// learnFromFrame tells the output how the frame it has just shown went. An
// output without a refresh of its own, such as a virtual one, never learns and
// so never waits: it shows a frame when it is drawn.
func (c *Compositor) learnFromFrame(output unsafe.Pointer, frame drawnFrame, missed int, flags uint32) {
	if late := c.pacing.late[output]; late != nil && flags&C.WLR_OUTPUT_PRESENT_VSYNC != 0 {
		cost := max(frame.took, time.Duration(C.sysc_draw_timer_read(late.timer)))
		late.shown(cost, missed, frame.waited != 0)
	}
}
