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
#include <wlr/interfaces/wlr_output.h>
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

// A headless output that takes PQ and VRR as a monitor does, or refuses what the
// test says. Headless itself knows neither, so it never sees them.
static struct {
	const struct wlr_output_impl *original;
	uint32_t refused_format;
	bool refuse_hdr, refuse_hdr_with_vrr, refuse_tearing;
} sysc_test_monitor;

static bool sysc_test_monitor_run(struct wlr_output *output, const struct wlr_output_state *state, bool commit) {
	const uint32_t hidden = WLR_OUTPUT_STATE_IMAGE_DESCRIPTION | WLR_OUTPUT_STATE_ADAPTIVE_SYNC_ENABLED;
	bool hdr = (state->committed & WLR_OUTPUT_STATE_IMAGE_DESCRIPTION) ?
		state->image_description != NULL : output->image_description != NULL;
	bool vrr = (state->committed & WLR_OUTPUT_STATE_ADAPTIVE_SYNC_ENABLED) ?
		state->adaptive_sync_enabled : output->adaptive_sync_status == WLR_OUTPUT_ADAPTIVE_SYNC_ENABLED;
	uint32_t format = (state->committed & WLR_OUTPUT_STATE_RENDER_FORMAT) ?
		state->render_format : output->render_format;
	if (hdr && (sysc_test_monitor.refuse_hdr || (vrr && sysc_test_monitor.refuse_hdr_with_vrr) ||
			format == sysc_test_monitor.refused_format)) {
		return false;
	}
	if (state->tearing_page_flip && sysc_test_monitor.refuse_tearing) {
		return false;
	}
	struct wlr_output_state rest = *state;
	rest.committed &= ~hidden;
	const struct wlr_output_impl *fake = output->impl;
	output->impl = sysc_test_monitor.original;
	bool ok = commit ? output->impl->commit(output, &rest) : output->impl->test(output, &rest);
	output->impl = fake;
	if (ok && commit) {
		output->adaptive_sync_status = vrr ? WLR_OUTPUT_ADAPTIVE_SYNC_ENABLED : WLR_OUTPUT_ADAPTIVE_SYNC_DISABLED;
	}
	return ok;
}
static bool sysc_test_monitor_test(struct wlr_output *output, const struct wlr_output_state *state) {
	return sysc_test_monitor_run(output, state, false);
}
static bool sysc_test_monitor_commit(struct wlr_output *output, const struct wlr_output_state *state) {
	return sysc_test_monitor_run(output, state, true);
}
static void sysc_test_monitor_destroy(struct wlr_output *output) {
	output->impl = sysc_test_monitor.original;
	output->impl->destroy(output);
}
static void sysc_test_monitor_refuse(bool hdr, bool hdr_with_vrr, uint32_t format) {
	sysc_test_monitor.refuse_hdr = hdr;
	sysc_test_monitor.refuse_hdr_with_vrr = hdr_with_vrr;
	sysc_test_monitor.refused_format = format;
}
static void sysc_test_monitor_refuse_tearing(bool refuse) {
	sysc_test_monitor.refuse_tearing = refuse;
}
static void sysc_test_monitor_make(struct wlr_output *output) {
	static struct wlr_output_impl impl;
	impl = *output->impl;
	impl.test = sysc_test_monitor_test;
	impl.commit = sysc_test_monitor_commit;
	impl.destroy = sysc_test_monitor_destroy;
	sysc_test_monitor.original = output->impl;
	output->impl = &impl;
	output->adaptive_sync_supported = true;
	output->supported_primaries = WLR_COLOR_NAMED_PRIMARIES_BT2020;
	output->supported_transfer_functions = WLR_COLOR_TRANSFER_FUNCTION_ST2084_PQ;
}

static void sysc_test_buffer_color(struct wlr_scene_buffer *buffer, int x, int y, void *data) {
	int *color = data;
	if (wlr_scene_surface_try_from_buffer(buffer) != NULL) {
		color[0] = buffer->transfer_function;
		color[1] = buffer->primaries;
	}
}
static void sysc_test_tree_color(void *tree, int color[2]) {
	wlr_scene_node_for_each_buffer(&((struct wlr_scene_tree *)tree)->node, sysc_test_buffer_color, color);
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

// outputFramesForTest is how many commits an output has had.
func outputFramesForTest(output unsafe.Pointer) uint32 {
	return uint32((*C.struct_wlr_output)(output).commit_seq)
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

// markNonDesktopForTest makes the output look like a VR headset.
func markNonDesktopForTest(output unsafe.Pointer) {
	(*C.struct_wlr_output)(output).non_desktop = true
}

// addNonDesktopTestOutput connects an output that looks like a VR headset.
func addNonDesktopTestOutput(c *Compositor) (*headlessTestBackend, error) {
	return addPreparedHeadlessTestOutput(c, 80, 60, func(output *C.struct_wlr_output) {
		output.non_desktop = true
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

// addHDRTestOutput adds an output that takes PQ and VRR. One at a time.
func addHDRTestOutput(c *Compositor, width, height uint32) (*headlessTestBackend, unsafe.Pointer, error) {
	refuseHDRForTest(false, false, 0)
	var added unsafe.Pointer
	backend, err := addPreparedHeadlessTestOutput(c, width, height, func(output *C.struct_wlr_output) {
		C.sysc_test_monitor_make(output)
		added = unsafe.Pointer(output)
	})
	return backend, added, err
}

// makeTestMonitor turns a headless output into the one addHDRTestOutput adds.
func makeTestMonitor(output unsafe.Pointer) {
	C.sysc_test_monitor_make((*C.struct_wlr_output)(output))
}

// refuseTearingForTest sets whether that output refuses torn frames.
func refuseTearingForTest(refuse bool) {
	C.sysc_test_monitor_refuse_tearing(C.bool(refuse))
}

// refuseHDRForTest sets what the output of addHDRTestOutput refuses.
func refuseHDRForTest(all, withVRR bool, format uint32) {
	C.sysc_test_monitor_refuse(C.bool(all), C.bool(withVRR), C.uint32_t(format))
}

// outputSignalForTest is what an output sends now.
type outputSignalForTest struct {
	HDR, VRR bool
	Format   uint32
	Peak     float64
}

func outputSignalNow(pointer unsafe.Pointer) outputSignalForTest {
	output := (*C.struct_wlr_output)(pointer)
	signal := outputSignalForTest{
		VRR:    output.adaptive_sync_status == C.WLR_OUTPUT_ADAPTIVE_SYNC_ENABLED,
		Format: uint32(output.render_format),
	}
	if description := output.image_description; description != nil {
		signal.HDR = description.transfer_function == C.WLR_COLOR_TRANSFER_FUNCTION_ST2084_PQ &&
			description.primaries == C.WLR_COLOR_NAMED_PRIMARIES_BT2020
		signal.Peak = float64(description.max_cll)
	}
	return signal
}

func scheduleFramesForTest(c *Compositor) {
	for output := range c.sceneOutputs {
		C.wlr_output_schedule_frame((*C.struct_wlr_output)(output))
	}
}

func outputScaleNow(output unsafe.Pointer) float64 {
	return float64((*C.struct_wlr_output)(output).scale)
}

// drawnAsHDRForTest reports whether the scene takes a window's content for PQ
// and BT.2020.
func drawnAsHDRForTest(view *toplevelView) bool {
	var color [2]C.int
	C.sysc_test_tree_color(unsafe.Pointer(view.tree), &color[0])
	return color == [2]C.int{C.WLR_COLOR_TRANSFER_FUNCTION_ST2084_PQ, C.WLR_COLOR_NAMED_PRIMARIES_BT2020}
}
