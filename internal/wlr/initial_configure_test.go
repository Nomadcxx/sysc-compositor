package wlr

import (
	"os/exec"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

// TestInitialConfigureCarriesTheTileSize: the first configure has the size the
// layout gives the window once it maps, and bounds of the working area less the
// gaps and the border. A fixed-height rule leaves the width to the client.
// A toplevel that unmaps gets another when it comes back.
func TestInitialConfigureCarriesTheTileSize(t *testing.T) {
	border := config.FocusRing{Width: 4}
	c := newNestedWith(t, Options{Layout: &LayoutOptions{Gaps: 16, ColumnWidthProportion: 0.5, Border: border}})
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		client := startIdentified(t, c, "first.configure")
		if client == nil {
			return
		}
		defer client.Close()
		// Unmapping discards the app ID, so the view is looked up only once.
		var view *toplevelView
		onCompositor(t, c, func() { view = c.viewByAppID("first.configure") })
		if view == nil {
			t.Error("the client has no view")
			return
		}
		check := func(step string) {
			t.Helper()
			width, height := client.FirstConfigure()
			onCompositor(t, c, func() {
				window, ok := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
				if !ok {
					t.Errorf("%s: the window is not mapped", step)
					return
				}
				if width != window.Tile.Width-8 || height != window.Tile.Height-8 {
					t.Errorf("%s: first configure %dx%d, want the tile %dx%d less the border",
						step, width, height, window.Tile.Width, window.Tile.Height)
				}
				area := c.workspaceBounds(window.Output)
				bounds := view.toplevel.scheduled.bounds
				if int(bounds.width) != area.Width-40 || int(bounds.height) != area.Height-40 {
					t.Errorf("%s: bounds %dx%d, want %dx%d", step, bounds.width, bounds.height, area.Width-40, area.Height-40)
				}
			})
		}
		check("map")
		if err := client.Remap(); err != nil {
			t.Error(err)
			return
		}
		check("remap")
		height := 150
		onCompositor(t, c, func() {
			c.windowRules = []config.WindowRule{{MinHeight: &height, MaxHeight: &height}}
		})
		if err := client.Remap(); err != nil {
			t.Error(err)
			return
		}
		if width, got := client.FirstConfigure(); width != 0 || got != height {
			t.Errorf("fixed-height window configured %dx%d, want 0x%d", width, got, height)
		}
	})
}

// TestEmptyDefaultColumnWidthOpensAtTheWindowsOwn: with an empty
// default-column-width in the layout a tiled client is asked for no width, and
// its tile is as wide as it chose to be, with room for the border.
func TestEmptyDefaultColumnWidthOpensAtTheWindowsOwn(t *testing.T) {
	border := config.FocusRing{Width: 4}
	c := newNestedWith(t, Options{Layout: &LayoutOptions{
		Gaps: 16, ColumnWidthProportion: 0.5, WindowsChooseWidth: true, Border: border,
	}})
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		client := startIdentified(t, c, "own.width")
		if client == nil {
			return
		}
		defer client.Close()
		width, _ := client.FirstConfigure()
		onCompositor(t, c, func() {
			view := c.viewByAppID("own.width")
			if view == nil {
				t.Error("the client has no view")
				return
			}
			window, _ := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
			if own := view.geometry().w; width != 0 || window.Tile.Width != own+8 {
				t.Errorf("configured %d wide, tile %d for a window of %d, want 0 and the window with its border",
					width, window.Tile.Width, own)
			}
		})
	})
}

// TestRuleColumnWidthLeavesRoomForTheGaps: a rule's proportional width is a
// share of the space between the gaps, as the layout's is, so two halves fit
// side by side. The client is asked for it in its first configure.
func TestRuleColumnWidthLeavesRoomForTheGaps(t *testing.T) {
	c := newNestedWith(t, Options{Layout: &LayoutOptions{
		Gaps: 16, ColumnWidthProportion: 0.3, Border: config.FocusRing{Off: true},
	}, WindowRules: []config.WindowRule{{
		DefaultColumnWidth: &config.PresetSize{Value: 0.5},
	}}})
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		client := startIdentified(t, c, "half")
		if client == nil {
			return
		}
		defer client.Close()
		configured, _ := client.FirstConfigure()
		onCompositor(t, c, func() {
			view := c.viewByAppID("half")
			if view == nil {
				t.Error("the client has no view")
				return
			}
			window, _ := findWindowSnapshot(c.WorkspaceSnapshot().Windows, view.id)
			want := layout.ColumnWidthPixels(c.workspaceBounds(window.Output).Width, 16, 0.5)
			if window.Tile.Width != want || configured != want {
				t.Errorf("tile %d wide, configured %d, want %d", window.Tile.Width, configured, want)
			}
		})
	})
}

// TestFloatingOpenSizeLeavesTheClientFree: a floating window chooses its size
// unless a rule sets it or its limits allow only one.
func TestFloatingOpenSizeLeavesTheClientFree(t *testing.T) {
	area := layout.Bounds{Width: 1000, Height: 800}
	half := config.WindowRuleResult{DefaultColumnWidth: &config.PresetSize{Value: 0.5}}
	for _, tc := range []struct {
		name                   string
		rules                  config.WindowRuleResult
		minW, maxW, minH, maxH int
		width, height          int
	}{
		{name: "no limits"},
		{name: "resizable", minW: 100, maxW: 300, minH: 100, maxH: 300},
		{name: "fixed", minW: 300, maxW: 300, minH: 200, maxH: 200, width: 300, height: 200},
		{name: "rule", rules: half, width: 500},
		{name: "rule over the maximum", rules: half, maxW: 400, width: 400},
	} {
		width, height := floatingOpenSize(tc.rules, area, tc.minW, tc.maxW, tc.minH, tc.maxH)
		if width != tc.width || height != tc.height {
			t.Errorf("%s: %dx%d, want %dx%d", tc.name, width, height, tc.width, tc.height)
		}
	}
}
