// Package layout holds compositor-independent column order and viewport geometry.
package layout

import (
	"math"
	"slices"
)

// Bounds describes one workspace's visible output area in layout coordinates.
type Bounds struct {
	X, Y, Width, Height int
}

// Struts are reserved edges of the layout area, Niri's layout.struts. They
// shrink the area on top of what layer-shell exclusive zones already took
// from the output; negative values open it back up.
type Struts struct {
	Left, Right, Top, Bottom float64
}

// Inset returns bounds with the struts removed from each edge. The remaining
// width and height are clamped to zero.
// ponytail: a fractional strut starts the area at the next whole logical pixel
// where Niri takes the next physical one; they differ only at a fractional scale.
func (s Struts) Inset(bounds Bounds) Bounds {
	edges := func(start, size int, before, after float64) (int, int) {
		from := int(math.Ceil(float64(start) + before))
		to := int(math.Floor(float64(start+size) - after))
		return from, max(0, to-from)
	}
	var inset Bounds
	inset.X, inset.Width = edges(bounds.X, bounds.Width, s.Left, s.Right)
	inset.Y, inset.Height = edges(bounds.Y, bounds.Height, s.Top, s.Bottom)
	return inset
}

type PositionChangeKind string

const (
	PositionSetFixed         PositionChangeKind = "SetFixed"
	PositionSetProportion    PositionChangeKind = "SetProportion"
	PositionAdjustFixed      PositionChangeKind = "AdjustFixed"
	PositionAdjustProportion PositionChangeKind = "AdjustProportion"
)

type PositionChange struct {
	Kind  PositionChangeKind
	Value float64
}

// RelativeTo names the corner or edge a floating position is measured from.
// The names are the ones Niri uses.
type RelativeTo string

const (
	RelativeToTopLeft     RelativeTo = "top-left"
	RelativeToTopRight    RelativeTo = "top-right"
	RelativeToBottomLeft  RelativeTo = "bottom-left"
	RelativeToBottomRight RelativeTo = "bottom-right"
	RelativeToTop         RelativeTo = "top"
	RelativeToBottom      RelativeTo = "bottom"
	RelativeToLeft        RelativeTo = "left"
	RelativeToRight       RelativeTo = "right"
)

// FloatingPosition is a floating window's position inside the working area,
// measured from one of the working area's corners or edges.
type FloatingPosition struct {
	X          int
	Y          int
	RelativeTo RelativeTo
}

// resolve turns the position into the top-left corner of a window of the
// given size inside the working area, the way Niri places a floating window
// that has no position of its own.
func (p FloatingPosition) resolve(area Bounds, width, height int) (int, int) {
	x, y := p.X, p.Y
	switch p.RelativeTo {
	case RelativeToTopRight, RelativeToBottomRight, RelativeToRight:
		x = area.Width - width - x
	}
	switch p.RelativeTo {
	case RelativeToBottomLeft, RelativeToBottomRight, RelativeToBottom:
		y = area.Height - height - y
	}
	switch p.RelativeTo {
	case RelativeToTop, RelativeToBottom:
		x += area.Width/2 - width/2
	}
	switch p.RelativeTo {
	case RelativeToLeft, RelativeToRight:
		y += area.Height/2 - height/2
	}
	return area.X + x, area.Y + y
}

// ColumnDisplay controls whether a column's windows are tiled vertically or
// share one tile with only the active window visible.
type ColumnDisplay uint8

const (
	ColumnDisplayNormal ColumnDisplay = iota
	ColumnDisplayTabbed
)

// CenterFocusedColumn is when the view centers the focused column, Niri's
// center-focused-column policy.
type CenterFocusedColumn uint8

const (
	// CenterFocusedColumnNever only scrolls the focused column into view.
	CenterFocusedColumnNever CenterFocusedColumn = iota
	// CenterFocusedColumnAlways keeps the focused column centered.
	CenterFocusedColumnAlways
	// CenterFocusedColumnOnOverflow centers the focused column when it does
	// not fit on screen together with the previously focused one.
	CenterFocusedColumnOnOverflow
)

// Placement is a window's tile in the visible workspace view.
type Placement struct {
	ID              uint64
	Column, Tile    uint32
	Active, Visible bool
	Floating        bool
	// Maximized is a window maximized to the edges, which has no border.
	Maximized bool
	// Fullscreen is a window that covers the whole output.
	Fullscreen          bool
	Display             ColumnDisplay
	X, Y, Width, Height int
}

// TabSide is the side of a tabbed column that holds its tab indicator.
type TabSide uint8

const (
	TabLeft TabSide = iota
	TabRight
	TabTop
	TabBottom
)

// TabSpace is the room a tabbed column keeps inside it for its tab
// indicator, Niri's place-within-column. A zero Size keeps none.
type TabSpace struct {
	Size           int
	Side           TabSide
	HideWhenSingle bool
}

// InsertPosition is a column boundary or an insertion point inside a column.
type InsertPosition struct {
	Column   int
	Tile     int
	InColumn bool
	// After is, in ModeDwindle, which half of the tile the window takes.
	After bool
}

// SetWindowFloating moves one window between the tiled and floating layers.
func (w *Workspace) SetWindowFloating(id uint64, floating bool, bounds Bounds) bool {
	floatIndex := w.floatingIndexOf(id)
	if floating == (floatIndex >= 0) {
		return false
	}
	if floating {
		columnIndex, tileIndex, ok := w.locationOf(id)
		if !ok {
			return false
		}
		column := &w.columns[columnIndex]
		fullscreen := column.fullscreen
		column.fullscreen = false
		placement := w.placementAt(columnIndex, tileIndex)
		column.fullscreen = fullscreen
		tile := column.tiles[tileIndex]
		wasFocused := w.focusedFloat == 0 && w.focused == columnIndex && column.active == tileIndex
		if tile.hasFloatingBounds {
			bounds = tile.floatingBounds
		} else if bounds.Width <= 0 || bounds.Height <= 0 {
			bounds = Bounds{X: placement.X, Y: placement.Y, Width: placement.Width, Height: placement.Height}
		}
		bounds.Width = clampSizeHint(bounds.Width, tile.minWidth, tile.maxWidth)
		bounds.Height = clampSizeHint(bounds.Height, tile.minHeight, tile.maxHeight)
		tile.floatingBounds, tile.hasFloatingBounds = bounds, true
		f := floatingState{
			tile: tile, bounds: bounds, column: columnIndex, tileIndex: tileIndex,
			columnWidth: column.width, restoreTileGroup: len(column.tiles) > 1,
		}
		column.tiles = append(column.tiles[:tileIndex], column.tiles[tileIndex+1:]...)
		if tileIndex < column.active {
			column.active--
		} else if tileIndex == column.active && column.active == len(column.tiles) {
			column.active--
		}
		if len(column.tiles) == 0 {
			w.removeColumn(columnIndex)
		}
		w.floating = append(w.floating, f)
		w.raiseDialogsOf(id)
		if wasFocused {
			w.focusedFloat = id
		}
		w.revealFocused()
		return true
	}

	f := w.floating[floatIndex]
	w.floating = append(w.floating[:floatIndex], w.floating[floatIndex+1:]...)
	if w.mode != ModeScrolling {
		if w.activeFloat == id {
			w.activeFloat = 0
		}
		place := w.flatIndex(f.column, f.tileIndex)
		if f.tile.slot > 0 {
			place = f.tile.slot - 1
		}
		w.insertTile(f.tile, place, w.focusedFloat == id)
		return true
	}
	columnIndex := min(f.column, len(w.columns))
	if f.restoreTileGroup && columnIndex < len(w.columns) {
		w.endFullForStack(columnIndex)
		column := &w.columns[columnIndex]
		tileIndex := min(f.tileIndex, len(column.tiles))
		column.tiles = append(column.tiles, tileState{})
		copy(column.tiles[tileIndex+1:], column.tiles[tileIndex:])
		column.tiles[tileIndex] = f.tile
		if tileIndex <= column.active && len(column.tiles) > 1 {
			column.active++
		}
	} else {
		w.insertColumn(columnIndex, columnState{tiles: []tileState{f.tile}, display: w.defaultDisplay, width: f.columnWidth},
			w.focusedFloat == id)
	}
	if w.focusedFloat == id {
		w.focusedFloat = 0
		w.activateColumn(columnIndex)
		if w.activeFloat == id {
			w.activeFloat = 0
		}
		if f.restoreTileGroup && columnIndex < len(w.columns) {
			w.columns[columnIndex].active = min(f.tileIndex, len(w.columns[columnIndex].tiles)-1)
		}
	} else if w.activeFloat == id {
		w.activeFloat = 0
	}
	w.revealFocused()
	return true
}

// SetFloatingGeometry updates a floating window's output-relative rectangle.
func (w *Workspace) SetFloatingGeometry(id uint64, bounds Bounds) bool {
	index := w.floatingIndexOf(id)
	if index < 0 || bounds.Width <= 0 || bounds.Height <= 0 {
		return false
	}
	floating := &w.floating[index]
	bounds.Width = clampSizeHint(bounds.Width, floating.tile.minWidth, floating.tile.maxWidth)
	bounds.Height = clampSizeHint(bounds.Height, floating.tile.minHeight, floating.tile.maxHeight)
	if floating.bounds == bounds {
		return false
	}
	if bounds.Width != floating.bounds.Width {
		floating.tile.presetWidth = false
	}
	if bounds.Height != floating.bounds.Height {
		floating.tile.presetHeight = false
	}
	floating.bounds = bounds
	floating.tile.floatingBounds = bounds
	floating.tile.hasFloatingBounds = true
	return true
}

// SetSavedFloatingGeometry updates the rectangle a tiled window will use when floated.
func (w *Workspace) SetSavedFloatingGeometry(id uint64, bounds Bounds) bool {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return false
	}
	if index := w.floatingIndexOf(id); index >= 0 {
		return w.SetFloatingGeometry(id, bounds)
	}
	columnIndex, tileIndex, ok := w.locationOf(id)
	if !ok {
		return false
	}
	tile := &w.columns[columnIndex].tiles[tileIndex]
	bounds.Width = clampSizeHint(bounds.Width, tile.minWidth, tile.maxWidth)
	bounds.Height = clampSizeHint(bounds.Height, tile.minHeight, tile.maxHeight)
	if tile.hasFloatingBounds && tile.floatingBounds == bounds {
		return false
	}
	tile.floatingBounds, tile.hasFloatingBounds = bounds, true
	return true
}

// MoveFloatingWindow changes a window's floating position, retaining it when
// the window is tiled so a later move-to-floating uses the requested position.
func (w *Workspace) MoveFloatingWindow(id uint64, x, y PositionChange) bool {
	if id == 0 || !validPositionChange(x) || !validPositionChange(y) {
		return false
	}
	floatIndex := w.floatingIndexOf(id)
	var tile *tileState
	var bounds Bounds
	if floatIndex >= 0 {
		bounds = w.floating[floatIndex].bounds
		tile = &w.floating[floatIndex].tile
	} else {
		columnIndex, tileIndex, ok := w.locationOf(id)
		if !ok {
			return false
		}
		tile = &w.columns[columnIndex].tiles[tileIndex]
		if tile.hasFloatingBounds {
			bounds = tile.floatingBounds
		} else {
			if !positionIsSet(x.Kind) || !positionIsSet(y.Kind) {
				return false
			}
			placement := w.placementAt(columnIndex, tileIndex)
			bounds.Width, bounds.Height = placement.Width, placement.Height
		}
	}

	bounds.X = applyPositionChange(x, bounds.X, w.bounds.X, w.bounds.Width)
	bounds.Y = applyPositionChange(y, bounds.Y, w.bounds.Y, w.bounds.Height)
	if floatIndex >= 0 {
		return w.SetFloatingGeometry(id, bounds)
	}
	if tile.hasFloatingBounds && tile.floatingBounds == bounds {
		return false
	}
	tile.floatingBounds, tile.hasFloatingBounds = bounds, true
	return true
}

func validPositionChange(change PositionChange) bool {
	if math.IsNaN(change.Value) || math.IsInf(change.Value, 0) {
		return false
	}
	switch change.Kind {
	case PositionSetFixed, PositionSetProportion, PositionAdjustFixed, PositionAdjustProportion:
		return true
	default:
		return false
	}
}

func positionIsSet(kind PositionChangeKind) bool {
	return kind == PositionSetFixed || kind == PositionSetProportion
}

func applyPositionChange(change PositionChange, current, origin, length int) int {
	position := float64(current)
	areaOrigin, areaLength := float64(origin), float64(length)
	switch change.Kind {
	case PositionSetFixed:
		position = areaOrigin + change.Value
	case PositionSetProportion:
		proportion := min(10000.0, max(0.0, change.Value/100))
		position = areaOrigin + areaLength*proportion
	case PositionAdjustFixed:
		position += change.Value
	case PositionAdjustProportion:
		currentProportion := (position - areaOrigin) / max(areaLength, 1)
		proportion := min(10000.0, max(0.0, currentProportion+change.Value/100))
		position = areaOrigin + areaLength*proportion
	}
	const minScenePosition = -1 << 31
	const maxScenePosition = 1<<31 - 1
	if position <= minScenePosition {
		return minScenePosition
	}
	if position >= maxScenePosition {
		return maxScenePosition
	}
	return int(math.Round(position))
}

// ResizeOptions selects the changed axes and the edges fixed by a resize.
type ResizeOptions struct {
	ResizeWidth, ResizeHeight bool
	AnchorRight, AnchorBottom bool
}

type tileState struct {
	id uint64
	// parent is the window this one is a dialog of, 0 for none.
	parent               uint64
	height               int
	minWidth, maxWidth   int
	minHeight, maxHeight int
	yOffset              int
	floatingBounds       Bounds
	hasFloatingBounds    bool
	// restoreToFloating records a floating window maximized into tiling.
	restoreToFloating bool
	// presetHeight remembers the preset window height in use.
	presetHeight    bool
	presetHeightIdx int
	// presetWidth belongs to a floating window; tiled widths belong to its column.
	presetWidth    bool
	presetWidthIdx int
	// slot is one more than the place among the arranged windows that a window
	// that was parked goes back to outside ModeScrolling.
	slot int
}

// columnWidth is a width that was given to a column: pixels, or a share of the
// working width, which follows a change of the area. The zero value is the
// workspace's default width.
type columnWidth struct {
	pixels       int
	share        float64
	proportional bool
}

type columnState struct {
	tiles   []tileState
	active  int
	display ColumnDisplay
	width   columnWidth
	// fullWidth makes the column take the whole working width.
	fullWidth bool
	// maximized uses the parent usable area, ignoring struts and gaps, and
	// fullscreen the whole output. A column that is fullscreen keeps its
	// maximized state for afterwards. Only a tabbed column can be either with
	// more than one window in it.
	maximized, fullscreen bool
	// presetWidth remembers the preset column width in use.
	presetWidth    bool
	presetWidthIdx int
}

type floatingState struct {
	tile              tileState
	bounds            Bounds
	column, tileIndex int
	columnWidth       columnWidth
	restoreTileGroup  bool
}

// Workspace is one horizontal strip of columns. A column can contain multiple
// windows; focus is a column and an active window within that column.
type Workspace struct {
	bounds           Bounds
	maximizedBounds  Bounds
	fullscreenBounds Bounds
	columnWidth      int
	gap              int
	columns          []columnState
	floating         []floatingState
	focused          int
	focusedFloat     uint64
	activeFloat      uint64
	viewOffset       int
	// returnView is set while the focused column was opened from the one on its
	// left: removing it goes back there, Niri's activate_prev_column_on_removal.
	// restoreView is the view to go back to when the focused column stops being
	// maximized or fullscreen. The two are offsets from the start of the column they return to.
	returnView, restoreView *int
	presetColumnWidths      []PresetSize
	presetWindowHeights     []PresetSize
	defaultDisplay          ColumnDisplay
	centerFocusedColumn     CenterFocusedColumn
	// alwaysCenterSingleColumn centers a lone column whatever
	// centerFocusedColumn says, Niri's always-center-single-column.
	alwaysCenterSingleColumn bool
	tabSpace                 TabSpace
	mode                     Mode
	masterCount              int
	// masterShare is the master column's share of the width, masterDefault the
	// one it was given last.
	masterShare, masterDefault float64
	// tree says how ModeDwindle divides the area. splitNext is the window whose
	// place the next new one shares, if not the active one's.
	tree      *split
	splitNext uint64
	// reorient is set when windows came or went since the tree was oriented,
	// for an area of orientedFor.
	reorient    bool
	orientedFor Bounds
}

const directionalMovePixels = 50

// SetDefaultColumnDisplay sets the display mode that new columns start in.
// Columns that already exist keep their display.
func (w *Workspace) SetDefaultColumnDisplay(display ColumnDisplay) {
	w.defaultDisplay = display
}

// SetTabSpace sets the room tabbed columns keep for their tab indicator.
func (w *Workspace) SetTabSpace(space TabSpace) {
	w.tabSpace = space
}

// SetCenterFocusedColumn sets when the view centers the focused column.
func (w *Workspace) SetCenterFocusedColumn(mode CenterFocusedColumn) {
	w.centerFocusedColumn = mode
}

// SetAlwaysCenterSingleColumn sets whether the view centers the focused
// column while the workspace has one column.
func (w *Workspace) SetAlwaysCenterSingleColumn(on bool) {
	w.alwaysCenterSingleColumn = on
}

// centeringFocusedColumn reports whether the view keeps the focused column
// centered, Niri's is_centering_focused_column.
func (w *Workspace) centeringFocusedColumn() bool {
	return w.centerFocusedColumn == CenterFocusedColumnAlways ||
		(w.alwaysCenterSingleColumn && len(w.columns) <= 1)
}

// NewWorkspace creates an empty workspace with fixed column width and gap.
func NewWorkspace(bounds Bounds, columnWidth, gap int) *Workspace {
	w := &Workspace{focused: -1}
	w.SetGeometry(bounds, columnWidth, gap)
	return w
}

// SetGeometry updates the view size and recomputes the focused column's offset.
func (w *Workspace) SetGeometry(bounds Bounds, columnWidth, gap int) {
	if bounds.Width < 0 {
		bounds.Width = 0
	}
	if bounds.Height < 0 {
		bounds.Height = 0
	}
	if columnWidth < 0 {
		columnWidth = 0
	}
	if gap < 0 {
		gap = 0
	}
	if w.bounds != bounds {
		for i := range w.floating {
			w.floating[i].bounds = RemapFloatingBounds(w.bounds, bounds, w.floating[i].bounds)
			w.floating[i].tile.floatingBounds = w.floating[i].bounds
		}
	}
	w.bounds = bounds
	w.maximizedBounds, w.fullscreenBounds = bounds, bounds
	w.columnWidth = columnWidth
	w.gap = gap
	w.revealFocused()
}

// AddWindow inserts a new column immediately to the right of the focused one.
func (w *Workspace) AddWindow(id uint64) {
	if id == 0 || w.indexOf(id) >= 0 || w.floatingIndexOf(id) >= 0 {
		return
	}
	idx := 0
	if w.focused >= 0 {
		idx = w.focused + 1
	}
	w.insertColumn(idx, columnState{tiles: []tileState{{id: id}}, display: w.defaultDisplay}, true)
	w.focusedFloat = 0
	w.revealFocused()
}

// AddWindowNextTo adds a window in the column after nextTo's, or after the
// focused one when nextTo floats, as Niri's add_tile_right_of. Without focus
// the focused window keeps its focus and its place on screen.
func (w *Workspace) AddWindowNextTo(id, nextTo uint64, focus bool) {
	if id == 0 || w.indexOf(id) >= 0 || w.floatingIndexOf(id) >= 0 {
		return
	}
	idx := w.focused + 1
	if column, _, ok := w.locationOf(nextTo); ok {
		idx = column + 1
	}
	w.splitNext = nextTo
	w.insertColumn(idx, columnState{tiles: []tileState{{id: id}}, display: w.defaultDisplay}, focus)
	if focus {
		w.focusedFloat = 0
	}
	w.revealFocused()
}

// activateColumn focuses a column. A view saved for the one that had the focus
// is of no use after that.
func (w *Workspace) activateColumn(index int) {
	if index != w.focused {
		w.returnView, w.restoreView = nil, nil
	}
	w.focused = index
}

// insertColumn puts a column at index and focuses it when asked to. The column
// that had the focus keeps its place on screen.
func (w *Workspace) insertColumn(index int, column columnState, activate bool) {
	start := w.focusedColumnStart()
	var returnView *int
	if w.focused >= 0 && index == w.focused+1 {
		returnView = new(w.viewOffset - start)
	}
	w.columns = slices.Insert(w.columns, index, column)
	if w.focused >= index {
		w.focused++
		w.viewOffset += w.focusedColumnStart() - start
	}
	if activate || w.focused < 0 {
		w.activateColumn(index)
		w.returnView = returnView
	}
}

// removeColumn takes a column out of the strip. The focused column keeps its
// place on screen; when it is the one that goes, the focus returns to the column
// it was opened from, or moves to the next one.
func (w *Workspace) removeColumn(index int) {
	start := w.focusedColumnStart()
	returnView := w.returnView
	if index <= w.focused {
		w.returnView = nil
	}
	if index == w.focused {
		w.restoreView = nil
	}
	w.columns = slices.Delete(w.columns, index, index+1)
	switch {
	case len(w.columns) == 0:
		w.focused, w.viewOffset = -1, 0
	case index < w.focused:
		w.focused--
		w.viewOffset += w.focusedColumnStart() - start
	case index == w.focused && returnView != nil && index > 0:
		w.focused--
		w.viewOffset = w.focusedColumnStart() + *returnView
	case w.focused == len(w.columns):
		w.focused--
	}
}

// focusedColumnStart is where the focused column starts in the strip.
func (w *Workspace) focusedColumnStart() int {
	if w.focused < 0 || w.focused >= len(w.columns) {
		return 0
	}
	return w.columnStart(w.focused)
}

// columnFor is a column of w for a window taken out of source: it keeps the
// width, and the maximized and fullscreen states.
func (w *Workspace) columnFor(tile tileState, source columnState) columnState {
	return columnState{
		tiles: []tileState{tile}, display: w.defaultDisplay, width: source.width,
		maximized: source.maximized, fullscreen: source.fullscreen,
	}
}

// RemoveWindow removes a mapped window, keeping its column while other windows remain.
func (w *Workspace) RemoveWindow(id uint64) {
	if index := w.floatingIndexOf(id); index >= 0 {
		w.floating = append(w.floating[:index], w.floating[index+1:]...)
		if w.activeFloat == id {
			w.activeFloat = 0
			if len(w.floating) != 0 {
				w.activeFloat = w.floating[len(w.floating)-1].tile.id
			}
		}
		if w.focusedFloat == id {
			w.focusedFloat = w.activeFloat
		}
		return
	}
	columnIndex, tileIndex, ok := w.locationOf(id)
	if !ok {
		return
	}
	column := &w.columns[columnIndex]
	column.tiles = append(column.tiles[:tileIndex], column.tiles[tileIndex+1:]...)
	if tileIndex < column.active {
		column.active--
	} else if tileIndex == column.active && column.active == len(column.tiles) {
		column.active--
	}
	if len(column.tiles) != 0 {
		w.revealFocused()
		return
	}
	w.removeColumn(columnIndex)
	w.revealFocused()
}

// MoveWindowTo transfers one tile to a new column on target while preserving
// its constraints, resize state, floating rectangle, and stable ID.
func (w *Workspace) MoveWindowTo(target *Workspace, id uint64) bool {
	if target == nil || target == w || target.indexOf(id) >= 0 || target.floatingIndexOf(id) >= 0 {
		return false
	}
	floatingIndex := w.floatingIndexOf(id)
	if floatingIndex >= 0 {
		floating := w.floating[floatingIndex]
		floating.bounds = RemapFloatingBounds(w.bounds, target.bounds, floating.bounds)
		floating.tile.floatingBounds = floating.bounds
		w.RemoveWindow(id)
		target.AddWindow(id)
		column, tile, ok := target.locationOf(id)
		if !ok {
			return false
		}
		target.columns[column].tiles[tile] = floating.tile
		target.columns[column].width = floating.columnWidth
		return target.SetWindowFloating(id, true, floating.bounds)
	}

	column, tile, ok := w.locationOf(id)
	if !ok {
		return false
	}
	window := w.columns[column].tiles[tile]
	moved := target.columnFor(window, w.columns[column])
	w.RemoveWindow(id)
	target.AddWindow(id)
	newColumn, newTile, ok := target.locationOf(id)
	if !ok {
		return false
	}
	moved.tiles[0].slot = 0
	if w.mode != ModeScrolling {
		moved.tiles[0].height = 0
	}
	if target.mode != ModeScrolling {
		target.columns[newColumn].tiles[newTile] = moved.tiles[0]
		if moved.maximized || moved.fullscreen {
			own := &target.columns[target.ownColumn(id)]
			own.maximized, own.fullscreen = moved.maximized, moved.fullscreen
		}
	} else {
		target.columns[newColumn] = moved
	}
	target.revealFocused()
	return true
}

// InsertionPositionAt chooses the closest column or tile boundary in workspace coordinates.
func (w *Workspace) InsertionPositionAt(x, y float64) InsertPosition {
	if w.mode == ModeDwindle {
		return w.dwindleInsertionAt(x, y)
	}
	if w.mode != ModeScrolling {
		return w.masterInsertionAt(x, y)
	}
	if len(w.columns) == 0 {
		return InsertPosition{}
	}
	contentX := x - float64(w.bounds.X) + float64(w.viewOffset)
	nearestColumn, columnDistance := 0, math.Inf(1)
	for index := range w.columns {
		distance := math.Abs(float64(w.columnStart(index)) - contentX)
		if distance < columnDistance {
			nearestColumn, columnDistance = index, distance
		}
	}
	if contentX < 0 {
		return InsertPosition{Column: 0}
	}
	contentWidth := w.columnStart(len(w.columns)-1) + w.columnWidthAt(len(w.columns)-1)
	if contentX >= float64(contentWidth) {
		return InsertPosition{Column: len(w.columns)}
	}
	column := 0
	for index := range w.columns {
		if float64(w.columnStart(index)) <= contentX {
			column = index
		} else {
			break
		}
	}
	state := &w.columns[column]
	tileIndex, tileDistance := 0, math.Inf(1)
	if state.display == ColumnDisplayTabbed {
		active := min(state.active, len(state.tiles)-1)
		placement := w.placementAt(column, active)
		for _, candidate := range []struct {
			index int
			y     float64
		}{{active, float64(placement.Y)}, {active + 1, float64(placement.Y + placement.Height)}} {
			distance := math.Abs(candidate.y - y)
			if distance < tileDistance {
				tileIndex, tileDistance = candidate.index, distance
			}
		}
	} else {
		for index := range state.tiles {
			placement := w.placementAt(column, index)
			distance := math.Abs(float64(placement.Y) - y)
			if distance < tileDistance {
				tileIndex, tileDistance = index, distance
			}
		}
		last := w.placementAt(column, len(state.tiles)-1)
		if distance := math.Abs(float64(last.Y+last.Height) - y); distance < tileDistance {
			tileIndex, tileDistance = len(state.tiles), distance
		}
	}
	if columnDistance <= tileDistance {
		return InsertPosition{Column: nearestColumn}
	}
	return InsertPosition{Column: column, Tile: tileIndex, InColumn: true}
}

// InsertHintBounds returns the narrow scene rectangle for a pending insertion.
func (w *Workspace) InsertHintBounds(position InsertPosition) Bounds {
	if w.mode == ModeDwindle {
		return w.dwindleHint(position)
	}
	if w.mode != ModeScrolling && !position.InColumn {
		x := w.bounds.X
		if position.Column > 0 {
			x += w.bounds.Width
		}
		return Bounds{X: x - 2, Y: w.bounds.Y, Width: 4, Height: w.bounds.Height}
	}
	if len(w.columns) == 0 || !position.InColumn {
		contentWidth := 0
		if len(w.columns) != 0 {
			last := len(w.columns) - 1
			contentWidth = w.columnStart(last) + w.columnWidthAt(last)
		}
		index := min(max(position.Column, 0), len(w.columns))
		x := w.bounds.X + w.columnStart(index) - w.viewOffset
		if position.Column >= len(w.columns) {
			x = w.bounds.X + contentWidth - w.viewOffset
		}
		return Bounds{X: x - 2, Y: w.bounds.Y, Width: 4, Height: w.bounds.Height}
	}
	column := min(max(position.Column, 0), len(w.columns)-1)
	state := &w.columns[column]
	if len(state.tiles) == 0 {
		return Bounds{}
	}
	x := w.bounds.X + w.columnStart(column) - w.viewOffset
	var y int
	if state.display == ColumnDisplayTabbed {
		active := min(state.active, len(state.tiles)-1)
		placement := w.placementAt(column, active)
		if position.Tile > active {
			y = placement.Y + placement.Height
		} else {
			y = placement.Y
		}
	} else if position.Tile >= len(state.tiles) {
		last := w.placementAt(column, len(state.tiles)-1)
		y = last.Y + last.Height
	} else {
		y = w.placementAt(column, max(0, position.Tile)).Y
	}
	return Bounds{X: x, Y: y - 2, Width: w.columnWidthAt(column), Height: 4}
}

// MoveWindowToPosition commits a tiled move while preserving the tile state.
func (w *Workspace) MoveWindowToPosition(target *Workspace, id uint64, position InsertPosition) bool {
	if target == nil || w.floatingIndexOf(id) >= 0 {
		return false
	}
	sourceColumn, sourceTile, ok := w.locationOf(id)
	if !ok {
		return false
	}
	if target.mode != ModeScrolling {
		target.dropTile(w, id, position)
		return true
	}
	tile := w.columns[sourceColumn].tiles[sourceTile]
	if w.mode != ModeScrolling {
		tile.slot, tile.height = 0, 0
	}
	moved := target.columnFor(tile, w.columns[sourceColumn])
	if target == w {
		w.RemoveWindow(id)
		if sourceColumn < position.Column {
			position.Column--
		} else if sourceColumn == position.Column && position.InColumn && sourceTile < position.Tile {
			position.Tile--
		}
	} else {
		w.RemoveWindow(id)
	}
	if position.InColumn && len(target.columns) > 0 {
		column := min(max(position.Column, 0), len(target.columns)-1)
		target.endFullForStack(column)
		state := &target.columns[column]
		tileIndex := min(max(position.Tile, 0), len(state.tiles))
		state.tiles = append(state.tiles, tileState{})
		copy(state.tiles[tileIndex+1:], state.tiles[tileIndex:])
		state.tiles[tileIndex] = tile
		state.active = tileIndex
		target.activateColumn(column)
		target.focusedFloat = 0
		target.revealFocused()
		return true
	}
	index := min(max(position.Column, 0), len(target.columns))
	target.insertColumn(index, moved, true)
	target.focusedFloat = 0
	target.revealFocused()
	return true
}

// RemapFloatingBounds carries a floating window's relative position to another workspace.
func RemapFloatingBounds(source, target, bounds Bounds) Bounds {
	bounds.X = remapFloatingPosition(bounds.X, source.X, source.Width, target.X, target.Width, bounds.Width)
	bounds.Y = remapFloatingPosition(bounds.Y, source.Y, source.Height, target.Y, target.Height, bounds.Height)
	return bounds
}

func remapFloatingPosition(position, sourceOrigin, sourceSize, targetOrigin, targetSize, windowSize int) int {
	fraction := float64(position-sourceOrigin) / float64(max(sourceSize, 1))
	positionInTarget := float64(targetOrigin) + fraction*float64(targetSize)
	minVisible := math.Max(10, math.Min(float64(windowSize)/4, 75))
	maxOffscreen := math.Max(0, float64(windowSize)-minVisible)
	minPosition := float64(targetOrigin) - maxOffscreen
	maxPosition := float64(targetOrigin+targetSize-windowSize) + maxOffscreen
	return int(math.Round(math.Max(minPosition, math.Min(positionInTarget, maxPosition))))
}

// MoveFocusedColumnTo transfers the focused tiled column, including all of
// its tabs, to target immediately after the target's focused column.
func (w *Workspace) MoveFocusedColumnTo(target *Workspace) bool {
	if target == nil || target == w || w.focused < 0 || w.focused >= len(w.columns) {
		return false
	}
	column := w.columns[w.focused]
	if w.mode != ModeScrolling {
		return w.MoveWindowTo(target, column.tiles[column.active].id)
	}
	for _, tile := range column.tiles {
		if target.indexOf(tile.id) >= 0 || target.floatingIndexOf(tile.id) >= 0 {
			return false
		}
	}
	w.removeColumn(w.focused)
	w.revealFocused()

	targetIndex := 0
	if target.focused >= 0 {
		targetIndex = target.focused + 1
	}
	target.insertColumn(targetIndex, column, true)
	target.focusedFloat = 0
	target.revealFocused()
	return true
}

// FocusedColumnWindowIDs returns the focused column's tile IDs in tab order:
// the windows MoveFocusedColumnTo takes, which is one outside ModeScrolling.
func (w *Workspace) FocusedColumnWindowIDs() []uint64 {
	if w.focused < 0 || w.focused >= len(w.columns) {
		return nil
	}
	tiles := w.columns[w.focused].tiles
	if w.mode != ModeScrolling {
		active := w.columns[w.focused].active
		tiles = tiles[active : active+1]
	}
	ids := make([]uint64, len(tiles))
	for i, tile := range tiles {
		ids[i] = tile.id
	}
	return ids
}

// FocusLeft focuses the previous column when one exists.
func (w *Workspace) FocusLeft() bool {
	if w.mode == ModeDwindle {
		return w.focusToward(-1, 0)
	}
	if w.focused <= 0 {
		return false
	}
	previous := w.focused
	w.activateColumn(w.focused - 1)
	w.revealFocusedFrom(previous)
	return true
}

// FocusRight focuses the next column when one exists.
func (w *Workspace) FocusRight() bool {
	if w.mode == ModeDwindle {
		return w.focusToward(1, 0)
	}
	if w.focused < 0 || w.focused+1 >= len(w.columns) {
		return false
	}
	previous := w.focused
	w.activateColumn(w.focused + 1)
	w.revealFocusedFrom(previous)
	return true
}

// ScrollBy moves the workspace viewport without changing its focused column.
func (w *Workspace) ScrollBy(delta int) bool {
	if w.mode != ModeScrolling {
		return false
	}
	if delta == 0 || len(w.columns) == 0 || w.bounds.Width <= 0 {
		return false
	}
	last := len(w.columns) - 1
	contentWidth := w.columnStart(last) + w.columnWidthAt(last)
	minOffset := min(w.viewOffset, 0)
	offset := min(max(w.viewOffset+delta, minOffset), max(0, contentWidth-w.bounds.Width))
	if offset == w.viewOffset {
		return false
	}
	w.viewOffset = offset
	return true
}

func (w *Workspace) FocusFirst() bool {
	if w.mode == ModeDwindle {
		return w.focusTile(0)
	}
	if w.focused <= 0 || len(w.columns) == 0 {
		return false
	}
	previous := w.focused
	w.activateColumn(0)
	w.revealFocusedFrom(previous)
	return true
}

func (w *Workspace) FocusLast() bool {
	if w.mode == ModeDwindle {
		return w.focusTile(math.MaxInt)
	}
	last := len(w.columns) - 1
	if last < 0 || w.focused == last {
		return false
	}
	previous := w.focused
	w.activateColumn(last)
	w.revealFocusedFrom(previous)
	return true
}

// MoveLeft swaps the focused column with the one to its left.
func (w *Workspace) MoveLeft() bool {
	if w.mode == ModeDwindle {
		return w.swapToward(-1, 0)
	}
	if w.mode != ModeScrolling {
		return w.promote(-1)
	}
	if w.focused <= 0 {
		return false
	}
	w.columns[w.focused], w.columns[w.focused-1] = w.columns[w.focused-1], w.columns[w.focused]
	w.activateColumn(w.focused - 1)
	w.revealFocused()
	return true
}

// MoveRight swaps the focused column with the one to its right.
func (w *Workspace) MoveRight() bool {
	if w.mode == ModeDwindle {
		return w.swapToward(1, 0)
	}
	if w.mode != ModeScrolling {
		return w.promote(1)
	}
	if w.focused < 0 || w.focused+1 >= len(w.columns) {
		return false
	}
	w.columns[w.focused], w.columns[w.focused+1] = w.columns[w.focused+1], w.columns[w.focused]
	w.activateColumn(w.focused + 1)
	w.revealFocused()
	return true
}

func (w *Workspace) MoveFirst() bool {
	if w.mode == ModeDwindle {
		return w.swapWithTile(0)
	}
	if w.mode != ModeScrolling {
		return w.promote(-1)
	}
	if w.focused <= 0 {
		return false
	}
	column := w.columns[w.focused]
	copy(w.columns[1:w.focused+1], w.columns[:w.focused])
	w.columns[0] = column
	w.activateColumn(0)
	w.revealFocused()
	return true
}

func (w *Workspace) MoveLast() bool {
	if w.mode == ModeDwindle {
		return w.swapWithTile(math.MaxInt)
	}
	if w.mode != ModeScrolling {
		return w.promote(1)
	}
	last := len(w.columns) - 1
	if w.focused < 0 || w.focused >= last {
		return false
	}
	column := w.columns[w.focused]
	copy(w.columns[w.focused:last], w.columns[w.focused+1:])
	w.columns[last] = column
	w.activateColumn(last)
	w.revealFocused()
	return true
}

// FocusColumn focuses the 1-based column index (0 counts as 1, past the end
// clamps), leaving floating focus first, as Niri's Workspace::focus_column.
func (w *Workspace) FocusColumn(index int) bool {
	if len(w.columns) == 0 {
		return false
	}
	changed := w.focusedFloat != 0 && w.FocusTiling()
	if w.mode == ModeDwindle {
		return w.focusTile(index-1) || changed
	}
	previous := w.focused
	target := min(max(index-1, 0), len(w.columns)-1)
	if target != w.focused {
		w.activateColumn(target)
		changed = true
	}
	w.revealFocusedFrom(previous)
	return changed
}

// FocusColumnRightOrFirst wraps from the last column to the first.
func (w *Workspace) FocusColumnRightOrFirst() bool { return w.FocusRight() || w.FocusFirst() }

// FocusColumnLeftOrLast wraps from the first column to the last.
func (w *Workspace) FocusColumnLeftOrLast() bool { return w.FocusLeft() || w.FocusLast() }

// FocusWindowTop focuses the focused column's first tile, or the topmost
// floating window while floating is focused (Niri's focus_window_top).
func (w *Workspace) FocusWindowTop() bool { return w.focusWindowEnd(false) }

// FocusWindowBottom focuses the column's last tile, or the bottommost float.
func (w *Workspace) FocusWindowBottom() bool { return w.focusWindowEnd(true) }

func (w *Workspace) focusWindowEnd(bottom bool) bool {
	if w.focusedFloat != 0 {
		best := -1
		for i, floating := range w.floating {
			if best < 0 || (bottom && floating.bounds.Y > w.floating[best].bounds.Y) ||
				(!bottom && floating.bounds.Y < w.floating[best].bounds.Y) {
				best = i
			}
		}
		return best >= 0 && w.focusFloating(best)
	}
	if w.focused < 0 || w.focused >= len(w.columns) {
		return false
	}
	if w.mode == ModeDwindle {
		direction, moved := -1, false
		if bottom {
			direction = 1
		}
		for w.focusToward(0, direction) {
			moved = true
		}
		return moved
	}
	column := &w.columns[w.focused]
	target := 0
	if bottom {
		target = len(column.tiles) - 1
	}
	if column.active == target {
		return false
	}
	column.active = target
	return true
}

// FocusWindowDownOrTop wraps from the bottom tile to the top one.
func (w *Workspace) FocusWindowDownOrTop() bool { return w.FocusWindowDown() || w.FocusWindowTop() }

// FocusWindowUpOrBottom wraps from the top tile to the bottom one.
func (w *Workspace) FocusWindowUpOrBottom() bool { return w.FocusWindowUp() || w.FocusWindowBottom() }

// FocusWindowDownOrColumnLeft focuses the tile below, or else the column to
// the left; floating focus only moves vertically (Niri's focus_down_or_left).
func (w *Workspace) FocusWindowDownOrColumnLeft() bool { return w.focusVerticalOr(1, w.FocusLeft) }

// FocusWindowDownOrColumnRight focuses the tile below, or else the next column.
func (w *Workspace) FocusWindowDownOrColumnRight() bool { return w.focusVerticalOr(1, w.FocusRight) }

// FocusWindowUpOrColumnLeft focuses the tile above, or else the previous column.
func (w *Workspace) FocusWindowUpOrColumnLeft() bool { return w.focusVerticalOr(-1, w.FocusLeft) }

// FocusWindowUpOrColumnRight focuses the tile above, or else the next column.
func (w *Workspace) FocusWindowUpOrColumnRight() bool { return w.focusVerticalOr(-1, w.FocusRight) }

func (w *Workspace) focusVerticalOr(direction int, fallback func() bool) bool {
	if w.focusWindowVertical(direction) {
		return true
	}
	return w.focusedFloat == 0 && fallback()
}

// MoveColumnToIndex moves the focused column to the 1-based index (0 counts
// as 1, past the end clamps); it does nothing while floating is focused.
func (w *Workspace) MoveColumnToIndex(index int) bool {
	if w.focusedFloat != 0 || w.focused < 0 || w.focused >= len(w.columns) {
		return false
	}
	if w.mode == ModeDwindle {
		return w.swapWithTile(index - 1)
	}
	target := min(max(index-1, 0), len(w.columns)-1)
	if target == w.focused {
		return false
	}
	if w.mode != ModeScrolling {
		return w.promote(target - w.focused)
	}
	column := w.columns[w.focused]
	w.columns = append(w.columns[:w.focused], w.columns[w.focused+1:]...)
	w.columns = append(w.columns[:target], append([]columnState{column}, w.columns[target:]...)...)
	w.activateColumn(target)
	w.revealFocused()
	return true
}

// SwapWindowLeft exchanges the active tile with the previous column's active
// tile and follows it, as Niri's swap_window_in_direction.
func (w *Workspace) SwapWindowLeft() bool { return w.swapWindow(-1) }

// SwapWindowRight exchanges the active tile with the next column's.
func (w *Workspace) SwapWindowRight() bool { return w.swapWindow(1) }

func (w *Workspace) swapWindow(direction int) bool {
	if w.focusedFloat != 0 || w.focused < 0 || w.focused >= len(w.columns) {
		return false
	}
	if w.mode == ModeDwindle {
		return w.swapToward(direction, 0)
	}
	target := w.focused + direction
	if target < 0 || target >= len(w.columns) {
		return false
	}
	if w.mode != ModeScrolling {
		return w.promote(direction)
	}
	source, other := &w.columns[w.focused], &w.columns[target]
	if len(source.tiles) == 1 && len(other.tiles) == 1 {
		// Niri moves the whole column then, width and all.
		if direction < 0 {
			return w.MoveLeft()
		}
		return w.MoveRight()
	}
	// Tiles carry their own sizes; column widths stay with the columns,
	// which is what Niri's remove/add sequence leaves.
	source.tiles[source.active], other.tiles[other.active] = other.tiles[other.active], source.tiles[source.active]
	w.activateColumn(target)
	w.revealFocused()
	return true
}

// ConsumeWindowIntoColumn moves the first window of the next column into the
// focused column. The focused window remains active, matching Niri's action.
func (w *Workspace) ConsumeWindowIntoColumn() bool {
	if w.mode != ModeScrolling {
		return false
	}
	if w.focused < 0 || w.focused+1 >= len(w.columns) {
		return false
	}
	source := &w.columns[w.focused+1]
	if len(source.tiles) == 0 {
		return false
	}
	tile := source.tiles[0]
	source.tiles = source.tiles[1:]
	if source.active > 0 {
		source.active--
	}
	if len(source.tiles) == 0 {
		w.columns = append(w.columns[:w.focused+1], w.columns[w.focused+2:]...)
	}
	w.endFullForStack(w.focused)
	target := &w.columns[w.focused]
	target.tiles = append(target.tiles, tile)
	w.revealFocused()
	return true
}

// ExpelWindowFromColumn moves the bottom window of the focused column into a
// new column to its right without changing the focused column.
func (w *Workspace) ExpelWindowFromColumn() bool {
	if w.mode != ModeScrolling {
		return false
	}
	if w.focused < 0 || w.focused >= len(w.columns) {
		return false
	}
	source := &w.columns[w.focused]
	if len(source.tiles) < 2 {
		return false
	}
	last := len(source.tiles) - 1
	tile := source.tiles[last]
	source.tiles = source.tiles[:last]
	if source.active >= last {
		source.active = last - 1
	}
	idx := w.focused + 1
	w.columns = append(w.columns, columnState{})
	copy(w.columns[idx+1:], w.columns[idx:])
	w.columns[idx] = w.columnFor(tile, w.columns[w.focused])
	w.revealFocused()
	return true
}

// ConsumeOrExpelWindowRight consumes a lone window into the adjacent column,
// or expels the selected tile into a new column to the right.
func (w *Workspace) ConsumeOrExpelWindowRight(id *uint64) bool {
	return w.consumeOrExpelWindow(id, 1)
}

// ConsumeOrExpelWindowLeft consumes a lone window into the adjacent column,
// or expels the selected tile into a new column to the left.
func (w *Workspace) ConsumeOrExpelWindowLeft(id *uint64) bool {
	return w.consumeOrExpelWindow(id, -1)
}

func (w *Workspace) consumeOrExpelWindow(id *uint64, direction int) bool {
	if w.mode != ModeScrolling {
		return false
	}
	if id == nil && w.focusedFloat != 0 {
		return false
	}
	var windowID uint64
	if id == nil {
		var ok bool
		windowID, ok = w.FocusedWindow()
		if !ok {
			return false
		}
	} else {
		windowID = *id
	}
	columnIndex, tileIndex, ok := w.locationOf(windowID)
	if !ok {
		return false
	}
	column := &w.columns[columnIndex]
	wasActive := w.focused == columnIndex && w.focusedFloat == 0 && column.active == tileIndex
	tile := column.tiles[tileIndex]
	expelled := w.columnFor(tile, *column)

	if len(column.tiles) == 1 {
		if direction < 0 && columnIndex == 0 || direction > 0 && columnIndex+1 == len(w.columns) {
			return false
		}
		if wasActive && direction < 0 && w.returnView == nil {
			// The column it joins takes the focus, with the view as it is.
			w.returnView = new(w.viewOffset - w.columnStart(columnIndex-1))
		} else if wasActive && direction > 0 {
			w.returnView = nil
		}
		w.RemoveWindow(windowID)
		targetIndex := columnIndex
		if direction < 0 {
			targetIndex--
		}
		w.endFullForStack(targetIndex)
		target := &w.columns[targetIndex]
		target.tiles = append(target.tiles, tile)
		if wasActive {
			target.active = len(target.tiles) - 1
			w.activateColumn(targetIndex)
			w.focusedFloat = 0
		}
		w.revealFocused()
		return true
	}

	w.RemoveWindow(windowID)
	insertAt := columnIndex
	if direction > 0 {
		insertAt++
	}
	w.insertColumn(insertAt, expelled, wasActive)
	if wasActive {
		w.focusedFloat = 0
	}
	w.revealFocused()
	return true
}

// ToggleColumnTabbedDisplay toggles the focused column's display mode.
func (w *Workspace) ToggleColumnTabbedDisplay() bool {
	if w.focused < 0 || w.focused >= len(w.columns) {
		return false
	}
	display := ColumnDisplayTabbed
	if w.columns[w.focused].display == ColumnDisplayTabbed {
		display = ColumnDisplayNormal
	}
	return w.SetColumnDisplay(display)
}

// SetColumnDisplay sets the focused column's display mode.
func (w *Workspace) SetColumnDisplay(display ColumnDisplay) bool {
	if w.mode != ModeScrolling {
		return false
	}
	if w.focused < 0 || w.focused >= len(w.columns) || display > ColumnDisplayTabbed {
		return false
	}
	column := &w.columns[w.focused]
	column.display = display
	if len(column.tiles) > 1 {
		w.endFullForStack(w.focused)
		w.revealFocused()
	}
	return true
}

// HandOverFloating moves a floating window to target, which keeps its view, its
// columns and, unless focus is set, its focused window.
func (w *Workspace) HandOverFloating(target *Workspace, id uint64, focus bool) bool {
	index := w.floatingIndexOf(id)
	if index < 0 || target == nil || target == w {
		return false
	}
	floating := w.floating[index]
	floating.bounds = RemapFloatingBounds(w.bounds, target.bounds, floating.bounds)
	floating.tile.floatingBounds = floating.bounds
	w.RemoveWindow(id)
	target.floating = append(target.floating, floating)
	if focus {
		target.focusedFloat, target.activeFloat = id, id
	}
	return true
}

// WindowOrder returns a copy of the strip's windows, flattened by column and tile.
func (w *Workspace) WindowOrder() []uint64 {
	order := make([]uint64, 0, len(w.floating))
	for _, column := range w.columns {
		for _, tile := range column.tiles {
			order = append(order, tile.id)
		}
	}
	for _, floating := range w.floating {
		order = append(order, floating.tile.id)
	}
	return order
}

// FocusedWindow returns the active column's window, if one exists.
func (w *Workspace) FocusedWindow() (uint64, bool) {
	if w.focusedFloat != 0 && w.floatingIndexOf(w.focusedFloat) >= 0 {
		return w.focusedFloat, true
	}
	if w.focused < 0 || w.focused >= len(w.columns) {
		return 0, false
	}
	column := w.columns[w.focused]
	if column.active < 0 || column.active >= len(column.tiles) {
		return 0, false
	}
	return column.tiles[column.active].id, true
}

// FocusWindow focuses the column and tile containing id, or the floating window
// id, which it raises.
func (w *Workspace) FocusWindow(id uint64) bool {
	if index := w.floatingIndexOf(id); index >= 0 {
		w.focusFloating(index)
		return true
	}
	return w.FocusWindowWithoutRaising(id)
}

// FocusWindowWithoutRaising is FocusWindow for a focus that nobody asked for with
// a click, a key or a request, such as focus-follows-mouse.
func (w *Workspace) FocusWindowWithoutRaising(id uint64) bool {
	if w.floatingIndexOf(id) >= 0 {
		w.focusedFloat = id
		w.activeFloat = id
		return true
	}
	columnIndex, tileIndex, ok := w.locationOf(id)
	if !ok {
		return false
	}
	previous := w.focused
	w.activateColumn(columnIndex)
	w.focusedFloat = 0
	w.columns[columnIndex].active = tileIndex
	w.revealFocusedFrom(previous)
	return true
}

// FocusFloating selects the last active floating window, or the topmost float.
func (w *Workspace) FocusFloating() bool {
	if len(w.floating) == 0 {
		return false
	}
	if w.floatingIndexOf(w.activeFloat) < 0 {
		w.activeFloat = w.floating[len(w.floating)-1].tile.id
	}
	w.focusedFloat = w.activeFloat
	return true
}

// FocusTiling restores the active tiled window when one exists.
func (w *Workspace) FocusTiling() bool {
	if w.focusedFloat == 0 || w.focused < 0 || w.focused >= len(w.columns) {
		return false
	}
	w.focusedFloat = 0
	return true
}

// SwitchFocusFloatingAndTiling toggles focus between the two workspace layers.
func (w *Workspace) SwitchFocusFloatingAndTiling() bool {
	if w.focusedFloat != 0 {
		return w.FocusTiling()
	}
	return w.FocusFloating()
}

// FocusWindowInColumn selects a one-based tile index in the focused column.
func (w *Workspace) FocusWindowInColumn(index uint8) bool {
	if w.focused < 0 || w.focused >= len(w.columns) || index == 0 {
		return false
	}
	column := &w.columns[w.focused]
	idx := int(index) - 1
	if idx >= len(column.tiles) || idx == column.active {
		return false
	}
	column.active = idx
	w.focusedFloat = 0
	w.revealFocused()
	return true
}

// FocusWindowDown activates the nearest lower floating window, or the next
// tile in the focused column, matching Niri's vertical focus action.
func (w *Workspace) FocusWindowDown() bool { return w.focusWindowVertical(1) }

// FocusWindowUp activates the nearest upper floating window, or the previous
// tile in the focused column, matching Niri's vertical focus action.
func (w *Workspace) FocusWindowUp() bool { return w.focusWindowVertical(-1) }

func (w *Workspace) focusWindowVertical(direction int) bool {
	if w.focusedFloat != 0 {
		active := w.floatingIndexOf(w.focusedFloat)
		if active < 0 {
			return false
		}
		center := w.floating[active].bounds.Y + w.floating[active].bounds.Height/2
		nearest, distance := -1, 0
		for i, floating := range w.floating {
			if i == active {
				continue
			}
			otherCenter := floating.bounds.Y + floating.bounds.Height/2
			delta := direction * (otherCenter - center)
			if delta > 0 && (nearest < 0 || delta < distance) {
				nearest, distance = i, delta
			}
		}
		if nearest < 0 {
			return false
		}
		return w.focusFloating(nearest)
	}
	if w.focused < 0 || w.focused >= len(w.columns) {
		return false
	}
	if w.mode == ModeDwindle {
		return w.focusToward(0, direction)
	}
	column := &w.columns[w.focused]
	next := column.active + direction
	if next < 0 || next >= len(column.tiles) {
		return false
	}
	column.active = next
	return true
}

// MoveWindowDown moves a floating window by Niri's 50 logical pixels, or
// swaps the focused tiled window with the next tile in its column.
func (w *Workspace) MoveWindowDown() bool { return w.moveWindowVertical(1) }

// MoveWindowUp moves a floating window by Niri's 50 logical pixels, or swaps
// the focused tiled window with the previous tile in its column.
func (w *Workspace) MoveWindowUp() bool { return w.moveWindowVertical(-1) }

func (w *Workspace) moveWindowVertical(direction int) bool {
	if w.focusedFloat != 0 {
		index := w.floatingIndexOf(w.focusedFloat)
		if index < 0 {
			return false
		}
		bounds := w.floating[index].bounds
		bounds.Y += direction * directionalMovePixels
		return w.SetFloatingGeometry(w.focusedFloat, bounds)
	}
	if w.focused < 0 || w.focused >= len(w.columns) {
		return false
	}
	if w.mode == ModeDwindle {
		return w.swapToward(0, direction)
	}
	column := &w.columns[w.focused]
	next := column.active + direction
	if next < 0 || next >= len(column.tiles) {
		return false
	}
	column.tiles[column.active], column.tiles[next] = column.tiles[next], column.tiles[column.active]
	column.active = next
	return true
}

// SetWindowSizeHints records the xdg-toplevel size bounds for one window.
func (w *Workspace) SetWindowSizeHints(id uint64, minWidth, maxWidth, minHeight, maxHeight int) bool {
	columnIndex, tileIndex, ok := w.locationOf(id)
	if !ok {
		index := w.floatingIndexOf(id)
		if index < 0 {
			return false
		}
		tile := &w.floating[index].tile
		minWidth, maxWidth = max(0, minWidth), max(0, maxWidth)
		minHeight, maxHeight = max(0, minHeight), max(0, maxHeight)
		if tile.minWidth == minWidth && tile.maxWidth == maxWidth &&
			tile.minHeight == minHeight && tile.maxHeight == maxHeight {
			return false
		}
		tile.minWidth, tile.maxWidth = minWidth, maxWidth
		tile.minHeight, tile.maxHeight = minHeight, maxHeight
		bounds := w.floating[index].bounds
		bounds.Width = clampSizeHint(bounds.Width, minWidth, maxWidth)
		bounds.Height = clampSizeHint(bounds.Height, minHeight, maxHeight)
		w.floating[index].bounds = bounds
		tile.floatingBounds = bounds
		return true
	}
	tile := &w.columns[columnIndex].tiles[tileIndex]
	minWidth, maxWidth = max(0, minWidth), max(0, maxWidth)
	minHeight, maxHeight = max(0, minHeight), max(0, maxHeight)
	if tile.minWidth == minWidth && tile.maxWidth == maxWidth &&
		tile.minHeight == minHeight && tile.maxHeight == maxHeight {
		return false
	}
	tile.minWidth, tile.maxWidth = minWidth, maxWidth
	tile.minHeight, tile.maxHeight = minHeight, maxHeight
	w.revealFocused()
	return true
}

// ResizeWindow updates the selected dimensions at the grabbed position,
// keeping the far edge fixed when a left or top resize is clamped.
func (w *Workspace) ResizeWindow(id uint64, x, y, width, height int, options ResizeOptions) bool {
	if index := w.floatingIndexOf(id); index >= 0 {
		if (!options.ResizeWidth && !options.ResizeHeight) ||
			(options.ResizeWidth && width < 1) || (options.ResizeHeight && height < 1) {
			return false
		}
		floating := w.floating[index]
		bounds := floating.bounds
		if options.ResizeWidth {
			resized := clampSizeHint(width, floating.tile.minWidth, floating.tile.maxWidth)
			if options.AnchorRight {
				x += width - resized
			}
			bounds.X, bounds.Width = x, resized
		}
		if options.ResizeHeight {
			resized := clampSizeHint(height, floating.tile.minHeight, floating.tile.maxHeight)
			if options.AnchorBottom {
				y += height - resized
			}
			bounds.Y, bounds.Height = y, resized
		}
		return w.SetFloatingGeometry(id, bounds)
	}
	columnIndex, tileIndex, ok := w.locationOf(id)
	if !ok || (!options.ResizeWidth && !options.ResizeHeight) ||
		(options.ResizeWidth && width < 1) || (options.ResizeHeight && height < 1) {
		return false
	}
	if w.mode != ModeScrolling {
		return w.resizeMasterTile(columnIndex, tileIndex, width, height, options)
	}
	column := &w.columns[columnIndex]
	tile := &column.tiles[tileIndex]
	if options.ResizeWidth && options.AnchorRight {
		x += width - clampSizeHint(width, columnMinWidth(column), columnMaxWidth(column))
	}
	if options.ResizeHeight && options.AnchorBottom {
		y += height - clampSizeHint(height, tile.minHeight, tile.maxHeight)
	}
	if options.ResizeWidth {
		column.width = columnWidth{pixels: width}
		w.viewOffset = w.bounds.X + w.columnStart(columnIndex) - x
	}
	if options.ResizeHeight {
		defaultHeight := w.defaultTileHeight(columnIndex, tileIndex)
		tile.height = height
		if height == defaultHeight {
			tile.height = 0
		}
		tile.yOffset = y - w.tileBaseY(columnIndex, tileIndex)
	}
	w.revealFocused()
	return true
}

// Placement returns a window's current tile in output layout coordinates.
func (w *Workspace) Placement(id uint64) (Placement, bool) {
	if index := w.floatingIndexOf(id); index >= 0 {
		floating := w.floating[index]
		return Placement{
			ID: id, Active: w.focusedFloat == id, Visible: w.floatingVisible(), Floating: true,
			X: floating.bounds.X, Y: floating.bounds.Y,
			Width: floating.bounds.Width, Height: floating.bounds.Height,
		}, true
	}
	columnIndex, tileIndex, ok := w.locationOf(id)
	if !ok {
		return Placement{}, false
	}
	return w.placementAt(columnIndex, tileIndex), true
}

// Placements returns every tile in column and tile order.
func (w *Workspace) Placements() []Placement {
	placements := make([]Placement, 0)
	for columnIndex, column := range w.columns {
		for tileIndex := range column.tiles {
			placements = append(placements, w.placementAt(columnIndex, tileIndex))
		}
	}
	for _, floating := range w.floating {
		placements = append(placements, Placement{
			ID: floating.tile.id, Active: w.focusedFloat == floating.tile.id,
			Visible: w.floatingVisible(), Floating: true, X: floating.bounds.X, Y: floating.bounds.Y,
			Width: floating.bounds.Width, Height: floating.bounds.Height,
		})
	}
	return placements
}

// floatingVisible hides the floating windows behind a focused fullscreen
// column, Niri's is_floating_visible.
func (w *Workspace) floatingVisible() bool {
	_, fullscreen := w.FocusedFullscreen()
	return w.focusedFloat != 0 || !fullscreen
}

func (w *Workspace) placementAt(columnIndex, tileIndex int) Placement {
	if w.mode == ModeDwindle && !w.parked(columnIndex) {
		return w.dwindlePlacement(columnIndex, tileIndex)
	}
	column := w.columns[columnIndex]
	tile := column.tiles[tileIndex]
	placement := Placement{
		ID: tile.id, Column: uint32(columnIndex), Tile: uint32(tileIndex),
		Active:     tileIndex == column.active,
		Visible:    column.display != ColumnDisplayTabbed || tileIndex == column.active,
		Maximized:  column.maximized,
		Fullscreen: column.fullscreen,
		Display:    column.display,
		X:          w.bounds.X + w.columnStart(columnIndex) - w.viewOffset,
		Y:          w.tileBaseY(columnIndex, tileIndex) + tile.yOffset,
		Width:      w.columnWidthAt(columnIndex),
		Height:     w.windowHeightAt(columnIndex, tileIndex),
	}
	if area, full := w.fullArea(columnIndex); full {
		placement.Y, placement.Width, placement.Height = area.Y, area.Width, area.Height
		return placement
	}
	if w.mode != ModeScrolling {
		placement.Width = clampSizeHint(placement.Width, tile.minWidth, tile.maxWidth)
	}
	// A tabbed column's tiles give up the tab indicator's room, Niri's
	// extra_size and content_offset.
	space := w.tabSpace
	if column.display == ColumnDisplayTabbed && space.Size > 0 && !(space.HideWhenSingle && len(column.tiles) == 1) {
		switch space.Side {
		case TabLeft, TabRight:
			placement.Width = max(1, placement.Width-space.Size)
			if space.Side == TabLeft {
				placement.X += space.Size
			}
		default:
			placement.Height = max(1, placement.Height-space.Size)
			if space.Side == TabTop {
				placement.Y += space.Size
			}
		}
	}
	return placement
}

// ponytail: keep order as the source of truth with O(n) ID lookups; add an
// ID-to-index map only if measured workspace sizes make mutation scans costly.
func (w *Workspace) locationOf(id uint64) (column, tile int, ok bool) {
	for columnIndex, state := range w.columns {
		for tileIndex, candidate := range state.tiles {
			if candidate.id == id {
				return columnIndex, tileIndex, true
			}
		}
	}
	return 0, 0, false
}

func (w *Workspace) floatingIndexOf(id uint64) int {
	for index, floating := range w.floating {
		if floating.tile.id == id {
			return index
		}
	}
	return -1
}

func (w *Workspace) indexOf(id uint64) int {
	column, _, ok := w.locationOf(id)
	if !ok {
		return -1
	}
	return column
}

// revealFocused scrolls the view so the focused column is visible after an
// operation that is not a focus change; Niri has no previous column there.
func (w *Workspace) revealFocused() {
	w.revealFocusedFrom(-1)
}

// ScrollToFocus is how far the view would scroll to focus a window, as a part
// of the working area's width.
func (w *Workspace) ScrollToFocus(id uint64) float64 {
	column, _, ok := w.locationOf(id)
	if !ok || column == w.focused || w.bounds.Width == 0 || w.mode != ModeScrolling {
		return 0
	}
	// Revealing a column only changes the view offset, which the copy owns.
	after := *w
	after.focused = column
	after.revealFocusedFrom(w.focused)
	return math.Abs(float64(after.viewOffset-w.viewOffset)) / float64(w.bounds.Width)
}

// revealFocusedFrom scrolls the view after a focus change away from the
// previous column index (negative when focus did not move between columns).
func (w *Workspace) revealFocusedFrom(previous int) {
	if w.mode != ModeScrolling {
		w.arrange()
		return
	}
	if w.focused < 0 || w.focused >= len(w.columns) || w.bounds.Width == 0 {
		w.viewOffset = 0
		return
	}
	if area, full := w.fullArea(w.focused); full {
		w.viewOffset = w.columnStart(w.focused) + w.bounds.X - area.X
		return
	}
	if w.centeringFocusedColumn() ||
		(w.centerFocusedColumn == CenterFocusedColumnOnOverflow && w.focusOverflowsWith(previous)) {
		w.centerFocusedView()
		return
	}
	left := w.columnStart(w.focused)
	width := w.columnWidthAt(w.focused)
	right := left + width
	if width >= w.bounds.Width {
		w.viewOffset = left
		return
	}
	padding := min(w.gap, (w.bounds.Width-width)/2)
	if left-w.viewOffset < padding {
		w.viewOffset = left - padding
	} else if right-w.viewOffset > w.bounds.Width-padding {
		w.viewOffset = right - (w.bounds.Width - padding)
	}
}

// centerFocusedView centers the focused column in the view; a column that
// fills the working area stays at its left edge, like the fit reveal.
func (w *Workspace) centerFocusedView() {
	left := w.columnStart(w.focused)
	width := w.columnWidthAt(w.focused)
	if width >= w.bounds.Width {
		w.viewOffset = left
		return
	}
	w.viewOffset = left - (w.bounds.Width-width)/2
}

// focusOverflowsWith reports whether the focused column does not fit on
// screen together with the previously focused one, Niri's on-overflow check.
// A negative previous index marks operations that are not focus changes;
// those never overflow.
func (w *Workspace) focusOverflowsWith(previous int) bool {
	if previous < 0 || previous == w.focused {
		return false
	}
	source := w.focused - 1
	if previous > w.focused {
		source = min(w.focused+1, len(w.columns)-1)
	}
	span := 2 * w.gap
	sourceStart := w.columnStart(source)
	targetStart := w.columnStart(w.focused)
	if sourceStart < targetStart {
		span += targetStart - sourceStart + w.columnWidthAt(w.focused)
	} else {
		span += sourceStart - targetStart + w.columnWidthAt(source)
	}
	return span > w.bounds.Width
}

func (w *Workspace) columnStart(index int) int {
	start := 0
	for i := 0; i < index; i++ {
		start += w.columnWidthAt(i) + w.gap
	}
	if w.mode != ModeScrolling && index < len(w.columns) && w.parked(index) {
		start += w.parkingGap()
	}
	return start
}

func (w *Workspace) columnWidthAt(index int) int {
	column := w.columns[index]
	if area, full := w.fullArea(index); full {
		return area.Width
	}
	if column.fullWidth {
		// Niri keeps a gap on either side of a column that fills the working
		// area, so the border and the shadow of the window stay visible.
		return max(w.bounds.Width-2*w.gap, columnMinWidth(&column))
	}
	if w.mode != ModeScrolling {
		return w.masterColumnWidth(index)
	}
	width := w.columnWidth
	if column.width.proportional {
		width = w.presetPixels(PresetSize{Value: column.width.share}, w.bounds.Width)
	} else if column.width.pixels > 0 {
		width = column.width.pixels
	}
	return clampSizeHint(width, columnMinWidth(&column), columnMaxWidth(&column))
}

func columnMinWidth(column *columnState) int {
	minimum := 0
	for _, tile := range column.tiles {
		minimum = max(minimum, tile.minWidth)
	}
	return minimum
}

func columnMaxWidth(column *columnState) int {
	maximum := 0
	for _, tile := range column.tiles {
		if tile.maxWidth > 0 && (maximum == 0 || tile.maxWidth < maximum) {
			maximum = tile.maxWidth
		}
	}
	return maximum
}

func (w *Workspace) verticalInset() int {
	return min(w.gap, max(0, (w.bounds.Height-1)/2))
}

func (w *Workspace) defaultWindowHeight() int {
	inset := w.verticalInset()
	return max(0, w.bounds.Height-2*inset)
}

func (w *Workspace) defaultTileHeight(columnIndex, tileIndex int) int {
	column := w.columns[columnIndex]
	if column.tiles[tileIndex].height > 0 && w.mode == ModeScrolling {
		return column.tiles[tileIndex].height
	}
	return w.automaticTileHeight(columnIndex, tileIndex)
}

// automaticTileHeight is the height a tile gets when it has no height of its
// own: the whole column for a single window, the rest of the column shared
// between the windows that have no height of their own.
func (w *Workspace) automaticTileHeight(columnIndex, tileIndex int) int {
	column := w.columns[columnIndex]
	if w.mode != ModeScrolling {
		return w.masterTileHeights(columnIndex)[tileIndex]
	}
	if column.display == ColumnDisplayTabbed || len(column.tiles) == 1 {
		return w.defaultWindowHeight()
	}
	autoCount, fixedHeight := 0, 0
	for _, tile := range column.tiles {
		if tile.height > 0 {
			fixedHeight += tile.height
		} else {
			autoCount++
		}
	}
	if autoCount == 0 {
		return 0
	}
	remaining := w.defaultWindowHeight() - w.gap*(len(column.tiles)-1) - fixedHeight
	return max(1, remaining/autoCount)
}

func (w *Workspace) windowHeightAt(columnIndex, tileIndex int) int {
	tile := w.columns[columnIndex].tiles[tileIndex]
	return clampSizeHint(w.defaultTileHeight(columnIndex, tileIndex), tile.minHeight, tile.maxHeight)
}

func (w *Workspace) tileBaseY(columnIndex, tileIndex int) int {
	base := w.bounds.Y + w.verticalInset()
	column := w.columns[columnIndex]
	if column.display == ColumnDisplayTabbed {
		return base
	}
	for previous := 0; previous < tileIndex; previous++ {
		base += w.windowHeightAt(columnIndex, previous) + w.gap
	}
	return base
}

func clampSizeHint(size, minSize, maxSize int) int {
	if minSize <= 0 && maxSize <= 0 {
		return size
	}
	minSize = max(1, minSize)
	if maxSize > 0 && maxSize < minSize {
		maxSize = minSize
	}
	size = max(size, minSize)
	if maxSize > 0 {
		size = min(size, maxSize)
	}
	return size
}

// ReplaceWindow gives id's place to newID, which is not on the workspace: its
// column or floating rectangle, size, stacking and focus. Size hints are the
// caller's to set again.
func (w *Workspace) ReplaceWindow(id, newID uint64) bool {
	has := func(id uint64) bool { return w.indexOf(id) >= 0 || w.floatingIndexOf(id) >= 0 }
	if newID == 0 || !has(id) || has(newID) {
		return false
	}
	replace := func(at *uint64) {
		if *at == id {
			*at = newID
		}
	}
	for i := range w.columns {
		for j := range w.columns[i].tiles {
			replace(&w.columns[i].tiles[j].id)
			replace(&w.columns[i].tiles[j].parent)
		}
	}
	for i := range w.floating {
		replace(&w.floating[i].tile.id)
		replace(&w.floating[i].tile.parent)
	}
	replace(&w.focusedFloat)
	replace(&w.activeFloat)
	replace(&w.splitNext)
	if leaf := w.tree.leaf(id); leaf != nil {
		leaf.id = newID
	}
	return true
}
