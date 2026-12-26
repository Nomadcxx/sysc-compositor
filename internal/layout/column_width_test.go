package layout

import "testing"

func wantWidth(t *testing.T, w *Workspace, id uint64, want int) {
	t.Helper()
	placement, ok := w.Placement(id)
	if !ok || placement.Width != want {
		t.Fatalf("window %d is %d wide, want %d", id, placement.Width, want)
	}
}

func TestColumnWidthFollowsTheWorkingArea(t *testing.T) {
	for name, test := range map[string]struct {
		set        func(*Workspace)
		here, wide int
	}{
		"percentage":     {func(w *Workspace) { w.SetWindowWidth(1, SizeChange{Proportion: 75}) }, 733, 1483},
		"adjusted share": {func(w *Workspace) { w.SetWindowWidth(1, SizeChange{Proportion: 10, Relative: true}) }, 584, 1184},
		"preset": {func(w *Workspace) {
			w.SetPresetSizes([]PresetSize{{Value: 0.75}}, nil)
			w.SwitchPresetWindowWidth(1, false)
		}, 733, 1483},
		"fixed":            {func(w *Workspace) { w.SetWindowWidth(1, SizeChange{Fixed: 600}) }, 600, 600},
		"fixed as default": {func(w *Workspace) { w.SetWindowWidth(1, SizeChange{Fixed: 485}) }, 485, 485},
		"dragged":          {func(w *Workspace) { w.ResizeWindow(1, 0, 0, 600, 0, ResizeOptions{ResizeWidth: true}) }, 600, 600},
		"untouched":        {func(*Workspace) {}, 485, 985},
	} {
		t.Run(name, func(t *testing.T) {
			w := NewWorkspace(Bounds{Width: 1000, Height: 800}, ColumnWidthPixels(1000, 10, 0.5), 10)
			w.AddWindow(1)
			test.set(w)
			wantWidth(t, w, 1, test.here)
			w.SetGeometry(Bounds{Width: 2000, Height: 800}, ColumnWidthPixels(2000, 10, 0.5), 10)
			wantWidth(t, w, 1, test.wide)
			w.SetGeometry(Bounds{Width: 1000, Height: 800}, ColumnWidthPixels(1000, 10, 0.5), 10)
			wantWidth(t, w, 1, test.here)
		})
	}
}

func TestProportionalWidthFollowsAMoveToAWiderWorkspace(t *testing.T) {
	w := NewWorkspace(Bounds{Width: 1000, Height: 800}, 400, 10)
	wide := NewWorkspace(Bounds{Width: 2000, Height: 800}, 400, 10)
	w.AddWindow(1)
	w.SetWindowWidth(1, SizeChange{Proportion: 75})
	w.MoveWindowTo(wide, 1)
	wantWidth(t, wide, 1, 1483)
}

func TestExpelledWindowKeepsItsColumnsWidth(t *testing.T) {
	w := NewWorkspace(Bounds{Width: 1000, Height: 800}, 400, 10)
	w.AddWindow(1)
	w.AddWindow(2)
	w.ConsumeOrExpelWindowLeft(nil)
	w.SetWindowWidth(1, SizeChange{Proportion: 75})
	w.ExpelWindowFromColumn()
	wantWidth(t, w, 2, 733)
}
