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
// getting something, such as going straight to the screen without a
// composition step.
type scanoutLog struct {
	what              string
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
		return l.what + " off", true
	case reason == "active":
		return fmt.Sprintf("%s on (%q)", l.what, window), true
	}
	return fmt.Sprintf("%s off: %s (%q)", l.what, reason, window), true
}

// scanoutReason is "active", or why the last frame of a scene output was
// composited.
func scanoutReason(sceneOutput unsafe.Pointer) string {
	return C.GoString(C.sysc_scanout_reason(sceneOutput))
}

func windowLogName(view *toplevelView) string {
	if id := cString(view.toplevel.app_id); id != "" {
		return id
	}
	return "no app-id"
}

func (c *Compositor) logScanout(pointer, sceneOutput unsafe.Pointer) {
	name, window := outputName(pointer), ""
	if view := c.windowAboveTopLayer(name); view != nil {
		window = windowLogName(view)
	}
	if c.scanoutLogs == nil {
		c.scanoutLogs = map[string]*scanoutLog{}
	}
	log := c.scanoutLogs[name]
	if log == nil {
		log = &scanoutLog{what: "direct scanout"}
		c.scanoutLogs[name] = log
	}
	reason := scanoutReason(sceneOutput)
	if line, ok := log.observe(time.Now(), reason, window); ok {
		fmt.Fprintf(os.Stderr, "sysc-compositor: output %s: %s\n", name, line)
	}
}
