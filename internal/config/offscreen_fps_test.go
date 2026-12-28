package config

import "testing"

func TestOffscreenFPS(t *testing.T) {
	cfg, err := Parse("t.kdl", []byte("window-rule { offscreen-fps 5; }\nwindow-rule { match app-id=\"a\"; offscreen-fps 0; }"))
	if err != nil {
		t.Fatal(err)
	}
	for app, want := range map[string]float64{"a": 0, "b": 5} {
		if got := cfg.ResolveWindowRules(app, "", WindowState{}).OffscreenFPS; got == nil || *got != want {
			t.Errorf("%s: %v, want %v", app, got, want)
		}
	}
	for _, value := range []string{"-1", "31", `"a"`} {
		if _, err := Parse("t.kdl", []byte("window-rule { offscreen-fps "+value+"; }")); err == nil {
			t.Errorf("offscreen-fps %s was accepted", value)
		}
	}
}
