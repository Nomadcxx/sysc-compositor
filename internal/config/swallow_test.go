package config

import "testing"

func TestSwallowRules(t *testing.T) {
	cfg, err := Parse("t.kdl", []byte(`
window-rule { match app-id="kitty"; terminal true; }
window-rule { match app-id="kitty" title="logs"; terminal false; }
window-rule { match app-id="gimp"; swallow false; }`))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		app, title        string
		terminal, swallow bool
	}{{"kitty", "shell", true, true}, {"kitty", "logs", false, true}, {"gimp", "", false, false}, {"mpv", "", false, true}} {
		got := ResolveWindowRules(cfg.WindowRules, test.app, test.title, WindowState{})
		if terminal, swallow := got.IsTerminal(), got.Swallows(); terminal != test.terminal || swallow != test.swallow {
			t.Errorf("%s %q: terminal %t, swallow %t", test.app, test.title, terminal, swallow)
		}
	}
	if _, err := Parse("t.kdl", []byte(`window-rule { terminal "yes"; }`)); err == nil {
		t.Error("a terminal that is not true or false was accepted")
	}
}
