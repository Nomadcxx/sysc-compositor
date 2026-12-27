package config

import (
	"strings"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
)

// TestModeHasItsOwnBinds, which a later section of the same mode adds to or
// replaces, and none of them join the general binds.
func TestModeHasItsOwnBinds(t *testing.T) {
	cfg, err := Parse("mode.kdl", []byte(`
binds {
    Mod+R { switch-mode "resize"; }
    XF86AudioMute all-modes=true { spawn "mute"; }
}
mode "resize" {
    Left { set-column-width "-5%"; }
    Escape { switch-mode "default"; }
}
mode "resize" {
    Left repeat=false { set-column-width "-10%"; }
    Right { set-column-width "+10%"; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Modes) != 1 || len(cfg.Modes["resize"]) != 3 {
		t.Fatalf("modes = %+v", cfg.Modes)
	}
	var keys []string
	for _, b := range cfg.Modes["resize"] {
		keys = append(keys, b.Chord.Key)
		if b.Chord.Key == "Left" && b.Repeat {
			t.Error("the first section's Left was kept")
		}
	}
	if got := strings.Join(keys, " "); got != "Escape Left Right" {
		t.Errorf("binds %q", got)
	}
	for _, b := range cfg.Binds {
		if b.Chord.Key == "Left" && b.Chord.Modifiers == 0 {
			t.Error("a mode's bind is among the general ones")
		}
		if b.Actions[0].Name == bind.ActionSwitchMode && b.Actions[0].Mode != "resize" {
			t.Errorf("switch-mode to %q", b.Actions[0].Mode)
		}
		if want := b.Chord.Key == "XF86AudioMute"; b.AllModes != want {
			t.Errorf("%s: all-modes %t", b.Chord.Key, b.AllModes)
		}
	}
}

func TestModeErrors(t *testing.T) {
	for src, want := range map[string]string{
		`mode { }`:           "mode",
		`mode "" { }`:        "mode",
		`mode "default" { }`: "default",
		`mode "a" { Left all-modes=true { quit; }; }`:  "all-modes",
		`mode "a" { Left { quit; }; Left { quit; }; }`: "duplicate",
		`binds { Mod+R { switch-mode "a"; }; }`:        `"a"`,
		`mode "a" { Left { switch-mode "b"; }; }`:      `"b"`,
		`binds { Mod+R { switch-mode; }; }`:            "switch-mode",
		`binds { Mod+R all-modes=1 { quit; }; }`:       "all-modes",
	} {
		if _, err := Parse("mode.kdl", []byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%s) = %v, want an error about %s", src, err, want)
		}
	}
}
