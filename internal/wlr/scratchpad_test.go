package wlr

import (
	"os/exec"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

func parseScratchpads(t *testing.T, text string) []config.Scratchpad {
	t.Helper()
	cfg, err := config.Parse("test.kdl", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Scratchpads
}

// TestScratchpadHidesARealWindow: it is off the screen and loses the keyboard
// but stays listed, and a toggle or a focus by ID brings it back.
func TestScratchpadHidesARealWindow(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		for _, id := range []string{"pad.other", "pad.app"} {
			client := startIdentified(t, c, id)
			if client == nil {
				return
			}
			defer client.Close()
		}
		onCompositor(t, c, func() {
			view, other := c.viewByAppID("pad.app"), c.viewByAppID("pad.other")
			if view == nil || other == nil {
				t.Error("a window is missing")
				return
			}
			c.focusView(view)
			check := func(step string, hidden bool) {
				t.Helper()
				want := view
				if hidden {
					want = other
				}
				if c.keyboardFocusedView() != want {
					t.Errorf("%s: the wrong window has the keyboard", step)
				}
				if view.presentationVisible == hidden || bool(view.tree.node.enabled) == hidden {
					t.Errorf("%s: visible %t, drawn %t", step, view.presentationVisible, bool(view.tree.node.enabled))
				}
				for _, window := range c.Windows() {
					if window.ID == view.id {
						if window.InHiddenScratchpad != hidden {
							t.Errorf("%s: listed as hidden %t", step, window.InHiddenScratchpad)
						}
						return
					}
				}
				t.Errorf("%s: the window is not listed", step)
			}
			toggle := bind.Action{Name: bind.ActionToggleScratchpad}
			c.executeBindAction(bind.Action{Name: bind.ActionMoveWindowToScratchpad})
			check("moved in", true)
			c.FocusWindowPrevious()
			check("focus-window-previous", true)
			c.executeBindAction(toggle)
			check("shown", false)
			if window, _ := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id); !window.Tile.Floating {
				t.Error("the shown window is not floating")
			}
			c.executeBindAction(toggle)
			check("hidden again", true)
			c.FocusWindow(view.id)
			check("focused by ID", false)
		})
	})
}

// TestNamedScratchpadRunsItsCommandOnce, takes the window that comes, and
// takes one that is already open.
func TestNamedScratchpadRunsItsCommandOnce(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		runs := 0
		toggle := bind.Action{Name: bind.ActionToggleScratchpad, Scratchpad: "term"}
		pads := parseScratchpads(t, `scratchpad "term" { match app-id="^pad.term$"; spawn "terminal"; }
scratchpad "open" { match app-id="^pad.open$"; }`)
		onCompositor(t, c, func() {
			c.scratchpads = pads
			c.spawn = func([]string) error { runs++; return nil }
			c.executeBindAction(toggle)
			c.executeBindAction(toggle)
			if runs != 1 {
				t.Errorf("the command ran %d times, want once", runs)
			}
			c.scratchpadLaunches["open"] = time.Now().Add(-time.Minute) // too long ago to take a window
		})
		for _, id := range []string{"pad.open", "pad.term"} {
			client := startIdentified(t, c, id)
			if client == nil {
				return
			}
			defer client.Close()
		}
		onCompositor(t, c, func() {
			term, open := c.viewByAppID("pad.term"), c.viewByAppID("pad.open")
			if term == nil || open == nil {
				t.Error("a window is missing")
				return
			}
			floating := func(view *toplevelView) bool {
				window, ok := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
				return ok && window.Tile.Floating
			}
			if !floating(term) || floating(open) {
				t.Errorf("floating: launched %t, want true; other %t, want false", floating(term), floating(open))
			}
			c.executeBindAction(toggle)
			if !c.model.InHiddenScratchpad(term.id) || runs != 1 {
				t.Errorf("a toggle hid the window %t, and the command ran %d times", c.model.InHiddenScratchpad(term.id), runs)
			}
			c.executeBindAction(bind.Action{Name: bind.ActionToggleScratchpad, Scratchpad: "open"})
			if !floating(open) || c.keyboardFocusedView() != open {
				t.Error("the open window was not taken into its scratchpad")
			}
		})
	})
}
