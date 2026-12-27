package testclient

/*
#cgo pkg-config: wayland-client
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <wayland-client.h>

// color-management-v1 at version 1, written out by hand like the other
// protocols here: enough to describe a surface and to hear what it should be.
static const struct wl_interface sysc_color_surface, sysc_color_feedback, sysc_color_creator,
 sysc_color_description, sysc_color_info;
static const struct wl_interface *sysc_color_types[] = {
 &sysc_color_surface, &wl_surface_interface,
 &sysc_color_feedback, &wl_surface_interface,
 &sysc_color_creator, &sysc_color_description, NULL, &sysc_color_info,
 NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL,
};
static const struct wl_message sysc_color_manager_requests[] = {
 {"destroy", "", NULL}, {"get_output", "no", NULL},
 {"get_surface", "no", sysc_color_types}, {"get_surface_feedback", "no", sysc_color_types + 2},
 {"create_icc_creator", "n", NULL}, {"create_parametric_creator", "n", sysc_color_types + 4},
 {"create_windows_scrgb", "n", NULL},
};
static const struct wl_message sysc_color_manager_events[] = {
 {"supported_intent", "u", sysc_color_types + 8}, {"supported_feature", "u", sysc_color_types + 8},
 {"supported_tf_named", "u", sysc_color_types + 8}, {"supported_primaries_named", "u", sysc_color_types + 8},
 {"done", "", NULL},
};
static const struct wl_interface sysc_color_manager = {
 "wp_color_manager_v1", 1, 7, sysc_color_manager_requests, 5, sysc_color_manager_events,
};
static const struct wl_message sysc_color_surface_requests[] = {
 {"destroy", "", NULL}, {"set_image_description", "ou", sysc_color_types + 5},
 {"unset_image_description", "", NULL},
};
static const struct wl_interface sysc_color_surface = {
 "wp_color_management_surface_v1", 1, 3, sysc_color_surface_requests, 0, NULL,
};
static const struct wl_message sysc_color_feedback_requests[] = {
 {"destroy", "", NULL}, {"get_preferred", "n", sysc_color_types + 5},
 {"get_preferred_parametric", "n", sysc_color_types + 5},
};
static const struct wl_message sysc_color_feedback_events[] = {{"preferred_changed", "u", sysc_color_types + 8}};
static const struct wl_interface sysc_color_feedback = {
 "wp_color_management_surface_feedback_v1", 1, 3, sysc_color_feedback_requests, 1, sysc_color_feedback_events,
};
static const struct wl_message sysc_color_creator_requests[] = {
 {"create", "n", sysc_color_types + 5}, {"set_tf_named", "u", sysc_color_types + 8},
 {"set_tf_power", "u", sysc_color_types + 8}, {"set_primaries_named", "u", sysc_color_types + 8},
};
static const struct wl_interface sysc_color_creator = {
 "wp_image_description_creator_params_v1", 1, 4, sysc_color_creator_requests, 0, NULL,
};
static const struct wl_message sysc_color_description_requests[] = {
 {"destroy", "", NULL}, {"get_information", "n", sysc_color_types + 7},
};
static const struct wl_message sysc_color_description_events[] = {
 {"failed", "us", sysc_color_types + 8}, {"ready", "u", sysc_color_types + 8},
};
static const struct wl_interface sysc_color_description = {
 "wp_image_description_v1", 1, 2, sysc_color_description_requests, 2, sysc_color_description_events,
};
static const struct wl_message sysc_color_info_events[] = {
 {"done", "", NULL}, {"icc_file", "hu", sysc_color_types + 8}, {"primaries", "iiiiiiii", sysc_color_types + 8},
 {"primaries_named", "u", sysc_color_types + 8}, {"tf_power", "u", sysc_color_types + 8},
 {"tf_named", "u", sysc_color_types + 8}, {"luminances", "uuu", sysc_color_types + 8},
 {"target_primaries", "iiiiiiii", sysc_color_types + 8}, {"target_luminance", "uu", sysc_color_types + 8},
 {"target_max_cll", "u", sysc_color_types + 8}, {"target_max_fall", "u", sysc_color_types + 8},
};
static const struct wl_interface sysc_color_info = {
 "wp_image_description_info_v1", 1, 0, NULL, 11, sysc_color_info_events,
};

struct sysc_color_client {
 struct wl_proxy *manager, *surface, *feedback;
 uint32_t changes, tf, primaries;
};
static int sysc_color_ignore(const void *data, void *proxy, uint32_t opcode,
 const struct wl_message *message, union wl_argument *args) { return 0; }
static int sysc_color_changed(const void *data, void *proxy, uint32_t opcode,
 const struct wl_message *message, union wl_argument *args) {
 ((struct sysc_color_client *)wl_proxy_get_user_data(proxy))->changes++;
 return 0;
}
static int sysc_color_told(const void *data, void *proxy, uint32_t opcode,
 const struct wl_message *message, union wl_argument *args) {
 struct sysc_color_client *c = wl_proxy_get_user_data(proxy);
 if (strcmp(message->name, "tf_named") == 0) c->tf = args[0].u;
 if (strcmp(message->name, "primaries_named") == 0) c->primaries = args[0].u;
 return 0;
}

struct sysc_color_search { uint32_t name; };
static void sysc_color_global(void *data, struct wl_registry *registry, uint32_t name,
 const char *interface, uint32_t version) {
 if (strcmp(interface, sysc_color_manager.name) == 0) ((struct sysc_color_search *)data)->name = name;
}
static void sysc_color_gone(void *data, struct wl_registry *registry, uint32_t name) {}
static const struct wl_registry_listener sysc_color_registry = {sysc_color_global, sysc_color_gone};

// Returns 0 when bound, 1 when the compositor does not offer the global.
static int sysc_color_bind(struct sysc_color_client *c, struct wl_display *display, struct wl_surface *surface) {
 struct sysc_color_search search = {0};
 struct wl_registry *registry = wl_display_get_registry(display);
 wl_registry_add_listener(registry, &sysc_color_registry, &search);
 if (wl_display_roundtrip(display) < 0) return -1;
 if (search.name == 0) return 1;
 c->manager = wl_registry_bind(registry, search.name, &sysc_color_manager, 1);
 wl_proxy_add_dispatcher(c->manager, sysc_color_ignore, NULL, c);
 c->surface = wl_proxy_marshal_flags(c->manager, 2, &sysc_color_surface, 1, 0, NULL, surface);
 c->feedback = wl_proxy_marshal_flags(c->manager, 3, &sysc_color_feedback, 1, 0, NULL, surface);
 wl_proxy_add_dispatcher(c->feedback, sysc_color_changed, NULL, c);
 return wl_display_roundtrip(display) < 0 ? -1 : 0;
}
// Describes the surface as PQ and BT.2020, or takes the description away.
static int sysc_color_describe(struct sysc_color_client *c, struct wl_display *display,
 struct wl_surface *surface, int hdr) {
 if (hdr) {
  struct wl_proxy *creator = wl_proxy_marshal_flags(c->manager, 5, &sysc_color_creator, 1, 0, NULL);
  wl_proxy_marshal_flags(creator, 1, NULL, 1, 0, 11);
  wl_proxy_marshal_flags(creator, 3, NULL, 1, 0, 6);
  struct wl_proxy *description = wl_proxy_marshal_flags(creator, 0, &sysc_color_description, 1,
   WL_MARSHAL_FLAG_DESTROY, NULL);
  wl_proxy_add_dispatcher(description, sysc_color_ignore, NULL, c);
  if (wl_display_roundtrip(display) < 0) return -1;
  wl_proxy_marshal_flags(c->surface, 1, NULL, 1, 0, description, 0);
  wl_proxy_marshal_flags(description, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
 } else {
  wl_proxy_marshal_flags(c->surface, 2, NULL, 1, 0);
 }
 wl_surface_commit(surface);
 return wl_display_roundtrip(display);
}
static int sysc_color_preferred(struct sysc_color_client *c, struct wl_display *display) {
 struct wl_proxy *description = wl_proxy_marshal_flags(c->feedback, 1, &sysc_color_description, 1, 0, NULL);
 wl_proxy_add_dispatcher(description, sysc_color_ignore, NULL, c);
 if (wl_display_roundtrip(display) < 0) return -1;
 struct wl_proxy *info = wl_proxy_marshal_flags(description, 1, &sysc_color_info, 1, 0, NULL);
 wl_proxy_add_dispatcher(info, sysc_color_told, NULL, c);
 int result = wl_display_roundtrip(display);
 wl_proxy_destroy(info); // the compositor's side went with its last event
 wl_proxy_marshal_flags(description, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
 return result;
}
static void sysc_color_drop(struct wl_proxy *proxy) {
 wl_proxy_marshal_flags(proxy, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// ErrNoColorManagement is what BindColor returns where the global is missing.
var ErrNoColorManagement = errors.New("the compositor offers no color management")

// Color is the color management of a client's toplevel surface. Close it
// before the client.
type Color struct {
	client *ToplevelClient
	state  *C.struct_sysc_color_client
}

// PreferredColor is what the compositor wants the surface drawn in, by the
// protocol's numbers: 2 and 1 for gamma 2.2 and sRGB, 11 and 6 for PQ and
// BT.2020. Changes counts how often it said that this had changed.
type PreferredColor struct{ TransferFunction, Primaries, Changes int }

// BindColor binds the color manager for the toplevel surface.
func (c *ToplevelClient) BindColor() (*Color, error) {
	color := &Color{client: c, state: (*C.struct_sysc_color_client)(C.calloc(1, C.sizeof_struct_sysc_color_client))}
	switch C.sysc_color_bind(color.state, c.state.display, c.state.surface) {
	case 0:
		return color, nil
	case 1:
		color.Close()
		return nil, ErrNoColorManagement
	}
	color.Close()
	return nil, errors.New("color management failed" + c.failure())
}

// Describe says that the surface holds PQ and BT.2020, or takes that back,
// and commits it.
func (c *Color) Describe(hdr bool) error {
	var on C.int
	if hdr {
		on = 1
	}
	if C.sysc_color_describe(c.state, c.client.state.display, c.client.state.surface, on) < 0 {
		return errors.New("image description failed" + c.client.failure())
	}
	return nil
}

// Preferred asks what the surface should be drawn in.
func (c *Color) Preferred() (PreferredColor, error) {
	if C.sysc_color_preferred(c.state, c.client.state.display) < 0 {
		return PreferredColor{}, errors.New("preferred image description failed" + c.client.failure())
	}
	return PreferredColor{int(c.state.tf), int(c.state.primaries), int(c.state.changes)}, nil
}

// Close frees the client's side.
func (c *Color) Close() {
	for _, proxy := range []*C.struct_wl_proxy{c.state.surface, c.state.feedback, c.state.manager} {
		if proxy != nil {
			C.sysc_color_drop(proxy)
		}
	}
	C.free(unsafe.Pointer(c.state))
}
