package wlr

/*
#cgo pkg-config: wlroots-0.20 scenefx-0.5 wayland-server pixman-1
#cgo CFLAGS: -DWLR_USE_UNSTABLE -I${SRCDIR}/protocols

#include <stdbool.h>
#include <stdint.h>
#include <wayland-server-core.h>
#include <wlr/types/wlr_compositor.h>
#include <scenefx/types/wlr_scene.h>
#include "ext-background-effect-v1-protocol.h"

struct wl_global *sysc_bg_global_create(struct wl_display *, uintptr_t);
struct wl_resource *sysc_bg_surface_create(struct wl_client *, uint32_t, uint32_t, uintptr_t);
void sysc_bg_post_duplicate(struct wl_resource *);
void sysc_bg_post_surface_destroyed(struct wl_resource *);
const pixman_region32_t *sysc_bg_region(struct wl_resource *);
int sysc_bg_region_count(const pixman_region32_t *);
bool sysc_bg_region_rect(const pixman_region32_t *, int, int *, int *, int *, int *);
bool sysc_bg_find_scene_surface(struct wlr_scene *, struct wlr_surface *,
		struct wlr_scene_node **, struct wlr_scene_tree **, int *, int *);
*/
import "C"

import (
	"errors"
	"math"
	"runtime/cgo"
	"slices"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

type backgroundEffect struct {
	c              *Compositor
	surface        *C.struct_wlr_surface
	root           *C.struct_wlr_surface
	resource       *C.struct_wl_resource
	resourceHandle uintptr
	pending        []rect
	committed      []rect
	pendingSet     bool
	blurNodes      []unsafe.Pointer
	// blurGone listens for each blur node's destruction: the nodes are
	// children of the window's scene tree, which can be destroyed first.
	blurGone   map[unsafe.Pointer]*Listener
	blurParent unsafe.Pointer
	// rule is what was last drawn, to redraw when a rule changes it.
	rule           config.BackgroundEffectRule
	cachedBlur     bool
	commit         *Listener
	rootCommit     *Listener
	surfaceDestroy *Listener
}

func (c *Compositor) createBackgroundEffectProtocol() error {
	handle := cgo.NewHandle(c)
	if C.sysc_bg_global_create(c.display, C.uintptr_t(handle)) == nil {
		handle.Delete()
		return errors.New("ext_background_effect_manager_v1 global create failed")
	}
	c.backgroundEffectHandle = uintptr(handle)
	return nil
}

func (c *Compositor) destroyBackgroundEffectProtocol() {
	if c.backgroundEffectHandle != 0 {
		cgo.Handle(c.backgroundEffectHandle).Delete()
		c.backgroundEffectHandle = 0
	}
}

func (c *Compositor) getBackgroundEffect(manager *C.struct_wl_resource, id uint32,
	surfaceResource *C.struct_wl_resource) {
	surface := C.wlr_surface_from_resource(surfaceResource)
	if surface == nil {
		return
	}
	if effect := c.backgroundEffects[unsafe.Pointer(surface)]; effect != nil && effect.resource != nil {
		C.sysc_bg_post_duplicate(manager)
		return
	}
	effect := c.backgroundEffectFor(surface)
	resourceHandle := cgo.NewHandle(effect)
	resource := C.sysc_bg_surface_create(C.wl_resource_get_client(manager),
		C.uint32_t(C.wl_resource_get_version(manager)), C.uint32_t(id), C.uintptr_t(resourceHandle))
	if resource == nil {
		resourceHandle.Delete()
		return
	}
	effect.resource = resource
	effect.resourceHandle = uintptr(resourceHandle)
}

// backgroundEffectFor returns the surface's effect, creating it: for the
// ext-background-effect protocol, or for a rule that forces a blur.
func (c *Compositor) backgroundEffectFor(surface *C.struct_wlr_surface) *backgroundEffect {
	key := unsafe.Pointer(surface)
	effect := c.backgroundEffects[key]
	if effect == nil {
		effect = &backgroundEffect{c: c, surface: surface, root: C.wlr_surface_get_root_surface(surface)}
		c.backgroundEffects[key] = effect
		effect.commit = AddListener(unsafe.Pointer(&surface.events.commit), func(unsafe.Pointer) {
			if effect.pendingSet {
				effect.committed = append(effect.committed[:0], effect.pending...)
				effect.pending = nil
				effect.pendingSet = false
			}
			c.syncBackgroundEffect(effect)
		})
		effect.surfaceDestroy = AddListener(unsafe.Pointer(&surface.events.destroy), func(unsafe.Pointer) {
			effect.surface = nil
			c.clearBackgroundEffectNodes(effect)
			c.drop(effect.commit)
			effect.commit = nil
			c.drop(effect.rootCommit)
			effect.rootCommit = nil
			c.drop(effect.surfaceDestroy)
			effect.surfaceDestroy = nil
			delete(c.backgroundEffects, key)
		})
		if effect.root != nil && effect.root != surface {
			effect.rootCommit = AddListener(unsafe.Pointer(&effect.root.events.commit), func(unsafe.Pointer) {
				c.syncBackgroundEffect(effect)
			})
		}
		c.keep(effect.commit, effect.surfaceDestroy, effect.rootCommit)
	}
	return effect
}

// backgroundEffectRule resolves the rule that applies to this surface tree.
func (c *Compositor) backgroundEffectRule(root *C.struct_wlr_surface) config.BackgroundEffectRule {
	if isXDGPopup(root) {
		return c.popupsRuleFor(root).BackgroundEffect
	}
	for _, view := range c.views {
		if view.toplevel != nil && view.toplevel.base.surface == root {
			return view.appearance.BackgroundEffect
		}
	}
	if layer := c.layerSurfaces[unsafe.Pointer(root)]; layer != nil {
		return layer.rules.BackgroundEffect
	}
	return config.BackgroundEffectRule{}
}

// syncRuleBackgroundEffects gives every mapped window and layer surface whose
// rule forces a blur an effect, and redraws the effects whose rule changed.
func (c *Compositor) syncRuleBackgroundEffects() {
	if c.backgroundEffects == nil {
		return
	}
	for _, view := range c.views {
		if blur := view.appearance.BackgroundEffect.Blur; view.mapped && view.toplevel != nil && blur != nil && *blur {
			c.backgroundEffectFor(view.toplevel.base.surface)
		}
	}
	for _, layer := range c.layerOrder {
		if blur := layer.rules.BackgroundEffect.Blur; layer.surface != nil && blur != nil && *blur {
			c.backgroundEffectFor(layer.surface.surface)
		}
	}
	for popup := range c.popups {
		blur := c.popupsRuleFor(popup.base.surface).BackgroundEffect.Blur
		if c.sceneTrees[unsafe.Pointer(popup.base)] != nil && blur != nil && *blur {
			c.backgroundEffectFor(popup.base.surface)
		}
	}
	for _, effect := range c.backgroundEffects {
		rule := c.backgroundEffectRule(effect.root)
		if !sameValue(rule.Blur, effect.rule.Blur) || !sameValue(rule.Xray, effect.rule.Xray) ||
			!sameValue(rule.Noise, effect.rule.Noise) || !sameValue(rule.Saturation, effect.rule.Saturation) {
			effect.rule = rule
			c.syncBackgroundEffect(effect)
		}
	}
}

func sameValue[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func (e *backgroundEffect) setRegion(resource, region *C.struct_wl_resource) {
	if e.surface == nil {
		C.sysc_bg_post_surface_destroyed(resource)
		return
	}
	e.pending = e.pending[:0]
	if region != nil {
		pixmanRegion := C.sysc_bg_region(region)
		count := int(C.sysc_bg_region_count(pixmanRegion))
		for i := 0; i < count; i++ {
			var x, y, width, height C.int
			if C.sysc_bg_region_rect(pixmanRegion, C.int(i), &x, &y, &width, &height) {
				e.pending = append(e.pending, rect{int(x), int(y), int(width), int(height)})
			}
		}
	}
	e.pendingSet = true
}

func (e *backgroundEffect) resourceDestroyed(handle uintptr) {
	e.resource = nil
	e.pending = nil
	e.pendingSet = true
	e.resourceHandle = 0
	cgo.Handle(handle).Delete()
}

// applyBlurConfig hands the blur section to SceneFX, which damages the scene
// when the render parameters change. Toggling `off` removes or restores the nodes.
func (c *Compositor) applyBlurConfig() {
	blur := c.blurConfig
	sceneFXSetBlurData(unsafe.Pointer(c.scene), blur.Passes, int(math.Round(blur.Offset)),
		blur.Noise, blur.Saturation)
	for output := range c.blurBackdrops {
		if blur.Off {
			c.dropBackdropBlur(output)
		} else {
			c.invalidateBackdropBlur(output)
		}
	}
	for _, effect := range c.backgroundEffects {
		c.syncBackgroundEffect(effect)
	}
}

func (c *Compositor) syncBackgroundEffect(effect *backgroundEffect) {
	// Niri's background-effect blur: false never blurs, true blurs the whole
	// surface when the client asked for no region.
	rule := c.backgroundEffectRule(effect.root)
	blur := rule.Blur
	if effect.surface == nil || c.blurConfig.Off || blur != nil && !*blur {
		c.clearBackgroundEffectNodes(effect)
		return
	}
	region := effect.committed
	// A forced blur under a popup covers its geometry and takes the popups
	// rule's corners, as Niri's render_popups.
	var corners *config.CornerRadius
	if blur != nil && *blur && len(region) == 0 && effect.surface == effect.root {
		region = []rect{{0, 0, int(effect.surface.current.width), int(effect.surface.current.height)}}
		if isXDGPopup(effect.surface) {
			if geometry, ok := popupGeometry(effect.surface); ok {
				region[0] = geometry
			}
			corners = c.popupsRuleFor(effect.surface).GeometryCornerRadius
		}
	}
	var surfaceNode *C.struct_wlr_scene_node
	var parent *C.struct_wlr_scene_tree
	var x, y C.int
	if !bool(C.sysc_bg_find_scene_surface(c.scene, effect.surface, &surfaceNode, &parent, &x, &y)) {
		c.clearBackgroundEffectNodes(effect)
		return
	}
	clipped := clipSurfaceRegion(region, int(effect.surface.current.width), int(effect.surface.current.height))
	radii := make([]config.CornerRadius, len(clipped))
	if corners != nil {
		for i, area := range clipped {
			radii[i] = fitCornerRadii(*corners, float64(area.w), float64(area.h))
		}
	}
	// A window's blur follows Niri's render_params_for_tile: forced by a rule
	// it fills the window geometry; asked for by the client it is cut to that
	// geometry under clip-to-geometry. Either way it takes the window's corners.
	forced := blur != nil && *blur && len(effect.committed) == 0
	// A popup resolves to its window too; it keeps its own geometry and corners.
	if view := c.viewForSurface(effect.root); view != nil && effect.surface == effect.root &&
		view.surfacePointer() == unsafe.Pointer(effect.root) && (forced || view.clipToGeometry) {
		clipped, radii = roundedToGeometry(clipped, view.geometry(), view.cornerRadii)
	}
	c.syncBackgroundEffectNodes(effect, unsafe.Pointer(parent), unsafe.Pointer(surfaceNode), int(x), int(y), clipped, radii, c.effectUsesBackdrop(effect, parent, rule.Xray))
	for _, node := range effect.blurNodes {
		sceneFXSetBlurEffects(node, rule.Noise, rule.Saturation)
	}
}

// roundedToGeometry cuts blur rectangles to a window's geometry and rounds
// the corners each shares with it. Like Niri, it adds a pixel to non-zero
// radii so the blur cannot bleed past the window's antialiased corner.
func roundedToGeometry(rects []rect, geometry rect, radii config.CornerRadius) ([]rect, []config.CornerRadius) {
	for i := range radii {
		if radii[i] > 0 {
			radii[i]++
		}
	}
	radii = fitCornerRadii(radii, float64(geometry.w), float64(geometry.h))
	right, bottom := geometry.x+geometry.w, geometry.y+geometry.h
	var cut []rect
	var cutRadii []config.CornerRadius
	for _, area := range rects {
		left, top := max(area.x, geometry.x), max(area.y, geometry.y)
		r, b := min(area.x+area.w, right), min(area.y+area.h, bottom)
		if r <= left || b <= top {
			continue
		}
		area = rect{left, top, r - left, b - top}
		var corners config.CornerRadius
		if left == geometry.x && top == geometry.y {
			corners[0] = radii[0]
		}
		if r == right && top == geometry.y {
			corners[1] = radii[1]
		}
		if r == right && b == bottom {
			corners[2] = radii[2]
		}
		if left == geometry.x && b == bottom {
			corners[3] = radii[3]
		}
		cut = append(cut, area)
		cutRadii = append(cutRadii, fitCornerRadii(corners, float64(area.w), float64(area.h)))
	}
	return cut, cutRadii
}

func (c *Compositor) syncBackgroundEffectNodes(effect *backgroundEffect, parent, surfaceNode unsafe.Pointer,
	x, y int, clipped []rect, radii []config.CornerRadius, cached bool) {
	if effect.blurParent != parent || len(effect.blurNodes) != len(clipped) {
		c.clearBackgroundEffectNodes(effect)
		for _, area := range clipped {
			node := sceneFXCreateBlurNode(parent, area.w, area.h)
			if node == nil {
				break
			}
			effect.blurNodes = append(effect.blurNodes, node)
			c.watchBlurNode(effect, node)
		}
		if len(effect.blurNodes) != 0 {
			effect.blurParent = parent
		}
	}

	effect.cachedBlur = cached
	// Preserve the order below the surface. SceneFX's setters are no-ops
	// for unchanged geometry and already adjacent siblings.
	sibling := surfaceNode
	for i := len(effect.blurNodes) - 1; i >= 0; i-- {
		node := effect.blurNodes[i]
		area := clipped[i]
		blur := C.wlr_scene_blur_from_node((*C.struct_wlr_scene_node)(node))
		C.wlr_scene_blur_set_size(blur, C.int(area.w), C.int(area.h))
		C.wlr_scene_blur_set_should_only_blur_bottom_layer(blur, C.bool(cached))
		sceneFXNodeSetPosition(node, x+area.x, y+area.y)
		sceneFXSetBlurCorners(node, sceneFXRadii(radii[i]))
		sceneFXPlaceBelow(node, sibling)
		sibling = node
	}
}

func newBackgroundEffectTestScene() unsafe.Pointer {
	scene := C.wlr_scene_create()
	if scene == nil {
		return nil
	}
	return unsafe.Pointer(&scene.tree.node)
}

func clipSurfaceRegion(region []rect, width, height int) []rect {
	if width <= 0 || height <= 0 {
		return nil
	}
	clipped := make([]rect, 0, len(region))
	for _, item := range region {
		left, top := max(int64(0), int64(item.x)), max(int64(0), int64(item.y))
		right := min(int64(width), int64(item.x)+int64(item.w))
		bottom := min(int64(height), int64(item.y)+int64(item.h))
		if right > left && bottom > top {
			clipped = append(clipped, rect{int(left), int(top), int(right - left), int(bottom - top)})
		}
	}
	return clipped
}

// watchBlurNode forgets a blur node the scene destroys with its parent tree,
// so it is never destroyed twice.
func (c *Compositor) watchBlurNode(effect *backgroundEffect, node unsafe.Pointer) {
	if effect.blurGone == nil {
		effect.blurGone = map[unsafe.Pointer]*Listener{}
	}
	var gone *Listener
	gone = AddListener(sceneFXNodeDestroySignal(node), func(unsafe.Pointer) {
		c.drop(gone)
		delete(effect.blurGone, node)
		effect.blurNodes = slices.DeleteFunc(effect.blurNodes, func(n unsafe.Pointer) bool { return n == node })
		if len(effect.blurNodes) == 0 {
			effect.blurParent = nil
		}
	})
	c.keep(gone)
	effect.blurGone[node] = gone
}

func (c *Compositor) clearBackgroundEffectNodes(effect *backgroundEffect) {
	for _, node := range effect.blurNodes {
		if gone := effect.blurGone[node]; gone != nil {
			c.drop(gone)
			delete(effect.blurGone, node)
		}
		sceneFXNodeDestroy(node)
	}
	effect.blurNodes = nil
	effect.blurParent = nil
}

func (c *Compositor) destroyBackgroundEffects() {
	for output := range c.blurBackdrops {
		c.dropBackdropBlur(output)
	}
	for key, effect := range c.backgroundEffects {
		c.clearBackgroundEffectNodes(effect)
		c.drop(effect.commit)
		c.drop(effect.rootCommit)
		c.drop(effect.surfaceDestroy)
		delete(c.backgroundEffects, key)
	}
	c.backgroundEffects = nil
}
