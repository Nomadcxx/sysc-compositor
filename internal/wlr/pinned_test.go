package wlr

import (
	"os/exec"
	"slices"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
)

// TestPinnedWindowStaysDrawnAcrossWorkspaces: it does not move or hide while
// the workspace under it switches, and it draws above the other floats.
func TestPinnedWindowStaysDrawnAcrossWorkspaces(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		for _, id := range []string{"pin.tiled", "pin.app", "pin.float"} {
			client := startIdentified(t, c, id)
			if client == nil {
				return
			}
			defer client.Close()
		}
		onCompositor(t, c, func() {
			view, tiled, float := c.viewByAppID("pin.app"), c.viewByAppID("pin.tiled"), c.viewByAppID("pin.float")
			if view == nil || tiled == nil || float == nil {
				t.Error("a window is missing")
				return
			}
			c.focusView(view)
			c.executeBindAction(bind.Action{Name: bind.ActionToggleWindowPinned})
			window, _ := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
			if !window.Pinned || !window.Tile.Floating {
				t.Errorf("not pinned and floating: %+v", window)
			}
			c.SetWindowFloating(float.id, true)
			c.focusView(float)
			c.applyWorkspaceModel()
			if n := len(c.floatingOrder); n != 2 || slices.Index(c.floatingOrder, view.id) != 1 {
				t.Errorf("stacking %v, want %d on top", c.floatingOrder, view.id)
			}
			x, y := view.layoutPosition()
			c.focusView(tiled)
			c.executeBindAction(bind.Action{Name: bind.ActionFocusWorkspaceDown})
			// The switch is still running here.
			if nowX, nowY := view.layoutPosition(); nowX != x || nowY != y {
				t.Errorf("moved from %v,%v to %v,%v", x, y, nowX, nowY)
			}
			if !view.presentationVisible || !bool(view.tree.node.enabled) {
				t.Error("the pinned window is not drawn")
			}
			if c.keyboardFocusedView() == view {
				t.Error("the switch gave the pinned window the keyboard")
			}
			c.executeBindAction(bind.Action{Name: bind.ActionFocusWorkspaceUp})
			c.ToggleWindowPinned(&view.id)
			c.executeBindAction(bind.Action{Name: bind.ActionFocusWorkspaceDown})
			window, _ = findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
			if window.Pinned {
				t.Errorf("still pinned: %+v", window)
			}
			for _, workspace := range c.WorkspaceSnapshot().Workspaces {
				if workspace.ID == window.WorkspaceID && workspace.IsActive {
					t.Error("the unpinned window followed the switch")
				}
			}
		})
	})
}
