package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
)

func TestScratchpadSection(t *testing.T) {
	cfg, err := Parse("test.kdl", []byte(`
scratchpad "term" {
    match app-id="^scratch-term$"
    match title="^Scratch$"
    spawn "kitty" "--app-id" "scratch-term"
}
scratchpad "music" {
    spawn-sh "exec spotify"
}
binds {
    Mod+T { toggle-scratchpad "term"; }
    Mod+Minus { toggle-scratchpad; }
    Mod+Shift+Minus { move-window-to-scratchpad; }
    Mod+Shift+T { move-window-to-scratchpad "term"; }
}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Scratchpads) != 2 {
		t.Fatalf("%d scratchpads, want 2", len(cfg.Scratchpads))
	}
	term := cfg.Scratchpads[0]
	if term.Name != "term" || !reflect.DeepEqual(term.Spawn, []string{"kitty", "--app-id", "scratch-term"}) || cfg.Scratchpads[1].SpawnSh != "exec spotify" {
		t.Errorf("scratchpads = %+v", cfg.Scratchpads)
	}
	for _, window := range []struct {
		appID, title string
		want         bool
	}{{"scratch-term", "", true}, {"kitty", "Scratch", true}, {"kitty", "zsh", false}} {
		if got := term.Matches(window.appID, window.title, WindowState{}); got != window.want {
			t.Errorf("match %+v = %t", window, got)
		}
	}
	if cfg.Scratchpads[1].Matches("spotify", "", WindowState{}) {
		t.Error("a scratchpad without a match takes every window")
	}
	var got []string
	for _, binding := range cfg.Binds {
		got = append(got, binding.Actions[0].Name+" "+binding.Actions[0].Scratchpad)
	}
	want := []string{bind.ActionToggleScratchpad + " term", bind.ActionToggleScratchpad + " ",
		bind.ActionMoveWindowToScratchpad + " ", bind.ActionMoveWindowToScratchpad + " term"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("binds = %q, want %q", got, want)
	}
}

func TestScratchpadSectionErrors(t *testing.T) {
	for text, want := range map[string]string{
		`scratchpad { spawn "a"; }`:                       "name",
		`scratchpad "" { spawn "a"; }`:                    "name",
		`scratchpad "a" { spawn "b"; spawn-sh "c"; }`:     "one command",
		`scratchpad "a" { size 3; }`:                      "size",
		`scratchpad "a" { match app-id="("; }`:            "regular expression",
		"scratchpad \"a\" {}\nscratchpad \"a\" {}":        "twice",
		`binds { Mod+T { toggle-scratchpad "a" "b"; }; }`: "scratchpad name",
		`binds { Mod+T { toggle-scratchpad ""; }; }`:      "scratchpad name",
	} {
		if _, err := Parse("test.kdl", []byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want one about %q", text, err, want)
		}
	}
}
