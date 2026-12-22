package wm

import (
	"math"
	"time"
)

// viewGesture is Niri's mouse view-offset gesture: the workspace's view moves
// with the pointer and snaps to a column when it is let go.
type viewGesture struct {
	workspaceID uint64
	start       float64
	tracker     overviewGestureTracker
}

// BeginViewGesture starts a mouse drag of one workspace's view.
func (m *Model) BeginViewGesture(workspaceID uint64) bool {
	workspace := m.workspaceByID(workspaceID)
	if workspace == nil {
		return false
	}
	m.viewGesture = &viewGesture{workspaceID: workspaceID, start: float64(workspace.strip.ViewOffset())}
	return true
}

// UpdateViewGesture scrolls the view by deltaX logical pixels, positive
// towards later columns. zoom is the overview zoom, 1 when it is closed.
func (m *Model) UpdateViewGesture(deltaX float64, timestamp time.Duration, zoom float64) bool {
	g := m.viewGesture
	if g == nil || math.IsNaN(deltaX) || math.IsInf(deltaX, 0) {
		return false
	}
	workspace := m.workspaceByID(g.workspaceID)
	if workspace == nil {
		m.viewGesture = nil
		return false
	}
	g.tracker.push(deltaX/gestureZoom(zoom), timestamp)
	return workspace.strip.SetViewOffset(int(math.Round(g.start + g.tracker.position)))
}

// EndViewGesture snaps the view to the column its momentum reaches, and
// focuses that column in its workspace.
func (m *Model) EndViewGesture(timestamp time.Duration) bool {
	g := m.viewGesture
	m.viewGesture = nil
	if g == nil {
		return false
	}
	workspace := m.workspaceByID(g.workspaceID)
	if workspace == nil {
		return false
	}
	g.tracker.push(0, timestamp)
	projected := g.tracker.projectedEndPosition()
	changed := workspace.strip.SettleView(g.start+projected, projected >= g.tracker.position)
	m.clearFocusedUrgency()
	return changed
}

// ViewGestureWorkspace is the workspace whose view the mouse holds, or zero.
func (m *Model) ViewGestureWorkspace() uint64 {
	if m.viewGesture == nil {
		return 0
	}
	return m.viewGesture.workspaceID
}
