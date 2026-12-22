package wm

import (
	"math"
	"slices"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

// BeginOverviewWindowDrag starts recognizing a drag of a window, tiled or
// floating, in the open overview.
func (m *Model) BeginOverviewWindowDrag(id uint64, x, y float64) bool {
	if _, exists := m.windows[id]; !exists || m.windowDrag != nil || !m.overview.open {
		return false
	}
	m.windowDrag = &WindowDrag{WindowID: id, StartX: x, StartY: y}
	return true
}

// UpdateOverviewWindowDrag is UpdateWindowDrag among the overview's
// workspaces: the target is the workspace at the pointer's height, or a new
// one between two of them.
func (m *Model) UpdateOverviewWindowDrag(x, y float64, output string, zoom float64) (WindowDrag, bool) {
	drag := m.windowDrag
	if drag == nil {
		return WindowDrag{}, false
	}
	if !drag.recognize(x, y) {
		return cloneWindowDrag(*drag), false
	}
	drag.Target = m.overviewDropTarget(output, x, y, zoom, m.isFloating(drag.WindowID))
	return cloneWindowDrag(*drag), true
}

func (m *Model) isFloating(id uint64) bool {
	workspace := m.workspaceByID(m.windows[id].workspaceID)
	if workspace == nil {
		return false
	}
	placement, ok := workspace.strip.Placement(id)
	return ok && placement.Floating
}

func (m *Model) overviewDropTarget(output string, x, y, zoom float64, floating bool) *WindowDragTarget {
	frame, ok := m.OverviewFrame(output, zoom)
	if !ok || len(frame.Workspaces) == 0 {
		return nil
	}
	index := len(frame.Workspaces)
	for i, row := range frame.Workspaces {
		if y < float64(row.Bounds.Y) {
			index = i
			break
		}
		if y >= float64(row.Bounds.Y+row.Bounds.Height) {
			continue
		}
		target := &WindowDragTarget{WorkspaceID: row.ID, Output: output}
		workspace := m.workspaceByID(row.ID)
		if floating || workspace == nil {
			return target
		}
		target.Position = workspace.strip.InsertionPositionAt(frame.unproject(row, x, y))
		hint := workspace.strip.InsertHintBounds(target.Position)
		target.Hint = layout.Bounds{
			X:      row.Bounds.X + int(math.Round(float64(hint.X-frame.Output.X)*frame.Zoom)),
			Y:      row.Bounds.Y + int(math.Round(float64(hint.Y-frame.Output.Y)*frame.Zoom)),
			Width:  max(2, int(math.Round(float64(hint.Width)*frame.Zoom))),
			Height: max(2, int(math.Round(float64(hint.Height)*frame.Zoom))),
		}
		return target
	}
	// Niri's hint fills the space above the workspace that the new one would
	// push down, less a tenth on either side, for three quarters of its width.
	last := frame.Workspaces[len(frame.Workspaces)-1].Bounds
	gap := max(1, int(math.Round(float64(frame.Output.Height)*overviewWorkspaceGap*frame.Zoom)))
	below := last.Y + last.Height + gap
	if index < len(frame.Workspaces) {
		below = frame.Workspaces[index].Bounds.Y
	}
	margin := int(math.Round(float64(gap) * 0.1))
	width := int(math.Round(float64(last.Width) * 0.75))
	return &WindowDragTarget{Output: output, NewIndex: index, Hint: layout.Bounds{
		X: last.X + (last.Width-width)/2, Y: below - gap + margin,
		Width: width, Height: max(1, gap-2*margin),
	}}
}

// unproject maps a point over an overview workspace to where it would be with
// that workspace shown on its output.
func (f OverviewFrame) unproject(row OverviewWorkspace, x, y float64) (float64, float64) {
	return float64(f.Output.X) + (x-float64(row.Bounds.X))/f.Zoom,
		float64(f.Output.Y) + (y-float64(row.Bounds.Y))/f.Zoom
}

// CommitOverviewWindowDrag drops the dragged window on its target, with its
// top left corner drawn at (left, top) if it floats. The window becomes its
// workspace's active one, but as in Niri the output stays on the workspace it
// shows.
func (m *Model) CommitOverviewWindowDrag(left, top, zoom float64) bool {
	drag := m.windowDrag
	m.windowDrag = nil
	if drag == nil || !drag.Started || drag.Target == nil {
		return false
	}
	state, exists := m.windows[drag.WindowID]
	out, sourceOutput := m.outputs[drag.Target.Output], m.outputs[state.output]
	source := m.workspaceByID(state.workspaceID)
	if !exists || out == nil || sourceOutput == nil || source == nil {
		return false
	}
	floating := m.isFloating(drag.WindowID)
	geometry, _ := source.strip.Placement(drag.WindowID)
	bounds := layout.Bounds{X: geometry.X, Y: geometry.Y, Width: geometry.Width, Height: geometry.Height}
	target := m.workspaceByID(drag.Target.WorkspaceID)
	if drag.Target.WorkspaceID == 0 {
		target = m.workspaceForDrop(out, drag.Target.NewIndex)
	} else if frame, ok := m.OverviewFrame(out.name, zoom); ok {
		for _, row := range frame.Workspaces {
			if row.ID == drag.Target.WorkspaceID {
				x, y := frame.unproject(row, left, top)
				bounds.X, bounds.Y = int(math.Round(x)), int(math.Round(y))
			}
		}
	}
	if target == nil {
		return false
	}
	moved := false
	if floating {
		moved = target == source || m.MoveWindowToWorkspace(drag.WindowID, target.id, false)
		if moved && drag.Target.WorkspaceID != 0 {
			m.SetFloatingGeometry(drag.WindowID, bounds)
		}
	} else if moved = source.strip.MoveWindowToPosition(target.strip, drag.WindowID, drag.Target.Position); moved {
		m.windows[drag.WindowID] = windowState{output: out.name, workspaceID: target.id}
	}
	if moved {
		target.strip.FocusWindow(drag.WindowID)
	}
	m.reconcile(sourceOutput)
	if out != sourceOutput {
		m.reconcile(out)
	}
	m.clearFocusedUrgency()
	return moved
}

// workspaceForDrop is the workspace for a window dropped above the one at
// index: an empty workspace at either end if that is where it goes, else a
// new one, which reconcile keeps once the window is on it.
func (m *Model) workspaceForDrop(out *outputState, index int) *workspaceState {
	last := len(out.workspaces) - 1
	if index >= last {
		return out.workspaces[last]
	}
	if index == 0 && m.keepsEmptyAboveFirst(out) {
		return out.workspaces[0]
	}
	workspace := m.newWorkspace(out)
	out.workspaces = slices.Insert(out.workspaces, index, workspace)
	if index <= out.active {
		out.active++
	}
	return workspace
}
