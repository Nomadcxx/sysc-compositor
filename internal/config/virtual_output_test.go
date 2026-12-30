package config

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
)

func TestVirtualOutputBinds(t *testing.T) {
	cfg, err := Parse("t.kdl", []byte(`binds {
    Mod+A { create-virtual-output "TV" 1920 1080; }
    Mod+B { create-virtual-output "TV" 2560 1600 refresh=120; }
    Mod+C { create-virtual-output "TV" 2560 1600 refresh=59.94; }
    Mod+D { remove-virtual-output "TV"; }
}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []bind.VirtualOutput{{Name: "TV", Width: 1920, Height: 1080}, {Name: "TV", Width: 2560, Height: 1600, Refresh: 120},
		{Name: "TV", Width: 2560, Height: 1600, Refresh: 59.94}, {Name: "TV"}}
	if len(cfg.Binds) != len(want) {
		t.Fatalf("binds = %+v", cfg.Binds)
	}
	for i, b := range cfg.Binds {
		if got := b.Actions[0].VirtualOutput; got != want[i] {
			t.Errorf("bind %d = %+v, want %+v", i, got, want[i])
		}
	}
	for _, text := range []string{
		`create-virtual-output "TV" 1920 1080 refresh="fast"`, `create-virtual-output "TV" 1920 1080 refresh=5000`,
		`create-virtual-output "TV" 1920 1080 hz=60`, `remove-virtual-output "TV" refresh=60`,
	} {
		if _, err := Parse("t.kdl", []byte("binds { Mod+A { "+text+"; }; }")); err == nil {
			t.Errorf("%s was accepted", text)
		}
	}
}
