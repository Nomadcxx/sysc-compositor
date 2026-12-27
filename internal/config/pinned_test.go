package config

import "testing"

// TestOpenPinnedFloatsTheWindow, whatever else the rules say about floating.
func TestOpenPinnedFloatsTheWindow(t *testing.T) {
	for value, want := range map[string]bool{"true": true, "false": false} {
		cfg, err := Parse("pinned.kdl", []byte("window-rule {\n    open-floating false\n    open-pinned "+value+"\n}\n"))
		if err != nil {
			t.Fatal(err)
		}
		result := cfg.ResolveWindowRules("app", "title", WindowState{})
		if result.OpenPinned == nil || *result.OpenPinned != want || result.OpensFloating(false, 0, 0) != want {
			t.Errorf("open-pinned %s: %v, floats %t", value, result.OpenPinned, result.OpensFloating(false, 0, 0))
		}
	}
	if _, err := Parse("pinned.kdl", []byte("window-rule {\n    open-pinned 3\n}\n")); err == nil {
		t.Error("open-pinned 3 was accepted")
	}
}
