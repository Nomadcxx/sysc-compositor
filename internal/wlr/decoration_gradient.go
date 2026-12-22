package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <wlr/types/wlr_output.h>
#include <wlr/types/wlr_scene.h>
*/
import "C"

import (
	"image"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/ui"
)

// decorationDrawing is a ring, border, tab or window background to draw, in
// layout coordinates. Its gradient, if any, is drawn in place of the color.
type decorationDrawing struct {
	x, y, width, height int
	border              int
	hole                bool
	outer, inner        config.CornerRadius
	color               config.Color
	gradient            *config.Gradient
	// area is what the gradient spans when it is relative to the window.
	area   image.Rectangle
	output string
}

// gradientNode is a scene tree of the images that draw a gradient.
type gradientNode struct {
	frame ui.GradientFrame
	parts []unsafe.Pointer
}

// drawDecoration draws d at *node. SceneFX draws a solid rect; its scene has no
// gradient, so one is a tree of images instead. It reports whether it replaced
// the node to change between them, which loses the node's place in the stack.
func (c *Compositor) drawDecoration(node *unsafe.Pointer, parent unsafe.Pointer, d decorationDrawing) bool {
	drawn := c.gradientNodes[*node]
	replaced := (drawn != nil) != (d.gradient != nil)
	if replaced {
		var next unsafe.Pointer
		if d.gradient == nil {
			next = sceneFXCreateRect(parent, 1, 1, [4]float32{})
			sceneFXRectIgnoreInput(next)
		} else if tree := C.wlr_scene_tree_create((*C.struct_wlr_scene_tree)(parent)); tree != nil {
			next = unsafe.Pointer(&tree.node)
			drawn = &gradientNode{}
			if c.gradientNodes == nil {
				c.gradientNodes = make(map[unsafe.Pointer]*gradientNode)
			}
		}
		if next == nil {
			return false
		}
		c.destroyDecoration(*node)
		*node = next
		if d.gradient != nil {
			c.gradientNodes[next] = drawn
		}
	}
	if d.gradient != nil {
		c.drawGradient(*node, drawn, d)
		return replaced
	}
	rgba := premultipliedColor(d.color)
	if d.hole {
		sceneFXRectUpdateRing(*node, d.x, d.y, d.width, d.height, d.border, sceneFXRadii(d.outer), sceneFXRadii(d.inner), rgba)
	} else {
		sceneFXRectUpdateFill(*node, d.x, d.y, d.width, d.height, sceneFXRadii(d.outer), rgba)
	}
	return replaced
}

// drawGradient redraws the images only when more than the position changed.
func (c *Compositor) drawGradient(node unsafe.Pointer, drawn *gradientNode, d decorationDrawing) {
	area := d.area
	if d.gradient.RelativeTo == "workspace-view" {
		if output, ok := c.outputLayoutBounds(d.output); ok {
			area = image.Rect(output.X, output.Y, output.X+output.Width, output.Y+output.Height)
		}
	}
	frame := ui.GradientFrame{Size: image.Pt(d.width, d.height), Area: area.Sub(image.Pt(d.x, d.y)),
		Gradient: *d.gradient, Border: d.border, Hole: d.hole, Outer: d.outer, Inner: d.inner, Scale: 1}
	for pointer := range c.sceneOutputs {
		if output := (*C.struct_wlr_output)(pointer); C.GoString(output.name) == d.output {
			frame.Scale = float64(output.scale)
		}
	}
	sceneFXNodeSetPosition(node, d.x, d.y)
	if frame == drawn.frame {
		return
	}
	drawn.frame = frame
	for _, part := range drawn.parts {
		sceneFXNodeDestroy(part)
	}
	drawn.parts = drawn.parts[:0]
	for _, part := range frame.Parts() {
		// The node is the first field of its tree.
		if image := sceneImage((*C.struct_wlr_scene_tree)(node), part.Image); image != nil {
			sceneImageIgnoreInput(image)
			sceneImagePlace(image, part.Box, 1)
			drawn.parts = append(drawn.parts, unsafe.Pointer(image))
		}
	}
}

func (c *Compositor) destroyDecoration(node unsafe.Pointer) {
	delete(c.gradientNodes, node)
	sceneFXNodeDestroy(node)
}
