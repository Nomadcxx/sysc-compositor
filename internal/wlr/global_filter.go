package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <stdbool.h>
#include <stdlib.h>
#include <string.h>

#include <wayland-server-core.h>
#include <wlr/types/wlr_primary_selection_v1.h>
#include <wlr/types/wlr_security_context_v1.h>

// sysc_global_filter decides which globals a client sees. libwayland asks
// again when the client binds, and a refusal there is a protocol error that
// kills the client. So an answer must never change while a client lives: a
// setting that hides a global is recorded on the client when it connects, as
// Niri does.
struct sysc_global_filter {
	struct wlr_security_context_manager_v1 *security;
	struct wl_listener client_created;
	bool primary_selection_disabled;
};

// The globals a client in a security context does not see. Niri 26.04
// restricts these (client_is_unrestricted in src/niri.rs), apart from the
// last group, which Niri does not offer and which gives the same powers.
static const char *const sysc_restricted_globals[] = {
	"ext_data_control_manager_v1",
	"ext_foreign_toplevel_list_v1",
	"ext_session_lock_manager_v1",
	"ext_workspace_manager_v1",
	"wp_security_context_manager_v1",
	"zwlr_data_control_manager_v1",
	"zwlr_foreign_toplevel_manager_v1",
	"zwlr_gamma_control_manager_v1",
	"zwlr_layer_shell_v1",
	"zwlr_output_manager_v1",
	"zwlr_screencopy_manager_v1",
	"zwlr_virtual_pointer_manager_v1",
	"zwp_input_method_manager_v2",
	"zwp_virtual_keyboard_manager_v1",

	"ext_foreign_toplevel_image_capture_source_manager_v1",
	"ext_image_copy_capture_manager_v1",
	"ext_output_image_capture_source_manager_v1",
	"zwlr_output_power_manager_v1",
};

// A client that connected while the primary selection was disabled carries
// this destroy listener.
static void sysc_primary_denied_destroy(struct wl_listener *listener, void *data) {
	wl_list_remove(&listener->link);
	free(listener);
}

static void sysc_filter_client_created(struct wl_listener *listener, void *data) {
	struct sysc_global_filter *filter = wl_container_of(listener, filter, client_created);
	if (!filter->primary_selection_disabled) {
		return;
	}
	struct wl_listener *denied = calloc(1, sizeof(*denied));
	if (denied == NULL) {
		return;
	}
	denied->notify = sysc_primary_denied_destroy;
	wl_client_add_destroy_listener(data, denied);
}

static bool sysc_filter_global(const struct wl_client *client,
		const struct wl_global *global, void *data) {
	struct sysc_global_filter *filter = data;
	const char *name = wl_global_get_interface(global)->name;
	if (strcmp(name, "zwp_primary_selection_device_manager_v1") == 0) {
		return wl_client_get_destroy_listener((struct wl_client *)client,
			sysc_primary_denied_destroy) == NULL;
	}
	if (wlr_security_context_manager_v1_lookup_client(filter->security, client) == NULL) {
		return true;
	}
	for (size_t i = 0; i < sizeof(sysc_restricted_globals) / sizeof(sysc_restricted_globals[0]); i++) {
		if (strcmp(name, sysc_restricted_globals[i]) == 0) {
			return false;
		}
	}
	return true;
}

static struct sysc_global_filter *sysc_global_filter_create(struct wl_display *display,
		bool primary_selection_disabled) {
	struct sysc_global_filter *filter = calloc(1, sizeof(*filter));
	if (filter == NULL) {
		return NULL;
	}
	filter->security = wlr_security_context_manager_v1_create(display);
	if (filter->security == NULL) {
		free(filter);
		return NULL;
	}
	filter->primary_selection_disabled = primary_selection_disabled;
	filter->client_created.notify = sysc_filter_client_created;
	wl_display_add_client_created_listener(display, &filter->client_created);
	wl_display_set_global_filter(display, sysc_filter_global, filter);
	return filter;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// createClientGlobals creates the primary selection and security context
// globals and the filter that decides who sees them.
func (c *Compositor) createClientGlobals(disablePrimary bool) error {
	if C.wlr_primary_selection_v1_device_manager_create(c.display) == nil {
		return errors.New("wlr_primary_selection_v1_device_manager_create failed")
	}
	filter := C.sysc_global_filter_create(c.display, C.bool(disablePrimary))
	if filter == nil {
		return errors.New("wlr_security_context_manager_v1_create failed")
	}
	c.globalFilter = unsafe.Pointer(filter)
	return nil
}

// setPrimarySelectionDisabled applies clipboard.disable-primary to clients
// that connect from now on. A connected client keeps what it was offered.
func (c *Compositor) setPrimarySelectionDisabled(disabled bool) {
	(*C.struct_sysc_global_filter)(c.globalFilter).primary_selection_disabled = C.bool(disabled)
}

// destroyGlobalFilter frees the filter once the display that calls it is gone.
func (c *Compositor) destroyGlobalFilter() {
	C.free(c.globalFilter)
	c.globalFilter = nil
}
