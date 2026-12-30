package wlr

import (
	"os/exec"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestHiddenWindowsAreSuspended: a window nobody can see hears so after a few
// seconds, and that it is seen again at once.
func TestHiddenWindowsAreSuspended(t *testing.T) {
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true}})
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		client := startIdentified(t, c, "hidden.app")
		if client == nil {
			return
		}
		defer client.Close()
		want := func(step string, suspended bool, within time.Duration) {
			t.Helper()
			for deadline := time.Now().Add(within); ; time.Sleep(20 * time.Millisecond) {
				got, err := client.Suspended()
				if err != nil {
					t.Errorf("%s: %v", step, err)
					return
				}
				if got == suspended {
					return
				}
				if time.Now().After(deadline) {
					t.Errorf("%s: suspended %t, want %t", step, got, suspended)
					return
				}
			}
		}
		var view *toplevelView
		// ticks stands in for the seconds of the timer.
		ticks := func(n int) {
			onCompositor(t, c, func() {
				for range n {
					c.suspendHiddenWindows()
				}
			})
		}
		onCompositor(t, c, func() { view = c.viewByAppID("hidden.app") })
		time.Sleep(100 * time.Millisecond) // the first frame
		ticks(suspendTicks + 1)
		want("in view", false, 0)

		onCompositor(t, c, func() { c.executeBindAction(bind.Action{Name: bind.ActionFocusWorkspaceDown}) })
		time.Sleep(50 * time.Millisecond)
		want("just hidden", false, 0)
		ticks(suspendTicks)
		want("hidden", true, time.Second)
		onCompositor(t, c, func() { c.executeBindAction(bind.Action{Name: bind.ActionFocusWorkspaceUp}) })
		want("shown again", false, 500*time.Millisecond)

		onCompositor(t, c, func() { c.executeBindAction(bind.Action{Name: bind.ActionFocusWorkspaceDown}) })
		time.Sleep(50 * time.Millisecond)
		ticks(suspendTicks)
		want("hidden again", true, time.Second)
		onCompositor(t, c, func() { c.OpenOverview() })
		want("in the overview", false, 500*time.Millisecond)
		ticks(suspendTicks + 1)
		want("still in the overview", false, 0)
		onCompositor(t, c, func() { c.CloseOverview() })
		time.Sleep(50 * time.Millisecond)

		fps := 20.0
		onCompositor(t, c, func() { view.appearance.OffscreenFPS = &fps })
		ticks(suspendTicks + 1)
		want("kept drawing by a rule", false, time.Second)
	})
}

// TestOffscreenFPS: a rule keeps a hidden window at about its rate, and not
// the other windows.
func TestOffscreenFPS(t *testing.T) {
	c := newNestedWith(t, Options{Animations: config.Animations{Off: true}})
	fps := 20.0
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		clients := map[string]*testclient.ToplevelClient{}
		for _, id := range []string{"plain.app", "game.app"} {
			client := startIdentified(t, c, id)
			if client == nil {
				return
			}
			defer client.Close()
			clients[id] = client
		}
		onCompositor(t, c, func() {
			c.viewByAppID("game.app").appearance.OffscreenFPS = &fps
			c.executeBindAction(bind.Action{Name: bind.ActionFocusWorkspaceDown})
			c.startOffscreenTimer()
		})
		time.Sleep(50 * time.Millisecond)
		for _, client := range clients {
			client.PaceFrames()
		}
		counts := map[string]chan int{}
		for id, client := range clients {
			counts[id] = make(chan int, 1)
			go func() {
				_, _ = client.Next(1500 * time.Millisecond)
				counts[id] <- client.FrameDones()
			}()
		}
		if got := <-counts["game.app"]; got < 15 || got > 32 {
			t.Errorf("the rule's window got %d frames in 1.5 s, want about 30", got)
		}
		if got := <-counts["plain.app"]; got > 3 {
			t.Errorf("the other window got %d frames in 1.5 s, want one a second", got)
		}
	})
}
