package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server pixman-1
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <stdint.h>
#include <wayland-server-core.h>
#include <wlr/types/wlr_compositor.h>
#include <wlr/types/wlr_cursor.h>
#include <wlr/types/wlr_pointer_constraints_v1.h>
#include <wlr/types/wlr_seat.h>
#include <wlr/types/wlr_subcompositor.h>

struct wl_global *sysc_warp_global_create(struct wl_display *, uintptr_t);

// The request is for this seat's pointer, from the client that has it, with a
// serial that client was given.
static bool sysc_warp_allowed(struct wlr_seat *seat, struct wl_resource *pointer, uint32_t serial) {
	struct wlr_seat_client *client = wlr_seat_client_from_pointer_resource(pointer);
	return client != NULL && client->seat == seat && client == seat->pointer_state.focused_client &&
		wlr_seat_client_validate_event_serial(client, serial);
}

// Where surface starts in the root of its subsurface tree, which is returned.
static struct wlr_surface *sysc_warp_root(struct wlr_surface *surface, double *x, double *y) {
	*x = *y = 0;
	struct wlr_subsurface *sub;
	while ((sub = wlr_subsurface_try_from_wlr_surface(surface)) != NULL && sub->parent != NULL) {
		*x += sub->current.x;
		*y += sub->current.y;
		surface = sub->parent;
	}
	return surface;
}

static bool sysc_warp_same_client(struct wlr_surface *a, struct wlr_surface *b) {
	return wl_resource_get_client(a->resource) == wl_resource_get_client(b->resource);
}
*/
import "C"

import (
	"errors"
	"runtime/cgo"
)

// pointer-warp-v1: a client may move the pointer within the surfaces of the
// window that has it, for example when a game or a slider lets go of it.

func (c *Compositor) createClientWarp() error {
	handle := cgo.NewHandle(c)
	if C.sysc_warp_global_create(c.display, C.uintptr_t(handle)) == nil {
		handle.Delete()
		return errors.New("wp_pointer_warp_v1 global create failed")
	}
	c.clientWarpHandle = handle
	return nil
}

func (c *Compositor) destroyClientWarp() {
	if c.clientWarpHandle != 0 {
		c.clientWarpHandle.Delete()
		c.clientWarpHandle = 0
	}
}

//export sysc_client_warp
func sysc_client_warp(handle C.uintptr_t, surface, pointer *C.struct_wl_resource, x, y C.double, serial C.uint32_t) {
	c := cgo.Handle(handle).Value().(*Compositor)
	if bool(C.sysc_warp_allowed(c.seat, pointer, serial)) {
		c.warpForClient(C.wlr_surface_from_resource(surface), x, y)
	}
}

// warpForClient moves the pointer to x, y on surface where Niri would: within
// the surface tree that has the pointer, on the same output, inside a
// confinement and, unless a button holds the focus, not onto another client.
func (c *Compositor) warpForClient(surface *C.struct_wlr_surface, x, y C.double) {
	focused := c.seat.pointer_state.focused_surface
	if focused == nil || c.tabletInRange || c.pointerGrab != nil || c.overviewShown() ||
		x < 0 || y < 0 || x >= C.double(surface.current.width) || y >= C.double(surface.current.height) {
		return
	}
	var focusedX, focusedY, surfaceX, surfaceY C.double
	if C.sysc_warp_root(focused, &focusedX, &focusedY) != C.sysc_warp_root(surface, &surfaceX, &surfaceY) {
		return
	}
	held := len(c.pressedPointerButtons) > 0
	if !held {
		// The window may have moved under a still pointer.
		under, sx, sy := c.surfaceAt(float64(c.cursor.x), float64(c.cursor.y))
		if under != focused {
			return
		}
		c.focusOriginX, c.focusOriginY = c.cursor.x-sx, c.cursor.y-sy
	}
	targetX := c.focusOriginX - focusedX + surfaceX + x
	targetY := c.focusOriginY - focusedY + surfaceY + y
	under, _, _ := c.surfaceAt(float64(targetX), float64(targetY))
	if constraint := c.activeConstraint; constraint != nil && (under != focused ||
		!c.constraintAllows(constraint, float64(targetX-c.focusOriginX), float64(targetY-c.focusOriginY))) {
		return
	}
	if c.outputNameAt(float64(targetX), float64(targetY)) != c.outputNameAt(float64(c.cursor.x), float64(c.cursor.y)) ||
		!held && (under == nil || !bool(C.sysc_warp_same_client(under, focused))) {
		return
	}
	C.wlr_cursor_warp_closest(c.cursor, nil, targetX, targetY)
	c.damageCapturePointers()
	c.processCursorMotion(nowMsec())
	C.wlr_seat_pointer_notify_frame(c.seat)
	c.updatePointerConstraint()
}
