package wlr

import (
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

func TestWarpPointMovesOnlyWhatTheModeAsks(t *testing.T) {
	target := layout.Bounds{X: 100, Y: 100, Width: 200, Height: 100}
	for _, tt := range []struct {
		name         string
		x, y         float64
		both, always bool
		wantX, wantY float64
		moves        bool
	}{
		{"inside stays", 150, 120, false, false, 150, 120, false},
		{"left of it keeps the height", 10, 120, false, false, 200, 120, true},
		{"above it keeps the column", 150, 10, false, false, 150, 150, true},
		{"center-xy moves the two axes", 10, 120, true, false, 200, 150, true},
		{"center-xy stays inside", 150, 120, true, false, 150, 120, false},
		{"always centers from inside", 150, 120, true, true, 200, 150, true},
	} {
		x, y, moves := warpPoint(target, tt.x, tt.y, tt.both, tt.always)
		if x != tt.wantX || y != tt.wantY || moves != tt.moves {
			t.Errorf("%s: (%v, %v, %v), want (%v, %v, %v)", tt.name, x, y, moves, tt.wantX, tt.wantY, tt.moves)
		}
	}
	if _, _, moves := warpPoint(layout.Bounds{X: 5, Width: -3, Height: 10}, 0, 0, true, true); moves {
		t.Error("warped to a window that is off the output")
	}
}

func TestWarpsPointerFollowsNirisActions(t *testing.T) {
	for name, want := range map[string]bool{
		"FocusColumnLeft": true, "MoveColumnToWorkspaceDown": true, "FocusMonitorNext": true,
		"MoveWorkspaceToMonitorLeft": true, "SwapWindowRight": true, "ConsumeOrExpelWindowLeft": true,
		"SetColumnDisplay": true, "FocusWindow": true,
		"MoveWorkspaceDown": false, "CenterColumn": false, "SetColumnWidth": false,
		"MoveWindowToFloating": false, "Spawn": false, "ConsumeWindowIntoColumn": false,
	} {
		if got := warpsPointer(kebabName(name)); got != want {
			t.Errorf("%s warps = %v, want %v", name, got, want)
		}
	}
}

func TestPointerHidesForTypingAndShowsOnMotion(t *testing.T) {
	c := newNestedWith(t, Options{HideCursorWhenTyping: true})
	var typed, moved bool
	pointerScene(t, c, func(v *toplevelView, p *fakePointer) []func() {
		x, y := c.viewCenter(v)
		return []func(){
			func() {
				p.moveTo(x, y)
				k := c.addFakeKeyboard()
				k.key(30, true)
				k.key(30, false)
				typed = c.pointerHiding.hidden
				k.remove()
			},
			func() {
				p.moveTo(x+5, y)
				moved = c.pointerHiding.hidden
			},
		}
	})
	if !typed || moved {
		t.Errorf("hidden after a key = %v, after motion = %v, want true and false", typed, moved)
	}
}

func TestPointerHidesWhenInactive(t *testing.T) {
	after := 60 * time.Millisecond
	c := newNestedWith(t, Options{HideCursorAfterInactive: &after})
	var used, idle bool
	pointerScene(t, c, func(v *toplevelView, p *fakePointer) []func() {
		x, y := c.viewCenter(v)
		// A stalled runner can delay the timer past one step, so look again.
		check := func() { idle = idle || c.pointerHiding.hidden }
		return []func(){
			func() { p.moveTo(x, y); used = c.pointerHiding.hidden },
			check, check, check, check,
		}
	})
	if used || !idle {
		t.Errorf("hidden in use = %v, idle = %v, want false and true", used, idle)
	}
}

// TestPointerHidesAfterASlowStart: the time to hiding can run out before the
// compositor has finished starting.
func TestPointerHidesAfterASlowStart(t *testing.T) {
	after := time.Millisecond
	c := newNestedWith(t, Options{HideCursorAfterInactive: &after})
	runFrames(t, c)
	if !c.pointerHiding.hidden {
		t.Error("an unused pointer never hides")
	}
}

func TestFocusFollowsMouseAcrossOutputs(t *testing.T) {
	c := newNestedWith(t, Options{FocusFollowsMouse: &config.FocusFollowsMouse{}})
	headless, err := addHeadlessTestOutput(c, 800, 600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(headless.destroy)
	var other, away, back string
	var focusedAway, focusedBack bool
	pointerScene(t, c, func(v *toplevelView, p *fakePointer) []func() {
		x, y := c.viewCenter(v)
		home := c.outputNameAt(x, y)
		var otherX, otherY float64
		for _, output := range c.OutputSnapshot() {
			if output.Name != home && output.Logical != nil {
				other = output.Name
				otherX = float64(output.Logical.X) + float64(output.Logical.Width)/2
				otherY = float64(output.Logical.Y) + float64(output.Logical.Height)/2
			}
		}
		return []func(){
			func() { p.moveTo(x, y) },
			func() {
				p.moveTo(otherX, otherY)
				away, focusedAway = c.FocusedOutputName(), c.focusedView == v
			},
			func() {
				p.moveTo(x, y)
				back, focusedBack = c.FocusedOutputName(), c.focusedView == v
			},
		}
	})
	if away != other || focusedAway {
		t.Errorf("focused output = %q, window focused = %v, want %q and no window", away, focusedAway, other)
	}
	if !focusedBack || back == other {
		t.Errorf("after the return: output %q, window focused = %v", back, focusedBack)
	}
}

func TestWarpMouseToFocusCentersOnTheWindow(t *testing.T) {
	c := newNestedWith(t, Options{WarpMouseToFocus: &config.WarpMouseToFocus{Mode: "center-xy"}})
	var x, y, wantX, wantY float64
	pointerScene(t, c, func(v *toplevelView, p *fakePointer) []func() {
		return []func(){func() {
			p.moveTo(emptyPoint(t, c))
			c.FocusWindow(v.id)
			x, y = float64(c.cursor.x), float64(c.cursor.y)
			for _, window := range c.model.Snapshot().Windows {
				if window.ID == v.id {
					wantX = float64(window.Tile.X) + float64(window.Tile.Width)/2
					wantY = float64(window.Tile.Y) + float64(window.Tile.Height)/2
				}
			}
		}}
	})
	if x != wantX || y != wantY {
		t.Errorf("pointer at (%v, %v), want the window's center (%v, %v)", x, y, wantX, wantY)
	}
}
