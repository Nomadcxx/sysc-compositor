package wm

// swallowed is a window that gave its place to another and gets it back when
// that one goes.
type swallowed struct {
	id         uint64
	fullscreen bool
}

// SwallowWindow hides a placed window and gives its place to id, which has
// none yet.
func (m *Model) SwallowWindow(terminal, id uint64) bool {
	_, placed := m.windows[terminal]
	_, taken := m.windows[id]
	if !placed || taken || id == 0 || m.IsHidden(id) {
		return false
	}
	fullscreen := m.isFullscreen(terminal)
	if !m.replaceWindow(terminal, id) {
		return false
	}
	m.swallowed[id] = swallowed{id: terminal, fullscreen: fullscreen}
	return true
}

// SwallowedBy is the window in the place of a swallowed one, else 0.
func (m *Model) SwallowedBy(id uint64) uint64 {
	for by, window := range m.swallowed {
		if window.id == id {
			return by
		}
	}
	return 0
}

// IsHidden reports that a mapped window has no place: it is in a scratchpad
// out of sight, or swallowed.
func (m *Model) IsHidden(id uint64) bool {
	return m.InHiddenScratchpad(id) || m.SwallowedBy(id) != 0
}

// releaseSwallowed gives the place of a window that goes back to the one it
// swallowed. It reports whether there was one.
func (m *Model) releaseSwallowed(id uint64) bool {
	window, ok := m.swallowed[id]
	if !ok {
		return false
	}
	delete(m.swallowed, id)
	if !window.fullscreen {
		m.SetFullscreen(id, false)
	}
	return m.replaceWindow(id, window.id)
}

// replaceWindow moves the place of a window, on a workspace or hidden in a
// scratchpad, to another that has none.
func (m *Model) replaceWindow(id, newID uint64) bool {
	state, placed := m.windows[id]
	if placed {
		workspace := m.workspaceByID(state.workspaceID)
		if workspace == nil || !workspace.strip.ReplaceWindow(id, newID) {
			return false
		}
		if m.windowDrag != nil && m.windowDrag.WindowID == id {
			m.CancelWindowDrag()
		}
		delete(m.windows, id)
		m.windows[newID] = state
		hints := m.sizeHints[newID]
		workspace.strip.SetWindowSizeHints(newID, hints.minWidth, hints.maxWidth, hints.minHeight, hints.maxHeight)
	} else if !m.InHiddenScratchpad(id) {
		return false
	}
	m.leaveScratchpad(newID)
	if i := m.scratchIndex(id); i >= 0 {
		m.scratchpad[i].id = newID
	}
	moveKey(m.resizedWindows, id, newID)
	moveKey(m.floatingWindows, id, newID)
	moveKey(m.fullscreenFloat, id, newID)
	moveKey(m.pinned, id, newID)
	delete(m.fullscreen, newID)
	m.clearFocusedUrgency()
	return true
}

func moveKey[V any](values map[uint64]V, from, to uint64) {
	value, ok := values[from]
	delete(values, from)
	delete(values, to)
	if ok {
		values[to] = value
	}
}
