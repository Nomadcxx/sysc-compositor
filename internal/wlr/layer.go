package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE -I${SRCDIR}/protocols

#include <stdbool.h>
#include <stdlib.h>

#include <wlr/types/wlr_layer_shell_v1.h>
#include <wlr/types/wlr_compositor.h>
#include <wlr/types/wlr_output.h>
#include <wlr/types/wlr_output_layout.h>
#include <wlr/types/wlr_scene.h>

static struct wlr_scene_tree *sysc_tree_create(struct wlr_scene_tree *parent) {
	return wlr_scene_tree_create(parent);
}

static struct wlr_scene_layer_surface_v1 *sysc_scene_layer_create(
		struct wlr_scene_tree *parent, struct wlr_layer_surface_v1 *layer) {
	return wlr_scene_layer_surface_v1_create(parent, layer);
}

static void sysc_reparent(struct wlr_scene_tree *tree, struct wlr_scene_tree *parent) {
	wlr_scene_node_reparent(&tree->node, parent);
}

static void sysc_output_layout_box(struct wlr_output_layout *layout,
		struct wlr_output *output, struct wlr_box *box) {
	wlr_output_layout_get_box(layout, output, box);
}

static struct wlr_output *sysc_output_at(struct wlr_output_layout *layout, double x, double y) {
	return wlr_output_layout_output_at(layout, x, y);
}

static void sysc_layer_configure(struct wlr_scene_layer_surface_v1 *scene,
		struct wlr_box *full, struct wlr_box *usable) {
	wlr_scene_layer_surface_v1_configure(scene, full, usable);
}

static void sysc_tree_coords_layer(struct wlr_scene_tree *tree, int *x, int *y) {
	wlr_scene_node_coords(&tree->node, x, y);
}

// sysc_tree_below: lower draws first among the children of one parent.
static bool sysc_tree_below(struct wlr_scene_tree *lower, struct wlr_scene_tree *upper) {
	for (struct wl_list *link = lower->node.link.next; link != &lower->node.parent->children; link = link->next) {
		if (link == &upper->node.link) return true;
	}
	return false;
}
*/
import "C"

import (
	"image"
	"math"
	"slices"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// Stacking order, bottom to top, as layer-shell defines it with the windows
// between the bottom and top layers.
const (
	layerBackground = iota
	layerBottom
	layerWindows
	layerFloatingWindows
	layerTop
	layerOverlay
	layerCount
)

// sceneLayer maps a zwlr_layer_shell_v1 layer to its stacking tree.
func sceneLayer(layer C.enum_zwlr_layer_shell_v1_layer) int {
	switch layer {
	case C.ZWLR_LAYER_SHELL_V1_LAYER_BACKGROUND:
		return layerBackground
	case C.ZWLR_LAYER_SHELL_V1_LAYER_BOTTOM:
		return layerBottom
	case C.ZWLR_LAYER_SHELL_V1_LAYER_TOP:
		return layerTop
	default:
		return layerOverlay
	}
}

// layerSurface is one layer-shell surface the compositor draws.
type layerSurface struct {
	surface    *C.struct_wlr_layer_surface_v1
	scene      *C.struct_wlr_scene_layer_surface_v1
	tree       *C.struct_wlr_scene_tree
	layer      int
	output     unsafe.Pointer // *wlr_output
	outputName string
	rules      config.LayerRuleResult
	shadowNode unsafe.Pointer
	listeners  []*Listener
	// bobY is the baba-is-float offset the tree is drawn at below its place.
	bobY int
	// underFullscreen: a Top surface whose tree is in topUnderFullscreen.
	underFullscreen bool
	// backdropBox is where the tree last drew into the blur backdrop.
	backdropBox image.Rectangle
}

type LayerKind uint8

const (
	LayerBackgroundKind LayerKind = iota
	LayerBottomKind
	LayerTopKind
	LayerOverlayKind
)

type LayerKeyboardMode uint8

const (
	LayerKeyboardNoneMode LayerKeyboardMode = iota
	LayerKeyboardExclusiveMode
	LayerKeyboardOnDemandMode
)

type LayerSnapshot struct {
	Namespace             string
	Output                string
	Layer                 LayerKind
	KeyboardInteractivity LayerKeyboardMode
}

func snapshotLayerKind(layer int) LayerKind {
	switch layer {
	case layerBackground:
		return LayerBackgroundKind
	case layerBottom:
		return LayerBottomKind
	case layerTop:
		return LayerTopKind
	default:
		return LayerOverlayKind
	}
}

func snapshotKeyboardMode(mode int) LayerKeyboardMode {
	switch mode {
	case int(C.ZWLR_LAYER_SURFACE_V1_KEYBOARD_INTERACTIVITY_EXCLUSIVE):
		return LayerKeyboardExclusiveMode
	case int(C.ZWLR_LAYER_SURFACE_V1_KEYBOARD_INTERACTIVITY_ON_DEMAND):
		return LayerKeyboardOnDemandMode
	default:
		return LayerKeyboardNoneMode
	}
}

type layerFocusCandidate struct {
	index           int
	layer           int
	output          string
	keyboard        LayerKeyboardMode
	mapped          bool
	onDemandFocused bool
}

// aboveTop is rendersAboveTopLayer for activeOutput: a fullscreen window there
// takes the keyboard before anything below Overlay, as Niri's focus order puts
// layout focus first when it renders above the top layer.
func chooseLayerKeyboardFocus(candidates []layerFocusCandidate, activeOutput string, hasWindow, aboveTop bool) int {
	find := func(layer int, mode LayerKeyboardMode, onDemand bool) int {
		for i := len(candidates) - 1; i >= 0; i-- {
			candidate := candidates[i]
			if candidate.mapped && candidate.output == activeOutput && candidate.layer == layer && candidate.keyboard == mode &&
				(!onDemand || candidate.onDemandFocused) {
				return candidate.index
			}
		}
		return -1
	}
	for _, layer := range []int{layerOverlay, layerTop} {
		if layer == layerTop && aboveTop && hasWindow {
			return -1
		}
		if index := find(layer, LayerKeyboardExclusiveMode, false); index >= 0 {
			return index
		}
		if index := find(layer, LayerKeyboardOnDemandMode, true); index >= 0 {
			return index
		}
	}
	for _, layer := range []int{layerBottom, layerBackground} {
		if index := find(layer, LayerKeyboardOnDemandMode, true); index >= 0 {
			return index
		}
	}
	if hasWindow {
		return -1
	}
	for _, layer := range []int{layerBottom, layerBackground} {
		if index := find(layer, LayerKeyboardExclusiveMode, false); index >= 0 {
			return index
		}
	}
	return -1
}

// nextPanel is the on-demand panel that Niri's focus-panel-next or -previous
// focuses after current, or -1 for the windows. The round goes from the
// overlay down, newest first, and leaves out what the overview covers.
func nextPanel(candidates []layerFocusCandidate, activeOutput string, current int, overview, forward bool) int {
	layers := []int{layerOverlay, layerTop}
	if !overview {
		layers = append(layers, layerBottom, layerBackground)
	}
	round := []int{-1}
	for _, layer := range layers {
		for i := len(candidates) - 1; i >= 0; i-- {
			candidate := candidates[i]
			if candidate.mapped && candidate.output == activeOutput && candidate.layer == layer &&
				candidate.keyboard == LayerKeyboardOnDemandMode {
				round = append(round, candidate.index)
			}
		}
	}
	step := 1
	if !forward {
		step = len(round) - 1
	}
	// A panel that is not in the round starts it over, as the windows do.
	return round[(max(0, slices.Index(round, current))+step)%len(round)]
}

// FocusPanel gives the keyboard to the next or previous on-demand panel on
// the focused output, or back to the windows after the last one.
func (c *Compositor) FocusPanel(forward bool) {
	candidates, current := []layerFocusCandidate{}, -1
	for i, layer := range c.layerOrder {
		if c.onDemandLayerFocus == layer {
			current = i
		}
		if layer.withinBackdrop() {
			continue
		}
		candidates = append(candidates, layerFocusCandidate{index: i, layer: layer.layer, output: layer.outputName,
			keyboard: snapshotKeyboardMode(int(layer.surface.current.keyboard_interactive)), mapped: bool(layer.surface.surface.mapped)})
	}
	overview := c.model != nil && c.model.OverviewOpen()
	c.onDemandLayerFocus = nil
	if next := nextPanel(candidates, c.FocusedOutputName(), current, overview, forward); next >= 0 {
		c.onDemandLayerFocus = c.layerOrder[next]
	}
	c.updateKeyboardFocus()
}

// createLayerTrees makes one scene tree per stacking layer under the scene
// root. Creation order is drawing order. The tree for Top surfaces under a
// fullscreen window sits on the Bottom layer, below window decorations.
// newStackingTestCompositor builds only the scene's stacking trees.
func newStackingTestCompositor() (*Compositor, func()) {
	c := &Compositor{scene: C.wlr_scene_create()}
	if c.scene == nil || !c.createLayerTrees() || !c.createAppearanceTrees() {
		return nil, func() {}
	}
	return c, func() { C.wlr_scene_node_destroy(&c.scene.tree.node) }
}

func (c *Compositor) newStackingTestView() *toplevelView {
	return &toplevelView{
		tree:           C.sysc_tree_create(c.layerTrees[layerWindows]),
		resizeSnapshot: unsafe.Pointer(C.sysc_tree_create(c.windowAnimationTree)),
	}
}

// windowTreesStackedForTest reports whether shadows, borders, animation
// snapshots and windows draw in that order, bottom first.
func (c *Compositor) windowTreesStackedForTest() bool {
	trees := []*C.struct_wlr_scene_tree{c.windowShadowTree, c.windowBorderTree, c.windowAnimationTree, c.layerTrees[layerWindows]}
	for i := 1; i < len(trees); i++ {
		if !bool(C.sysc_tree_below(trees[i-1], trees[i])) {
			return false
		}
	}
	return true
}

func (c *Compositor) createLayerTrees() bool {
	for i := range c.layerTrees {
		if c.layerTrees[i] = C.sysc_tree_create(&c.scene.tree); c.layerTrees[i] == nil {
			return false
		}
	}
	if c.topUnderFullscreen = C.sysc_tree_create(&c.scene.tree); c.topUnderFullscreen == nil {
		return false
	}
	C.wlr_scene_node_place_above(&c.topUnderFullscreen.node, &c.layerTrees[layerBottom].node)
	return true
}

// rendersAboveTopLayer is Niri's render_above_top_layer for one output: the
// focused column of its active workspace is fullscreen and the view is still, so
// the window draws over the Top layer. A workspace switch or the overview puts
// the Top layer back on top; windowed fullscreen never counts.
func (c *Compositor) rendersAboveTopLayer(output string) bool {
	return c.windowAboveTopLayer(output) != nil
}

// windowAboveTopLayer is the fullscreen window that draws over the Top layer
// of an output, or nil.
func (c *Compositor) windowAboveTopLayer(output string) *toplevelView {
	if c.model == nil || c.overviewShown() || c.animations[workspaceSwitchKey(output)] != nil {
		return nil
	}
	if _, switching := c.model.WorkspaceRenderOffset(output); switching {
		return nil
	}
	for _, view := range c.views {
		if view != nil && view.mapped && view.coversOutput && view.presentationVisible && view.outputName == output {
			if view.workspaceID == c.model.ViewGestureWorkspace() ||
				c.hasAnimation(animationKey{owner: view.id, property: "x"}) ||
				c.hasAnimation(animationKey{owner: view.id, property: "y"}) {
				return nil
			}
			return view
		}
	}
	return nil
}

// syncTopLayerStacking moves an output's Top surfaces, and the pop-ups in
// their trees, under its windows or back before the output draws. Pointer
// hit-testing follows the scene; keyboard focus is recomputed.
func (c *Compositor) syncTopLayerStacking(output unsafe.Pointer) {
	under := c.rendersAboveTopLayer(outputName(output))
	moved := false
	for _, l := range c.layerOrder {
		if l.output != output || l.layer != layerTop || l.underFullscreen == under {
			continue
		}
		l.underFullscreen = under
		c.syncLayerParent(l)
		moved = true
	}
	if moved {
		c.updateKeyboardFocus()
	}
}

// layerSurfaceTree is the scene tree of a layer surface, or nil.
func (c *Compositor) layerSurfaceTree(surface *C.struct_wlr_surface) *C.struct_wlr_scene_tree {
	if l := c.layerSurfaces[unsafe.Pointer(surface)]; l != nil {
		return l.tree
	}
	return nil
}

// layerSurfaceForSurface is the layer surface a surface, subsurface or popup
// belongs to, or nil.
func (c *Compositor) layerSurfaceForSurface(surface *C.struct_wlr_surface) *layerSurface {
	if surface == nil {
		return nil
	}
	return c.layerSurfaces[unsafe.Pointer(shellSurface(surface))]
}

// handleNewLayerSurface gives a layer surface an output, when the client left
// that to the compositor, and a tree in its layer. Its first configure is sent
// by the arrangement on its initial commit.
func (c *Compositor) handleNewLayerSurface(data unsafe.Pointer) {
	surface := (*C.struct_wlr_layer_surface_v1)(data)
	if surface.output == nil {
		surface.output = c.defaultOutput()
	}
	if surface.output == nil {
		// No output to put it on; the client is told to close it.
		C.wlr_layer_surface_v1_destroy(surface)
		return
	}
	layer := sceneLayer(surface.pending.layer)
	scene := C.sysc_scene_layer_create(c.layerTrees[layer], surface)
	if scene == nil {
		C.wlr_layer_surface_v1_destroy(surface)
		return
	}
	l := &layerSurface{
		surface:    surface,
		scene:      scene,
		tree:       scene.tree,
		layer:      layer,
		output:     unsafe.Pointer(surface.output),
		outputName: C.GoString(surface.output.name),
	}
	l.rules = c.resolveLayerRules(l)
	key := unsafe.Pointer(surface.surface)
	c.layerSurfaces[key] = l
	c.layerOrder = append(c.layerOrder, l)

	add := func(signal Signal, fn func(unsafe.Pointer)) {
		listener := AddListener(signal, fn)
		l.listeners = append(l.listeners, listener)
		c.keep(listener)
	}
	add(unsafe.Pointer(&surface.surface.events.commit), func(unsafe.Pointer) {
		if !bool(surface.initialized) {
			return
		}
		if layer := sceneLayer(surface.current.layer); layer != l.layer {
			c.backdropLayerChanged(l)
			// The next frame moves a Top surface under a fullscreen window.
			l.layer, l.underFullscreen = layer, false
			// A rule may match on the layer, as Niri's recompute on commit.
			l.rules = c.resolveLayerRules(l)
			c.syncRuleBackgroundEffects()
		}
		// The layer or the exclusive zone decides the backdrop.
		c.syncLayerParent(l)
		// A commit that only draws (a bar's clock) changes nothing the IPC
		// reports; client surface commits damage capture on their own.
		stateChanged := surface.current.committed != 0 || bool(surface.initial_commit)
		if stateChanged {
			c.arrangeLayers(l.output)
		}
		c.applyLayerAppearance(l)
		c.syncOverviewLayer(l, !stateChanged)
		c.updateKeyboardFocus()
		if stateChanged {
			c.notifyStateChanged()
		}
	})
	// wlroots counts an exclusive zone only while the surface is mapped
	// (types/scene/layer_shell_v1.c), and the commit that maps it usually
	// changes no layer state, so map and unmap both re-arrange.
	add(unsafe.Pointer(&surface.surface.events._map), func(unsafe.Pointer) {
		c.arrangeLayers(l.output)
		c.syncRuleBackgroundEffects()
		c.scheduleAnimationTick()
		if snapshotKeyboardMode(int(surface.current.keyboard_interactive)) == LayerKeyboardOnDemandMode {
			c.onDemandLayerFocus = l
			c.setActiveOutputName(l.outputName)
		}
		c.updateKeyboardFocus()
		c.notifyStateChanged()
	})
	add(unsafe.Pointer(&surface.surface.events.unmap), func(unsafe.Pointer) {
		if c.onDemandLayerFocus == l {
			c.onDemandLayerFocus = nil
		}
		c.arrangeLayers(l.output)
		c.syncOverviewLayer(l, false)
		c.updateKeyboardFocus()
		c.notifyStateChanged()
	})
	add(unsafe.Pointer(&surface.events.destroy), func(unsafe.Pointer) {
		for _, listener := range l.listeners {
			c.drop(listener)
		}
		l.listeners = nil
		c.backdropLayerDestroyed(l)
		delete(c.layerSurfaces, key)
		// A mapped surface is unmapped, and re-arranged without, before
		// this; an unmapped one never counted.
		c.layerOrder = slices.DeleteFunc(c.layerOrder, func(o *layerSurface) bool { return o == l })
		if c.onDemandLayerFocus == l {
			c.onDemandLayerFocus = nil
		}
		c.syncOverviewLayer(l, false)
		c.updateKeyboardFocus()
		c.notifyStateChanged()
	})
}

// syncOverviewLayer refreshes the overview's copies of a background or
// bottom layer surface, including copies left by a move to another layer.
// syncOverviewLayer brings the overview copies of l up to date. drawOnly
// says the commit changed l's buffers but none of its layer state.
func (c *Compositor) syncOverviewLayer(l *layerSurface, drawOnly bool) {
	projected := slices.ContainsFunc(c.overviewProjections,
		func(projection overviewProjection) bool { return projection.layer == l })
	if projected && drawOnly && c.refreshOverviewSource(l.tree) {
		return
	}
	if projected || l.layer == layerBackground || l.layer == layerBottom {
		c.syncOverviewScene()
	}
}

// resolveLayerRules matches the layer rules against the surface's namespace,
// its layer and the startup window.
func (c *Compositor) resolveLayerRules(l *layerSurface) config.LayerRuleResult {
	state := config.LayerState{Layer: layerNames[l.layer], AtStartup: c.atStartup}
	return config.ResolveLayerRules(c.layerRules, l.namespace(), state)
}

// layerNames are the Niri names of the stacking layers a layer surface uses.
var layerNames = map[int]config.LayerName{
	layerBackground: config.LayerBackground,
	layerBottom:     config.LayerBottom,
	layerTop:        config.LayerTop,
	layerOverlay:    config.LayerOverlay,
}

func (c *Compositor) reapplyLayerRules() {
	for _, layer := range c.layerOrder {
		layer.rules = c.resolveLayerRules(layer)
		c.syncLayerParent(layer)
		c.applyLayerAppearance(layer)
		c.backdropLayerChanged(layer)
	}
	c.syncRuleBackgroundEffects()
	c.syncBobbing(time.Now())
	c.scheduleAnimationTick()
}

func (l *layerSurface) namespace() string { return C.GoString(l.surface.namespace) }

// withinBackdrop is Niri's place-within-backdrop condition: the rule holds
// only for a background surface that ignores exclusive zones.
func (l *layerSurface) withinBackdrop() bool {
	return l.rules.PlaceWithinBackdrop && l.layer == layerBackground &&
		l.surface.current.exclusive_zone < 0
}

// layerParent is the tree a layer surface draws in: the backdrop for
// place-within-backdrop, under the workspace background colour as in Niri's
// render_inner, and under a still fullscreen window for a Top surface.
func (c *Compositor) layerParent(l *layerSurface) *C.struct_wlr_scene_tree {
	switch {
	case l.withinBackdrop() && c.backdropLayerTree != nil:
		return c.backdropLayerTree
	case l.layer == layerTop && l.underFullscreen:
		return c.topUnderFullscreen
	}
	return c.layerTrees[l.layer]
}

func (c *Compositor) syncLayerParent(l *layerSurface) {
	if parent := c.layerParent(l); l.tree.node.parent != parent {
		c.backdropLayerChanged(l)
		C.sysc_reparent(l.tree, parent)
	}
}

// mappedSize is the surface's size, and whether it is mapped.
func (l *layerSurface) mappedSize() (width, height int, mapped bool) {
	surface := l.surface.surface
	return int(surface.current.width), int(surface.current.height), bool(surface.mapped)
}

// applyLayerAppearance draws a layer surface's rule opacity, corners and
// shadow, as Niri's mapped layer does.
func (c *Compositor) applyLayerAppearance(l *layerSurface) {
	if l == nil || l.tree == nil || l.surface == nil || l.surface.surface == nil {
		return
	}
	opacity := 1.0
	if l.rules.Opacity != nil {
		opacity = clampOpacity(*l.rules.Opacity)
	}
	sceneFXSetTreeOpacity(unsafe.Pointer(l.tree), opacity)
	c.syncPopupOpacity(l.surface.surface, opacity, l.rules.Popups.Opacity)

	width, height := int(l.surface.surface.current.width), int(l.surface.surface.current.height)
	var radii config.CornerRadius
	if l.rules.GeometryCornerRadius != nil {
		radii = fitCornerRadii(*l.rules.GeometryCornerRadius, float64(width), float64(height))
	}
	sceneFXSetWindowCorners(unsafe.Pointer(&l.tree.node), unsafe.Pointer(l.surface.surface), sceneFXRadii(radii))

	// Niri starts a layer's shadow from the layout's, turned off.
	shadow := c.layoutOptions.Shadow
	shadow.On = false
	shadow = shadow.Merged(l.rules.Shadow)
	if shadow.On && l.shadowNode == nil {
		l.shadowNode = sceneFXCreateShadow(unsafe.Pointer(l.tree), 1, 1, 0, shadow.Softness,
			premultipliedColor(shadow.Color))
		sceneFXNodeLowerToBottom(l.shadowNode)
	}
	if l.shadowNode == nil {
		return
	}
	style := makeShadowRenderStyle(shadow, radii, true)
	inset := style.inset
	offsetX, offsetY := int(math.Round(shadow.OffsetX)), int(math.Round(shadow.OffsetY))
	sceneFXShadowUpdate(l.shadowNode, -inset+offsetX, -inset+offsetY,
		max(1, width+2*inset), max(1, height+2*inset), style.radius, style.blurSigma, style.color)
	if shadow.DrawBehindWindow {
		sceneFXShadowClip(l.shadowNode, 0, 0, 0, 0, [4]uint16{})
	} else {
		sceneFXShadowClip(l.shadowNode, inset-offsetX, inset-offsetY, width, height, sceneFXRadii(radii))
	}
	sceneFXSetNodeEnabled(l.shadowNode, shadow.On && width > 0 && height > 0)
}

// defaultOutput is the output under the pointer, else any enabled output.
func (c *Compositor) defaultOutput() *C.struct_wlr_output {
	if out := C.sysc_output_at(c.layout, c.cursor.x, c.cursor.y); out != nil {
		return out
	}
	for out := range c.sceneOutputs {
		return (*C.struct_wlr_output)(out)
	}
	return nil
}

// arrangeLayers places every layer surface on one output and records what is
// left for windows. Surfaces with an exclusive zone go first, top layer down,
// so each one shrinks the area the next is placed in; the rest are then placed
// in what remains (the order sway and tinywl-derived compositors use).
func (c *Compositor) arrangeLayers(output unsafe.Pointer) {
	if _, live := c.sceneOutputs[output]; !live {
		return
	}
	var full C.struct_wlr_box
	C.sysc_output_layout_box(c.layout, (*C.struct_wlr_output)(output), &full)
	usable := full
	for _, exclusive := range []bool{true, false} {
		for layer := layerOverlay; layer >= layerBackground; layer-- {
			for _, l := range c.layerOrder {
				if l.output != output || l.layer != layer ||
					(l.surface.current.exclusive_zone > 0) != exclusive {
					continue
				}
				x, y := l.tree.node.x, l.tree.node.y
				C.sysc_layer_configure(l.scene, &full, &usable)
				// The configure put the tree back in its place.
				if l.bobY != 0 {
					C.wlr_scene_node_set_position(&l.tree.node, l.tree.node.x, l.tree.node.y+C.int(l.bobY))
				}
				if x != l.tree.node.x || y != l.tree.node.y {
					c.backdropLayerChanged(l)
				}
			}
		}
	}
	c.usable[output] = rect{int(usable.x), int(usable.y), int(usable.width), int(usable.height)}
	c.syncWorkspaceOutput(output)
}

// setLayerBob draws a layer surface bob below its place.
func (l *layerSurface) setLayerBob(bob int) {
	if bob == l.bobY || l.tree == nil {
		return
	}
	C.wlr_scene_node_set_position(&l.tree.node, l.tree.node.x, l.tree.node.y+C.int(bob-l.bobY))
	l.bobY = bob
}

// closeOutputLayers tells every layer surface on an output that is going away
// to close.
func (c *Compositor) closeOutputLayers(output unsafe.Pointer) {
	for _, l := range slices.Clone(c.layerOrder) {
		if l.output == output {
			C.wlr_layer_surface_v1_destroy(l.surface)
		}
	}
}

// layerPlacement is where one layer surface sits, for tests.
type layerPlacement struct {
	layer               int
	namespace           string
	mapped              bool
	placeWithinBackdrop bool
	box                 rect
}

func (c *Compositor) layerPlacements() []layerPlacement {
	var out []layerPlacement
	for _, l := range c.layerOrder {
		var x, y C.int
		C.sysc_tree_coords_layer(l.tree, &x, &y)
		out = append(out, layerPlacement{
			layer:               l.layer,
			namespace:           C.GoString(l.surface.namespace),
			mapped:              bool(l.surface.surface.mapped),
			placeWithinBackdrop: l.rules.PlaceWithinBackdrop,
			box: rect{int(x), int(y),
				int(l.surface.current.actual_width), int(l.surface.current.actual_height)},
		})
	}
	return out
}

// LayerSnapshot copies mapped layer-shell surfaces into plain Go values. Call
// it on the compositor thread; IPC readers consume the immutable copies.
func (c *Compositor) LayerSnapshot() []LayerSnapshot {
	out := make([]LayerSnapshot, 0, len(c.layerOrder))
	for _, l := range c.layerOrder {
		if !bool(l.surface.surface.mapped) {
			continue
		}
		out = append(out, LayerSnapshot{
			Namespace: cString(l.surface.namespace), Output: l.outputName,
			Layer:                 snapshotLayerKind(l.layer),
			KeyboardInteractivity: snapshotKeyboardMode(int(l.surface.current.keyboard_interactive)),
		})
	}
	return out
}

// usableArea is the first output's usable area, for tests.
func (c *Compositor) usableArea() rect {
	for out := range c.sceneOutputs {
		return c.usable[out]
	}
	return rect{}
}

// closeLayerSurfaces closes every layer surface, for tests.
func (c *Compositor) closeLayerSurfaces() {
	for out := range c.sceneOutputs {
		c.closeOutputLayers(out)
	}
}
