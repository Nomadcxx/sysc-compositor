package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <wlr/types/wlr_scene.h>
#include <wlr/types/wlr_output_layout.h>
#include <wlr/types/wlr_cursor.h>
#include <wlr/types/wlr_xdg_shell.h>

static void sysc_workspace_output_layout_box(struct wlr_output_layout *layout,
		struct wlr_output *output, struct wlr_box *box) {
	wlr_output_layout_get_box(layout, output, box);
}

static void sysc_workspace_set_position(struct wlr_scene_tree *tree, int x, int y) {
	wlr_scene_node_set_position(&tree->node, x, y);
}

static void sysc_workspace_set_enabled(struct wlr_scene_tree *tree, bool enabled) {
	wlr_scene_node_set_enabled(&tree->node, enabled);
}


*/
import "C"

import (
	"image"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

func (c *Compositor) hasWorkspaceOutput(name string) bool {
	for _, workspace := range c.model.Snapshot().Workspaces {
		if workspace.Output == name {
			return true
		}
	}
	return false
}

func (c *Compositor) syncWorkspaceOutput(output unsafe.Pointer) {
	if c.model == nil || output == nil {
		return
	}
	name := C.GoString((*C.struct_wlr_output)(output).name)
	usable := c.usable[output]
	if usable.w <= 0 || usable.h <= 0 {
		var full C.struct_wlr_box
		C.sysc_workspace_output_layout_box(c.layout, (*C.struct_wlr_output)(output), &full)
		usable = rect{int(full.x), int(full.y), int(full.width), int(full.height)}
	}
	bounds := layout.Bounds{X: usable.x, Y: usable.y, Width: usable.w, Height: usable.h}
	// Niri derives the default column width from the working area, so the
	// config-wide struts come off the width first. A workspace that overrides
	// the struts still starts from this output-derived default; the gap with
	// Niri is recorded in the plan doc.
	strutted := c.layoutOptions.Struts.Inset(bounds)
	width := c.defaultColumnWidth(strutted.Width)
	added := false
	if !c.hasWorkspaceOutput(name) {
		added = c.model.AddOutput(name, bounds, width, c.layoutOptions.Gaps)
	} else {
		c.model.SetOutputGeometry(name, bounds, width, c.layoutOptions.Gaps)
	}
	var override *wm.WorkspaceLayout
	if section := c.outputConfig(output); section != nil {
		override = WorkspaceLayoutFromConfig(section.Layout, c.layoutOptions.TabIndicator)
	}
	c.model.SetOutputLayout(name, override)
	c.applyWorkspaceModel()
	if added && c.model.Snapshot().FocusedOutput == name {
		c.activateWorkspaceFocus()
	}
}

func (c *Compositor) removeWorkspaceOutput(name string) {
	if c.model == nil {
		return
	}
	c.model.RemoveOutput(name)
	c.applyWorkspaceModel()
	c.activateWorkspaceFocus()
}

// SetFullscreen changes the server-side xdg fullscreen state while retaining
// the workspace placement for restoration after the client acknowledges exit.
func (c *Compositor) SetFullscreen(id uint64, fullscreen bool) bool {
	if c.model == nil {
		return false
	}
	var view *toplevelView
	for _, candidate := range c.views {
		if candidate.id == id && candidate.mapped && bool(candidate.toplevel.base.surface.mapped) {
			view = candidate
			break
		}
	}
	if view == nil || !c.model.SetFullscreen(id, fullscreen) {
		return false
	}
	C.wlr_xdg_toplevel_set_fullscreen(view.toplevel, C.bool(fullscreen))
	if fullscreen {
		for output := range c.sceneOutputs {
			if C.GoString((*C.struct_wlr_output)(output).name) != c.outputNameForView(view) {
				continue
			}
			var bounds C.struct_wlr_box
			C.sysc_workspace_output_layout_box(c.layout, (*C.struct_wlr_output)(output), &bounds)
			C.wlr_xdg_toplevel_set_size(view.toplevel, bounds.width, bounds.height)
			C.sysc_workspace_set_position(view.tree, bounds.x, bounds.y)
			break
		}
	} else {
		C.wlr_xdg_toplevel_set_size(view.toplevel, 0, 0)
	}
	c.applyWorkspaceModel()
	c.notifyWindowStateChanged()
	return true
}

// ToggleFullscreen toggles the active workspace window's client fullscreen.
func (c *Compositor) ToggleFullscreen() bool {
	window, ok := c.activeWindowSnapshot()
	return ok && c.SetFullscreen(window.ID, !window.Fullscreen)
}

func (c *Compositor) ToggleFullscreenWindow(id *uint64) bool {
	window, ok := c.windowActionSnapshot(id)
	return ok && c.SetFullscreen(window.ID, !window.Fullscreen)
}

// SetWindowedFullscreen changes the client's xdg fullscreen state while keeping
// its ordinary workspace placement and size.
func (c *Compositor) SetWindowedFullscreen(id uint64, fullscreen bool) bool {
	if c.model == nil {
		return false
	}
	var view *toplevelView
	for _, candidate := range c.views {
		if candidate.id == id && candidate.mapped && bool(candidate.toplevel.base.surface.mapped) {
			view = candidate
			break
		}
	}
	if view == nil || !c.model.SetWindowedFullscreen(id, fullscreen) {
		return false
	}
	C.wlr_xdg_toplevel_set_fullscreen(view.toplevel, C.bool(fullscreen))
	c.applyWorkspaceModel()
	c.notifyWindowStateChanged()
	return true
}

func (c *Compositor) ToggleWindowedFullscreen() bool {
	window, ok := c.activeWindowSnapshot()
	return ok && c.SetWindowedFullscreen(window.ID, !window.WindowedFullscreen)
}

func (c *Compositor) ToggleWindowedFullscreenWindow(id *uint64) bool {
	window, ok := c.windowActionSnapshot(id)
	return ok && c.SetWindowedFullscreen(window.ID, !window.WindowedFullscreen)
}

func (c *Compositor) MoveWorkspaceToOutput(id uint64, output string) bool {
	if c.model == nil || !c.model.MoveWorkspaceToOutput(id, output) {
		return false
	}
	c.applyWorkspaceModel()
	c.activateWorkspaceFocus()
	return true
}

func (c *Compositor) MoveWorkspaceToMonitorDirection(direction string) bool {
	if c.model == nil || !c.model.MoveFocusedWorkspaceToMonitorDirection(direction) {
		return false
	}
	c.applyWorkspaceModel()
	c.activateWorkspaceFocus()
	return true
}

func (c *Compositor) FocusMonitor(output string) bool {
	if c.model == nil || !c.model.FocusOutput(output) {
		return false
	}
	c.activateWorkspaceFocus()
	c.warpCursorToOutput(output)
	return true
}

func (c *Compositor) FocusMonitorDirection(direction string) bool {
	if c.model == nil || !c.model.FocusOutputDirection(direction) {
		return false
	}
	output := c.model.Snapshot().FocusedOutput
	c.activateWorkspaceFocus()
	c.warpCursorToOutput(output)
	return true
}

func (c *Compositor) warpCursorToOutput(name string) {
	if c.cursor == nil || c.warpPointerToFocus(true) {
		return
	}
	for pointer := range c.sceneOutputs {
		output := (*C.struct_wlr_output)(pointer)
		if C.GoString(output.name) != name {
			continue
		}
		var bounds C.struct_wlr_box
		C.sysc_workspace_output_layout_box(c.layout, output, &bounds)
		C.wlr_cursor_warp_closest(c.cursor, nil,
			C.double(bounds.x)+C.double(bounds.width)/2,
			C.double(bounds.y)+C.double(bounds.height)/2)
		return
	}
}

func (c *Compositor) SetWindowUrgent(id uint64, urgent bool) bool {
	if c.model == nil || !c.model.SetWindowUrgent(id, urgent) {
		return false
	}
	c.notifyStateChanged()
	// A rule that matches on the urgency has to be read again now that the
	// urgency moved.
	c.reapplyWindowRules()
	return true
}

func (c *Compositor) ToggleWindowUrgent(id uint64) bool {
	if c.model == nil || !c.model.ToggleWindowUrgent(id) {
		return false
	}
	c.notifyStateChanged()
	c.reapplyWindowRules()
	return true
}

func (c *Compositor) workspaceBounds(name string) layout.Bounds {
	for output := range c.sceneOutputs {
		if C.GoString((*C.struct_wlr_output)(output).name) != name {
			continue
		}
		area := c.usable[output]
		if area.w <= 0 || area.h <= 0 {
			var full C.struct_wlr_box
			C.sysc_workspace_output_layout_box(c.layout, (*C.struct_wlr_output)(output), &full)
			area = rect{int(full.x), int(full.y), int(full.width), int(full.height)}
		}
		return layout.Bounds{X: area.x, Y: area.y, Width: area.w, Height: area.h}
	}
	return layout.Bounds{}
}

func (c *Compositor) outputLayoutBounds(name string) (layout.Bounds, bool) {
	for output := range c.sceneOutputs {
		if C.GoString((*C.struct_wlr_output)(output).name) != name {
			continue
		}
		var box C.struct_wlr_box
		C.sysc_workspace_output_layout_box(c.layout, (*C.struct_wlr_output)(output), &box)
		bounds := layout.Bounds{X: int(box.x), Y: int(box.y), Width: int(box.width), Height: int(box.height)}
		return bounds, bounds.Width > 0 && bounds.Height > 0
	}
	return layout.Bounds{}, false
}

func (c *Compositor) focusedWorkspaceID() (uint64, bool) {
	if c.model == nil {
		return 0, false
	}
	for _, workspace := range c.model.Snapshot().Workspaces {
		if workspace.IsFocused {
			return workspace.ID, true
		}
	}
	return 0, false
}

func (c *Compositor) workspaceIDForBind(index uint8, name string) (uint64, bool) {
	if c.model == nil {
		return 0, false
	}
	if name != "" {
		return c.model.WorkspaceIDByName(name)
	}
	// Niri clamps an index past the output's last workspace to that workspace.
	snapshot := c.model.Snapshot()
	var last uint64
	var lastIndex uint8
	for _, workspace := range snapshot.Workspaces {
		if workspace.Output != snapshot.FocusedOutput {
			continue
		}
		if workspace.Index == max(index, 1) {
			return workspace.ID, true
		}
		if workspace.Index > lastIndex {
			last, lastIndex = workspace.ID, workspace.Index
		}
	}
	return last, last != 0
}

func (c *Compositor) activeWindowSnapshot() (wm.WindowSnapshot, bool) {
	if c.model == nil {
		return wm.WindowSnapshot{}, false
	}
	id, ok := c.model.ActiveWindow()
	if !ok {
		return wm.WindowSnapshot{}, false
	}
	for _, window := range c.model.Snapshot().Windows {
		if window.ID == id {
			return window, true
		}
	}
	return wm.WindowSnapshot{}, false
}

func workspaceIndex(workspaces []wm.WorkspaceSnapshot, id uint64) int {
	for _, workspace := range workspaces {
		if workspace.ID == id {
			return int(workspace.Index)
		}
	}
	return 0
}

func (c *Compositor) windowSceneTarget(view *toplevelView, window wm.WindowSnapshot) (x, y, width, height int) {
	geometry := view.geometry()
	placement := window.Tile
	x, y = placement.X, placement.Y
	width, height = placement.Width, placement.Height
	if width <= 0 {
		width = geometry.w
	}
	if height <= 0 {
		height = geometry.h
	}
	if !placement.Floating {
		x += (placement.Width - geometry.w) / 2
		y += (placement.Height - geometry.h) / 2
		// The tile holds the border, so the window is configured smaller.
		// ponytail: a floating window keeps its rectangle and draws the border
		// outside it; Niri sizes the floating tile to hold the border.
		if border := view.borderWidth(); border > 0 && placement.Width > 0 && placement.Height > 0 {
			width = max(1, placement.Width-2*border)
			height = max(1, placement.Height-2*border)
		}
	}
	if grab := c.pointerGrab; grab != nil && grab.mode == grabResize && c.grabView == view {
		// The client draws a new size some frames after it is asked to. Until
		// then the edge across from the dragged one stays where the press
		// found it. behind is how far the client has fallen back since.
		slack := image.Pt(width-geometry.w, height-geometry.h)
		behind := slack.Sub(grab.slack)
		if !placement.Floating {
			x, y = x-slack.X/2+grab.slack.X/2, y-slack.Y/2+grab.slack.Y/2
		}
		if grab.edges&edgeLeft != 0 {
			x += behind.X
		}
		if grab.edges&edgeTop != 0 {
			y += behind.Y
		}
	}
	if window.Fullscreen {
		if bounds, ok := c.outputLayoutBounds(window.Output); ok {
			return bounds.X, bounds.Y, bounds.Width, bounds.Height
		}
	}
	return x, y, width, height
}

// sizeSlack is how much larger a view's place is than what it has drawn.
func (c *Compositor) sizeSlack(view *toplevelView) image.Point {
	if c.model != nil {
		for _, window := range c.model.Snapshot().Windows {
			if window.ID == view.id {
				_, _, width, height := c.windowSceneTarget(view, window)
				geometry := view.geometry()
				return image.Pt(width-geometry.w, height-geometry.h)
			}
		}
	}
	return image.Point{}
}

func (c *Compositor) defaultColumnWidth(available int) int {
	if available <= 0 {
		return 0
	}
	if c.layoutOptions.FixedColumnWidth > 0 {
		return c.layoutOptions.FixedColumnWidth
	}
	return layout.ColumnWidthPixels(available, c.layoutOptions.Gaps, c.layoutOptions.ColumnWidthProportion)
}

func (c *Compositor) applyWorkspaceModel() {
	if c.model == nil {
		return
	}
	c.layoutWorkspaceModel()
	c.notifyStateChanged()
}

// layoutWorkspaceModel brings the scene to the model without publishing the
// state, which an interactive resize leaves to the next frame.
func (c *Compositor) layoutWorkspaceModel() {
	if c.model == nil {
		return
	}
	defer c.beginResizeBatch()()
	// A window that maps with baba-is-float starts the clock that bobs it.
	defer c.scheduleAnimationTick()
	for _, view := range c.views {
		c.syncWorkspaceWindowSizeHints(view)
		c.syncWindowParent(view)
	}
	snapshot := c.model.Snapshot()
	activeWorkspaceByID := make(map[uint64]bool, len(snapshot.Workspaces))
	for _, workspace := range snapshot.Workspaces {
		activeWorkspaceByID[workspace.ID] = workspace.IsActive
	}
	activeWindowIDs := activeWindowIDsForWorkspaces(snapshot.Workspaces)
	workspaceNames := workspaceNamesByID(snapshot.Workspaces)
	nextActive := make(map[string]activeWorkspace)
	switched := make(map[string]float64)
	for _, workspace := range snapshot.Workspaces {
		if !workspace.IsActive {
			continue
		}
		current := activeWorkspace{id: workspace.ID, index: int(workspace.Index)}
		offset, switching := c.model.WorkspaceRenderOffset(workspace.Output)
		if previous, ok := c.activeWorkspaces[workspace.Output]; ok && previous.id != current.id &&
			!c.model.WorkspaceGestureActive() && (!switching || c.animations[workspaceSwitchKey(workspace.Output)] != nil) {
			if switching {
				offset, _, _ = c.animationValue(workspaceSwitchKey(workspace.Output), offset, time.Now())
			}
			c.cancelAnimation(workspaceSwitchKey(workspace.Output))
			switched[workspace.Output] = offset + float64(previous.index-current.index)
		}
		nextActive[workspace.Output] = current
	}
	windows := make(map[uint64]wm.WindowSnapshot, len(snapshot.Windows))
	for _, window := range snapshot.Windows {
		windows[window.ID] = window
	}
	fullscreenByOutput := make(map[string]*toplevelView)
	for _, view := range c.views {
		if view == nil || view.toplevel == nil || !view.mapped || !bool(view.toplevel.base.surface.mapped) {
			continue
		}
		window, exists := windows[view.id]
		if !exists || !activeWorkspaceByID[window.WorkspaceID] || !window.Fullscreen {
			continue
		}
		// The WM model owns output assignment. A client request is applied to
		// the model before this reconciliation, so key visibility by the same
		// assigned output used below for each window.
		output := window.Output
		if current := fullscreenByOutput[output]; current == nil || view.touched > current.touched {
			fullscreenByOutput[output] = view
		}
	}
	// Niri animates neither the size a pointer drags out nor the windows that
	// make room for it.
	var dragResizing uint64
	if c.pointerGrab != nil && c.pointerGrab.mode == grabResize && c.grabView != nil {
		dragResizing = windows[c.grabView.id].WorkspaceID
	}
	for _, view := range c.views {
		if view == nil || view.tree == nil || !view.mapped {
			continue
		}
		view.workspaceActive = activeWindowIDs[view.id]
		window, exists := windows[view.id]
		if !exists {
			c.cancelViewAnimations(view)
			c.cancelResizeAnimation(view)
			view.presentationVisible = false
			c.setViewSceneEnabled(view, false)
			c.setViewAppearanceEnabled(view, false)
			continue
		}
		oldVisible := view.presentationVisible
		oldOutput := view.outputName
		newlyTracked := view.workspaceID == 0
		visible := activeWorkspaceByID[window.WorkspaceID] && window.Tile.Visible
		if fullscreen := fullscreenByOutput[window.Output]; fullscreen != nil {
			visible = fullscreen == view
		}
		view.fullscreen = window.Fullscreen
		c.syncNativeMaximized(view, window.Tile.Maximized && !window.Fullscreen)
		view.maximized = window.Tile.Maximized
		if view.floating != window.Tile.Floating {
			view.floating = window.Tile.Floating
			c.syncViewStacking(view)
		}
		view.urgent = window.IsUrgent
		view.workspaceID = window.WorkspaceID
		c.resolveViewDecorations(view, workspaceNames[window.WorkspaceID])
		view.workspaceIndex = workspaceIndex(snapshot.Workspaces, window.WorkspaceID)
		view.outputName = window.Output
		targetX, targetY, targetWidth, targetHeight := c.windowSceneTarget(view, window)
		if view.fullscreen {
			c.cancelResizeAnimation(view)
			c.cancelAnimation(animationKey{owner: view.id, property: "x"})
			c.cancelAnimation(animationKey{owner: view.id, property: "y"})
			view.presentationVisible = visible
			c.setViewSceneEnabled(view, visible)
			c.setViewAppearanceEnabled(view, visible)

		} else {
			view.presentationVisible = visible
			if !visible {
				c.cancelAnimation(animationKey{owner: view.id, property: "x"})
				c.cancelAnimation(animationKey{owner: view.id, property: "y"})
				c.cancelResizeAnimation(view)
				c.setViewSceneEnabled(view, false)
				c.setViewAppearanceEnabled(view, false)
				// The overview draws a hidden workspace's windows from here.
				c.setViewScenePosition(view, targetX, targetY)
				if targetWidth > 0 && targetHeight > 0 {
					c.requestWindowSize(view, targetWidth, targetHeight)
				}
				continue
			}
			if newlyTracked {
				c.setViewScenePosition(view, targetX, targetY)
				c.setViewSceneEnabled(view, true)
			} else {
				kind := c.animationConfig.WindowMovement
				geometry := view.geometry()
				if targetWidth != geometry.w || targetHeight != geometry.h {
					kind = c.animationConfig.WindowResize
				} else if currentX, currentY := view.layoutPosition(); targetX != currentX && targetY == currentY {
					kind = c.animationConfig.HorizontalViewMovement
				}
				dragged := dragResizing != 0 && window.WorkspaceID == dragResizing
				size := image.Pt(targetWidth, targetHeight)
				if dragged {
					view.dragSize = size
				}
				if dragged || window.WorkspaceID == c.model.ViewGestureWorkspace() && !window.Tile.Floating {
					// The view stays under the pointer that drags it.
					c.cancelAnimation(animationKey{owner: view.id, property: "x"})
					c.cancelAnimation(animationKey{owner: view.id, property: "y"})
					c.setViewScenePosition(view, targetX, targetY)
				} else if oldVisible && oldOutput == window.Output {
					c.animateViewPosition(view, targetX, targetY, kind, nil)
				} else {
					c.setViewScenePosition(view, targetX, targetY)
				}
				c.setViewSceneEnabled(view, true)
				if oldVisible && view.openAnimationFinished && size != view.dragSize && targetWidth > 0 && targetHeight > 0 {
					view.dragSize = image.Point{}
					c.animateViewSize(view, targetWidth, targetHeight, c.animationConfig.WindowResize)
				} else {
					c.cancelResizeAnimation(view)
				}
			}
			if targetWidth > 0 && targetHeight > 0 {
				c.requestWindowSize(view, targetWidth, targetHeight)
			}
		}
		if visible && !view.openAnimationStarted {
			c.startWindowOpen(view)
		}
		if view.fullscreen {
			if bounds, ok := c.outputLayoutBounds(window.Output); ok {
				if x, y := view.layoutPosition(); x != bounds.X || y != bounds.Y {
					c.setViewScenePosition(view, bounds.X, bounds.Y)
				}
				if int(view.toplevel.scheduled.width) != bounds.Width || int(view.toplevel.scheduled.height) != bounds.Height {
					c.requestWindowSize(view, bounds.Width, bounds.Height)
				}
			}
			continue
		}
	}
	var floating []uint64
	for _, window := range snapshot.Windows {
		if window.Tile.Floating {
			floating = append(floating, window.ID)
		}
	}
	c.stackFloatingViews(floating)
	c.activeWorkspaces = nextActive
	for output, from := range switched {
		c.model.SetWorkspaceRenderOffset(output, from)
		c.animateWorkspaceSwitch(output, from, 0)
	}
	for _, view := range c.views {
		if view == nil || view.tree == nil {
			continue
		}
		if view.mapped {
			c.applyViewAppearance(view)
		} else {
			c.syncViewDecorations(view)
		}
	}
	c.presentWorkspaceSwitch()
	c.syncTabIndicators()
	c.syncBackgroundColors()
	c.syncRuleBackgroundEffects()
	// Workspace activation can change while the mapped-window snapshots stay
	// identical, especially when switching between empty workspaces.
	c.syncOverviewScene()
}

// syncWindowParent tells the model which window view is a dialog of.
func (c *Compositor) syncWindowParent(view *toplevelView) bool {
	if c.model == nil || view == nil || view.toplevel == nil || !view.mapped {
		return false
	}
	var parentID uint64
	if parent := c.mappedParent(view); parent != nil {
		parentID = parent.id
	}
	return c.model.SetWindowParent(view.id, parentID)
}

func (c *Compositor) syncWorkspaceWindowSizeHints(view *toplevelView) bool {
	if c.model == nil || view == nil || view.toplevel == nil || !view.mapped {
		return false
	}
	minWidth, maxWidth, minHeight, maxHeight := c.windowSizeHints(view)
	return c.model.SetWindowSizeHints(view.id, minWidth, maxWidth, minHeight, maxHeight)
}

// windowSizeHints is the client's size limits with the window rule's applied,
// for the window's tile.
func (c *Compositor) windowSizeHints(view *toplevelView) (int, int, int, int) {
	current := view.toplevel.current
	minWidth, maxWidth, minHeight, maxHeight := view.appearance.LimitSize(
		int(current.min_width), int(current.max_width), int(current.min_height), int(current.max_height))
	// The tile holds the border on each side, as Niri's tile min and max
	// sizes do; an unbounded maximum stays unbounded.
	if border := view.borderWidth(); border > 0 && !view.floating {
		minWidth, minHeight = max(1, minWidth)+2*border, max(1, minHeight)+2*border
		if maxWidth > 0 {
			maxWidth += 2 * border
		}
		if maxHeight > 0 {
			maxHeight += 2 * border
		}
	}
	return minWidth, maxWidth, minHeight, maxHeight
}

// workspaceNamesByID maps each named workspace's ID to its name.
func workspaceNamesByID(workspaces []wm.WorkspaceSnapshot) map[uint64]*string {
	names := make(map[uint64]*string, len(workspaces))
	for _, workspace := range workspaces {
		names[workspace.ID] = workspace.Name
	}
	return names
}

func (c *Compositor) activateWorkspaceFocus() {
	if c.model == nil {
		return
	}
	snapshot := c.model.Snapshot()
	if snapshot.FocusedOutput != "" {
		c.setActiveOutputName(snapshot.FocusedOutput)
	}
	var focusedID uint64
	for _, workspace := range snapshot.Workspaces {
		if workspace.IsFocused && workspace.ActiveWindowID != nil {
			focusedID = *workspace.ActiveWindowID
			break
		}
	}
	if focusedID != 0 {
		for _, view := range c.views {
			if view.id == focusedID && view.mapped {
				c.focusViewWithoutRaising(view)
				return
			}
		}
	}
	if c.focusedView != nil && c.focusedView.toplevel != nil {
		C.wlr_xdg_toplevel_set_activated(c.focusedView.toplevel, false)
	}
	c.focusedView = nil
	c.onDemandLayerFocus = nil
	c.updateKeyboardFocus()
	c.notifyWindowStateChanged()
}
