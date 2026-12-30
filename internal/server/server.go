// Package server owns the lifetime of one running compositor and its sockets:
// the control socket and the niri-ipc socket. Every method here runs on the
// locked compositor thread; the only cross-thread call permitted is
// Terminate, which merely sets a flag on the display. Socket goroutines reach
// the compositor through Post.
package server

import (
	"errors"
	"math"
	"net"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/control"
	"github.com/Nomadcxx/sysc-compositor/internal/ipc"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/session"
	"github.com/Nomadcxx/sysc-compositor/internal/unixsock"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
	"github.com/Nomadcxx/sysc-compositor/internal/x11"
)

// Server wraps the wlroots object graph behind the lifetime the binary needs.
type Server struct {
	c          *wlr.Compositor
	cfg        *config.Config
	configPath string
	// startupCommand is the command line's own; it runs before the config's.
	startupCommand []string
	configSearch   config.Path
	configSources  []string
	configWatcher  *config.Watcher
	sessionDBus    *session.DBus
	powerKeyLock   *os.File
	screenSaver    *session.ScreenSaver
	keyMonitor     *session.KeyboardMonitor
	shortcuts      *session.GlobalShortcuts
	announcer      sessionAnnouncer
	a11yWorkspace  uint64
	portal         *session.Portal
	satellite      *x11.Satellite
	localeXKB      *config.Keyboard
	watchStop      chan struct{}
	watchStart     sync.Once
	watchClose     sync.Once
	watchWG        sync.WaitGroup
	reloadMu       sync.Mutex
	reloadWG       sync.WaitGroup
	reloadSeq      uint64
	retryRoot      string
	destroying     bool
	ctl            *control.Server
	ctlPath        string
	niri           *unixsock.Listener
	state          *niriState
	events         *eventHub
	spawn          spawner
	stopping       chan struct{}
}

// New builds the compositor from load (a nil config is niri's defaults),
// loaded from path, and records whether loading the user's startup config
// failed. The caller must already hold the compositor thread.
func New(load config.LoadResult, path config.Path, configLoadFailed bool) (*Server, error) {
	cfg := load.Config
	if cfg == nil {
		cfg = config.Default()
	}
	c, err := wlr.NewWith(compositorOptions(cfg, nil))
	if err != nil {
		return nil, err
	}
	s := &Server{
		c: c, cfg: cfg, configPath: load.Root, configSearch: path, configSources: slices.Clone(load.Sources),
		state: newNiriState(configLoadFailed), events: newEventHub(),
		stopping: make(chan struct{}),
	}
	c.SetStateChanged(s.refreshNiriState)
	if configLoadFailed {
		c.NotifyConfigLoadFailed(true)
	}
	if err := s.startControl(); err != nil {
		// The compositor still serves clients without the control socket;
		// injected input is simply unavailable.
		os.Stderr.WriteString("sysc-compositor: control socket: " + err.Error() + "\n")
	}
	if err := s.startNiri(); err != nil {
		// Without it, `niri msg` cannot reach this compositor; clients
		// still can.
		os.Stderr.WriteString("sysc-compositor: ipc socket: " + err.Error() + "\n")
	}
	if watched := s.watchedConfigs(s.configSources); len(watched) != 0 {
		watcher, watchErr := config.NewWatcher(watched)
		if watchErr != nil {
			os.Stderr.WriteString("sysc-compositor: config watcher: " + watchErr.Error() + "\n")
		} else {
			s.configWatcher = watcher
		}
	}
	s.configureX11()
	s.spawn = newSpawner(c.SocketName(), s.NiriSocket(), cfg.Environment, cfg.Cursor, s.Display())
	if os.Getenv("NOTIFY_SOCKET") != "" {
		s.spawn.scope = session.StartScope
	}
	c.SetSpawnHandlers(
		func(argv []string) error { return s.spawn.spawn(argv, s.activationToken()) },
		func(command string) error { return s.spawn.spawnSh(command, s.activationToken()) })
	c.SetScreenshotHandler(func(path *string) { s.state.publishScreenshotCaptured(s.events, path) })
	c.SetSwitchToggleHandler(s.handleSwitchToggle)
	c.SetSuspendHandler(func() {
		go func() {
			if err := session.Suspend(); err != nil {
				os.Stderr.WriteString("sysc-compositor: " + err.Error() + "\n")
			}
		}()
	})
	return s, nil
}

// activationToken is the token a user's spawn carries, so that the window it
// opens takes the focus. It runs on the compositor thread. The command still
// starts without one.
func (s *Server) activationToken() string {
	token, err := s.c.CreateActivationToken()
	if err != nil {
		os.Stderr.WriteString("sysc-compositor: activation token: " + err.Error() + "\n")
	}
	return token
}

func (s *Server) configureX11() {
	if s.satellite != nil {
		s.satellite.SetPath(s.cfg.XwaylandSatellite.Path)
		return
	}
	if s.cfg.XwaylandSatellite.Off {
		return
	}
	var err error
	// ponytail: the first support probe blocks for at most 3s. If reload
	// stutter is observed, move the probe into the existing reload worker.
	s.satellite, err = x11.Open(s.cfg.XwaylandSatellite.Path, s.c.SocketName())
	if err != nil {
		os.Stderr.WriteString("sysc-compositor: " + err.Error() + "; X11 unavailable\n")
	}
}

// Display is this server's X11 display, never the surrounding session's.
func (s *Server) Display() string {
	if s.satellite == nil || s.cfg.XwaylandSatellite.Off {
		return ""
	}
	return s.satellite.Display()
}

// refreshNiriState copies wlroots state on its owner thread before publishing
// it to IPC readers.
func (s *Server) refreshNiriState() {
	before := s.state.snapshot()
	outputs := make(map[string]ipc.Output)
	var focused *ipc.Output
	for _, output := range s.c.OutputSnapshot() {
		value := toNiriOutput(output)
		outputs[value.Name] = value
	}
	model := s.c.WorkspaceSnapshot()
	focusedName := model.FocusedOutput
	if _, connected := outputs[focusedName]; !connected {
		focusedName = s.c.FocusedOutputName()
	}
	if output, connected := outputs[focusedName]; connected {
		copy := output
		focused = &copy
	}
	workspaces := toNiriWorkspaces(model)
	if s.announcer != nil {
		if text, ok := workspaceAnnouncement(workspaces, &s.a11yWorkspace); ok {
			s.announcer.Announce(text)
		}
	}
	layers := s.c.LayerSnapshot()
	wireLayers := make([]ipc.LayerSurface, len(layers))
	for i, layer := range layers {
		wireLayers[i] = toNiriLayer(layer)
	}
	var keyboardLayouts *ipc.KeyboardLayouts
	if layouts := s.c.KeyboardLayoutsSnapshot(); layouts != nil {
		keyboardLayouts = &ipc.KeyboardLayouts{Names: layouts.Names, CurrentIdx: layouts.CurrentIdx}
	}
	windowInfo := make(map[uint64]wlr.WindowInfo)
	for _, window := range s.c.Windows() {
		windowInfo[window.ID] = window
	}
	windows := make([]ipc.Window, 0, len(model.Windows))
	for _, tile := range model.Windows {
		window, exists := windowInfo[tile.ID]
		if !exists {
			continue
		}
		outputName := niriWindowOutputName(tile.Output, focusedName, outputs)
		output, connected := outputs[outputName]
		if !connected && tile.Output != "" {
			continue
		}
		windows = append(windows, toNiriWindow(window, tile, output))
	}
	for _, window := range s.c.Windows() {
		if window.InHiddenScratchpad {
			tile := wm.WindowSnapshot{ID: window.ID, Tile: layout.Placement{Floating: true,
				X: window.X, Y: window.Y, Width: window.Width, Height: window.Height}}
			windows = append(windows, toNiriWindow(window, tile, ipc.Output{}))
		}
	}
	s.state.replace(niriSnapshot{
		outputs: outputs, windows: windows, layers: wireLayers,
		workspaces: workspaces, keyboardLayouts: keyboardLayouts, focusedOutput: focused,
		overviewOpen: model.OverviewOpen, casts: s.c.CastSnapshot(),
	})
	s.events.publish(eventStreamChanges(before, s.state.snapshot()))
	if s.portal != nil {
		s.portal.Update(outputs, windows)
	}
}

// niriWindowOutputName keeps mapped windows in IPC when their center moves
// outside every output. M4 has no independent workspace placement, so the
// focused output is the available fallback until M5 adds it.
func niriWindowOutputName(windowOutput, focusedOutput string, outputs map[string]ipc.Output) string {
	if _, connected := outputs[windowOutput]; connected {
		return windowOutput
	}
	if _, connected := outputs[focusedOutput]; connected {
		return focusedOutput
	}
	return ""
}

func (s *Server) startNiri() error {
	path, err := ipcSocketPath(os.Getenv("XDG_RUNTIME_DIR"), s.c.SocketName(), os.Getpid())
	if err != nil {
		return err
	}
	if s.niri, err = unixsock.Listen(path); err != nil {
		return err
	}
	return nil
}

// NiriSocket is the niri-ipc socket, or empty when it did not start.
func (s *Server) NiriSocket() string {
	if s.niri == nil {
		return ""
	}
	return s.niri.Path()
}

func (s *Server) startControl() error {
	path, err := control.SocketPath(os.Getenv("XDG_RUNTIME_DIR"), s.c.SocketName())
	if err != nil {
		return err
	}
	seat := controlSeat{c: s.c, stopping: s.stopping}
	ctl, err := control.Listen(path, control.NewDispatcher(seat))
	if err != nil {
		return err
	}
	s.ctl, s.ctlPath = ctl, path
	return nil
}

// ControlPath is the control socket, or empty when it did not start.
func (s *Server) ControlPath() string { return s.ctlPath }

// SocketName is the nested Wayland socket clients connect to.
func (s *Server) SocketName() string { return s.c.SocketName() }

// Run blocks until Terminate is called.
func (s *Server) Run() error {
	if s.c == nil {
		return errors.New("server already destroyed")
	}
	if s.ctl != nil {
		go s.ctl.Serve()
	}
	if s.niri != nil {
		h := niriHandler{
			screenTransition: func(delay *uint16) error {
				return (controlSeat{c: s.c, stopping: s.stopping}).call(func() error { return s.c.DoScreenTransition(delay) })
			},
			virtualOutput: func(action ipc.Action) error {
				return (controlSeat{c: s.c, stopping: s.stopping}).call(func() error {
					if action.Name == "RemoveVirtualOutput" {
						return s.c.RemoveVirtualOutput(action.VirtualOutput.Name)
					}
					return s.c.CreateVirtualOutput(action.VirtualOutput)
				})
			},
			pickWindow: s.ipcPickWindow,
			pickColor:  s.ipcPickColor,
			configureOutput: func(request ipc.OutputRequest) (string, error) {
				var result string
				err := (controlSeat{c: s.c, stopping: s.stopping}).call(func() error {
					var err error
					result, err = s.c.ConfigureOutput(request)
					return err
				})
				if err != nil {
					return "", err
				}
				return result, nil
			},
			quit:  func(skip bool) { _ = s.c.Post(func() { s.c.Quit(skip) }) },
			spawn: s.spawn, snapshot: s.state.snapshot,
			activationToken: func() string {
				var token string
				if err := (controlSeat{c: s.c, stopping: s.stopping}).call(func() error {
					token = s.activationToken()
					return nil
				}); err != nil {
					return ""
				}
				return token
			},
			stream: func(conn net.Conn) { s.state.serveEventStream(s.events, conn) },
			postAction: func(action ipc.Action, workspaceID uint64) error {
				return s.c.Post(func() {
					defer s.c.WarpAfterAction(action.Name)()
					index := 0
					if action.Index != nil {
						index = int(min(*action.Index, math.MaxInt32))
					}
					if s.c.NavigationAction(action.Name, index, workspaceID) {
						return
					}
					switch action.Name {
					case "LoadConfigFile":
						s.requestConfigReload(action.ConfigPath)
					case "SwitchLayout":
						s.c.SwitchLayout(action.Layout, action.LayoutIndex)
					case "ToggleOverview":
						s.c.ToggleOverview()
					case "ShowHotkeyOverlay":
						s.c.ShowHotkeyOverlay()
					case "ToggleKeyboardShortcutsInhibit":
						s.c.ToggleKeyboardShortcutsInhibit()
					case "ScreenshotScreen":
						path := ""
						if action.Path != nil {
							path = *action.Path
						}
						if err := s.c.ScreenshotScreen(action.WriteToDisk, action.ShowPointer, path); err != nil {
							os.Stderr.WriteString("sysc-compositor: ScreenshotScreen: " + err.Error() + "\n")
						}
					case "Screenshot":
						path := ""
						if action.Path != nil {
							path = *action.Path
						}
						if err := s.c.Screenshot(action.ShowPointer, path); err != nil {
							os.Stderr.WriteString("sysc-compositor: Screenshot: " + err.Error() + "\n")
						}
					case "ScreenshotWindow":
						path := ""
						if action.Path != nil {
							path = *action.Path
						}
						if err := s.c.ScreenshotWindow(action.WindowID, action.WriteToDisk, action.ShowPointer, path); err != nil {
							os.Stderr.WriteString("sysc-compositor: ScreenshotWindow: " + err.Error() + "\n")
						}
					case "PowerOffMonitors":
						if err := s.c.PowerOffMonitors(); err != nil {
							os.Stderr.WriteString("sysc-compositor: PowerOffMonitors: " + err.Error() + "\n")
						}
					case "PowerOnMonitors":
						if err := s.c.PowerOnMonitors(); err != nil {
							os.Stderr.WriteString("sysc-compositor: PowerOnMonitors: " + err.Error() + "\n")
						}
					case "OpenOverview":
						s.c.OpenOverview()
					case "SetDynamicCastWindow":
						s.c.SetDynamicCastWindow(action.WindowID)
					case "SwitchMode":
						s.c.SwitchMode(action.Mode)
					case "SetWorkspaceLayout":
						s.c.SetWorkspaceLayout(action.Layouts)
					case "SetMasterCount":
						s.c.SetMasterCount(action.Count, action.Relative)
					case "MoveWindowToScratchpad", "ToggleScratchpad":
						name := ""
						if action.Scratchpad != nil {
							name = *action.Scratchpad
						}
						if action.Name == "ToggleScratchpad" {
							s.c.ToggleScratchpad(name)
						} else {
							s.c.MoveWindowToScratchpad(action.WindowID, name)
						}
					case "SetDynamicCastMonitor":
						s.c.SetDynamicCastMonitor(action.CastOutput)
					case "ClearDynamicCastTarget":
						s.c.ClearDynamicCastTarget()
					case "StopCast":
						s.c.StopCast(action.SessionID)
					case "CloseOverview":
						s.c.CloseOverview()
					case "FocusWindow":
						if action.WindowID != nil {
							s.c.FocusWindow(*action.WindowID)
						}
					case "CloseWindow":
						s.c.CloseWindow(action.WindowID)
					case "FocusWorkspace":
						s.c.FocusWorkspaceID(workspaceID)
					case "FocusWindowInColumn":
						if action.ColumnIndex != nil {
							s.c.FocusWindowInColumn(*action.ColumnIndex)
						}
					case "FocusWindowDown":
						s.c.FocusWindowDown()
					case "FocusWindowUp":
						s.c.FocusWindowUp()
					case "MoveWindowDown":
						s.c.MoveWindowDown()
					case "MoveWindowUp":
						s.c.MoveWindowUp()
					case "FocusColumnLeft":
						s.c.FocusColumnLeft()
					case "FocusColumnRight":
						s.c.FocusColumnRight()
					case "FocusWindowPrevious":
						s.c.FocusWindowPrevious()
					case "FocusColumnFirst":
						s.c.FocusColumnFirst()
					case "FocusColumnLast":
						s.c.FocusColumnLast()
					case "MoveColumnLeft":
						s.c.MoveColumnLeft()
					case "MoveColumnRight":
						s.c.MoveColumnRight()
					case "MoveColumnToFirst":
						s.c.MoveColumnToFirst()
					case "MoveColumnToLast":
						s.c.MoveColumnToLast()
					case "ConsumeWindowIntoColumn":
						s.c.ConsumeWindowIntoColumn()
					case "ExpelWindowFromColumn":
						s.c.ExpelWindowFromColumn()
					case "ConsumeOrExpelWindowLeft":
						s.c.ConsumeOrExpelWindowLeft(action.WindowID)
					case "ConsumeOrExpelWindowRight":
						s.c.ConsumeOrExpelWindowRight(action.WindowID)
					case "ToggleColumnTabbedDisplay":
						s.c.ToggleColumnTabbedDisplay()
					case "CenterWindow":
						s.c.CenterWindow(action.WindowID)
					case "SetWindowWidth":
						if action.Size != nil {
							s.c.SetWindowWidth(action.WindowID, layoutSizeChange(*action.Size))
						}
					case "SwitchPresetWindowWidth":
						s.c.SwitchPresetWindowWidth(action.WindowID, false)
					case "SwitchPresetWindowWidthBack":
						s.c.SwitchPresetWindowWidth(action.WindowID, true)
					case "ToggleWindowRuleOpacity":
						s.c.ToggleWindowRuleOpacity(action.WindowID)
					case "CenterColumn":
						s.c.CenterColumn()
					case "CenterVisibleColumns":
						s.c.CenterVisibleColumns()
					case "ExpandColumnToAvailableWidth":
						s.c.ExpandColumnToAvailableWidth()
					case "MaximizeColumn":
						s.c.ToggleMaximizeColumn()
					case "SwitchPresetColumnWidth":
						s.c.SwitchPresetColumnWidth(false)
					case "SwitchPresetColumnWidthBack":
						s.c.SwitchPresetColumnWidth(true)
					case "SetColumnWidth":
						if action.Size != nil {
							s.c.SetColumnWidth(layoutSizeChange(*action.Size))
						}
					case "MaximizeWindowToEdges":
						s.c.MaximizeWindowToEdges(action.WindowID)
					case "ResetWindowHeight":
						s.c.ResetWindowHeight(action.WindowID)
					case "SwitchPresetWindowHeight":
						s.c.SwitchPresetWindowHeight(action.WindowID, false)
					case "SwitchPresetWindowHeightBack":
						s.c.SwitchPresetWindowHeight(action.WindowID, true)
					case "SetWindowHeight":
						if action.Size != nil {
							s.c.SetWindowHeight(action.WindowID, layoutSizeChange(*action.Size))
						}
					case "SetColumnDisplay":
						display := layout.ColumnDisplayNormal
						if action.ColumnDisplay == "Tabbed" {
							display = layout.ColumnDisplayTabbed
						}
						s.c.SetColumnDisplay(display)
					case "FullscreenWindow":
						s.c.ToggleFullscreenWindow(action.WindowID)
					case "SetWindowFullscreen", "UnsetWindowFullscreen":
						s.c.SetWindowFullscreenFor(action.WindowID, action.Name == "SetWindowFullscreen")
					case "SetWindowMaximizedToEdges", "UnsetWindowMaximizedToEdges":
						s.c.SetWindowMaximizedToEdgesFor(action.WindowID, action.Name == "SetWindowMaximizedToEdges")
					case "SetWindowedFullscreen", "UnsetWindowedFullscreen":
						s.c.SetWindowedFullscreenFor(action.WindowID, action.Name == "SetWindowedFullscreen")
					case "FocusPanelNext", "FocusPanelPrevious":
						s.c.FocusPanel(action.Name == "FocusPanelNext")
					case "ToggleTouchpad":
						s.c.ToggleTouchpad()
					case "ToggleWindowedFullscreen":
						s.c.ToggleWindowedFullscreenWindow(action.WindowID)
					case "ToggleWindowPinned":
						s.c.ToggleWindowPinned(action.WindowID)
					case "ToggleWindowFloating":
						s.c.ToggleWindowFloatingFor(action.WindowID)
					case "MoveWindowToFloating":
						s.c.SetWindowFloatingFor(action.WindowID, true)
					case "MoveWindowToTiling":
						s.c.SetWindowFloatingFor(action.WindowID, false)
					case "FocusFloating":
						s.c.FocusFloating()
					case "FocusTiling":
						s.c.FocusTiling()
					case "SwitchFocusBetweenFloatingAndTiling":
						s.c.SwitchFocusFloatingAndTiling()
					case "MoveFloatingWindow":
						s.c.MoveFloatingWindow(action.WindowID,
							layout.PositionChange{Kind: layout.PositionChangeKind(action.X.Kind), Value: action.X.Value},
							layout.PositionChange{Kind: layout.PositionChangeKind(action.Y.Kind), Value: action.Y.Value},
						)
					case "ToggleWindowUrgent":
						if action.WindowID != nil {
							s.c.ToggleWindowUrgent(*action.WindowID)
						}
					case "SetWindowUrgent", "UnsetWindowUrgent":
						if action.WindowID != nil {
							s.c.SetWindowUrgent(*action.WindowID, action.Name == "SetWindowUrgent")
						}
					case "SetWorkspaceName":
						if action.WorkspaceName != nil {
							s.c.SetWorkspaceName(workspaceID, *action.WorkspaceName)
						}
					case "UnsetWorkspaceName":
						s.c.UnsetWorkspaceName(workspaceID)
					case "MoveWindowToWorkspace":
						s.c.MoveWindowToWorkspace(action.WindowID, workspaceID, action.Focus != nil && *action.Focus)
					case "MoveColumnToWorkspace":
						s.c.MoveColumnToWorkspace(workspaceID, action.Focus != nil && *action.Focus)
					case "MoveWindowToNewWorkspaceBelow", "MoveWindowToNewWorkspaceAbove", "MoveColumnToNewWorkspaceBelow", "MoveColumnToNewWorkspaceAbove":
						s.c.MoveToNewWorkspace(workspaceID, strings.Contains(action.Name, "Column"),
							strings.HasSuffix(action.Name, "Below"), action.Focus == nil || *action.Focus)
					case "MoveWindowToWorkspaceDown":
						s.c.MoveWindowToWorkspaceDown(action.Focus != nil && *action.Focus)
					case "MoveWindowToWorkspaceUp":
						s.c.MoveWindowToWorkspaceUp(action.Focus != nil && *action.Focus)
					case "MoveColumnToWorkspaceDown":
						s.c.MoveColumnToWorkspaceDown(action.Focus != nil && *action.Focus)
					case "MoveColumnToWorkspaceUp":
						s.c.MoveColumnToWorkspaceUp(action.Focus != nil && *action.Focus)
					case "MoveWorkspaceToMonitor":
						s.c.MoveWorkspaceToOutput(workspaceID, action.Output)
					case "MoveWorkspaceToMonitorLeft":
						s.c.MoveWorkspaceToMonitorDirection("left")
					case "MoveWorkspaceToMonitorRight":
						s.c.MoveWorkspaceToMonitorDirection("right")
					case "MoveWorkspaceToMonitorUp":
						s.c.MoveWorkspaceToMonitorDirection("up")
					case "MoveWorkspaceToMonitorDown":
						s.c.MoveWorkspaceToMonitorDirection("down")
					case "MoveWorkspaceToMonitorPrevious":
						s.c.MoveWorkspaceToMonitorDirection("previous")
					case "MoveWorkspaceToMonitorNext":
						s.c.MoveWorkspaceToMonitorDirection("next")
					case "MoveWindowToMonitor":
						s.c.MoveWindowToMonitor(action.WindowID, action.Output)
					case "MoveColumnToMonitor":
						s.c.MoveColumnToMonitor(action.Output)
					case "MoveWindowToMonitorLeft":
						s.c.MoveWindowToMonitorDirection(nil, "left")
					case "MoveWindowToMonitorRight":
						s.c.MoveWindowToMonitorDirection(nil, "right")
					case "MoveWindowToMonitorUp":
						s.c.MoveWindowToMonitorDirection(nil, "up")
					case "MoveWindowToMonitorDown":
						s.c.MoveWindowToMonitorDirection(nil, "down")
					case "MoveWindowToMonitorPrevious":
						s.c.MoveWindowToMonitorDirection(nil, "previous")
					case "MoveWindowToMonitorNext":
						s.c.MoveWindowToMonitorDirection(nil, "next")
					case "MoveColumnToMonitorLeft":
						s.c.MoveColumnToMonitorDirection("left")
					case "MoveColumnToMonitorRight":
						s.c.MoveColumnToMonitorDirection("right")
					case "MoveColumnToMonitorUp":
						s.c.MoveColumnToMonitorDirection("up")
					case "MoveColumnToMonitorDown":
						s.c.MoveColumnToMonitorDirection("down")
					case "MoveColumnToMonitorPrevious":
						s.c.MoveColumnToMonitorDirection("previous")
					case "MoveColumnToMonitorNext":
						s.c.MoveColumnToMonitorDirection("next")
					case "FocusMonitor":
						s.c.FocusMonitor(action.Output)
					case "FocusMonitorLeft":
						s.c.FocusMonitorDirection("left")
					case "FocusMonitorRight":
						s.c.FocusMonitorDirection("right")
					case "FocusMonitorUp":
						s.c.FocusMonitorDirection("up")
					case "FocusMonitorDown":
						s.c.FocusMonitorDirection("down")
					case "FocusMonitorPrevious":
						s.c.FocusMonitorDirection("previous")
					case "FocusMonitorNext":
						s.c.FocusMonitorDirection("next")
					}
				})
			},
		}
		go s.niri.Serve(h.serve)
	}
	s.startConfigWatcher()
	if len(s.startupCommand) > 0 {
		s.startup(s.spawn.spawn(s.startupCommand, ""))
	}
	// Niri runs spawn-at-startup, then spawn-sh-at-startup (src/main.rs).
	for _, argv := range s.cfg.SpawnAtStartup {
		s.startup(s.spawn.spawn(argv, ""))
	}
	for _, command := range s.cfg.SpawnShAtStartup {
		s.startup(s.spawn.spawnSh(command, ""))
	}
	return s.c.Run()
}

func (s *Server) startup(err error) {
	if err != nil {
		os.Stderr.WriteString("sysc-compositor: spawn at startup: " + err.Error() + "\n")
	}
}

// SetStartupCommand sets a command to run once Run starts. Call it before Run.
func (s *Server) SetStartupCommand(argv []string) { s.startupCommand = argv }

// Terminate is the only method safe to call off the compositor thread.
func (s *Server) Terminate() { s.c.Terminate() }

// Destroy releases the compositor and every listener it owns.
func (s *Server) Destroy() {
	s.stopConfigWatcher()
	if s.satellite != nil {
		s.satellite.Close()
		s.satellite = nil
	}
	if s.portal != nil {
		s.portal.Close()
		s.portal = nil
	}
	if s.screenSaver != nil {
		s.screenSaver.Close()
		s.screenSaver = nil
	}
	if s.announcer != nil {
		s.c.SetAnnouncer(nil)
		s.announcer.Close()
		s.announcer = nil
	}
	if s.keyMonitor != nil {
		s.c.SetKeyboardMonitor(nil)
		s.keyMonitor.Close()
		s.keyMonitor = nil
	}
	if s.shortcuts != nil {
		s.c.SetGlobalShortcutHandler(nil)
		s.shortcuts.Close()
		s.shortcuts = nil
	}
	if s.powerKeyLock != nil {
		_ = s.powerKeyLock.Close()
		s.powerKeyLock = nil
	}
	if s.sessionDBus != nil {
		s.sessionDBus.Close()
		s.sessionDBus = nil
	}
	if s.events != nil {
		// EventStream handlers outlive the request half-close. Stop them before
		// the Unix listener waits for its accepted connections to return. A
		// closed hub refuses new streams, and a reload's late events are dropped.
		s.events.close()
	}
	if s.niri != nil {
		_ = s.niri.Close()
		s.niri = nil
	}
	s.reloadMu.Lock()
	s.destroying = true
	s.reloadMu.Unlock()
	s.reloadWG.Wait()
	if s.ctl != nil {
		// Unblock connections waiting on posted work before closing them:
		// once the loop has stopped, that work never runs.
		close(s.stopping)
		_ = s.ctl.Close()
		s.ctl = nil
	}
	if s.c != nil {
		s.c.Destroy()
		s.c = nil
	}
}
