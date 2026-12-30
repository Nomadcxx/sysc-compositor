package bind

import (
	"strings"
	"testing"
)

func TestParseActionVirtualOutput(t *testing.T) {
	got, supported, err := ParseAction("create-virtual-output", []string{"TV-1", "1920", "1080"})
	if want := (VirtualOutput{Name: "TV-1", Width: 1920, Height: 1080}); err != nil || !supported || got.VirtualOutput != want {
		t.Fatalf("create = %+v, %v, %v, want %+v", got.VirtualOutput, supported, err, want)
	}
	got, supported, err = ParseAction("remove-virtual-output", []string{"TV-1"})
	if err != nil || !supported || got.VirtualOutput.Name != "TV-1" {
		t.Fatalf("remove = %+v, %v, %v", got.VirtualOutput, supported, err)
	}
	for _, bad := range [][]string{
		{"create-virtual-output"}, {"create-virtual-output", "TV"}, {"create-virtual-output", "TV", "1920"},
		{"create-virtual-output", "", "1920", "1080"}, {"create-virtual-output", "a b", "1920", "1080"},
		{"create-virtual-output", strings.Repeat("a", 65), "1920", "1080"},
		{"create-virtual-output", "TV", "0", "1080"}, {"create-virtual-output", "TV", "1920", "16385"},
		{"create-virtual-output", "TV", "wide", "1080"}, {"create-virtual-output", "TV", "1920", "1080", "60", "1"},
		{"remove-virtual-output"}, {"remove-virtual-output", ""}, {"remove-virtual-output", "a", "b"},
	} {
		if got, _, err := ParseAction(bad[0], bad[1:]); err == nil {
			t.Errorf("%q parsed as %+v, want an error", bad, got.VirtualOutput)
		}
	}
	for refresh, ok := range map[float64]bool{0: true, 59.94: true, 1000: true, 0.5: false, -1: false, 1001: false} {
		if err := (VirtualOutput{Name: "TV", Width: 1, Height: 1, Refresh: refresh}).Validate(); (err == nil) != ok {
			t.Errorf("refresh %v: %v, want ok=%v", refresh, err, ok)
		}
	}
}
