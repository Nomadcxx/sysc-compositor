package testclient

/*
#cgo pkg-config: wayland-client
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <wayland-client.h>

// content-type-v1, xdg-dialog-v1 and xdg-toplevel-tag-v1, written out by hand
// like the other protocols here. The toplevel argument is a proxy of the test
// client's own xdg_toplevel interface, so its type stays open.
static const struct wl_message traits_type_req[] = {{"destroy", "", NULL}, {"set_content_type", "u", NULL}};
static const struct wl_interface traits_type = {"wp_content_type_v1", 1, 2, traits_type_req, 0, NULL};
static const struct wl_interface *traits_type_new[] = {&traits_type, &wl_surface_interface};
static const struct wl_message traits_types_req[] = {{"destroy", "", NULL},
	{"get_surface_content_type", "no", traits_type_new}};
static const struct wl_interface traits_types = {"wp_content_type_manager_v1", 1, 2, traits_types_req, 0, NULL};
static const struct wl_message traits_dialog_req[] = {{"destroy", "", NULL}, {"set_modal", "", NULL},
	{"unset_modal", "", NULL}};
static const struct wl_interface traits_dialog = {"xdg_dialog_v1", 1, 3, traits_dialog_req, 0, NULL};
static const struct wl_interface *traits_dialog_new[] = {&traits_dialog, NULL};
static const struct wl_message traits_dialogs_req[] = {{"destroy", "", NULL},
	{"get_xdg_dialog", "no", traits_dialog_new}};
static const struct wl_interface traits_dialogs = {"xdg_wm_dialog_v1", 1, 2, traits_dialogs_req, 0, NULL};
static const struct wl_interface *traits_tag_types[] = {NULL, NULL};
static const struct wl_message traits_tags_req[] = {{"destroy", "", NULL},
	{"set_toplevel_tag", "os", traits_tag_types}, {"set_toplevel_description", "os", traits_tag_types}};
static const struct wl_interface traits_tags = {"xdg_toplevel_tag_manager_v1", 1, 3, traits_tags_req, 0, NULL};

struct traits_lookup { const struct wl_interface *interface; struct wl_proxy *proxy; };
static void traits_global(void *data, struct wl_registry *registry, uint32_t name,
		const char *interface, uint32_t version) {
	struct traits_lookup *lookup = data;
	if (strcmp(interface, lookup->interface->name) == 0)
		lookup->proxy = wl_registry_bind(registry, name, lookup->interface, 1);
}
static void traits_global_remove(void *data, struct wl_registry *registry, uint32_t name) {}
static const struct wl_registry_listener traits_registry = {traits_global, traits_global_remove};
static struct wl_proxy *traits_bind(struct wl_display *display, const struct wl_interface *interface) {
	struct traits_lookup lookup = {.interface = interface};
	struct wl_registry *registry = wl_display_get_registry(display);
	wl_registry_add_listener(registry, &traits_registry, &lookup);
	wl_display_roundtrip(display);
	wl_registry_destroy(registry);
	return lookup.proxy;
}

static struct wl_proxy *traits_get_type(struct wl_display *display, struct wl_surface *surface) {
	struct wl_proxy *manager = traits_bind(display, &traits_types);
	return manager == NULL ? NULL : wl_proxy_marshal_flags(manager, 1, &traits_type, 1, 0, NULL, surface);
}
static struct wl_proxy *traits_get_dialog(struct wl_display *display, struct wl_proxy *toplevel) {
	struct wl_proxy *manager = traits_bind(display, &traits_dialogs);
	return manager == NULL ? NULL : wl_proxy_marshal_flags(manager, 1, &traits_dialog, 1, 0, NULL, toplevel);
}
static int traits_set_tag(struct wl_display *display, struct wl_proxy *toplevel, const char *tag) {
	struct wl_proxy *manager = traits_bind(display, &traits_tags);
	if (manager == NULL) return -1;
	wl_proxy_marshal_flags(manager, 1, NULL, 1, 0, toplevel, tag);
	return wl_display_roundtrip(display);
}
static void traits_set_type(struct wl_proxy *type, uint32_t value) {
	wl_proxy_marshal_flags(type, 1, NULL, 1, 0, value);
}
static void traits_modal(struct wl_proxy *dialog, int modal) {
	wl_proxy_marshal_flags(dialog, modal ? 1 : 2, NULL, 1, 0);
}
static void traits_destroy(struct wl_proxy *proxy) {
	wl_proxy_marshal_flags(proxy, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// ContentType is the content type object of the client's toplevel surface.
type ContentType struct {
	client *ToplevelClient
	proxy  *C.struct_wl_proxy
}

// ContentType makes the surface's content type object.
func (c *ToplevelClient) ContentType() (*ContentType, error) {
	proxy := C.traits_get_type(c.state.display, c.state.surface)
	if proxy == nil {
		return nil, errors.New("no content type manager")
	}
	return &ContentType{client: c, proxy: proxy}, nil
}

// Set commits a content type: 0 none, 1 photo, 2 video, 3 game.
func (t *ContentType) Set(value uint32) error {
	C.traits_set_type(t.proxy, C.uint32_t(value))
	return t.client.CommitBuffer()
}

// Dialog is the xdg-dialog object of the client's toplevel.
type Dialog struct {
	client *ToplevelClient
	proxy  *C.struct_wl_proxy
}

// Dialog makes the toplevel's dialog object.
func (c *ToplevelClient) Dialog() (*Dialog, error) {
	proxy := C.traits_get_dialog(c.state.display, c.state.toplevel)
	if proxy == nil {
		return nil, errors.New("no xdg-dialog manager")
	}
	return &Dialog{client: c, proxy: proxy}, nil
}

// SetModal sets or takes back the modal hint.
func (d *Dialog) SetModal(modal bool) error {
	value := C.int(0)
	if modal {
		value = 1
	}
	C.traits_modal(d.proxy, value)
	return d.client.CommitBuffer()
}

// Destroy ends the dialog object, and its hint with it.
func (d *Dialog) Destroy() error {
	C.traits_destroy(d.proxy)
	return d.client.CommitBuffer()
}

// SetTag names the toplevel through xdg-toplevel-tag.
func (c *ToplevelClient) SetTag(tag string) error {
	value := C.CString(tag)
	defer C.free(unsafe.Pointer(value))
	if C.traits_set_tag(c.state.display, c.state.toplevel, value) < 0 {
		return errors.New("set toplevel tag failed" + c.failure())
	}
	return nil
}
