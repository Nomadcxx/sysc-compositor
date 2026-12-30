package wlr

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

const (
	keyF9   = 67
	keyMute = 113 // evdev KEY_MUTE, XF86AudioMute
)

type firedShortcut struct {
	id      uint32
	pressed bool
}

// recordShortcuts grabs shortcuts and records what fires.
func recordShortcuts(t *testing.T, c *Compositor, specs ...string) *[]firedShortcut {
	t.Helper()
	fired := &[]firedShortcut{}
	c.SetGlobalShortcutHandler(func(id uint32, pressed bool, _ uint32) { *fired = append(*fired, firedShortcut{id, pressed}) })
	c.SetGlobalShortcuts(parseShortcuts(t, specs...))
	return fired
}

func parseShortcuts(t *testing.T, specs ...string) []bind.GlobalShortcut {
	t.Helper()
	var shortcuts []bind.GlobalShortcut
	for i, spec := range specs {
		chord, err := bind.ParseAccelerator(spec)
		if err != nil {
			t.Fatal(err)
		}
		shortcuts = append(shortcuts, bind.GlobalShortcut{ID: uint32(i + 1), Chord: chord})
	}
	return shortcuts
}

func wantFired(t *testing.T, c *Compositor, fired *[]firedShortcut, what string, want ...firedShortcut) {
	t.Helper()
	onCompositor(t, c, func() {
		if len(*fired) != len(want) || len(want) > 0 && !reflect.DeepEqual(*fired, want) {
			t.Errorf("%s: fired %v, want %v", what, *fired, want)
		}
		*fired = nil
	})
}

// TestGlobalShortcutFiresWhileAnotherWindowHasFocus: an app's shortcut fires
// on press and release and stays out of the focused window; the release
// counts even when the modifier was let go first, and holding does not repeat.
func TestGlobalShortcutFiresWhileAnotherWindowHasFocus(t *testing.T) {
	c := newNested(t)
	kb := attachFakeKeyboard(t, c)
	fired := recordShortcuts(t, c, "<Control>F9", "AudioMute")
	withFocusedClient(t, c, func(client *testclient.ToplevelClient) error {
		if err := typeKeys(t, c, kb, client, [2]uint32{keyLeftCtrl, 1}, [2]uint32{keyF9, 1}, [2]uint32{keyLeftCtrl, 0}, [2]uint32{keyF9, 0}); err != nil {
			return err
		}
		wantFired(t, c, fired, "Ctrl+F9", firedShortcut{1, true}, firedShortcut{1, false})
		if events := client.InputEvents(); events.Presses != 1 || events.Releases != 1 || events.LastKey != keyLeftCtrl {
			return fmt.Errorf("client keys %+v, want only Ctrl's press and release", events)
		}
		// GNOME drops the XF86 prefix.
		if err := typeKeys(t, c, kb, client, [2]uint32{keyMute, 1}, [2]uint32{keyMute, 0}); err != nil {
			return err
		}
		wantFired(t, c, fired, "AudioMute", firedShortcut{2, true}, firedShortcut{2, false})
		if err := typeKeys(t, c, kb, client, [2]uint32{keyF9, 1}, [2]uint32{keyF9, 0}); err != nil {
			return err
		}
		wantFired(t, c, fired, "F9 without Ctrl")
		if events := client.InputEvents(); events.LastKey != keyF9 {
			return fmt.Errorf("client keys %+v, want F9 without Ctrl to arrive", events)
		}
		return nil
	})
}

// TestOwnBindWinsOverGlobalShortcut: an app cannot take a key the owner's
// config uses.
func TestOwnBindWinsOverGlobalShortcut(t *testing.T) {
	c := newNestedWith(t, Options{Binds: []bind.Binding{keyBind(t, "Ctrl+A", bind.ActionSpawn, "bound")}})
	kb := attachFakeKeyboard(t, c)
	var spawned int
	c.SetSpawnHandlers(func([]string) error { spawned++; return nil }, nil)
	fired := recordShortcuts(t, c, "<Control>a")
	withFocusedClient(t, c, func(client *testclient.ToplevelClient) error {
		if err := typeKeys(t, c, kb, client, [2]uint32{keyLeftCtrl, 1}, [2]uint32{keyA, 1}, [2]uint32{keyA, 0}, [2]uint32{keyLeftCtrl, 0}); err != nil {
			return err
		}
		wantFired(t, c, fired, "Ctrl+A with its own bind")
		onCompositor(t, c, func() {
			if spawned != 1 {
				t.Errorf("the bind ran %d times, want 1", spawned)
			}
		})
		return nil
	})
}

// TestGlobalShortcutStaysQuietWhileLocked: a single-letter shortcut still
// types on the lock screen, and one held while the session locks is released,
// so a push-to-talk microphone does not stay open.
func TestGlobalShortcutStaysQuietWhileLocked(t *testing.T) {
	c := newNested(t)
	kb := attachFakeKeyboard(t, c)
	fired := recordShortcuts(t, c, "b")
	withFocusedClient(t, c, func(client *testclient.ToplevelClient) error {
		onCompositor(t, c, func() { kb.key(keyB, true); c.setSessionLocked(true) })
		wantFired(t, c, fired, "locking while held", firedShortcut{1, true}, firedShortcut{1, false})
		if err := typeKeys(t, c, kb, client, [2]uint32{keyB, 0}); err != nil {
			return err
		}
		if events := client.InputEvents(); events.Presses != 0 || events.Releases != 0 {
			return fmt.Errorf("client keys %+v, want the held key kept from it", events)
		}
		if err := typeKeys(t, c, kb, client, [2]uint32{keyB, 1}, [2]uint32{keyB, 0}); err != nil {
			return err
		}
		wantFired(t, c, fired, "while locked")
		if events := client.InputEvents(); events.Presses != 1 || events.Releases != 1 {
			return fmt.Errorf("client keys %+v, want the letter to reach the focus while locked", events)
		}
		onCompositor(t, c, func() { c.setSessionLocked(false) })
		return nil
	})
}

// TestGlobalShortcutReleasedWithItsKeyboardOrGrab: unplugging the keyboard
// releases a held shortcut; giving up the grab ends it without a word, and the
// key's release still does not reach the window.
func TestGlobalShortcutReleasedWithItsKeyboardOrGrab(t *testing.T) {
	c := newNested(t)
	kb := attachFakeKeyboard(t, c)
	second := c.addFakeKeyboard()
	fired := recordShortcuts(t, c, "F9")
	withFocusedClient(t, c, func(client *testclient.ToplevelClient) error {
		onCompositor(t, c, func() { second.key(keyF9, true); second.remove() })
		wantFired(t, c, fired, "unplugging while held", firedShortcut{1, true}, firedShortcut{1, false})
		onCompositor(t, c, func() { kb.key(keyF9, true); c.SetGlobalShortcuts(nil) })
		if err := typeKeys(t, c, kb, client, [2]uint32{keyF9, 0}); err != nil {
			return err
		}
		wantFired(t, c, fired, "ungrabbed while held", firedShortcut{1, true})
		if events := client.InputEvents(); events.Presses != 0 || events.Releases != 0 {
			return fmt.Errorf("client keys %+v, want none", events)
		}
		return nil
	})
}

// TestGlobalShortcutReleasedWhenTheSessionLeaves: switching to another TTY
// swallows the key's release, so the shortcut ends there.
func TestGlobalShortcutReleasedWhenTheSessionLeaves(t *testing.T) {
	c := newNested(t)
	kb := attachFakeKeyboard(t, c)
	fired := recordShortcuts(t, c, "F9")
	kb.key(keyF9, true)
	c.releaseGlobalShortcuts()
	c.releaseGlobalShortcuts()
	kb.key(keyF9, false)
	if want := []firedShortcut{{1, true}, {1, false}}; !reflect.DeepEqual(*fired, want) {
		t.Fatalf("fired %v, want %v", *fired, want)
	}
}
