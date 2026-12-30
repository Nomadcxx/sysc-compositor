package testclient

/*
#cgo pkg-config: wayland-client
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <wayland-client.h>

// drm-lease-v1, written out by hand like the other protocols here.
static const struct wl_interface lease_connector_interface, lease_request_interface, lease_interface;
static const struct wl_interface *lease_none[] = {NULL};
static const struct wl_interface *lease_connector_types[] = {&lease_connector_interface};
static const struct wl_interface *lease_request_types[] = {&lease_request_interface};
static const struct wl_interface *lease_types[] = {&lease_interface};
static const struct wl_message lease_device_requests[] = {
	{"create_lease_request", "n", lease_request_types}, {"release", "", NULL}};
static const struct wl_message lease_device_events[] = {{"drm_fd", "h", lease_none},
	{"connector", "n", lease_connector_types}, {"done", "", NULL}, {"released", "", NULL}};
static const struct wl_interface lease_device_interface = {
	"wp_drm_lease_device_v1", 1, 2, lease_device_requests, 4, lease_device_events};
static const struct wl_message lease_destroy[] = {{"destroy", "", NULL}};
static const struct wl_message lease_connector_events[] = {{"name", "s", lease_none}, {"description", "s", lease_none},
	{"connector_id", "u", lease_none}, {"done", "", NULL}, {"withdrawn", "", NULL}};
static const struct wl_interface lease_connector_interface = {
	"wp_drm_lease_connector_v1", 1, 1, lease_destroy, 5, lease_connector_events};
static const struct wl_message lease_request_requests[] = {
	{"request_connector", "o", lease_connector_types}, {"submit", "n", lease_types}};
static const struct wl_interface lease_request_interface = {
	"wp_drm_lease_request_v1", 1, 2, lease_request_requests, 0, NULL};
static const struct wl_message lease_events[] = {{"lease_fd", "h", lease_none}, {"finished", "", NULL}};
static const struct wl_interface lease_interface = {"wp_drm_lease_v1", 1, 1, lease_destroy, 2, lease_events};

struct lease_client {
	struct wl_display *display;
	struct wl_proxy *device, *connector, *lease;
	char name[64];
	int connectors, withdrawn, finished, fd;
};

static int lease_connector_event(const void *impl, void *target, uint32_t opcode,
		const struct wl_message *message, union wl_argument *args) {
	struct lease_client *c = wl_proxy_get_user_data(target);
	if (opcode == 0) {
		strncpy(c->name, args[0].s, sizeof(c->name) - 1);
	} else if (opcode == 4) {
		c->withdrawn++;
	}
	return 0;
}
static int lease_device_event(const void *impl, void *target, uint32_t opcode,
		const struct wl_message *message, union wl_argument *args) {
	struct lease_client *c = wl_proxy_get_user_data(target);
	if (opcode == 0) {
		close(args[0].h);
	} else if (opcode == 1) {
		c->connectors++;
		c->connector = (struct wl_proxy *)args[0].o;
		wl_proxy_add_dispatcher(c->connector, lease_connector_event, NULL, c);
	}
	return 0;
}
static int lease_event(const void *impl, void *target, uint32_t opcode,
		const struct wl_message *message, union wl_argument *args) {
	struct lease_client *c = wl_proxy_get_user_data(target);
	if (opcode == 0) {
		c->fd = args[0].h;
	} else {
		c->finished++;
	}
	return 0;
}

static void lease_global(void *data, struct wl_registry *registry, uint32_t name,
		const char *interface, uint32_t version) {
	struct lease_client *c = data;
	if (strcmp(interface, lease_device_interface.name) == 0 && c->device == NULL) {
		c->device = wl_registry_bind(registry, name, &lease_device_interface, 1);
		wl_proxy_add_dispatcher(c->device, lease_device_event, NULL, c);
	}
}
static void lease_global_remove(void *data, struct wl_registry *registry, uint32_t name) {}
static const struct wl_registry_listener lease_registry = {lease_global, lease_global_remove};

static struct lease_client *lease_connect(const char *socket) {
	struct lease_client *c = calloc(1, sizeof(*c));
	c->fd = -1;
	c->display = wl_display_connect(socket);
	if (c->display == NULL) {
		return c;
	}
	struct wl_registry *registry = wl_display_get_registry(c->display);
	wl_registry_add_listener(registry, &lease_registry, c);
	wl_display_roundtrip(c->display);
	wl_display_roundtrip(c->display);
	return c;
}
static void lease_take(struct lease_client *c) {
	struct wl_proxy *request = wl_proxy_marshal_flags(c->device, 0, &lease_request_interface, 1, 0, NULL);
	wl_proxy_marshal_flags(request, 0, NULL, 1, 0, c->connector);
	c->lease = wl_proxy_marshal_flags(request, 1, &lease_interface, 1, WL_MARSHAL_FLAG_DESTROY, NULL);
	wl_proxy_add_dispatcher(c->lease, lease_event, NULL, c);
}
static void lease_give_back(struct lease_client *c) {
	if (c->fd >= 0) {
		close(c->fd);
		c->fd = -1;
	}
	wl_proxy_marshal_flags(c->lease, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
}
static void lease_close(struct lease_client *c) {
	if (c->fd >= 0) {
		close(c->fd);
	}
	if (c->display != NULL) {
		wl_display_disconnect(c->display);
	}
	free(c);
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// Lease is a client of drm-lease-v1, as a VR runtime is.
type Lease struct{ state *C.struct_lease_client }

// StartLease connects and waits for the monitors on offer.
func StartLease(socket string) (*Lease, error) {
	name := C.CString(socket)
	defer C.free(unsafe.Pointer(name))
	c := &Lease{state: C.lease_connect(name)}
	if c.state.display == nil {
		c.Close()
		return nil, errors.New("connect failed")
	}
	if c.state.device == nil {
		c.Close()
		return nil, errors.New("no wp_drm_lease_device_v1")
	}
	return c, nil
}

// Offered is how many monitors were ever offered, and the name of the last.
func (c *Lease) Offered() (int, string) {
	return int(c.state.connectors), C.GoString(&c.state.name[0])
}

// Withdrawn is how many offers were taken back.
func (c *Lease) Withdrawn() int { return int(c.state.withdrawn) }

// Take asks for the last monitor offered and reports whether it got it.
func (c *Lease) Take() (bool, error) {
	C.lease_take(c.state)
	err := c.Sync()
	return c.state.fd >= 0 && c.state.finished == 0, err
}

// GiveBack ends the lease.
func (c *Lease) GiveBack() error {
	C.lease_give_back(c.state)
	return c.Sync()
}

// Sync handles what the compositor has sent.
func (c *Lease) Sync() error {
	if C.wl_display_roundtrip(c.state.display) < 0 {
		return errors.New("the connection broke")
	}
	return nil
}

func (c *Lease) Close() { C.lease_close(c.state) }
