package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server xkbcommon
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <stdlib.h>
#include <wlr/interfaces/wlr_keyboard.h>
#include <wlr/types/wlr_keyboard.h>
#include <xkbcommon/xkbcommon.h>

static const struct wlr_keyboard_impl sysc_fake_keyboard_impl = {
	.name = "sysc-fake-keyboard",
};

// A keyboard as a backend would announce one: no keymap, so the compositor
// has to give it one.
static struct wlr_keyboard *sysc_fake_keyboard_create(void) {
	struct wlr_keyboard *kb = calloc(1, sizeof(*kb));
	if (kb != NULL) {
		wlr_keyboard_init(kb, &sysc_fake_keyboard_impl, "sysc-fake-keyboard");
	}
	return kb;
}

static void sysc_fake_keyboard_destroy(struct wlr_keyboard *kb) {
	wlr_keyboard_finish(kb);
	free(kb);
}

static void sysc_fake_key(struct wlr_keyboard *kb, uint32_t time, uint32_t keycode, bool pressed) {
	struct wlr_keyboard_key_event event = {
		.time_msec = time,
		.keycode = keycode,
		.update_state = true,
		.state = pressed ? WL_KEYBOARD_KEY_STATE_PRESSED : WL_KEYBOARD_KEY_STATE_RELEASED,
	};
	wlr_keyboard_notify_key(kb, &event);
}

static bool sysc_fake_numlock(struct wlr_keyboard *kb) {
	return xkb_state_mod_name_is_active(kb->xkb_state, XKB_MOD_NAME_NUM, XKB_STATE_MODS_LOCKED) > 0;
}

static void sysc_fake_keyboard_layout(struct wlr_keyboard *kb, uint32_t index) {
	wlr_keyboard_notify_modifiers(kb, kb->modifiers.depressed, kb->modifiers.latched,
		kb->modifiers.locked, index);
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// fakeKeyboard is an in-process keyboard attached to the user seat the way a
// backend keyboard is, for tests: hardware keyboards cannot be pressed from a
// test, and the nested backend's one keyboard is the host's.
type fakeKeyboard struct{ kb *C.struct_wlr_keyboard }

func (c *Compositor) addFakeKeyboard() *fakeKeyboard {
	kb := C.sysc_fake_keyboard_create()
	if kb == nil {
		return nil
	}
	c.handleNewInput(unsafe.Pointer(&kb.base))
	return &fakeKeyboard{kb: kb}
}

// newDetachedFakeKeyboard is a fake keyboard with k's keymap that belongs to
// no compositor, for tests of what its keys match on real xkb state.
func newDetachedFakeKeyboard(k Keyboard) (*fakeKeyboard, error) {
	keymap, err := compileKeymap(k)
	if err != nil {
		return nil, err
	}
	defer C.xkb_keymap_unref(keymap)
	kb := C.sysc_fake_keyboard_create()
	if kb == nil {
		return nil, errors.New("fake keyboard: out of memory")
	}
	if !C.wlr_keyboard_set_keymap(kb, keymap) {
		C.sysc_fake_keyboard_destroy(kb)
		return nil, errors.New("fake keyboard: the keymap could not be set")
	}
	return &fakeKeyboard{kb: kb}, nil
}

// newDetachedKeyboardGroup is the user seat's keyboard group with no seat or
// compositor behind it, for tests of the state its keyboards share.
func newDetachedKeyboardGroup(k Keyboard, numlock bool) (*Compositor, error) {
	keymap, err := compileKeymap(k)
	if err != nil {
		return nil, err
	}
	defer C.xkb_keymap_unref(keymap)
	c := &Compositor{keyboardDevices: map[unsafe.Pointer]bool{}}
	if err := c.createKeyboardGroup(keymap, k, numlock); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Compositor) joinFakeKeyboard() *fakeKeyboard {
	kb := C.sysc_fake_keyboard_create()
	if kb == nil || !c.addKeyboard(kb) {
		return nil
	}
	c.keyboardDevices[unsafe.Pointer(&kb.base)] = true
	return &fakeKeyboard{kb: kb}
}

func (c *Compositor) groupState() (numlock bool, layout int) {
	return bool(C.sysc_fake_numlock(c.keyboard)), int(c.keyboard.modifiers.group)
}

func (f *fakeKeyboard) switchLayout(index uint32) {
	C.sysc_fake_keyboard_layout(f.kb, C.uint32_t(index))
}

func (f *fakeKeyboard) key(keycode uint32, pressed bool) {
	C.sysc_fake_key(f.kb, nowMsec(), C.uint32_t(keycode), C.bool(pressed))
}

func (f *fakeKeyboard) remove() {
	if f.kb != nil {
		C.sysc_fake_keyboard_destroy(f.kb)
		f.kb = nil
	}
}
