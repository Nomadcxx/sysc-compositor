package wm

import (
	"slices"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

// scratchWindow is a window that belongs to a scratchpad: name, or the unnamed
// one. While hidden it has no place in any workspace.
type scratchWindow struct {
	id     uint64
	name   string
	hidden bool
	// area is the output the floating rectangle was last on.
	area layout.Bounds
}

func (m *Model) scratchIndex(id uint64) int {
	return slices.IndexFunc(m.scratchpad, func(w scratchWindow) bool { return w.id == id })
}

// InHiddenScratchpad reports that a scratchpad holds the window out of sight.
func (m *Model) InHiddenScratchpad(id uint64) bool {
	i := m.scratchIndex(id)
	return i >= 0 && m.scratchpad[i].hidden
}

func (m *Model) leaveScratchpad(id uint64) {
	if i := m.scratchIndex(id); i >= 0 {
		m.scratchpad = slices.Delete(m.scratchpad, i, i+1)
	}
}

// joinScratchpad floats a placed window and puts it in the scratchpad. A tiled
// one takes three quarters of its output, in the middle.
func (m *Model) joinScratchpad(id uint64, name string) bool {
	out := m.outputs[m.windows[id].output]
	if out == nil {
		return false
	}
	m.SetFullscreen(id, false)
	m.SetMaximized(id, false)
	workspace := m.workspaceByID(m.windows[id].workspaceID)
	if placement, ok := workspace.strip.Placement(id); !ok || !placement.Floating &&
		!m.SetWindowFloating(id, true, layout.Bounds{
			X: out.bounds.X + out.bounds.Width/8, Y: out.bounds.Y + out.bounds.Height/8,
			Width: out.bounds.Width * 3 / 4, Height: out.bounds.Height * 3 / 4,
		}) {
		return false
	}
	m.leaveScratchpad(id)
	m.scratchpad = append(m.scratchpad, scratchWindow{id: id, name: name})
	return true
}

// MoveToScratchpad hides a window in the scratchpad, behind those already there.
func (m *Model) MoveToScratchpad(id uint64, name string) bool {
	return m.joinScratchpad(id, name) && m.hideScratchWindow(id)
}

func (m *Model) hideScratchWindow(id uint64) bool {
	window := m.scratchpad[m.scratchIndex(id)]
	out := m.outputs[m.windows[id].output]
	if out == nil {
		return false
	}
	m.SetFullscreen(id, false)
	m.SetMaximized(id, false)
	m.removeWindow(id) // which keeps the floating rectangle
	window.hidden, window.area = true, out.bounds
	m.leaveScratchpad(id)
	m.scratchpad = append(m.scratchpad, window)
	return true
}

// showScratchWindow puts a hidden window on the focused output and focuses it.
func (m *Model) showScratchWindow(id uint64) bool {
	window := &m.scratchpad[m.scratchIndex(id)]
	out := m.outputs[m.focusedOutput]
	if out == nil {
		return false
	}
	if bounds, ok := m.floatingWindows[id]; ok && window.area != out.bounds {
		m.floatingWindows[id] = layout.RemapFloatingBounds(window.area, out.bounds, bounds)
	}
	window.hidden = false
	return m.MapWindow(id, out.name) && m.FocusWindow(id)
}

// ShowInScratchpad puts a placed window in the scratchpad and brings it to the
// focused workspace.
func (m *Model) ShowInScratchpad(id uint64, name string) bool {
	return m.joinScratchpad(id, name) && m.bringToFocus(id)
}

func (m *Model) bringToFocus(id uint64) bool {
	out := m.outputs[m.focusedOutput]
	if out == nil {
		return false
	}
	m.MoveWindowToWorkspace(id, out.workspaces[out.active].id, false)
	return m.FocusWindow(id)
}

// ToggleScratchpad hides the scratchpad's window on the focused workspace,
// brings over one shown elsewhere, or shows the one hidden longest. It reports
// whether the scratchpad has a window at all.
func (m *Model) ToggleScratchpad(name string) bool {
	out := m.outputs[m.focusedOutput]
	if out == nil {
		return false
	}
	active := out.workspaces[out.active].id
	var here, elsewhere, hidden uint64
	for _, window := range m.scratchpad {
		state, placed := m.windows[window.id]
		focused, _ := m.ActiveWindow()
		switch {
		case window.name != name:
		case window.hidden && hidden == 0:
			hidden = window.id
		case placed && state.workspaceID == active && (here == 0 || window.id == focused):
			here = window.id
		case placed && state.workspaceID != active && elsewhere == 0:
			elsewhere = window.id
		}
	}
	switch {
	case here != 0:
		m.hideScratchWindow(here)
	case elsewhere != 0:
		m.bringToFocus(elsewhere)
	case hidden != 0:
		m.showScratchWindow(hidden)
	default:
		return false
	}
	return true
}
