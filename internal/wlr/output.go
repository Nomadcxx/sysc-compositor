package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <stdbool.h>
#include <stdlib.h>
#include <stdint.h>
#include <time.h>

#include <wlr/backend.h>
#include <wlr/backend/wayland.h>
#include <wlr/render/allocator.h>
#include <wlr/render/wlr_renderer.h>
#include <wlr/types/wlr_output.h>
#include <wlr/types/wlr_output_layout.h>
#include <wlr/types/wlr_output_power_management_v1.h>
#include <wlr/types/wlr_scene.h>
#include <wayland-server-protocol.h>

static size_t sysc_output_mode_count(struct wlr_output *output) {
	size_t count = 0;
	struct wlr_output_mode *mode;
	wl_list_for_each(mode, &output->modes, link) {
		count++;
	}
	return count;
}

static bool sysc_output_mode_at(struct wlr_output *output, size_t index,
		int32_t *width, int32_t *height, int32_t *refresh,
		int *preferred, int *current) {
	struct wlr_output_mode *mode;
	size_t i = 0;
	wl_list_for_each(mode, &output->modes, link) {
		if (i++ != index) {
			continue;
		}
		*width = mode->width;
		*height = mode->height;
		*refresh = mode->refresh;
		*preferred = mode->preferred;
		*current = mode == output->current_mode;
		return true;
	}
	return false;
}

static void sysc_output_logical(struct wlr_output_layout *layout,
		struct wlr_output *output, int32_t *x, int32_t *y,
		int32_t *width, int32_t *height, float *scale, uint32_t *transform) {
	struct wlr_box box;
	wlr_output_layout_get_box(layout, output, &box);
	*x = box.x;
	*y = box.y;
	*width = box.width;
	*height = box.height;
	*scale = output->scale;
	*transform = output->transform;
}
#include <wlr/types/wlr_xcursor_manager.h>
#include <wlr/backend/drm.h>
#include <xf86drmMode.h>
#include <drm_mode.h>

static bool sysc_output_current_mode_custom(struct wlr_output *output) {
	return output->current_mode != NULL && wlr_output_is_drm(output) &&
		(wlr_drm_mode_get_info(output->current_mode)->type & DRM_MODE_TYPE_USERDEF) != 0;
}

// sysc_apply_requested_state commits the state a backend asked for: the host
// compositor resizing the nested window, for example. It reports the size the
// request carried, or 0x0 when it carried no mode.
static bool sysc_apply_requested_state(struct wlr_output_event_request_state *event,
		int *width, int *height) {
	const struct wlr_output_state *state = event->state;
	*width = 0;
	*height = 0;
	if (state->committed & WLR_OUTPUT_STATE_MODE) {
		if (state->mode_type == WLR_OUTPUT_STATE_MODE_CUSTOM) {
			*width = state->custom_mode.width;
			*height = state->custom_mode.height;
		} else if (state->mode != NULL) {
			*width = state->mode->width;
			*height = state->mode->height;
		}
	}
	return wlr_output_commit_state(event->output, state);
}

// sysc_commit_changed_geometry reports whether a commit changed what an output
// covers in the layout.
static bool sysc_commit_changed_geometry(struct wlr_output_event_commit *event) {
	return (event->state->committed & (WLR_OUTPUT_STATE_MODE | WLR_OUTPUT_STATE_SCALE |
		WLR_OUTPUT_STATE_TRANSFORM)) != 0;
}

// wlroots sends "Unknown" for make and model in wl_output.geometry
// (types/output/output.c); Niri sends the monitor's. These resend geometry
// with the output's own, after wlroots' event and before the next done.
static bool sysc_output_send_identity(struct wl_resource *resource) {
	struct wlr_output *output = wlr_output_from_resource(resource);
	if (output == NULL || (output->make == NULL && output->model == NULL)) return false;
	wl_output_send_geometry(resource, 0, 0, output->phys_width, output->phys_height,
		output->subpixel, output->make ? output->make : "Unknown",
		output->model ? output->model : "Unknown", output->transform);
	return true;
}

// wlroots has already sent done to a new binding, so it gets another.
static void sysc_output_bound(void *data) {
	struct wl_resource *resource = ((struct wlr_output_event_bind *)data)->resource;
	if (sysc_output_send_identity(resource) &&
			wl_resource_get_version(resource) >= WL_OUTPUT_DONE_SINCE_VERSION) {
		wl_output_send_done(resource);
	}
}

// A commit that resent geometry has scheduled the done these share.
static void sysc_output_geometry_resent(void *data) {
	struct wlr_output_event_commit *event = data;
	if (!(event->state->committed & (WLR_OUTPUT_STATE_MODE | WLR_OUTPUT_STATE_TRANSFORM |
			WLR_OUTPUT_STATE_SUBPIXEL))) return;
	struct wl_resource *resource;
	wl_resource_for_each(resource, &event->output->resources) {
		sysc_output_send_identity(resource);
	}
}

static bool sysc_commit_changed_enabled(struct wlr_output_event_commit *event) {
	return (event->state->committed & WLR_OUTPUT_STATE_ENABLED) != 0;
}

static bool sysc_output_set_scale(struct wlr_output *output, float scale) {
	struct wlr_output_state state;
	wlr_output_state_init(&state);
	wlr_output_state_set_scale(&state, scale);
	bool ok = wlr_output_commit_state(output, &state);
	wlr_output_state_finish(&state);
	return ok;
}

static bool sysc_output_set_enabled(struct wlr_output *output, bool enabled) {
	struct wlr_output_state state;
	wlr_output_state_init(&state);
	wlr_output_state_set_enabled(&state, enabled);
	bool ok = wlr_output_commit_state(output, &state);
	wlr_output_state_finish(&state);
	return ok;
}

static struct wlr_output *sysc_output_layout_at(struct wlr_output_layout *layout, double x, double y) {
	return wlr_output_layout_output_at(layout, x, y);
}

// sysc_output_init_render gives one backend output a renderer; the output
// config (applyOutputConfig) then turns it on.
//
// The order is load-bearing. wlr_output_init_render must come first: the output
// layout attaches the cursor to every output it holds, and
// wlr_output_cursor_set_buffer asserts renderer != NULL. Enable it too late and
// the compositor dies inside wl_output_layout_add_auto with no Go stack.
//
// wlroots 0.20 also replaced wlr_output_enable/set_mode/commit with an output
// state object, so enable, mode and commit are one transaction. Getting that
// wrong is silent rather than fatal: the compositor advertises no wl_output,
// the client connects, then exits with "no monitors available".
// TestOutputsEnabled is the check that catches it.
static bool sysc_output_init_render(struct wlr_output *output,
		struct wlr_allocator *allocator, struct wlr_renderer *renderer) {
	return wlr_output_init_render(output, allocator, renderer);
}

// sysc_place_in_layout puts the output in the layout and mirrors that placement
// into the scene graph. wlroots 0.20 attaches a scene output to a scene and a
// position, not to a separate layout object; the layout survives for cursor
// mapping. Layout coordinates are doubles in 0.20, the scene takes ints.
static struct wlr_scene_output *sysc_place_in_layout(
		struct wlr_output_layout *layout, struct wlr_scene *scene,
		struct wlr_output *output) {
	struct wlr_output_layout_output *lo = wlr_output_layout_add_auto(layout, output);
	if (lo == NULL) {
		return NULL;
	}
	struct wlr_scene_output *so = wlr_scene_output_create(scene, output);
	if (so == NULL) {
		return NULL;
	}
	double lx = 0, ly = 0;
	wlr_output_layout_output_coords(layout, output, &lx, &ly);
	wlr_scene_output_set_position(so, (int)lx, (int)ly);
	return so;
}

// sysc_repaint_scene_output commits the scene for one output and answers the
// frame callbacks of every surface on it. It returns true when the output
// really committed a frame.
//
// wlr_scene_output takes a state-options struct rather than a timestamp, and
// M0 changes no options, so NULL is the honest argument.
//
// The scene never answers wl_surface.frame by itself. Without the done
// events a client that paces its drawing on them (kitty, weston-simple-shm)
// stops repainting after its first frames. tinywl sends them here too, even
// when the commit had nothing to draw.
//
// Nothing here asks for the next frame, and that is deliberate. wlr_scene_output_commit
// returns true without committing when the scene needs no frame, and calling
// wlr_output_schedule_frame after it made "needs a frame" true forever: every
// frame event re-armed the next one, so an idle output re-rendered and
// re-flipped at its refresh rate, 62 commits a second on a 60 Hz output
// (sysc-1469). wlroots arms the output itself when damage lands or a surface
// asks for a frame callback, which is how a frame-paced client still gets the
// next frame.
static bool sysc_repaint_scene_output(struct wlr_scene_output *so) {
	bool committed = wlr_scene_output_commit(so, NULL);
	struct timespec now;
	clock_gettime(CLOCK_MONOTONIC, &now);
	wlr_scene_output_send_frame_done(so, &now);
	return committed;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/perf"
)

type OutputModeSnapshot struct {
	Width       uint16
	Height      uint16
	RefreshRate uint32
	Preferred   bool
}

type LogicalOutputSnapshot struct {
	X, Y          int32
	Width, Height uint32
	Scale         float64
	Transform     uint32
}

type OutputSnapshot struct {
	Name         string
	Make         string
	Model        string
	Serial       *string
	PhysicalSize *[2]uint32
	Modes        []OutputModeSnapshot
	CurrentMode  *uint32
	IsCustomMode bool
	VRRSupported bool
	VRREnabled   bool
	Logical      *LogicalOutputSnapshot
	HDR          HDRSnapshot
}

// HDRSnapshot is what an output is set to do and does. Note says why it does
// not do HDR although it was asked to, or why it never can.
type HDRSnapshot struct {
	Supported, Enabled bool
	Mode               config.HDRMode
	SDRWhite           float64
	Note               string
}

func chooseActiveOutputName(current, focused string, outputs []string) string {
	names := append([]string(nil), outputs...)
	sort.Strings(names)
	for _, name := range names {
		if name == focused {
			return focused
		}
	}
	for _, name := range names {
		if name == current {
			return current
		}
	}
	if len(names) != 0 {
		return names[0]
	}
	return ""
}

func (c *Compositor) outputNameAt(x, y float64) string {
	output := C.sysc_output_layout_at(c.layout, C.double(x), C.double(y))
	if output == nil {
		return ""
	}
	if _, enabled := c.sceneOutputs[unsafe.Pointer(output)]; !enabled {
		return ""
	}
	return C.GoString(output.name)
}

// outputName is the connector name of a wlr_output.
func outputName(output unsafe.Pointer) string {
	return C.GoString((*C.struct_wlr_output)(output).name)
}

// outputModeChoices lists the output's modes in the backend's order, the order
// sysc_output_try_config indexes them in.
func outputModeChoices(pointer unsafe.Pointer) []outputModeChoice {
	output := (*C.struct_wlr_output)(pointer)
	count := int(C.sysc_output_mode_count(output))
	modes := make([]outputModeChoice, count)
	for i := range modes {
		var width, height, refresh C.int32_t
		var preferred, current C.int
		C.sysc_output_mode_at(output, C.size_t(i), &width, &height, &refresh, &preferred, &current)
		modes[i] = outputModeChoice{width: int(width), height: int(height), refresh: int(refresh), preferred: preferred != 0}
	}
	return modes
}

// outputIdentity is what a config section name is matched against.
func outputIdentity(pointer unsafe.Pointer) config.OutputName {
	output := (*C.struct_wlr_output)(pointer)
	return config.OutputName{Connector: C.GoString(output.name), Make: cString(output.make),
		Model: cString(output.model), Serial: cString(output.serial)}
}

// outputNameForView infers a view's output from its center, with the active
// output as the M4 fallback while views have no independent output placement.
func (c *Compositor) outputNameForView(view *toplevelView) string {
	if c.model != nil {
		for _, window := range c.model.Snapshot().Windows {
			if window.ID == view.id {
				return window.Output
			}
		}
	}
	x, y := c.viewCenter(view)
	if name := c.outputNameAt(x, y); name != "" {
		return name
	}
	return c.FocusedOutputName()
}

func (c *Compositor) setActiveOutputName(focused string) {
	if c.model != nil && focused != "" {
		c.model.FocusOutput(focused)
	}
	names := make([]string, 0, len(c.sceneOutputs))
	for pointer := range c.sceneOutputs {
		names = append(names, C.GoString((*C.struct_wlr_output)(pointer).name))
	}
	name := chooseActiveOutputName(c.activeOutputName, focused, names)
	if name == c.activeOutputName {
		return
	}
	c.activeOutputName = name
	c.notifyFocusedOutputChanged()
	c.syncFocusRings()
	// A rule that matches on the active window has to be read again now that
	// the focused output changed: the active windows are the ones on it.
	c.reapplyWindowRules()
}

// OutputSnapshot copies the connected outputs into plain Go values. An output
// the config turned off has its modes but no current mode and no logical
// box, as in Niri. Call it on the compositor thread; IPC readers consume the
// resulting immutable copies.
func (c *Compositor) OutputSnapshot() []OutputSnapshot {
	out := make([]OutputSnapshot, 0, len(c.backendOutputs))
	for pointer := range c.backendOutputs {
		output := (*C.struct_wlr_output)(pointer)
		_, adopted := c.sceneOutputs[pointer]
		vrrSupported := bool(output.adaptive_sync_supported)
		info := OutputSnapshot{
			Name: C.GoString(output.name), Make: cString(output.make), Model: cString(output.model),
			Modes:        make([]OutputModeSnapshot, 0),
			VRRSupported: vrrSupported,
			VRREnabled:   vrrSupported && output.adaptive_sync_status == C.WLR_OUTPUT_ADAPTIVE_SYNC_ENABLED,
			HDR:          c.hdrSnapshot(pointer),
		}
		if output.serial != nil && C.GoString(output.serial) != "" {
			serial := C.GoString(output.serial)
			info.Serial = &serial
		}
		if output.phys_width > 0 && output.phys_height > 0 {
			physical := [2]uint32{uint32(output.phys_width), uint32(output.phys_height)}
			info.PhysicalSize = &physical
		}
		count := int(C.sysc_output_mode_count(output))
		for i := 0; i < count; i++ {
			var width, height, refresh C.int32_t
			var preferred, current C.int
			if !bool(C.sysc_output_mode_at(output, C.size_t(i), &width, &height, &refresh, &preferred, &current)) {
				continue
			}
			info.Modes = append(info.Modes, OutputModeSnapshot{
				Width: clampModeSize(width), Height: clampModeSize(height),
				RefreshRate: uint32(max(0, int32(refresh))), Preferred: preferred != 0,
			})
			if current != 0 && adopted {
				index := uint32(len(info.Modes) - 1)
				info.CurrentMode = &index
			}
		}
		if !adopted {
			out = append(out, info)
			continue
		}
		if info.CurrentMode == nil && output.width > 0 && output.height > 0 {
			width, height := clampModeSize(output.width), clampModeSize(output.height)
			refresh := uint32(max(0, int32(output.refresh)))
			if refresh == 0 {
				refresh = 60_000
			}
			info.Modes = append(info.Modes, OutputModeSnapshot{
				Width: width, Height: height, RefreshRate: refresh, Preferred: true,
			})
			index := uint32(len(info.Modes) - 1)
			info.CurrentMode = &index
			info.IsCustomMode = true
		}
		if bool(C.sysc_output_current_mode_custom(output)) {
			info.IsCustomMode = true
		}
		var x, y, width, height C.int32_t
		var scale C.float
		var transform C.uint32_t
		C.sysc_output_logical(c.layout, output, &x, &y, &width, &height, &scale, &transform)
		if width > 0 && height > 0 {
			info.Logical = &LogicalOutputSnapshot{
				X: int32(x), Y: int32(y), Width: uint32(width), Height: uint32(height),
				Scale: float64(scale), Transform: uint32(transform),
			}
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (c *Compositor) outputIsEnabled(pointer unsafe.Pointer) bool {
	return pointer != nil && bool((*C.struct_wlr_output)(pointer).enabled)
}

func (c *Compositor) setOutputPower(pointer unsafe.Pointer, enabled bool) error {
	if _, live := c.sceneOutputs[pointer]; !live {
		return errors.New("wlr: output is not managed by this compositor")
	}
	if c.outputIsEnabled(pointer) == enabled {
		return nil
	}
	output := (*C.struct_wlr_output)(pointer)
	if !bool(C.sysc_output_set_enabled(output, C.bool(enabled))) {
		return fmt.Errorf("wlr: setting output %q power=%t failed", C.GoString(output.name), enabled)
	}
	if enabled {
		c.applyOutputConfigs()
	} else {
		c.lockOutputGone(pointer)
	}
	c.updateInjectedInputGate()
	return nil
}

// PowerOffMonitors disables active outputs without removing their scene or
// layout entries. PowerOnMonitors can therefore restore the exact prior set.
func (c *Compositor) PowerOffMonitors() error {
	c.powerOffActive = true
	if c.actionPoweredOff == nil {
		c.actionPoweredOff = make(map[unsafe.Pointer]struct{})
	}
	var failures []error
	for pointer := range c.sceneOutputs {
		if !c.outputIsEnabled(pointer) {
			continue
		}
		if err := c.setOutputPower(pointer, false); err != nil {
			failures = append(failures, err)
			continue
		}
		c.actionPoweredOff[pointer] = struct{}{}
	}
	c.updateInjectedInputGate()
	return errors.Join(failures...)
}

// PowerOnMonitors restores only outputs disabled by PowerOffMonitors. A
// protocol client that explicitly enabled one has already taken ownership.
func (c *Compositor) PowerOnMonitors() error {
	c.powerOffActive = false
	remaining := make(map[unsafe.Pointer]struct{})
	var failures []error
	for pointer := range c.actionPoweredOff {
		if _, live := c.sceneOutputs[pointer]; !live || c.outputIsEnabled(pointer) {
			continue
		}
		if err := c.setOutputPower(pointer, true); err != nil {
			failures = append(failures, err)
			remaining[pointer] = struct{}{}
		}
	}
	c.actionPoweredOff = remaining
	c.updateInjectedInputGate()
	return errors.Join(failures...)
}

func (c *Compositor) handleOutputPowerSetMode(data unsafe.Pointer) {
	event := (*C.struct_wlr_output_power_v1_set_mode_event)(data)
	pointer := unsafe.Pointer(event.output)
	enabled := event.mode == C.ZWLR_OUTPUT_POWER_V1_MODE_ON
	if enabled {
		delete(c.actionPoweredOff, pointer)
	}
	if err := c.setOutputPower(pointer, enabled); err != nil {
		fmt.Fprintf(os.Stderr, "sysc-compositor: output power request: %v\n", err)
	}
}

// FocusedOutputName reports the active output, falling back to the first
// connected output when no active output is set or its output disconnects.
func (c *Compositor) FocusedOutputName() string {
	names := make([]string, 0, len(c.sceneOutputs))
	for pointer := range c.sceneOutputs {
		names = append(names, C.GoString((*C.struct_wlr_output)(pointer).name))
	}
	c.activeOutputName = chooseActiveOutputName(c.activeOutputName, "", names)
	return c.activeOutputName
}

func cString(s *C.char) string {
	if s == nil {
		return ""
	}
	return C.GoString(s)
}

func clampModeSize(v C.int32_t) uint16 {
	if v <= 0 {
		return 0
	}
	if v > 1<<16-1 {
		return 1<<16 - 1
	}
	return uint16(v)
}

// drawOutput draws an output's next frame, held back until waited if not 0.
func (c *Compositor) drawOutput(data unsafe.Pointer, waited time.Duration) {
	output := (*C.struct_wlr_output)(data)
	so, adopted := c.sceneOutputs[data]
	if !adopted {
		return
	}
	if c.syncOutputHDR(data, so) {
		return // the frame after the switch draws the scene
	}
	before := output.commit_seq
	frame := drawnFrame{started: pacingNow(), waited: waited, clock: c.screenClock(data)}
	c.tickAnimationsFor(data, frame.started)
	c.syncTopLayerStacking(data)
	c.flushWindowState()
	c.resumeSeenWindows()
	c.releaseCommitsDue(data)
	repaint := pacingNow()
	if c.repaintOutput(data, so) {
		c.drawn++
	}
	done := pacingNow()
	frame.took = done - frame.started
	// The repaint can succeed without committing an idle output.
	if output.commit_seq != before {
		frame.seq = uint32(output.commit_seq)
		c.pacing.drawn[data] = frame
	}
	perf.OutputFrame(output.commit_seq != before, done-repaint)
	c.logScanout(data, unsafe.Pointer(so))
	c.syncOutputVRR(data)
	c.lockFrameDone(data)
	c.updateIdleInhibit()
	c.clearDrawnBarriers(data)
}

// handleNewOutput brings up an output the backend just announced and gives it a
// scene output so clients paint into the nested session rather than nowhere.
func (c *Compositor) handleNewOutput(data unsafe.Pointer) {
	if !c.admitDebugOutput(data) {
		return
	}
	output := (*C.struct_wlr_output)(data)
	if !bool(C.sysc_output_init_render(output, c.alloc, c.renderer)) {
		return
	}
	c.backendOutputs[data] = struct{}{}
	if c.knownOutputs == nil {
		c.knownOutputs = map[string]config.OutputName{}
	}
	identity := outputIdentity(data)
	c.knownOutputs[identity.Connector] = identity

	// The scene output is looked up by the signal's payload. M0 keyed a map
	// by the listener's own pointer, so no frame ever found its scene output
	// and nothing was drawn. An output the config turned off has none.
	frame := AddListener(unsafe.Pointer(&output.events.frame), func(unsafe.Pointer) {
		if !c.postponeFrame(data) {
			c.drawOutput(data, 0)
		}
	})
	c.keep(frame)
	present := AddListener(unsafe.Pointer(&output.events.present), func(event unsafe.Pointer) {
		c.framePresented(data, event)
		if perf.Enabled() {
			e := (*C.struct_wlr_output_event_present)(event)
			perf.OutputPresent(bool(e.presented), uint32(e.flags))
		}
	})
	c.keep(present)

	// A nested output is sized by the host: Niri tiles the window and the
	// backend asks for that size. Ignoring the request leaves the output at
	// its first size and nothing after the first frames is drawn.
	request := AddListener(unsafe.Pointer(&output.events.request_state), func(event unsafe.Pointer) {
		var w, h C.int
		C.sysc_apply_requested_state((*C.struct_wlr_output_event_request_state)(event), &w, &h)
		if w > 0 {
			c.requested = rect{0, 0, int(w), int(h)}
		}
	})
	// The layout follows the output's commit first (its listener came
	// first); layer surfaces then follow the new box.
	commit := AddListener(unsafe.Pointer(&output.events.commit), func(event unsafe.Pointer) {
		C.sysc_output_geometry_resent(event)
		c.keepCommitted(data, event)
		if bool(C.sysc_commit_changed_enabled((*C.struct_wlr_output_event_commit)(event))) {
			c.invalidateBackdropBlur(data)
			c.syncCaptureSources()
		}
		if _, adopted := c.sceneOutputs[data]; adopted &&
			bool(C.sysc_commit_changed_geometry((*C.struct_wlr_output_event_commit)(event))) {
			c.outputGeometryChanged(data)
		}
	})
	bind := AddListener(unsafe.Pointer(&output.events.bind), func(event unsafe.Pointer) {
		C.sysc_output_bound(event)
	})
	c.keep(request, commit, bind)

	var destroy *Listener
	destroy = AddListener(unsafe.Pointer(&output.events.destroy), func(unsafe.Pointer) {
		panelsDisabled := c.laptopPanelsDisabled()
		if _, adopted := c.sceneOutputs[data]; adopted {
			c.retireOutput(data)
		}
		c.releaseCommitted(data)
		delete(c.backendOutputs, data)
		delete(c.vrrRequested, data)
		delete(c.hdrRequested, data)
		delete(c.hdrBlocked, data)
		delete(c.hdrNotes, data)
		delete(c.hdrPolicies, data)
		delete(c.tearing, data)
		delete(c.pacing.shown, data)
		delete(c.pacing.drawn, data)
		c.stopLateDrawing(data)
		c.placeOutputs()
		c.publishOutputConfiguration()
		// Losing the last external output brings the laptop panel back.
		if c.laptopPanelsDisabled() != panelsDisabled {
			c.applyOutputConfigs()
		}
		delete(c.actionPoweredOff, data)
		c.drop(frame)
		c.drop(present)
		c.drop(request)
		c.drop(commit)
		c.drop(bind)
		c.drop(destroy)
		c.updateInjectedInputGate()
		c.refreshState()
		if bool(C.wlr_backend_is_wl(output.backend)) && len(c.sceneOutputs) == 0 {
			c.Terminate()
		}
	})
	c.keep(destroy)
	c.applyOutputConfigs()
	c.updateInjectedInputGate()
	c.refreshState()
}

// adoptOutput puts an enabled output in the layout and gives it a scene
// output, so clients paint into it; placeOutputs then moves it where it
// belongs.
func (c *Compositor) adoptOutput(pointer unsafe.Pointer) {
	so := C.sysc_place_in_layout(c.layout, c.scene, (*C.struct_wlr_output)(pointer))
	if so == nil {
		fmt.Fprintf(os.Stderr, "sysc-compositor: output %s: adding it to the layout failed\n", outputName(pointer))
		return
	}
	c.sceneOutputs[pointer] = so
	c.outputGeometryChanged(pointer)
	// An output that connects or comes back on while PowerOffMonitors holds
	// stays dark, as Niri keeps one, and PowerOnMonitors restores it.
	if c.powerOffActive {
		if err := c.setOutputPower(pointer, false); err != nil {
			fmt.Fprintf(os.Stderr, "sysc-compositor: power off output %s: %v\n", outputName(pointer), err)
			return
		}
		if c.actionPoweredOff == nil {
			c.actionPoweredOff = make(map[unsafe.Pointer]struct{})
		}
		c.actionPoweredOff[pointer] = struct{}{}
	}
}

// outputGeometryChanged lets what lives on an output follow a new box.
func (c *Compositor) outputGeometryChanged(pointer unsafe.Pointer) {
	c.invalidateBackdropBlur(pointer)
	c.screenTransitionGeometryChanged(pointer)
	if c.shotUI != nil {
		if frame := c.shotUI.frames[pointer]; frame != nil {
			output := (*C.struct_wlr_output)(pointer)
			if frame.box != c.outputLayoutBox(pointer) || frame.scale != float64(output.scale) || frame.transform != uint32(output.transform) || frame.buffer.width != output.width || frame.buffer.height != output.height {
				c.closeScreenshotUI()
			}
		}
	}
	c.arrangeLayers(pointer)
	c.configNoticeGeometryChanged()
	c.arrangeLockOutput(pointer)
	c.syncHotkeyOverlay()
	c.refreshState()
	c.publishOutputConfiguration()
}

// retireOutput forgets an output's scene output and what lives on it, as an
// unplug does. The caller destroys or releases the scene output.
func (c *Compositor) retireOutput(pointer unsafe.Pointer) {
	c.dropBackdropBlur(pointer)
	c.finishScreenTransition(pointer)
	if c.shotUI != nil && c.shotUI.frames[pointer] != nil {
		c.closeScreenshotUI()
	}
	c.closeOutputLayers(pointer)
	delete(c.sceneOutputs, pointer)
	delete(c.usable, pointer)
	c.lockOutputGone(pointer)
	c.switcherOutputGone(pointer)
	c.syncHotkeyOverlay()
	c.removeWorkspaceOutput(outputName(pointer))
	c.refreshState()
}

// destroyOutput asks the backend to destroy one output. The nested-session
// test uses it to simulate the host closing its Wayland output window.
func destroyOutput(output unsafe.Pointer) {
	C.wlr_output_destroy((*C.struct_wlr_output)(output))
}

// EnabledOutputs reports how many backend outputs are up. It is the number a
// client means by "monitors".
func (c *Compositor) EnabledOutputs() int {
	count := 0
	for pointer := range c.sceneOutputs {
		if c.outputIsEnabled(pointer) {
			count++
		}
	}
	return count
}

// setOutputScale sets every output's scale, for tests.
func (c *Compositor) setOutputScale(scale float64) error {
	for out := range c.sceneOutputs {
		if !bool(C.sysc_output_set_scale((*C.struct_wlr_output)(out), C.float(scale))) {
			return errors.New("output scale commit failed")
		}
	}
	return nil
}

// cursorLoadedAt reports whether the pointer theme is loaded at scale, for
// tests. wlr_cursor loads the theme at each output's scale itself whenever the
// image is a theme name, including after an output's scale changes.
func (c *Compositor) cursorLoadedAt(scale float64) bool {
	if c.xcursorManager == nil {
		return false
	}
	name := C.CString("left_ptr")
	defer C.free(unsafe.Pointer(name))
	return C.wlr_xcursor_manager_get_xcursor(c.xcursorManager, name, C.float(scale)) != nil
}

// requestedOutputSize is the size of the last state the host asked an output
// to take, for tests.
func (c *Compositor) requestedOutputSize() rect { return c.requested }

// frameFallbackInterval is Niri's FRAME_CALLBACK_FALLBACK period
// (src/niri.rs, send_frame_callbacks_on_fallback_timer).
const frameFallbackInterval = time.Second

// scheduleFrameFallback answers, once a second, the frame callbacks that no
// output repaint can: surfaces on hidden workspaces, off every output, fully
// covered, or on outputs that are off. Repaints answer only surfaces with a
// pacing output, so a client paced by callbacks would otherwise stop, as Niri
// prevents with the same timer. Nothing here schedules an output frame, and a
// hidden surface's commits damage no output, so idle outputs stay idle.
func (c *Compositor) scheduleFrameFallback() {
	c.frameFallbackTimer = time.AfterFunc(frameFallbackInterval, func() {
		_ = c.Post(func() {
			sceneFXSendFallbackFrameDone(unsafe.Pointer(c.scene))
			c.skipHiddenFrames()
			c.suspendHiddenWindows()
			c.startOffscreenTimer()
			c.scheduleFrameFallback()
		})
	})
}

// scenesDrawn is how many output frames ran the scene commit, for tests.
func (c *Compositor) scenesDrawn() int { return c.drawn }
