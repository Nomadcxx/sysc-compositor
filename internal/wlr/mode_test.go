package wlr

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// TestModeStandsInForTheGeneralBinds: only its binds and the all-modes ones
// run, Escape always leaves it, and a locked session does not have it.
func TestModeStandsInForTheGeneralBinds(t *testing.T) {
	const keyEscape, keyH, keyL, keyM = 1, 35, 38, 50
	cfg, err := config.Parse("mode.kdl", []byte(`
binds {
    H { switch-mode "own"; }
    L { switch-mode "resize"; }
    M all-modes=true { spawn "mute"; }
}
mode "resize" { H { set-column-width "-5%"; }; }
mode "own" { Escape { spawn "stay"; }; }
`))
	if err != nil {
		t.Fatal(err)
	}
	c, err := newDetachedKeyboardGroup(Keyboard{}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.destroyKeyboardGroup()
	c.recentWindows.Off = true
	opts := Options{Binds: cfg.Binds, Modes: cfg.Modes}
	c.configureBinds(opts)
	press := func(step string, keycode uint32, want string) {
		t.Helper()
		got := ""
		if binding, ok := c.matchKeyBinding(keycode); ok {
			got = binding.Actions[0].Name
		}
		if got != want {
			t.Errorf("%s: key %d ran %q, want %q", step, keycode, got, want)
		}
	}
	press("default", keyL, "switch-mode")
	press("default", keyEscape, "")
	if c.SwitchMode("absent") || !c.SwitchMode("resize") {
		t.Fatal("the wrong modes were accepted")
	}
	press("resize", keyH, "set-column-width")
	press("resize", keyL, "")
	press("resize", keyM, "spawn")
	press("resize", keyEscape, "switch-mode")
	c.sessionLocked = true
	press("locked", keyH, "")
	press("locked", keyEscape, "")
	c.sessionLocked = false
	c.configureBinds(opts)
	press("reloaded", keyH, "set-column-width")
	if binding, ok := c.dispatchKeyBinding(keyEscape); !ok || c.mode != "" {
		t.Errorf("Escape ran %+v and left mode %q", binding, c.mode)
	}
	press("left", keyL, "switch-mode")
	c.SwitchMode("own")
	press("own", keyEscape, "spawn")
	c.configureBinds(Options{Binds: cfg.Binds})
	press("mode gone", keyL, "switch-mode")
}
