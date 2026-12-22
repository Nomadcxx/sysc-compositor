package wm

import (
	"math"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

// viewSwipeDistance is the touchpad distance that scrolls a view by its whole
// working area, Niri's VIEW_GESTURE_WORKING_AREA_MOVEMENT.
const viewSwipeDistance = 1200.0

// viewGesture is Niri's view-offset gesture: the workspace's view moves with the
// pointer or the fingers and snaps to a column when it is let go. A mouse and
// a touchpad each drive only the gesture they began.
type viewGesture struct {
	workspaceID uint64
	touchpad    bool
	start       float64
	tracker     overviewGestureTracker
}

// scale is how many pixels the view moves for one of the tracker's.
func (g *viewGesture) scale(strip *layout.Workspace) float64 {
	if g.touchpad {
		return float64(strip.WorkingWidth()) / viewSwipeDistance
	}
	return 1
}

// BeginViewGesture starts a mouse drag or a touchpad swipe of one workspace's
// view.
func (m *Model) BeginViewGesture(workspaceID uint64, touchpad bool) bool {
	workspace := m.workspaceByID(workspaceID)
	if workspace == nil {
		return false
	}
	m.viewGesture = &viewGesture{workspaceID: workspaceID, touchpad: touchpad, start: float64(workspace.strip.ViewOffset())}
	return true
}

// UpdateViewGesture scrolls the view by deltaX device pixels, positive towards
// later columns. zoom is the overview zoom, 1 when it is closed.
func (m *Model) UpdateViewGesture(deltaX float64, timestamp time.Duration, zoom float64, touchpad bool) bool {
	g := m.viewGesture
	if g == nil || g.touchpad != touchpad || math.IsNaN(deltaX) || math.IsInf(deltaX, 0) {
		return false
	}
	workspace := m.workspaceByID(g.workspaceID)
	if workspace == nil {
		m.viewGesture = nil
		return false
	}
	g.tracker.push(deltaX/gestureZoom(zoom), timestamp)
	return workspace.strip.SetViewOffset(int(math.Round(g.start + g.tracker.position*g.scale(workspace.strip))))
}

// EndViewGesture snaps the view to the column its momentum reaches, and
// focuses that column in its workspace.
func (m *Model) EndViewGesture(timestamp time.Duration, touchpad bool) bool {
	g := m.viewGesture
	if g == nil || g.touchpad != touchpad {
		return false
	}
	m.viewGesture = nil
	workspace := m.workspaceByID(g.workspaceID)
	if workspace == nil {
		return false
	}
	g.tracker.push(0, timestamp)
	projected := g.tracker.projectedEndPosition()
	changed := workspace.strip.SettleView(g.start+projected*g.scale(workspace.strip), projected >= g.tracker.position)
	m.clearFocusedUrgency()
	return changed
}

// ViewGestureWorkspace is the workspace whose view a gesture holds, or zero.
func (m *Model) ViewGestureWorkspace() uint64 {
	if m.viewGesture == nil {
		return 0
	}
	return m.viewGesture.workspaceID
}
