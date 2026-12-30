package config

import "testing"

func TestAllowTearing(t *testing.T) {
	cfg, err := Parse("t.kdl", []byte(`output "A" { allow-tearing; }
output "B" { allow-tearing false; }
output "C" {}
window-rule { match app-id="yes"; allow-tearing true; }
window-rule { match app-id="no"; allow-tearing false; }`))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false, false} {
		if got := cfg.Outputs[i]; got.AllowTearing != want {
			t.Errorf("output %s: %v, want %v", got.Name, got.AllowTearing, want)
		}
	}
	for app, want := range map[string]bool{"yes": true, "no": false} {
		if got := cfg.ResolveWindowRules(app, "", WindowState{}).AllowTearing; got == nil || *got != want {
			t.Errorf("%s: %v, want %v", app, got, want)
		}
	}
	if got := cfg.ResolveWindowRules("other", "", WindowState{}).AllowTearing; got != nil {
		t.Errorf("no rule: %v, want unset", *got)
	}
	for _, source := range []string{`output "A" { allow-tearing 1; }`, `window-rule { allow-tearing; }`} {
		if _, err := Parse("t.kdl", []byte(source)); err == nil {
			t.Errorf("%s was accepted", source)
		}
	}
}
