package testclient

/*
#cgo pkg-config: wayland-client
#include <string.h>
#include <wayland-client.h>

// pointer-warp-v1, written out by hand like the other protocols here.
static const struct wl_interface *warp_types[] = {&wl_surface_interface, &wl_pointer_interface, NULL, NULL, NULL};
static const struct wl_message warp_requests[] = {{"destroy", "", NULL}, {"warp_pointer", "ooffu", warp_types}};
static const struct wl_interface warp_interface = {"wp_pointer_warp_v1", 1, 2, warp_requests, 0, NULL};

static void warp_global(void *data, struct wl_registry *registry, uint32_t name,
		const char *interface, uint32_t version) {
	if (strcmp(interface, warp_interface.name) == 0)
		*(struct wl_proxy **)data = wl_registry_bind(registry, name, &warp_interface, 1);
}
static void warp_global_remove(void *data, struct wl_registry *registry, uint32_t name) {}
static const struct wl_registry_listener warp_registry = {warp_global, warp_global_remove};

// Returns 0, or the step that failed.
static int warp_pointer(struct wl_display *display, struct wl_surface *surface,
		struct wl_pointer *pointer, double x, double y, uint32_t serial) {
	struct wl_proxy *manager = NULL;
	struct wl_registry *registry = wl_display_get_registry(display);
	wl_registry_add_listener(registry, &warp_registry, &manager);
	wl_display_roundtrip(display);
	wl_registry_destroy(registry);
	if (manager == NULL) return 1;
	wl_proxy_marshal_flags(manager, 1, NULL, 1, 0, surface, pointer,
		wl_fixed_from_double(x), wl_fixed_from_double(y), serial);
	wl_proxy_marshal_flags(manager, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
	return wl_display_roundtrip(display) < 0 ? 2 : 0;
}
*/
import "C"

import "fmt"

// WarpPointer asks for the pointer at x, y on the toplevel's surface, with the
// serial of the last enter event plus serialOffset.
func (c *ToplevelClient) WarpPointer(x, y float64, serialOffset uint32) error {
	if step := C.warp_pointer(c.state.display, c.state.surface, c.state.pointer,
		C.double(x), C.double(y), c.state.enter_serial+C.uint32_t(serialOffset)); step != 0 {
		return fmt.Errorf("pointer warp failed at step %d%s", step, c.failure())
	}
	return nil
}
