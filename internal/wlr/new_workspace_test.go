package wlr

import (
	"os/exec"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
)

// TestNewWorkspaceBindMovesTheWindow: a key bind moves the focused window to a
// workspace of its own beside the active one, and the focus goes along.
func TestNewWorkspaceBindMovesTheWindow(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		first := startIdentified(t, c, "new.first")
		if first == nil {
			return
		}
		defer first.Close()
		second := startIdentified(t, c, "new.second")
		if second == nil {
			return
		}
		defer second.Close()
		onCompositor(t, c, func() {
			stays, moves := c.viewByAppID("new.first"), c.viewByAppID("new.second")
			if stays == nil || moves == nil {
				t.Error("a client window is missing")
				return
			}
			check := func(step string, wantStays, wantMoves int) {
				t.Helper()
				snapshot := c.WorkspaceSnapshot()
				index := func(id uint64) int {
					window, _ := findWindowSnapshot(snapshot.Windows, id)
					for i, workspace := range snapshot.Workspaces {
						if workspace.ID == window.WorkspaceID {
							return i
						}
					}
					return -1
				}
				if a, b := index(stays.id), index(moves.id); a != wantStays || b != wantMoves {
					t.Errorf("%s: windows on workspaces %d and %d, want %d and %d", step, a, b, wantStays, wantMoves)
				}
				if c.focusedView != moves {
					t.Errorf("%s: the focus did not go along", step)
				}
			}
			c.focusView(moves)
			c.executeBindAction(bind.Action{Name: bind.ActionMoveWindowToNewWorkspaceBelow, Focus: true})
			check("below", 0, 1)
			c.executeBindAction(bind.Action{Name: bind.ActionMoveColumnToNewWorkspaceAbove, WorkspaceIndex: 1, Focus: true})
			check("above the first", 1, 0)
		})
	})
}
