package wlr

import (
	"os/exec"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

// startIdentified maps a toplevel client with the given app-id.
func startIdentified(t *testing.T, c *Compositor, appID string) *testclient.ToplevelClient {
	t.Helper()
	client, err := testclient.StartToplevelClient(c.SocketName(), time.Minute)
	if err != nil {
		t.Error(err)
		return nil
	}
	if err := client.SetIdentity(appID, appID); err != nil {
		t.Error(err)
		client.Close()
		return nil
	}
	return client
}

func (c *Compositor) viewByAppID(appID string) *toplevelView {
	for _, view := range c.views {
		if cString(view.toplevel.app_id) == appID {
			return view
		}
	}
	return nil
}

// reopen places the window again as if it had just mapped, and returns whether
// it takes the focus and where it is.
func (c *Compositor) reopen(view *toplevelView, rules ...config.WindowRule) (bool, wm.WindowSnapshot) {
	c.windowRules = rules
	c.model.RemoveWindow(view.id)
	c.model.DestroyWindow(view.id)
	takesFocus := c.mapWindowWithRules(view, false)
	window, _ := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
	return takesFocus, window
}

// TestDialogOpensFloatingOverItsParent: a window with a parent floats over it
// on the parent's workspace, and takes the focus only when the parent has it.
// An open-floating false rule tiles it.
func TestDialogOpensFloatingOverItsParent(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		parent := startIdentified(t, c, "dialog.parent")
		if parent == nil {
			return
		}
		defer parent.Close()
		child := startIdentified(t, c, "dialog.child")
		if child == nil {
			return
		}
		defer child.Close()
		handle, err := parent.ExportToplevel()
		if err != nil {
			t.Error(err)
			return
		}
		if err := child.SetForeignParent(handle); err != nil {
			t.Error(err)
			return
		}
		onCompositor(t, c, func() {
			parentView, childView := c.viewByAppID("dialog.parent"), c.viewByAppID("dialog.child")
			if parentView == nil || childView == nil {
				t.Error("a client window is missing")
				return
			}
			c.model.RemoveWindow(childView.id)
			c.focusView(parentView)
			takesFocus, window := c.reopen(childView)
			over, _ := findWindowSnapshot(c.WorkspaceSnapshot().Windows, parentView.id)
			if !takesFocus || !window.Tile.Floating || window.WorkspaceID != over.WorkspaceID {
				t.Errorf("dialog of the focused window: focus=%t, window %+v, want a focused float on workspace %d",
					takesFocus, window, over.WorkspaceID)
			}
			x := over.Tile.X + (over.Tile.Width-window.Tile.Width)/2
			y := over.Tile.Y + (over.Tile.Height-window.Tile.Height)/2
			if window.Tile.X != x || window.Tile.Y != y {
				t.Errorf("dialog at (%d,%d), want centred over its parent at (%d,%d)", window.Tile.X, window.Tile.Y, x, y)
			}

			c.model.RemoveWindow(childView.id)
			c.model.FocusWorkspaceDownOn(over.Output)
			current, _ := c.focusedWorkspaceID()
			takesFocus, window = c.reopen(childView)
			if now, _ := c.focusedWorkspaceID(); takesFocus || now != current || window.WorkspaceID != over.WorkspaceID {
				t.Errorf("dialog of a window elsewhere: focus=%t, workspace %d to %d, window on %d, want no switch and workspace %d",
					takesFocus, current, now, window.WorkspaceID, over.WorkspaceID)
			}

			tile := false
			if _, window = c.reopen(childView, config.WindowRule{OpenFloating: &tile}); window.Tile.Floating {
				t.Error("open-floating false did not tile the dialog")
			}
		})
	})
}

// TestFixedHeightWindowOpensFloating: equal minimum and maximum heights float a
// window, a window rule's limits count, and a resizable window tiles.
func TestFixedHeightWindowOpensFloating(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		client := startIdentified(t, c, "fixed.height")
		if client == nil {
			return
		}
		defer client.Close()
		check := func(name string, want bool, rules ...config.WindowRule) {
			t.Helper()
			onCompositor(t, c, func() {
				view := c.viewByAppID("fixed.height")
				if view == nil {
					t.Errorf("%s: the window is missing", name)
					return
				}
				if _, window := c.reopen(view, rules...); window.Tile.Floating != want {
					t.Errorf("%s: floating = %t, want %t", name, window.Tile.Floating, want)
				}
			})
		}
		height := 150
		check("no limits", false)
		check("fixed by rules", true, config.WindowRule{MinHeight: &height, MaxHeight: &height})
		if err := client.SetSizeLimits(0, 150, 0, 150); err != nil {
			t.Error(err)
			return
		}
		check("fixed by the client", true)
		if err := client.SetSizeLimits(0, 100, 0, 150); err != nil {
			t.Error(err)
			return
		}
		check("resizable", false)
	})
}

// TestActivationTokenFocusesOverAFullscreenWindow: a new window leaves the
// focus with an active fullscreen window, unless it was spawned with a token.
func TestActivationTokenFocusesOverAFullscreenWindow(t *testing.T) {
	requireTools(t, "foot")
	c := newNested(t)
	mapped := make(chan struct{}, 4)
	c.viewMapped = func(*toplevelView) { mapped <- struct{}{} }
	runTools(t, c, func(tool func(string, ...string) *exec.Cmd) {
		client := startIdentified(t, c, "fullscreen.window")
		if client == nil {
			return
		}
		defer client.Close()
		<-mapped
		token := ""
		onCompositor(t, c, func() {
			if view := c.viewByAppID("fullscreen.window"); view == nil || !c.SetFullscreen(view.id, true) {
				t.Error("the first window did not go fullscreen")
			}
			var err error
			if token, err = c.CreateActivationToken(); err != nil {
				t.Error(err)
			}
		})
		open := func(appID, token, want string) {
			t.Helper()
			foot := tool("foot", "--app-id="+appID, "sleep", "20")
			foot.Env = append(foot.Env, "XDG_ACTIVATION_TOKEN="+token)
			if err := foot.Start(); err != nil {
				t.Error(err)
				return
			}
			t.Cleanup(func() { _ = foot.Process.Kill(); _ = foot.Wait() })
			select {
			case <-mapped:
			case <-time.After(5 * time.Second):
				t.Errorf("%s did not map", appID)
				return
			}
			onCompositor(t, c, func() {
				if view := c.focusedView; view == nil || cString(view.toplevel.app_id) != want {
					t.Errorf("after %s opened, the focused window is %v, want %s", appID, view, want)
				}
			})
		}
		open("plain", "", "fullscreen.window")
		open("activated", token, "activated")
	})
}

// TestFocusRaisesFloatingWindowInTheScene: a focused floating window draws over
// the others, focus-follows-mouse leaves the stack, and a window that becomes a
// dialog stays over its parent.
func TestFocusRaisesFloatingWindowInTheScene(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		first := startIdentified(t, c, "stack.first")
		if first == nil {
			return
		}
		defer first.Close()
		second := startIdentified(t, c, "stack.second")
		if second == nil {
			return
		}
		defer second.Close()
		check := func(step, top string, act func(a, b *toplevelView)) {
			t.Helper()
			onCompositor(t, c, func() {
				a, b := c.viewByAppID("stack.first"), c.viewByAppID("stack.second")
				if a == nil || b == nil {
					t.Errorf("%s: a client window is missing", step)
					return
				}
				act(a, b)
				over, under := a, b
				if top == "stack.second" {
					over, under = b, a
				}
				if !sceneNodeBefore(&under.tree.node, &over.tree.node) {
					t.Errorf("%s: %s does not draw on top", step, top)
				}
			})
		}
		check("both float", "stack.second", func(a, b *toplevelView) {
			c.SetWindowFloating(a.id, true)
			c.SetWindowFloating(b.id, true)
			c.focusView(b)
		})
		check("focus follows the mouse", "stack.second", func(a, _ *toplevelView) { c.focusViewWithoutRaising(a) })
		check("click", "stack.first", func(a, _ *toplevelView) { c.focusView(a) })
		handle, err := first.ExportToplevel()
		if err != nil {
			t.Error(err)
			return
		}
		if err := second.SetForeignParent(handle); err != nil {
			t.Error(err)
			return
		}
		check("new parent", "stack.second", func(_, _ *toplevelView) {})
		check("focused parent", "stack.second", func(a, _ *toplevelView) { c.focusView(a) })
	})
}
