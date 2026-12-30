package config

import "testing"

func TestLateDrawing(t *testing.T) {
	cfg, err := Parse("t.kdl", []byte(`output "A" { late-drawing; }
output "B" { late-drawing false; }
output "C" {}`))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false, false} {
		if got := cfg.Outputs[i]; got.LateDrawing != want {
			t.Errorf("output %s: %v, want %v", got.Name, got.LateDrawing, want)
		}
	}
	if _, err := Parse("t.kdl", []byte(`output "A" { late-drawing 1; }`)); err == nil {
		t.Error("a number was accepted")
	}
}
