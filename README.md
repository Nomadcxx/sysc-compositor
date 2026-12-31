# sysc-compositor

A scrollable-tiling Wayland compositor built in Go for the sysc desktop. It uses wlroots 0.20
and SceneFX and supports the niri-ipc 26.4.0 wire format.

**Upgrading to 0.2.0?** Unknown configuration keys now prevent your config from loading.
Run `sysc-compositor validate` with the new binary and fix reported keys before signing out.

## Features

- Scroll through columns or choose the master or dwindle layout. Keep windows on screen
  across workspaces, send them to scratchpads or let a program replace its terminal.
- Use touchpad and mouse gestures, key modes, per-window keyboard layouts and app shortcuts.
- Run games with variable refresh rates, direct scanout and optional fullscreen tearing.
  On supported displays, `hdr "auto"` switches to HDR for fullscreen HDR content by default.
- Share a window or display through PipeWire, or create a virtual monitor for streaming.

HDR, per-corner shadows, per-window blur noise and saturation, and clipping columns at the
monitor edge need [SceneFX 0.5-sysc2](https://github.com/Nomadcxx/scenefx/releases/tag/0.5-sysc2)
or later. The fork also fixes blurry buffers at fractional scales. Stock SceneFX 0.5
supports the rest of the compositor.

## Install

Every route installs the `sysc-compositor` binary, the `sysc-compositor-session` wrapper,
the `sysc-compositor` login-manager session and its systemd user units. Pick the
sysc-compositor session at your login manager.

**Arch Linux.** Install [sysc-compositor](https://aur.archlinux.org/packages/sysc-compositor)
or [sysc-compositor-git](https://aur.archlinux.org/packages/sysc-compositor-git) from the AUR.
Allow pacman to replace `scenefx` with `scenefx-sysc` (0.5.sysc2 or newer) during the upgrade.

**From source.** Install the dependencies under [Build](#build), then run

```
make build
sudo make install PREFIX=/usr    # PREFIX defaults to /usr/local; DESTDIR is honoured
```

**Debian forky.** Download the amd64 package from
[Releases](https://github.com/Nomadcxx/sysc-compositor/releases). It uses stock SceneFX.

```
sudo apt install ./sysc-compositor_0.2.0_amd64.deb
```

**Nix and NixOS.** `nix build github:Nomadcxx/sysc-compositor` builds the package. On NixOS,
add the flake as an input, import its module and enable it:

```nix
imports = [ inputs.sysc-compositor.nixosModules.default ];
programs.sysc-compositor.enable = true;
```

**Other distributions.** Recipes in this tree build against the release tarball:
[`packaging/rpm`](packaging/rpm) (Fedora 44 and openSUSE Tumbleweed),
[`packaging/obs/scenefx`](packaging/obs/scenefx) (SceneFX 0.5 for Tumbleweed),
[`packaging/void`](packaging/void) and [`packaging/gentoo`](packaging/gentoo).

**Smoother under load (optional).** The compositor asks for real-time scheduling, so that a
busy CPU does not make it miss frames. Most systems refuse that by default, and it then runs
as usual. To allow it, create `/etc/systemd/system/user@.service.d/realtime.conf` with this
content and restart the computer:

```ini
[Service]
LimitRTPRIO=1
```

This lets every program in your user sessions ask for the lowest real-time priority. The log
says `real-time scheduling is on` when it worked.

## Commands

```
sysc-compositor                       # run (nested inside an existing session)
sysc-compositor -c CONFIG             # run with a config
sysc-compositor -- COMMAND...         # run, then start COMMAND in the session
sysc-compositor validate [-c CONFIG]  # check a config without running it
sysc-compositor msg [--json] REQUEST  # talk to a running compositor over $NIRI_SOCKET
sysc-compositor completions SHELL     # print completions for bash, fish or zsh
```

## Moving from Niri

On the first start without a named config, sysc-compositor copies your Niri config and
relative includes into `~/.config/sysc-compositor/` (or `$XDG_CONFIG_HOME/sysc-compositor/`).
It keeps existing destination files and leaves your Niri files untouched. Later starts use
the copy; they do not import again. Without a Niri config, it writes its shipped default.
Use `-c PATH` or `SYSC_COMPOSITOR_CONFIG` to select a config explicitly.

The `NIRI_SOCKET` variable and IPC remain compatible. Existing `niri msg` scripts work
while Niri is installed; use `sysc-compositor msg` to remove that command dependency.
This package installs no `niri` command. Binds that still run it produce a migration warning.

Sessions publish `XDG_CURRENT_DESKTOP=sysc`. Install `xdg-desktop-portal-gnome` for screen
sharing, screenshots and global shortcuts, and `xdg-desktop-portal-gtk` for file pickers.
To approve app shortcuts, use sysc-shell (0.5.0+) or GNOME Settings.
If you keep a personal `~/.config/xdg-desktop-portal/sysc-portals.conf`, add
`org.freedesktop.impl.portal.GlobalShortcuts=gnome` under `[preferred]` or remove the
override to use the packaged file.
The [parity matrix](docs/plans/niri-parity-matrix.md) lists features still to implement.

## Build

Build with Go 1.26.4 or newer, wlroots 0.20, SceneFX 0.5 and system libpipewire 1.4.8 or newer.
`make build` allows the exact `-fno-strict-overflow` flag supplied by libspa's pkg-config file.
For direct Go build/test/vet commands, set `CGO_CFLAGS_ALLOW=-fno-strict-overflow` too. No Go
PipeWire binding dependency is required.

X11 applications need xwayland-satellite 0.7 or newer and Xwayland installed at
runtime. Satellite starts on demand. The `xwayland-satellite { path "..."; }`
config section overrides its executable; `off` stops publishing DISPLAY to new
applications while existing X11 applications keep running.

## Docs

| Doc | What it is |
|---|---|
| [docs/README.md](docs/README.md) | Map of every design and plan |
| [docs/plans/2026-10-02-sysc-compositor-design.md](docs/plans/2026-10-02-sysc-compositor-design.md) | Product contract |
| [docs/plans/2026-10-02-orchestration.md](docs/plans/2026-10-02-orchestration.md) | Workstreams and order |
| [docs/plans/2026-10-02-sysc-launch.md](docs/plans/2026-10-02-sysc-launch.md) | Sibling: teach sysc-launch this compositor |
| [docs/plans/2026-10-02-m0-nested-tinywl.md](docs/plans/2026-10-02-m0-nested-tinywl.md) | First compositor slice |
| [docs/plans/niri-parity-matrix.md](docs/plans/niri-parity-matrix.md) | Remaining-work checklist |

## What this repo is not

Not a shell, greeter, wallpaper engine, notification daemon, tray, clipboard, or Wayland **client** library. Those already exist. sysc-wayland is client-only and stays that way.

## License

GPL-3.0-or-later. See [LICENSE](LICENSE) and [NOTICE](NOTICE) for bundled-code notices.
