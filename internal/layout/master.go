package layout

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
)

// Mode is how a workspace arranges its tiled windows.
type Mode uint8

const (
	// ModeScrolling is Niri's strip of columns, which scrolls.
	ModeScrolling Mode = iota
	// ModeMaster fills the area with a master column and, beside it, a stack
	// of the other windows. Nothing scrolls. arrange keeps the columns as the
	// master, the stack, and then the parked ones: each window that takes the
	// whole area has a column of its own there, in view only while focused.
	ModeMaster
	// ModeDwindle divides the area in two for each new window, which shares the
	// place of the active one. Its windows are the first column, in the order
	// of the tree, and the parked ones follow as in ModeMaster.
	ModeDwindle
)

// DefaultMasterWidth is the master column's share of the width.
const DefaultMasterWidth = 0.55

// minMasterTile is the least width and height the arrangement leaves a window
// for the sake of another, where the area allows it.
const minMasterTile = 50

// ParseMode reads a mode's name in the config and in actions.
func ParseMode(name string) (Mode, error) {
	switch name {
	case "scrolling":
		return ModeScrolling, nil
	case "master":
		return ModeMaster, nil
	case "dwindle":
		return ModeDwindle, nil
	}
	return 0, fmt.Errorf("unknown layout %q: expected scrolling, master or dwindle", name)
}

// ParseModes reads the names set-workspace-layout takes.
func ParseModes(names []string) ([]Mode, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("expected one or more of scrolling, master and dwindle")
	}
	modes := make([]Mode, len(names))
	for i, name := range names {
		var err error
		if modes[i], err = ParseMode(name); err != nil {
			return nil, err
		}
	}
	return modes, nil
}

// ParseMasterCount reads a count, or with a sign a change of it.
func ParseMasterCount(text string) (count int, relative bool, err error) {
	count, err = strconv.Atoi(text)
	relative = text != "" && (text[0] == '+' || text[0] == '-')
	if err != nil || !relative && count < 1 {
		return 0, false, fmt.Errorf("expected a count from 1, or a change such as +1 or -1")
	}
	return count, relative, nil
}

// Mode is the workspace's current mode.
func (w *Workspace) Mode() Mode { return w.mode }

// SetMode changes how the windows are arranged. masterWidth is the master
// column's share of the width until a resize changes it. Back in the scrolling
// mode every window has a column of its own.
func (w *Workspace) SetMode(mode Mode, masterWidth float64) {
	if masterWidth != w.masterDefault {
		w.masterDefault, w.masterShare = masterWidth, masterWidth
	}
	if mode == w.mode {
		return
	}
	if mode == ModeScrolling {
		w.unstack()
	}
	w.mode, w.tree = mode, nil
	w.returnView, w.restoreView = nil, nil
	w.revealFocused()
}

// MasterCount is how many windows the master column holds.
func (w *Workspace) MasterCount() int { return max(1, w.masterCount) }

// SetMasterCount changes how many windows the master column holds.
func (w *Workspace) SetMasterCount(count int) bool {
	count = max(1, count)
	if w.mode != ModeMaster || count == w.MasterCount() {
		return false
	}
	w.masterCount = count
	w.revealFocused()
	return true
}

// ForPreview is a copy to try a change on without changing w.
func (w *Workspace) ForPreview() *Workspace {
	preview := *w
	preview.columns = slices.Clone(w.columns)
	for index := range preview.columns {
		preview.columns[index].tiles = slices.Clone(preview.columns[index].tiles)
	}
	preview.floating = slices.Clone(w.floating)
	preview.tree = w.tree.clone()
	return &preview
}

// parked reports whether a column takes the whole area for itself.
func (w *Workspace) parked(index int) bool {
	column := &w.columns[index]
	return column.fullscreen || column.maximized || column.fullWidth
}

// arranged is how many columns, of the master and the stack, there are.
func (w *Workspace) arranged() int {
	count := 0
	for count < min(2, len(w.columns)) && !w.parked(count) {
		count++
	}
	return count
}

// arrange restores the columns of ModeMaster and ModeDwindle after a change, in the order
// the windows are in. A window that was parked goes back to its place.
func (w *Workspace) arrange() {
	focused := uint64(0)
	if w.focused >= 0 && w.focused < len(w.columns) {
		focused = w.columns[w.focused].tiles[w.columns[w.focused].active].id
	}
	active := map[uint64]bool{}
	var tiles, returning []tileState
	var parked []columnState
	for index, column := range w.columns {
		own := w.parked(index)
		for i, tile := range column.tiles {
			tile.yOffset = 0
			active[tile.id] = i == column.active
			switch {
			case own && i == column.active:
				if tile.slot == 0 {
					tile.slot = len(tiles) + 1
				}
				parked = append(parked, columnState{tiles: []tileState{tile},
					maximized: column.maximized, fullscreen: column.fullscreen, fullWidth: column.fullWidth})
			case tile.slot > 0:
				returning = append(returning, tile)
			default:
				tiles = append(tiles, tile)
			}
		}
	}
	slices.SortStableFunc(returning, func(a, b tileState) int { return cmp.Compare(a.slot, b.slot) })
	for _, tile := range returning {
		index := min(tile.slot-1, len(tiles))
		tile.slot = 0
		tiles = slices.Insert(tiles, index, tile)
	}

	masters := min(w.MasterCount(), len(tiles))
	if w.mode == ModeDwindle {
		w.updateTree(tiles, parked)
		masters = len(tiles)
	}
	w.splitNext = 0
	w.columns = nil
	if masters > 0 {
		w.columns = append(w.columns, columnState{tiles: slices.Clone(tiles[:masters])})
		if masters < len(tiles) {
			w.columns = append(w.columns, columnState{tiles: slices.Clone(tiles[masters:])})
		}
	}
	w.columns = append(w.columns, parked...)
	w.focused = min(w.focused, len(w.columns)-1)
	for index := range w.columns {
		column := &w.columns[index]
		column.active = max(0, slices.IndexFunc(column.tiles, func(t tileState) bool { return active[t.id] }))
		if i := slices.IndexFunc(column.tiles, func(t tileState) bool { return t.id == focused }); i >= 0 {
			column.active, w.focused = i, index
		}
	}

	w.returnView, w.restoreView = nil, nil
	w.viewOffset = -w.gap
	if w.focused >= 0 && w.parked(w.focused) {
		w.viewOffset = w.columnStart(w.focused) - w.gap
		if area, full := w.fullArea(w.focused); full {
			w.viewOffset = w.columnStart(w.focused) + w.bounds.X - area.X
		}
	}
}

// unstack gives every window a column of its own, in order.
func (w *Workspace) unstack() {
	w.arrange()
	focused := uint64(0)
	if w.focused >= 0 {
		focused = w.columns[w.focused].tiles[w.columns[w.focused].active].id
	}
	var columns, parked []columnState
	for index, column := range w.columns {
		if w.parked(index) {
			parked = append(parked, column)
			continue
		}
		for _, tile := range column.tiles {
			columns = append(columns, columnState{tiles: []tileState{tile}})
		}
	}
	slices.SortStableFunc(parked, func(a, b columnState) int { return cmp.Compare(a.tiles[0].slot, b.tiles[0].slot) })
	for _, column := range parked {
		columns = slices.Insert(columns, min(column.tiles[0].slot-1, len(columns)), column)
	}
	for index := range columns {
		tile := &columns[index].tiles[0]
		tile.slot, tile.height, tile.presetHeight = 0, 0, false
		columns[index].display = w.defaultDisplay
		if tile.id == focused {
			w.focused = index
		}
	}
	w.columns = columns
}

// ownColumn gives a window its own column, for it to be parked there, and
// returns the column. The window remembers its place.
func (w *Workspace) ownColumn(id uint64) int {
	index, tileIndex, _ := w.locationOf(id)
	if w.mode != ModeMaster {
		if len(w.columns[index].tiles) > 1 && w.columns[index].display != ColumnDisplayTabbed {
			w.ConsumeOrExpelWindowRight(&id)
			index, _, _ = w.locationOf(id)
		}
		return index
	}
	if w.parked(index) {
		return index
	}
	column := &w.columns[index]
	column.tiles[tileIndex].slot = w.flatIndex(index, tileIndex) + 1
	if len(column.tiles) == 1 {
		return index
	}
	tile := column.tiles[tileIndex]
	focused := w.focused == index && column.active == tileIndex
	column.tiles = slices.Delete(column.tiles, tileIndex, tileIndex+1)
	if tileIndex < column.active || column.active == len(column.tiles) {
		column.active--
	}
	w.columns = append(w.columns, columnState{tiles: []tileState{tile}})
	if focused {
		w.focused = len(w.columns) - 1
	}
	return len(w.columns) - 1
}

// flatIndex is a tile's place among the arranged windows.
func (w *Workspace) flatIndex(column, tile int) int {
	switch arranged := w.arranged(); {
	case arranged == 0:
		return 0
	case column > 0 && arranged == 1:
		return len(w.columns[0].tiles)
	case column > 1:
		return len(w.columns[0].tiles) + len(w.columns[1].tiles)
	case column == 1:
		return len(w.columns[0].tiles) + tile
	}
	return tile
}

// insertTile puts a tile at a place among the arranged windows.
func (w *Workspace) insertTile(tile tileState, place int, focus bool) {
	tile.slot = 0
	if w.mode == ModeDwindle && w.tree.leaf(tile.id) == nil {
		w.addSplit(tile.id, w.splitTarget(), true)
	}
	arranged := w.arranged()
	if arranged == 0 {
		w.columns = slices.Insert(w.columns, 0, columnState{tiles: []tileState{tile}})
		if w.focused++; focus || w.focused < 0 {
			w.focused = 0
		}
	} else {
		index := 0
		if masters := len(w.columns[0].tiles); place > masters && arranged == 2 {
			index, place = 1, place-masters
		}
		column := &w.columns[index]
		place = min(max(place, 0), len(column.tiles))
		column.tiles = slices.Insert(column.tiles, place, tile)
		if focus {
			column.active, w.focused = place, index
		} else if place <= column.active {
			column.active++
		}
	}
	if focus {
		w.focusedFloat = 0
	}
	w.revealFocused()
}

// dropTile moves a tiled window of source to a position in w, which stays
// within the column it names.
func (w *Workspace) dropTile(source *Workspace, id uint64, position InsertPosition) {
	index, tileIndex, _ := source.locationOf(id)
	tile := source.columns[index].tiles[tileIndex]
	if w.mode == ModeDwindle {
		target := uint64(0)
		if w.arranged() > 0 && position.InColumn {
			target = w.columns[0].tiles[min(position.Tile, len(w.columns[0].tiles)-1)].id
		}
		if target == id {
			w.FocusWindow(id)
			return
		}
		source.RemoveWindow(id)
		if target == 0 {
			target = w.splitTarget()
		}
		w.addSplit(id, target, position.After)
		w.insertTile(tile, 0, true)
		return
	}
	place := w.flatIndex(position.Column, position.Tile)
	if source == w && !w.parked(index) && w.flatIndex(index, tileIndex) < place {
		place--
	}
	source.RemoveWindow(id)
	count := w.flatIndex(2, 0)
	if position.Column == 0 {
		place = min(place, w.MasterCount()-1)
	} else {
		place = max(place, min(w.MasterCount(), count))
	}
	w.insertTile(tile, min(place, count), true)
}

// masterInsertionAt is InsertionPositionAt: a lone window has a left and a
// right side, two columns have the places between their windows.
func (w *Workspace) masterInsertionAt(x, y float64) InsertPosition {
	arranged := w.arranged()
	contentX := x - float64(w.bounds.X) + float64(w.viewOffset)
	if arranged == 0 {
		return InsertPosition{}
	}
	if arranged == 1 && len(w.columns[0].tiles) == 1 {
		if contentX < float64(w.columnWidthAt(0))/2 {
			return InsertPosition{Column: 0}
		}
		return InsertPosition{Column: 1}
	}
	column := 0
	if arranged == 2 && contentX > float64(w.columnStart(1)-w.gap/2) {
		column = 1
	}
	count := len(w.columns[column].tiles)
	last := w.placementAt(column, count-1)
	nearest, distance := count, math.Abs(float64(last.Y+last.Height)-y)
	for index := range count {
		if d := math.Abs(float64(w.placementAt(column, index).Y) - y); d < distance {
			nearest, distance = index, d
		}
	}
	return InsertPosition{Column: column, Tile: nearest, InColumn: true}
}

// promote exchanges the focused window with the active one of the other
// arranged column and follows it. The sizes stay with the places.
func (w *Workspace) promote(direction int) bool {
	target := w.focused + direction
	if w.focused < 0 || w.focused >= w.arranged() || target < 0 || target >= w.arranged() {
		return false
	}
	a, b := &w.columns[w.focused], &w.columns[target]
	from, to := &a.tiles[a.active], &b.tiles[b.active]
	*from, *to = *to, *from
	from.height, to.height = to.height, from.height
	w.focused = target
	w.revealFocused()
	return true
}

// masterColumnWidth is the width of the master or the stack column.
func (w *Workspace) masterColumnWidth(index int) int {
	if w.arranged() < 2 {
		return max(1, w.bounds.Width-2*w.gap)
	}
	total := max(2, w.bounds.Width-3*w.gap)
	least := min(minMasterTile, total/2)
	most := total - max(least, columnMinWidth(&w.columns[1]))
	master := min(w.proportionPixels(w.masterShare, w.bounds.Width), most)
	master = max(master, least, min(columnMinWidth(&w.columns[0]), total-least))
	if index == 0 {
		return master
	}
	return total - master
}

// setMasterWidth moves the border between the two columns so that the one at
// index gets the size asked for. A parked window goes back to its place.
func (w *Workspace) setMasterWidth(index int, change SizeChange) bool {
	if w.parked(index) {
		return w.unpark(index)
	}
	if w.arranged() < 2 || w.bounds.Width <= w.gap || math.IsNaN(change.Proportion) || math.IsInf(change.Proportion, 0) {
		return false
	}
	share := change.Proportion / 100
	if change.Fixed != 0 {
		if change.Relative {
			change.Fixed += w.columnWidthAt(index)
		}
		share = w.widthShare(change.Fixed)
	} else if change.Relative {
		if index == 0 {
			share += w.masterShare
		} else {
			share += 1 - w.masterShare
		}
	}
	if index == 1 {
		share = 1 - share
	}
	w.masterShare = min(max(share, 0.05), 0.95)
	w.revealFocused()
	return true
}

// unpark ends the maximized states of a window that is given a size.
func (w *Workspace) unpark(index int) bool {
	if w.columns[index].fullscreen {
		return false
	}
	w.columns[index].fullWidth = false
	w.setColumnMaximized(index, false)
	w.revealFocused()
	return true
}

// resizeMasterTile is ResizeWindow for the arranged windows, whose edges are
// shared: the sizes decide where they are.
func (w *Workspace) resizeMasterTile(index, tileIndex, width, height int, options ResizeOptions) bool {
	if w.parked(index) {
		return false
	}
	if w.mode == ModeDwindle {
		return w.resizeDwindleTile(index, tileIndex, width, height, options)
	}
	resized := options.ResizeWidth && w.setMasterWidth(index, SizeChange{Fixed: width})
	if column := &w.columns[index]; options.ResizeHeight && len(column.tiles) > 1 {
		tile := &column.tiles[tileIndex]
		tile.height, tile.presetHeight = clampSizeHint(height, tile.minHeight, tile.maxHeight), false
		resized = true
	}
	return resized
}

// masterTileHeights fills the area's height with a column's windows. Those
// with a height of their own keep it as far as the others have some room; if
// all have one they share the height in proportion.
func (w *Workspace) masterTileHeights(index int) []int {
	tiles := w.columns[index].tiles
	total := max(len(tiles), w.defaultWindowHeight()-w.gap*(len(tiles)-1))
	fixed, automatic := 0, 0
	filler := len(tiles) - 1 // takes what rounding leaves
	for i, tile := range tiles {
		if tile.height > 0 {
			fixed += tile.height
		} else {
			automatic++
			filler = i
		}
	}
	room := total - automatic*min(minMasterTile, total/len(tiles))
	scale := 1.0
	if fixed > 0 && (fixed > room || automatic == 0) {
		scale = float64(room) / float64(fixed)
	}
	heights := make([]int, len(tiles))
	left := total
	for i, tile := range tiles {
		if tile.height > 0 {
			heights[i] = max(1, int(float64(tile.height)*scale))
			left -= heights[i]
		}
	}
	if automatic > 0 {
		each := max(1, left/automatic)
		for i, tile := range tiles {
			if tile.height == 0 {
				heights[i] = each
				left -= each
			}
		}
	}
	heights[filler] = max(1, heights[filler]+left)
	return heights
}

// parkingGap keeps the parked columns and the arranged ones out of each
// other's view, struts and panels included.
func (w *Workspace) parkingGap() int {
	return max(0, w.bounds.X-w.fullscreenBounds.X,
		w.fullscreenBounds.X+w.fullscreenBounds.Width-w.bounds.X-w.bounds.Width)
}
