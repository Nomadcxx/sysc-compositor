package wlr

/*
#cgo pkg-config: wlroots-0.20 scenefx-0.5 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE -D_GNU_SOURCE
#include <dlfcn.h>
#include <drm_fourcc.h>
#include <stdbool.h>
#include <wlr/render/color.h>
#include <wlr/render/wlr_renderer.h>
#include <wlr/types/wlr_output.h>
#include <scenefx/types/wlr_scene.h>

// Compositing for an HDR output is in our SceneFX fork; the stock one has
// neither function.
typedef void (*sysc_set_sdr_white_func)(struct wlr_scene_output *, float);
typedef bool (*sysc_supports_hdr_func)(struct wlr_renderer *);

static sysc_set_sdr_white_func sysc_hdr_set_sdr_white(void) {
	return (sysc_set_sdr_white_func)dlsym(RTLD_DEFAULT, "wlr_scene_output_set_sdr_white");
}
static bool sysc_hdr_scene(void) {
	return sysc_hdr_set_sdr_white() != NULL;
}
static bool sysc_hdr_renderer(struct wlr_renderer *renderer) {
	sysc_supports_hdr_func supports =
		(sysc_supports_hdr_func)dlsym(RTLD_DEFAULT, "fx_renderer_supports_hdr");
	return supports != NULL && supports(renderer);
}
static void sysc_hdr_sdr_white(struct wlr_scene_output *scene_output, float nits) {
	sysc_hdr_set_sdr_white()(scene_output, nits);
}

// Switches an output to HDR in a format, or to SDR when peak is below 0. The
// luminances are the monitor's own, or 0 when it does not say, so it has
// nothing to tone-map. wlroots attaches a black buffer, as for a mode change.
static bool sysc_output_hdr(struct wlr_output *output, uint32_t format,
		double peak, double average, double min) {
	struct wlr_output_image_description description = {
		.primaries = WLR_COLOR_NAMED_PRIMARIES_BT2020,
		.transfer_function = WLR_COLOR_TRANSFER_FUNCTION_ST2084_PQ,
		.mastering_luminance = { .min = min, .max = peak },
		.max_cll = peak,
		.max_fall = average,
	};
	wlr_color_primaries_from_named(&description.mastering_display_primaries,
		WLR_COLOR_NAMED_PRIMARIES_BT2020);
	struct wlr_output_state state;
	wlr_output_state_init(&state);
	state.allow_reconfiguration = true;
	wlr_output_state_set_render_format(&state, format);
	bool ok = wlr_output_state_set_image_description(&state, peak < 0 ? NULL : &description) &&
		wlr_output_test_state(output, &state) && wlr_output_commit_state(output, &state);
	wlr_output_state_finish(&state);
	if (ok) {
		wlr_output_schedule_frame(output);
	}
	return ok;
}
*/
import "C"

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/edid"
)

const (
	formatXRGB8888    = uint32(C.DRM_FORMAT_XRGB8888) // what wlroots starts with
	formatXBGR2101010 = uint32(C.DRM_FORMAT_XBGR2101010)
	formatXRGB2101010 = uint32(C.DRM_FORMAT_XRGB2101010)
)

const hdrRefusedWithVRR = "the driver refused HDR together with variable refresh rate"

// hdrRequest is what an output should show, with the brightness of SDR white.
type hdrRequest struct {
	on       bool
	sdrWhite float64
}

// hdrSupport is what HDR needs from the scene, the renderer and the monitor.
type hdrSupport struct{ scene, renderer, pq, bt2020 bool }

// missing says why there is no HDR, or nothing.
func (s hdrSupport) missing() string {
	switch {
	case !s.scene:
		return "the installed SceneFX cannot draw HDR"
	case !s.renderer:
		return "the renderer has no floating-point target"
	case !s.pq:
		return "the monitor or its driver does not offer HDR"
	case !s.bt2020:
		return "the monitor or its driver does not offer HDR colours"
	}
	return ""
}

func (c *Compositor) hdrSupport(pointer unsafe.Pointer) hdrSupport {
	output := (*C.struct_wlr_output)(pointer)
	return hdrSupport{
		scene:    bool(C.sysc_hdr_scene()),
		renderer: bool(C.sysc_hdr_renderer(c.renderer)),
		pq:       output.supported_transfer_functions&C.WLR_COLOR_TRANSFER_FUNCTION_ST2084_PQ != 0,
		bt2020:   output.supported_primaries&C.WLR_COLOR_NAMED_PRIMARIES_BT2020 != 0,
	}
}

func (c *Compositor) hdrSnapshot(pointer unsafe.Pointer) HDRSnapshot {
	missing, setting := c.hdrSupport(pointer).missing(), c.outputConfig(pointer).HDRSetting()
	snapshot := HDRSnapshot{
		Supported: missing == "",
		Enabled:   (*C.struct_wlr_output)(pointer).image_description != nil,
		Mode:      setting.Mode,
		SDRWhite:  setting.SDRWhite,
		Note:      c.hdrNotes[pointer],
	}
	if missing != "" {
		snapshot.Note = missing
	}
	return snapshot
}

// blockHDR keeps an output SDR until the config is applied again, and says why.
func (c *Compositor) blockHDR(pointer unsafe.Pointer, note string) {
	if c.hdrNotes == nil {
		c.hdrNotes = map[unsafe.Pointer]string{}
		c.hdrBlocked = map[unsafe.Pointer]bool{}
	}
	c.hdrNotes[pointer], c.hdrBlocked[pointer] = note, true
}

func (c *Compositor) outputWantsHDR(pointer unsafe.Pointer) hdrRequest {
	content := c.syncColorManagement(pointer)
	policy := c.hdrPolicies[pointer]
	if policy == nil {
		if c.hdrPolicies == nil {
			c.hdrPolicies = map[unsafe.Pointer]*hdrPolicy{}
		}
		policy = &hdrPolicy{}
		c.hdrPolicies[pointer] = policy
	}
	now, setting := time.Now(), c.outputConfig(pointer).HDRSetting()
	if !policy.want(now, setting.Mode, content) || c.hdrBlocked[pointer] {
		return hdrRequest{}
	}
	if setting.Mode == config.HDRAuto {
		c.watchAutoHDR(pointer, policy, now)
	}
	return hdrRequest{on: true, sdrWhite: setting.SDRWhite}
}

// syncOutputHDR switches an output when what it should show has changed, and
// reports whether it did: the switch takes the place of a frame. A request the
// output refuses is not repeated until the config is applied again.
func (c *Compositor) syncOutputHDR(pointer unsafe.Pointer, scene *C.struct_wlr_scene_output) bool {
	output := (*C.struct_wlr_output)(pointer)
	if !bool(output.enabled) {
		return false
	}
	want := c.outputWantsHDR(pointer)
	previous, asked := c.hdrRequested[pointer]
	if asked && previous == want {
		return false
	}
	if c.hdrRequested == nil {
		c.hdrRequested = map[unsafe.Pointer]hdrRequest{}
	}
	c.hdrRequested[pointer] = want
	defer c.refreshState()
	// Whoever asks for HDR hears why there is none; the default says nothing.
	section := c.outputConfig(pointer)
	if want.on || !asked && section != nil && section.HDR.Mode == config.HDRAuto {
		if reason := c.hdrSupport(pointer).missing(); reason != "" {
			fmt.Fprintf(os.Stderr, "sysc-compositor: output %s stays SDR: %s\n", outputName(pointer), reason)
			return false
		}
	}
	if want.on {
		C.sysc_hdr_sdr_white(scene, C.float(want.sdrWhite))
	}
	if want.on == (output.image_description != nil) {
		return false
	}
	if !want.on {
		if !bool(C.sysc_output_hdr(output, C.uint32_t(formatXRGB8888), -1, 0, 0)) {
			fmt.Fprintf(os.Stderr, "sysc-compositor: output %s refused to leave HDR\n", outputName(pointer))
			return false
		}
		fmt.Fprintf(os.Stderr, "sysc-compositor: output %s: HDR off\n", outputName(pointer))
		return true
	}

	monitor := monitorHDRMetadata(outputName(pointer))
	for _, format := range []uint32{formatXBGR2101010, formatXRGB2101010} {
		if bool(C.sysc_output_hdr(output, C.uint32_t(format), C.double(monitor.MaxLuminance),
			C.double(monitor.MaxFrameAverage), C.double(monitor.MinLuminance))) {
			fmt.Fprintf(os.Stderr, "sysc-compositor: output %s: HDR on, SDR white %g cd/m², peak %.0f cd/m²\n",
				outputName(pointer), want.sdrWhite, monitor.MaxLuminance)
			return true
		}
	}
	// VRR is left as it is: where a driver takes only one of the two, VRR wins.
	note := "the driver refused HDR"
	if output.adaptive_sync_status == C.WLR_OUTPUT_ADAPTIVE_SYNC_ENABLED {
		note = hdrRefusedWithVRR
	}
	c.blockHDR(pointer, note)
	fmt.Fprintf(os.Stderr, "sysc-compositor: output %s stays SDR: %s\n", outputName(pointer), note)
	return false
}

// giveUpHDRForVRR turns HDR off for good when it is on, so that VRR can be
// tried again after it.
func (c *Compositor) giveUpHDRForVRR(pointer unsafe.Pointer) bool {
	if (*C.struct_wlr_output)(pointer).image_description == nil {
		return false
	}
	c.blockHDR(pointer, hdrRefusedWithVRR)
	delete(c.vrrRequested, pointer)
	fmt.Fprintf(os.Stderr, "sysc-compositor: output %s refused VRR with HDR; HDR goes off\n", outputName(pointer))
	C.wlr_output_schedule_frame((*C.struct_wlr_output)(pointer))
	return true
}

// monitorHDRMetadata reads the monitor's luminances, which wlroots does not
// pass on. They are 0 when unknown.
func monitorHDRMetadata(connector string) edid.Metadata {
	paths, _ := filepath.Glob("/sys/class/drm/card*-" + connector + "/edid")
	for _, path := range paths {
		if data, err := os.ReadFile(path); err == nil {
			if metadata, ok := edid.HDRMetadata(data); ok {
				return metadata
			}
		}
	}
	return edid.Metadata{}
}
