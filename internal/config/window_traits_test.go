package config

import (
	"strings"
	"testing"
)

// TestWindowRuleMatchesWhatTheClientSays: content-type, xdg-tag and is-modal
// compare with what the client told the compositor about its window.
func TestWindowRuleMatchesWhatTheClientSays(t *testing.T) {
	for _, tc := range []struct {
		match  string
		traits WindowTraits
		want   bool
	}{
		{`content-type="game"`, WindowTraits{ContentType: "game"}, true},
		{`content-type="game"`, WindowTraits{ContentType: "video"}, false},
		{`content-type="game"`, WindowTraits{}, false},
		{`content-type="none"`, WindowTraits{}, true},
		{`xdg-tag="^main"`, WindowTraits{Tag: "main window"}, true},
		{`xdg-tag="^main"`, WindowTraits{Tag: "settings"}, false},
		{`xdg-tag="^main"`, WindowTraits{}, false},
		{`is-modal=true`, WindowTraits{Modal: true}, true},
		{`is-modal=true`, WindowTraits{}, false},
		{`is-modal=false`, WindowTraits{}, true},
	} {
		src := "window-rule {\n    match " + tc.match + "\n    open-maximized true\n}\n"
		cfg, err := Parse("traits.kdl", []byte(src))
		if err != nil {
			t.Errorf("Parse(%q): %v", src, err)
			continue
		}
		resolved := cfg.ResolveWindowRules("app", "title", WindowState{WindowTraits: tc.traits})
		if got := resolved.OpenMaximized != nil; got != tc.want {
			t.Errorf("match %s against %+v applied = %v, want %v", tc.match, tc.traits, got, tc.want)
		}
	}
	for match, want := range map[string]string{
		`content-type="film"`: "content-type",
		`content-type=true`:   "content-type",
		`xdg-tag="("`:         "xdg-tag",
		`xdg-tag=1`:           "xdg-tag",
		`is-modal="yes"`:      "is-modal must be boolean",
	} {
		_, err := Parse("bad.kdl", []byte("window-rule {\n    match "+match+"\n}\n"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("match %s: error = %v, want one containing %q", match, err, want)
		}
	}
}
