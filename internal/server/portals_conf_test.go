package server

import (
	"os"
	"strings"
	"testing"
)

// TestPortalsConfRoutesGlobalShortcutsToGnome: gnome.portal is UseIn=gnome, so
// the portal ignores its GlobalShortcuts unless our file names it.
func TestPortalsConfRoutesGlobalShortcutsToGnome(t *testing.T) {
	data, err := os.ReadFile("../../share/xdg-desktop-portal/sysc-portals.conf")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\norg.freedesktop.impl.portal.GlobalShortcuts=gnome\n") {
		t.Fatalf("sysc-portals.conf does not route GlobalShortcuts:\n%s", data)
	}
}
