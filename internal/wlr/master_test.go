package wlr

import (
	"os/exec"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// TestMasterLayoutOnScreen: windows are drawn at the places the master and
// dwindle layouts give them, and a rule's column width does not move the border.
func TestMasterLayoutOnScreen(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		onCompositor(t, c, func() {
			c.windowRules = []config.WindowRule{{DefaultColumnWidth: &config.PresetSize{Value: 0.9}}}
			c.executeBindAction(bind.Action{Name: bind.ActionSetWorkspaceLayout, Args: []string{"master"}})
		})
		ids := []string{"master.a", "master.b", "master.c"}
		for _, id := range ids {
			client := startIdentified(t, c, id)
			if client == nil {
				return
			}
			defer client.Close()
		}
		tile := func(id string) (x, y, width, height int) {
			window, ok := findWindowSnapshot(c.WorkspaceSnapshot().Windows, c.viewByAppID(id).id)
			if !ok || window.Tile.Floating {
				t.Errorf("%s: %+v", id, window)
			}
			return window.Tile.X, window.Tile.Y, window.Tile.Width, window.Tile.Height
		}
		onCompositor(t, c, func() {
			ax, _, aw, ah := tile(ids[0])
			bx, by, bw, bh := tile(ids[1])
			cx, cy, cw, ch := tile(ids[2])
			if share := float64(aw) / float64(aw+bw); share < 0.53 || share > 0.57 {
				t.Errorf("the master column has %.2f of the width", share)
			}
			if bx <= ax || cx != bx || cw != bw || cy <= by || ah <= bh+ch {
				t.Errorf("master %d+%d %d, stack %d,%d %dx%d and %d,%d %dx%d", ax, aw, ah, bx, by, bw, bh, cx, cy, cw, ch)
			}
			for _, id := range ids {
				if view := c.viewByAppID(id); !view.presentationVisible {
					t.Errorf("%s is not drawn", id)
				}
			}
			c.executeBindAction(bind.Action{Name: bind.ActionSetMasterCount, Count: 1, Relative: true})
			if x, _, _, _ := tile(ids[1]); x != ax {
				t.Errorf("the second window is at %d, want it in the master column at %d", x, ax)
			}
			c.executeBindAction(bind.Action{Name: bind.ActionSetWorkspaceLayout, Args: []string{"dwindle"}})
			ax, _, aw, ah = tile(ids[0])
			bx, by, bw, bh = tile(ids[1])
			cx, cy, cw, ch = tile(ids[2])
			if bx < ax+aw || cx < bx || cy < by || cx == bx && cy == by || bw*bh >= aw*ah {
				t.Errorf("dwindle: %d,%dx%d, %d,%d %dx%d, %d,%d %dx%d", ax, aw, ah, bx, by, bw, bh, cx, cy, cw, ch)
			}
			c.executeBindAction(bind.Action{Name: bind.ActionSetWorkspaceLayout, Args: []string{"dwindle", "scrolling"}})
			for index, id := range ids {
				if window, _ := findWindowSnapshot(c.WorkspaceSnapshot().Windows, c.viewByAppID(id).id); int(window.Column) != index {
					t.Errorf("scrolling: %s is in column %d, want %d", id, window.Column, index)
				}
			}
		})
	})
}
