package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/ipc"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

// ipcSocketPath is where Niri puts its socket (src/ipc/server.rs:81).
func ipcSocketPath(runtimeDir, display string, pid int) (string, error) {
	if !filepath.IsAbs(runtimeDir) {
		return "", errors.New("server: XDG_RUNTIME_DIR must be an absolute path")
	}
	return filepath.Join(runtimeDir, fmt.Sprintf("sysc-compositor.%s.%d.sock", display, pid)), nil
}

// version is the release a packaged build carries, set by the Makefile with
// -ldflags "-X …/internal/server.version=…". A tarball build has no VCS
// stamp, so without it the build info says only "(devel)".
var version string

// Version is what the Version request answers: ours, and the wire it speaks.
func Version() string {
	if version != "" {
		return "sysc-compositor " + version + " (niri-ipc 26.4.0)"
	}
	v := "(devel)"
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Version != "" {
			v = info.Main.Version
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				v += " " + s.Value[:7]
			}
		}
	}
	return "sysc-compositor " + v + " (niri-ipc 26.4.0)"
}

// niriHandler answers the niri-ipc requests M2 builds; every other request
// and action decodes and replies that it is not built yet.
type niriHandler struct {
	// conn is the client's connection; a picker watches it for the client
	// going away while it waits.
	conn             *net.UnixConn
	pickWindow       func(context.Context) (*ipc.Window, error)
	pickColor        func(context.Context) ([3]float64, error)
	screenTransition func(*uint16) error
	virtualOutput    func(ipc.Action) error
	// quit runs Niri's Quit after the reply is written: the exit dialog
	// asks first unless skipConfirmation is set.
	quit            func(skipConfirmation bool)
	spawn           spawner
	activationToken func() string
	snapshot        func() niriSnapshot
	stream          func(net.Conn)
	postAction      func(ipc.Action, uint64) error
	configureOutput func(ipc.OutputRequest) (string, error)
}

func (h niriHandler) token() string {
	if h.activationToken == nil {
		return ""
	}
	return h.activationToken()
}

// niriSnapshot contains only plain Go wire data, never wlroots objects.
type niriSnapshot struct {
	outputs          map[string]ipc.Output
	workspaces       []ipc.Workspace
	windows          []ipc.Window
	layers           []ipc.LayerSurface
	casts            []ipc.Cast
	keyboardLayouts  *ipc.KeyboardLayouts
	focusedOutput    *ipc.Output
	overviewOpen     bool
	configLoadFailed bool
}

// niriState publishes immutable Go snapshots to IPC goroutines. replace is
// called on the compositor thread; readers never touch wlroots objects.
type niriState struct {
	mu      sync.RWMutex
	current niriSnapshot
}

func newNiriState(configLoadFailed bool) *niriState {
	current := emptyNiriSnapshot()
	current.configLoadFailed = configLoadFailed
	return &niriState{current: current}
}

func emptyNiriSnapshot() niriSnapshot {
	return niriSnapshot{
		outputs:    map[string]ipc.Output{},
		workspaces: []ipc.Workspace{},
		windows:    []ipc.Window{},
		layers:     []ipc.LayerSurface{},
		casts:      []ipc.Cast{},
	}
}

// replace commits a complete compositor snapshot. Workspace identity and
// lifetime belong to the window manager model, not this IPC copy.
func (s *niriState) replace(next niriSnapshot) {
	if next.outputs == nil {
		next.outputs = map[string]ipc.Output{}
	}
	if next.windows == nil {
		next.windows = []ipc.Window{}
	}
	if next.workspaces == nil {
		next.workspaces = []ipc.Workspace{}
	}
	if next.layers == nil {
		next.layers = []ipc.LayerSurface{}
	}
	if next.casts == nil {
		next.casts = []ipc.Cast{}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	next.configLoadFailed = s.current.configLoadFailed
	focusedName := ""
	if next.focusedOutput != nil {
		focusedName = next.focusedOutput.Name
	}
	if _, connected := next.outputs[focusedName]; !connected {
		next.focusedOutput = nil
	}
	s.current = cloneNiriSnapshot(next)
}

func (s *niriState) snapshot() niriSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneNiriSnapshot(s.current)
}

func cloneNiriSnapshot(current niriSnapshot) niriSnapshot {
	state := current
	state.outputs = make(map[string]ipc.Output, len(current.outputs))
	for name, output := range current.outputs {
		state.outputs[name] = cloneNiriOutput(output)
	}
	state.workspaces = slices.Clone(current.workspaces)
	for i := range state.workspaces {
		state.workspaces[i].Name = clonePointer(state.workspaces[i].Name)
		state.workspaces[i].Output = clonePointer(state.workspaces[i].Output)
		state.workspaces[i].ActiveWindowID = clonePointer(state.workspaces[i].ActiveWindowID)
	}
	state.windows = slices.Clone(current.windows)
	for i := range state.windows {
		window := &state.windows[i]
		window.Title = clonePointer(window.Title)
		window.AppID = clonePointer(window.AppID)
		window.PID = clonePointer(window.PID)
		window.WorkspaceID = clonePointer(window.WorkspaceID)
		window.Layout.PosInScrollingLayout = clonePointer(window.Layout.PosInScrollingLayout)
		window.Layout.TilePosInWorkspaceView = clonePointer(window.Layout.TilePosInWorkspaceView)
		window.FocusTimestamp = clonePointer(window.FocusTimestamp)
	}
	state.layers = slices.Clone(current.layers)
	state.casts = slices.Clone(current.casts)
	for i := range state.casts {
		cast := &state.casts[i]
		cast.Target.Output = clonePointer(cast.Target.Output)
		cast.Target.WindowID = clonePointer(cast.Target.WindowID)
		cast.PID = clonePointer(cast.PID)
		cast.PWNodeID = clonePointer(cast.PWNodeID)
	}
	if current.keyboardLayouts != nil {
		layouts := *current.keyboardLayouts
		layouts.Names = slices.Clone(current.keyboardLayouts.Names)
		state.keyboardLayouts = &layouts
	}
	if current.focusedOutput != nil {
		focused := cloneNiriOutput(*current.focusedOutput)
		state.focusedOutput = &focused
	}
	return state
}

func cloneNiriOutput(output ipc.Output) ipc.Output {
	output.Serial = clonePointer(output.Serial)
	output.PhysicalSize = clonePointer(output.PhysicalSize)
	output.Modes = slices.Clone(output.Modes)
	output.CurrentMode = clonePointer(output.CurrentMode)
	output.Logical = clonePointer(output.Logical)
	return output
}

func clonePointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func (h niriHandler) currentState() niriSnapshot {
	if h.snapshot != nil {
		return h.snapshot()
	}
	return emptyNiriSnapshot()
}

func toNiriOutput(output wlr.OutputSnapshot) ipc.Output {
	modes := make([]ipc.Mode, len(output.Modes))
	for i, mode := range output.Modes {
		modes[i] = ipc.Mode{
			Width: mode.Width, Height: mode.Height, RefreshRate: mode.RefreshRate,
			IsPreferred: mode.Preferred,
		}
	}
	var logical *ipc.LogicalOutput
	if output.Logical != nil {
		logical = &ipc.LogicalOutput{
			X: output.Logical.X, Y: output.Logical.Y,
			Width: output.Logical.Width, Height: output.Logical.Height,
			Scale: output.Logical.Scale, Transform: niriTransform(output.Logical.Transform),
		}
	}
	hdr := &ipc.OutputHDR{Supported: output.HDR.Supported, Enabled: output.HDR.Enabled,
		Mode: output.HDR.Mode.String(), Modes: []string{config.HDROff.String(), config.HDROn.String(), config.HDRAuto.String()},
		SDRWhite: output.HDR.SDRWhite}
	if output.HDR.Note != "" {
		hdr.Note = &output.HDR.Note
	}
	return ipc.Output{
		Name: output.Name, Make: output.Make, Model: output.Model,
		Serial: output.Serial, PhysicalSize: output.PhysicalSize,
		Modes: modes, CurrentMode: output.CurrentMode, IsCustomMode: output.IsCustomMode,
		VrrSupported: output.VRRSupported, VrrEnabled: output.VRREnabled, Logical: logical, HDR: hdr,
	}
}

func toNiriWindow(window wlr.WindowInfo, tile wm.WindowSnapshot, output ipc.Output) ipc.Window {
	result := ipc.Window{
		ID: window.ID, Title: clonePointer(window.Title), AppID: clonePointer(window.AppID),
		IsFocused: window.IsFocused, IsFloating: tile.Tile.Floating,
		IsUrgent: tile.IsUrgent, IsFullscreen: tile.Fullscreen, IsPinned: tile.Pinned,
		Layout: ipc.WindowLayout{
			TileSize:   [2]float64{float64(tile.Tile.Width), float64(tile.Tile.Height)},
			WindowSize: [2]int32{int32(window.Width), int32(window.Height)},
		},
	}
	if tile.WorkspaceID != 0 { // else a scratchpad hides it
		result.WorkspaceID = &tile.WorkspaceID
	}
	if !tile.Tile.Floating {
		position := [2]uint32{tile.Column + 1, tile.Tile.Tile + 1}
		result.Layout.PosInScrollingLayout = &position
	}
	if window.PID > 0 {
		pid := int32(window.PID)
		result.PID = &pid
	}
	position := [2]float64{float64(tile.Tile.X), float64(tile.Tile.Y)}
	if output.Logical != nil {
		position[0] -= float64(output.Logical.X)
		position[1] -= float64(output.Logical.Y)
	}
	result.Layout.TilePosInWorkspaceView = &position
	result.Layout.WindowOffsetInTile = [2]float64{
		float64(window.X - tile.Tile.X), float64(window.Y - tile.Tile.Y),
	}
	if window.HasFocusTimestamp {
		result.FocusTimestamp = &ipc.Timestamp{
			Secs:  uint64(window.FocusTimestamp / time.Second),
			Nanos: uint32(window.FocusTimestamp % time.Second),
		}
	}
	return result
}

func toNiriWorkspaces(model wm.Snapshot) []ipc.Workspace {
	workspaces := make([]ipc.Workspace, 0, len(model.Workspaces))
	for _, workspace := range model.Workspaces {
		var output *string
		if workspace.Output != "" {
			name := workspace.Output
			output = &name
		}
		workspaces = append(workspaces, ipc.Workspace{
			ID: workspace.ID, Idx: workspace.Index, Name: clonePointer(workspace.Name), Output: output,
			IsUrgent: workspace.IsUrgent, IsActive: workspace.IsActive, IsFocused: workspace.IsFocused,
			ActiveWindowID: clonePointer(workspace.ActiveWindowID),
		})
	}
	return workspaces
}

func niriTransform(transform uint32) ipc.Transform {
	switch transform {
	case 1:
		return ipc.Transform90
	case 2:
		return ipc.Transform180
	case 3:
		return ipc.Transform270
	case 4:
		return ipc.TransformFlipped
	case 5:
		return ipc.TransformFlipped90
	case 6:
		return ipc.TransformFlipped180
	case 7:
		return ipc.TransformFlipped270
	default:
		return ipc.TransformNormal
	}
}

func toNiriLayer(layer wlr.LayerSnapshot) ipc.LayerSurface {
	kind := ipc.LayerOverlay
	switch layer.Layer {
	case wlr.LayerBackgroundKind:
		kind = ipc.LayerBackground
	case wlr.LayerBottomKind:
		kind = ipc.LayerBottom
	case wlr.LayerTopKind:
		kind = ipc.LayerTop
	}
	keyboard := ipc.LayerKeyboardNone
	switch layer.KeyboardInteractivity {
	case wlr.LayerKeyboardExclusiveMode:
		keyboard = ipc.LayerKeyboardExclusive
	case wlr.LayerKeyboardOnDemandMode:
		keyboard = ipc.LayerKeyboardOnDemand
	}
	return ipc.LayerSurface{
		Namespace: layer.Namespace, Output: layer.Output, Layer: kind,
		KeyboardInteractivity: keyboard,
	}
}

func (h niriHandler) handle(r ipc.Request) (ipc.Reply, func()) {
	switch r.Name {
	case "PickWindow", "PickColor":
		ctx := context.Background()
		if h.conn != nil {
			var cancel context.CancelFunc
			ctx, cancel = unixConnectionContext(h.conn)
			defer cancel()
		}
		if r.Name == "PickWindow" && h.pickWindow != nil {
			window, err := h.pickWindow(ctx)
			if err != nil {
				return ipc.Reply{Err: err.Error()}, nil
			}
			return ipc.Reply{Ok: ipc.SuccessValue("PickedWindow", window)}, nil
		}
		if r.Name == "PickColor" && h.pickColor != nil {
			rgb, err := h.pickColor(ctx)
			if err != nil {
				return ipc.Reply{Err: err.Error()}, nil
			}
			return ipc.Reply{Ok: ipc.SuccessValue("PickedColor", struct {
				RGB [3]float64 `json:"rgb"`
			}{rgb})}, nil
		}
		return ipc.Unimplemented(r.Name), nil
	case "Output":
		if r.Output == nil || h.configureOutput == nil {
			return ipc.Unimplemented("Output"), nil
		}
		result, err := h.configureOutput(*r.Output)
		if err != nil {
			return ipc.Reply{Err: err.Error()}, nil
		}
		return ipc.Reply{Ok: ipc.SuccessValue("OutputConfigChanged", result)}, nil
	case "Version":
		return ipc.Reply{Ok: ipc.VersionResponse(Version())}, nil
	case "ReturnError":
		// Niri's own string (src/ipc/server.rs:273).
		return ipc.Reply{Err: "example compositor error"}, nil
	case "Outputs":
		outputs := h.currentState().outputs
		if outputs == nil {
			outputs = map[string]ipc.Output{}
		}
		return ipc.Reply{Ok: ipc.SuccessValue("Outputs", outputs)}, nil
	case "Workspaces":
		workspaces := h.currentState().workspaces
		if workspaces == nil {
			workspaces = []ipc.Workspace{}
		}
		return ipc.Reply{Ok: ipc.SuccessValue("Workspaces", workspaces)}, nil
	case "Windows":
		windows := h.currentState().windows
		if windows == nil {
			windows = []ipc.Window{}
		}
		return ipc.Reply{Ok: ipc.SuccessValue("Windows", windows)}, nil
	case "Layers":
		layers := h.currentState().layers
		if layers == nil {
			layers = []ipc.LayerSurface{}
		}
		return ipc.Reply{Ok: ipc.SuccessValue("Layers", layers)}, nil
	case "Casts":
		casts := h.currentState().casts
		if casts == nil {
			casts = []ipc.Cast{}
		}
		return ipc.Reply{Ok: ipc.SuccessValue("Casts", casts)}, nil
	case "KeyboardLayouts":
		layouts := h.currentState().keyboardLayouts
		if layouts == nil {
			layouts = &ipc.KeyboardLayouts{Names: []string{}}
		}
		return ipc.Reply{Ok: ipc.SuccessValue("KeyboardLayouts", layouts)}, nil
	case "FocusedWindow":
		var focused *ipc.Window
		for _, window := range h.currentState().windows {
			if window.IsFocused {
				copy := window
				focused = &copy
				break
			}
		}
		return ipc.Reply{Ok: ipc.SuccessValue("FocusedWindow", focused)}, nil
	case "FocusedOutput":
		return ipc.Reply{Ok: ipc.SuccessValue("FocusedOutput", h.currentState().focusedOutput)}, nil
	case "OverviewState":
		return ipc.Reply{Ok: ipc.SuccessValue("OverviewState", ipc.OverviewState{IsOpen: h.currentState().overviewOpen})}, nil
	case "EventStream":
		return ipc.Reply{Ok: ipc.Handled}, nil
	case "Action":
		return h.action(*r.Action)
	}
	return ipc.Unimplemented(r.Name), nil
}

func (h niriHandler) action(a ipc.Action) (ipc.Reply, func()) {
	var err error
	switch a.Name {
	case "DoScreenTransition":
		if h.screenTransition == nil {
			return ipc.Unimplemented(a.Name), nil
		}
		if err := h.screenTransition(a.DelayMS); err != nil {
			return ipc.Reply{Err: err.Error()}, nil
		}
		return ipc.Reply{Ok: ipc.Handled}, nil
	case "CreateVirtualOutput", "RemoveVirtualOutput":
		if h.virtualOutput == nil {
			return ipc.Unimplemented(a.Name), nil
		}
		if err := h.virtualOutput(a); err != nil {
			return ipc.Reply{Err: err.Error()}, nil
		}
		return ipc.Reply{Ok: ipc.Handled}, nil
	case "LoadConfigFile":
		if a.ConfigPath != nil {
			if err := validateConfigPath(*a.ConfigPath); err != nil {
				return ipc.Reply{Err: err.Error()}, nil
			}
		}
		return h.windowAction(a, 0)
	case "Quit":
		// The reply goes out before the dialog opens or the shutdown starts.
		return ipc.Reply{Ok: ipc.Handled}, func() { h.quit(a.SkipConfirmation) }
	case "Spawn":
		err = h.spawn.spawn(a.Command, h.token())
	case "SpawnSh":
		err = h.spawn.spawnSh(a.ShellCommand, h.token())
	case "SwitchLayout":
		return h.windowAction(a, 0)
	case "ToggleOverview", "OpenOverview", "CloseOverview", "ToggleKeyboardShortcutsInhibit", "ScreenshotScreen",
		"ScreenshotWindow", "Screenshot", "ShowHotkeyOverlay",
		"PowerOffMonitors", "PowerOnMonitors", "SetDynamicCastWindow", "SetDynamicCastMonitor", "ClearDynamicCastTarget", "StopCast",
		"MoveWindowToScratchpad", "ToggleScratchpad", "SwitchMode", "SetWorkspaceLayout", "SetMasterCount":
		return h.windowAction(a, 0)
	case "FocusWindow", "CloseWindow",
		"FocusWindowInColumn", "FocusWindowDown", "FocusWindowUp", "FocusWindowPrevious",
		"MoveWindowDown", "MoveWindowUp", "FullscreenWindow", "ToggleWindowedFullscreen",
		"SetWindowFullscreen", "UnsetWindowFullscreen", "SetWindowMaximizedToEdges", "UnsetWindowMaximizedToEdges", "SetWindowedFullscreen", "UnsetWindowedFullscreen", "FocusPanelNext", "FocusPanelPrevious", "ToggleTouchpad",
		"FocusColumnLeft", "FocusColumnRight", "FocusColumnFirst", "FocusColumnLast",
		"MoveColumnLeft", "MoveColumnRight", "MoveColumnToFirst", "MoveColumnToLast",
		"ConsumeWindowIntoColumn", "ExpelWindowFromColumn", "ConsumeOrExpelWindowLeft", "ConsumeOrExpelWindowRight",
		"ToggleColumnTabbedDisplay", "SetColumnDisplay",
		"ToggleWindowFloating", "ToggleWindowPinned", "MoveWindowToFloating", "MoveWindowToTiling",
		"FocusFloating", "FocusTiling", "SwitchFocusBetweenFloatingAndTiling", "MoveFloatingWindow",
		"MoveWindowToMonitorLeft", "MoveWindowToMonitorRight", "MoveWindowToMonitorDown",
		"MoveWindowToMonitorUp", "MoveWindowToMonitorPrevious", "MoveWindowToMonitorNext", "MoveWindowToMonitor",
		"MoveColumnToMonitorLeft", "MoveColumnToMonitorRight", "MoveColumnToMonitorDown",
		"MoveColumnToMonitorUp", "MoveColumnToMonitorPrevious", "MoveColumnToMonitorNext", "MoveColumnToMonitor",
		"MoveWindowToWorkspaceDown", "MoveWindowToWorkspaceUp", "MoveColumnToWorkspaceDown", "MoveColumnToWorkspaceUp",
		"ToggleWindowUrgent", "SetWindowUrgent", "UnsetWindowUrgent":
		return h.windowAction(a, 0)
	case "CenterWindow", "SetWindowWidth", "SwitchPresetWindowWidth", "SwitchPresetWindowWidthBack", "ToggleWindowRuleOpacity", "CenterColumn", "CenterVisibleColumns", "ExpandColumnToAvailableWidth", "MaximizeColumn",
		"SwitchPresetColumnWidth", "SwitchPresetColumnWidthBack", "SetColumnWidth",
		"MaximizeWindowToEdges", "ResetWindowHeight", "SwitchPresetWindowHeight", "SwitchPresetWindowHeightBack",
		"SetWindowHeight":
		return h.windowAction(a, 0)
	case "FocusWorkspace", "MoveWindowToWorkspace", "MoveColumnToWorkspace":
		target, ok := focusWorkspaceTarget(h.currentState(), a.Workspace)
		if !ok {
			return ipc.Reply{Ok: ipc.Handled}, nil
		}
		return h.windowAction(a, target)
	case "MoveWorkspaceToMonitor":
		state := h.currentState()
		target, ok := focusedWorkspaceTarget(state)
		if a.Workspace != nil {
			target, ok = focusWorkspaceTarget(state, a.Workspace)
		}
		if !ok {
			return ipc.Reply{Ok: ipc.Handled}, nil
		}
		return h.windowAction(a, target)
	case "FocusMonitor", "FocusMonitorLeft", "FocusMonitorRight", "FocusMonitorUp", "FocusMonitorDown",
		"FocusMonitorPrevious", "FocusMonitorNext", "MoveWorkspaceToMonitorLeft", "MoveWorkspaceToMonitorRight",
		"MoveWorkspaceToMonitorUp", "MoveWorkspaceToMonitorDown", "MoveWorkspaceToMonitorPrevious", "MoveWorkspaceToMonitorNext":
		return h.windowAction(a, 0)
	case "FocusWorkspaceDown", "FocusWorkspaceUp", "FocusWorkspacePrevious", "MoveWorkspaceDown", "MoveWorkspaceUp",
		"FocusColumn", "FocusColumnRightOrFirst", "FocusColumnLeftOrLast", "FocusWindowOrMonitorUp",
		"FocusWindowOrMonitorDown", "FocusColumnOrMonitorLeft", "FocusColumnOrMonitorRight",
		"FocusWindowDownOrColumnLeft", "FocusWindowDownOrColumnRight", "FocusWindowUpOrColumnLeft",
		"FocusWindowUpOrColumnRight", "FocusWindowOrWorkspaceDown", "FocusWindowOrWorkspaceUp", "FocusWindowTop",
		"FocusWindowBottom", "FocusWindowDownOrTop", "FocusWindowUpOrBottom", "MoveColumnLeftOrToMonitorLeft",
		"MoveColumnRightOrToMonitorRight", "MoveColumnToIndex", "MoveWindowDownOrToWorkspaceDown",
		"MoveWindowUpOrToWorkspaceUp", "SwapWindowLeft", "SwapWindowRight":
		return h.windowAction(a, 0)
	case "MoveWorkspaceToIndex", "MoveWindowToNewWorkspaceBelow", "MoveWindowToNewWorkspaceAbove", "MoveColumnToNewWorkspaceBelow", "MoveColumnToNewWorkspaceAbove":
		if a.Workspace == nil {
			return h.windowAction(a, 0)
		}
		target, ok := focusWorkspaceTarget(h.currentState(), a.Workspace)
		if !ok {
			return ipc.Reply{Ok: ipc.Handled}, nil
		}
		return h.windowAction(a, target)
	case "SetWorkspaceName", "UnsetWorkspaceName":
		state := h.currentState()
		target, ok := focusedWorkspaceTarget(state)
		if a.Workspace != nil {
			target, ok = focusWorkspaceTarget(state, a.Workspace)
		}
		if !ok {
			return ipc.Reply{Ok: ipc.Handled}, nil
		}
		return h.windowAction(a, target)
	default:
		return ipc.Unimplemented(a.Name), nil
	}
	// Niri spawns on a thread and only logs a failure; the request is
	// handled either way.
	if err != nil {
		os.Stderr.WriteString("sysc-compositor: spawn: " + err.Error() + "\n")
	}
	return ipc.Reply{Ok: ipc.Handled}, nil
}

func (h niriHandler) windowAction(action ipc.Action, workspaceID uint64) (ipc.Reply, func()) {
	if h.postAction == nil {
		return ipc.Unimplemented(action.Name), nil
	}
	return ipc.Reply{Ok: ipc.Handled}, func() {
		if err := h.postAction(action, workspaceID); err != nil {
			os.Stderr.WriteString("sysc-compositor: action " + action.Name + ": " + err.Error() + "\n")
		}
	}
}

func focusWorkspaceTarget(state niriSnapshot, reference *ipc.WorkspaceReference) (uint64, bool) {
	if reference == nil {
		return 0, false
	}
	for _, workspace := range state.workspaces {
		matches := false
		switch {
		case reference.ID != nil:
			matches = workspace.ID == *reference.ID
		case reference.Index != nil:
			matches = workspace.Idx == *reference.Index && state.focusedOutput != nil &&
				workspace.Output != nil && *workspace.Output == state.focusedOutput.Name
		case reference.Name != nil:
			matches = workspace.Name != nil && asciiEqualFold(*workspace.Name, *reference.Name)
		}
		if matches && workspace.Output != nil {
			return workspace.ID, true
		}
	}
	return 0, false
}

func focusedWorkspaceTarget(state niriSnapshot) (uint64, bool) {
	for _, workspace := range state.workspaces {
		if workspace.IsFocused && workspace.Output != nil {
			return workspace.ID, true
		}
	}
	return 0, false
}

func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		left, right := a[i], b[i]
		if left >= 'A' && left <= 'Z' {
			left += 'a' - 'A'
		}
		if right >= 'A' && right <= 'Z' {
			right += 'a' - 'A'
		}
		if left != right {
			return false
		}
	}
	return true
}

func (h niriHandler) serve(c *net.UnixConn) {
	h.conn = c
	ipc.ServeConnWithStream(c, h.handle, h.stream)
}
