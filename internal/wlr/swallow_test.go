package wlr

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

func TestProcessParent(t *testing.T) {
	if got := processParent(os.Getpid()); got != os.Getppid() {
		t.Errorf("parent = %d, want %d", got, os.Getppid())
	}
	if got := processParent(-1); got != 0 {
		t.Errorf("no process has parent %d", got)
	}
}

// TestSwallowReplacesTheTerminal: a window started from a terminal takes its
// place, a focus request for the terminal goes to it, and the terminal is back
// with the keyboard when it closes. The test's clients share a process, which
// stands in for its own parent here.
func TestSwallowReplacesTheTerminal(t *testing.T) {
	cfg, err := config.Parse("t.kdl", []byte(`
window-rule { match app-id="^term"; terminal true; }
window-rule { match app-id="exempt"; swallow false; }`))
	if err != nil {
		t.Fatal(err)
	}
	c := newNestedWith(t, Options{WindowRules: cfg.WindowRules})
	c.processParent = func(pid int) int { return pid }
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		open := func(id string) (func(), *toplevelView) {
			client, err := testclient.StartToplevelClientAs(c.SocketName(), id, time.Minute)
			if err != nil {
				t.Error(err)
				return func() {}, nil
			}
			var view *toplevelView
			onCompositor(t, c, func() { view = c.viewByAppID(id) })
			return func() { client.Close() }, view
		}
		place := func(view *toplevelView) (x, y, w, h int, ok bool) {
			window, ok := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
			return window.Tile.X, window.Tile.Y, window.Tile.Width, window.Tile.Height, ok
		}
		type where struct {
			x, y, w, h int
			ok         bool
		}
		at := func(view *toplevelView) (got where) {
			got.x, got.y, got.w, got.h, got.ok = place(view)
			return got
		}

		closeOlder, older := open("term.older")
		defer closeOlder()
		closeTerm, term := open("term")
		defer closeTerm()
		if older == nil || term == nil {
			t.Error("a terminal is missing")
			return
		}
		var before where
		onCompositor(t, c, func() {
			if at(older) == at(term) || !at(older).ok {
				t.Error("a terminal swallowed another")
			}
			before = at(term)
		})

		closeExempt, exempt := open("exempt")
		onCompositor(t, c, func() {
			if !at(exempt).ok || !at(term).ok {
				t.Error("an exempt window swallowed the terminal")
			}
		})
		closeExempt()
		onCompositor(t, c, func() {
			c.focusView(term)
			before = at(term)
		})

		closeApp, app := open("app")
		onCompositor(t, c, func() {
			if got := at(app); got != before {
				t.Errorf("the window is at %+v, want the terminal's %+v", got, before)
			}
			if at(term).ok || term.presentationVisible || bool(term.tree.node.enabled) || !at(older).ok {
				t.Error("the focused terminal is still there, or the other one went")
			}
			if c.keyboardFocusedView() != app {
				t.Error("the window does not have the keyboard")
			}
			c.focusView(older)
			c.focusView(term)
			if c.keyboardFocusedView() != app {
				t.Error("focusing the hidden terminal did not focus the window over it")
			}
			for _, window := range c.Windows() {
				if window.Hidden != (window.ID == term.id) {
					t.Errorf("window %d listed as hidden %t", window.ID, window.Hidden)
				}
			}
		})
		closeApp()
		onCompositor(t, c, func() {
			if got := at(term); got != before || !term.presentationVisible || !bool(term.tree.node.enabled) {
				t.Errorf("the terminal came back at %+v, want %+v", got, before)
			}
			if c.keyboardFocusedView() != term {
				t.Error("the terminal does not have the keyboard back")
			}
		})
	})
}
