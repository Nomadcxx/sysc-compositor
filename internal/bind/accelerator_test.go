package bind

import "testing"

// TestParseAcceleratorReadsMutterNames: the GNOME portal names keys the way
// Mutter's meta-accel-parse.c reads them.
func TestParseAcceleratorReadsMutterNames(t *testing.T) {
	const ctrl, shift, alt, super = Modifiers(ModifierCtrl), Modifiers(ModifierShift), Modifiers(ModifierAlt), Modifiers(ModifierSuper)
	for _, test := range []struct {
		spec string
		want Chord
	}{
		{"KP_Multiply", Chord{Key: "KP_Multiply"}},
		{"<Control>KP_Multiply", Chord{Key: "KP_Multiply", Modifiers: ctrl}},
		{"<ctrl><ALT><shft>a", Chord{Key: "a", Modifiers: ctrl | alt | shift}},
		{"<Primary><Control>a", Chord{Key: "a", Modifiers: ctrl}},
		{"<Super>F9", Chord{Key: "F9", Modifiers: super}},
		{"<Mod1><Mod4>a", Chord{Key: "a", Modifiers: alt | super}},
		{"<Mod3><Mod5>a", Chord{Key: "a", Modifiers: Modifiers(ModifierLevel5 | ModifierLevel3)}},
		{"<Control>plus", Chord{Key: "plus", Modifiers: ctrl}},
		{"Control_R", Chord{Key: "Control_R"}},
		{"MouseLeft", Chord{Key: "MouseLeft"}}, // no mouse trigger: Mutter has no such key
	} {
		if got, err := ParseAccelerator(test.spec); err != nil || got != test.want {
			t.Errorf("ParseAccelerator(%q) = %+v, %v, want %+v", test.spec, got, err, test.want)
		}
	}
	for _, spec := range []string{"", "<Control>", "<Hyper>a", "<Mod2>a", "<Control", "a b", "<Control>a<Shift>"} {
		if got, err := ParseAccelerator(spec); err == nil {
			t.Errorf("ParseAccelerator(%q) = %+v, want an error", spec, got)
		}
	}
}
