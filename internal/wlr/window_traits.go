package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <wlr/types/wlr_content_type_v1.h>
#include <wlr/types/wlr_xdg_dialog_v1.h>
#include <wlr/types/wlr_xdg_shell.h>
#include <wlr/types/wlr_xdg_toplevel_tag_v1.h>
*/
import "C"

import (
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// createWindowTraits offers content-type, xdg-dialog and xdg-toplevel-tag,
// whose hints the window rules match on. xdg-system-bell stays out: a client
// that finds it, such as kitty, leaves its bell sound to the compositor.
func (c *Compositor) createWindowTraits() bool {
	if c.contentTypes = C.wlr_content_type_manager_v1_create(c.display, 1); c.contentTypes == nil {
		return false
	}
	dialogs := C.wlr_xdg_wm_dialog_v1_create(c.display, 1)
	tags := C.wlr_xdg_toplevel_tag_manager_v1_create(c.display, 1)
	if dialogs == nil || tags == nil {
		return false
	}
	c.keep(AddListener(unsafe.Pointer(&dialogs.events.new_dialog), c.handleNewDialog))
	c.keep(AddListener(unsafe.Pointer(&tags.events.set_tag), func(data unsafe.Pointer) {
		event := (*C.struct_wlr_xdg_toplevel_tag_manager_v1_set_tag_event)(data)
		if view := c.views[unsafe.Pointer(event.toplevel)]; view != nil {
			traits := view.traits
			traits.Tag = cString(event.tag)
			c.setWindowTraits(view, traits)
		}
	}))
	return true
}

func (c *Compositor) handleNewDialog(data unsafe.Pointer) {
	dialog := (*C.struct_wlr_xdg_dialog_v1)(data)
	view := c.views[unsafe.Pointer(dialog.xdg_toplevel)]
	if view == nil {
		return
	}
	setModal := func(modal bool) {
		traits := view.traits
		traits.Modal = modal
		c.setWindowTraits(view, traits)
	}
	changed := AddListener(unsafe.Pointer(&dialog.events.set_modal), func(unsafe.Pointer) {
		setModal(bool(dialog.modal))
	})
	var destroyed *Listener
	destroyed = AddListener(unsafe.Pointer(&dialog.events.destroy), func(unsafe.Pointer) {
		c.drop(changed)
		c.drop(destroyed)
		// Destroying the object takes the hint back.
		setModal(false)
	})
	c.keep(changed)
	c.keep(destroyed)
}

// syncContentType reads the content type that came with the last commit.
func (c *Compositor) syncContentType(view *toplevelView) {
	traits := view.traits
	switch C.wlr_surface_get_content_type_v1(c.contentTypes, view.toplevel.base.surface) {
	case C.WP_CONTENT_TYPE_V1_TYPE_PHOTO:
		traits.ContentType = "photo"
	case C.WP_CONTENT_TYPE_V1_TYPE_VIDEO:
		traits.ContentType = "video"
	case C.WP_CONTENT_TYPE_V1_TYPE_GAME:
		traits.ContentType = "game"
	default:
		traits.ContentType = ""
	}
	c.setWindowTraits(view, traits)
}

// setWindowTraits stores what a client said, and resolves the rules again for
// a window on screen; one that is not is resolved when it opens.
func (c *Compositor) setWindowTraits(view *toplevelView, traits config.WindowTraits) {
	if view.traits == traits {
		return
	}
	view.traits = traits
	if view.mapped {
		c.reapplyWindowRules()
	}
}

// unmappedRuleState is the state the rules of a window that is not on screen
// are matched against: Niri's, with what the client said about the window.
func (c *Compositor) unmappedRuleState(traits config.WindowTraits) config.WindowState {
	state := config.UnmappedWindowState(c.atStartup)
	state.WindowTraits = traits
	return state
}
