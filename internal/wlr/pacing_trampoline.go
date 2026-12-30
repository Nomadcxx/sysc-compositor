package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <stdint.h>
#include <wayland-server-core.h>
#include <wayland-server-protocol.h>

// fifo-v1 and commit-timing-v1 (wayland-protocols, staging). Each has a manager
// that gives out one object per surface.
enum { SYSC_PACING_FIFO, SYSC_PACING_TIMER };

static const struct wl_message sysc_fifo_requests[] = {
	{ "set_barrier", "", NULL }, { "wait_barrier", "", NULL }, { "destroy", "", NULL },
};
static const struct wl_interface sysc_fifo_interface = {
	"wp_fifo_v1", 1, 3, sysc_fifo_requests, 0, NULL,
};
static const struct wl_interface *sysc_timer_types[] = { NULL, NULL, NULL };
static const struct wl_message sysc_timer_requests[] = {
	{ "set_timestamp", "uuu", sysc_timer_types }, { "destroy", "", NULL },
};
static const struct wl_interface sysc_timer_interface = {
	"wp_commit_timer_v1", 1, 2, sysc_timer_requests, 0, NULL,
};
static const struct wl_interface *sysc_fifo_manager_types[] = { &sysc_fifo_interface, &wl_surface_interface };
static const struct wl_message sysc_fifo_manager_requests[] = {
	{ "destroy", "", NULL }, { "get_fifo", "no", sysc_fifo_manager_types },
};
static const struct wl_interface sysc_fifo_manager_interface = {
	"wp_fifo_manager_v1", 1, 2, sysc_fifo_manager_requests, 0, NULL,
};
static const struct wl_interface *sysc_timer_manager_types[] = { &sysc_timer_interface, &wl_surface_interface };
static const struct wl_message sysc_timer_manager_requests[] = {
	{ "destroy", "", NULL }, { "get_timer", "no", sysc_timer_manager_types },
};
static const struct wl_interface sysc_timer_manager_interface = {
	"wp_commit_timing_manager_v1", 1, 2, sysc_timer_manager_requests, 0, NULL,
};

// A handle for the object, or 0 when the surface has one already.
extern uintptr_t sysc_pacing_new(uintptr_t compositor, struct wl_resource *surface, int kind);
extern void sysc_pacing_gone(uintptr_t object);
// These two return the protocol error they caused, or -1.
extern int sysc_pacing_barrier(uintptr_t object, int wait);
extern int sysc_pacing_timestamp(uintptr_t object, uint64_t sec, uint32_t nsec);
extern void sysc_pacing_timer_fired(uintptr_t compositor);

static void sysc_pacing_destroy(struct wl_client *client, struct wl_resource *resource) {
	wl_resource_destroy(resource);
}
static void sysc_pacing_resource_destroyed(struct wl_resource *resource) {
	sysc_pacing_gone((uintptr_t)wl_resource_get_user_data(resource));
}

static void sysc_fifo_request(struct wl_resource *resource, int wait) {
	int error = sysc_pacing_barrier((uintptr_t)wl_resource_get_user_data(resource), wait);
	if (error >= 0) {
		wl_resource_post_error(resource, error, "the surface no longer exists");
	}
}
static void sysc_fifo_set_barrier(struct wl_client *client, struct wl_resource *resource) {
	sysc_fifo_request(resource, 0);
}
static void sysc_fifo_wait_barrier(struct wl_client *client, struct wl_resource *resource) {
	sysc_fifo_request(resource, 1);
}
static const struct {
	void (*set_barrier)(struct wl_client *, struct wl_resource *);
	void (*wait_barrier)(struct wl_client *, struct wl_resource *);
	void (*destroy)(struct wl_client *, struct wl_resource *);
} sysc_fifo_impl = { sysc_fifo_set_barrier, sysc_fifo_wait_barrier, sysc_pacing_destroy };

static void sysc_timer_set_timestamp(struct wl_client *client, struct wl_resource *resource,
		uint32_t sec_hi, uint32_t sec_lo, uint32_t nsec) {
	int error = sysc_pacing_timestamp((uintptr_t)wl_resource_get_user_data(resource),
		(uint64_t)sec_hi << 32 | sec_lo, nsec);
	if (error >= 0) {
		wl_resource_post_error(resource, error, "invalid, repeated or orphaned timestamp");
	}
}
static const struct {
	void (*set_timestamp)(struct wl_client *, struct wl_resource *, uint32_t, uint32_t, uint32_t);
	void (*destroy)(struct wl_client *, struct wl_resource *);
} sysc_timer_impl = { sysc_timer_set_timestamp, sysc_pacing_destroy };

static void sysc_pacing_get(struct wl_client *client, struct wl_resource *manager, uint32_t id,
		struct wl_resource *surface, int kind) {
	uintptr_t object = sysc_pacing_new((uintptr_t)wl_resource_get_user_data(manager), surface, kind);
	if (object == 0) {
		wl_resource_post_error(manager, 0, "the surface already has one of these objects");
		return;
	}
	struct wl_resource *resource = wl_resource_create(client,
		kind == SYSC_PACING_FIFO ? &sysc_fifo_interface : &sysc_timer_interface, 1, id);
	if (resource == NULL) {
		sysc_pacing_gone(object);
		wl_client_post_no_memory(client);
		return;
	}
	wl_resource_set_implementation(resource,
		kind == SYSC_PACING_FIFO ? (const void *)&sysc_fifo_impl : (const void *)&sysc_timer_impl,
		(void *)object, sysc_pacing_resource_destroyed);
}
static void sysc_pacing_get_fifo(struct wl_client *client, struct wl_resource *manager, uint32_t id,
		struct wl_resource *surface) {
	sysc_pacing_get(client, manager, id, surface, SYSC_PACING_FIFO);
}
static void sysc_pacing_get_timer(struct wl_client *client, struct wl_resource *manager, uint32_t id,
		struct wl_resource *surface) {
	sysc_pacing_get(client, manager, id, surface, SYSC_PACING_TIMER);
}
struct sysc_pacing_manager_impl {
	void (*destroy)(struct wl_client *, struct wl_resource *);
	void (*get)(struct wl_client *, struct wl_resource *, uint32_t, struct wl_resource *);
};
static const struct sysc_pacing_manager_impl sysc_fifo_manager_impl = { sysc_pacing_destroy, sysc_pacing_get_fifo };
static const struct sysc_pacing_manager_impl sysc_timer_manager_impl = { sysc_pacing_destroy, sysc_pacing_get_timer };

static void sysc_pacing_bind(struct wl_client *client, void *data, uint32_t id,
		const struct wl_interface *interface, const struct sysc_pacing_manager_impl *impl) {
	struct wl_resource *resource = wl_resource_create(client, interface, 1, id);
	if (resource == NULL) {
		wl_client_post_no_memory(client);
		return;
	}
	wl_resource_set_implementation(resource, impl, data, NULL);
}
static void sysc_fifo_manager_bind(struct wl_client *client, void *data, uint32_t version, uint32_t id) {
	sysc_pacing_bind(client, data, id, &sysc_fifo_manager_interface, &sysc_fifo_manager_impl);
}
static void sysc_timer_manager_bind(struct wl_client *client, void *data, uint32_t version, uint32_t id) {
	sysc_pacing_bind(client, data, id, &sysc_timer_manager_interface, &sysc_timer_manager_impl);
}

static int sysc_pacing_timer_ready(int fd, uint32_t mask, void *data) {
	sysc_pacing_timer_fired((uintptr_t)data);
	return 0;
}

// fd is a timerfd, watched on the display's loop.
bool sysc_pacing_create(struct wl_display *display, uintptr_t compositor, int fd,
		struct wl_event_source **source) {
	*source = wl_event_loop_add_fd(wl_display_get_event_loop(display), fd, WL_EVENT_READABLE,
		sysc_pacing_timer_ready, (void *)compositor);
	return *source != NULL &&
		wl_global_create(display, &sysc_fifo_manager_interface, 1, (void *)compositor, sysc_fifo_manager_bind) != NULL &&
		wl_global_create(display, &sysc_timer_manager_interface, 1, (void *)compositor, sysc_timer_manager_bind) != NULL;
}
*/
import "C"
