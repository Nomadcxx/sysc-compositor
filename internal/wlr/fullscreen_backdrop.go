package wlr

import (
	"image"
	"unsafe"
)

// syncFullscreenBackdrop puts black behind a fullscreen window and centres one
// smaller than the output, as Niri does. xdg-shell wants nothing else to show
// through, and a renderer that sees black under the window can skip the
// wallpaper and give the window's own buffer to the screen. As in Niri this
// waits for the window to acknowledge fullscreen, so it does not jump to the
// centre on its way there.
func (c *Compositor) syncFullscreenBackdrop(view *toplevelView) {
	var inset image.Point
	size := view.tile
	covers := view.fullscreen && bool(view.toplevel.current.fullscreen) && size.X > 0 && size.Y > 0
	if covers {
		geometry := view.geometry()
		inset = image.Pt(max(0, size.X-geometry.w)/2, max(0, size.Y-geometry.h)/2)
	}
	if inset != view.fullscreenInset {
		x, y := view.layoutPosition()
		view.fullscreenInset = inset
		c.setViewScenePosition(view, x, y)
	}
	if !covers {
		sceneFXSetNodeEnabled(view.fullscreenBackdrop, false)
		return
	}
	if view.fullscreenBackdrop == nil {
		// The window's tree owns it, so it moves, hides and dies with the window.
		view.fullscreenBackdrop = sceneFXCreateRect(unsafe.Pointer(view.tree), size.X, size.Y, [4]float32{0, 0, 0, 1})
		if view.fullscreenBackdrop == nil {
			return
		}
		sceneFXNodeLowerToBottom(view.fullscreenBackdrop)
	}
	sceneFXRectUpdateFill(view.fullscreenBackdrop, -inset.X, -inset.Y, size.X, size.Y, [4]uint16{}, [4]float32{0, 0, 0, 1})
	sceneFXSetNodeEnabled(view.fullscreenBackdrop, true)
}
