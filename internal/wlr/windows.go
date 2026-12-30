package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <sys/types.h>
#include <time.h>
#include <wayland-server-core.h>
#include <wlr/types/wlr_compositor.h>
#include <wlr/types/wlr_xdg_shell.h>

static pid_t sysc_surface_pid(struct wlr_surface *surface) {
	pid_t pid = 0;
	wl_client_get_credentials(wl_resource_get_client(surface->resource), &pid, NULL, NULL);
	return pid;
}

static uint64_t sysc_monotonic_time_ns(void) {
	struct timespec ts;
	clock_gettime(CLOCK_MONOTONIC, &ts);
	return (uint64_t)ts.tv_sec * 1000000000ULL + (uint64_t)ts.tv_nsec;
}
*/
import "C"

import (
	"cmp"
	"reflect"
	"slices"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

// WindowInfo is an immutable snapshot of one mapped toplevel. ID is stable for
// this mapping and never reused within a run, including after unmap/remap.
type WindowInfo struct {
	ID                uint64
	AppID, Title      *string
	PID               int
	X, Y              int // layout coordinates of the window geometry
	Width, Height     int
	Output            string
	IsFocused         bool
	FocusTimestamp    time.Duration
	HasFocusTimestamp bool
	// Hidden: the window has no workspace until it is shown. It is in a
	// scratchpad, or swallowed by an app started from it.
	Hidden bool
}

// Windows lists toplevels, most recently focused first by either seat, then
// newest first. Call it on the compositor thread.
func (c *Compositor) Windows() []WindowInfo {
	targets := map[uint64]wm.WindowSnapshot{}
	if c.model != nil {
		for _, window := range c.model.Snapshot().Windows {
			targets[window.ID] = window
		}
	}
	views := make([]*toplevelView, 0, len(c.views))
	for _, v := range c.views {
		if v.toplevel != nil && v.tree != nil && v.mapped && bool(v.toplevel.base.surface.mapped) {
			views = append(views, v)
		}
	}
	slices.SortFunc(views, func(a, b *toplevelView) int {
		return cmp.Or(cmp.Compare(b.touched, a.touched), cmp.Compare(b.id, a.id))
	})
	out := make([]WindowInfo, 0, len(views))
	for _, v := range views {
		x, y := v.treePosition()
		g := v.toplevel.base.geometry
		width, height := int(g.width), int(g.height)
		if target, ok := targets[v.id]; ok {
			x, y, width, height = target.Tile.X, target.Tile.Y, target.Tile.Width, target.Tile.Height
			if width <= 0 || height <= 0 {
				width, height = int(g.width), int(g.height)
			}
		}
		out = append(out, WindowInfo{
			ID: v.id, AppID: cStringPointer(v.toplevel.app_id), Title: cStringPointer(v.toplevel.title),
			PID: c.viewPID(v),
			X:   x, Y: y, Width: width, Height: height,
			Output: c.outputNameForView(v), IsFocused: c.keyboardFocusedView() == v,
			FocusTimestamp: v.focusTimestamp, HasFocusTimestamp: v.hasFocusTimestamp,
			Hidden: c.model != nil && c.model.IsHidden(v.id),
		})
	}
	return out
}

// viewPID is the process of a window's client, or 0 where that is not known.
func (c *Compositor) viewPID(view *toplevelView) int {
	if c.surfaceCredentialsUnknown(view.toplevel.base.surface) {
		return 0
	}
	return int(C.sysc_surface_pid(view.toplevel.base.surface))
}

func cStringPointer(value *C.char) *string {
	if value == nil {
		return nil
	}
	text := C.GoString(value)
	return &text
}

// flushWindowState publishes the window state a grab's motion queued. Niri
// refreshes its IPC once per loop iteration rather than per input event; this
// runs on each output frame and when the grab ends.
func (c *Compositor) flushWindowState() {
	if c.windowStateQueued {
		c.windowStateQueued = false
		c.notifyWindowStateChanged()
	}
}

func (c *Compositor) notifyWindowStateChanged() {
	c.syncCapturePrivacy()
	c.syncCaptureSources()
	windows := c.Windows()
	if reflect.DeepEqual(windows, c.lastWindowState) {
		return
	}
	c.lastWindowState = slices.Clone(windows)
	c.notifyStateChanged()
}

// mapWindowWithRules places a new window where its rules, its fullscreen
// request or its parent put it. It reports whether the window takes the focus
// when neither a rule nor an activation token decides: a dialog does only when
// its parent has it, and another window unless a fullscreen one has it.
func (c *Compositor) mapWindowWithRules(view *toplevelView, clientFullscreen bool) bool {
	if c.model == nil || view == nil || view.toplevel == nil {
		return true
	}
	// The window is not on screen yet, so the rules are matched against the
	// state of an unmapped window, the way Niri does.
	result := config.ResolveWindowRules(c.windowRules,
		cString(view.toplevel.app_id), cString(view.toplevel.title),
		c.unmappedRuleState(view.traits))
	view.appearance = result
	c.syncTiledState(view)
	// The workspace's part joins when the model places the window.
	c.resolveViewDecorations(view, nil)
	if terminal := c.terminalOf(view, result); terminal != nil && c.model.SwallowWindow(terminal.id, view.id) {
		// The size is the terminal's, so the opening sizes do not apply.
		if workspace, ok := workspaceOfWindow(c.model.Snapshot(), view.id); ok {
			c.resolveViewDecorations(view, workspace.Name)
		}
		if fullscreen := result.OpenFullscreen; clientFullscreen && fullscreen == nil || fullscreen != nil && *fullscreen {
			c.model.SetFullscreen(view.id, true)
		}
		return c.focusedView == terminal
	}
	snapshot := c.model.Snapshot()
	workspaceID, output, parent := c.openTarget(view, snapshot, clientFullscreen)
	takesFocus, mapped := true, false
	if parent != nil {
		parentActive := false
		if workspace, ok := workspaceOfWindow(snapshot, parent.id); ok {
			parentActive = workspace.ActiveWindowID != nil && *workspace.ActiveWindowID == parent.id
			takesFocus = parentActive && workspace.IsFocused
		}
		mapped = c.model.MapWindowNextTo(view.id, parent.id, c.opensFocused(view, parentActive))
	}
	if !mapped && workspaceID != 0 {
		mapped = c.model.MapWindowToWorkspace(view.id, workspaceID)
	}
	if !mapped {
		if output == "" {
			output = snapshot.FocusedOutput
		}
		if output == "" {
			output = c.FocusedOutputName()
		}
		// A window does not take the focus from an active fullscreen one.
		if active, ok := c.model.ActiveWindow(); ok && output == snapshot.FocusedOutput {
			for _, window := range snapshot.Windows {
				if window.ID == active && window.Fullscreen {
					takesFocus = false
				}
			}
		}
		c.model.MapWindow(view.id, output)
	}
	// Niri's new floating window keeps the size it chose (new_window_size)
	// and opens centred over its parent or in the working area (add_tile_at).
	openedFloating := false
	if result.OpensFloating(view.toplevel.parent != nil,
		int(view.toplevel.current.min_height), int(view.toplevel.current.max_height)) {
		geometry := view.geometry()
		openedFloating = c.model.SetWindowFloating(view.id, true, layout.Bounds{Width: geometry.w, Height: geometry.h})
	}
	if result.OpenPinned != nil && *result.OpenPinned {
		c.model.SetWindowPinned(view.id, true)
	}
	if clientFullscreen {
		c.model.SetFullscreen(view.id, true)
	}
	if result.OpenFullscreen != nil && *result.OpenFullscreen != clientFullscreen {
		c.SetFullscreen(view.id, *result.OpenFullscreen)
	}
	if workspace, ok := workspaceOfWindow(c.model.Snapshot(), view.id); ok {
		result.DefaultColumnWidth = c.openingColumnWidth(result, workspace.ID, openedFloating)
		c.resolveViewDecorations(view, workspace.Name)
	}
	if result.DefaultColumnWidth != nil || result.DefaultWindowHeight != nil {
		for _, window := range c.model.Snapshot().Windows {
			if window.ID != view.id {
				continue
			}
			bounds := c.workspaceBounds(window.Output)
			width, height := 0, 0
			resize := layout.ResizeOptions{}
			geometry := view.geometry()
			if result.DefaultColumnWidth != nil {
				if share, ok := columnShare(result.DefaultColumnWidth); ok && !openedFloating {
					c.model.SetWindowWidthFor(view.id, share)
				} else if result.DefaultColumnWidth.WindowChooses {
					width = geometry.w
					if !openedFloating {
						// The tile holds the border too.
						width += 2 * view.borderWidth()
					}
				} else {
					width = result.DefaultColumnWidth.Resolve(bounds.Width)
				}
				resize.ResizeWidth = width > 0
			}
			if result.DefaultWindowHeight != nil {
				if result.DefaultWindowHeight.WindowChooses {
					height = geometry.h
				} else {
					height = result.DefaultWindowHeight.Resolve(bounds.Height)
				}
				resize.ResizeHeight = true
			}
			c.model.ResizeWindow(view.id, window.Tile.X, window.Tile.Y, width, height, resize)
			break
		}
	}
	overParent := openedFloating && parent != nil
	if overParent {
		c.model.CenterWindowOver(view.id, parent.id)
	} else if openedFloating && result.DefaultFloatingPosition == nil {
		c.model.CenterWindowFor(view.id)
	}
	// The maximized rules come after the default sizes, so that a maximized
	// column keeps the whole working width.
	if result.OpenMaximized != nil && *result.OpenMaximized {
		c.model.MaximizeColumnFor(view.id)
	}
	if result.OpenMaximizedToEdges != nil && *result.OpenMaximizedToEdges {
		c.model.MaximizeWindowToEdgesFor(view.id)
	}
	if result.DefaultColumnDisplay != nil {
		if display, ok := columnDisplay(*result.DefaultColumnDisplay); ok {
			c.model.SetColumnDisplayFor(view.id, display)
		}
	}
	if result.DefaultFloatingPosition != nil && !overParent {
		c.model.SetFloatingPositionFor(view.id, layout.FloatingPosition{
			X:          result.DefaultFloatingPosition.X,
			Y:          result.DefaultFloatingPosition.Y,
			RelativeTo: layout.RelativeTo(result.DefaultFloatingPosition.RelativeTo),
		})
	}
	return takesFocus
}

// openTarget is where a new window opens: the workspace its rule names, else the
// output a rule or its fullscreen request asks for, else none. A dialog follows
// its mapped parent, unless that is on another output than the one asked for.
func (c *Compositor) openTarget(view *toplevelView, snapshot wm.Snapshot, fullscreen bool) (workspaceID uint64, output string, parent *toplevelView) {
	rules := view.appearance
	if rules.OpenOnWorkspace != nil {
		workspaceID, _ = c.model.WorkspaceIDByName(*rules.OpenOnWorkspace)
	}
	if workspaceID != 0 {
		for _, workspace := range snapshot.Workspaces {
			if workspace.ID == workspaceID {
				output = workspace.Output
			}
		}
	} else if rules.OpenOnOutput != nil {
		output = *rules.OpenOnOutput
	} else if requested := view.toplevel.requested.fullscreen_output; fullscreen && requested != nil {
		if name := C.GoString(requested.name); c.hasWorkspaceOutput(name) {
			output = name
		}
	}
	if parent = c.mappedParent(view); parent != nil && output != "" {
		if workspace, ok := workspaceOfWindow(snapshot, parent.id); ok && workspace.Output != output {
			parent = nil
		}
	}
	return workspaceID, output, parent
}

func workspaceOfWindow(snapshot wm.Snapshot, id uint64) (wm.WorkspaceSnapshot, bool) {
	for _, workspace := range snapshot.Workspaces {
		if slices.Contains(workspace.WindowIDs, id) {
			return workspace, true
		}
	}
	return wm.WorkspaceSnapshot{}, false
}

// mappedParent is the mapped window a dialog belongs to, or nil.
func (c *Compositor) mappedParent(view *toplevelView) *toplevelView {
	if view.toplevel.parent == nil {
		return nil
	}
	if parent := c.views[unsafe.Pointer(view.toplevel.parent)]; parent != nil && parent.mapped {
		return parent
	}
	return nil
}

// columnDisplay maps the config's column display name to the layout's.
func columnDisplay(display config.ColumnDisplay) (layout.ColumnDisplay, bool) {
	switch display {
	case config.ColumnDisplayNormal:
		return layout.ColumnDisplayNormal, true
	case config.ColumnDisplayTabbed:
		return layout.ColumnDisplayTabbed, true
	}
	return layout.ColumnDisplayNormal, false
}

// reapplyWindowRules resolves the window rules again for every mapped view.
// The rules that match on the window's state have to be read again when that
// state moves, so the resolution reads the state of each window.
func (c *Compositor) reapplyWindowRules() {
	if c.model == nil {
		return
	}
	snapshot := c.model.Snapshot()
	workspaceNames := workspaceNamesByID(snapshot.Workspaces)
	urgent := make(map[uint64]bool, len(snapshot.Windows))
	for _, window := range snapshot.Windows {
		urgent[window.ID] = window.IsUrgent
	}
	resized := false
	for _, view := range c.views {
		if view == nil || view.toplevel == nil {
			continue
		}
		view.appearance = config.ResolveWindowRules(c.windowRules,
			cString(view.toplevel.app_id), cString(view.toplevel.title),
			c.ruleState(view, snapshot))
		c.syncTiledState(view)
		view.urgent = urgent[view.id]
		if c.resolveViewDecorations(view, workspaceNames[view.workspaceID]) {
			resized = true
		}
		c.syncViewOpacity(view)
	}
	c.syncBobbing(time.Now())
	c.scheduleAnimationTick()
	// A rule that changes the border width resizes the window inside its tile.
	if resized {
		c.applyWorkspaceModel()
		return
	}
	for _, view := range c.views {
		if view != nil && view.toplevel != nil && view.mapped {
			c.applyViewAppearance(view)
		}
	}
	c.syncTabIndicators()
	c.syncRuleBackgroundEffects()
}

func (c *Compositor) mapWindowAfterUnmap(view *toplevelView, output string, clientFullscreen bool) {
	oldID := view.id
	c.nextViewID++
	view.id = c.nextViewID
	view.focusTimestamp, view.hasFocusTimestamp = 0, false
	c.model.RemapWindow(oldID, view.id, output)
	if !c.model.IsWindowedFullscreen(view.id) {
		c.model.SetFullscreen(view.id, clientFullscreen)
	}
}

func (c *Compositor) keyboardFocusedView() *toplevelView {
	if c.seat == nil {
		return nil
	}
	return c.viewForSurface(c.seat.keyboard_state.focused_surface)
}

// opensFocused reports whether a newly mapped window takes the focus, as Niri's
// ActivateWindow: the open-focused rule decides, then an activation token, then
// the strict policy, and otherwise smart, which depends on where it opened.
func (c *Compositor) opensFocused(view *toplevelView, smart bool) bool {
	if focused := view.appearance.OpenFocused; focused != nil {
		return *focused
	}
	return c.debugActivationFocusOnMap(view) || smart && !c.debugConfig.StrictNewWindowFocusPolicy
}

// recordWindowFocus stamps a newly focused window. A window focused before
// gets its new stamp only once it has kept focus for debounce-ms, so quickly
// passing over windows does not reorder them (Niri's PendingMruCommit).
func (c *Compositor) recordWindowFocus(view *toplevelView) {
	stamp := time.Duration(C.sysc_monotonic_time_ns())
	if c.pendingFocus != nil {
		c.cancelPendingWindowFocus(c.pendingFocus)
	}
	debounce := time.Duration(c.recentWindows.DebounceMS) * time.Millisecond
	if !view.hasFocusTimestamp || debounce == 0 {
		view.focusTimestamp = stamp
		view.hasFocusTimestamp = true
		return
	}
	if c.focusTimer != nil {
		c.focusTimer.Stop()
	}
	c.pendingFocus = view
	c.pendingFocusStamp = stamp
	c.pendingFocusGeneration++
	generation := c.pendingFocusGeneration
	c.focusTimer = time.AfterFunc(debounce, func() {
		_ = c.Post(func() {
			c.commitPendingWindowFocus(view, generation)
		})
	})
}

func (c *Compositor) commitPendingWindowFocus(view *toplevelView, generation uint64) {
	if c.pendingFocus != view || c.pendingFocusGeneration != generation {
		return
	}
	c.pendingFocus = nil
	c.focusTimer = nil
	if !view.mapped {
		return
	}
	view.focusTimestamp = c.pendingFocusStamp
	view.hasFocusTimestamp = true
	c.notifyWindowStateChanged()
}

// applyPendingWindowFocus commits the pending focus stamp now, as Niri's
// mru_apply_keyboard_commit does when a key reaches the focused client.
func (c *Compositor) applyPendingWindowFocus() {
	if view := c.pendingFocus; view != nil {
		if c.focusTimer != nil {
			c.focusTimer.Stop()
		}
		c.commitPendingWindowFocus(view, c.pendingFocusGeneration)
	}
}

func (c *Compositor) cancelPendingWindowFocus(view *toplevelView) {
	if c.pendingFocus != view {
		return
	}
	if c.focusTimer != nil {
		c.focusTimer.Stop()
	}
	c.focusTimer = nil
	c.pendingFocus = nil
	c.pendingFocusGeneration++
}

// FocusWindow focuses the mapped toplevel with id. Unknown or unmapped IDs are
// harmless no-ops, as in Niri's window actions.
func (c *Compositor) FocusWindow(id uint64) bool {
	defer c.warpAfter("focus-window")()
	return c.focusWindowID(id)
}

// focusWindowID leaves the pointer where it is, for a click.
func (c *Compositor) focusWindowID(id uint64) bool {
	for _, view := range c.views {
		if view.id == id && view.mapped && bool(view.toplevel.base.surface.mapped) {
			c.focusView(view)
			return true
		}
	}
	return false
}

// FocusWindowPrevious focuses the window with the newest focus timestamp
// other than the layout-focused one, as Niri's focus-window-previous does.
// A window never stamped ranks last.
func (c *Compositor) FocusWindowPrevious() bool {
	var previous *toplevelView
	for _, view := range c.views {
		if view == c.focusedView || view.toplevel == nil || !view.mapped || c.model != nil && c.model.IsHidden(view.id) || !bool(view.toplevel.base.surface.mapped) {
			continue
		}
		if previous == nil || focusedMoreRecently(view, previous) {
			previous = view
		}
	}
	if previous == nil {
		return false
	}
	// Commit the current window's stamp so a repeated focus-window-previous
	// returns to it.
	c.applyPendingWindowFocus()
	c.focusView(previous)
	return true
}

func focusedMoreRecently(a, b *toplevelView) bool {
	if a.hasFocusTimestamp != b.hasFocusTimestamp {
		return a.hasFocusTimestamp
	}
	if a.focusTimestamp != b.focusTimestamp {
		return a.focusTimestamp > b.focusTimestamp
	}
	return a.id > b.id
}

// CloseWindow sends the xdg-toplevel close request for id, or for the Niri
// layout-focused window when id is nil. A layer surface may own keyboard focus.
func (c *Compositor) CloseWindow(id *uint64) bool {
	var target *toplevelView
	if id == nil {
		target = c.focusedView
	} else {
		for _, view := range c.views {
			if view.id == *id {
				target = view
				break
			}
		}
	}
	if target == nil || !target.mapped || !bool(target.toplevel.base.surface.mapped) {
		return false
	}
	c.captureCloseSnapshot(target)
	C.wlr_xdg_toplevel_send_close(target.toplevel)
	return true
}

func (c *Compositor) captureCloseSnapshot(view *toplevelView) {
	if view == nil || !view.presentationVisible || view.closeSnapshot != nil || c.animationConfig.Off ||
		c.animationConfig.WindowClose.Off || (c.animationConfig.WindowClose.Spring == nil && c.animationConfig.WindowClose.Easing == nil) {
		return
	}
	c.rememberCaptureNodes(view)
	snapshot, count := sceneFXCloneView(unsafe.Pointer(c.windowAnimationLayer(view)), unsafe.Pointer(view.tree))
	if count == 0 || snapshot == nil {
		return
	}
	c.rememberCaptureTree(snapshot, view.captureIdentity)
	view.closeSnapshot = snapshot
	view.closeSnapshotGeneration++
	generation := view.closeSnapshotGeneration
	sceneFXSetNodeEnabled(snapshot, false)
	view.closeSnapshotTimer = time.AfterFunc(2*time.Second, func() {
		_ = c.Post(func() {
			if view.closeSnapshot != snapshot || view.closeSnapshotGeneration != generation {
				return
			}
			view.closeSnapshotTimer = nil
			view.closeSnapshot = nil
			sceneFXNodeDestroy(snapshot)
		})
	})
}

// FocusWorkspaceID focuses an IPC workspace by its stable model ID.
func (c *Compositor) FocusWorkspaceID(id uint64) bool {
	if c.model == nil || !focusExplicitWorkspace(c.model, id, c.workspaceAutoBackAndForth) {
		return false
	}
	c.applyWorkspaceModel()
	c.activateWorkspaceFocus()
	return true
}

// SetWindowFloating changes the mapped window's layer. The current scene
// rectangle seeds floating geometry when moving out of the tiled layout.
func (c *Compositor) SetWindowFloating(id uint64, floating bool) bool {
	if c.model == nil {
		return false
	}
	for _, view := range c.views {
		if view.id != id || !view.mapped || !bool(view.toplevel.base.surface.mapped) {
			continue
		}
		var bounds layout.Bounds
		if floating {
			x, y := view.treePosition()
			geometry := view.geometry()
			bounds = layout.Bounds{X: x, Y: y, Width: geometry.w, Height: geometry.h}
		}
		if !c.model.SetWindowFloating(id, floating, bounds) {
			return false
		}
		c.applyWorkspaceModel()
		c.activateWorkspaceFocus()
		// A rule that matches on the floating state has to be read again now
		// that the window changed layer.
		c.reapplyWindowRules()
		return true
	}
	return false
}

// SetWorkspaceLayout gives the active workspace the layout after its current
// one among names, else the first of them.
func (c *Compositor) SetWorkspaceLayout(names []string) bool {
	modes, err := layout.ParseModes(names)
	return err == nil && c.applyWorkspaceAction(func(m *wm.Model) bool { return m.SetWorkspaceMode(0, modes...) })
}

// SetMasterCount sets or changes how many windows the active workspace's
// master column holds.
func (c *Compositor) SetMasterCount(count int, relative bool) bool {
	return c.applyWorkspaceAction(func(m *wm.Model) bool { return m.ChangeMasterCount(count, relative) })
}

// ToggleWindowPinned pins the window, or the active one, so that it shows on
// every workspace of its output, or lets it go. A tiled window floats first.
func (c *Compositor) ToggleWindowPinned(id *uint64) bool {
	window, ok := c.windowActionSnapshot(id)
	if !ok {
		return false
	}
	if !window.Pinned && !window.Tile.Floating && !c.SetWindowFloating(window.ID, true) {
		return false
	}
	return c.applyWorkspaceAction(func(m *wm.Model) bool { return m.SetWindowPinned(window.ID, !window.Pinned) })
}

// ToggleWindowFloating changes the active workspace window's layer.
func (c *Compositor) ToggleWindowFloating() bool {
	if c.model == nil {
		return false
	}
	id, ok := c.model.ActiveWindow()
	if !ok {
		return false
	}
	for _, window := range c.model.Snapshot().Windows {
		if window.ID == id {
			return c.SetWindowFloating(id, !window.Tile.Floating)
		}
	}
	return false
}

func (c *Compositor) FocusFloating() bool {
	return c.applyWorkspaceFocusAction((*wm.Model).FocusFloating)
}

func (c *Compositor) FocusTiling() bool {
	return c.applyWorkspaceFocusAction((*wm.Model).FocusTiling)
}

func (c *Compositor) SwitchFocusFloatingAndTiling() bool {
	return c.applyWorkspaceFocusAction((*wm.Model).SwitchFocusFloatingAndTiling)
}

func (c *Compositor) FocusWindowInColumn(index uint8) bool {
	return c.applyWorkspaceFocusAction(func(model *wm.Model) bool {
		return model.FocusWindowInColumn(index)
	})
}

func (c *Compositor) FocusWindowDown() bool {
	return c.applyWorkspaceFocusAction((*wm.Model).FocusWindowDown)
}

func (c *Compositor) FocusWindowUp() bool {
	return c.applyWorkspaceFocusAction((*wm.Model).FocusWindowUp)
}

func (c *Compositor) MoveWindowDown() bool {
	return c.applyWorkspaceAction((*wm.Model).MoveWindowDown)
}

func (c *Compositor) MoveWindowUp() bool {
	return c.applyWorkspaceAction((*wm.Model).MoveWindowUp)
}

func (c *Compositor) ConsumeWindowIntoColumn() bool {
	return c.applyWorkspaceAction((*wm.Model).ConsumeWindowIntoColumn)
}

func (c *Compositor) ExpelWindowFromColumn() bool {
	return c.applyWorkspaceAction((*wm.Model).ExpelWindowFromColumn)
}

func (c *Compositor) ConsumeOrExpelWindowRight(id *uint64) bool {
	return c.applyWorkspaceAction(func(model *wm.Model) bool { return model.ConsumeOrExpelWindowRight(id) })
}

func (c *Compositor) ConsumeOrExpelWindowLeft(id *uint64) bool {
	return c.applyWorkspaceAction(func(model *wm.Model) bool { return model.ConsumeOrExpelWindowLeft(id) })
}

func (c *Compositor) ToggleColumnTabbedDisplay() bool {
	return c.applyWorkspaceAction((*wm.Model).ToggleColumnTabbedDisplay)
}

func (c *Compositor) SetColumnDisplay(display layout.ColumnDisplay) bool {
	return c.applyWorkspaceAction(func(model *wm.Model) bool {
		return model.SetColumnDisplay(display)
	})
}

func (c *Compositor) FocusWorkspaceName(name string) bool {
	if c.model == nil {
		return false
	}
	id, ok := c.model.WorkspaceIDByName(name)
	return ok && c.FocusWorkspaceID(id)
}

func (c *Compositor) SetWorkspaceName(id uint64, name string) bool {
	if c.model == nil || !c.model.SetWorkspaceName(id, name) {
		return false
	}
	c.applyWorkspaceModel()
	c.notifyStateChanged()
	return true
}

func (c *Compositor) UnsetWorkspaceName(id uint64) bool {
	if c.model == nil || !c.model.UnsetWorkspaceName(id) {
		return false
	}
	c.applyWorkspaceModel()
	c.notifyStateChanged()
	return true
}

func (c *Compositor) FocusColumnLeft() bool {
	return c.applyWorkspaceFocusAction((*wm.Model).FocusColumnLeft)
}

func (c *Compositor) FocusColumnRight() bool {
	return c.applyWorkspaceFocusAction((*wm.Model).FocusColumnRight)
}

func (c *Compositor) FocusColumnFirst() bool {
	return c.applyWorkspaceFocusAction((*wm.Model).FocusColumnFirst)
}

func (c *Compositor) FocusColumnLast() bool {
	return c.applyWorkspaceFocusAction((*wm.Model).FocusColumnLast)
}

func (c *Compositor) MoveColumnLeft() bool {
	return c.applyWorkspaceAction((*wm.Model).MoveColumnLeft)
}

func (c *Compositor) MoveColumnRight() bool {
	return c.applyWorkspaceAction((*wm.Model).MoveColumnRight)
}

func (c *Compositor) MoveColumnToFirst() bool {
	return c.applyWorkspaceAction((*wm.Model).MoveColumnToFirst)
}

func (c *Compositor) MoveColumnToLast() bool {
	return c.applyWorkspaceAction((*wm.Model).MoveColumnToLast)
}

func (c *Compositor) MoveWindowToWorkspace(id *uint64, workspaceID uint64, follow bool) bool {
	windowID, ok := c.windowActionID(id)
	if !ok || c.model == nil || !c.model.MoveWindowToWorkspace(windowID, workspaceID, follow) {
		return false
	}
	return c.applyWorkspaceMove(true, follow)
}

func (c *Compositor) MoveColumnToWorkspace(workspaceID uint64, follow bool) bool {
	if c.model == nil || !c.model.MoveFocusedColumnToWorkspace(workspaceID, follow) {
		return false
	}
	return c.applyWorkspaceMove(true, follow)
}

// MoveToNewWorkspace moves the focused window or column to a workspace added
// beside the referenced one; 0 is the active workspace.
func (c *Compositor) MoveToNewWorkspace(referenceID uint64, column, below, follow bool) bool {
	return c.model != nil && c.applyWorkspaceMove(c.model.MoveToNewWorkspace(referenceID, column, below, follow), follow)
}

func (c *Compositor) MoveWindowToWorkspaceDown(follow bool) bool {
	return c.model != nil && c.applyWorkspaceMove(c.model.MoveWindowToWorkspaceDown(follow), follow)
}

func (c *Compositor) MoveWindowToWorkspaceUp(follow bool) bool {
	return c.model != nil && c.applyWorkspaceMove(c.model.MoveWindowToWorkspaceUp(follow), follow)
}

func (c *Compositor) MoveColumnToWorkspaceDown(follow bool) bool {
	return c.model != nil && c.applyWorkspaceMove(c.model.MoveColumnToWorkspaceDown(follow), follow)
}

func (c *Compositor) MoveColumnToWorkspaceUp(follow bool) bool {
	return c.model != nil && c.applyWorkspaceMove(c.model.MoveColumnToWorkspaceUp(follow), follow)
}

func (c *Compositor) applyWorkspaceMove(changed, follow bool) bool {
	if !changed {
		return false
	}
	c.applyWorkspaceModel()
	if follow {
		c.activateWorkspaceFocus()
	} else {
		c.notifyStateChanged()
	}
	return true
}

func (c *Compositor) MoveWindowToMonitor(id *uint64, output string) bool {
	windowID, ok := c.windowActionID(id)
	return ok && c.moveWindowToMonitor(windowID, output, "")
}

func (c *Compositor) MoveWindowToMonitorDirection(id *uint64, direction string) bool {
	windowID, ok := c.windowActionID(id)
	return ok && c.moveWindowToMonitor(windowID, "", direction)
}

func (c *Compositor) MoveColumnToMonitor(output string) bool {
	return c.moveColumnToMonitor(output, "")
}

func (c *Compositor) MoveColumnToMonitorDirection(direction string) bool {
	return c.moveColumnToMonitor("", direction)
}

func (c *Compositor) ToggleWindowFloatingFor(id *uint64) bool {
	window, ok := c.windowActionSnapshot(id)
	return ok && c.SetWindowFloating(window.ID, !window.Tile.Floating)
}

func (c *Compositor) SetWindowFloatingFor(id *uint64, floating bool) bool {
	windowID, ok := c.windowActionID(id)
	return ok && c.SetWindowFloating(windowID, floating)
}

func (c *Compositor) MoveFloatingWindow(id *uint64, x, y layout.PositionChange) bool {
	windowID, ok := c.windowActionID(id)
	return ok && c.applyWorkspaceAction(func(model *wm.Model) bool {
		return model.MoveFloatingWindow(windowID, x, y)
	})
}

func (c *Compositor) windowActionID(id *uint64) (uint64, bool) {
	if id != nil {
		return *id, true
	}
	if c.model == nil {
		return 0, false
	}
	return c.model.ActiveWindow()
}

func (c *Compositor) windowActionSnapshot(id *uint64) (wm.WindowSnapshot, bool) {
	windowID, ok := c.windowActionID(id)
	if !ok || c.model == nil {
		return wm.WindowSnapshot{}, false
	}
	for _, window := range c.model.Snapshot().Windows {
		if window.ID == windowID {
			return window, true
		}
	}
	return wm.WindowSnapshot{}, false
}

func (c *Compositor) moveWindowToMonitor(id uint64, output, direction string) bool {
	if c.model == nil {
		return false
	}
	changed := false
	if direction == "" {
		changed = c.model.MoveWindowToOutput(id, output, true)
	} else {
		changed = c.model.MoveWindowToMonitorDirection(id, direction, true)
	}
	return c.afterMonitorMove(changed)
}

func (c *Compositor) moveColumnToMonitor(output, direction string) bool {
	if c.model == nil {
		return false
	}
	changed := false
	if direction == "" {
		changed = c.model.MoveFocusedColumnToOutput(output, true)
	} else {
		changed = c.model.MoveFocusedColumnToMonitorDirection(direction, true)
	}
	return c.afterMonitorMove(changed)
}

func (c *Compositor) afterMonitorMove(changed bool) bool {
	if !changed {
		return false
	}
	c.applyWorkspaceModel()
	c.activateWorkspaceFocus()
	return true
}

func (c *Compositor) applyWorkspaceFocusAction(action func(*wm.Model) bool) bool {
	if c.model == nil || !action(c.model) {
		return false
	}
	c.applyWorkspaceModel()
	c.activateWorkspaceFocus()
	return true
}

func (c *Compositor) applyWorkspaceAction(action func(*wm.Model) bool) bool {
	if c.model == nil || !action(c.model) {
		return false
	}
	c.applyWorkspaceModel()
	c.notifyWindowStateChanged()
	return true
}

// touch records that a seat focused the view, for most-recently-focused order.
func (c *Compositor) touch(v *toplevelView) {
	if v != nil {
		c.touchCount++
		v.touched = c.touchCount
	}
}
