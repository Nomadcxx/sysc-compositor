package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server scenefx-0.5
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <wlr/types/wlr_buffer.h>
#include <wlr/types/wlr_output_layout.h>
#include <scenefx/types/wlr_scene.h>

// SceneFX forks struct wlr_scene, so these take void pointers.
static void *sysc_shot_tree_create(void *parent, void *below) {
	struct wlr_scene_tree *tree = wlr_scene_tree_create(parent);
	if (tree != NULL && below != NULL) {
		wlr_scene_node_place_below(&tree->node, below);
	}
	return tree;
}

static bool sysc_shot_frame(void *tree, struct wlr_buffer *buffer, int x, int y, int w, int h, uint32_t transform) {
	struct wlr_scene_buffer *node = wlr_scene_buffer_create(tree, buffer);
	if (node == NULL) {
		return false;
	}
	wlr_scene_buffer_set_dest_size(node, w, h);
	wlr_scene_buffer_set_transform(node,transform);
	wlr_scene_node_set_position(&node->node, x, y);
	return true;
}

static void sysc_shot_tree_destroy(void *tree) {
	wlr_scene_node_destroy(&((struct wlr_scene_tree *)tree)->node);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/ui"
)

// The interactive screenshot UI (Niri's screenshot_ui.rs): every output's
// current frame is frozen and dimmed outside a selection that the pointer
// drags out, under a help panel with a capture button. Space or Return, or
// a click on the button, captures the selection from the frozen frame and
// saves it; Ctrl+C copies it to the clipboard only; P shows or hides the
// pointer, frozen where it was; Escape cancels. While open it takes all user
// input. The selection is kept for the next opening, as in Niri.

type screenshotUI struct {
	openProgress     float64
	tree             unsafe.Pointer
	overlay          unsafe.Pointer // dim and border rects, rebuilt as the selection moves
	hints            unsafe.Pointer // the help panels, kept above the overlay
	frames           map[unsafe.Pointer]*frozenFrame
	selection        image.Rectangle // logical envelope in layout coordinates
	preciseSelection shotSelection
	preciseOutput    unsafe.Pointer
	output           unsafe.Pointer // the output the selection is on
	anchor           image.Point    // upright physical pixel
	dragging         bool
	onButton         bool // the press began on a capture button
	showPointer      bool
	path             string
}

// evdevButtonLeft is BTN_LEFT.
const evdevButtonLeft = 0x110

type frozenFrame struct {
	buffer    *C.struct_wlr_buffer
	pixelSize image.Point
	box       image.Rectangle // the output's layout box
	scale     float64
	transform uint32
	// The pointer as it was, on the output it was over: its image and
	// where that lands in the frame's pixels.
	pointer     *image.RGBA
	pointerAt   image.Point
	pointerNode *C.struct_wlr_scene_buffer
	// The help panel per pointer state, and where it sits in the frame's
	// pixels.
	hint     [2]*C.struct_wlr_scene_buffer // indexed by showPointer: [0] says show it, [1] hide it
	hintSize image.Point
	hintAt   image.Point
}

// ScreenshotUIOpen reports whether the screenshot UI is up.
func (c *Compositor) ScreenshotUIOpen() bool { return c.shotUI != nil }

// Screenshot opens the interactive screenshot UI, with the pointer shown in
// it when showPointer is set. path, when set, is where the confirmed
// screenshot is written, as given.
func (c *Compositor) Screenshot(showPointer bool, path string) error {
	if c.shotUI != nil {
		return nil
	}
	if c.sessionLocked {
		return errors.New("wlr: no screenshot UI while the session is locked")
	}
	tree := C.sysc_shot_tree_create(unsafe.Pointer(&c.scene.tree), unsafe.Pointer(&c.lockTree.node))
	if tree == nil {
		return errors.New("wlr: creating the screenshot UI failed")
	}
	ui := &screenshotUI{openProgress: 1, tree: tree, frames: map[unsafe.Pointer]*frozenFrame{}, path: path, showPointer: showPointer}
	for pointer := range c.sceneOutputs {
		if !c.outputIsEnabled(pointer) {
			continue
		}
		buffer, err := c.renderOutput(pointer)
		if err != nil {
			fmt.Fprintf(os.Stderr, "sysc-compositor: screenshot UI: %v\n", err)
			continue
		}
		box := c.outputLayoutBox(pointer)
		transform := uint32((*C.struct_wlr_output)(pointer).transform)
		if !bool(C.sysc_shot_frame(tree, buffer, C.int(box.Min.X), C.int(box.Min.Y), C.int(box.Dx()), C.int(box.Dy()), C.uint32_t(transform))) {
			C.wlr_buffer_unlock(buffer)
			continue
		}
		ui.frames[pointer] = &frozenFrame{buffer: buffer, box: box, scale: float64((*C.struct_wlr_output)(pointer).scale), transform: transform, pixelSize: image.Pt(int(buffer.width), int(buffer.height))}
	}
	if len(ui.frames) == 0 {
		C.sysc_shot_tree_destroy(tree)
		return errors.New("wlr: no output to screenshot")
	}
	c.endTouchPoints(nowMsec())
	c.shotUI = ui
	defer c.refreshA11y()
	c.freezePointer(ui)
	ui.hints = C.sysc_shot_tree_create(tree, nil)
	for pointer, frame := range ui.frames {
		c.placeShotHint(pointer, frame, ui.hints)
	}
	c.cancelTiledWindowMove()
	c.clearPointerGrab()
	ui.selection, ui.output = c.initialShotSelection()
	if saved := c.lastShotPrecise; saved != nil {
		frame := ui.frames[ui.output]
		if saved.logical == ui.selection && saved.frameBox == frame.box && saved.scale == frame.scale && saved.transform == frame.transform {
			ui.setSelectionPixels(saved.pixels)
		}
	}
	c.drawShotSelection()
	c.closeSwitcher(false)
	c.animateScreenshotOpen(ui)
	return nil
}

// initialShotSelection is the last selection when it still fits an output,
// else the middle half of the output under the pointer.
func (c *Compositor) initialShotSelection() (image.Rectangle, unsafe.Pointer) {
	ui := c.shotUI
	for pointer, frame := range ui.frames {
		if !c.lastShotSelection.Empty() && c.lastShotSelection.In(frame.box) {
			return c.lastShotSelection, pointer
		}
	}
	cursor := image.Pt(int(c.cursor.x), int(c.cursor.y))
	var output unsafe.Pointer
	for pointer, frame := range ui.frames {
		if output == nil || cursor.In(frame.box) {
			output = pointer
		}
	}
	box := ui.frames[output].box
	return image.Rect(box.Min.X+box.Dx()/4, box.Min.Y+box.Dy()/4,
		box.Max.X-box.Dx()/4, box.Max.Y-box.Dy()/4), output
}

// freezePointer keeps the pointer as it is on the output it is over, drawn
// over that frame when shown.
func (c *Compositor) freezePointer(ui *screenshotUI) {
	cursor := image.Pt(int(c.cursor.x), int(c.cursor.y))
	for _, frame := range ui.frames {
		if !cursor.In(frame.box) {
			continue
		}
		img, hotspot, ok := c.pointerImage(frame.scale)
		if !ok {
			return
		}
		frame.pointer, frame.pointerAt = img, c.pointerOrigin(frame.box, frame.scale, hotspot)
		frame.pointerNode = sceneImage((*C.struct_wlr_scene_tree)(ui.tree), img)
		if frame.pointerNode != nil {
			sceneImagePlace(frame.pointerNode, frame.logical(image.Rectangle{Min: frame.pointerAt, Max: frame.pointerAt.Add(img.Rect.Size())}), 1)
			sceneImageIgnoreInput(frame.pointerNode)
			sceneFXSetNodeEnabled(unsafe.Pointer(&frame.pointerNode.node), ui.showPointer)
		}
		return
	}
}

// placeShotHint draws the two help panels for one output, bottom centre.
func (c *Compositor) placeShotHint(pointer unsafe.Pointer, frame *frozenFrame, tree unsafe.Pointer) {
	w, h := outputPixelSize(pointer)
	if frame.transform&1 != 0 {
		w, h = h, w
	}
	for i, shown := range []bool{false, true} {
		img, err := ui.ScreenshotHint(shown, frame.scale)
		if err != nil {
			fmt.Fprintf(os.Stderr, "sysc-compositor: screenshot UI: %v\n", err)
			return
		}
		node := sceneImage((*C.struct_wlr_scene_tree)(tree), img)
		if node == nil {
			return
		}
		frame.hint[i], frame.hintSize = node, img.Rect.Size()
		frame.hintAt = ui.ScreenshotHintOrigin(image.Pt(w, h), frame.hintSize, frame.scale)
	}
	c.syncShotHint(frame)
}

// syncShotHint shows the panel for the pointer state, faded while a
// selection is being dragged.
func (c *Compositor) syncShotHint(frame *frozenFrame) {
	shot := c.shotUI
	if shot == nil {
		return
	}
	opacity := ui.ScreenshotHintOpacity
	if shot.dragging {
		opacity = ui.ScreenshotHintDragOpacity
	}
	opacity *= shot.openProgress
	for i, node := range frame.hint {
		if node == nil {
			continue
		}
		sceneImagePlace(node, frame.logical(image.Rectangle{Min: frame.hintAt, Max: frame.hintAt.Add(frame.hintSize)}), opacity)
		sceneFXSetNodeEnabled(unsafe.Pointer(&node.node), (i == 1) == shot.showPointer)
	}
}

// logical is a box in the frame's pixels as a box in layout coordinates.
func (f *frozenFrame) logical(r image.Rectangle) image.Rectangle {
	at := func(p image.Point) image.Point {
		return f.box.Min.Add(image.Pt(int(math.Round(float64(p.X)/f.scale)), int(math.Round(float64(p.Y)/f.scale))))
	}
	return image.Rectangle{Min: at(r.Min), Max: at(r.Max)}
}

// physical is a layout point as a point in the frame's pixels.
func (f *frozenFrame) physical(p image.Point) image.Point {
	p = p.Sub(f.box.Min)
	return image.Pt(int(math.Round(float64(p.X)*f.scale)), int(math.Round(float64(p.Y)*f.scale)))
}

// onShotButton reports whether a layout point is on a frame's capture button.
func (f *frozenFrame) onShotButton(p image.Point) bool {
	if f.hint[0] == nil {
		return false
	}
	return ui.ScreenshotHintButton(f.hintSize, f.physical(p).Sub(f.hintAt), f.scale)
}

// drawShotSelection dims every frozen frame outside the selection and draws
// a border around it.
func (c *Compositor) drawShotSelection() {
	defer c.damageCaptureSources()
	ui := c.shotUI
	if ui.overlay != nil {
		C.sysc_shot_tree_destroy(ui.overlay)
	}
	ui.overlay = C.sysc_shot_tree_create(ui.tree, nil)
	if ui.overlay == nil {
		return
	}
	dim := color.RGBA{A: 128}
	sel := ui.selectionPixels()
	for output, frame := range ui.frames {
		b := frame.pixelBounds()
		rect := func(r image.Rectangle, shade color.RGBA) {
			alpha := ui.openProgress
			shade = color.RGBA{uint8(math.Round(float64(shade.R) * alpha)), uint8(math.Round(float64(shade.G) * alpha)), uint8(math.Round(float64(shade.B) * alpha)), uint8(math.Round(float64(shade.A) * alpha))}
			drawShotPhysicalRect(ui.overlay, frame, r, shade)
		}
		if output != ui.output || sel.Empty() {
			rect(b, dim)
			continue
		}
		in := sel.Intersect(b)
		rect(image.Rect(b.Min.X, b.Min.Y, b.Max.X, in.Min.Y), dim)
		rect(image.Rect(b.Min.X, in.Max.Y, b.Max.X, b.Max.Y), dim)
		rect(image.Rect(b.Min.X, in.Min.Y, in.Min.X, in.Max.Y), dim)
		rect(image.Rect(in.Max.X, in.Min.Y, b.Max.X, in.Max.Y), dim)
		white := color.RGBA{255, 255, 255, 255}
		border := max(1, int(math.Round(2*frame.scale)))
		rect(image.Rect(sel.Min.X-border, sel.Min.Y-border, sel.Max.X+border, sel.Min.Y), white)
		rect(image.Rect(sel.Min.X-border, sel.Max.Y, sel.Max.X+border, sel.Max.Y+border), white)
		rect(image.Rect(sel.Min.X-border, sel.Min.Y, sel.Min.X, sel.Max.Y), white)
		rect(image.Rect(sel.Max.X, sel.Min.Y, sel.Max.X+border, sel.Max.Y), white)
	}
	if ui.hints != nil {
		C.wlr_scene_node_raise_to_top(&(*C.struct_wlr_scene_tree)(ui.hints).node)
	}
}

// outputLayoutBox is an output's box in layout coordinates.
func (c *Compositor) outputLayoutBox(pointer unsafe.Pointer) image.Rectangle {
	var box C.struct_wlr_box
	C.wlr_output_layout_get_box(c.layout, (*C.struct_wlr_output)(pointer), &box)
	return image.Rect(int(box.x), int(box.y), int(box.x+box.width), int(box.y+box.height))
}

// closeScreenshotUI drops the frozen frames and keeps the selection.
func (c *Compositor) closeScreenshotUI() {
	ui := c.shotUI
	if ui == nil {
		return
	}
	c.shotUI = nil
	c.cancelAnimation(screenshotOpenKey)
	defer c.refreshA11y()
	defer c.damageCaptureSources()
	c.lastShotSelection = ui.selection
	precise := ui.preciseSelection
	precise.pixels = ui.selectionPixels()
	if frame := ui.frames[ui.output]; frame != nil {
		precise.logical, precise.frameBox, precise.scale, precise.transform = ui.selection, frame.box, frame.scale, frame.transform
		c.lastShotPrecise = &precise
	}
	for _, frame := range ui.frames {
		C.wlr_buffer_unlock(frame.buffer)
	}
	C.sysc_shot_tree_destroy(ui.tree)
	c.refocusPointer(nowMsec())
}

// confirmScreenshot captures the selection from its frozen frame and saves it
// as the other screenshots are saved.
func (c *Compositor) confirmScreenshot(writeToDisk bool) {
	ui := c.shotUI
	frame := ui.frames[ui.output]
	box := ui.selectionPixels()
	size := frame.pixelSize
	if box.Empty() {
		c.closeScreenshotUI()
		return
	}
	a, b := outputPointToBuffer(box.Min, size, frame.transform), outputPointToBuffer(box.Max.Sub(image.Pt(1, 1)), size, frame.transform)
	raw := image.Rect(min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X)+1, max(a.Y, b.Y)+1)
	img, err := c.readBuffer(frame.buffer, raw)
	if err == nil {
		img = uprightCastFrame(img, frame.transform)
	}
	path := ui.path
	if err == nil && ui.showPointer && frame.pointer != nil {
		at := frame.pointerAt.Sub(box.Min)
		draw.Draw(img, frame.pointer.Rect.Add(at), frame.pointer, image.Point{}, draw.Over)
	}
	c.closeScreenshotUI()
	if err != nil {
		fmt.Fprintf(os.Stderr, "sysc-compositor: screenshot: %v\n", err)
		return
	}
	c.saveScreenshot(img, writeToDisk, path)
}

// shotUIKey takes a user key press while the UI is open; every key is the
// UI's. Keys are Niri's: Escape cancels; without Alt or Shift, Space or
// Return saves, Ctrl+C copies and P toggles the pointer; any other key runs
// its bind as runShotBinding allows. It returns the bind that ran.
func (c *Compositor) shotUIKey(keycode uint32) (bind.Binding, bool) {
	if c.keysymIs(keycode, "Escape") {
		c.closeScreenshotUI()
		return bind.Binding{}, false
	}
	mods := c.activeBindModifiers()
	if mods&bind.Modifiers(bind.ModifierAlt|bind.ModifierShift) == 0 {
		ctrl := mods&bind.Modifiers(bind.ModifierCtrl) != 0
		switch {
		case !ctrl && (c.keysymIs(keycode, "space") || c.keysymIs(keycode, "Return")):
			if !c.shotUI.selection.Empty() {
				c.confirmScreenshot(true)
			}
			return bind.Binding{}, false
		case ctrl && c.keysymIs(keycode, "c"):
			if !c.shotUI.selection.Empty() {
				c.confirmScreenshot(false)
			}
			return bind.Binding{}, false
		case !ctrl && c.keysymIs(keycode, "p"):
			c.toggleShotPointer()
			return bind.Binding{}, false
		}
	}
	return c.dispatchKeyBinding(keycode)
}

// shotMoveStep is Niri's DIRECTIONAL_MOVE_PX.
const shotMoveStep = 50

// runShotBinding is Niri's allowed_during_screenshot for the actions built
// here: quit, suspend and monitor power run as usual, and the column, window and
// monitor moves move the selection instead.
func (c *Compositor) runShotBinding(binding bind.Binding) {
	for _, action := range binding.Actions {
		switch action.Name {
		case bind.ActionQuit:
			c.Quit(action.SkipConfirmation)
		case bind.ActionPowerOffMonitors, bind.ActionPowerOnMonitors, bind.ActionSuspend, bind.ActionToggleTouchpad:
			c.executeBindAction(action)
		case bind.ActionSetWindowWidth, bind.ActionSetColumnWidth:
			c.setShotSize(action.Size, true)
		case bind.ActionSetWindowHeight:
			c.setShotSize(action.Size, false)
		case bind.ActionMoveColumnLeft, bind.ActionMoveColumnLeftOrToMonitorLeft:
			c.moveShotSelection(-shotMoveStep, 0)
		case bind.ActionMoveColumnRight, bind.ActionMoveColumnRightOrToMonitorRight:
			c.moveShotSelection(shotMoveStep, 0)
		case bind.ActionMoveWindowUp, bind.ActionMoveWindowUpOrToWorkspaceUp:
			c.moveShotSelection(0, -shotMoveStep)
		case bind.ActionMoveWindowDown, bind.ActionMoveWindowDownOrToWorkspaceDown:
			c.moveShotSelection(0, shotMoveStep)
		case bind.ActionMoveColumnToMonitor, bind.ActionMoveWindowToMonitor:
			c.moveShotSelectionToOutput(action.Output)
		case bind.ActionMoveColumnToMonitorLeft, bind.ActionMoveWindowToMonitorLeft:
			c.moveShotSelectionTowards("left")
		case bind.ActionMoveColumnToMonitorRight, bind.ActionMoveWindowToMonitorRight:
			c.moveShotSelectionTowards("right")
		case bind.ActionMoveColumnToMonitorUp, bind.ActionMoveWindowToMonitorUp:
			c.moveShotSelectionTowards("up")
		case bind.ActionMoveColumnToMonitorDown, bind.ActionMoveWindowToMonitorDown:
			c.moveShotSelectionTowards("down")
		case bind.ActionMoveColumnToMonitorPrevious, bind.ActionMoveWindowToMonitorPrevious:
			c.moveShotSelectionTowards("previous")
		case bind.ActionMoveColumnToMonitorNext, bind.ActionMoveWindowToMonitorNext:
			c.moveShotSelectionTowards("next")
		}
		if c.shotUI == nil {
			return
		}
	}
}

// moveShotSelection moves the selection by (dx, dy), no further than its
// output's edges.
func (c *Compositor) moveShotSelection(dx, dy int) {
	ui := c.shotUI
	frame := ui.frames[ui.output]
	box := frame.pixelBounds()
	sel := ui.selectionPixels()
	dx = int(math.Round(float64(dx) * frame.scale))
	dy = int(math.Round(float64(dy) * frame.scale))
	dx = max(box.Min.X-sel.Min.X, min(dx, box.Max.X-sel.Max.X))
	dy = max(box.Min.Y-sel.Min.Y, min(dy, box.Max.Y-sel.Max.Y))
	ui.setSelectionPixels(sel.Add(image.Pt(dx, dy)))
	c.drawShotSelection()
}

func (c *Compositor) moveShotSelectionTowards(direction string) {
	if c.model == nil {
		return
	}
	from := C.GoString((*C.struct_wlr_output)(c.shotUI.output).name)
	if name := c.model.OutputInDirection(from, direction); name != "" {
		c.moveShotSelectionToOutput(name)
	}
}

// moveShotSelectionToOutput is Niri's move_to_output: the selection keeps
// its place relative to the output and its logical size, clamped to fit.
func (c *Compositor) moveShotSelectionToOutput(name string) {
	ui := c.shotUI
	var target unsafe.Pointer
	for pointer := range ui.frames {
		if C.GoString((*C.struct_wlr_output)(pointer).name) == name {
			target = pointer
		}
	}
	if target == nil || target == ui.output {
		return
	}
	fromFrame, toFrame := ui.frames[ui.output], ui.frames[target]
	from, to := fromFrame.pixelBounds(), toFrame.pixelBounds()
	sel := ui.selectionPixels()
	factor := toFrame.scale / fromFrame.scale
	w := min(max(int(math.Round(float64(sel.Dx())*factor)), 1), to.Dx())
	h := min(max(int(math.Round(float64(sel.Dy())*factor)), 1), to.Dy())
	x := int(math.Round(float64(sel.Min.X) / float64(from.Dx()) * float64(to.Dx())))
	y := int(math.Round(float64(sel.Min.Y) / float64(from.Dy()) * float64(to.Dy())))
	x, y = max(0, min(x, to.Dx()-w)), max(0, min(y, to.Dy()-h))
	ui.output = target
	ui.setSelectionPixels(image.Rect(x, y, x+w, y+h))
	c.drawShotSelection()
}

// toggleShotPointer is Niri's ScreenshotTogglePointer.
func (c *Compositor) toggleShotPointer() {
	ui := c.shotUI
	ui.showPointer = !ui.showPointer
	for _, frame := range ui.frames {
		if frame.pointerNode != nil {
			sceneFXSetNodeEnabled(unsafe.Pointer(&frame.pointerNode.node), ui.showPointer)
		}
		c.syncShotHint(frame)
	}
}

// shotUIButton takes a user pointer button while the UI is open: a left press
// starts a new selection at the pointer and the release ends it.
func (c *Compositor) shotUIButton(button uint32, pressed bool) bool {
	ui := c.shotUI
	if ui == nil {
		return false
	}
	if button != evdevButtonLeft {
		return true
	}
	cursor := image.Pt(int(c.cursor.x), int(c.cursor.y))
	if !pressed {
		if ui.onButton {
			ui.onButton = false
			for _, frame := range ui.frames {
				if cursor.In(frame.box) && frame.onShotButton(cursor) {
					c.confirmScreenshot(true)
					return true
				}
			}
			return true
		}
		if !ui.dragging {
			return true
		}
		ui.dragging = false
		// Niri's default click selection is 32 physical pixels.
		if sel := ui.selectionPixels(); sel.Dx() <= 1 && sel.Dy() <= 1 {
			ui.setSelectionPixels(image.Rect(sel.Min.X-16, sel.Min.Y-16, sel.Min.X+16, sel.Min.Y+16))
		}
		c.drawShotSelection()
		for _, frame := range ui.frames {
			c.syncShotHint(frame)
		}
		return true
	}
	for pointer, frame := range ui.frames {
		if !cursor.In(frame.box) {
			continue
		}
		if frame.onShotButton(cursor) {
			ui.onButton = true
			return true
		}
		ui.output, ui.dragging = pointer, true
		ui.anchor = frame.physicalPointer(float64(c.cursor.x), float64(c.cursor.y))
		ui.setSelectionPixels(image.Rectangle{Min: ui.anchor, Max: ui.anchor.Add(image.Pt(1, 1))})
		c.drawShotSelection()
		for _, frame := range ui.frames {
			c.syncShotHint(frame)
		}
	}
	return true
}

// shotUIMotion grows a dragged selection to the pointer, within the output
// the drag started on.
func (c *Compositor) shotUIMotion() bool {
	ui := c.shotUI
	if ui == nil {
		return false
	}
	if ui.dragging {
		frame := ui.frames[ui.output]
		cursor := frame.physicalPointer(float64(c.cursor.x), float64(c.cursor.y))
		selection := image.Rectangle{Min: ui.anchor, Max: cursor}.Canon()
		selection.Max = selection.Max.Add(image.Pt(1, 1))
		ui.setSelectionPixels(selection)
		c.drawShotSelection()
	}
	return true
}
