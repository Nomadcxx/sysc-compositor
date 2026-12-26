package wlr

import (
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

func TestOverviewCompositorActionsNotifyStateChanges(t *testing.T) {
	model := wm.New()
	changed := 0
	c := &Compositor{model: model, stateChanged: func() { changed++ }}
	if !c.OpenOverview() || !model.Snapshot().OverviewOpen || changed != 1 {
		t.Fatalf("open overview = %v, notifications %d", model.Snapshot().OverviewOpen, changed)
	}
	if c.OpenOverview() || changed != 1 {
		t.Fatalf("idempotent open changed overview or notified: %d", changed)
	}
	if !c.ToggleOverview() || model.Snapshot().OverviewOpen || changed != 2 {
		t.Fatalf("toggle overview = %v, notifications %d", model.Snapshot().OverviewOpen, changed)
	}
	if !c.ToggleOverview() || !model.Snapshot().OverviewOpen || changed != 3 {
		t.Fatalf("toggle overview open = %v, notifications %d", model.Snapshot().OverviewOpen, changed)
	}
	if !c.CloseOverview() || model.Snapshot().OverviewOpen || changed != 4 {
		t.Fatalf("close overview = %v, notifications %d", model.Snapshot().OverviewOpen, changed)
	}
}

// TestOverviewTreeStacksAboveWindowsAndBelowTopLayers: the open overview sits
// between windows and the top layers. Closed, the same tree is the workspace
// switch backdrop beneath windows and their shadows.
func TestOverviewTreeStacksAboveWindowsAndBelowTopLayers(t *testing.T) {
	c := newNested(t)
	if err := c.Post(func() {
		belowTop := func(state string) {
			if !sceneNodeBefore(&c.overviewTree.node, &c.layerTrees[layerTop].node) {
				t.Errorf("%s: top layer tree is not above overview", state)
			}
			if !sceneNodeBefore(&c.overviewTree.node, &c.layerTrees[layerOverlay].node) {
				t.Errorf("%s: overlay layer tree is not above overview", state)
			}
		}
		if !sceneNodeBefore(&c.overviewTree.node, &c.windowShadowTree.node) ||
			!sceneNodeBefore(&c.overviewTree.node, &c.layerTrees[layerWindows].node) {
			t.Error("closed overview tree is not beneath windows and their shadows")
		}
		belowTop("closed")
		if !c.OpenOverview() {
			t.Error("overview did not open")
		}
		if !sceneNodeBefore(&c.layerTrees[layerWindows].node, &c.overviewTree.node) {
			t.Error("open overview tree is not above normal window content")
		}
		belowTop("open")
		if !sceneNodeBefore(&c.insertHintTree.node, &c.layerTrees[layerTop].node) {
			t.Error("top layer tree is not above insert hints")
		}
		c.Terminate()
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestOverviewSceneProjectsAndSelectsWindow(t *testing.T) {
	color := config.Color{R: 0.1, G: 0.2, B: 0.3, A: 1}
	c := newNestedWith(t, Options{Overview: config.Overview{Zoom: 0.5, BackdropColor: color}})
	var pointer *fakePointer
	t.Cleanup(func() {
		if pointer != nil {
			pointer.remove()
		}
	})
	selected := false
	c.viewMapped = func(view *toplevelView) {
		pointer = c.addFakePointer()
		if pointer == nil {
			t.Error("could not attach fake pointer")
			c.Terminate()
			return
		}
		if !c.OpenOverview() {
			t.Error("OpenOverview() = false")
			c.Terminate()
			return
		}
		output := c.WorkspaceSnapshot().FocusedOutput
		frame, ok := c.model.OverviewFrame(output, 0.5)
		if !ok || len(frame.Workspaces) == 0 || len(frame.Workspaces[0].Windows) == 0 {
			t.Error("overview frame omitted the mapped window")
			c.Terminate()
			return
		}
		if len(c.overviewBackdrops) != 1 || c.overviewBackdrops[0].Color != color {
			t.Errorf("overview backdrops = %+v, want one with %+v", c.overviewBackdrops, color)
		}
		bounds, exists := c.outputLayoutBounds(output)
		if !exists || c.overviewBackdrops[0].Bounds != bounds {
			t.Errorf("overview backdrop bounds = %+v, output bounds %+v, exists %v", c.overviewBackdrops[0].Bounds, bounds, exists)
		}
		if len(c.overviewProjections) != 1 {
			t.Errorf("overview projections = %+v, want one", c.overviewProjections)
			c.Terminate()
			return
		}
		projected := c.overviewProjections[0]
		window := frame.Workspaces[0].Windows[0]
		if projected.WindowID != view.id || projected.Output != output || projected.WorkspaceID != frame.Workspaces[0].ID ||
			projected.Bounds != window.Bounds || projected.BufferCount == 0 {
			t.Errorf("overview projection = %+v, want output %q, window %+v, nonempty buffers", projected, output, window)
		}
		sourceWidth, sourceHeight, sourceHasBuffer := sceneTreeBufferSize(view.tree)
		projectedWidth, projectedHeight, projectedHasBuffer := sceneTreeBufferSize(projected.tree)
		wantWidth := int(math.Round(float64(sourceWidth) * c.overviewConfig.Zoom))
		wantHeight := int(math.Round(float64(sourceHeight) * c.overviewConfig.Zoom))
		if !sourceHasBuffer || !projectedHasBuffer || projectedWidth != wantWidth || projectedHeight != wantHeight {
			t.Errorf("projected first buffer = %dx%d (source %dx%d), want %dx%d at zoom %v",
				projectedWidth, projectedHeight, sourceWidth, sourceHeight, wantWidth, wantHeight, c.overviewConfig.Zoom)
		}
		pointer.moveTo(float64(window.Bounds.X+window.Bounds.Width/2), float64(window.Bounds.Y+window.Bounds.Height/2))
		pointer.button(buttonLeft, true)
		pointer.button(buttonLeft, false)
		selected = !c.WorkspaceSnapshot().OverviewOpen
		if !selected {
			t.Error("clicking the projected window did not select it and close overview")
		}
		c.Terminate()
	}
	runClient(t, c, []string{"weston-terminal"}, nil, nil)
	if !selected {
		t.Fatal("overview selection was not completed")
	}
}

func TestOverviewGestureUsesCurrentZoomForProjection(t *testing.T) {
	c := newNestedWith(t, Options{Overview: config.Overview{Zoom: 0.5}})
	var pointer *fakePointer
	done := false
	t.Cleanup(func() {
		if pointer != nil {
			pointer.remove()
		}
	})
	c.viewMapped = func(view *toplevelView) {
		if !c.OpenOverview() {
			t.Error("could not open overview before gesture")
			c.Terminate()
			return
		}
		pointer = c.addFakePointer()
		if pointer == nil {
			t.Error("could not attach fake pointer")
			c.Terminate()
			return
		}
		pointer.swipeBegin(4)
		pointer.swipeUpdate(4, 0, 150)
		progress := c.model.OverviewProgress()
		projection, ok := overviewProjectionForWindow(c, view.id)
		if !ok {
			t.Error("overview projection disappeared during gesture")
			c.Terminate()
			return
		}
		sourceWidth, _, sourceHasBuffer := sceneTreeBufferSize(view.tree)
		projectedWidth, _, projectedHasBuffer := sceneTreeBufferSize(projection.tree)
		wantZoom := 1 - progress*(1-c.overviewConfig.Zoom)
		wantWidth := int(math.Round(float64(sourceWidth) * wantZoom))
		if !sourceHasBuffer || !projectedHasBuffer || math.Abs(progress-0.5) > 1e-9 || projectedWidth != wantWidth {
			t.Errorf("gesture projection width = %d, want %d at progress %v (source width %d)", projectedWidth, wantWidth, progress, sourceWidth)
		}
		pointer.swipeEnd(false)
		done = true
		c.Terminate()
	}
	runClient(t, c, []string{"weston-terminal"}, nil, nil)
	if !done {
		t.Fatal("overview gesture projection check did not complete")
	}
}

// An overview animation tick moves and zooms the scene it already has: the
// window's copies, the backdrop and the workspace shadows are reused, not
// destroyed and created again, and stay in drawing order.
func TestOverviewAnimationReprojectsWithoutRebuilding(t *testing.T) {
	cfg, err := config.Parse("overview.kdl", []byte(`overview { zoom 0.5; workspace-shadow { softness 10; spread 4; color "#000000"; }; }`))
	if err != nil {
		t.Fatal(err)
	}
	c := newNestedWith(t, Options{Overview: cfg.Overview, Animations: config.Animations{Off: true}})
	done := false
	c.viewMapped = func(view *toplevelView) {
		defer c.Terminate()
		if !c.OpenOverview() {
			t.Error("could not open overview")
			return
		}
		before, ok := overviewProjectionForWindow(c, view.id)
		copies := sceneBufferStates(before.tree)
		if !ok || len(copies) == 0 || len(c.overviewBackdrops) != 1 || len(c.overviewWorkspaceNodes) == 0 {
			t.Errorf("open overview: projection %v with %d copies, %d backdrops, %d workspace nodes",
				ok, len(copies), len(c.overviewBackdrops), len(c.overviewWorkspaceNodes))
			return
		}
		backdrop := unsafe.Pointer(&c.overviewBackdrops[0].node.node)
		workspaceNodes := maps.Clone(c.overviewWorkspaceNodes)
		// Tag what exists now: a node destroyed and created again comes back
		// untagged even at the same address.
		markSceneNodeForTest(unsafe.Pointer(&before.tree.node))
		markSceneNodeForTest(backdrop)
		for _, node := range workspaceNodes {
			markSceneNodeForTest(node)
		}
		// Put the window's copies under everything, as a tree created after
		// the backdrop would be if the order were left as found.
		sceneFXNodeLowerToBottom(unsafe.Pointer(&before.tree.node))

		c.model.SetOverviewAnimationProgress(0.5)
		c.syncOverviewScene()
		after, ok := overviewProjectionForWindow(c, view.id)
		moved := sceneBufferStates(after.tree)
		if !ok || len(moved) != len(copies) || !sceneNodeMarkedForTest(unsafe.Pointer(&after.tree.node)) {
			t.Error("the animation tick rebuilt the window's copies")
		} else if moved[0].Width == copies[0].Width {
			t.Errorf("copy width stayed %d at progress 0.5", moved[0].Width)
		}
		if len(c.overviewBackdrops) != 1 || !sceneNodeMarkedForTest(unsafe.Pointer(&c.overviewBackdrops[0].node.node)) {
			t.Error("the animation tick rebuilt the backdrop")
		}
		if !maps.Equal(c.overviewWorkspaceNodes, workspaceNodes) {
			t.Error("the animation tick changed the set of workspace shadows")
		}
		for _, node := range c.overviewWorkspaceNodes {
			if !sceneNodeMarkedForTest(node) {
				t.Error("the animation tick rebuilt a workspace shadow")
			}
		}
		// Shadows draw under every workspace. A later workspace's background
		// fill draws above this one's windows, so it is left out here.
		for key, node := range workspaceNodes {
			if key.shadow && (!sceneFXNodeBefore(backdrop, node) || !sceneFXNodeBefore(node, unsafe.Pointer(&after.tree.node))) {
				t.Error("want the backdrop, workspace shadows, then window copies, bottom first")
			}
		}
		done = true
	}
	runClient(t, c, []string{"weston-terminal"}, nil, nil)
	if !done {
		t.Fatal("overview animation check did not complete")
	}
}

func TestOverviewProjectionUsesClampedZoom(t *testing.T) {
	c := newNestedWith(t, Options{Overview: config.Overview{Zoom: 1}})
	var pointer *fakePointer
	done := false
	t.Cleanup(func() {
		if pointer != nil {
			pointer.remove()
		}
	})
	c.viewMapped = func(view *toplevelView) {
		if !c.OpenOverview() {
			t.Error("could not open overview")
			c.Terminate()
			return
		}
		pointer = c.addFakePointer()
		if pointer == nil {
			t.Error("could not attach fake pointer")
			c.Terminate()
			return
		}
		projection, ok := overviewProjectionForWindow(c, view.id)
		if !ok {
			t.Error("overview projection missing")
			c.Terminate()
			return
		}
		sourceWidth, _, sourceHasBuffer := sceneTreeBufferSize(view.tree)
		projectedWidth, _, projectedHasBuffer := sceneTreeBufferSize(projection.tree)
		wantWidth := int(math.Round(float64(sourceWidth) * 0.75))
		if !sourceHasBuffer || !projectedHasBuffer || projectedWidth != wantWidth {
			t.Errorf("clamped projection width = %d, want %d (source width %d)", projectedWidth, wantWidth, sourceWidth)
		}
		done = true
		c.Terminate()
	}
	runClient(t, c, []string{"weston-terminal"}, nil, nil)
	if !done {
		t.Fatal("clamped overview projection check did not complete")
	}
}

func TestOverviewGestureSettlesToProjectedEndpoint(t *testing.T) {
	c := newNested(t)
	var pointer *fakePointer
	done := false
	t.Cleanup(func() {
		if pointer != nil {
			pointer.remove()
		}
	})
	if err := c.Post(func() {
		pointer = c.addFakePointer()
		if pointer == nil {
			t.Error("could not attach fake pointer")
			c.Terminate()
			return
		}
		pointer.swipeBeginAt(1000, 4)
		pointer.swipeUpdateAt(1100, 4, 0, -120)
		pointer.swipeEndAt(1200, false)
		if !c.model.OverviewOpen() {
			t.Error("fast opening swipe did not settle to its projected endpoint")
		}
		done = true
		c.Terminate()
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if !done {
		t.Fatal("overview gesture settling check did not complete")
	}
}

func TestOverviewZeroZoomPreservesBackdropColor(t *testing.T) {
	color := config.Color{R: 0.2, G: 0.3, B: 0.4, A: 0.8}
	want := config.Overview{Zoom: 0, BackdropColor: color}
	c := newNestedWith(t, Options{Overview: want})
	if c.overviewConfig != want {
		t.Fatalf("overview options = %+v, want %+v", c.overviewConfig, want)
	}
}

func TestOverviewProjectionSurvivesBufferCommitAndUnmap(t *testing.T) {
	c := newNested(t)

	var view *toplevelView
	var rootSurface, childSurface unsafe.Pointer
	var probe *projectionProbe
	var rootCommit, rootDestroy, childCommit, childDestroy *Listener
	var rootSubsurface, roleDestroy *Listener
	var previousChild uintptr
	var rootBufferShared, childBufferShared bool
	var childProjected, childBufferUpdated, childRemoved, projectionDestroyed bool
	var actualProjectionUpdated, actualProjectionRemoved, actualRootProjectionRemoved bool
	var actualRoleProjectionRemoved, childSurfaceAliveAtRoleDestroy, childSurfaceDestroyed bool
	var childUnmapListenerOwned bool
	var initialSourceBuffer uintptr
	var childHasCurrentBuffer bool
	var rootSubsurfaceCount int
	var rootCommitCount, childCommitCount int
	var latestStats [4]uintptr
	clientReturned := make(chan struct{})
	rootDestroyed := make(chan struct{})
	abort := make(chan struct{})
	t.Cleanup(func() {
		close(abort)
		if probe != nil {
			probe.destroy()
			probe.free()
		}
	})

	c.viewMapped = func(mapped *toplevelView) {
		if view != nil {
			return
		}
		view = mapped
		rootSurface = viewSurface(view)
		probe = newProjectionProbe(c, view)
		if probe == nil {
			c.Terminate()
			return
		}
		first, _, buffers, lockDelta := probe.stats()
		latestStats = [4]uintptr{first, 0, uintptr(buffers), uintptr(lockDelta)}
		rootBufferShared = buffers > 0 && lockDelta > 0
		rootCommitCount = 1
		if !c.OpenOverview() {
			t.Error("could not open overview for live projection test")
		}
		if projection, ok := overviewProjectionForWindow(c, view.id); !ok || projection.BufferCount == 0 {
			t.Error("overview did not project the mapped root buffer")
		} else {
			initialSourceBuffer = projection.SourceLast
		}
		rootSubsurface = AddListener(surfaceNewSubsurfaceSignal(rootSurface), func(data unsafe.Pointer) {
			roleDestroy = AddListener(subsurfaceDestroySignal(data), func(unsafe.Pointer) {
				c.drop(roleDestroy)
				roleDestroy = nil
				childSurfaceAliveAtRoleDestroy = !childSurfaceDestroyed
				if projection, ok := overviewProjectionForWindow(c, view.id); ok {
					actualRoleProjectionRemoved = projection.BufferCount == 1
				}
			})
			c.keep(roleDestroy)
		})
		c.keep(rootSubsurface)

		rootCommit = AddListener(surfaceCommitSignal(rootSurface), func(unsafe.Pointer) {
			_ = c.Post(func() {
				if listeners := view.overviewSurfaces[childSurface]; listeners != nil && listeners.unmap != nil {
					_, childUnmapListenerOwned = c.listeners[listeners.unmap]
				}
				if probe == nil {
					return
				}
				probe.refreshSource()
				first, _, buffers, lockDelta := probe.stats()
				latestStats = [4]uintptr{first, 0, uintptr(buffers), uintptr(lockDelta)}
				rootCommitCount++
				rootBufferShared = rootBufferShared || (buffers > 0 && lockDelta > 0)
			})
		})
		c.keep(rootCommit)
		rootDestroy = AddListener(surfaceDestroySignal(rootSurface), func(unsafe.Pointer) {
			if rootSubsurface != nil {
				c.drop(rootSubsurface)
				rootSubsurface = nil
			}
			if rootCommit != nil {
				c.drop(rootCommit)
				rootCommit = nil
			}
			c.drop(rootDestroy)
			rootDestroy = nil
			_ = c.Post(func() {
				if probe != nil {
					projectionDestroyed = probe.destroy()
				}
				_, actualRootProjectionRemoved = overviewProjectionForWindow(c, view.id)
				close(rootDestroyed)
			})
		})
		c.keep(rootDestroy)
	}

	surfaceListener := AddListener(c.surfaceCreatedSignal(), func(data unsafe.Pointer) {
		surface := data
		if view == nil || surface == rootSurface || childSurface != nil {
			return
		}
		childSurface = surface
		childCommit = AddListener(surfaceCommitSignal(surface), func(unsafe.Pointer) {
			// Capture the source state while the commit signal owns the current
			// surface state. The client can destroy the child before Post runs.
			currentBuffer, _ := surfaceSubsurfaceState(surface)
			childHasCurrentBuffer = childHasCurrentBuffer || currentBuffer != 0
			_ = c.Post(func() {
				if probe == nil {
					return
				}
				probe.refreshSource()
				first, last, buffers, lockDelta := probe.stats()
				_, children := surfaceSubsurfaceState(rootSurface)
				rootSubsurfaceCount = max(rootSubsurfaceCount, children)
				latestStats = [4]uintptr{first, last, uintptr(buffers), uintptr(lockDelta)}
				childCommitCount++
				childBufferShared = childBufferShared || (buffers >= 2 && lockDelta > 0)
				childProjected = childProjected || (buffers >= 2 && first != 0 && last != 0)
				if previousChild != 0 && last != previousChild {
					childBufferUpdated = true
					if projection, ok := overviewProjectionForWindow(c, view.id); ok &&
						projection.BufferCount >= 2 && projection.SourceLast == last {
						actualProjectionUpdated = true
					}
				}
				previousChild = last
			})
		})
		c.keep(childCommit)
		childDestroy = AddListener(surfaceDestroySignal(surface), func(unsafe.Pointer) {
			childSurfaceDestroyed = true
			if childCommit != nil {
				c.drop(childCommit)
				childCommit = nil
			}
			c.drop(childDestroy)
			childDestroy = nil
			_ = c.Post(func() {
				if probe == nil {
					return
				}
				probe.refreshSource()
				_, _, buffers, _ := probe.stats()
				childRemoved = buffers == 1
				if projection, ok := overviewProjectionForWindow(c, view.id); ok {
					actualProjectionRemoved = projection.BufferCount == 1
				}
			})
		})
		c.keep(childDestroy)
	})
	c.keep(surfaceListener)

	var clientError error
	go func() {
		clientError = testclient.RunSubsurfaceSequence(c.SocketName(), func() {
			// A Wayland roundtrip can finish before the eventfd drains Post.
			// Sample this state before the client commits or destroys the next.
			onCompositor(t, c, func() {})
		})
		close(clientReturned)
		select {
		case <-rootDestroyed:
			c.Terminate()
		case <-abort:
		}
	}()
	timeout := time.AfterFunc(5*time.Second, c.Terminate)
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	timeout.Stop()
	select {
	case <-clientReturned:
	case <-time.After(time.Second):
		t.Fatal("Wayland subsurface test client did not return")
	}

	if clientError != nil {
		t.Fatal(clientError)
	}
	if view == nil || rootSurface == nil || childSurface == nil {
		t.Fatal("test client did not map an xdg toplevel and create its subsurface")
	}
	if !rootBufferShared || !childBufferShared {
		t.Fatalf("projection buffer references: root=%v child=%v stats=%v commits=%d/%d projected=%v current-buffer=%v root-subsurfaces=%d, want both shared", rootBufferShared, childBufferShared, latestStats, rootCommitCount, childCommitCount, childProjected, childHasCurrentBuffer, rootSubsurfaceCount)
	}
	if rootCommitCount == 0 || childCommitCount < 2 {
		t.Fatalf("surface commits: root=%d child=%d, want root and at least 2 child commits", rootCommitCount, childCommitCount)
	}
	if !childProjected || !childBufferUpdated || !actualProjectionUpdated || initialSourceBuffer == 0 {
		t.Fatalf("subsurface projection: present=%v updated=%v actual-updated=%v initial-source=%x, want live projected buffer refresh", childProjected, childBufferUpdated, actualProjectionUpdated, initialSourceBuffer)
	}
	if !childHasCurrentBuffer || rootSubsurfaceCount != 1 {
		t.Fatalf("source surface state: child buffer=%v root subsurfaces=%d, want mapped child and one attached subsurface", childHasCurrentBuffer, rootSubsurfaceCount)
	}
	if !childRemoved || !actualProjectionRemoved {
		t.Fatalf("projection retained the subsurface buffer after its wl_surface was destroyed: probe=%v actual=%v", childRemoved, actualProjectionRemoved)
	}
	if !actualRoleProjectionRemoved || !childSurfaceAliveAtRoleDestroy {
		t.Fatalf("projection after subsurface role destroy = removed %v, wl_surface alive %v, want buffer removed before surface destruction", actualRoleProjectionRemoved, childSurfaceAliveAtRoleDestroy)
	}
	if !childUnmapListenerOwned {
		t.Fatal("subsurface unmap listener is not owned by the compositor")
	}
	if !projectionDestroyed || actualRootProjectionRemoved {
		t.Fatalf("root projection teardown: probe-destroyed=%v actual-projection-present=%v", projectionDestroyed, !actualRootProjectionRemoved)
	}
}

func TestPointerGesturesAndHotCornerDriveOverviewOnCompositorThread(t *testing.T) {
	c := newNestedWith(t, Options{Gestures: config.Gestures{
		HotCorners: config.HotCorners{TopRight: true},
	}})
	output := ""
	openedByHotCorner, closedByReentry := false, false
	var pointer *fakePointer
	t.Cleanup(func() {
		if pointer != nil {
			pointer.remove()
		}
	})
	if err := c.Post(func() {
		output = c.FocusedOutputName()
		if output == "" {
			t.Error("nested compositor has no focused output")
			c.Terminate()
			return
		}
		c.model.MapWindow(1, output)
		for id := uint64(100); id < 104; id++ {
			c.model.MapWindow(id, output)
		}
		c.model.FocusWindow(1)
		before := c.model.Snapshot().Workspaces[0].ID
		beforeX := windowPlacementX(c.model.Snapshot().Windows, 1)
		pointer = c.addFakePointer()
		if pointer == nil {
			t.Error("could not attach synthetic pointer")
			c.Terminate()
			return
		}
		bounds, ok := c.outputLayoutBounds(output)
		if !ok {
			t.Error("focused output has no logical bounds")
			c.Terminate()
			return
		}
		pointer.moveTo(float64(bounds.X+bounds.Width/2), float64(bounds.Y+bounds.Height/2))
		pointer.swipeBegin(3)
		pointer.swipeUpdate(3, 16, 0)
		if got := windowPlacementX(c.model.Snapshot().Windows, 1); got == beforeX || c.model.ViewGestureWorkspace() != before {
			t.Error("three-finger horizontal swipe did not scroll the active workspace")
		}
		pointer.swipeEnd(false)
		if c.model.ViewGestureWorkspace() != 0 {
			t.Error("lifting the fingers did not let go of the view")
		}
		// Past half of Niri's 300 px a workspace, so the release switches.
		pointer.swipeBegin(3)
		pointer.swipeUpdate(3, 0, 200)
		pointer.swipeEnd(false)
		activeChanged := false
		for _, workspace := range c.model.Snapshot().Workspaces {
			activeChanged = activeChanged || (workspace.Output == output && workspace.IsActive && workspace.ID != before)
		}
		if !activeChanged {
			t.Error("three-finger vertical swipe did not switch workspace")
		}

		pointer.swipeBegin(2)
		gestureDevice := unsafe.Pointer(pointer.pointer)
		if state := c.pointerSwipeStates[gestureDevice]; state == nil || !state.forwarded {
			t.Error("unsupported two-finger swipe was not marked for forwarding")
		}
		pointer.swipeUpdate(2, 0, -50)
		pointer.swipeEnd(false)
		if _, exists := c.pointerSwipeStates[gestureDevice]; exists {
			t.Error("forwarded swipe state remained after end")
		}
		if c.model.Snapshot().OverviewOpen {
			t.Error("unsupported two-finger swipe changed overview state")
		}
		pointer.swipeBegin(4)
		pointer.swipeUpdate(4, 0, -150)
		if math.Abs(c.model.OverviewProgress()-0.5) > 1e-9 {
			t.Errorf("four-finger progress = %v, want 0.5", c.model.OverviewProgress())
		}
		pointer.swipeEnd(false)
		if !c.model.Snapshot().OverviewOpen {
			t.Error("four-finger swipe did not settle overview open")
		}
		pointer.swipeBegin(4)
		pointer.swipeUpdate(4, 0, 151)
		pointer.swipeEnd(false)
		if c.model.Snapshot().OverviewOpen {
			t.Error("four-finger swipe did not settle overview closed")
		}

		pointer.moveTo(float64(bounds.X+1), float64(bounds.Y+1))
		if c.model.Snapshot().OverviewOpen {
			t.Error("unconfigured top-left corner opened overview")
		}
		rightX := float64(bounds.X+bounds.Width) - 0.5
		pointer.moveTo(rightX, float64(bounds.Y)+0.5)
		openedByHotCorner = c.model.Snapshot().OverviewOpen
		pointer.moveTo(rightX-10, float64(bounds.Y)+10)
		pointer.moveTo(rightX, float64(bounds.Y)+0.5)
		closedByReentry = !c.model.Snapshot().OverviewOpen
		c.Terminate()
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if !openedByHotCorner || !closedByReentry {
		t.Fatalf("hot corner entry/re-entry = %v/%v, want true/true", openedByHotCorner, closedByReentry)
	}
}

func TestTiledModDragShowsInsertHintAndCommitsOnRelease(t *testing.T) {
	c := newNested(t)
	var keyboard *fakeKeyboard
	var pointer *fakePointer
	done := false
	t.Cleanup(func() {
		if keyboard != nil {
			keyboard.remove()
		}
		if pointer != nil {
			pointer.remove()
		}
	})
	c.viewMapped = func(view *toplevelView) {
		output := c.model.Snapshot().FocusedOutput
		c.model.MapWindow(900, output)
		c.model.MapWindow(901, output)
		// The two new ones scrolled it out of view.
		c.model.FocusWindow(view.id)
		c.applyWorkspaceModel()
		c.tickAnimations(time.Now().Add(time.Minute))
		keyboard, pointer = c.addFakeKeyboard(), c.addFakePointer()
		if keyboard == nil || pointer == nil {
			t.Error("could not attach fake input devices")
			c.Terminate()
			return
		}
		keyboard.key(c.modKeycode(), true)
		pointer.moveTo(c.viewCenter(view))
		pointer.button(buttonLeft, true)
		if _, ok := c.model.WindowDragState(); !ok || c.tiledMove == nil || c.tiledMove.started {
			t.Error("tiled drag did not begin in threshold recognition")
			c.Terminate()
			return
		}
		pointer.moveTo(float64(c.cursor.x+7), float64(c.cursor.y))
		if drag, _ := c.model.WindowDragState(); drag.Started {
			t.Error("tiled drag started before the eight-pixel threshold")
		}
		bounds, ok := c.outputLayoutBounds(output)
		if !ok {
			t.Error("focused output has no bounds")
			c.Terminate()
			return
		}
		pointer.moveTo(float64(bounds.X+bounds.Width-2), float64(bounds.Y+bounds.Height/2))
		drag, exists := c.model.WindowDragState()
		if !exists || !drag.Started || drag.Target == nil || c.insertHintNode == nil {
			t.Error("crossing threshold did not update insertion target and hint")
			c.Terminate()
			return
		}
		color := c.layoutOptions.InsertHint.Color
		wantColor := [4]float32{
			float32(color.R * color.A), float32(color.G * color.A),
			float32(color.B * color.A), float32(color.A),
		}
		if got := sceneRectColor(c.insertHintNode); got != wantColor {
			t.Errorf("insert hint color = %v, want premultiplied %v", got, wantColor)
		}
		pointer.button(buttonLeft, false)
		windows := c.model.Snapshot().Windows
		moved := false
		for _, window := range windows {
			if window.ID == view.id {
				moved = window.Column != 0
			}
		}
		if len(windows) < 3 || !moved {
			t.Errorf("window order after release = %+v, want dragged window %d in its target column", windows, view.id)
		}
		if c.insertHintNode != nil || c.tiledMove != nil || c.pointerGrab != nil {
			t.Error("release retained insert hint or tiled move grab")
		}
		beforeCancel := c.model.Snapshot().Windows
		beforeX, beforeY := view.treePosition()
		c.layoutOptions.InsertHint.Off = true
		pointer.moveTo(c.viewCenter(view))
		pointer.button(buttonLeft, true)
		pointer.moveTo(float64(int(c.cursor.x)+40), float64(int(c.cursor.y)+20))
		if c.insertHintNode != nil {
			t.Error("disabled insert hint created a scene rectangle")
		}
		c.cancelTiledWindowMove()
		if afterCancel := c.model.Snapshot().Windows; !sameWorkspacePlacements(afterCancel, beforeCancel) {
			t.Errorf("cancelled tiled drag changed placement: %+v, want %+v", afterCancel, beforeCancel)
		}
		if gotX, gotY := view.treePosition(); gotX != beforeX || gotY != beforeY {
			t.Errorf("scene position after drag cancellation = (%d, %d), want (%d, %d)", gotX, gotY, beforeX, beforeY)
		}
		pointer.button(buttonLeft, false)
		keyboard.key(c.modKeycode(), false)
		done = true
		c.Terminate()
	}
	runClient(t, c, []string{"weston-terminal"}, nil, nil)
	if !done {
		t.Fatal("tiled drag was not completed")
	}
}

func TestDndEdgeScrollWaitsForDwellAndStopsOnDropAndDestroy(t *testing.T) {
	c := newNestedWith(t, Options{Gestures: config.Gestures{
		DNDEdgeViewScroll: config.DNDEdgeViewScroll{TriggerWidth: 30, DelayMS: 80, MaxSpeed: 1500},
	}})
	var pointer *fakePointer
	var drag *fakeDrag
	var stayedBeforeDwell, edgeExitStopped, reentryTimerRestarted bool
	var scrolledAfterDwell, stoppedOnDrop, removedOnDestroy bool
	completed := false
	t.Cleanup(func() {
		if pointer != nil {
			pointer.remove()
		}
		if drag != nil {
			drag.destroy()
		}
	})
	if err := c.Post(func() {
		output := c.FocusedOutputName()
		for id := uint64(1000); id < 1005; id++ {
			c.model.MapWindow(id, output)
		}
		c.model.FocusWindow(1000)
		c.applyWorkspaceModel()
		before := windowPlacementX(c.model.Snapshot().Windows, 1000)
		bounds, ok := c.outputLayoutBounds(output)
		if !ok {
			t.Error("focused output has no logical bounds")
			c.Terminate()
			return
		}
		pointer = c.addFakePointer()
		if pointer == nil {
			t.Error("could not attach fake pointer")
			c.Terminate()
			return
		}
		pointer.moveTo(float64(bounds.X+bounds.Width-1), float64(bounds.Y+bounds.Height/2))
		drag = newFakeDrag(c)
		if drag == nil || c.dndScroll == nil || c.dndScroll.timer == nil {
			t.Error("client drag did not start edge dwell timer")
			c.Terminate()
			return
		}
		time.AfterFunc(30*time.Millisecond, func() {
			_ = c.Post(func() {
				stayedBeforeDwell = windowPlacementX(c.model.Snapshot().Windows, 1000) == before
			})
		})
		time.AfterFunc(40*time.Millisecond, func() {
			_ = c.Post(func() {
				pointer.moveTo(float64(bounds.X+bounds.Width/2), float64(bounds.Y+bounds.Height/2))
				drag.motion()
				edgeExitStopped = c.dndScroll != nil && c.dndScroll.direction == 0 && c.dndScroll.timer == nil
				pointer.moveTo(float64(bounds.X+bounds.Width-1), float64(bounds.Y+bounds.Height/2))
				drag.motion()
				reentryTimerRestarted = c.dndScroll != nil && c.dndScroll.direction == 1 && c.dndScroll.timer != nil
			})
		})
		time.AfterFunc(180*time.Millisecond, func() {
			_ = c.Post(func() {
				scrolledAfterDwell = windowPlacementX(c.model.Snapshot().Windows, 1000) != before
				drag.drop()
				stoppedOnDrop = c.dndScroll != nil && c.dndScroll.direction == 0 && c.dndScroll.timer == nil
				drag.destroy()
				removedOnDestroy = c.dndScroll == nil
				completed = true
				c.Terminate()
			})
		})
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if !completed || !stayedBeforeDwell || !edgeExitStopped || !reentryTimerRestarted ||
		!scrolledAfterDwell || !stoppedOnDrop || !removedOnDestroy {
		t.Fatalf("DND edge scroll checks = completed %v, pre-dwell %v, exit %v, re-entry %v, post-dwell %v, drop %v, destroy %v",
			completed, stayedBeforeDwell, edgeExitStopped, reentryTimerRestarted,
			scrolledAfterDwell, stoppedOnDrop, removedOnDestroy)
	}
}

func TestDndEdgeScrollTargetsWorkspaceUnderPointerInOverview(t *testing.T) {
	c := newNestedWith(t, Options{Gestures: config.Gestures{
		DNDEdgeViewScroll: config.DNDEdgeViewScroll{TriggerWidth: 30, DelayMS: 20, MaxSpeed: 1500},
	}})
	var pointer *fakePointer
	var drag *fakeDrag
	var completed, selectedTarget, targetScrolled, activeStayed bool
	var activeBefore, targetBefore, activeAfter, targetAfter int
	t.Cleanup(func() {
		if pointer != nil {
			pointer.remove()
		}
		if drag != nil {
			drag.destroy()
		}
	})
	setup := func() {
		output := c.FocusedOutputName()
		for id := uint64(1000); id < 1005; id++ {
			c.model.MapWindow(id, output)
		}
		var activeID uint64
		var targetID uint64
		for _, workspace := range c.model.Snapshot().Workspaces {
			if workspace.Output != output {
				continue
			}
			if workspace.IsActive {
				activeID = workspace.ID
			} else if targetID == 0 && len(workspace.WindowIDs) == 0 {
				targetID = workspace.ID
			}
		}
		if activeID == 0 || targetID == 0 {
			t.Error("could not find an active and trailing workspace")
			c.Terminate()
			return
		}
		for id := uint64(2000); id < 2005; id++ {
			if !c.model.MapWindowToWorkspace(id, targetID) {
				t.Errorf("could not map window %d to target workspace %d", id, targetID)
				c.Terminate()
				return
			}
		}
		if !c.model.FocusWorkspaceID(activeID) {
			t.Error("could not restore active workspace")
			c.Terminate()
			return
		}
		c.applyWorkspaceModel()
		activeBefore = windowPlacementX(c.model.Snapshot().Windows, 1000)
		targetBefore = windowPlacementX(c.model.Snapshot().Windows, 2000)
		if !c.OpenOverview() {
			t.Error("could not open overview")
			c.Terminate()
			return
		}
		frame, ok := c.model.OverviewFrame(output, c.overviewConfig.Zoom)
		if !ok {
			t.Error("could not build overview frame")
			c.Terminate()
			return
		}
		var target wm.OverviewWorkspace
		for _, workspace := range frame.Workspaces {
			if workspace.ID == targetID {
				target = workspace
			}
		}
		bounds := frame.Output
		rowTop, rowBottom := max(bounds.Y, target.Bounds.Y), min(bounds.Y+bounds.Height, target.Bounds.Y+target.Bounds.Height)
		if target.ID == 0 || rowBottom <= rowTop {
			t.Error("target workspace is not visible in overview")
			c.Terminate()
			return
		}
		pointer = c.addFakePointer()
		if pointer == nil {
			t.Error("could not attach fake pointer")
			c.Terminate()
			return
		}
		pointer.moveTo(float64(bounds.X+bounds.Width-1), float64(rowTop+(rowBottom-rowTop)/2))
		drag = newFakeDrag(c)
		if drag == nil || c.dndScroll == nil {
			t.Error("client drag did not start")
			c.Terminate()
			return
		}
		selectedTarget = c.dndScroll.workspaceID == targetID
		time.AfterFunc(250*time.Millisecond, func() {
			_ = c.Post(func() {
				windows := c.model.Snapshot().Windows
				activeAfter = windowPlacementX(windows, 1000)
				targetAfter = windowPlacementX(windows, 2000)
				targetScrolled = targetAfter != targetBefore
				activeStayed = activeAfter == activeBefore
				drag.drop()
				drag.destroy()
				completed = true
				c.Terminate()
			})
		})
	}
	if err := c.Post(func() {
		time.AfterFunc(250*time.Millisecond, func() { _ = c.Post(setup) })
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if !completed || !selectedTarget || !targetScrolled || !activeStayed {
		t.Fatalf("overview DND target = selected %v, target scroll %d→%d, active scroll %d→%d, completed %v",
			selectedTarget, targetBefore, targetAfter, activeBefore, activeAfter, completed)
	}
}

func windowPlacementX(windows []wm.WindowSnapshot, id uint64) int {
	for _, window := range windows {
		if window.ID == id {
			return window.Tile.X
		}
	}
	return 0
}

func overviewProjectionForWindow(c *Compositor, id uint64) (overviewProjection, bool) {
	for _, projection := range c.overviewProjections {
		if projection.WindowID == id {
			return projection, true
		}
	}
	return overviewProjection{}, false
}

func sameWorkspacePlacements(left, right []wm.WindowSnapshot) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index].ID != right[index].ID || left[index].WorkspaceID != right[index].WorkspaceID || left[index].Tile != right[index].Tile {
			return false
		}
	}
	return true
}

// TestOverviewWheelSwitchesWorkspaceUnderPointer: Niri's built-in overview
// wheel binds. A plain wheel switches the workspace of the output under the
// pointer, at most once per 50 ms; Shift+wheel and a horizontal wheel move
// the column focus of the workspace under it. None of it reaches a client.
func TestOverviewWheelSwitchesWorkspaceUnderPointer(t *testing.T) {
	pointerBindHarness(t, "binds {}\n", func(c *Compositor, client *testclient.ToplevelClient,
		pointer *fakePointer, keyboard *fakeKeyboard, view *toplevelView) {
		axes := func() int {
			if err := client.SyncInput(); err != nil {
				t.Error(err)
			}
			return client.InputEvents().PointerAxes
		}
		// Cooldowns run on the bind clock; step it with each wheel event.
		var clock time.Duration
		wheel := func(ms uint32, horizontal bool, v120 int32) {
			clock = time.Duration(ms) * time.Millisecond
			pointer.wheelAt(ms, horizontal, v120)
		}
		before := axes()
		var first uint64
		onCompositor(t, c, func() {
			c.pointerBinds.now = func() time.Duration { return clock }
			output := c.FocusedOutputName()
			first = focusedWorkspaceID(c)
			var next uint64
			for _, workspace := range c.model.Snapshot().Workspaces {
				if workspace.Output == output && !workspace.IsActive && len(workspace.WindowIDs) == 0 {
					next = workspace.ID
				}
			}
			if next == 0 || !c.model.MapWindowToWorkspace(2000, next) || !c.model.FocusWorkspaceID(first) ||
				!c.model.MapWindow(1000, output) {
				t.Error("could not set up a second column and a second workspace")
				return
			}
			c.applyWorkspaceModel()
			if !c.OpenOverview() {
				t.Error("could not open the overview")
				return
			}
			frame, ok := c.model.OverviewFrame(output, c.model.OverviewZoom(c.overviewConfig.Zoom))
			var row layout.Bounds
			for _, workspace := range frame.Workspaces {
				if workspace.ID == first {
					row = workspace.Bounds
				}
			}
			if !ok || row.Height <= 0 {
				t.Error("the active workspace has no overview row")
				return
			}
			// The backdrop at the row's left edge: Niri's extended bounds.
			pointer.moveTo(float64(frame.Output.X+5), float64(row.Y+row.Height/2))
			activeWindow := func() uint64 {
				id, _ := c.model.ActiveWindow()
				return id
			}
			if activeWindow() != 1000 {
				t.Errorf("active window %d before the wheel, want the new column 1000", activeWindow())
				return
			}
			keyboard.key(keyLeftShift, true)
			wheel(1000, false, -120)
			keyboard.key(keyLeftShift, false)
			if activeWindow() == 1000 {
				t.Error("Shift+wheel up in the overview did not focus the previous column")
			}
			wheel(1010, true, 120)
			if activeWindow() != 1000 {
				t.Error("a horizontal wheel right in the overview did not focus the next column")
			}
			wheel(1020, true, -120)
			wheel(1030, true, 120)
			wheel(1040, true, -120)
			if activeWindow() == 1000 {
				t.Error("a horizontal wheel 20 ms after the last one did not run; it has no cooldown in Niri")
			}
			wheel(2000, false, 120)
			second := focusedWorkspaceID(c)
			if second == first {
				t.Error("a wheel down in the overview did not switch the workspace")
			}
			wheel(2030, false, 120)
			if focusedWorkspaceID(c) != second {
				t.Error("a wheel down 30 ms after the last one ran inside Niri's 50 ms cooldown")
			}
			wheel(2100, false, 120)
			if focusedWorkspaceID(c) == second {
				t.Error("a wheel down 100 ms after the last one did not run")
			}
			c.CloseOverview()
			c.model.FocusWorkspaceID(first)
			c.applyWorkspaceModel()
		})
		if got := axes(); got != before {
			t.Errorf("the client got %d axis events from overview wheels, want 0", got-before)
		}
		onCompositor(t, c, func() {
			pointer.moveTo(c.viewCenter(view))
			wheel(3000, false, 120)
		})
		if got := axes(); got == before {
			t.Error("with the overview closed, a plain wheel never reached the window")
		}
	})
}

// TestOverviewTouchpadScrollSwipes: in the overview Niri makes a plain
// touchpad or continuous scroll a swipe. A horizontal one moves the hovered
// row's view; a vertical one moves the workspaces with the fingers and, at
// libinput's scroll stop, switches to the workspace its momentum reaches.
// With a modifier held it is no gesture, and no scroll reaches a window.
func TestOverviewTouchpadScrollSwipes(t *testing.T) {
	pointerBindHarness(t, "binds {}\n", func(c *Compositor, client *testclient.ToplevelClient,
		pointer *fakePointer, keyboard *fakeKeyboard, _ *toplevelView) {
		axes := func() int {
			if err := client.SyncInput(); err != nil {
				t.Error(err)
			}
			return client.InputEvents().PointerAxes
		}
		before := axes()
		var first uint64
		onCompositor(t, c, func() {
			output := c.FocusedOutputName()
			first = focusedWorkspaceID(c)
			var next uint64
			for _, workspace := range c.model.Snapshot().Workspaces {
				if workspace.Output == output && !workspace.IsActive && len(workspace.WindowIDs) == 0 {
					next = workspace.ID
				}
			}
			if next == 0 || !c.model.MapWindowToWorkspace(2000, next) || !c.model.FocusWorkspaceID(first) {
				t.Error("could not set up a second workspace")
				return
			}
			// Columns wider than the output, so the view has room to scroll.
			for id := uint64(1000); id < 1004; id++ {
				if !c.model.MapWindow(id, output) {
					t.Error("could not map more columns")
					return
				}
			}
			c.applyWorkspaceModel()
			if !c.OpenOverview() {
				t.Error("could not open the overview")
				return
			}
			frame, ok := c.model.OverviewFrame(output, c.model.OverviewZoom(c.overviewConfig.Zoom))
			var row layout.Bounds
			for _, workspace := range frame.Workspaces {
				if workspace.ID == first {
					row = workspace.Bounds
				}
			}
			if !ok || row.Height <= 0 {
				t.Error("the active workspace has no overview row")
				return
			}
			pointer.moveTo(float64(frame.Output.X+5), float64(row.Y+row.Height/2))

			t.Logf("overview scroll fixture: modifiers=%#x overview-open=%t progress=%.3f output=%q hovered-workspace=%d active-workspace=%d", c.activeBindModifiers(), c.model.OverviewOpen(), c.model.OverviewProgress(), output, c.workspaceUnderGesture(output), focusedWorkspaceID(c))
			startX := windowPlacementX(c.model.Snapshot().Windows, 1003)
			pointer.fingerScrollAt(1000, true, -10)
			pointer.fingerScrollAt(1010, true, -10)
			if windowPlacementX(c.model.Snapshot().Windows, 1003) == startX || focusedWorkspaceID(c) != first {
				t.Error("a horizontal touchpad scroll did not move the hovered row's view, or switched the workspace")
			}
			pointer.fingerScrollAt(1020, true, 0)
			if c.model.ViewGestureWorkspace() != 0 || focusedWorkspaceID(c) != first {
				t.Error("the scroll stop did not let go of the view, or switched the workspace")
			}

			pointer.fingerScrollAt(1100, false, 10)
			pointer.fingerScrollAt(1110, false, 10)
			if offset, ok := c.model.WorkspaceRenderOffset(output); !ok || offset <= 0 || focusedWorkspaceID(c) != first {
				t.Errorf("a vertical touchpad scroll: offset %v (%v), switched %v; want the rows following, unswitched",
					offset, ok, focusedWorkspaceID(c) != first)
			}
			// Most of a workspace, held still before the scroll stop: no
			// momentum, so the switch is to the nearest workspace.
			pointer.fingerScrollAt(1120, false, 200)
			pointer.fingerScrollAt(2000, false, 0)
			second := focusedWorkspaceID(c)
			if second == first {
				t.Error("a vertical touchpad scroll did not switch the workspace at the scroll stop")
			}
			pointer.continuousScrollAt(2100, 10)
			pointer.continuousScrollAt(2110, 200)
			pointer.continuousScrollAt(3000, 0)
			third := focusedWorkspaceID(c)
			if third == second {
				t.Error("a continuous scroll after the scroll stop did not switch the workspace again")
			}

			keyboard.key(keyLeftShift, true)
			pointer.fingerScrollAt(3100, false, -10)
			pointer.fingerScrollAt(3110, false, -10)
			pointer.fingerScrollAt(3120, false, 0)
			keyboard.key(keyLeftShift, false)
			if focusedWorkspaceID(c) != third {
				t.Error("a touchpad scroll with Shift held ran the overview gesture")
			}
			c.CloseOverview()
			c.model.FocusWorkspaceID(first)
			c.applyWorkspaceModel()
		})
		if got := axes(); got != before {
			t.Errorf("the window got %d axis events from overview touchpad scrolls, want 0", got-before)
		}
	})
}

// TestOverviewWheelOverTopLayerReachesTheLayer: in the overview Niri keeps a
// top layer surface, such as a bar, live: a scroll or a click over it is the
// surface's, not the overview's.
func TestOverviewWheelOverTopLayerReachesTheLayer(t *testing.T) {
	dir := t.TempDir()
	barConfig := filepath.Join(dir, "config.jsonc")
	style := filepath.Join(dir, "style.css")
	if err := os.WriteFile(barConfig, []byte(`{"layer":"top","position":"top","height":30,`+
		`"modules-left":[],"modules-center":[],"modules-right":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(style, []byte("* { min-height: 0; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := newNested(t)
	var pointer *fakePointer
	t.Cleanup(func() {
		if pointer != nil {
			pointer.remove()
		}
	})
	var scrolled, clicked, sent atomic.Bool
	var first, after uint64
	var stillOpen bool
	// The pointer exists before waybar starts, so the bar binds a wl_pointer
	// before the overview scroll is sent.
	if err := c.Post(func() { pointer = c.addFakePointer() }); err != nil {
		t.Fatal(err)
	}
	go func() {
		deadline := time.Now().Add(9 * time.Second)
		for time.Now().Before(deadline) && !sent.Load() {
			_ = c.Post(func() {
				bar := mappedOn(c.layerPlacements(), layerTop)
				if bar == nil || sent.Load() {
					return
				}
				output := c.FocusedOutputName()
				first = focusedWorkspaceID(c)
				if !c.model.MapWindow(1000, output) {
					t.Error("could not map a window to make a second workspace")
				}
				c.model.FocusWorkspaceID(first)
				c.applyWorkspaceModel()
				if !c.OpenOverview() {
					t.Error("could not open the overview")
				}
				pointer.moveTo(float64(bar.box.x+bar.box.w/2), float64(bar.box.y+bar.box.h/2))
				pointer.wheelAt(1000, false, 120)
				pointer.wheelAt(1200, false, 120)
				after = focusedWorkspaceID(c)
				pointer.button(buttonLeft, true)
				pointer.button(buttonLeft, false)
				stillOpen = c.model.OverviewOpen()
				sent.Store(true)
			})
			time.Sleep(20 * time.Millisecond)
		}
	}()
	lines := runClientWithTimeout(t, c, []string{"waybar", "-c", barConfig, "-s", style}, []string{"WAYLAND_DEBUG=client"},
		func(line string) bool {
			if strings.Contains(line, "wl_pointer#") && strings.Contains(line, ".axis(") {
				scrolled.Store(true)
			}
			if strings.Contains(line, "wl_pointer#") && strings.Contains(line, ".button(") {
				clicked.Store(true)
			}
			return scrolled.Load() && clicked.Load()
		}, 10*time.Second)
	if !sent.Load() {
		t.Fatalf("waybar never mapped a top layer surface; it said:\n%s", strings.Join(lines[max(0, len(lines)-20):], "\n"))
	}
	if after != first {
		t.Error("a wheel over the bar in the overview switched the workspace")
	}
	if !scrolled.Load() {
		t.Error("a wheel over the bar in the overview never reached the bar")
	}
	if !clicked.Load() || !stillOpen {
		t.Errorf("a click over the bar in the overview: bar got it %v, overview still open %v; want both",
			clicked.Load(), stillOpen)
	}
}

// TestOverviewLayerPopupTakesThePointer: a bar's menu is an xdg popup of its
// layer surface, and in the overview it is as live as the bar (Niri's
// find_root_shell_surface): a wheel and a click over it are the popup's, and
// the click gives the bar its on-demand keyboard focus.
func TestOverviewLayerPopupTakesThePointer(t *testing.T) {
	c := newNested(t)
	watchdog := time.AfterFunc(15*time.Second, c.Terminate)
	t.Cleanup(func() { watchdog.Stop() })
	go func() {
		defer c.Terminate()
		var pointer *fakePointer
		// The pointer exists before the client starts, so it binds a wl_pointer.
		onCompositor(t, c, func() { pointer = c.addFakePointer() })
		defer onCompositor(t, c, func() { pointer.remove() })
		client, err := testclient.StartLayerPopupClient(c.SocketName())
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		var first uint64
		var bar *layerSurface
		onCompositor(t, c, func() {
			placed := mappedOn(c.layerPlacements(), layerTop)
			if placed == nil {
				t.Error("the bar never mapped on the top layer")
				return
			}
			output := c.FocusedOutputName()
			first = focusedWorkspaceID(c)
			if !c.model.MapWindow(1000, output) || !c.model.FocusWorkspaceID(first) {
				t.Error("could not map a window to make a second workspace")
				return
			}
			c.applyWorkspaceModel()
			if !c.OpenOverview() {
				t.Error("could not open the overview")
				return
			}
			// The popup hangs 120x80 from the bar's bottom-left corner.
			x, y := float64(placed.box.x+60), float64(placed.box.y+placed.box.h+40)
			surface, _, _ := c.surfaceAt(x, y)
			bar = c.layerSurfaceForSurface(surface)
			if surface == nil || bar == nil || unsafe.Pointer(surface) == unsafe.Pointer(bar.surface.surface) {
				t.Errorf("the surface under the popup's place is not a popup of the bar (layer found %v)", bar != nil)
				return
			}
			pointer.moveTo(x, y)
		})
		if t.Failed() {
			return
		}
		if !client.WaitPopupEnter(2 * time.Second) {
			t.Error("the pointer never entered the bar's popup in the overview")
			return
		}
		var after uint64
		var stillOpen bool
		var focused *layerSurface
		onCompositor(t, c, func() {
			pointer.wheelAt(1000, false, 120)
			pointer.button(buttonLeft, true)
			pointer.button(buttonLeft, false)
			after = focusedWorkspaceID(c)
			stillOpen = c.model.OverviewOpen()
			focused = c.onDemandLayerFocus
			c.CloseOverview()
		})
		if err := client.Sync(); err != nil {
			t.Error(err)
			return
		}
		if got := client.PopupInput(); got.Axes == 0 || got.Buttons != 2 {
			t.Errorf("the popup got %d axis and %d button events, want some and 2", got.Axes, got.Buttons)
		}
		if after != first {
			t.Error("a wheel over the popup in the overview switched the workspace")
		}
		if !stillOpen {
			t.Error("a click on the popup closed the overview")
		}
		if focused != bar {
			t.Error("a click on the popup did not give its on-demand bar the keyboard")
		}
	}()
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
}

// TestOverviewHeldButtonKeepsWindowsUnfocused: a button held on the overview
// backdrop must not carry the pointer into a window the overview covers,
// even one that had the pointer when the overview opened from a key.
func TestOverviewHeldButtonKeepsWindowsUnfocused(t *testing.T) {
	pointerBindHarness(t, "binds {}\n", func(c *Compositor, _ *testclient.ToplevelClient,
		pointer *fakePointer, _ *fakeKeyboard, view *toplevelView) {
		onCompositor(t, c, func() {
			if c.userPointerFocus() == nil {
				t.Error("the window lost the pointer before the overview opened")
				return
			}
			if !c.OpenOverview() {
				t.Error("could not open the overview")
				return
			}
			x, y := c.viewCenter(view)
			pointer.button(buttonRight, true)
			pointer.moveTo(x+5, y+5)
			focus := c.userPointerFocus()
			pointer.button(buttonRight, false)
			c.CloseOverview()
			if focus != nil {
				t.Error("a button held in the overview left the pointer on a window under it")
			}
		})
	})
}
