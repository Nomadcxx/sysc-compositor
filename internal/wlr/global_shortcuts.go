package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <wlr/types/wlr_keyboard.h>
*/
import "C"

import "github.com/Nomadcxx/sysc-compositor/internal/bind"

// globalShortcuts are the keys apps got through the desktop portal.
type globalShortcuts struct {
	grabs []bind.GlobalShortcut
	fire  func(id uint32, pressed bool, timeMsec uint32)
	held  map[heldShortcut]uint32 // the id each held key fired
}

type heldShortcut struct {
	keyboard *C.struct_wlr_keyboard
	keycode  uint32
}

// SetGlobalShortcutHandler sets what hears a shortcut's press and release.
// Call it on the compositor thread.
func (c *Compositor) SetGlobalShortcutHandler(fire func(id uint32, pressed bool, timeMsec uint32)) {
	c.globalShortcuts.fire = fire
}

// SetGlobalShortcuts replaces the grabbed keys. A held key whose shortcut is
// gone ends quietly: its app no longer listens. Call it on the compositor
// thread.
func (c *Compositor) SetGlobalShortcuts(grabs []bind.GlobalShortcut) {
	c.globalShortcuts.grabs = grabs
	kept := make(map[uint32]bool, len(grabs))
	for _, grab := range grabs {
		kept[grab.ID] = true
	}
	for key, id := range c.globalShortcuts.held {
		if !kept[id] {
			delete(c.globalShortcuts.held, key)
		}
	}
}

// beginGlobalShortcut fires the shortcut a pressed key belongs to, once every
// bind of the owner's has passed on it. While locked it takes nothing: a
// single-letter shortcut must still type into the lock screen.
func (c *Compositor) beginGlobalShortcut(keyboard *C.struct_wlr_keyboard, keycode, timeMsec uint32) bool {
	s := &c.globalShortcuts
	if len(s.grabs) == 0 || s.fire == nil || c.sessionLocked || c.shortcutsInhibited() {
		return false
	}
	modifiers := c.activeBindModifiers()
	for _, grab := range s.grabs {
		if grab.Chord.Modifiers != modifiers || !c.keysymIs(keycode, grab.Chord.Key) {
			continue
		}
		if s.held == nil {
			s.held = map[heldShortcut]uint32{}
		}
		s.held[heldShortcut{keyboard, keycode}] = grab.ID
		s.fire(grab.ID, true, timeMsec)
		return true
	}
	return false
}

func (c *Compositor) endGlobalShortcut(keyboard *C.struct_wlr_keyboard, keycode, timeMsec uint32) {
	s := &c.globalShortcuts
	key := heldShortcut{keyboard, keycode}
	id, held := s.held[key]
	if !held {
		return
	}
	delete(s.held, key)
	if s.fire != nil {
		s.fire(id, false, timeMsec)
	}
}

// releaseGlobalShortcuts ends every held shortcut where the key's own release
// may never come, so no app is left with, say, an open microphone.
func (c *Compositor) releaseGlobalShortcuts() {
	for key := range c.globalShortcuts.held {
		c.endGlobalShortcut(key.keyboard, key.keycode, uint32(nowMsec()))
	}
}
