package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server pixman-1
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <stdint.h>
#include <wayland-server-core.h>
#include <wayland-server-protocol.h>

// pointer-warp-v1 (wayland-protocols, staging): one global, two requests.
static const struct wl_interface *sysc_warp_types[] = {
	&wl_surface_interface, &wl_pointer_interface, NULL, NULL, NULL,
};
static const struct wl_message sysc_warp_requests[] = {
	{ "destroy", "", NULL },
	{ "warp_pointer", "ooffu", sysc_warp_types },
};
static const struct wl_interface sysc_warp_interface = {
	"wp_pointer_warp_v1", 1, 2, sysc_warp_requests, 0, NULL,
};

extern void sysc_client_warp(uintptr_t, struct wl_resource *, struct wl_resource *,
		double, double, uint32_t);

static void sysc_warp_destroy(struct wl_client *client, struct wl_resource *resource) {
	wl_resource_destroy(resource);
}

static void sysc_warp_pointer(struct wl_client *client, struct wl_resource *resource,
		struct wl_resource *surface, struct wl_resource *pointer,
		wl_fixed_t x, wl_fixed_t y, uint32_t serial) {
	sysc_client_warp((uintptr_t)wl_resource_get_user_data(resource), surface, pointer,
			wl_fixed_to_double(x), wl_fixed_to_double(y), serial);
}

// The requests in the order of sysc_warp_requests.
static const struct {
	void (*destroy)(struct wl_client *, struct wl_resource *);
	void (*warp_pointer)(struct wl_client *, struct wl_resource *, struct wl_resource *,
			struct wl_resource *, wl_fixed_t, wl_fixed_t, uint32_t);
} sysc_warp_impl = { sysc_warp_destroy, sysc_warp_pointer };

static void sysc_warp_bind(struct wl_client *client, void *data, uint32_t version, uint32_t id) {
	struct wl_resource *resource = wl_resource_create(client, &sysc_warp_interface, version, id);
	if (resource == NULL) {
		wl_client_post_no_memory(client);
		return;
	}
	wl_resource_set_implementation(resource, &sysc_warp_impl, data, NULL);
}

struct wl_global *sysc_warp_global_create(struct wl_display *display, uintptr_t handle) {
	return wl_global_create(display, &sysc_warp_interface, 1, (void *)handle, sysc_warp_bind);
}
*/
import "C"
