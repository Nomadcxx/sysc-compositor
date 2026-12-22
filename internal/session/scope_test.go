package session

import "testing"

func TestScopeNameEscapesTheCommand(t *testing.T) {
	for command, want := range map[string]string{
		"/usr/bin/foot":       "app-sysc-foot-7.scope",
		"xdg-open":            `app-sysc-xdg\x2dopen-7.scope`,
		"/opt/My App/run.bin": "app-sysc-run.bin-7.scope",
		"a b":                 `app-sysc-a\x20b-7.scope`,
	} {
		if got := scopeName(command, 7); got != want {
			t.Errorf("scopeName(%q) = %q, want %q", command, got, want)
		}
	}
}
