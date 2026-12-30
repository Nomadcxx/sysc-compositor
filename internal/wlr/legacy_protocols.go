package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <stdbool.h>
#include <wayland-server-core.h>
#include <wayland-server-protocol.h>
#include <wlr/backend/drm.h>
#include <wlr/render/wlr_renderer.h>
#include <wlr/types/wlr_drm.h>
#include <wlr/types/wlr_drm_lease_v1.h>
#include <wlr/types/wlr_output.h>

// mutter_x11_interop (Niri's resources/mutter-x11-interop.xml). A portal binds
// it to put its dialog over an X11 window. X11 windows come from
// xwayland-satellite, which knows their numbers and we do not, so like Niri
// this takes the request and does nothing.
static const struct wl_interface *sysc_x11_interop_types[] = { &wl_surface_interface, NULL };
static const struct wl_message sysc_x11_interop_requests[] = {
	{ "destroy", "", NULL }, { "set_x11_parent", "ou", sysc_x11_interop_types },
};
static const struct wl_interface sysc_x11_interop_interface = {
	"mutter_x11_interop", 1, 2, sysc_x11_interop_requests, 0, NULL,
};
static void sysc_x11_interop_destroy(struct wl_client *client, struct wl_resource *resource) {
	wl_resource_destroy(resource);
}
static void sysc_x11_interop_set_parent(struct wl_client *client, struct wl_resource *resource,
		struct wl_resource *surface, uint32_t window) {
}
static const struct {
	void (*destroy)(struct wl_client *, struct wl_resource *);
	void (*set_x11_parent)(struct wl_client *, struct wl_resource *, struct wl_resource *, uint32_t);
} sysc_x11_interop_impl = { sysc_x11_interop_destroy, sysc_x11_interop_set_parent };
static void sysc_x11_interop_bind(struct wl_client *client, void *data, uint32_t version, uint32_t id) {
	struct wl_resource *resource = wl_resource_create(client, &sysc_x11_interop_interface, version, id);
	if (resource == NULL) {
		wl_client_post_no_memory(client);
		return;
	}
	wl_resource_set_implementation(resource, &sysc_x11_interop_impl, NULL, NULL);
}
static bool sysc_x11_interop_create(struct wl_display *display) {
	return wl_global_create(display, &sysc_x11_interop_interface, 1, NULL, sysc_x11_interop_bind) != NULL;
}
*/
import "C"

import (
	"errors"
	"log"
	"unsafe"
)

// createLegacyProtocols offers DRM leasing for VR headsets, Mesa's wl_drm for
// old clients and mutter_x11_interop for portals.
func (c *Compositor) createLegacyProtocols() error {
	if !bool(C.sysc_x11_interop_create(c.display)) {
		return errors.New("mutter_x11_interop create failed")
	}
	// Each is nil without a GPU to name or monitors to lease.
	C.wlr_drm_create(c.display, c.renderer)
	c.drmLease = C.wlr_drm_lease_v1_manager_create(c.display, c.backend)
	if c.drmLease != nil {
		c.keep(AddListener(unsafe.Pointer(&c.drmLease.events.request), func(data unsafe.Pointer) {
			// Only headsets are offered, so whoever asks may have one, as in
			// Niri. A lease that fails has already told the client.
			if C.wlr_drm_lease_request_v1_grant((*C.struct_wlr_drm_lease_request_v1)(data)) == nil {
				log.Print("sysc-compositor: DRM lease failed")
			}
		}))
	}
	return nil
}

// offerHeadset takes an output that is not meant for a desktop, such as a VR
// headset, and offers it for lease where the backend can.
func (c *Compositor) offerHeadset(pointer unsafe.Pointer) bool {
	output := (*C.struct_wlr_output)(pointer)
	if !bool(output.non_desktop) {
		return false
	}
	if c.drmLease != nil && bool(C.wlr_output_is_drm(output)) {
		C.wlr_drm_lease_v1_manager_offer_output(c.drmLease, output)
	}
	return true
}
