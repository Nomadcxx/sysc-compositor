package wm

// A pinned window floats on whichever workspace of its output is active.
// reconcile moves it there whenever that changes.

// IsPinned reports whether the window is pinned.
func (m *Model) IsPinned(id uint64) bool { return m.pinned[id] }

// SetWindowPinned pins a floating window, or lets it stay on its workspace.
func (m *Model) SetWindowPinned(id uint64, pinned bool) bool {
	workspace := m.workspaceByID(m.windows[id].workspaceID)
	if workspace == nil || m.pinned[id] == pinned {
		return false
	}
	if !pinned {
		delete(m.pinned, id)
	} else if placement, ok := workspace.strip.Placement(id); !ok || !placement.Floating {
		return false
	} else {
		m.pinned[id] = true
	}
	if out := m.outputs[m.windows[id].output]; out != nil {
		m.reconcile(out)
	}
	return true
}

// carryPinned moves an output's pinned windows to its active workspace. One
// that had the focus keeps it; the others take none. A fullscreen window is not
// floating, so it stays where it is until it leaves fullscreen.
func (m *Model) carryPinned(out *outputState) {
	if len(m.pinned) == 0 {
		return
	}
	active := out.workspaces[out.active]
	for _, workspace := range out.workspaces {
		if workspace == active {
			continue
		}
		focused, _ := workspace.strip.FocusedWindow()
		for _, id := range workspace.strip.WindowOrder() {
			if m.pinned[id] && workspace.strip.HandOverFloating(active.strip, id, id == focused && workspace.id == out.activeID) {
				m.windows[id] = windowState{output: out.name, workspaceID: active.id}
			}
		}
	}
}

// inUse is occupied without the pinned windows, which only pass through.
func (m *Model) inUse(workspace *workspaceState) bool {
	if len(m.pinned) == 0 || workspace.name != nil {
		return workspace.occupied()
	}
	for _, id := range workspace.strip.WindowOrder() {
		if placement, ok := workspace.strip.Placement(id); !m.pinned[id] || ok && !placement.Floating {
			return true
		}
	}
	return false
}
