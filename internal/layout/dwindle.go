package layout

import (
	"math"
	"slices"
)

// split is a node of ModeDwindle's tree: a window, or two nodes that divide its
// place between them. They sit side by side where the place is wider than tall,
// else one above the other, which is decided when windows come and go and not
// while they are resized. A parked window keeps its node, which takes no
// space, and so comes back to its place.
type split struct {
	id                  uint64
	parked              bool
	minWidth, minHeight int

	first, second *split
	share         float64 // the first's
	sideBySide    bool
}

func (s *split) clone() *split {
	if s == nil {
		return nil
	}
	c := *s
	c.first, c.second = s.first.clone(), s.second.clone()
	return &c
}

// leaves appends the windows' nodes in order.
func (s *split) leaves(to []*split) []*split {
	if s == nil {
		return to
	}
	if s.first == nil {
		return append(to, s)
	}
	return s.second.leaves(s.first.leaves(to))
}

func (s *split) leaf(id uint64) *split {
	if s == nil || s.first == nil {
		if s != nil && s.id == id {
			return s
		}
		return nil
	}
	if found := s.first.leaf(id); found != nil {
		return found
	}
	return s.second.leaf(id)
}

func (s *split) hidden() bool {
	if s.first == nil {
		return s.parked
	}
	return s.first.hidden() && s.second.hidden()
}

// without is the tree with only the windows that keep holds for.
func (s *split) without(keep func(id uint64) bool) *split {
	if s == nil {
		return nil
	}
	if s.first == nil {
		if keep(s.id) {
			return s
		}
		return nil
	}
	s.first, s.second = s.first.without(keep), s.second.without(keep)
	if s.first == nil {
		return s.second
	}
	if s.second == nil {
		return s.first
	}
	return s
}

// least is the extent a node keeps when its neighbour grows.
func (s *split) least(sideBySide bool) int {
	if sideBySide {
		return max(minMasterTile, s.minWidth)
	}
	return max(minMasterTile, s.minHeight)
}

// division is how a node's place is divided: the space without the gap, and
// the least and most of it that the first may take.
type division struct {
	sideBySide         bool
	total, first       int
	firstMin, firstMax int
}

func (s *split) divide(box Bounds, gap int) division {
	d := division{sideBySide: s.sideBySide, total: box.Height}
	if d.sideBySide {
		d.total = box.Width
	}
	d.total = max(2, d.total-gap)
	most := d.total - min(minMasterTile, d.total/2)
	d.firstMin = min(s.first.least(d.sideBySide), most)
	d.firstMax = max(d.firstMin, d.total-min(s.second.least(d.sideBySide), most))
	d.first = min(max(int(math.Round(float64(d.total)*s.share)), d.firstMin), d.firstMax)
	return d
}

func (d division) boxes(box Bounds, gap int) (first, second Bounds) {
	first, second = box, box
	if d.sideBySide {
		first.Width, second.Width = d.first, d.total-d.first
		second.X += d.first + gap
	} else {
		first.Height, second.Height = d.first, d.total-d.first
		second.Y += d.first + gap
	}
	return first, second
}

// orient decides the direction of every division for the shape of its place.
func (s *split) orient(box Bounds, gap int) {
	if s == nil || s.first == nil {
		return
	}
	first, second := box, box
	if !s.first.hidden() && !s.second.hidden() {
		s.sideBySide = box.Width >= box.Height
		first, second = s.divide(box, gap).boxes(box, gap)
	}
	s.first.orient(first, gap)
	s.second.orient(second, gap)
}

// step is a division on the way from the whole area to a window.
type step struct {
	node *split
	division
	inFirst bool
}

func (w *Workspace) dwindleArea() Bounds {
	return Bounds{X: w.bounds.X + w.gap, Y: w.bounds.Y + w.gap,
		Width: max(1, w.bounds.Width-2*w.gap), Height: max(1, w.bounds.Height-2*w.gap)}
}

// dwindleBox is a window's place in the area. visit, when given, gets every
// division that leads to it, outermost first.
func (w *Workspace) dwindleBox(id uint64, visit func(step)) Bounds {
	box, node := w.dwindleArea(), w.tree
	for node != nil && node.first != nil {
		inFirst := node.first.leaf(id) != nil
		child, other := node.first, node.second
		if !inFirst {
			child, other = other, child
		}
		if !other.hidden() {
			d := node.divide(box, w.gap)
			if visit != nil {
				visit(step{node, d, inFirst})
			}
			first, second := d.boxes(box, w.gap)
			if box = second; inFirst {
				box = first
			}
		}
		node = child
	}
	return box
}

func (w *Workspace) dwindlePlacement(columnIndex, tileIndex int) Placement {
	column := &w.columns[columnIndex]
	tile := &column.tiles[tileIndex]
	box := w.dwindleBox(tile.id, nil)
	return Placement{ID: tile.id, Column: uint32(columnIndex), Tile: uint32(tileIndex),
		Active: tileIndex == column.active, Visible: true, Display: column.display,
		// The view shows the area, or a parked window past its right edge.
		X: box.X - w.gap - w.viewOffset, Y: box.Y,
		Width:  clampSizeHint(box.Width, tile.minWidth, tile.maxWidth),
		Height: clampSizeHint(box.Height, tile.minHeight, tile.maxHeight)}
}

// updateTree drops the windows that left, adds the new ones and puts the
// arranged ones in the tree's order.
func (w *Workspace) updateTree(tiles []tileState, parked []columnState) {
	present := map[uint64]*tileState{}
	for i := range tiles {
		tiles[i].height, tiles[i].presetHeight = 0, false
		present[tiles[i].id] = &tiles[i]
	}
	for i := range parked {
		present[parked[i].tiles[0].id] = &parked[i].tiles[0]
	}
	before := len(w.tree.leaves(nil))
	w.tree = w.tree.without(func(id uint64) bool { return present[id] != nil })
	if len(w.tree.leaves(nil)) != before {
		w.reorient = true
	}
	target := w.splitTarget()
	add := func(id uint64) {
		if w.tree.leaf(id) == nil {
			w.addSplit(id, target, true)
			target = id
		}
	}
	for i := range tiles {
		add(tiles[i].id)
	}
	for i := range parked {
		add(parked[i].tiles[0].id)
	}
	order := map[uint64]int{}
	for i, leaf := range w.tree.leaves(nil) {
		tile := present[leaf.id]
		leaf.minWidth, leaf.minHeight = tile.minWidth, tile.minHeight
		leaf.parked = !slices.ContainsFunc(tiles, func(t tileState) bool { return t.id == leaf.id })
		order[leaf.id] = i
	}
	if area := w.dwindleArea(); w.reorient || area != w.orientedFor {
		w.tree.orient(area, w.gap)
		w.reorient, w.orientedFor = false, area
	}
	slices.SortFunc(tiles, func(a, b tileState) int { return order[a.id] - order[b.id] })
}

// splitTarget is the window whose place a new one shares.
func (w *Workspace) splitTarget() uint64 {
	if w.tree.leaf(w.splitNext) != nil {
		return w.splitNext
	}
	if len(w.columns) > 0 && !w.parked(0) {
		if id := w.columns[0].tiles[w.columns[0].active].id; w.tree.leaf(id) != nil {
			return id
		}
	}
	if leaves := w.tree.leaves(nil); len(leaves) > 0 {
		return leaves[len(leaves)-1].id
	}
	return 0
}

// addSplit gives a window half of target's place.
func (w *Workspace) addSplit(id, target uint64, after bool) {
	w.reorient = true
	leaf := w.tree.leaf(target)
	if leaf == nil {
		w.tree = &split{id: id}
		return
	}
	first, second := *leaf, split{id: id}
	if !after {
		first, second = second, first
	}
	*leaf = split{first: &first, second: &second, share: 0.5}
}

// resizeSplit moves one of a window's borders so that its width or height
// changes by delta: the one after the window, the one before it, or if the
// window has none there the other one. The windows on its other side keep
// their size.
func (w *Workspace) resizeSplit(id uint64, sideBySide bool, delta int, after bool) bool {
	var steps []step
	w.dwindleBox(id, func(s step) {
		if s.sideBySide == sideBySide {
			steps = append(steps, s)
		}
	})
	if len(steps) == 0 {
		return false
	}
	outer := len(steps) - 1
	for i := outer; i >= 0; i-- {
		if steps[i].inFirst == after {
			outer = i
			break
		}
	}
	s := steps[outer]
	first := s.first + delta
	if !s.inFirst {
		first = s.first - delta
	}
	first = min(max(first, s.firstMin), s.firstMax)
	delta = first - s.first
	if !s.inFirst {
		delta = -delta
	}
	if delta == 0 {
		return false
	}
	s.node.share = float64(first) / float64(s.total)
	for _, inner := range steps[outer+1:] {
		size, total := inner.first, max(2, inner.total+delta)
		if inner.inFirst {
			size += delta
		}
		inner.node.share = min(max(float64(size)/float64(total), 0), 1)
	}
	w.revealFocused()
	return true
}

func (w *Workspace) setDwindleSize(columnIndex, tileIndex int, change SizeChange, width bool) bool {
	if w.parked(columnIndex) {
		return w.unpark(columnIndex)
	}
	id := w.columns[columnIndex].tiles[tileIndex].id
	box := w.dwindleBox(id, nil)
	current, working := box.Height, w.bounds.Height
	if width {
		current, working = box.Width, w.bounds.Width
	}
	target, ok := w.resolveSize(change, current, working)
	if !ok {
		return false
	}
	// The innermost border is the one the window shares with its neighbour.
	after := true
	w.dwindleBox(id, func(s step) {
		if s.sideBySide == width {
			after = s.inFirst
		}
	})
	return w.resizeSplit(id, width, target-current, after)
}

func (w *Workspace) resetDwindleHeight(columnIndex, tileIndex int) bool {
	if w.parked(columnIndex) {
		return w.unpark(columnIndex)
	}
	var node *split
	w.dwindleBox(w.columns[columnIndex].tiles[tileIndex].id, func(s step) {
		if !s.sideBySide {
			node = s.node
		}
	})
	if node == nil {
		return false
	}
	node.share = 0.5
	w.revealFocused()
	return true
}

func (w *Workspace) resizeDwindleTile(columnIndex, tileIndex, width, height int, options ResizeOptions) bool {
	id := w.columns[columnIndex].tiles[tileIndex].id
	box := w.dwindleBox(id, nil)
	resized := options.ResizeWidth && w.resizeSplit(id, true, width-box.Width, !options.AnchorRight)
	return options.ResizeHeight && w.resizeSplit(id, false, height-box.Height, !options.AnchorBottom) || resized
}

// neighbour is the index of the tile next to the active one in a direction:
// the nearest, and of those the one that shares most of its edge. It is -1
// where there is none.
func (w *Workspace) neighbour(dx, dy int) int {
	if w.focused != 0 || w.focusedFloat != 0 || w.arranged() == 0 {
		return -1
	}
	column := &w.columns[0]
	from := w.dwindleBox(column.tiles[column.active].id, nil)
	best, distance, shared := -1, 0, 0
	for i, tile := range column.tiles {
		to := w.dwindleBox(tile.id, nil)
		gap, edge := 0, 0
		switch {
		case i == column.active:
			continue
		case dx > 0:
			gap = to.X - from.X - from.Width
		case dx < 0:
			gap = from.X - to.X - to.Width
		case dy > 0:
			gap = to.Y - from.Y - from.Height
		default:
			gap = from.Y - to.Y - to.Height
		}
		if dx != 0 {
			edge = min(from.Y+from.Height, to.Y+to.Height) - max(from.Y, to.Y)
		} else {
			edge = min(from.X+from.Width, to.X+to.Width) - max(from.X, to.X)
		}
		if gap < 0 || edge <= 0 {
			continue
		}
		if best < 0 || gap < distance || gap == distance && edge > shared {
			best, distance, shared = i, gap, edge
		}
	}
	return best
}

// focusToward focuses the window in a direction. The parked windows are past
// the right edge.
func (w *Workspace) focusToward(dx, dy int) bool {
	if index := w.neighbour(dx, dy); index >= 0 {
		return w.focusTile(index)
	}
	target := w.focused + dx
	if dx == 0 || w.focused < 0 || target < 0 || target >= len(w.columns) {
		return false
	}
	w.activateColumn(target)
	w.revealFocused()
	return true
}

func (w *Workspace) focusTile(index int) bool {
	if w.arranged() == 0 {
		return false
	}
	column := &w.columns[0]
	index = min(max(index, 0), len(column.tiles)-1)
	if w.focused == 0 && column.active == index {
		return false
	}
	column.active = index
	w.activateColumn(0)
	w.revealFocused()
	return true
}

func (w *Workspace) swapToward(dx, dy int) bool {
	index := w.neighbour(dx, dy)
	return index >= 0 && w.swapWithTile(index)
}

// swapWithTile exchanges the active window with another and follows it.
func (w *Workspace) swapWithTile(index int) bool {
	if w.focused != 0 || w.arranged() == 0 {
		return false
	}
	column := &w.columns[0]
	index = min(max(index, 0), len(column.tiles)-1)
	if index == column.active {
		return false
	}
	a, b := w.tree.leaf(column.tiles[column.active].id), w.tree.leaf(column.tiles[index].id)
	a.id, b.id = b.id, a.id
	w.revealFocused()
	return true
}

// dwindleInsertionAt is the half of a window under the point, or nearest to it.
func (w *Workspace) dwindleInsertionAt(x, y float64) InsertPosition {
	if w.arranged() == 0 {
		return InsertPosition{}
	}
	position, nearest := InsertPosition{InColumn: true}, math.Inf(1)
	for i := range w.columns[0].tiles {
		p := w.placementAt(0, i)
		centerX, centerY := float64(p.X)+float64(p.Width)/2, float64(p.Y)+float64(p.Height)/2
		away := math.Hypot(max(0, math.Abs(x-centerX)-float64(p.Width)/2), max(0, math.Abs(y-centerY)-float64(p.Height)/2))
		if away >= nearest {
			continue
		}
		nearest, position.Tile = away, i
		if position.After = y >= centerY; p.Width >= p.Height {
			position.After = x >= centerX
		}
	}
	return position
}

func (w *Workspace) dwindleHint(position InsertPosition) Bounds {
	if w.arranged() == 0 || !position.InColumn {
		return w.dwindleArea()
	}
	p := w.placementAt(0, min(position.Tile, len(w.columns[0].tiles)-1))
	hint := Bounds{X: p.X, Y: p.Y, Width: p.Width, Height: p.Height}
	if p.Width >= p.Height {
		hint.Width /= 2
		if position.After {
			hint.X += p.Width - hint.Width
		}
	} else {
		hint.Height /= 2
		if position.After {
			hint.Y += p.Height - hint.Height
		}
	}
	return hint
}
