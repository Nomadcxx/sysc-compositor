package layout

// w.floating is in stacking order, bottom first. A dialog always follows its
// parent in it, as in Niri's FloatingSpace.

// focusFloating focuses the floating window at index and raises it with its
// dialogs. It reports whether the focus or the stack changed.
func (w *Workspace) focusFloating(index int) bool {
	id := w.floating[index].tile.id
	changed := w.focusedFloat != id
	w.focusedFloat, w.activeFloat = id, id
	return w.raiseFloating(index) || changed
}

// raiseFloating puts the window at index over the others, under its dialogs.
func (w *Workspace) raiseFloating(index int) bool {
	id := w.floating[index].tile.id
	before := w.floatingIDs()
	raised := w.floating[index]
	copy(w.floating[index:], w.floating[index+1:])
	w.floating[len(w.floating)-1] = raised
	w.raiseDialogsOf(id)
	for i, floating := range w.floating {
		if floating.tile.id != before[i] {
			return true
		}
	}
	return false
}

// raiseDialogsOf moves the dialogs of a floating window, and their dialogs, that
// are under it to just over it. They keep their order.
func (w *Workspace) raiseDialogsOf(id uint64) {
	index := w.floatingIndexOf(id)
	if index < 0 {
		return
	}
	family := map[uint64]bool{id: true}
	stack := make([]floatingState, 0, len(w.floating))
	var dialogs []floatingState
	for _, floating := range w.floating[:index] {
		if family[floating.tile.parent] {
			family[floating.tile.id] = true
			dialogs = append(dialogs, floating)
		} else {
			stack = append(stack, floating)
		}
	}
	stack = append(stack, w.floating[index])
	stack = append(stack, dialogs...)
	w.floating = append(stack, w.floating[index+1:]...)
}

func (w *Workspace) floatingIDs() []uint64 {
	ids := make([]uint64, len(w.floating))
	for i, floating := range w.floating {
		ids[i] = floating.tile.id
	}
	return ids
}

// SetWindowParent records the window that id is a dialog of, 0 for none, and
// brings a floating dialog up over a floating parent.
func (w *Workspace) SetWindowParent(id, parent uint64) bool {
	var tile *tileState
	if index := w.floatingIndexOf(id); index >= 0 {
		tile = &w.floating[index].tile
	} else if column, index, ok := w.locationOf(id); ok {
		tile = &w.columns[column].tiles[index]
	}
	if tile == nil || tile.parent == parent {
		return false
	}
	tile.parent = parent
	w.raiseDialogsOf(parent)
	return true
}
