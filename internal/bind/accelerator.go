package bind

import (
	"fmt"
	"strings"
)

// GlobalShortcut is a key an app asked the desktop portal for.
type GlobalShortcut struct {
	ID    uint32
	Chord Chord
}

// acceleratorModifiers are the modifier tokens of Mutter's
// meta-accel-parse.c that a bind here can hold.
var acceleratorModifiers = map[string]Modifier{
	"control": ModifierCtrl, "ctrl": ModifierCtrl, "ctl": ModifierCtrl, "primary": ModifierCtrl,
	"shift": ModifierShift, "shft": ModifierShift,
	"alt": ModifierAlt, "mod1": ModifierAlt,
	"super": ModifierSuper, "mod4": ModifierSuper,
	"mod3": ModifierLevel5, "mod5": ModifierLevel3,
}

// ParseAccelerator parses a GNOME accelerator such as <Control><Shift>F9, the
// form xdg-desktop-portal-gnome grabs keys in.
func ParseAccelerator(spec string) (Chord, error) {
	chord := Chord{Trigger: TriggerKey}
	rest := spec
	for strings.HasPrefix(rest, "<") {
		token, after, closed := strings.Cut(rest[1:], ">")
		modifier, known := acceleratorModifiers[strings.ToLower(token)]
		if !closed || !known {
			return Chord{}, fmt.Errorf("accelerator %q: unsupported modifier %q", spec, token)
		}
		chord.Modifiers |= Modifiers(modifier)
		rest = after
	}
	if rest == "" || strings.ContainsAny(rest, "<> \t\r\n") {
		return Chord{}, fmt.Errorf("accelerator %q: invalid key name %q", spec, rest)
	}
	chord.Key = rest
	return chord, nil
}
