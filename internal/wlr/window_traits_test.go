package wlr

import (
	"os/exec"
	"regexp"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// TestWindowRulesFollowWhatTheClientSays: a content type, a tag and a modal
// dialog hint each apply and lift a rule while the window is open, the tag
// also places a window that opens, and it keeps a window out of captures.
func TestWindowRulesFollowWhatTheClientSays(t *testing.T) {
	c := newNested(t)
	yes, game, cast := true, "game", "screencast"
	rules := []config.WindowRule{
		{Matches: []config.RuleMatch{{ContentType: &game}}, VariableRefreshRate: &yes},
		{Matches: []config.RuleMatch{{Tag: regexp.MustCompile("^pad$")}}, OpenFloating: &yes, BlockOutFrom: &cast},
		{Matches: []config.RuleMatch{{IsModal: &yes}}, OpenMaximized: &yes},
	}
	c.windowRules = rules
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		client := startIdentified(t, c, "traits.app")
		if client == nil {
			return
		}
		defer client.Close()
		check := func(step string, vrr, tagged, modal bool) {
			t.Helper()
			onCompositor(t, c, func() {
				view := c.viewByAppID("traits.app")
				if view == nil {
					t.Errorf("%s: the window is missing", step)
					return
				}
				got := view.appearance
				if (got.VariableRefreshRate != nil) != vrr || (got.OpenFloating != nil) != tagged || (got.OpenMaximized != nil) != modal {
					t.Errorf("%s: content type %t, tag %t, modal %t applied, want %t, %t, %t", step,
						got.VariableRefreshRate != nil, got.OpenFloating != nil, got.OpenMaximized != nil, vrr, tagged, modal)
				}
			})
		}
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Error(err)
			}
		}
		check("opened", false, false, false)
		if content, err := client.ContentType(); err != nil {
			t.Error(err)
		} else {
			must(content.Set(3))
			check("game", true, false, false)
			must(content.Set(2))
			check("video", false, false, false)
		}
		if dialog, err := client.Dialog(); err != nil {
			t.Error(err)
		} else {
			must(dialog.SetModal(true))
			check("modal", false, false, true)
			must(dialog.SetModal(false))
			check("not modal", false, false, false)
			must(dialog.SetModal(true))
			must(dialog.Destroy())
			check("dialog object gone", false, false, false)
		}
		must(client.SetTag("pad"))
		check("tagged", false, true, false)
		onCompositor(t, c, func() {
			view := c.viewByAppID("traits.app")
			if view == nil {
				return
			}
			c.syncCapturePrivacy()
			if view.captureIdentity == nil || !view.captureIdentity.blockedCast {
				t.Error("the tag's block-out-from rule does not hide the window from a cast")
			}
			if _, window := c.reopen(view, rules...); !window.Tile.Floating {
				t.Error("the tag's open-floating rule did not place a window that opens")
			}
		})
	})
}
