package wlr

/*
#cgo pkg-config: wlroots-0.20 scenefx-0.5
#cgo CFLAGS: -DWLR_USE_UNSTABLE -D_GNU_SOURCE
#include <dlfcn.h>
#include <stdbool.h>
#include <scenefx/types/wlr_scene.h>

// Our SceneFX fork can say why the last state was or was not scanned out; the
// stock one says only whether it was.
static const char *sysc_scanout_reason(void *pointer) {
	struct wlr_scene_output *scene_output = pointer;
	static const char *(*reason)(struct wlr_scene_output *);
	static bool looked;
	if (!looked) {
		looked = true;
		reason = (const char *(*)(struct wlr_scene_output *))dlsym(
			RTLD_DEFAULT, "wlr_scene_output_get_scanout_reason");
	}
	if (reason != NULL) {
		return reason(scene_output);
	}
	return scene_output->WLR_PRIVATE.prev_scanout ? "active" : "unknown";
}
*/
import "C"

import (
	"fmt"
	"os"
	"time"
	"unsafe"
)

// scanoutSettle keeps an overlay that comes and goes out of the log.
const scanoutSettle = 500 * time.Millisecond

type scanoutState struct{ reason, window string }

// scanoutLog reports when the fullscreen window of one output starts or stops
// going straight to the screen, without a composition step.
type scanoutLog struct {
	reported, pending scanoutState
	since             time.Time
}

// observe takes the state after a frame, with window empty when no fullscreen
// window covers the output, and returns the line to log, if any.
func (l *scanoutLog) observe(now time.Time, reason, window string) (string, bool) {
	state := scanoutState{reason, window}
	if window == "" {
		state = scanoutState{}
	}
	if state != l.pending {
		l.pending, l.since = state, now
	}
	if state == l.reported || now.Sub(l.since) < scanoutSettle {
		return "", false
	}
	l.reported = state
	switch {
	case window == "":
		return "direct scanout off", true
	case reason == "active":
		return fmt.Sprintf("direct scanout on (%q)", window), true
	}
	return fmt.Sprintf("direct scanout off: %s (%q)", reason, window), true
}

// scanoutReason is "active", or why the last frame of a scene output was
// composited.
func scanoutReason(sceneOutput unsafe.Pointer) string {
	return C.GoString(C.sysc_scanout_reason(sceneOutput))
}

func (c *Compositor) logScanout(pointer, sceneOutput unsafe.Pointer) {
	name, window := outputName(pointer), ""
	if view := c.windowAboveTopLayer(name); view != nil {
		window = cString(view.toplevel.app_id)
		if window == "" {
			window = "no app-id"
		}
	}
	if c.scanoutLogs == nil {
		c.scanoutLogs = map[string]*scanoutLog{}
	}
	log := c.scanoutLogs[name]
	if log == nil {
		log = &scanoutLog{}
		c.scanoutLogs[name] = log
	}
	reason := scanoutReason(sceneOutput)
	if line, ok := log.observe(time.Now(), reason, window); ok {
		fmt.Fprintf(os.Stderr, "sysc-compositor: output %s: %s\n", name, line)
	}
}
