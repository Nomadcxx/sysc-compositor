package layout

import (
	"cmp"
	"math"
	"slices"
)

// WorkingWidth is the width of the area the columns are laid out in.
func (w *Workspace) WorkingWidth() int { return w.bounds.Width }

// ViewOffset is how far the view is scrolled into the strip, in pixels.
func (w *Workspace) ViewOffset() int { return w.viewOffset }

// SetViewOffset scrolls the view to offset, which a gesture may take past the
// strip's ends.
func (w *Workspace) SetViewOffset(offset int) bool {
	if len(w.columns) == 0 || offset == w.viewOffset || w.mode != ModeScrolling {
		return false
	}
	w.viewOffset = offset
	return true
}

// columnArea is the area a column aligns with, as its offset from the working
// area's left edge and its width, and the padding it keeps inside that area.
func (w *Workspace) columnArea(index int) (left, width, padding int) {
	if area, full := w.fullArea(index); full {
		return area.X - w.bounds.X, area.Width, 0
	}
	return 0, w.bounds.Width, max(0, min(w.gap, (w.bounds.Width-w.columnWidthAt(index))/2))
}

// viewSnap is a view offset that aligns the view with a column.
type viewSnap struct{ offset, column int }

// viewSnaps are Niri's snapping points for the end of a view gesture: each
// column centered when the focused one always is, else each column against
// either side of the view, none past the first and the last column's.
func (w *Workspace) viewSnaps() []viewSnap {
	snaps := make([]viewSnap, 0, 2*len(w.columns)+2)
	if w.centeringFocusedColumn() {
		for index := range w.columns {
			snaps = append(snaps, viewSnap{w.centeredOffset(index), index})
		}
		return snaps
	}
	overflows := func(index, neighbour int) bool {
		return w.centerFocusedColumn == CenterFocusedColumnOnOverflow && neighbour >= 0 && neighbour < len(w.columns) &&
			w.columnWidthAt(neighbour)+3*w.gap+w.columnWidthAt(index) > w.bounds.Width
	}
	sides := func(index int) (left, right int) {
		areaLeft, areaWidth, padding := w.columnArea(index)
		start := w.columnStart(index)
		left = start - padding - areaLeft
		right = start + w.columnWidthAt(index) + padding - areaLeft - areaWidth
		if overflows(index, index+1) {
			left = w.centeredOffset(index)
		}
		if overflows(index, index-1) {
			right = w.centeredOffset(index)
		}
		return left, right
	}
	last := len(w.columns) - 1
	first, _ := sides(0)
	_, final := sides(last)
	snaps = append(snaps, viewSnap{first, 0}, viewSnap{final, last})
	for index := range w.columns {
		left, right := sides(index)
		for _, offset := range []int{left, right} {
			if first < offset && offset < final {
				snaps = append(snaps, viewSnap{offset, index})
			}
		}
	}
	return snaps
}

// centeredOffset is the view offset that centers a column in its area.
func (w *Workspace) centeredOffset(index int) int {
	left, width, _ := w.columnArea(index)
	return w.columnStart(index) - left - max(0, (width-w.columnWidthAt(index))/2)
}

// SettleView ends a view gesture that would stop at target: the view snaps to
// the closest column edge, and the furthest column that is wholly in view in
// the gesture's direction takes the focus.
func (w *Workspace) SettleView(target float64, forward bool) bool {
	if w.mode != ModeScrolling {
		w.arrange()
		return false
	}
	if len(w.columns) == 0 || w.bounds.Width <= 0 {
		w.viewOffset = 0
		return false
	}
	snaps := w.viewSnaps()
	slices.SortStableFunc(snaps, func(a, b viewSnap) int { return cmp.Compare(a.offset, b.offset) })
	snap := slices.MinFunc(snaps, func(a, b viewSnap) int {
		return cmp.Compare(math.Abs(float64(a.offset)-target), math.Abs(float64(b.offset)-target))
	})
	focused := snap.column
	if !w.centeringFocusedColumn() {
		inView := func(index int) bool {
			areaLeft, areaWidth, padding := w.columnArea(index)
			start := w.columnStart(index)
			if forward {
				return start+w.columnWidthAt(index)+padding <= snap.offset+areaLeft+areaWidth
			}
			return start-padding >= snap.offset+areaLeft
		}
		step := -1
		if forward {
			step = 1
		}
		for index := focused + step; index >= 0 && index < len(w.columns) && inView(index); index += step {
			focused = index
		}
	}
	changed := w.viewOffset != snap.offset || w.focused != focused
	w.viewOffset = snap.offset
	w.activateColumn(focused)
	return changed
}
