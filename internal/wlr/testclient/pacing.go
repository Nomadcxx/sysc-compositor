package testclient

/*
#cgo pkg-config: wayland-client
#include <stdint.h>
#include <string.h>
#include <wayland-client.h>

// fifo-v1 and commit-timing-v1, written out by hand like the other protocols here.
static const struct wl_message pacing_fifo_requests[] = {
	{"set_barrier", "", NULL}, {"wait_barrier", "", NULL}, {"destroy", "", NULL}};
static const struct wl_interface pacing_fifo_interface = {"wp_fifo_v1", 1, 3, pacing_fifo_requests, 0, NULL};
static const struct wl_interface *pacing_timer_types[] = {NULL, NULL, NULL};
static const struct wl_message pacing_timer_requests[] = {{"set_timestamp", "uuu", pacing_timer_types}, {"destroy", "", NULL}};
static const struct wl_interface pacing_timer_interface = {"wp_commit_timer_v1", 1, 2, pacing_timer_requests, 0, NULL};
static const struct wl_interface *pacing_fifo_types[] = {&pacing_fifo_interface, &wl_surface_interface};
static const struct wl_message pacing_fifo_manager_requests[] = {{"destroy", "", NULL}, {"get_fifo", "no", pacing_fifo_types}};
static const struct wl_interface pacing_fifo_manager_interface = {
	"wp_fifo_manager_v1", 1, 2, pacing_fifo_manager_requests, 0, NULL};
static const struct wl_interface *pacing_timing_types[] = {&pacing_timer_interface, &wl_surface_interface};
static const struct wl_message pacing_timing_manager_requests[] = {{"destroy", "", NULL}, {"get_timer", "no", pacing_timing_types}};
static const struct wl_interface pacing_timing_manager_interface = {
	"wp_commit_timing_manager_v1", 1, 2, pacing_timing_manager_requests, 0, NULL};

struct pacing {
	struct wl_compositor *compositor;
	struct wl_proxy *fifo_manager, *timing_manager;
};

static void pacing_global(void *data, struct wl_registry *registry, uint32_t name,
		const char *interface, uint32_t version) {
	struct pacing *p = data;
	if (strcmp(interface, pacing_fifo_manager_interface.name) == 0) {
		p->fifo_manager = wl_registry_bind(registry, name, &pacing_fifo_manager_interface, 1);
	} else if (strcmp(interface, pacing_timing_manager_interface.name) == 0) {
		p->timing_manager = wl_registry_bind(registry, name, &pacing_timing_manager_interface, 1);
	} else if (strcmp(interface, "wl_compositor") == 0) {
		p->compositor = wl_registry_bind(registry, name, &wl_compositor_interface, 1);
	}
}
static void pacing_global_remove(void *data, struct wl_registry *registry, uint32_t name) {}
static const struct wl_registry_listener pacing_registry = {pacing_global, pacing_global_remove};

static int pacing_bind(struct wl_display *display, struct pacing *p) {
	struct wl_registry *registry = wl_display_get_registry(display);
	wl_registry_add_listener(registry, &pacing_registry, p);
	int result = wl_display_roundtrip(display);
	wl_registry_destroy(registry);
	return result >= 0 && p->fifo_manager != NULL && p->timing_manager != NULL;
}
static struct wl_proxy *pacing_fifo(struct pacing *p, struct wl_surface *surface) {
	return wl_proxy_marshal_flags(p->fifo_manager, 1, &pacing_fifo_interface, 1, 0, NULL, surface);
}
static struct wl_proxy *pacing_timer(struct pacing *p, struct wl_surface *surface) {
	return wl_proxy_marshal_flags(p->timing_manager, 1, &pacing_timer_interface, 1, 0, NULL, surface);
}
static void pacing_barrier(struct wl_proxy *fifo, int wait) {
	wl_proxy_marshal_flags(fifo, wait ? 1 : 0, NULL, 1, 0);
}
static void pacing_timestamp(struct wl_proxy *timer, uint64_t sec, uint32_t nsec) {
	wl_proxy_marshal_flags(timer, 0, NULL, 1, 0, (uint32_t)(sec >> 32), (uint32_t)sec, nsec);
}
static void pacing_destroy(struct wl_proxy *proxy, int opcode) {
	wl_proxy_marshal_flags(proxy, opcode, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
}
static void pacing_draw(struct wl_surface *surface, struct wl_buffer *buffer) {
	wl_surface_attach(surface, buffer, 0, 0);
	wl_surface_damage(surface, 0, 0, INT32_MAX, INT32_MAX);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"time"
)

// Pacing queues frames on a toplevel's surface with fifo-v1 and
// commit-timing-v1.
type Pacing struct {
	client      *ToplevelClient
	state       C.struct_pacing
	fifo, timer *C.struct_wl_proxy
}

// Frame is what one commit asks for. At is a CLOCK_MONOTONIC time.
type Frame struct {
	Set, Wait, Draw bool
	At              time.Duration
}

func (c *ToplevelClient) StartPacing() (*Pacing, error) {
	p := &Pacing{client: c}
	if C.pacing_bind(c.state.display, &p.state) == 0 {
		return nil, fmt.Errorf("fifo-v1 and commit-timing-v1 are not there: %s", c.failure())
	}
	p.fifo, p.timer = C.pacing_fifo(&p.state, c.state.surface), C.pacing_timer(&p.state, c.state.surface)
	return p, p.Sync()
}

// Queue commits frames without waiting for the compositor.
func (p *Pacing) Queue(frames ...Frame) error {
	for _, frame := range frames {
		if frame.Set {
			C.pacing_barrier(p.fifo, 0)
		}
		if frame.Wait {
			C.pacing_barrier(p.fifo, 1)
		}
		if frame.At != 0 {
			C.pacing_timestamp(p.timer, C.uint64_t(frame.At/time.Second), C.uint32_t(frame.At%time.Second))
		}
		if frame.Draw {
			C.pacing_draw(p.client.state.surface, p.client.state.buffer)
		}
		C.wl_surface_commit(p.client.state.surface)
	}
	if C.wl_display_flush(p.client.state.display) < 0 {
		return errors.New(p.client.failure())
	}
	return nil
}

// Sync reports the protocol error the compositor answered with, if any.
func (p *Pacing) Sync() error {
	if C.wl_display_roundtrip(p.client.state.display) < 0 {
		return errors.New(p.client.failure())
	}
	return nil
}

// Drop destroys the two objects and leaves the surface.
func (p *Pacing) Drop() error {
	C.pacing_destroy(p.fifo, 2)
	C.pacing_destroy(p.timer, 1)
	return p.Sync()
}

// Again asks for a second fifo or timer for the same surface.
func (p *Pacing) Again(timer bool) error {
	if timer {
		C.pacing_timer(&p.state, p.client.state.surface)
	} else {
		C.pacing_fifo(&p.state, p.client.state.surface)
	}
	return p.Sync()
}

// Timestamps sets each on the same commit.
func (p *Pacing) Timestamps(nsec ...uint32) error {
	for _, n := range nsec {
		C.pacing_timestamp(p.timer, 1, C.uint32_t(n))
	}
	return p.Sync()
}

// Orphan uses a fifo or a timer after its surface has gone.
func (p *Pacing) Orphan(timer bool) error {
	surface := C.wl_compositor_create_surface(p.state.compositor)
	fifo, clock := C.pacing_fifo(&p.state, surface), C.pacing_timer(&p.state, surface)
	C.wl_surface_destroy(surface)
	if timer {
		C.pacing_timestamp(clock, 1, 0)
	} else {
		C.pacing_barrier(fifo, 1)
	}
	return p.Sync()
}
