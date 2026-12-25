package testclient

/*
#cgo pkg-config: wayland-client
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <wayland-client.h>

// security-context-v1 and xdg-foreign-unstable-v2, written out by hand like
// the other protocols here.
static const struct wl_interface sysc_test_context, sysc_test_exported, sysc_test_imported;
static const struct wl_interface *sysc_test_context_types[] = {&sysc_test_context, NULL, NULL};
static const struct wl_message sysc_test_context_manager_requests[] = {
 {"destroy", "", NULL}, {"create_listener", "nhh", sysc_test_context_types},
};
static const struct wl_interface sysc_test_context_manager = {
 "wp_security_context_manager_v1", 1, 2, sysc_test_context_manager_requests, 0, NULL,
};
static const struct wl_message sysc_test_context_requests[] = {
 {"destroy", "", NULL}, {"set_sandbox_engine", "s", NULL}, {"set_app_id", "s", NULL},
 {"set_instance_id", "s", NULL}, {"commit", "", NULL},
};
static const struct wl_interface sysc_test_context = {
 "wp_security_context_v1", 1, 5, sysc_test_context_requests, 0, NULL,
};
static const struct wl_interface *sysc_test_export_types[] = {&sysc_test_exported, &wl_surface_interface};
static const struct wl_message sysc_test_exporter_requests[] = {
 {"destroy", "", NULL}, {"export_toplevel", "no", sysc_test_export_types},
};
static const struct wl_interface sysc_test_exporter = {
 "zxdg_exporter_v2", 1, 2, sysc_test_exporter_requests, 0, NULL,
};
static const struct wl_message sysc_test_destroy_request[] = {{"destroy", "", NULL}};
static const struct wl_message sysc_test_exported_events[] = {{"handle", "s", NULL}};
static const struct wl_interface sysc_test_exported = {
 "zxdg_exported_v2", 1, 1, sysc_test_destroy_request, 1, sysc_test_exported_events,
};
static const struct wl_interface *sysc_test_import_types[] = {&sysc_test_imported, NULL};
static const struct wl_message sysc_test_importer_requests[] = {
 {"destroy", "", NULL}, {"import_toplevel", "ns", sysc_test_import_types},
};
static const struct wl_interface sysc_test_importer = {
 "zxdg_importer_v2", 1, 2, sysc_test_importer_requests, 0, NULL,
};
static const struct wl_interface *sysc_test_parent_types[] = {&wl_surface_interface};
static const struct wl_message sysc_test_imported_requests[] = {
 {"destroy", "", NULL}, {"set_parent_of", "o", sysc_test_parent_types},
};
static const struct wl_message sysc_test_imported_events[] = {{"destroyed", "", NULL}};
static const struct wl_interface sysc_test_imported = {
 "zxdg_imported_v2", 1, 2, sysc_test_imported_requests, 1, sysc_test_imported_events,
};

// sysc_test_bind binds the global of one interface on its own registry, or
// returns NULL when the compositor does not offer it to this client.
struct sysc_test_lookup {
 const char *interface;
 uint32_t name;
};
static void sysc_test_lookup_global(void *data, struct wl_registry *registry,
 uint32_t name, const char *interface, uint32_t version) {
 struct sysc_test_lookup *lookup = data;
 if (strcmp(interface, lookup->interface) == 0) lookup->name = name;
}
static void sysc_test_lookup_remove(void *data, struct wl_registry *registry, uint32_t name) {}
static const struct wl_registry_listener sysc_test_lookup_listener = {
 sysc_test_lookup_global, sysc_test_lookup_remove,
};
static struct wl_proxy *sysc_test_bind(struct wl_display *display, const struct wl_interface *interface) {
 struct sysc_test_lookup lookup = {.interface = interface->name};
 struct wl_registry *registry = wl_display_get_registry(display);
 wl_registry_add_listener(registry, &sysc_test_lookup_listener, &lookup);
 struct wl_proxy *proxy = NULL;
 if (wl_display_roundtrip(display) >= 0 && lookup.name != 0)
  proxy = wl_registry_bind(registry, lookup.name, interface, 1);
 wl_registry_destroy(registry);
 return proxy;
}

static struct wl_display *sysc_test_sandbox(const char *socket, int listen_fd, int close_fd) {
 struct wl_display *display = wl_display_connect(socket);
 if (display == NULL) return NULL;
 struct wl_proxy *manager = sysc_test_bind(display, &sysc_test_context_manager);
 if (manager == NULL) goto failed;
 struct wl_proxy *context = wl_proxy_marshal_flags(manager, 1, &sysc_test_context, 1, 0,
  NULL, listen_fd, close_fd);
 wl_proxy_marshal_flags(context, 1, NULL, 1, 0, "org.sysc.test");
 wl_proxy_marshal_flags(context, 4, NULL, 1, 0);
 if (wl_display_roundtrip(display) >= 0) return display;
failed:
 wl_display_disconnect(display);
 return NULL;
}

static void sysc_test_exported_handle(void *data, struct wl_proxy *exported, const char *handle) {
 *(char **)data = strdup(handle);
}
static void (*sysc_test_exported_listener[])(void) = {(void (*)(void))sysc_test_exported_handle};
static void sysc_test_imported_destroyed(void *data, struct wl_proxy *imported) {}
static void (*sysc_test_imported_listener[])(void) = {(void (*)(void))sysc_test_imported_destroyed};

static char *sysc_test_export(struct wl_display *display, struct wl_surface *surface) {
 char *handle = NULL;
 struct wl_proxy *exporter = sysc_test_bind(display, &sysc_test_exporter);
 if (exporter == NULL) return NULL;
 struct wl_proxy *exported = wl_proxy_marshal_flags(exporter, 1, &sysc_test_exported, 1, 0, NULL, surface);
 wl_proxy_add_listener(exported, sysc_test_exported_listener, &handle);
 int result = wl_display_roundtrip(display);
 // The export lasts as long as its object; only the listener's target goes.
 wl_proxy_set_user_data(exported, NULL);
 return result < 0 ? NULL : handle;
}
static int sysc_test_import(struct wl_display *display, struct wl_surface *surface, const char *handle) {
 struct wl_proxy *importer = sysc_test_bind(display, &sysc_test_importer);
 if (importer == NULL) return -1;
 struct wl_proxy *imported = wl_proxy_marshal_flags(importer, 1, &sysc_test_imported, 1, 0, NULL, handle);
 wl_proxy_add_listener(imported, sysc_test_imported_listener, NULL);
 wl_proxy_marshal_flags(imported, 1, NULL, 1, 0, surface);
 return wl_display_roundtrip(display);
}

// An interface with no requests: the primary selection manager is only bound.
static const struct wl_interface sysc_test_primary = {
 "zwp_primary_selection_device_manager_v1", 1, 0, NULL, 0, NULL,
};
static int sysc_test_bind_primary(struct wl_display *display) {
 if (sysc_test_bind(display, &sysc_test_primary) == NULL) return -1;
 return wl_display_roundtrip(display);
}

static int sysc_test_copy(struct wl_display *display, struct wl_seat *seat, uint32_t serial) {
 struct wl_data_device_manager *manager =
  (struct wl_data_device_manager *)sysc_test_bind(display, &wl_data_device_manager_interface);
 if (manager == NULL) return -1;
 struct wl_data_device *device = wl_data_device_manager_get_data_device(manager, seat);
 struct wl_data_source *source = wl_data_device_manager_create_data_source(manager);
 wl_data_source_offer(source, "text/plain");
 wl_data_device_set_selection(device, source, serial);
 return wl_display_roundtrip(display);
}
*/
import "C"

import (
	"errors"
	"net"
	"os"
	"unsafe"
)

// Sandbox is a socket whose clients the compositor puts in a security context.
type Sandbox struct {
	display  *C.struct_wl_display
	listener *net.UnixListener
	closing  *os.File
}

// StartSandbox makes a security context that listens on path.
func StartSandbox(socket, path string) (*Sandbox, error) {
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	s := &Sandbox{listener: listener}
	listen, err := listener.File()
	if err != nil {
		s.Close()
		return nil, err
	}
	defer listen.Close()
	closed, closing, err := os.Pipe()
	if err != nil {
		s.Close()
		return nil, err
	}
	defer closed.Close()
	s.closing = closing
	name := C.CString(socket)
	defer C.free(unsafe.Pointer(name))
	if s.display = C.sysc_test_sandbox(name, C.int(listen.Fd()), C.int(closed.Fd())); s.display == nil {
		s.Close()
		return nil, errors.New("no security context")
	}
	return s, nil
}

// Close ends the context: the compositor stops accepting its clients.
func (s *Sandbox) Close() {
	if s.display != nil {
		C.wl_display_disconnect(s.display)
	}
	if s.closing != nil {
		_ = s.closing.Close()
	}
	_ = s.listener.Close()
}

// ExportToplevel returns the xdg-foreign handle of the client's toplevel.
func (c *ToplevelClient) ExportToplevel() (string, error) {
	handle := C.sysc_test_export(c.state.display, c.state.surface)
	if handle == nil {
		return "", errors.New("xdg-foreign export failed" + c.failure())
	}
	defer C.free(unsafe.Pointer(handle))
	return C.GoString(handle), nil
}

// SetForeignParent makes the toplevel behind handle the parent of this one.
func (c *ToplevelClient) SetForeignParent(handle string) error {
	name := C.CString(handle)
	defer C.free(unsafe.Pointer(name))
	if C.sysc_test_import(c.state.display, c.state.surface, name) < 0 {
		return errors.New("xdg-foreign import failed" + c.failure())
	}
	return nil
}

// BindPrimarySelection binds the primary selection manager.
func (c *ToplevelClient) BindPrimarySelection() error {
	if C.sysc_test_bind_primary(c.state.display) < 0 {
		return errors.New("primary selection manager unavailable" + c.failure())
	}
	return nil
}

// Copy offers text as the clipboard, with the serial of the last key event.
func (c *ToplevelClient) Copy() error {
	if C.sysc_test_copy(c.state.display, c.state.seat, c.state.key_serial) < 0 {
		return errors.New("copy failed" + c.failure())
	}
	return nil
}
