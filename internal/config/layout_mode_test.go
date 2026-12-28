package config

import (
	"slices"
	"strings"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

func TestLayoutMode(t *testing.T) {
	cfg, err := Parse("t.kdl", []byte(`
layout { mode "master"; master-width 0.6; }
output "DP-1" { layout { mode "scrolling"; }; }
output "DP-2" { layout { mode "dwindle"; }; }
workspace "work" { layout { master-width 0.7; }; }
binds {
    Mod+A { set-workspace-layout "master"; }
    Mod+B { set-workspace-layout "scrolling" "master"; }
    Mod+C { set-master-count "+1"; }
    Mod+D { set-master-count "2"; }
}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Layout.Mode != layout.ModeMaster || cfg.Layout.MasterWidth != 0.6 {
		t.Errorf("layout %v %v", cfg.Layout.Mode, cfg.Layout.MasterWidth)
	}
	if part := cfg.Outputs[0].Layout; *part.Mode != layout.ModeScrolling || part.MasterWidth != nil {
		t.Errorf("output %+v", part)
	}
	if part := cfg.Outputs[1].Layout; *part.Mode != layout.ModeDwindle {
		t.Errorf("output %+v", part)
	}
	if part := cfg.Workspaces[0].Layout; part.Mode != nil || *part.MasterWidth != 0.7 {
		t.Errorf("workspace %+v", part)
	}
	want := []bind.Action{
		{Name: bind.ActionSetWorkspaceLayout, Args: []string{"master"}},
		{Name: bind.ActionSetWorkspaceLayout, Args: []string{"scrolling", "master"}},
		{Name: bind.ActionSetMasterCount, Count: 1, Relative: true},
		{Name: bind.ActionSetMasterCount, Count: 2},
	}
	for i, b := range cfg.Binds {
		got := b.Actions[0]
		if got.Name != want[i].Name || got.Count != want[i].Count || got.Relative != want[i].Relative ||
			want[i].Args != nil && !slices.Equal(got.Args, want[i].Args) {
			t.Errorf("bind %d: %+v", i, got)
		}
	}
	if cfg, err := Parse("t.kdl", nil); err != nil || cfg.Layout.Mode != layout.ModeScrolling || cfg.Layout.MasterWidth != 0.55 {
		t.Errorf("defaults: %v %+v", err, cfg)
	}
	for text, want := range map[string]string{
		`layout { mode "grid"; }`:                           "scrolling, master or dwindle",
		`layout { master-width 1.2; }`:                      "master-width",
		`workspace "a" { layout { mode "grid"; }; }`:        "scrolling, master or dwindle",
		`binds { Mod+A { set-workspace-layout; }; }`:        "set-workspace-layout",
		`binds { Mod+A { set-workspace-layout "grid"; }; }`: "scrolling, master or dwindle",
		`binds { Mod+A { set-master-count "x"; }; }`:        "set-master-count",
		`binds { Mod+A { set-master-count "0"; }; }`:        "set-master-count",
	} {
		if _, err := Parse("t.kdl", []byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
}
