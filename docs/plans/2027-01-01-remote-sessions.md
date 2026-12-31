# Remote access to an unlocked sysc session

[Issue #4](https://github.com/Nomadcxx/sysc-compositor/issues/4) · sysc-1213 ·
[Original requirements, D4](2026-10-15-tier3-session-domain-design.md#d4-gh265--browser-remote-session-rec-int-06-bd-sysc-1213)

**Recommendation.** Defer the browser page. If the owner wants attended remote help, first
qualify one existing remote-desktop host against the RemoteDesktop portal. Let that host
handle login, encryption, codecs and network traffic. Keep permission to see and operate
the desktop in the compositor. This proposal needs the owner's security approval before
implementation. It grants no access today.

## What the portal buys

A local host can request a [RemoteDesktop](https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.RemoteDesktop.html)
session, select devices, call [ScreenCast.SelectSources](https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.ScreenCast.html)
on the **same handle**, then use RemoteDesktop.Start and ScreenCast.OpenPipeWireRemote.
Use only the devices and streams the user granted. Input can arrive through Notify methods
or, since version 2, a ConnectToEIS file descriptor. Once connected to EIS, that session
must use it exclusively. InputCapture sends local events out to a client, the opposite direction.

That can supply the local half of remote control. A browser still needs a compatible
host or gateway. A portal authenticates neither the remote person nor the connection.
It identifies a local caller, which could change viewers behind the same grant. Require a
trusted host that binds one authenticated viewer to each session, reports disconnects and
can expose that identity for consent. A generic host that cannot do this fails the proposal.

| Route | Who supplies what | Decision |
|---|---|---|
| Existing host via the portal | The host supplies transport and a viewer. sysc supplies a revocable local session. A browser works only if the host or its gateway supports one. | First choice if a client passes the checks below. |
| Browser page from D4 | We would own a loopback service, authentication, session secrets, origin checks, encoding, congestion and reconnect behaviour behind an external TLS front. | Defer. Loopback alone gives no proof of identity. |
| Give a network process the normal Wayland socket or uinput | It could send input or obtain another capture outside the grant. | Reject. A Stop button could give false assurance. |

## What is missing on archPC

On 2027-01-01 the live portal (xdg-desktop-portal 1.22.2, GNOME backend 51.0)
exported ScreenCast and GlobalShortcuts. RemoteDesktop and InputCapture were absent.
The installed gnome.portal lists each interface, but the running session owned
org.gnome.Mutter.ScreenCast and lacked org.gnome.Mutter.RemoteDesktop. Check without
starting a service with

```sh
busctl --user --auto-start=no introspect org.freedesktop.portal.Desktop /org/freedesktop/portal/desktop
busctl --user --auto-start=no list | grep org.gnome.Mutter
```

Adding a line to [sysc-portals.conf](../../share/xdg-desktop-portal/sysc-portals.conf)
cannot create the missing service. The GNOME backend expects Mutter's RemoteDesktop
objects and a linked cast. [CreateSession](../../internal/session/screencast.go) rejects
`remote-desktop-session-id` today. Reuse its sender and lifetime checks, verify the
trusted backend's unique bus name, and associate only a live grant owned by that caller.
A string ID, PID, app name or matching UID alone cannot authorize a join. A separate
portal backend would also have to coordinate source selection and handle ownership.

Before choosing a backend, verify which methods the intended host and GNOME version
actually use. A Notify-only implementation excludes EIS-only hosts. If they require
EIS and there is no compatible path with the existing dependencies, stop here. Do not
advertise support or add a C library. No host or browser connection was tested.

## D4 against the source at v0.2.0

- **Picture.** [Image copy and screencopy](../../internal/wlr/window_capture.go) exist.
  For legacy SHM, allocate exactly stride times height. [sysc_legacy_valid](../../internal/wlr/capture_trampoline.go)
  checks the dimensions, XRGB8888, four bytes per pixel and a 64 MiB bound. That check
  alone does not prove the backing pool's length. Prefer the [PipeWire cast](../../internal/wlr/screencast.go)
  with DMA-BUF where supported. Preserve [capture exclusions](../../internal/wlr/capture_privacy.go).
  A locked cast currently draws black. Remote access also needs permanent revocation.
- **Input.** [Injected seats](../../internal/wlr/seat.go) and the
  [control socket's Stop](../../internal/control/dispatch.go) exist. That Stop covers
  its dispatcher. Keep remote control separate. [Virtual keyboards and pointers](../../internal/wlr/virtual_input.go)
  already target the user seat and release held input on lock or when all outputs go
  off. The gate opens again on unlock. Remote grants must expire instead.
- **Isolation.** A [virtual output](../../internal/wlr/virtual_output.go) shares the
  session, focus and seat. A mapped pointer does not confine keyboard focus. Start with
  one physical display and view-only access. Explain that control of the user seat can
  affect windows outside the shared image. Never describe a virtual monitor as a private
  desktop. [Security contexts](../../internal/wlr/global_filter.go) hide privileged
  globals from restricted clients. An unrestricted same-user process remains trusted.
  Keep the network-facing host isolated from raw display, control and input devices.
  D4's isolation prerequisite still needs a live remote test.

## Reference behaviours

| Pinned source | What to keep in mind |
|---|---|
| [Niri 26.04](https://github.com/YaLTeR/niri/blob/8ed0da44d974c32c6877d2f4630c314da0717ecb/src/dbus/mutter_screen_cast.rs#L114) | Rejects a remote session ID too. In src/niri.rs, unrestricted clients can bind screencopy and virtual devices. Remote control would extend the compatibility target. |
| [Mango 0.18.0](https://github.com/mangowm/mango/blob/a21b10fcbe6156b76ea96178d1941de5cb36137f/src/main.c#L627) | Offers screencopy, image copy, a headless backend and virtual devices. src/input/pointer.c maps a suggested output. These primitives supply no remote authentication. |
| [Hyprland](https://github.com/hyprwm/Hyprland/blob/8b7aefe32e3459a6e3a92cbd6dd6c638d1b8dbdd/src/managers/input/Eis.cpp#L100) | Registers capture and virtual devices in ProtocolManager.cpp. Its InputCapture EIS path disconnects senders. It cannot serve as the incoming control path. |

## Proposed consent and revocation

1. Keep access off by default. When disabled, add no listener, background task,
   timer, capture, virtual output or encoder. When enabled and idle, allow on-demand
   local activation only. Start the host locally for each attended session. Release
   resources on exit. No unattended login, remote unlock or automatic reconnection.
2. Only the owner's authenticated account may join over encrypted transport. Require
   a password and an independent, expiring single-use factor. The host must protect
   tokens, store only hashes of session secrets, limit attempts and reject replay.
   Never log credentials, keystrokes or frames.
3. Before sending a frame, ask the person at the unlocked desk to approve the named
   viewer, local host, display and requested devices. Default to view only. Require
   separate explicit approval for control. Refusal ends the request. Allow one viewer,
   no persistent grants and no clipboard, file transfer or audio in the first scope.
4. Keep a compositor-owned indicator with viewer, scope and **Stop** visible on the
   physical desktop, including fullscreen. Disable direct scanout if it would hide it.
   Reserve a physical-only stop chord ahead of grabs, shortcut inhibition and binds.
   Only local hardware can authorize or dismiss a prompt. Never let injected events
   approve access, trigger privileged binds or count as local activity. Anyone may stop.
5. On Stop, lock entry, loss of the physical display, session deactivation, host or
   portal exit, viewer disconnect or expiry, invalidate the grant on the compositor
   thread first. Reject queued events and frames from that generation, release held
   keys and buttons, close input and cast streams and discard queued buffers. Remove
   the indicator after teardown. Recheck grant and lock state at dispatch. Unlock
   requires a fresh request. No mechanism can recall frames the viewer already saw.

Approval should require a two-machine demonstration with the chosen host. Check
refusal, replay, wrong sender, scope escalation, a hidden or crashed host, Stop during
a grab, lock during a held key and pending frame, a protected window, display removal
and reconnect after unlock. Compare idle processes, sockets, wakeups and frame counts
with access disabled. Leave the feature off if any check fails.
