# HDR and gaming — plan

Date: 2026-12-26. Status: approved by the owner, in progress. Beads: `sysc-2491` (HDR), `sysc-2056` (game frame pacing).

**Goal:** an HDR game on an HDR monitor is shown in HDR with VRR on and, where the driver allows it,
without a composition step. SDR output does not change.

**Approach:** the SceneFX fork learns to composite for a PQ output. The compositor decides when an
output is in HDR, tells clients about it, and keeps VRR. C stays in the fork; this tree is Go and
cgo. Tasks run in order, one pull request each.

## What we know

- **Hardware.** DP-3 (Samsung LS32CG51x, NVIDIA 620.85.02) takes HDR and VRR together in 8-bit,
  XB30 and XB4H. By flip timing VRR follows the frames in HDR as in SDR (14–16 ms for a frame every
  15 ms; 11–19 ms at fixed refresh). There is no XR30 and no `max bpc`. Its EDID gives a peak of
  302 cd/m² and an average of 243. DP-1 and the laptop panel have no HDR.
- **wlroots 0.20.3** already has the output state (`wlr_output_state_set_image_description`, which
  sets the colour space and the HDR metadata), `wlr_color_manager_v1`, and a scene that copies a
  surface's transfer function and primaries to its scene buffer. Its colour manager asserts that
  scRGB, custom primaries, custom luminances and ICC are off.
- **The SceneFX fork** receives those values in `fx_render_pass_add_texture` and ignores them. It
  also ignores `wlr_buffer_pass_options.color_transform`.
- **Others.** Niri has no HDR. Hyprland switches to HDR for a fullscreen HDR window by default.
  Umbriel has `off`, `on`, `auto` and `fullscreen`, off by default. Mango has a manual switch.
  All of them put SDR content at a chosen white level.

## Decisions

| Question | Decision |
|---|---|
| Setting | `hdr "off"\|"on"\|"auto"` in an `output` section, with an optional `sdr-white=203` (80–1000 cd/m²). This is a sysc-only node; Niri rejects it. |
| Default | Owner, 2026-12-26: HDR may be on when it is safe. No node means `off` until Task 10 passes, then `auto`, which does nothing on a monitor without HDR. |
| `auto` | HDR while a fullscreen window on the output's active workspace shows PQ content. It stays on when that window is scrolled out of view, and goes off 2 s after the last one leaves, because each switch blanks the monitor. |
| VRR against HDR | Owner, 2026-12-26: if the driver refuses the pair, VRR wins, the output stays SDR and the reason is logged. |
| Blending space | Extended gamma 2.2 with sRGB primaries, 1.0 = SDR white, in FP16. See below. |
| Stock SceneFX | Still works. HDR is then unavailable, and `hdr "on"` or `"auto"` logs why. Found by `dlsym`, as `wlr_scene_node_set_clip_box` is. |
| Content | HDR10: PQ with BT.2020. scRGB needs a colour manager of our own and is a later piece of work. |

### Why not linear blending, as Umbriel does

Umbriel blends in linear light, so every rectangle, gradient, shadow and blur shader has to convert
its colours, and translucent windows look different in HDR. We keep the encoding SDR uses today and
let it exceed 1.0: 1000 cd/m² is 2.06 when SDR white is 203. Colours outside sRGB are negative, so
the power function keeps the sign. Only textures that are not SDR are converted on the way in, and
the finished picture is converted once on the way out. The effect shaders do not change, and an SDR
desktop looks the same in either mode. The cost is that HDR content blends in gamma space, which is
visible only where it is translucent.

## Rules for every task

- `AGENTS.md` applies. Whole packages run in the laptop VM; on the desktop only one named test.
- With HDR off, an SDR frame issues the same GL draws and allocates the same buffers as before.
- New fields in the fork's public structs would break stock builds. Use addons and new functions.
- No release, AUR bump or `scenefx-sysc` dependency switch until `sysc-2417` is confirmed fixed. The
  fork reaches the machines in the test kits.
- Umbriel's files are MIT. Keep its copyright notice in any file whose code is taken from it.

## Most likely to bite

1. **The pointer.** A hardware pointer image is not composited; unconverted, it is far too bright
   in HDR. (Task 4)
2. **Screenshots and casts** taken in HDR look washed out if PQ values are read as SDR. (Task 9)
3. **A monitor that goes away in HDR**, or a console switch: the next picture must not be SDR
   values on a PQ link. (Task 7)
4. **A window that flickers between PQ and SDR**, as game launchers do, must not blank the monitor
   over and over. (Task 8)
5. **A blurred panel over an HDR game** must not clip highlights to SDR white. (Task 4)

---

## Part A: gaming, no HDR needed

### Task 1: say when a game goes straight to the screen

Nothing reports today whether direct scanout engages, so no later claim about it can be checked.

**Fork:** `types/scene/wlr_scene.c`, `include/scenefx/types/wlr_scene.h`
**Here:** create `internal/wlr/scanout.go`, `internal/wlr/scanout_test.go`

**Produces:**
- `const char *wlr_scene_output_get_scanout_reason(struct wlr_scene_output *)`: `"active"`, or the
  first condition that ruled it out: `disabled`, `no_candidate`, `composited`, `modeset`,
  `render_locked`, `clipped`, `transform`, `color`, `rejected`. Kept in an addon.
- `type scanoutLog struct` with `observe(now time.Time, reason, window string) (line string, ok bool)`,
  which returns a line once a state has held for 500 ms.

- [ ] Test `TestScanoutLogWaitsForASettledState`: `composited` for 400 ms then `active` logs nothing;
  `active` for 500 ms logs `direct scanout on (APP_ID)`; a change to `composited` for 500 ms logs
  `direct scanout off: composited`; a repeat logs nothing.
- [ ] Add the function to the fork, and call it by `dlsym` after each commit in the frame handler.
- [ ] Live, on DP-3: `vkcube` and one game, fullscreen. Record the reasons in this file.
- [ ] If the reason is `rejected`, record the buffer's format and modifier next to the plane's list
  and add a task for the cause found. Do not guess one now.

### Task 2: keep VRR through a configuration change

`applyOutputConfig` starts an on-demand output with VRR off and lets the next frame turn it back on.
Reloading the config during a game therefore switches VRR off and on.

**Files:** `internal/wlr/output_config.go`, `internal/wlr/output_vrr_test.go`

- [ ] Test `TestReloadKeepsOnDemandVRR`: with an on-demand output and a shown window whose rule asks
  for VRR, the state built by `applyOutputConfig` has adaptive sync on. It fails today.
- [ ] Use `c.outputWantsVRR(pointer)` for the initial value in place of the `!OnDemand` test.
- [ ] Run the existing VRR tests in the VM.

---

## Part B: the SceneFX fork

New branch `hdr-0.5` on top of `node-clip-box-0.5`. Tests are a new meson target,
`tests/color.c`, on the headless backend; they skip when the renderer has no FP16 target.

### Task 3: convert HDR textures on the way in

**Files:** `render/fx_renderer/{fx_pass.c,shaders.c,shaders/tex.frag}`, `types/scene/wlr_scene.c`

A texture with transfer function PQ, or primaries BT.2020, is decoded, scaled so that SDR white is
1.0, moved to sRGB primaries and encoded with a signed power of 1/2.2. On an SDR output the result
goes through Umbriel's highlight roll-off (`hdr_to_sdr`, knee 0.8) before encoding. Every other
texture takes the path it takes today, chosen by a uniform.

- [ ] Tests, PQ grey on an SDR output with SDR white 203, ±2 of 255:

  | cd/m² | 100 | 203 | 1000 |
  |---|---|---|---|
  | 8-bit value | 185 | 243 | 254 |

- [ ] Test: an untagged and a gamma 2.2 sRGB texture come out bit for bit as before.
- [ ] Implement. Decode with `precision highp float`; NVIDIA otherwise breaks PQ.

### Task 4: composite for a PQ output

**Files:** `render/fx_renderer/{fx_pass.c,fx_offscreen_buffers.c,fx_framebuffer.c,shaders.c}`,
create `render/fx_renderer/shaders/output.frag`, `types/scene/wlr_scene.c`

When the pending image description is PQ, the pass draws into an FP16 buffer of the output's size,
the effect buffers are FP16 as well, and submitting it draws once into the real buffer: signed power
2.2, times SDR white, sRGB to BT.2020, clamp at zero, PQ. Damage limits that draw as it limits the
others.

**Produces:**
- `void wlr_scene_output_set_sdr_white(struct wlr_scene_output *, float nits)`; default 203, damages
  the whole output. Its presence is how the compositor knows the fork can do HDR.
- `bool fx_renderer_supports_hdr(struct wlr_renderer *)`: false without an FP16 render target.

- [ ] Tests, SDR input on a PQ output, 10-bit values ±2 of 1023, SDR white 203:

  | Input | R | G | B |
  |---|---|---|---|
  | white | 594 | 594 | 594 |
  | grey 0.5 | 438 | 438 | 438 |
  | red | 545 | 335 | 225 |
  | black | 0 | 0 | 0 |

- [ ] Test: PQ grey in gives the same PQ value out at 100 (520), 302 (637) and 1000 (769) cd/m².
- [ ] Test: a blur node over a 1000 cd/m² surface keeps values above 594.
- [ ] Test: switching the description off frees the FP16 buffers, and the next SDR frame equals one
  from an output that never had HDR.
- [ ] Pointer: `begin_buffer_pass` honours `options->color_transform` for the matrix and inverse-EOTF
  pipeline that wlroots' `output_cursor_refresh_color_transform` builds, at SDR white. Test: a white
  32×32 image comes out at 594.
- [ ] Do not set `features.output_color_transform`: it would move the gamma table of SDR outputs
  into the shader.

---

## Part C: the compositor

### Task 5: the setting

**Files:** `internal/config/output.go`, `internal/config/output_test.go`

**Produces:** `OutputConfig.HDR HDRConfig`; `type HDRMode int` (`HDROff`, `HDROn`, `HDRAuto`);
`type HDRConfig struct { Mode HDRMode; SDRWhite float64 }`

- [ ] Test `TestOutputHDR`: no node gives `HDROff`; `hdr "auto"` gives `HDRAuto` and 203;
  `hdr "on" sdr-white=250` gives 250. Errors: `hdr`, `hdr "yes"`, `sdr-white=79`, `sdr-white=1001`,
  an unknown property.
- [ ] Implement. `testdata/niri-all-keys.kdl` stays as it is, since Niri has no such key.

### Task 6: what the monitor can show

**Files:** create `internal/edid/edid.go`, `internal/edid/edid_test.go`

**Produces:** `func HDRMetadata(edid []byte) (Metadata, bool)` with
`type Metadata struct { PQ bool; MaxLuminance, MaxFrameAverage, MinLuminance float64 }`

wlroots reads PQ support from the EDID but not the luminances. They come from
`/sys/class/drm/*-NAME/edid`, CTA extension, extended tag 6: 50·2^(v/32) for the maxima.

- [ ] Test with a block built around the Samsung's `06 05 01 53 49 00`: PQ, 301.8, 243.0, 0. Do not
  commit the monitor's own EDID, which holds its serial number.
- [ ] Test: a truncated block, a length past the end and an EDID with no extension return false.

### Task 7: switch an output to HDR and back

**Files:** create `internal/wlr/output_hdr.go`, `internal/wlr/output_hdr_test.go`; modify
`internal/wlr/output_config.go`

**Consumes:** Tasks 4, 5, 6. **Produces:** `func (c *Compositor) setOutputHDR(pointer unsafe.Pointer, on bool) error`
and the pure `func hdrAttempts(vrr bool) []hdrAttempt`, `type hdrAttempt struct { HDR, VRR bool; Format uint32 }`

Each attempt is one tested state holding the image description, the render format, adaptive sync and
`allow_reconfiguration`. Order: HDR with XB30, HDR with XR30, SDR with the previous format. Adaptive
sync has the wanted value in all of them, so VRR is never given up for HDR. SDR passes a nil
description. The headless backend refuses image descriptions, so the choice is tested as pure code.

- [ ] Test `TestHDRNeverDropsVRR`: every attempt for `vrr=true` has VRR on, and the last is SDR.
- [ ] Test `TestHDRFallbackReasons`: no PQ, no BT.2020, stock SceneFX, no FP16 and a refusal each give
  their own log text, once per output until something changes.
- [ ] A mode change, a reload, a resume from another console and a reconnected monitor apply the
  wanted HDR state again.
- [ ] `hdr "on"` works live on DP-3: the desktop looks as before, `HDR_OUTPUT_METADATA` is set and VRR
  stays on. This is the first point at which the owner can see it.

### Task 7a: HDR over IPC, for sysc-shell's settings (sysc-2494)

- `Outputs` gains `hdr` for each output: `supported`, `enabled` (what is sent now), `mode` (the setting
  in force), `modes`, `sdr_white` and `note` (why it is not HDR). niri-ipc clients ignore it.
- `{"Output":{"output":"DP-3","action":{"Hdr":{"mode":"on","sdr_white":203}}}}` changes it until the
  config is loaded again, as niri's output actions do. `sdr_white` is optional. The reply comes after
  the switch was tried; a driver's refusal is in `enabled` and `note`, not an error.
- `sysc-compositor msg output DP-3 hdr on --sdr-white 203`.
- `modes` lists `auto` once Task 8 is in.
- Night light: while an output is in HDR the fork (`bc7231c`) keeps the gamma table off the hardware and
  applies what it does to white, for each channel, before the conversion to PQ. That is exact for
  straight ramps and an approximation for calibration curves.

### Task 8: tell games, and switch for them

**Files:** create `internal/wlr/color_management.go`, `internal/wlr/color_management_test.go`; modify
`internal/wlr/compositor.go`, `internal/wlr/output_hdr.go`, `internal/wlr/testclient/toplevel.go`

**Produces:** the `wp_color_manager_v1` global with perceptual intent, the parametric feature,
gamma 2.2, PQ and the sRGB and BT.2020 primaries, only when an output is set to `on` or `auto` and can
do it; `type hdrPolicy struct` with `want(now time.Time, mode config.HDRMode, content bool) bool`.

- [ ] Test `TestAutoHDRFollowsContent`: on at once; off only after 2 s without content; content that
  returns within 2 s causes no switch; `HDROn` is always true.
- [ ] Test `TestColorManagerIsHiddenWithoutHDR`: a client sees no such global with `hdr` unset.
- [ ] Test with a client that sets a PQ description: its scene buffer carries PQ and BT.2020.
- [ ] Do not give the manager to `wlr_scene`. Send the preferred description from here, so that a
  window on an `auto` output hears PQ before the output switches. Otherwise a game never offers HDR.
- [ ] `wlr_color_management_output_v1` always reports the output's present state, so a client that
  looks only there sees SDR in `auto`. Check GE-Proton's Wayland driver, `gamescope` and `mpv`. If one
  needs it, document `hdr "on"` for it.

Settled while building it (2026-12-27):
- The global is created with the first output that is set to HDR and can do it. wlroots cannot take it
  back, so it stays until the session ends. The windows of an output that goes back to `off` are told
  to draw SDR.
- `auto` looks at surfaces, not scene buffers: a game scrolled out of view has no enabled buffer and
  must keep its HDR.
- While `auto` holds HDR the output draws at least once a second: a window out of view damages nothing
  when it stops showing HDR, so no frame would notice.
- A refusal by the driver holds until the config is applied again, and windows are told SDR meanwhile.
- mpv and gamescope ask for their surface's preferred description, so `auto` works for them. The
  Wayland driver of Proton-GE and Proton-CachyOS reads `wp_color_management_output_v1`, which wlroots
  answers with the output's present state: on `auto` such a game sees SDR and does not offer HDR.
  **Proton games on Wayland need `hdr "on"`.**
- Those Proton builds also warn that scRGB and Windows BT.2100 descriptions are not offered. wlroots
  0.20 does not have them.
- Live on DP-3 with `hdr "on"`: Enlisted, an SDR game, is `composited` in fullscreen, as its picture
  has to be converted. The owner played it and reports that it works well.

### Task 9: screenshots and casts

**Files:** `internal/wlr/{screenshot.go,capture.go,pipewire.go}`, `internal/wlr/screenshot_test.go`

Settled while building it (2026-12-27). All capture routes already used `sysc_render_output` or
`sysc_render_surface_tree`, not the committed PQ buffer. Measured in the VM on an HDR output before
the change, whole-screen pictures still had the wrong values (an SDR grey of 128 came out as 109, PQ
code 148 as 148), and so did a picture of one HDR window, which copied PQ values as they were.

- The fork's `wlr_scene_output_build_capture()` (`1cad176`) composites the picture like the
  output's own frames and ends in SDR, without freeing the output's buffers or damaging it. It is
  found by `dlsym`; without it captures work as before.
- For a picture of one window the renderer gets the surface's description and converts it.
- Highlights roll off below SDR white in either, as they do on an SDR output.

- [x] Test `TestPicturesOfHDRAreSDR`: an SDR and a PQ window, as a screenshot and as a window's picture.
- [x] Test in the fork, `test_capture`: the picture is the SDR desktop, and the output keeps its
  buffers, needs no redraw and looks the same afterwards.
- [x] Test in the fork, `test_capture_highlights`: a PQ window looks as it does on an SDR output.
- [ ] Check with `grim` and one OBS cast during an HDR game.

### Task 10: acceptance

- [ ] VM: whole `internal/wlr`, `internal/server` and `internal/config`, stock and patched SceneFX.
- [ ] Desktop: `livetest.py` 23 of 23 with HDR off and with `hdr "on"`.
- [ ] Cost with HDR off: GPU time per frame on DP-3 against main, no more than measurement noise.
  Cost with HDR on is recorded, not gated.
- [ ] A Proton game on DP-3 in `auto`: the monitor reports HDR, its refresh display moves with the
  frame rate, and Task 1's log says `direct scanout on`. A PQ game buffer matches the output's
  description, so nothing in the scene forbids it.
- [ ] The owner judges `sdr-white`. The monitor peaks near 302, so 203 leaves little room above it.
- [ ] With all of the above passed, make `auto` the default (`TestOutputHDR`: no node gives `HDRAuto`).
- [ ] README: the setting and what it needs. Parity matrix: one sysc-only row.

## Left out

scRGB, ICC profiles, HDR for windows that are not fullscreen on an `auto` output, night light in HDR
beyond a check that it does no harm, and tearing (owner decision 2026-10-29).
