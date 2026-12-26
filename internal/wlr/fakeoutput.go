package wlr

/*
#cgo pkg-config: wlroots-0.20 scenefx-0.5 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <stdlib.h>
#include <string.h>
#include <wlr/backend/headless.h>
#include <wlr/backend/session.h>

// A session the test switches between VTs; wlroots never opens it.
static struct wlr_session *sysc_test_session_create(void) {
	struct wlr_session *session = calloc(1, sizeof(*session));
	if (session == NULL) return NULL;
	session->active = true;
	wl_list_init(&session->devices);
	wl_signal_init(&session->events.active);
	wl_signal_init(&session->events.add_drm_card);
	wl_signal_init(&session->events.destroy);
	return session;
}

static void sysc_test_session_set_active(struct wlr_session *session, bool active) {
	session->active = active;
	wl_signal_emit_mutable(&session->events.active, NULL);
}
#include <wlr/render/wlr_renderer.h>

static void sysc_test_renderer_lost(struct wlr_renderer *renderer) {
	wl_signal_emit_mutable(&renderer->events.lost,renderer);
}
#include <wlr/render/color.h>
#include <wlr/types/wlr_gamma_control_v1.h>
#include <wlr/types/wlr_output.h>
#include <wlr/types/wlr_tearing_control_v1.h>
#include <wlr/types/wlr_xdg_shell.h>
#include <scenefx/types/wlr_scene.h>

// Evaluates a transform at mid-grey; a NULL transform is the default ramp.
static bool sysc_test_gamma_eval(struct wlr_color_transform *transform, float rgb[3]) {
	if (transform == NULL) return true;
	const float input[3] = {0.5f, 0.5f, 0.5f};
	wlr_color_transform_eval(transform, rgb, input);
	return false;
}

static bool sysc_test_gamma_commit(void *data, float rgb[3], bool *reset) {
	struct wlr_output_event_commit *event = data;
	if (!(event->state->committed & WLR_OUTPUT_STATE_COLOR_TRANSFORM)) return false;
	*reset = sysc_test_gamma_eval(event->state->color_transform, rgb);
	return true;
}

static bool sysc_test_gamma_current(struct wlr_output *output, float rgb[3]) {
	return sysc_test_gamma_eval(output->WLR_PRIVATE.color_transform, rgb);
}

static void sysc_test_output_identity(struct wlr_output *output, const char *make, const char *model) {
	free(output->make);
	free(output->model);
	output->make = strdup(make);
	output->model = strdup(model);
}

static bool sysc_test_commit_tore(void *data) {
	return ((struct wlr_output_event_commit *)data)->state->tearing_page_flip;
}

static bool sysc_test_timeline_support(struct wlr_renderer *renderer, struct wlr_backend *backend) {
	return wlr_renderer_get_drm_fd(renderer) >= 0 && renderer->features.timeline &&
		backend->features.timeline;
}

static struct wl_signal *sysc_test_gamma_requests(void *pointer) {
	struct wlr_scene *scene = pointer;
	return scene->gamma_control_manager_v1 == NULL ? NULL :
		&scene->gamma_control_manager_v1->events.set_gamma;
}

static void sysc_fake_fullscreen_request(struct wlr_xdg_toplevel *toplevel,
		struct wlr_output *output) {
	toplevel->requested.fullscreen = true;
	toplevel->requested.fullscreen_output = output;
}

static void sysc_fake_clear_fullscreen_output(struct wlr_xdg_toplevel *toplevel) {
	toplevel->requested.fullscreen_output = NULL;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

func forceRendererLossForTest(c *Compositor) { C.sysc_test_renderer_lost(c.renderer) }

// testSession stands in for the libseat session of a direct-hardware run.
type testSession struct{ session *C.struct_wlr_session }

func newTestSession() *testSession { return &testSession{C.sysc_test_session_create()} }

func (s *testSession) setActive(active bool) {
	C.sysc_test_session_set_active(s.session, C.bool(active))
}

func (s *testSession) free() { C.free(unsafe.Pointer(s.session)) }

// useTestSession makes c treat s as its session. The session is detached
// before Destroy, which would otherwise close it as a real one.
func useTestSession(t interface{ Cleanup(func()) }, c *Compositor, s *testSession) {
	c.session = s.session
	c.watchSessionResume()
	t.Cleanup(func() { c.session = nil })
}

// headlessTestBackend adds deterministic outputs to compositor tests that
// need more than the nested Wayland backend's single output.
type headlessTestBackend struct {
	c         *Compositor
	backend   *C.struct_wlr_backend
	newOutput *Listener
	rename    *Listener
}

func gammaSizeForTest(output unsafe.Pointer) int {
	return int(C.wlr_output_get_gamma_size((*C.struct_wlr_output)(output)))
}

// gammaCurrentForTest reports the ramp the output holds now, as the commit
// observer does; wlroots drops a commit field that repeats it.
func gammaCurrentForTest(output unsafe.Pointer) ([3]float64, bool) {
	var rgb [3]C.float
	reset := C.sysc_test_gamma_current((*C.struct_wlr_output)(output), &rgb[0])
	return [3]float64{float64(rgb[0]), float64(rgb[1]), float64(rgb[2])}, bool(reset)
}

// timelineSupportForTest reports, apart from the compositor's own check,
// whether its renderer and backend can take DRM syncobj timelines.
func timelineSupportForTest(c *Compositor) bool {
	return bool(C.sysc_test_timeline_support(c.renderer, c.backend))
}

// tearingHintForTest is the presentation hint recorded for a view's surface.
func tearingHintForTest(c *Compositor, view *toplevelView) uint32 {
	return uint32(C.wlr_tearing_control_manager_v1_surface_hint_from_surface(
		c.tearingControl, view.toplevel.base.surface))
}

// observeTearingCommitsForTest reports whether each output commit tore.
func observeTearingCommitsForTest(output unsafe.Pointer, notify func(tore bool)) *Listener {
	out := (*C.struct_wlr_output)(output)
	return AddListener(unsafe.Pointer(&out.events.commit), func(data unsafe.Pointer) {
		notify(bool(C.sysc_test_commit_tore(data)))
	})
}

func observeGammaCommitsForTest(output unsafe.Pointer, notify func([3]float64, bool)) *Listener {
	out := (*C.struct_wlr_output)(output)
	return AddListener(unsafe.Pointer(&out.events.commit), func(data unsafe.Pointer) {
		var rgb [3]C.float
		var reset C.bool
		if bool(C.sysc_test_gamma_commit(data, &rgb[0], &reset)) {
			notify([3]float64{float64(rgb[0]), float64(rgb[1]), float64(rgb[2])}, bool(reset))
		}
	})
}

func observeGammaRequestsForTest(c *Compositor, notify func()) *Listener {
	signal := C.sysc_test_gamma_requests(unsafe.Pointer(c.scene))
	if signal == nil {
		return nil
	}
	return AddListener(unsafe.Pointer(signal), func(unsafe.Pointer) { notify() })
}

// pinTestOutputVRR makes the output report VRR on that it cannot change, as a
// Wayland backend output does; headless then refuses any VRR change.
func pinTestOutputVRR(pointer unsafe.Pointer) {
	(*C.struct_wlr_output)(pointer).adaptive_sync_status = C.WLR_OUTPUT_ADAPTIVE_SYNC_ENABLED
}

// stagedVRRForTest reports whether applying the output's config now would turn
// VRR on, with the output taken to support it. Nothing is committed.
func stagedVRRForTest(c *Compositor, pointer unsafe.Pointer) (bool, error) {
	output := (*C.struct_wlr_output)(pointer)
	supported := output.adaptive_sync_supported
	output.adaptive_sync_supported = true
	defer func() { output.adaptive_sync_supported = supported }()
	var state C.struct_wlr_output_state
	C.wlr_output_state_init(&state)
	defer C.wlr_output_state_finish(&state)
	if err := c.applyOutputConfig(pointer, true, true, &state); err != nil {
		return false, err
	}
	return state.committed&C.WLR_OUTPUT_STATE_ADAPTIVE_SYNC_ENABLED != 0 && bool(state.adaptive_sync_enabled), nil
}

func addHeadlessTestOutput(c *Compositor, width, height uint32) (*headlessTestBackend, error) {
	return addPreparedHeadlessTestOutput(c, width, height, nil)
}

// addNamedHeadlessTestOutput gives the output a connector name, such as a
// laptop panel's, before the compositor hears of it: wlroots forbids renaming
// an output already advertised to clients. An empty name keeps HEADLESS-n.
func addNamedHeadlessTestOutput(c *Compositor, width, height uint32, name string) (*headlessTestBackend, error) {
	if name == "" {
		return addHeadlessTestOutput(c, width, height)
	}
	return addPreparedHeadlessTestOutput(c, width, height, func(output *C.struct_wlr_output) {
		connector := C.CString(name)
		C.wlr_output_set_name(output, connector)
		C.free(unsafe.Pointer(connector))
	})
}

// addIdentifiedHeadlessTestOutput gives the output a make and model, as a
// DRM backend reads them from EDID; headless outputs have neither.
func addIdentifiedHeadlessTestOutput(c *Compositor, width, height uint32, make, model string) (*headlessTestBackend, error) {
	return addPreparedHeadlessTestOutput(c, width, height, func(output *C.struct_wlr_output) {
		cMake, cModel := C.CString(make), C.CString(model)
		C.sysc_test_output_identity(output, cMake, cModel)
		C.free(unsafe.Pointer(cMake))
		C.free(unsafe.Pointer(cModel))
	})
}

// addPreparedHeadlessTestOutput runs prepare on the output before the
// compositor hears of it.
func addPreparedHeadlessTestOutput(c *Compositor, width, height uint32, prepare func(*C.struct_wlr_output)) (*headlessTestBackend, error) {
	backend := C.wlr_headless_backend_create(c.loop)
	if backend == nil {
		return nil, errors.New("wlr_headless_backend_create failed")
	}
	var rename *Listener
	if prepare != nil {
		rename = AddListener(unsafe.Pointer(&backend.events.new_output), func(data unsafe.Pointer) {
			prepare((*C.struct_wlr_output)(data))
		})
		c.keep(rename)
	}
	listener := AddListener(unsafe.Pointer(&backend.events.new_output), c.handleNewOutput)
	c.keep(listener)
	destroy := func() {
		c.drop(rename)
		c.drop(listener)
		C.wlr_backend_destroy(backend)
	}
	if C.wlr_headless_add_output(backend, C.uint(width), C.uint(height)) == nil {
		destroy()
		return nil, errors.New("wlr_headless_add_output failed")
	}
	if !bool(C.wlr_backend_start(backend)) {
		destroy()
		return nil, errors.New("wlr_backend_start failed")
	}
	return &headlessTestBackend{c: c, backend: backend, newOutput: listener, rename: rename}, nil
}

func requestFullscreenOnOutputForTest(c *Compositor, view *toplevelView, name string) bool {
	if c == nil || view == nil || view.toplevel == nil {
		return false
	}
	for output := range c.sceneOutputs {
		if C.GoString((*C.struct_wlr_output)(output).name) == name {
			C.sysc_fake_fullscreen_request(view.toplevel, (*C.struct_wlr_output)(output))
			return true
		}
	}
	return false
}

func requestFullscreenWithoutOutputForTest(view *toplevelView) bool {
	if view == nil || view.toplevel == nil {
		return false
	}
	C.sysc_fake_fullscreen_request(view.toplevel, nil)
	return true
}

func clearFullscreenOutputForTest(view *toplevelView) {
	if view != nil && view.toplevel != nil {
		C.sysc_fake_clear_fullscreen_output(view.toplevel)
	}
}

func (b *headlessTestBackend) destroy() {
	if b == nil || b.backend == nil {
		return
	}
	b.c.drop(b.rename)
	b.c.drop(b.newOutput)
	C.wlr_backend_destroy(b.backend)
	b.backend = nil
}
