package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE -D_GNU_SOURCE
#include <stdbool.h>
#include <wlr/types/wlr_color_management_v1.h>
#include <wlr/types/wlr_compositor.h>
#include <wlr/types/wlr_output.h>
#include <wlr/types/wlr_xdg_shell.h>

static struct wlr_color_manager_v1 *sysc_color_manager_create(struct wl_display *display) {
	const enum wp_color_manager_v1_render_intent intents[] = {
		WP_COLOR_MANAGER_V1_RENDER_INTENT_PERCEPTUAL,
	};
	const enum wp_color_manager_v1_transfer_function functions[] = {
		WP_COLOR_MANAGER_V1_TRANSFER_FUNCTION_GAMMA22,
		WP_COLOR_MANAGER_V1_TRANSFER_FUNCTION_ST2084_PQ,
	};
	const enum wp_color_manager_v1_primaries primaries[] = {
		WP_COLOR_MANAGER_V1_PRIMARIES_SRGB,
		WP_COLOR_MANAGER_V1_PRIMARIES_BT2020,
	};
	const struct wlr_color_manager_v1_options options = {
		.features = { .parametric = true },
		.render_intents = intents,
		.render_intents_len = sizeof(intents) / sizeof(intents[0]),
		.transfer_functions = functions,
		.transfer_functions_len = sizeof(functions) / sizeof(functions[0]),
		.primaries = primaries,
		.primaries_len = sizeof(primaries) / sizeof(primaries[0]),
	};
	return wlr_color_manager_v1_create(display, 1, &options);
}

struct sysc_color_walk {
	struct wlr_color_manager_v1 *manager;
	const struct wlr_image_description_v1_data *preferred;
	bool hdr_content;
};
static void sysc_color_walk_surface(struct wlr_surface *surface, int x, int y, void *data) {
	struct sysc_color_walk *walk = data;
	// Clients that already heard this are not told again.
	wlr_color_manager_v1_set_surface_preferred_image_description(walk->manager,
		surface, walk->preferred);
	const struct wlr_image_description_v1_data *shown =
		wlr_surface_get_image_description_v1_data(surface);
	if (shown != NULL && shown->tf_named == WP_COLOR_MANAGER_V1_TRANSFER_FUNCTION_ST2084_PQ) {
		walk->hdr_content = true;
	}
}
// Tells the surfaces of a window what to draw in, and reports whether one of
// them shows HDR content. It takes surfaces rather than scene buffers, as a
// window scrolled out of view has none that are enabled.
static bool sysc_color_window(struct wlr_color_manager_v1 *manager, struct wlr_xdg_toplevel *toplevel, bool hdr) {
	const struct wlr_image_description_v1_data preferred = {
		.tf_named = hdr ? WP_COLOR_MANAGER_V1_TRANSFER_FUNCTION_ST2084_PQ :
			WP_COLOR_MANAGER_V1_TRANSFER_FUNCTION_GAMMA22,
		.primaries_named = hdr ? WP_COLOR_MANAGER_V1_PRIMARIES_BT2020 :
			WP_COLOR_MANAGER_V1_PRIMARIES_SRGB,
	};
	struct sysc_color_walk walk = { .manager = manager, .preferred = &preferred };
	wlr_surface_for_each_surface(toplevel->base->surface, sysc_color_walk_surface, &walk);
	return walk.hdr_content;
}
*/
import "C"

import (
	"fmt"
	"os"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// hdrLinger is how long an output stays in HDR after its last HDR window, as
// each switch blanks the monitor.
const hdrLinger = 2 * time.Second

// hdrPolicy decides when one output is in HDR.
type hdrPolicy struct {
	on   bool      // in auto, for HDR content
	gone time.Time // when that content was first missing, or zero
	wake *time.Timer
}

func (p *hdrPolicy) want(now time.Time, mode config.HDRMode, content bool) bool {
	if mode != config.HDRAuto {
		p.on = false
		return mode == config.HDROn
	}
	switch {
	case content:
		p.on, p.gone = true, time.Time{}
	case p.on && p.gone.IsZero():
		p.gone = now
	case p.on && now.Sub(p.gone) >= hdrLinger:
		p.on = false
	}
	return p.on
}

func (c *Compositor) hdrMode(pointer unsafe.Pointer) config.HDRMode {
	if section := c.outputConfig(pointer); section != nil {
		return section.HDR.Mode
	}
	return config.HDROff
}

// syncColorManagement tells the windows of an output whether to draw in HDR,
// and reports whether a fullscreen one on its active workspace does. The
// protocol appears with the first output that is set to HDR and can do it:
// without it no client offers HDR.
func (c *Compositor) syncColorManagement(pointer unsafe.Pointer) (content bool) {
	hdr := c.hdrMode(pointer) != config.HDROff && !c.hdrBlocked[pointer] &&
		c.hdrSupport(pointer).missing() == ""
	if c.colorManager == nil {
		if !hdr {
			return false
		}
		if c.colorManager = C.sysc_color_manager_create(c.display); c.colorManager == nil {
			fmt.Fprintln(os.Stderr, "sysc-compositor: no color management: wlr_color_manager_v1_create failed")
			return false
		}
	}
	name := outputName(pointer)
	active := c.activeWorkspaces[name].id
	for _, view := range c.views {
		if view == nil || !view.mapped || view.toplevel == nil || view.outputName != name {
			continue
		}
		shown := bool(C.sysc_color_window(c.colorManager, view.toplevel, C.bool(hdr)))
		content = content || shown && hdr && view.fullscreen && view.workspaceID == active
	}
	return content
}

// watchAutoHDR draws the output now and then while auto keeps it in HDR. The
// end of the content may bring no frame of its own: a window out of view
// damages nothing, and an idle desktop has none when the wait is over.
func (c *Compositor) watchAutoHDR(pointer unsafe.Pointer, policy *hdrPolicy, now time.Time) {
	if policy.wake != nil {
		return
	}
	delay := hdrLinger / 2
	if !policy.gone.IsZero() {
		delay = min(delay, policy.gone.Add(hdrLinger).Sub(now))
	}
	policy.wake = time.AfterFunc(delay, func() {
		_ = c.Post(func() {
			policy.wake = nil
			if _, ok := c.backendOutputs[pointer]; ok && c.hdrPolicies[pointer] == policy {
				C.wlr_output_schedule_frame((*C.struct_wlr_output)(pointer))
			}
		})
	})
}
