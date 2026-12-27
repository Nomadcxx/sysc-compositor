package config

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
)

// TestNewWorkspaceBinds: the reference is optional, and the focus follows
// unless the bind says otherwise.
func TestNewWorkspaceBinds(t *testing.T) {
	cfg, err := Parse("new-workspace.kdl", []byte(`
binds {
    Mod+A { move-window-to-new-workspace-below; }
    Mod+B { move-window-to-new-workspace-above 2 focus=false; }
    Mod+C { move-column-to-new-workspace-below "web"; }
    Mod+D { move-column-to-new-workspace-above; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []bind.Action{
		{Name: bind.ActionMoveWindowToNewWorkspaceBelow, Focus: true},
		{Name: bind.ActionMoveWindowToNewWorkspaceAbove, WorkspaceIndex: 2},
		{Name: bind.ActionMoveColumnToNewWorkspaceBelow, WorkspaceName: "web", Focus: true},
		{Name: bind.ActionMoveColumnToNewWorkspaceAbove, Focus: true},
	}
	if len(cfg.Binds) != len(want) || len(cfg.Warnings) != 0 {
		t.Fatalf("binds = %d, warnings %v", len(cfg.Binds), cfg.Warnings)
	}
	for i, action := range want {
		got := cfg.Binds[i].Actions[0]
		if got.Name != action.Name || got.Focus != action.Focus || got.WorkspaceIndex != action.WorkspaceIndex || got.WorkspaceName != action.WorkspaceName {
			t.Errorf("bind %d = %+v, want %+v", i, got, action)
		}
	}
	for _, bad := range []string{"move-window-to-new-workspace-below 0;", "move-window-to-new-workspace-below 1 2;", "move-column-to-new-workspace-above follow=true;"} {
		if _, err := Parse("bad.kdl", []byte("binds { Mod+A { "+bad+" } }")); err == nil {
			t.Errorf("%s parsed", bad)
		}
	}
}
