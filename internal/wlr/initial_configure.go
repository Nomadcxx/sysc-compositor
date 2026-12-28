package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <wlr/types/wlr_xdg_shell.h>
*/
import "C"

import (
	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

// configureNewWindow answers a toplevel's initial commit with the state, size
// and bounds it will have where it is going to open, as Niri's
// send_initial_configure, so that the client draws at the right size at once.
func (c *Compositor) configureNewWindow(view *toplevelView) {
	toplevel := view.toplevel
	// wlroots claims minimize and a window menu too unless told otherwise.
	C.wlr_xdg_toplevel_set_wm_capabilities(toplevel,
		C.WLR_XDG_TOPLEVEL_WM_CAPABILITIES_MAXIMIZE|C.WLR_XDG_TOPLEVEL_WM_CAPABILITIES_FULLSCREEN)
	// The rules are matched against the state of an unmapped window.
	rules := config.ResolveWindowRules(c.windowRules,
		cString(toplevel.app_id), cString(toplevel.title), c.unmappedRuleState(view.traits))
	view.appearance = rules
	fullscreen := bool(toplevel.requested.fullscreen)
	if rules.OpenFullscreen != nil {
		fullscreen = *rules.OpenFullscreen
	}
	if !fullscreen {
		c.syncTiledState(view)
	}
	setSize := func(width, height int) {
		C.wlr_xdg_toplevel_set_size(toplevel, C.int32_t(width), C.int32_t(height))
	}
	workspace, ok := c.openWorkspace(view, fullscreen)
	if !ok {
		// Without an output there is no size to suggest.
		C.wlr_xdg_toplevel_set_fullscreen(toplevel, C.bool(fullscreen))
		setSize(0, 0)
		return
	}
	c.resolveViewDecorations(view, workspace.Name)
	// What a window was before it unmapped says nothing about its next size.
	view.fullscreen, view.maximized = false, false
	border := 2 * view.borderWidth()
	inside := func(size int) int { return max(1, size-border) }
	area := c.workspaceBounds(workspace.Output)
	floating := rules.OpensFloating(toplevel.parent != nil,
		int(toplevel.current.min_height), int(toplevel.current.max_height))

	rules.DefaultColumnWidth = c.openingColumnWidth(rules, workspace.ID, floating)

	bounds := area
	if !floating {
		tile, _ := c.model.PreviewWindow(workspace.ID, func(strip *layout.Workspace, id uint64) {
			setOpeningDisplay(strip, id, rules)
			strip.MaximizeColumn(id)
		})
		bounds.Width, bounds.Height = tile.Width, tile.Height
	}
	C.wlr_xdg_toplevel_set_bounds(toplevel, C.int32_t(inside(bounds.Width)), C.int32_t(inside(bounds.Height)))

	if fullscreen {
		C.wlr_xdg_toplevel_set_fullscreen(toplevel, true)
		if box, ok := c.outputLayoutBounds(workspace.Output); ok {
			setSize(box.Width, box.Height)
			c.placeView(view, box.X, box.Y)
		}
		return
	}
	maximized := bool(toplevel.requested.maximized)
	if rules.OpenMaximizedToEdges != nil {
		maximized = *rules.OpenMaximizedToEdges
	}
	if maximized && !c.sessionLocked {
		c.syncNativeMaximized(view, true)
		setSize(area.Width, area.Height)
		return
	}
	if floating {
		setSize(floatingOpenSize(rules, area, int(toplevel.current.min_width), int(toplevel.current.max_width),
			int(toplevel.current.min_height), int(toplevel.current.max_height)))
		return
	}
	tile, _ := c.model.PreviewWindow(workspace.ID, func(strip *layout.Workspace, id uint64) {
		setOpeningDisplay(strip, id, rules)
		minWidth, maxWidth, minHeight, maxHeight := c.windowSizeHints(view)
		strip.SetWindowSizeHints(id, minWidth, maxWidth, minHeight, maxHeight)
		width, height := openingSize(rules, area)
		if share, ok := columnShare(rules.DefaultColumnWidth); ok {
			strip.SetWindowWidth(id, share)
			width = 0
		}
		strip.ResizeWindow(id, 0, 0, width, height, layout.ResizeOptions{ResizeWidth: width > 0, ResizeHeight: height > 0})
		if rules.OpenMaximized != nil && *rules.OpenMaximized {
			strip.MaximizeColumn(id)
		}
	})
	width := inside(tile.Width)
	if rules.DefaultColumnWidth != nil && rules.DefaultColumnWidth.WindowChooses &&
		(rules.OpenMaximized == nil || !*rules.OpenMaximized) {
		minWidth, maxWidth, _, _ := rules.LimitSize(int(toplevel.current.min_width), int(toplevel.current.max_width), 0, 0)
		width = limitOpenSize(0, minWidth, maxWidth)
	}
	setSize(width, inside(tile.Height))
}

// openWorkspace is the workspace a new window will open on.
func (c *Compositor) openWorkspace(view *toplevelView, fullscreen bool) (wm.WorkspaceSnapshot, bool) {
	if c.model == nil {
		return wm.WorkspaceSnapshot{}, false
	}
	snapshot := c.model.Snapshot()
	workspaceID, output, parent := c.openTarget(view, snapshot, fullscreen)
	if parent != nil {
		if workspace, ok := workspaceOfWindow(snapshot, parent.id); ok && workspace.Output != "" {
			return workspace, true
		}
	}
	if !c.hasWorkspaceOutput(output) {
		output = snapshot.FocusedOutput
	}
	for _, workspace := range snapshot.Workspaces {
		if workspace.Output != "" && (workspace.ID == workspaceID ||
			workspaceID == 0 && workspace.Output == output && workspace.IsActive) {
			return workspace, true
		}
	}
	return wm.WorkspaceSnapshot{}, false
}

func setOpeningDisplay(strip *layout.Workspace, id uint64, rules config.WindowRuleResult) {
	if rules.DefaultColumnDisplay != nil {
		if display, ok := columnDisplay(*rules.DefaultColumnDisplay); ok {
			strip.SetColumnDisplayFor(id, display)
		}
	}
}

// openingColumnWidth is the width a new window opens with: its rules', else for
// a tiled one its own where the workspace's layout leaves the width to windows.
// Nil is the layout's default column width, and all there is outside the
// scrolling mode, where a width would resize the other windows too.
func (c *Compositor) openingColumnWidth(rules config.WindowRuleResult, workspaceID uint64, floating bool) *config.PresetSize {
	if !floating && !c.model.WorkspaceScrolls(workspaceID) {
		return nil
	}
	if rules.DefaultColumnWidth == nil && !floating && c.model.WindowsChooseWidth(workspaceID) {
		return &config.PresetSize{WindowChooses: true}
	}
	return rules.DefaultColumnWidth
}

// columnShare is a rule's proportional width as a change of a tiled column's:
// a share of the space between the gaps.
func columnShare(size *config.PresetSize) (layout.SizeChange, bool) {
	if size == nil || size.Fixed || size.WindowChooses {
		return layout.SizeChange{}, false
	}
	return layout.SizeChange{Proportion: size.Value * 100}, true
}

// openingSize is the size the rules give a new window, 0 where they give none
// or leave it to the window.
func openingSize(rules config.WindowRuleResult, area layout.Bounds) (width, height int) {
	if size := rules.DefaultColumnWidth; size != nil && !size.WindowChooses {
		width = size.Resolve(area.Width)
	}
	if size := rules.DefaultWindowHeight; size != nil && !size.WindowChooses {
		height = size.Resolve(area.Height)
	}
	return width, height
}

// floatingOpenSize leaves a floating window to choose its size, 0, unless the
// rules set one or its limits allow only one.
func floatingOpenSize(rules config.WindowRuleResult, area layout.Bounds, minWidth, maxWidth, minHeight, maxHeight int) (int, int) {
	width, height := openingSize(rules, area)
	minWidth, maxWidth, minHeight, maxHeight = rules.LimitSize(minWidth, maxWidth, minHeight, maxHeight)
	return limitOpenSize(width, minWidth, maxWidth), limitOpenSize(height, minHeight, maxHeight)
}

// limitOpenSize is Niri's ensure_min_max_size_maybe_zero.
func limitOpenSize(size, minimum, maximum int) int {
	if size == 0 {
		if minimum > 0 && minimum == maximum {
			return minimum
		}
		return 0
	}
	if maximum > 0 {
		size = min(size, maximum)
	}
	return max(size, minimum)
}
