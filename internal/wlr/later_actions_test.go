package wlr

import (
	"os/exec"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestNextPanelFollowsNirisFocusPanel: the panels go round from the overlay
// down, newest first, with the windows as one stop.
func TestNextPanelFollowsNirisFocusPanel(t *testing.T) {
	panel := func(index, layer int, keyboard LayerKeyboardMode) layerFocusCandidate {
		return layerFocusCandidate{index: index, layer: layer, output: "DP-1", keyboard: keyboard, mapped: true}
	}
	const demand = LayerKeyboardOnDemandMode
	elsewhere, unmapped := panel(6, layerTop, demand), panel(7, layerTop, demand)
	elsewhere.output, unmapped.mapped = "DP-2", false
	panels := []layerFocusCandidate{
		panel(0, layerBottom, demand), panel(1, layerTop, demand), panel(2, layerTop, demand),
		panel(3, layerOverlay, demand), panel(4, layerTop, LayerKeyboardExclusiveMode), panel(5, layerBackground, demand),
		elsewhere, unmapped,
	}
	for _, tc := range []struct {
		name     string
		overview bool
		forward  bool
		want     []int // from the windows until they have the focus again
	}{
		{"next", false, true, []int{3, 2, 1, 0, 5, -1}},
		{"previous", false, false, []int{5, 0, 1, 2, 3, -1}},
		{"next in the overview", true, true, []int{3, 2, 1, -1}},
	} {
		current := -1
		for i, want := range tc.want {
			if current = nextPanel(panels, "DP-1", current, tc.overview, tc.forward); current != want {
				t.Errorf("%s, step %d: panel %d, want %d", tc.name, i, current, want)
				break
			}
		}
	}
	// Focus on a panel that left the round starts over.
	if got := nextPanel(panels, "DP-1", 7, false, true); got != 3 {
		t.Errorf("from an unmapped panel: %d, want 3", got)
	}
	if got := nextPanel(nil, "DP-1", -1, false, true); got != -1 {
		t.Errorf("without panels: %d, want -1", got)
	}
}

// TestTouchpadToggleTurnsItOffWhateverTheConfigSays, and only the touchpad.
func TestTouchpadToggleTurnsItOffWhateverTheConfigSays(t *testing.T) {
	c := &Compositor{}
	c.ToggleTouchpad()
	for _, cfg := range []config.PointerDevice{{}, {Set: true}, {Set: true, DisabledOnExternalMouse: true}} {
		if got := c.pointerPlan(kindTouchpad, cfg, allPointerCaps)[0]; got.Name != "send_events_set_mode" || got.Value != "disabled" {
			t.Errorf("toggled off with %+v: %+v", cfg, got)
		}
	}
	if got := c.pointerPlan(kindMouse, config.PointerDevice{Set: true}, allPointerCaps)[0]; got.Value != "enabled" {
		t.Errorf("the mouse went off too: %+v", got)
	}
	c.ToggleTouchpad()
	if got := c.pointerPlan(kindTouchpad, config.PointerDevice{Set: true}, allPointerCaps)[0]; got.Value != "enabled" {
		t.Errorf("toggled back on: %+v", got)
	}
	if !actionAllowedWhenLocked(bind.ActionToggleTouchpad) {
		t.Error("the toggle does not run while the session is locked")
	}
}

// TestSetActionsDoNotToggle: running a set or unset action twice keeps the
// state it asks for.
func TestSetActionsDoNotToggle(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		client := startIdentified(t, c, "set.app")
		if client == nil {
			return
		}
		defer client.Close()
		onCompositor(t, c, func() {
			view := c.viewByAppID("set.app")
			if view == nil {
				t.Error("the client window is missing")
				return
			}
			c.focusView(view)
			for _, tc := range []struct {
				set, unset string
				state      func() bool
			}{
				{bind.ActionSetWindowFullscreen, bind.ActionUnsetWindowFullscreen, func() bool {
					window, _ := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
					return window.Fullscreen
				}},
				{bind.ActionSetWindowMaximizedToEdges, bind.ActionUnsetWindowMaximizedToEdges, func() bool { return c.model.IsMaximized(view.id) }},
				{bind.ActionSetWindowedFullscreen, bind.ActionUnsetWindowedFullscreen, func() bool {
					window, _ := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
					return window.WindowedFullscreen
				}},
			} {
				for i, step := range []struct {
					action string
					want   bool
				}{{tc.unset, false}, {tc.set, true}, {tc.set, true}, {tc.unset, false}, {tc.unset, false}} {
					c.executeBindAction(bind.Action{Name: step.action})
					if got := tc.state(); got != step.want {
						t.Errorf("step %d, %s: %t, want %t", i, step.action, got, step.want)
					}
				}
			}
		})
	})
}

// TestFocusPanelGivesABarTheKeyboard, and the window gets it back after the
// last panel.
func TestFocusPanelGivesABarTheKeyboard(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		window := startIdentified(t, c, "panel.window")
		if window == nil {
			return
		}
		defer window.Close()
		var pointer *fakePointer
		// The pointer exists before the bar starts, so the bar binds a wl_pointer.
		onCompositor(t, c, func() { pointer = c.addFakePointer() })
		defer onCompositor(t, c, func() { pointer.remove() })
		bar, err := testclient.StartLayerPopupClient(c.SocketName())
		if err != nil {
			t.Error(err)
			return
		}
		defer bar.Close()
		onCompositor(t, c, func() {
			view := c.viewByAppID("panel.window")
			if view == nil || len(c.layerOrder) != 1 {
				t.Errorf("window found %t, %d panels, want 1", view != nil, len(c.layerOrder))
				return
			}
			c.focusView(view)
			panel := c.layerOrder[0]
			for _, forward := range []bool{true, false} {
				c.FocusPanel(forward)
				if c.seat.keyboard_state.focused_surface != panel.surface.surface {
					t.Errorf("forward %t: the panel does not have the keyboard", forward)
				}
				c.FocusPanel(forward)
				if c.seat.keyboard_state.focused_surface != view.toplevel.base.surface {
					t.Errorf("forward %t: the window did not get the keyboard back", forward)
				}
			}
		})
	})
}
