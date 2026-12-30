// Package config reads niri's KDL config (KDL v1, as niri 26.04's knuffel
// parses it). The sections built so far are decoded; every other section
// niri knows is accepted and not applied yet; a node niri does not know is an
// error, as it is in niri.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/mazznoer/csscolorparser"
	"github.com/sblinch/kdl-go"
	"github.com/sblinch/kdl-go/document"
)

// Config is the part of niri's config the compositor applies.
type Config struct {
	SpawnAtStartup   [][]string
	SpawnShAtStartup []string
	Warnings         []string
	NiriCommandBinds []string
	// Environment is applied to spawned commands; a nil value unsets.
	Environment  map[string]*string
	Keyboard     Keyboard
	Input        Input
	Layout       Layout
	Overview     Overview
	Gestures     Gestures
	SwitchEvents SwitchEvents
	Cursor       Cursor
	Binds        []Binding
	// Modes are the binds of each key mode, which stand in for Binds while
	// switch-mode has it on.
	Modes map[string][]Binding
	// OverlayBinds is every bind in order, applied here or not, as the
	// hotkey overlay lists them; HotkeyOverlay is its section.
	OverlayBinds       []OverlayBind
	HotkeyOverlay      HotkeyOverlay
	ConfigNotification ConfigNotification
	RecentWindows      RecentWindows
	Workspaces         []WorkspaceConfig
	Outputs            []OutputConfig // in file order; FindOutput takes the first match
	WindowRules        []WindowRule
	Scratchpads        []Scratchpad
	LayerRules         []LayerRule
	Animations         Animations
	Blur               Blur
	Debug              Debug
	PreferNoCSD        bool
	// DisablePrimarySelection is clipboard.disable-primary.
	DisablePrimarySelection bool
	XwaylandSatellite       XwaylandSatellite
	// ScreenshotPath is the strftime pattern screenshots are written to; nil
	// (`screenshot-path null`) keeps them in the clipboard only.
	ScreenshotPath *string

	// sawMRUBinds is set once a recent-windows binds block has replaced the
	// default switcher binds.
	sawMRUBinds bool
}

// DefaultScreenshotPath is Niri 26.04's (niri-config/src/misc.rs).
const DefaultScreenshotPath = "~/Pictures/Screenshots/Screenshot from %Y-%m-%d %H-%M-%S.png"

// Blur is the top-level blur section: how ext-background-effect frost is
// drawn. A later section, or one in an include, changes only the fields it
// names, as Niri merges blur parts.
type Blur struct {
	Off        bool
	Passes     int
	Offset     float64
	Noise      float64
	Saturation float64
}

// defaultBlur is Niri 26.04's (niri-config/src/appearance.rs).
func defaultBlur() Blur {
	return Blur{Passes: 3, Offset: 3, Noise: 0.02, Saturation: 1.5}
}

// LoadResult returns the decoded config and paths that can trigger a reload.
// Sources includes missing optional paths so creating one can repair a config.
type LoadResult struct {
	Root    string
	Config  *Config
	Sources []string
}

type Input struct {
	Pointers
	WorkspaceAutoBackAndForth bool
	DisablePowerKeyHandling   bool
	// FocusFollowsMouse and WarpMouseToFocus are nil when they are off.
	FocusFollowsMouse    *FocusFollowsMouse
	WarpMouseToFocus     *WarpMouseToFocus
	ModKey, ModKeyNested string
	Tablet               Tablet
	Touch                Touch
}

// FocusFollowsMouse is input.focus-follows-mouse. MaxScrollAmount is the part
// of the working area the view may scroll to show the window, nil for any.
type FocusFollowsMouse struct{ MaxScrollAmount *float64 }

// WarpMouseToFocus is input.warp-mouse-to-focus. Mode is empty, "center-xy" or
// "center-xy-always".
type WarpMouseToFocus struct{ Mode string }

// Tablet is input.tablet, Niri's niri-config/src/input.rs Tablet.
type Tablet struct {
	Off                bool
	MapToOutput        string
	MapToFocusedOutput bool
	LeftHanded         bool
	CalibrationMatrix  *CalibrationMatrix
}

// CalibrationMatrix is the first two rows of the 3x3 matrix libinput applies
// to a device's positions. A nil one is the device's default.
type CalibrationMatrix [6]float32

// Touch is input.touch, Niri's niri-config/src/input.rs Touch. Niri has no
// map-to-focused-output for touch: a touchscreen is bound to one output.
type Touch struct {
	Off               bool
	MapToOutput       string
	CalibrationMatrix *CalibrationMatrix
}

type SwitchEvents struct {
	LidOpen, LidClose, TabletModeOn, TabletModeOff []string
}

type Layout struct {
	Gaps                  float64
	ColumnWidthProportion float64
	FixedColumnWidth      int
	// WindowsChooseWidth is an empty default-column-width block: a new
	// window opens at its own width.
	WindowsChooseWidth   bool
	PresetColumnWidths   []PresetSize
	PresetWindowHeights  []PresetSize
	DefaultColumnDisplay ColumnDisplay
	CenterFocusedColumn  CenterFocusedColumn
	Mode                 layout.Mode
	// MasterWidth is the master column's share of the width.
	MasterWidth float64
	// AlwaysCenterSingleColumn centers a lone column whatever
	// CenterFocusedColumn says.
	AlwaysCenterSingleColumn bool
	// EmptyWorkspaceAboveFirst keeps an empty workspace above the first one
	// of every output.
	EmptyWorkspaceAboveFirst bool
	Struts                   Struts
	InsertHint               InsertHint
	FocusRing                FocusRing
	Border                   FocusRing
	Shadow                   Shadow
	TabIndicator             TabIndicator
	// BackgroundColor fills each output below its background layer surfaces.
	// sysc defaults to black where Niri uses 25% grey (sysc-2266).
	BackgroundColor Color
}

// Struts holds the reserved edges of the layout area, Niri's layout.struts.
// Each edge accepts -65535 to 65535; a negative value opens the area back up
// beyond the output edge.
type Struts struct {
	Left, Right, Top, Bottom float64
}

type Color struct{ R, G, B, A float64 }

// FocusRing is Niri's resolved focus ring. Niri's border has the same
// fields, so Layout.Border uses this type too.
type FocusRing struct {
	Off                                     bool
	Width                                   float64
	ActiveColor, InactiveColor, UrgentColor Color
	// Gradients is drawn in place of the colors where one is set.
	Gradients Gradients
}

// BorderRule is Niri's partial focus ring or border: unset fields inherit.
type BorderRule struct {
	On, Off                                 bool
	Width                                   *float64
	ActiveColor, InactiveColor, UrgentColor *Color
	Gradients                               Gradients
}

// mergeOnOff lays a part's on and off flags over a rule's, Niri's
// merge_on_off: off then on, so a part holding both turns the rule on.
func mergeOnOff(on, off *bool, partOn, partOff bool) {
	if partOff {
		*on, *off = false, true
	}
	if partOn {
		*on, *off = true, false
	}
}

// Gradients is the gradient of each state of a ring, border or tab, or nil.
type Gradients struct{ Active, Inactive, Urgent *Gradient }

// merged lays a part's gradients over g. As in Niri, a color replaces the
// gradient set before it, and a gradient beside a color wins.
func (g Gradients) merged(part Gradients, active, inactive, urgent *Color) Gradients {
	pick := func(old, gradient *Gradient, color *Color) *Gradient {
		if gradient != nil || color != nil {
			return gradient
		}
		return old
	}
	return Gradients{Active: pick(g.Active, part.Active, active),
		Inactive: pick(g.Inactive, part.Inactive, inactive), Urgent: pick(g.Urgent, part.Urgent, urgent)}
}

// read parses the gradient node of one state.
func (g *Gradients) read(node *document.Node) error {
	gradient, err := parseGradient(node)
	if err != nil {
		return fmt.Errorf("%s: %w", nodeName(node), err)
	}
	switch nodeName(node) {
	case "active-gradient":
		g.Active = gradient
	case "inactive-gradient":
		g.Inactive = gradient
	default:
		g.Urgent = gradient
	}
	return nil
}

// merge lays part over r, Niri's MergeWith<BorderRule> for BorderRule.
func (r BorderRule) merge(part BorderRule) BorderRule {
	mergeOnOff(&r.On, &r.Off, part.On, part.Off)
	r.Width = cmp.Or(part.Width, r.Width)
	r.ActiveColor = cmp.Or(part.ActiveColor, r.ActiveColor)
	r.InactiveColor = cmp.Or(part.InactiveColor, r.InactiveColor)
	r.UrgentColor = cmp.Or(part.UrgentColor, r.UrgentColor)
	r.Gradients = r.Gradients.merged(part.Gradients, part.ActiveColor, part.InactiveColor, part.UrgentColor)
	return r
}

// Merged lays part over the resolved ring or border.
func (f FocusRing) Merged(part BorderRule) FocusRing {
	f.Off = f.Off || part.Off
	if part.On {
		f.Off = false
	}
	if part.Width != nil {
		f.Width = *part.Width
	}
	for _, field := range []struct{ to, from *Color }{
		{&f.ActiveColor, part.ActiveColor}, {&f.InactiveColor, part.InactiveColor}, {&f.UrgentColor, part.UrgentColor},
	} {
		if field.from != nil {
			*field.to = *field.from
		}
	}
	f.Gradients = f.Gradients.merged(part.Gradients, part.ActiveColor, part.InactiveColor, part.UrgentColor)
	return f
}

// Decorations is the decoration part of a workspace layout or a window rule.
type Decorations struct {
	FocusRing, Border BorderRule
	Shadow            ShadowRule
	// TabIndicator holds only colours in a window rule, Niri's TabIndicatorRule.
	TabIndicator TabIndicatorPart
}

func (d Decorations) merge(part Decorations) Decorations {
	return Decorations{FocusRing: d.FocusRing.merge(part.FocusRing),
		Border: d.Border.merge(part.Border), Shadow: d.Shadow.merge(part.Shadow),
		TabIndicator: d.TabIndicator.merge(part.TabIndicator)}
}

type TabIndicatorPosition string

const (
	TabIndicatorLeft   TabIndicatorPosition = "left"
	TabIndicatorRight  TabIndicatorPosition = "right"
	TabIndicatorTop    TabIndicatorPosition = "top"
	TabIndicatorBottom TabIndicatorPosition = "bottom"
)

// TabIndicator is Niri's resolved tab indicator. A nil colour falls back to
// the window's focus ring colour, or its border's when the ring is off.
type TabIndicator struct {
	Off, HideWhenSingleTab, PlaceWithinColumn bool
	Gap, Width                                float64
	// Length is the indicator's share of the column's side, Niri's
	// length total-proportion.
	Length                                  float64
	Position                                TabIndicatorPosition
	GapsBetweenTabs, CornerRadius           float64
	ActiveColor, InactiveColor, UrgentColor *Color
	Gradients                               Gradients
}

// TabIndicatorPart is Niri's partial tab indicator: unset fields inherit.
type TabIndicatorPart struct {
	On, Off                                           bool
	HideWhenSingleTab, PlaceWithinColumn              *bool
	Gap, Width, Length, GapsBetweenTabs, CornerRadius *float64
	Position                                          *TabIndicatorPosition
	ActiveColor, InactiveColor, UrgentColor           *Color
	Gradients                                         Gradients
}

func (p TabIndicatorPart) merge(part TabIndicatorPart) TabIndicatorPart {
	mergeOnOff(&p.On, &p.Off, part.On, part.Off)
	p.HideWhenSingleTab = cmp.Or(part.HideWhenSingleTab, p.HideWhenSingleTab)
	p.PlaceWithinColumn = cmp.Or(part.PlaceWithinColumn, p.PlaceWithinColumn)
	p.Gap, p.Width, p.Length = cmp.Or(part.Gap, p.Gap), cmp.Or(part.Width, p.Width), cmp.Or(part.Length, p.Length)
	p.GapsBetweenTabs = cmp.Or(part.GapsBetweenTabs, p.GapsBetweenTabs)
	p.CornerRadius = cmp.Or(part.CornerRadius, p.CornerRadius)
	p.Position = cmp.Or(part.Position, p.Position)
	p.ActiveColor = cmp.Or(part.ActiveColor, p.ActiveColor)
	p.InactiveColor = cmp.Or(part.InactiveColor, p.InactiveColor)
	p.UrgentColor = cmp.Or(part.UrgentColor, p.UrgentColor)
	p.Gradients = p.Gradients.merged(part.Gradients, part.ActiveColor, part.InactiveColor, part.UrgentColor)
	return p
}

// Merged lays part over the resolved tab indicator.
func (t TabIndicator) Merged(part TabIndicatorPart) TabIndicator {
	t.Off = t.Off || part.Off
	if part.On {
		t.Off = false
	}
	if part.HideWhenSingleTab != nil {
		t.HideWhenSingleTab = *part.HideWhenSingleTab
	}
	if part.PlaceWithinColumn != nil {
		t.PlaceWithinColumn = *part.PlaceWithinColumn
	}
	for _, field := range []struct {
		to   *float64
		from *float64
	}{{&t.Gap, part.Gap}, {&t.Width, part.Width}, {&t.Length, part.Length},
		{&t.GapsBetweenTabs, part.GapsBetweenTabs}, {&t.CornerRadius, part.CornerRadius}} {
		if field.from != nil {
			*field.to = *field.from
		}
	}
	if part.Position != nil {
		t.Position = *part.Position
	}
	t.ActiveColor = cmp.Or(part.ActiveColor, t.ActiveColor)
	t.InactiveColor = cmp.Or(part.InactiveColor, t.InactiveColor)
	t.UrgentColor = cmp.Or(part.UrgentColor, t.UrgentColor)
	t.Gradients = t.Gradients.merged(part.Gradients, part.ActiveColor, part.InactiveColor, part.UrgentColor)
	return t
}

// tabIndicatorPart parses Niri's TabIndicatorPart; colorsOnly takes a window
// rule's TabIndicatorRule, which holds the colours alone.
func (c *Config) tabIndicatorPart(node *document.Node, prefix string, colorsOnly bool) (TabIndicatorPart, error) {
	var part TabIndicatorPart
	if len(node.Arguments) != 0 || len(node.Properties) != 0 {
		return part, fmt.Errorf("tab-indicator takes child nodes only")
	}
	for _, child := range node.Children {
		name := nodeName(child)
		colour := strings.HasSuffix(name, "-color") || strings.HasSuffix(name, "-gradient")
		if colorsOnly && !colour {
			return part, fmt.Errorf("unexpected node `%s`", name)
		}
		switch name {
		case "off", "on":
			if err := noValue(child); err != nil {
				return part, err
			}
			mergeOnOff(&part.On, &part.Off, name == "on", name == "off")
		case "hide-when-single-tab", "place-within-column":
			value, err := flagArg(child)
			if err != nil {
				return part, fmt.Errorf("%s: %w", name, err)
			}
			if name == "hide-when-single-tab" {
				part.HideWhenSingleTab = &value
			} else {
				part.PlaceWithinColumn = &value
			}
		case "gap", "width", "gaps-between-tabs", "corner-radius":
			minimum := 0.0
			if name == "gap" {
				minimum = -65535
			}
			value, err := boundedNumber(child, minimum, 65535)
			if err != nil {
				return part, err
			}
			switch name {
			case "gap":
				part.Gap = &value
			case "width":
				part.Width = &value
			case "gaps-between-tabs":
				part.GapsBetweenTabs = &value
			default:
				part.CornerRadius = &value
			}
		case "length":
			// Niri decodes the length as a whole: no total-proportion is 0.5.
			if len(child.Arguments) != 0 || len(child.Children) != 0 {
				return part, fmt.Errorf("length takes a total-proportion property only")
			}
			length := 0.5
			for key, property := range child.Properties {
				value, ok := numericValue(property.Value)
				if key != "total-proportion" || !ok {
					return part, fmt.Errorf("length takes a numeric total-proportion property only")
				}
				length = value
			}
			part.Length = &length
		case "position":
			value, err := stringArgs(child, 1, 1)
			if err != nil {
				return part, fmt.Errorf("position: %w", err)
			}
			position := TabIndicatorPosition(value[0])
			switch position {
			case TabIndicatorLeft, TabIndicatorRight, TabIndicatorTop, TabIndicatorBottom:
				part.Position = &position
			default:
				return part, fmt.Errorf("position must be left, right, top or bottom")
			}
		case "active-color", "inactive-color", "urgent-color":
			value, err := colorArg(child)
			if err != nil {
				return part, fmt.Errorf("%s: %w", name, err)
			}
			switch name {
			case "active-color":
				part.ActiveColor = &value
			case "inactive-color":
				part.InactiveColor = &value
			default:
				part.UrgentColor = &value
			}
		case "active-gradient", "inactive-gradient", "urgent-gradient":
			if err := part.Gradients.read(child); err != nil {
				return part, err
			}
		default:
			return part, fmt.Errorf("unexpected node `%s`", name)
		}
	}
	return part, nil
}

// flagArg parses Niri's Flag: the bare node means true, or one boolean.
func flagArg(node *document.Node) (bool, error) {
	if len(node.Arguments) == 0 && len(node.Properties) == 0 && len(node.Children) == 0 {
		return true, nil
	}
	return boolArg(node)
}

type Shadow struct {
	On               bool
	Softness, Spread float64
	OffsetX, OffsetY float64
	DrawBehindWindow bool
	Color            Color
	// InactiveColor replaces Color for an inactive window; nil keeps Color.
	InactiveColor *Color
}

// ShadowRule is Niri's partial shadow: unset fields inherit.
type ShadowRule struct {
	On, Off              bool
	Offset               *[2]float64
	Softness, Spread     *float64
	DrawBehindWindow     *bool
	Color, InactiveColor *Color
}

// merge lays part over r, Niri's MergeWith<ShadowRule> for ShadowRule.
func (r ShadowRule) merge(part ShadowRule) ShadowRule {
	mergeOnOff(&r.On, &r.Off, part.On, part.Off)
	r.Offset = cmp.Or(part.Offset, r.Offset)
	r.Softness = cmp.Or(part.Softness, r.Softness)
	r.Spread = cmp.Or(part.Spread, r.Spread)
	r.DrawBehindWindow = cmp.Or(part.DrawBehindWindow, r.DrawBehindWindow)
	r.Color = cmp.Or(part.Color, r.Color)
	r.InactiveColor = cmp.Or(part.InactiveColor, r.InactiveColor)
	return r
}

// Merged lays part over the resolved shadow.
func (s Shadow) Merged(part ShadowRule) Shadow {
	s.On = s.On || part.On
	if part.Off {
		s.On = false
	}
	if part.Offset != nil {
		s.OffsetX, s.OffsetY = part.Offset[0], part.Offset[1]
	}
	if part.Softness != nil {
		s.Softness = *part.Softness
	}
	if part.Spread != nil {
		s.Spread = *part.Spread
	}
	if part.DrawBehindWindow != nil {
		s.DrawBehindWindow = *part.DrawBehindWindow
	}
	if part.Color != nil {
		s.Color = *part.Color
	}
	if part.InactiveColor != nil {
		s.InactiveColor = part.InactiveColor
	}
	return s
}

type CornerRadius [4]float64

type SpringConfig struct {
	DampingRatio float64
	Stiffness    uint32
	Epsilon      float64
}

type EasingConfig struct {
	DurationMS  uint32
	Curve       string
	CubicBezier [4]float64
}

type Animation struct {
	Off          bool
	Spring       *SpringConfig
	Easing       *EasingConfig
	CustomShader *string
	Unsupported  bool
}

type Animations struct {
	Slowdown                    *float64
	ConfigNotificationOpenClose Animation
	ScreenshotUIOpen            Animation
	Off                         bool
	WindowOpen                  Animation
	WindowClose                 Animation
	WindowResize                Animation
	WindowMovement              Animation
	OverviewOpenClose           Animation
	WorkspaceSwitch             Animation
	HorizontalViewMovement      Animation
	// ExitConfirmationOpenClose drives the exit dialog's fade and zoom.
	ExitConfirmationOpenClose Animation
	// RecentWindowsClose fades the window switcher out.
	RecentWindowsClose Animation
}

// HotkeyOverlay is Niri's hotkey-overlay section.
type HotkeyOverlay struct {
	SkipAtStartup bool
	HideNotBound  bool
}

// OverlayBind is a bind as the hotkey overlay sees it: its key, its first
// action with the arguments and properties that tell actions apart, and its
// hotkey-overlay-title (Title set, or TitleHidden for null).
type OverlayBind struct {
	Chord            bind.Chord
	Action           string
	Args             []string
	SkipConfirmation bool
	Title            *string
	TitleHidden      bool
}

type Overview struct {
	Zoom            float64
	BackdropColor   Color
	WorkspaceShadow Shadow
}

type Gestures struct {
	HotCorners             HotCorners
	DNDEdgeViewScroll      DNDEdgeViewScroll
	DNDEdgeWorkspaceSwitch *DNDEdgeWorkspaceSwitch
}

type HotCorners struct {
	TopLeft, TopRight, BottomLeft, BottomRight bool
	Off                                        bool
}

type DNDEdgeViewScroll struct {
	TriggerWidth float64
	DelayMS      int
	MaxSpeed     float64
}

type DNDEdgeWorkspaceSwitch struct {
	TriggerHeight float64
	DelayMS       int
	MaxSpeed      float64
}

type InsertHint struct {
	Off      bool
	Color    Color
	Gradient *Gradient
}

// InsertHintPart is what one insert-hint block sets; a nil field sets nothing.
type InsertHintPart struct {
	Off      *bool
	Color    *Color
	Gradient *Gradient
}

// Merged returns the hint with part over it. A colour replaces the gradient
// too, unless part has one of its own, as Niri's merge_color_gradient.
func (h InsertHint) Merged(part InsertHintPart) InsertHint {
	if part.Off != nil {
		h.Off = *part.Off
	}
	if part.Color != nil {
		h.Color, h.Gradient = *part.Color, nil
	}
	if part.Gradient != nil {
		h.Gradient = part.Gradient
	}
	return h
}

type Cursor struct {
	Theme          string
	Size           int
	HideWhenTyping bool
	// HideAfterInactive is nil when the pointer never hides by itself.
	HideAfterInactive *time.Duration
}

type XwaylandSatellite struct {
	Off  bool
	Path string
}

type Binding = bind.Binding

// Keyboard is input.keyboard: the xkb names and the repeat clients use.
type Keyboard struct {
	Rules, Model, Layout, Variant, Options, File string
	RepeatDelay, RepeatRate                      int
	// TrackLayoutWindow is track-layout "window": each window has its layout.
	TrackLayoutWindow bool
	// Numlock turns Num Lock on at startup.
	Numlock bool
}

// Default is what niri runs with when no config applies.
func Default() *Config {
	return &Config{Environment: map[string]*string{},
		Input:    Input{Pointers: defaultPointers()},
		Keyboard: Keyboard{RepeatDelay: 600, RepeatRate: 25},
		Layout: Layout{Gaps: 16, ColumnWidthProportion: 0.5, MasterWidth: layout.DefaultMasterWidth,
			InsertHint: InsertHint{Color: Color{127.0 / 255, 200.0 / 255, 1, 128.0 / 255}},
			FocusRing: FocusRing{Width: 4, ActiveColor: Color{127.0 / 255, 200.0 / 255, 1, 1},
				InactiveColor: Color{80.0 / 255, 80.0 / 255, 80.0 / 255, 1}, UrgentColor: Color{155.0 / 255, 0, 0, 1}},
			Border: FocusRing{Off: true, Width: 4, ActiveColor: Color{1, 200.0 / 255, 127.0 / 255, 1},
				InactiveColor: Color{80.0 / 255, 80.0 / 255, 80.0 / 255, 1}, UrgentColor: Color{155.0 / 255, 0, 0, 1}},
			Shadow:          Shadow{Softness: 30, Spread: 5, OffsetY: 5, Color: Color{0, 0, 0, 119.0 / 255}},
			TabIndicator:    TabIndicator{Gap: 5, Width: 4, Length: 0.5, Position: TabIndicatorLeft},
			BackgroundColor: Color{0, 0, 0, 1}},
		Overview: Overview{Zoom: 0.5, BackdropColor: Color{0.15, 0.15, 0.15, 1},
			WorkspaceShadow: Shadow{On: true, Softness: 40, Spread: 10, OffsetY: 10, Color: Color{0, 0, 0, 80.0 / 255}}},
		Gestures: Gestures{DNDEdgeViewScroll: DNDEdgeViewScroll{TriggerWidth: 30, DelayMS: 100, MaxSpeed: 1500},
			DNDEdgeWorkspaceSwitch: &DNDEdgeWorkspaceSwitch{TriggerHeight: 50, DelayMS: 100, MaxSpeed: 1500}},
		Cursor:            Cursor{Theme: "default", Size: 24},
		Animations:        defaultAnimations(),
		Blur:              defaultBlur(),
		RecentWindows:     defaultRecentWindows(),
		XwaylandSatellite: XwaylandSatellite{Path: "xwayland-satellite"},
		ScreenshotPath:    func() *string { p := DefaultScreenshotPath; return &p }()}
}

// topLevel is every top-level node niri 26.04 decodes (niri-config/src/lib.rs).
var topLevel = map[string]bool{
	"input": true, "output": true, "spawn-at-startup": true, "spawn-sh-at-startup": true,
	"layout": true, "prefer-no-csd": true, "cursor": true, "screenshot-path": true,
	"clipboard": true, "hotkey-overlay": true, "config-notification": true, "animations": true,
	"blur": true, "gestures": true, "overview": true, "environment": true,
	"xwayland-satellite": true, "scratchpad": true, "mode": true, "window-rule": true, "layer-rule": true, "binds": true,
	"switch-events": true, "debug": true, "workspace": true, "recent-windows": true,
	"include": true,
}

// Parse decodes one config file's text. name is used in errors.
func Parse(name string, src []byte) (*Config, error) {
	result, err := ParseWithSources(name, src)
	return result.Config, err
}

// ParseWithSources parses text and records its root and included paths.
func ParseWithSources(name string, src []byte) (LoadResult, error) {
	result := LoadResult{}
	root, err := filepath.Abs(name)
	if err != nil {
		return result, fmt.Errorf("%s: resolve config path: %w", name, err)
	}
	root = filepath.Clean(root)
	result.Root = root
	result.Sources = append(result.Sources, root)
	doc, err := kdl.Parse(strings.NewReader(string(src)))
	if err != nil {
		return result, fmt.Errorf("%s: %w", name, err)
	}
	stack := map[string]bool{root: true}
	seenSources := map[string]struct{}{root: {}}
	nodes, err := expandIncludes(root, doc.Nodes, stack, 0, &result.Sources, seenSources)
	if err != nil {
		return result, err
	}
	result.Config, err = decode(name, nodes)
	return result, err
}

func decode(name string, nodes []*document.Node) (*Config, error) {
	c := Default()
	for _, n := range nodes {
		node := nodeName(n)
		if !topLevel[node] {
			return nil, fmt.Errorf("%s: unexpected node `%s`", name, node)
		}
		var err error
		switch node {
		case "include":
			err = errors.New("include must be loaded from a config path")
		case "spawn-at-startup":
			var argv []string
			if argv, err = stringArgs(n, 1, -1); err == nil {
				c.SpawnAtStartup = append(c.SpawnAtStartup, argv)
				if runsNiri("spawn", argv) {
					c.NiriCommandBinds = append(c.NiriCommandBinds, node)
				}
			}
		case "spawn-sh-at-startup":
			var argv []string
			if argv, err = stringArgs(n, 1, 1); err == nil {
				c.SpawnShAtStartup = append(c.SpawnShAtStartup, argv[0])
				if runsNiri("spawn-sh", argv) {
					c.NiriCommandBinds = append(c.NiriCommandBinds, node)
				}
			}
		case "environment":
			err = c.environment(n)
		case "input":
			err = c.input(n)
		case "layout":
			err = c.layout(n)
		case "prefer-no-csd":
			if len(n.Arguments) == 0 {
				err = noValue(n)
				if err == nil {
					c.PreferNoCSD = true
				}
			} else {
				c.PreferNoCSD, err = boolArg(n)
			}
		case "animations":
			err = c.animations(n)
		case "blur":
			err = c.blur(n)
		case "xwayland-satellite":
			err = c.xwaylandSatellite(n)
		case "screenshot-path":
			err = c.screenshotPath(n)
		case "overview":
			err = c.overview(n)
		case "gestures":
			err = c.gestures(n)
		case "cursor":
			err = c.cursor(n)
		case "binds":
			err = c.binds(n)
		case "hotkey-overlay":
			err = c.hotkeyOverlay(n)
		case "recent-windows":
			err = c.recentWindows(n)
		case "config-notification":
			err = c.configNotification(n)
		case "debug":
			err = c.debug(n)
		case "switch-events":
			err = c.switchEvents(n)
		case "workspace":
			err = c.workspace(n)
		case "output":
			err = c.output(n)
		case "window-rule":
			err = c.windowRule(n)
		case "layer-rule":
			err = c.layerRule(n)
		case "scratchpad":
			err = c.scratchpad(n)
		case "mode":
			err = c.mode(n)
		case "clipboard":
			err = c.clipboard(n)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", name, node, err)
		}
	}
	if err := c.checkModes(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return c, nil
}

const maxIncludeDepth = 255

func expandIncludes(name string, nodes []*document.Node, stack map[string]bool, depth int, sources *[]string, seenSources map[string]struct{}) ([]*document.Node, error) {
	var expanded []*document.Node
	seen := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		kind := nodeName(node)
		if !multipleTopLevelNodes(kind) {
			if _, exists := seen[kind]; exists {
				return nil, fmt.Errorf("%s: duplicate node `%s`", name, kind)
			}
			seen[kind] = struct{}{}
		}
		if kind != "include" {
			expanded = append(expanded, node)
			continue
		}
		paths, err := leadingStrings(node, 1, 1)
		if err != nil {
			return nil, fmt.Errorf("%s: include: %w", name, err)
		}
		if len(node.Children) != 0 {
			return nil, fmt.Errorf("%s: include: unexpected child node", name)
		}
		optional := false
		for key, value := range node.Properties {
			if key != "optional" {
				return nil, fmt.Errorf("%s: include: unexpected property `%s`", name, key)
			}
			var ok bool
			optional, ok = value.Value.(bool)
			if !ok {
				return nil, fmt.Errorf("%s: include: `optional` must be boolean", name)
			}
		}
		path, err := resolveIncludePath(filepath.Dir(name), paths[0])
		if err != nil {
			return nil, fmt.Errorf("%s: include %q: %w", name, paths[0], err)
		}
		if _, exists := seenSources[path]; !exists {
			*sources = append(*sources, path)
			seenSources[path] = struct{}{}
		}
		if depth >= maxIncludeDepth {
			return nil, fmt.Errorf("%s: include %q: recursion limit (%d) reached", name, paths[0], maxIncludeDepth)
		}
		if stack[path] {
			return nil, fmt.Errorf("%s: include %q: recursive include", name, paths[0])
		}
		content, err := os.ReadFile(path)
		if err != nil {
			if optional && errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("%s: include %q: read %s: %w", name, paths[0], path, err)
		}
		doc, err := kdl.Parse(strings.NewReader(string(content)))
		if err != nil {
			return nil, fmt.Errorf("%s: include %q: %w", name, paths[0], err)
		}
		stack[path] = true
		children, expandErr := expandIncludes(path, doc.Nodes, stack, depth+1, sources, seenSources)
		delete(stack, path)
		if expandErr != nil {
			return nil, expandErr
		}
		expanded = append(expanded, children...)
	}
	return expanded, nil
}

func multipleTopLevelNodes(name string) bool {
	switch name {
	case "output", "spawn-at-startup", "spawn-sh-at-startup", "window-rule", "layer-rule", "workspace", "scratchpad", "mode", "include":
		return true
	default:
		return false
	}
}

func resolveIncludePath(base, path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("expand home: %w", err)
		}
		rest := strings.TrimPrefix(path, "~")
		rest = strings.TrimPrefix(rest, string(filepath.Separator))
		path = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func (c *Config) environment(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	for _, v := range n.Children {
		if len(v.Arguments) != 1 || len(v.Properties) != 0 || len(v.Children) != 0 {
			return fmt.Errorf("`%s` takes one value or null", nodeName(v))
		}
		switch val := v.Arguments[0].Value.(type) {
		case nil:
			c.Environment[nodeName(v)] = nil
		case string:
			c.Environment[nodeName(v)] = &val
		default:
			return fmt.Errorf("`%s` must be a string or null", nodeName(v))
		}
	}
	return nil
}

// input decodes keyboard, tablet, pointing-device and touch settings.
func (c *Config) input(n *document.Node) error {
	if len(n.Arguments) != 0 || len(n.Properties) != 0 {
		return fmt.Errorf("takes child nodes only")
	}
	seenPointers := make(map[string]bool)
	for _, child := range n.Children {
		name := nodeName(child)
		switch name {
		case "workspace-auto-back-and-forth":
			if seenPointers[name] {
				return fmt.Errorf("duplicate node `%s`", name)
			}
			seenPointers[name] = true
			value, err := flagArg(child)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			c.Input.WorkspaceAutoBackAndForth = value
			continue
		case "disable-power-key-handling":
			value, err := flagArg(child)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			c.Input.DisablePowerKeyHandling = value
			continue
		case "focus-follows-mouse", "warp-mouse-to-focus":
			if err := c.pointerFocus(child); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			continue
		case "touchpad", "mouse", "trackpoint", "trackball":
			if seenPointers[name] {
				return fmt.Errorf("duplicate node `%s`", name)
			}
			seenPointers[name] = true
			device, err := pointerDevice(child, name == "touchpad")
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			switch name {
			case "touchpad":
				c.Input.Touchpad = device
			case "mouse":
				c.Input.Mouse = device
			case "trackpoint":
				c.Input.Trackpoint = device
			case "trackball":
				c.Input.Trackball = device
			}
			continue
		}

		if nodeName(child) == "mod-key" || nodeName(child) == "mod-key-nested" {
			value, err := stringArgs(child, 1, 1)
			if err != nil {
				return fmt.Errorf("%s: %w", nodeName(child), err)
			}
			if _, err := bind.ParseModKey(value[0]); err != nil {
				return fmt.Errorf("%s: %w", nodeName(child), err)
			}
			if nodeName(child) == "mod-key" {
				c.Input.ModKey = value[0]
			} else {
				c.Input.ModKeyNested = value[0]
			}
			continue
		}
		if nodeName(child) == "tablet" {
			if err := c.tablet(child); err != nil {
				return fmt.Errorf("tablet: %w", err)
			}
			continue
		}
		if nodeName(child) == "touch" {
			if err := c.touch(child); err != nil {
				return fmt.Errorf("touch: %w", err)
			}
			continue
		}
		if nodeName(child) != "keyboard" {
			return fmt.Errorf("unexpected node `%s`", name)
		}
		kb := child
		if err := childrenOnly(kb); err != nil {
			return err
		}
		for _, k := range kb.Children {
			var err error
			switch nodeName(k) {
			case "xkb":
				err = c.xkb(k)
			case "repeat-delay":
				c.Keyboard.RepeatDelay, err = intArg(k, 0, 1<<16-1)
			case "repeat-rate":
				c.Keyboard.RepeatRate, err = intArg(k, 0, 255)
			case "track-layout":
				var value []string
				if value, err = stringArgs(k, 1, 1); err == nil && value[0] != "global" && value[0] != "window" {
					err = fmt.Errorf("track-layout must be global or window")
				}
				c.Keyboard.TrackLayoutWindow = err == nil && value[0] == "window"
			case "numlock":
				c.Keyboard.Numlock, err = flagArg(k)
			default:
				err = fmt.Errorf("unexpected node `%s`", nodeName(k))
			}
			if err != nil {
				return fmt.Errorf("keyboard: %w", err)
			}
		}
	}
	return nil
}

// pointerFocus decodes focus-follows-mouse or warp-mouse-to-focus.
func (c *Config) pointerFocus(n *document.Node) error {
	if len(n.Arguments) != 0 || len(n.Children) != 0 {
		return fmt.Errorf("takes properties only")
	}
	name := nodeName(n)
	follow, warp := &FocusFollowsMouse{}, &WarpMouseToFocus{}
	for key, property := range n.Properties {
		value, _ := property.Value.(string)
		switch {
		case name == "focus-follows-mouse" && key == "max-scroll-amount":
			text, ok := strings.CutSuffix(value, "%")
			percent, err := strconv.ParseFloat(text, 64)
			if !ok || err != nil {
				return fmt.Errorf("max-scroll-amount must be a percentage such as \"10%%\"")
			}
			amount := percent / 100
			follow.MaxScrollAmount = &amount
		case name == "warp-mouse-to-focus" && key == "mode":
			if value != "center-xy" && value != "center-xy-always" {
				return fmt.Errorf("mode must be center-xy or center-xy-always")
			}
			warp.Mode = value
		default:
			return fmt.Errorf("unexpected property `%s`", key)
		}
	}
	if name == "focus-follows-mouse" {
		c.Input.FocusFollowsMouse = follow
	} else {
		c.Input.WarpMouseToFocus = warp
	}
	return nil
}

// clipboard decodes the clipboard section.
func (c *Config) clipboard(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	for _, child := range n.Children {
		if nodeName(child) != "disable-primary" {
			return fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
		on, err := flagArg(child)
		if err != nil {
			return fmt.Errorf("disable-primary: %w", err)
		}
		c.DisablePrimarySelection = on
	}
	return nil
}

// calibrationMatrix reads a calibration-matrix. As in Niri one that is not six
// numbers long is ignored; here it is also warned about.
func (c *Config) calibrationMatrix(n *document.Node, prefix string) (*CalibrationMatrix, error) {
	if err := argumentsOnly(n); err != nil {
		return nil, err
	}
	var values []float32
	for _, arg := range n.Arguments {
		switch value := arg.Value.(type) {
		case int64:
			values = append(values, float32(value))
		case float64:
			values = append(values, float32(value))
		default:
			return nil, fmt.Errorf("argument %v is not a number", arg.Value)
		}
	}
	if len(values) != len(CalibrationMatrix{}) {
		c.addWarning(prefix + "calibration-matrix")
		return nil, nil
	}
	matrix := CalibrationMatrix(values)
	return &matrix, nil
}

// tablet decodes input.tablet.
func (c *Config) tablet(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	for _, child := range n.Children {
		var err error
		switch name := nodeName(child); name {
		case "off", "map-to-focused-output", "left-handed":
			if err = noValue(child); err != nil {
				break
			}
			switch name {
			case "off":
				c.Input.Tablet.Off = true
			case "map-to-focused-output":
				c.Input.Tablet.MapToFocusedOutput = true
			default:
				c.Input.Tablet.LeftHanded = true
			}
		case "map-to-output":
			var value []string
			if value, err = stringArgs(child, 1, 1); err == nil {
				c.Input.Tablet.MapToOutput = value[0]
			}
		case "calibration-matrix":
			c.Input.Tablet.CalibrationMatrix, err = c.calibrationMatrix(child, "input.tablet.")
		default:
			err = fmt.Errorf("unknown node `%s`", name)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", nodeName(child), err)
		}
	}
	return nil
}

// touch decodes input.touch.
func (c *Config) touch(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	for _, child := range n.Children {
		var err error
		switch name := nodeName(child); name {
		case "off":
			if err = noValue(child); err == nil {
				c.Input.Touch.Off = true
			}
		case "map-to-output":
			var value []string
			if value, err = stringArgs(child, 1, 1); err == nil {
				c.Input.Touch.MapToOutput = value[0]
			}
		case "calibration-matrix":
			c.Input.Touch.CalibrationMatrix, err = c.calibrationMatrix(child, "input.touch.")
		default:
			err = fmt.Errorf("unknown node `%s`", name)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", nodeName(child), err)
		}
	}
	return nil
}

func (c *Config) layout(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	for _, child := range n.Children {
		switch nodeName(child) {
		case "gaps":
			value, err := rangeArg(child, 0, 1<<16-1)
			if err != nil {
				return err
			}
			c.Layout.Gaps = value
		case "default-column-width":
			proportion, fixed, windowsChoose, err := defaultColumnWidth(child)
			if err != nil {
				return err
			}
			c.Layout.WindowsChooseWidth = windowsChoose
			if proportion != 0 || fixed != 0 {
				c.Layout.ColumnWidthProportion, c.Layout.FixedColumnWidth = proportion, fixed
			}
		case "preset-column-widths":
			presets, err := presetSizeList(child)
			if err != nil {
				return fmt.Errorf("preset-column-widths: %w", err)
			}
			c.Layout.PresetColumnWidths = presets
		case "preset-window-heights":
			presets, err := presetSizeList(child)
			if err != nil {
				return fmt.Errorf("preset-window-heights: %w", err)
			}
			c.Layout.PresetWindowHeights = presets
		case "default-column-display":
			display, err := columnDisplayArg(child)
			if err != nil {
				return fmt.Errorf("default-column-display: %w", err)
			}
			c.Layout.DefaultColumnDisplay = display
		case "center-focused-column":
			mode, err := centerFocusedColumnArg(child)
			if err != nil {
				return fmt.Errorf("center-focused-column: %w", err)
			}
			c.Layout.CenterFocusedColumn = mode
		case "mode":
			mode, err := layoutModeArg(child)
			if err != nil {
				return err
			}
			c.Layout.Mode = mode
		case "master-width":
			width, err := rangeArg(child, 0.05, 0.95)
			if err != nil {
				return err
			}
			c.Layout.MasterWidth = width
		case "always-center-single-column", "empty-workspace-above-first":
			on, err := flagArg(child)
			if err != nil {
				return fmt.Errorf("%s: %w", nodeName(child), err)
			}
			if nodeName(child) == "always-center-single-column" {
				c.Layout.AlwaysCenterSingleColumn = on
			} else {
				c.Layout.EmptyWorkspaceAboveFirst = on
			}
		case "struts":
			struts, err := strutsBlock(child)
			if err != nil {
				return err
			}
			c.Layout.Struts = struts
		case "insert-hint":
			part, err := insertHintPart(child)
			if err != nil {
				return fmt.Errorf("insert-hint: %w", err)
			}
			c.Layout.InsertHint = c.Layout.InsertHint.Merged(part)
		case "focus-ring", "border":
			rule, err := c.borderRule(child, "layout."+nodeName(child))
			if err != nil {
				return fmt.Errorf("%s: %w", nodeName(child), err)
			}
			if nodeName(child) == "focus-ring" {
				c.Layout.FocusRing = c.Layout.FocusRing.Merged(rule)
			} else {
				c.Layout.Border = c.Layout.Border.Merged(rule)
			}
		case "shadow":
			rule, err := c.shadowRule(child)
			if err != nil {
				return fmt.Errorf("shadow: %w", err)
			}
			c.Layout.Shadow = c.Layout.Shadow.Merged(rule)
		case "tab-indicator":
			part, err := c.tabIndicatorPart(child, "layout.tab-indicator", false)
			if err != nil {
				return fmt.Errorf("tab-indicator: %w", err)
			}
			c.Layout.TabIndicator = c.Layout.TabIndicator.Merged(part)
		case "background-color":
			color, err := colorArg(child)
			if err != nil {
				return fmt.Errorf("background-color: %w", err)
			}
			c.Layout.BackgroundColor = color
		default:
			return fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	return nil
}

// defaultColumnWidth reads a layout's default-column-width as a proportion or
// a fixed width, or as an empty block, which lets each window choose its width.
func defaultColumnWidth(n *document.Node) (proportion float64, fixed int, windowsChoose bool, err error) {
	if err = childrenOnly(n); err == nil && len(n.Children) > 1 {
		err = fmt.Errorf("takes one fixed or proportion child")
	}
	if err == nil && len(n.Children) == 0 {
		return 0, 0, true, nil
	}
	if err == nil {
		switch width := n.Children[0]; nodeName(width) {
		case "proportion":
			proportion, err = floatArg(width, 0, 100)
		case "fixed":
			fixed, err = intArg(width, 1, 1<<16-1)
		default:
			err = fmt.Errorf("unexpected node `%s`", nodeName(width))
		}
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("default-column-width: %w", err)
	}
	return proportion, fixed, false, nil
}

// strutsBlock parses one `struts { left 10; ... }` block. Each edge takes
// Niri's range of -65535 to 65535; a negative value opens the area beyond
// the output edge. An unknown edge is an error, matching Niri.
func strutsBlock(n *document.Node) (Struts, error) {
	var struts Struts
	if err := childrenOnly(n); err != nil {
		return Struts{}, err
	}
	for _, edge := range n.Children {
		value, err := rangeArg(edge, -65535, 65535)
		if err != nil {
			return Struts{}, fmt.Errorf("struts: %w", err)
		}
		switch nodeName(edge) {
		case "left":
			struts.Left = value
		case "right":
			struts.Right = value
		case "top":
			struts.Top = value
		case "bottom":
			struts.Bottom = value
		default:
			return Struts{}, fmt.Errorf("struts: unknown edge %q", nodeName(edge))
		}
	}
	return struts, nil
}

func defaultAnimations() Animations {
	spring := func(stiffness uint32, epsilon float64) Animation {
		return Animation{Spring: &SpringConfig{DampingRatio: 1, Stiffness: stiffness, Epsilon: epsilon}}
	}
	return Animations{
		WindowOpen:                  Animation{Easing: &EasingConfig{DurationMS: 150, Curve: "ease-out-expo"}},
		WindowClose:                 Animation{Easing: &EasingConfig{DurationMS: 150, Curve: "ease-out-quad"}},
		WindowResize:                spring(800, 0.0001),
		WindowMovement:              spring(800, 0.0001),
		OverviewOpenClose:           spring(800, 0.0001),
		WorkspaceSwitch:             spring(1000, 0.0001),
		HorizontalViewMovement:      spring(800, 0.0001),
		ExitConfirmationOpenClose:   Animation{Spring: &SpringConfig{DampingRatio: 0.6, Stiffness: 500, Epsilon: 0.01}},
		RecentWindowsClose:          spring(800, 0.001),
		ConfigNotificationOpenClose: Animation{Spring: &SpringConfig{DampingRatio: 0.6, Stiffness: 1000, Epsilon: 0.001}},
		ScreenshotUIOpen:            Animation{Easing: &EasingConfig{DurationMS: 200, Curve: "ease-out-quad"}},
	}
}

func (c *Config) animations(n *document.Node) error {
	if len(n.Arguments) != 0 || len(n.Properties) != 0 {
		return fmt.Errorf("animations takes child nodes only")
	}
	var off, on bool
	for _, child := range n.Children {
		name := nodeName(child)
		switch name {
		case "off", "on":
			if err := noValue(child); err != nil {
				return err
			}
			off = off || name == "off"
			on = on || name == "on"
		case "slowdown":
			value, err := numberArg(child)
			if err != nil || value < 0 || value > math.MaxInt32 {
				return fmt.Errorf("`slowdown` must be a number from 0 to %d", int64(math.MaxInt32))
			}
			c.Animations.Slowdown = &value
		case "window-open", "window-close", "window-resize", "window-movement", "overview-open-close", "workspace-switch", "horizontal-view-movement",
			"exit-confirmation-open-close", "recent-windows-close", "config-notification-open-close", "screenshot-ui-open":
			setting, err := c.parseAnimation(name, child)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			c.setAnimation(name, setting)
		default:
			return fmt.Errorf("unexpected node `%s`", name)
		}
	}
	if off {
		c.Animations.Off = true
	}
	if on {
		c.Animations.Off = false
	}
	return nil
}

func (c *Config) parseAnimation(name string, node *document.Node) (Animation, error) {
	if len(node.Arguments) != 0 || len(node.Properties) != 0 {
		return Animation{}, fmt.Errorf("takes child nodes only")
	}
	setting := defaultAnimation(name)
	sawSpring, sawEasing := false, false
	for _, child := range node.Children {
		switch nodeName(child) {
		case "off":
			if err := noValue(child); err != nil {
				return Animation{}, err
			}
			setting.Off = true
		case "spring":
			if sawEasing {
				return Animation{}, fmt.Errorf("cannot combine spring and easing settings")
			}
			if sawSpring {
				return Animation{}, fmt.Errorf("duplicate spring node")
			}
			spring, err := parseSpringConfig(child)
			if err != nil {
				return Animation{}, err
			}
			setting.Spring, setting.Easing = &spring, nil
			setting.Unsupported = false
			sawSpring = true
		case "duration-ms", "curve":
			if sawSpring {
				return Animation{}, fmt.Errorf("cannot combine spring and easing settings")
			}
			if setting.Easing == nil {
				setting.Easing = &EasingConfig{DurationMS: 250, Curve: "ease-out-cubic"}
			} else if !sawEasing {
				copy := *setting.Easing
				setting.Easing = &copy
			}
			if nodeName(child) == "duration-ms" {
				if len(child.Properties) != 0 || len(child.Children) != 0 {
					return Animation{}, fmt.Errorf("duration-ms takes one number")
				}
				value, err := intArg(child, 0, math.MaxUint32)
				if err != nil {
					return Animation{}, err
				}
				setting.Easing.DurationMS = uint32(value)
			} else if err := parseEasingCurve(child, setting.Easing); err != nil {
				return Animation{}, err
			}
			setting.Spring, setting.Unsupported, sawEasing = nil, false, true

		case "custom-shader":
			if name != "window-open" && name != "window-close" && name != "window-resize" {
				return Animation{}, fmt.Errorf("unexpected node `custom-shader`")
			}
			if len(child.Properties) != 0 || len(child.Children) != 0 {
				return Animation{}, fmt.Errorf("`custom-shader` takes one string argument")
			}
			values, err := stringArgs(child, 1, 1)
			if err != nil {
				return Animation{}, err
			}
			setting.CustomShader = &values[0]
		default:
			return Animation{}, fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	if setting.Unsupported && !setting.Off && !sawEasing {
		c.addWarning("animations." + name + ".easing")
	}
	return setting, nil
}

func defaultAnimation(name string) Animation {
	defaults := defaultAnimations()
	switch name {
	case "window-open":
		return defaults.WindowOpen
	case "window-close":
		return defaults.WindowClose
	case "window-resize":
		return defaults.WindowResize
	case "window-movement":
		return defaults.WindowMovement
	case "overview-open-close":
		return defaults.OverviewOpenClose
	case "workspace-switch":
		return defaults.WorkspaceSwitch
	case "exit-confirmation-open-close":
		return defaults.ExitConfirmationOpenClose
	case "recent-windows-close":
		return defaults.RecentWindowsClose
	case "config-notification-open-close":
		return defaults.ConfigNotificationOpenClose
	case "screenshot-ui-open":
		return defaults.ScreenshotUIOpen
	default:
		return defaults.HorizontalViewMovement
	}
}

func (c *Config) setAnimation(name string, setting Animation) {
	switch name {
	case "window-open":
		c.Animations.WindowOpen = setting
	case "window-close":
		c.Animations.WindowClose = setting
	case "window-resize":
		c.Animations.WindowResize = setting
	case "window-movement":
		c.Animations.WindowMovement = setting
	case "overview-open-close":
		c.Animations.OverviewOpenClose = setting
	case "workspace-switch":
		c.Animations.WorkspaceSwitch = setting
	case "horizontal-view-movement":
		c.Animations.HorizontalViewMovement = setting
	case "exit-confirmation-open-close":
		c.Animations.ExitConfirmationOpenClose = setting
	case "recent-windows-close":
		c.Animations.RecentWindowsClose = setting
	case "config-notification-open-close":
		c.Animations.ConfigNotificationOpenClose = setting
	case "screenshot-ui-open":
		c.Animations.ScreenshotUIOpen = setting
	}
}

func parseEasingCurve(node *document.Node, easing *EasingConfig) error {
	if len(node.Arguments) == 0 || len(node.Properties) != 0 || len(node.Children) != 0 {
		return fmt.Errorf("curve takes an easing name")
	}
	name, ok := node.Arguments[0].Value.(string)
	if !ok {
		return fmt.Errorf("curve must be a string")
	}
	expected := 1
	switch name {
	case "linear", "ease-out-quad", "ease-out-cubic", "ease-out-expo":
	case "cubic-bezier":
		expected = 5
	default:
		return fmt.Errorf("unknown easing curve %q", name)
	}
	if len(node.Arguments) != expected {
		return fmt.Errorf("curve %q needs %d arguments", name, expected)
	}
	easing.Curve = name
	if name == "cubic-bezier" {
		for i, arg := range node.Arguments[1:] {
			value, ok := numericValue(arg.Value)
			if !ok || value < math.MinInt32 || value > math.MaxInt32 || (i%2 == 0 && (value < 0 || value > 1)) {
				return fmt.Errorf("invalid cubic-bezier curve coordinate")
			}
			easing.CubicBezier[i] = value
		}
	}
	return nil
}

func parseSpringConfig(node *document.Node) (SpringConfig, error) {
	if len(node.Arguments) != 0 || len(node.Children) != 0 {
		return SpringConfig{}, fmt.Errorf("spring takes properties only")
	}
	var result SpringConfig
	seen := map[string]bool{}
	for key, property := range node.Properties {
		seen[key] = true
		switch key {
		case "damping-ratio", "epsilon":
			value, ok := numericValue(property.Value)
			if !ok {
				return SpringConfig{}, fmt.Errorf("%s must be a number", key)
			}
			if key == "damping-ratio" {
				if value < 0.1 || value > 10 {
					return SpringConfig{}, fmt.Errorf("damping ratio must be between 0.1 and 10")
				}
				result.DampingRatio = value
			} else {
				if value < 0.00001 || value > 0.1 {
					return SpringConfig{}, fmt.Errorf("epsilon must be between 0.00001 and 0.1")
				}
				result.Epsilon = value
			}
		case "stiffness":
			value, ok := property.Value.(int64)
			if !ok || value < 1 || value > math.MaxUint32 {
				return SpringConfig{}, fmt.Errorf("stiffness must be a whole number from 1 to %d", uint64(math.MaxUint32))
			}
			result.Stiffness = uint32(value)
		default:
			return SpringConfig{}, fmt.Errorf("unexpected property `%s`", key)
		}
	}
	for _, key := range []string{"damping-ratio", "stiffness", "epsilon"} {
		if !seen[key] {
			return SpringConfig{}, fmt.Errorf("missing property `%s`", key)
		}
	}
	return result, nil
}

func numericValue(value any) (float64, bool) {
	var number float64
	switch value := value.(type) {
	case int64:
		number = float64(value)
	case float64:
		number = value
	default:
		return 0, false
	}
	return number, !math.IsNaN(number) && !math.IsInf(number, 0)
}

// borderRule parses Niri's BorderRule, the partial focus-ring or border that
// layout, workspace.layout and window-rule share. prefix names the block in
// the warning for a gradient, which is not applied yet.
func (c *Config) borderRule(node *document.Node, prefix string) (BorderRule, error) {
	var rule BorderRule
	if len(node.Arguments) != 0 || len(node.Properties) != 0 {
		return rule, fmt.Errorf("%s takes child nodes only", nodeName(node))
	}
	for _, child := range node.Children {
		switch nodeName(child) {
		case "off", "on":
			if err := noValue(child); err != nil {
				return rule, err
			}
			mergeOnOff(&rule.On, &rule.Off, nodeName(child) == "on", nodeName(child) == "off")
		case "width":
			value, err := boundedNumber(child, 0, 65535)
			if err != nil {
				return rule, err
			}
			rule.Width = &value
		case "active-color", "inactive-color", "urgent-color":
			value, err := colorArg(child)
			if err != nil {
				return rule, fmt.Errorf("%s: %w", nodeName(child), err)
			}
			switch nodeName(child) {
			case "active-color":
				rule.ActiveColor = &value
			case "inactive-color":
				rule.InactiveColor = &value
			default:
				rule.UrgentColor = &value
			}
		case "active-gradient", "inactive-gradient", "urgent-gradient":
			if err := rule.Gradients.read(child); err != nil {
				return rule, err
			}
		default:
			return rule, fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	return rule, nil
}

// shadowRule parses Niri's ShadowRule, the partial shadow that layout,
// workspace.layout and window-rule share.
func (c *Config) shadowRule(node *document.Node) (ShadowRule, error) {
	var rule ShadowRule
	if len(node.Arguments) != 0 || len(node.Properties) != 0 {
		return rule, fmt.Errorf("shadow takes child nodes only")
	}
	for _, child := range node.Children {
		switch nodeName(child) {
		case "off", "on":
			if err := noValue(child); err != nil {
				return rule, err
			}
			mergeOnOff(&rule.On, &rule.Off, nodeName(child) == "on", nodeName(child) == "off")
		case "softness":
			value, err := boundedNumber(child, 0, 1024)
			if err != nil {
				return rule, err
			}
			rule.Softness = &value
		case "spread":
			value, err := boundedNumber(child, -1024, 1024)
			if err != nil {
				return rule, err
			}
			rule.Spread = &value
		case "offset":
			// Niri decodes the offset as a whole: a missing axis is zero.
			if len(child.Arguments) != 0 || len(child.Children) != 0 {
				return rule, fmt.Errorf("offset takes x and y properties only")
			}
			var offset [2]float64
			for key, property := range child.Properties {
				value, ok := numericValue(property.Value)
				if !ok || value < -65535 || value > 65535 {
					return rule, fmt.Errorf("offset %s must be a number from -65535 to 65535", key)
				}
				switch key {
				case "x":
					offset[0] = value
				case "y":
					offset[1] = value
				default:
					return rule, fmt.Errorf("unexpected offset property `%s`", key)
				}
			}
			rule.Offset = &offset
		case "draw-behind-window":
			value, err := boolArg(child)
			if err != nil {
				return rule, fmt.Errorf("draw-behind-window: %w", err)
			}
			rule.DrawBehindWindow = &value
		case "color", "inactive-color":
			value, err := colorArg(child)
			if err != nil {
				return rule, fmt.Errorf("%s: %w", nodeName(child), err)
			}
			if nodeName(child) == "color" {
				rule.Color = &value
			} else {
				rule.InactiveColor = &value
			}
		default:
			return rule, fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	return rule, nil
}

func boundedNumber(node *document.Node, minValue, maxValue float64) (float64, error) {
	value, err := numberArg(node)
	if err != nil {
		return 0, err
	}
	if value < minValue || value > maxValue {
		return 0, fmt.Errorf("`%s` must be a number from %v to %v", nodeName(node), minValue, maxValue)
	}
	return value, nil
}

func (c *Config) overview(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	for _, child := range n.Children {
		switch nodeName(child) {
		case "zoom":
			value, err := floatArg(child, 0, 1)
			if err != nil {
				return err
			}
			c.Overview.Zoom = value
		case "backdrop-color":
			value, err := colorArg(child)
			if err != nil {
				return fmt.Errorf("backdrop-color: %w", err)
			}
			c.Overview.BackdropColor = value
		case "workspace-shadow":
			for _, field := range child.Children {
				if name := nodeName(field); name == "inactive-color" || name == "draw-behind-window" {
					return fmt.Errorf("unexpected workspace-shadow field `%s`", name)
				}
			}
			rule, err := c.shadowRule(child)
			if err != nil {
				return fmt.Errorf("workspace-shadow: %w", err)
			}
			c.Overview.WorkspaceShadow = c.Overview.WorkspaceShadow.Merged(rule)
		default:
			return fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	return nil
}

func (c *Config) gestures(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	for _, child := range n.Children {
		switch nodeName(child) {
		case "hot-corners":
			corners, err := parseHotCorners(child)
			if err != nil {
				return fmt.Errorf("hot-corners: %w", err)
			}
			c.Gestures.HotCorners = corners
		case "dnd-edge-view-scroll":
			if err := c.dndEdgeViewScroll(child); err != nil {
				return fmt.Errorf("dnd-edge-view-scroll: %w", err)
			}
		case "dnd-edge-workspace-switch":
			settings := c.Gestures.DNDEdgeWorkspaceSwitch
			if err := parseDNDEdgeScroll(child, "trigger-height", &settings.TriggerHeight, &settings.DelayMS, &settings.MaxSpeed); err != nil {
				return fmt.Errorf("dnd-edge-workspace-switch: %w", err)
			}
		default:
			return fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	return nil
}

func (c *Config) dndEdgeViewScroll(n *document.Node) error {
	settings := &c.Gestures.DNDEdgeViewScroll
	return parseDNDEdgeScroll(n, "trigger-width", &settings.TriggerWidth, &settings.DelayMS, &settings.MaxSpeed)
}

func parseDNDEdgeScroll(n *document.Node, triggerName string, trigger *float64, delay *int, speed *float64) error {
	if len(n.Arguments) != 0 || len(n.Properties) != 0 {
		return fmt.Errorf("takes child nodes only")
	}
	for _, child := range n.Children {
		var err error
		switch nodeName(child) {
		case triggerName:
			*trigger, err = boundedNumber(child, 0, 65535)
		case "delay-ms":
			*delay, err = intArg(child, 0, 65535)
		case "max-speed":
			*speed, err = boundedNumber(child, 0, 1_000_000)
		default:
			return fmt.Errorf("unexpected node %q", nodeName(child))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func parseHotCorners(n *document.Node) (HotCorners, error) {
	if err := childrenOnly(n); err != nil {
		return HotCorners{}, err
	}
	var corners HotCorners
	for _, child := range n.Children {
		if err := noValue(child); err != nil {
			return HotCorners{}, err
		}
		switch nodeName(child) {
		case "off":
			corners.Off = true
		case "top-left":
			corners.TopLeft = true
		case "top-right":
			corners.TopRight = true
		case "bottom-left":
			corners.BottomLeft = true
		case "bottom-right":
			corners.BottomRight = true
		default:
			return HotCorners{}, fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	return corners, nil
}

func insertHintPart(n *document.Node) (InsertHintPart, error) {
	var part InsertHintPart
	if err := childrenOnly(n); err != nil {
		return part, err
	}
	for _, child := range n.Children {
		switch nodeName(child) {
		case "off":
			if err := noValue(child); err != nil {
				return part, err
			}
			// Niri's off gives way to an on in the same block.
			if part.Off == nil {
				off := true
				part.Off = &off
			}
		case "on":
			if err := noValue(child); err != nil {
				return part, err
			}
			off := false
			part.Off = &off
		case "color":
			value, err := colorArg(child)
			if err != nil {
				return part, fmt.Errorf("color: %w", err)
			}
			part.Color = &value
		case "gradient":
			gradient, err := parseGradient(child)
			if err != nil {
				return part, fmt.Errorf("insert-hint gradient: %w", err)
			}
			part.Gradient = gradient
		default:
			return part, fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	return part, nil
}

func noValue(n *document.Node) error {
	if len(n.Arguments) != 0 || len(n.Properties) != 0 || len(n.Children) != 0 {
		return fmt.Errorf("`%s` takes no arguments or properties", nodeName(n))
	}
	return nil
}

func (c *Config) xwaylandSatellite(n *document.Node) error {
	if len(n.Arguments) != 0 || len(n.Properties) != 0 {
		return fmt.Errorf("takes children only")
	}
	on := false
	seen := make(map[string]bool)
	for _, child := range n.Children {
		name := nodeName(child)
		if seen[name] {
			return fmt.Errorf("duplicate setting %q", name)
		}
		seen[name] = true
		switch name {
		case "off", "on":
			if err := noValue(child); err != nil {
				return err
			}
			if name == "on" {
				on = true
			} else {
				c.XwaylandSatellite.Off = true
			}
		case "path":
			args, err := stringArgs(child, 1, 1)
			if err != nil {
				return err
			}
			if args[0] == "" || len(child.Children) != 0 || len(child.Properties) != 0 {
				return fmt.Errorf("path needs one nonempty executable")
			}
			c.XwaylandSatellite.Path = args[0]
		default:
			return fmt.Errorf("unknown setting %q", name)
		}
	}
	if on {
		c.XwaylandSatellite.Off = false
	}
	return nil
}

func colorArg(n *document.Node) (Color, error) {
	if len(n.Arguments) == 1 {
		value, ok := n.Arguments[0].Value.(string)
		if !ok {
			return Color{}, fmt.Errorf("color must be a string or four integers")
		}
		if len(n.Children) != 0 || len(n.Properties) != 0 {
			return Color{}, fmt.Errorf("color cannot have children or properties")
		}
		return parseColor(value)
	}
	if len(n.Arguments) != 4 || len(n.Children) != 0 || len(n.Properties) != 0 {
		return Color{}, fmt.Errorf("color needs a string or four integers")
	}
	var components [4]float64
	for i, arg := range n.Arguments {
		value, ok := arg.Value.(int64)
		if !ok || value < 0 || value > 255 {
			return Color{}, fmt.Errorf("color component %d must be an integer from 0 to 255", i+1)
		}
		components[i] = float64(value) / 255
	}
	return Color{components[0], components[1], components[2], components[3]}, nil
}

// parseColor reads any CSS color, with the parser Niri's configuration uses.
func parseColor(value string) (Color, error) {
	color, err := csscolorparser.Parse(value)
	if err != nil {
		return Color{}, fmt.Errorf("invalid color %q: %w", value, err)
	}
	color = color.Clamp()
	return Color{color.R, color.G, color.B, color.A}, nil
}

func (c *Config) blur(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	for _, child := range n.Children {
		var err error
		switch name := nodeName(child); name {
		case "off", "on":
			if err = noValue(child); err == nil {
				c.Blur.Off = name == "off"
			}
		case "passes":
			c.Blur.Passes, err = intArg(child, 1, 31)
		case "offset":
			c.Blur.Offset, err = blurNumber(child, 1000)
		case "noise":
			c.Blur.Noise, err = blurNumber(child, 1)
		case "saturation":
			c.Blur.Saturation, err = blurNumber(child, 10)
		default:
			err = fmt.Errorf("unknown setting %q", name)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", nodeName(child), err)
		}
	}
	return nil
}

func (c *Config) screenshotPath(n *document.Node) error {
	if len(n.Arguments) != 1 || len(n.Children) != 0 || len(n.Properties) != 0 {
		return fmt.Errorf("takes one path or null")
	}
	switch path := n.Arguments[0].Value.(type) {
	case nil:
		c.ScreenshotPath = nil
	case string:
		c.ScreenshotPath = &path
	default:
		return fmt.Errorf("must be a string or null")
	}
	return nil
}

// blurNumber is a blur setting from 0 to max inclusive.
func blurNumber(n *document.Node, max float64) (float64, error) {
	value, err := numberArg(n)
	if err != nil {
		return 0, err
	}
	if value < 0 || value > max {
		return 0, fmt.Errorf("`%s` must be from 0 to %v", nodeName(n), max)
	}
	return value, nil
}

func (c *Config) cursor(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	for _, child := range n.Children {
		switch nodeName(child) {
		case "xcursor-theme":
			value, err := stringArgs(child, 1, 1)
			if err != nil {
				return fmt.Errorf("xcursor-theme: %w", err)
			}
			c.Cursor.Theme = value[0]
		case "xcursor-size":
			value, err := intArg(child, 0, 255)
			if err != nil {
				return err
			}
			c.Cursor.Size = value
		case "hide-when-typing":
			on, err := flagArg(child)
			if err != nil {
				return fmt.Errorf("hide-when-typing: %w", err)
			}
			c.Cursor.HideWhenTyping = on
		case "hide-after-inactive-ms":
			ms, err := intArg(child, 0, math.MaxUint32)
			if err != nil {
				return err
			}
			timeout := time.Duration(ms) * time.Millisecond
			c.Cursor.HideAfterInactive = &timeout
		default:
			return fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	return nil
}

// bindSection is what one section of binds declares, by the chords it uses.
type bindSection struct {
	binds   []Binding
	overlay []OverlayBind
	niri    []string // the binds that run niri
	chords  map[bind.Chord]struct{}
}

func parseBinds(nodes []*document.Node) (bindSection, error) {
	var niriBinds []string
	var parsed []Binding
	var overlay []OverlayBind
	overrides := make(map[bind.Chord]struct{}, len(nodes))
	for _, node := range nodes {
		chord, err := bind.ParseChord(nodeName(node))
		if err != nil {
			return bindSection{}, fmt.Errorf("bind %q: %w", nodeName(node), err)
		}
		if _, duplicate := overrides[chord]; duplicate {
			return bindSection{}, fmt.Errorf("duplicate bind %q", nodeName(node))
		}
		overrides[chord] = struct{}{}
		if len(node.Arguments) != 0 {
			return bindSection{}, fmt.Errorf("bind %q takes no arguments", nodeName(node))
		}
		for key := range node.Properties {
			switch key {
			case "repeat", "cooldown-ms", "allow-when-locked", "allow-inhibiting", "all-modes", "hotkey-overlay-title":
			default:
				return bindSection{}, fmt.Errorf("bind %q: unexpected property `%s`", nodeName(node), key)
			}
		}
		if len(node.Children) == 0 {
			return bindSection{}, fmt.Errorf("bind %q: expected at least one action", nodeName(node))
		}
		entry, err := overlayBind(chord, node)
		if err != nil {
			return bindSection{}, fmt.Errorf("bind %q: %w", nodeName(node), err)
		}
		overlay = append(overlay, entry)
		binding := Binding{Chord: chord, Repeat: true}
		if property, ok := node.Properties["repeat"]; ok {
			repeat, ok := property.Value.(bool)
			if !ok {
				return bindSection{}, fmt.Errorf("bind %q: `repeat` must be boolean", nodeName(node))
			}
			binding.Repeat = repeat
		}
		if property, ok := node.Properties["allow-when-locked"]; ok {
			allow, ok := property.Value.(bool)
			if !ok {
				return bindSection{}, fmt.Errorf("bind %q: `allow-when-locked` must be boolean", nodeName(node))
			}
			binding.AllowWhenLocked = allow
		}
		if property, ok := node.Properties["cooldown-ms"]; ok {
			ms, ok := property.Value.(int64)
			if !ok || ms < 0 {
				return bindSection{}, fmt.Errorf("bind %q: `cooldown-ms` must be a non-negative integer", nodeName(node))
			}
			binding.Cooldown = time.Duration(ms) * time.Millisecond
		}
		if property, ok := node.Properties["allow-inhibiting"]; ok {
			allow, ok := property.Value.(bool)
			if !ok {
				return bindSection{}, fmt.Errorf("bind %q: `allow-inhibiting` must be boolean", nodeName(node))
			}
			binding.IgnoresInhibit = !allow
		}
		if property, ok := node.Properties["all-modes"]; ok {
			all, ok := property.Value.(bool)
			if !ok {
				return bindSection{}, fmt.Errorf("bind %q: `all-modes` must be boolean", nodeName(node))
			}
			binding.AllModes = all
		}
		for _, actionNode := range node.Children {
			name := nodeName(actionNode)
			if len(actionNode.Children) != 0 {
				return bindSection{}, fmt.Errorf("bind %q action %s: takes no child nodes", nodeName(node), name)
			}
			if !bind.IsSupportedAction(name) {
				return bindSection{}, fmt.Errorf("bind %q: unexpected action `%s`", nodeName(node), name)
			}
			args, err := actionArgs(actionNode)
			if err != nil {
				return bindSection{}, fmt.Errorf("bind %q action %s: %w", nodeName(node), name, err)
			}
			if runsNiri(name, args) && !slices.Contains(niriBinds, nodeName(node)) {
				niriBinds = append(niriBinds, nodeName(node))
			}
			action, _, err := bind.ParseAction(name, args)
			if err != nil {
				return bindSection{}, fmt.Errorf("bind %q action %s: %w", nodeName(node), name, err)
			}
			switch name {
			case bind.ActionMoveColumnToWorkspace, bind.ActionMoveWindowToWorkspace,
				bind.ActionMoveColumnToWorkspaceDown, bind.ActionMoveColumnToWorkspaceUp,
				bind.ActionMoveWindowToWorkspaceDown, bind.ActionMoveWindowToWorkspaceUp,
				bind.ActionMoveWindowToNewWorkspaceBelow, bind.ActionMoveWindowToNewWorkspaceAbove, bind.ActionMoveColumnToNewWorkspaceBelow, bind.ActionMoveColumnToNewWorkspaceAbove:
				for key, property := range actionNode.Properties {
					if key != "focus" {
						return bindSection{}, fmt.Errorf("bind %q action %s: unexpected property `%s`", nodeName(node), name, key)
					}
					focus, ok := property.Value.(bool)
					if !ok {
						return bindSection{}, fmt.Errorf("bind %q action %s: `focus` must be boolean", nodeName(node), name)
					}
					action.Focus = focus
				}
			case bind.ActionScreenshotScreen, bind.ActionScreenshotWindow, bind.ActionScreenshot:
				action.WriteToDisk, action.ShowPointer = true, name != bind.ActionScreenshotWindow
				for key, property := range actionNode.Properties {
					value, ok := property.Value.(bool)
					if !ok {
						return bindSection{}, fmt.Errorf("bind %q action %s: `%s` must be boolean", nodeName(node), name, key)
					}
					switch key {
					case "write-to-disk":
						if name == bind.ActionScreenshot {
							return bindSection{}, fmt.Errorf("bind %q action %s: unexpected property `%s`", nodeName(node), name, key)
						}
						action.WriteToDisk = value
					case "show-pointer":
						action.ShowPointer = value
					default:
						return bindSection{}, fmt.Errorf("bind %q action %s: unexpected property `%s`", nodeName(node), name, key)
					}
				}
			case bind.ActionDoScreenTransition:
				for key, property := range actionNode.Properties {
					value, ok := property.Value.(int64)
					if key != "delay-ms" || !ok || value < 0 || value > 65535 {
						return bindSection{}, fmt.Errorf("bind %q action %s: invalid delay-ms", nodeName(node), name)
					}
					delay := uint16(value)
					action.DelayMS = &delay
				}
			case bind.ActionCreateVirtualOutput:
				for key, property := range actionNode.Properties {
					var refresh float64
					switch value := property.Value.(type) {
					case int64:
						refresh = float64(value)
					case float64:
						refresh = value
					}
					if key != "refresh" || refresh == 0 {
						return bindSection{}, fmt.Errorf("bind %q action %s: only `refresh`, in Hz, is a property", nodeName(node), name)
					}
					action.VirtualOutput.Refresh = refresh
				}
				if err := action.VirtualOutput.Validate(); err != nil {
					return bindSection{}, fmt.Errorf("bind %q action %s: %w", nodeName(node), name, err)
				}
			case bind.ActionQuit:
				for key, property := range actionNode.Properties {
					value, ok := property.Value.(bool)
					if key != "skip-confirmation" || !ok {
						return bindSection{}, fmt.Errorf("bind %q action %s: unexpected property `%s`", nodeName(node), name, key)
					}
					action.SkipConfirmation = value
				}
			default:
				if err := argumentsOnly(actionNode); err != nil {
					return bindSection{}, fmt.Errorf("bind %q action %s: %w", nodeName(node), name, err)
				}
			}
			binding.Actions = append(binding.Actions, action)
		}
		if len(binding.Actions) > 0 {
			parsed = append(parsed, binding)
		}
	}
	return bindSection{binds: parsed, overlay: overlay, niri: niriBinds, chords: overrides}, nil
}

func (c *Config) binds(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	section, err := parseBinds(n.Children)
	if err != nil {
		return err
	}
	parsed, overlay, niriBinds, overrides := section.binds, section.overlay, section.niri, section.chords
	kept := c.Binds[:0]
	for _, binding := range c.Binds {
		if _, replaced := overrides[binding.Chord]; !replaced {
			kept = append(kept, binding)
		}
	}
	c.Binds = append(kept, parsed...)
	keptOverlay := c.OverlayBinds[:0]
	for _, entry := range c.OverlayBinds {
		if _, replaced := overrides[entry.Chord]; !replaced {
			keptOverlay = append(keptOverlay, entry)
		}
	}
	c.OverlayBinds = append(keptOverlay, overlay...)
	keptNames := c.NiriCommandBinds[:0]
	for _, key := range c.NiriCommandBinds {
		chord, err := bind.ParseChord(key)
		if _, replaced := overrides[chord]; err != nil || !replaced {
			keptNames = append(keptNames, key)
		}
	}
	c.NiriCommandBinds = append(keptNames, niriBinds...)
	return nil
}

func runsNiri(action string, argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	switch action {
	case "spawn":
		return filepath.Base(argv[0]) == "niri"
	case "spawn-sh":
		words := strings.Fields(argv[0])
		return len(words) > 0 && words[0] == "niri"
	}
	return false
}

// overlayBind reads what the hotkey overlay needs from a bind node.
func overlayBind(chord bind.Chord, node *document.Node) (OverlayBind, error) {
	action := node.Children[0]
	entry := OverlayBind{Chord: chord, Action: nodeName(action)}
	// Arguments that are not strings or integers belong to actions this
	// compositor does not apply; the overlay only names them.
	entry.Args, _ = actionArgs(action)
	if skip, ok := action.Properties["skip-confirmation"]; ok && entry.Action == bind.ActionQuit {
		entry.SkipConfirmation, _ = skip.Value.(bool)
	}
	if property, ok := node.Properties["hotkey-overlay-title"]; ok {
		switch title := property.Value.(type) {
		case nil:
			entry.TitleHidden = true
		case string:
			entry.Title = &title
		default:
			return entry, fmt.Errorf("`hotkey-overlay-title` must be a string or null")
		}
	}
	return entry, nil
}

func (c *Config) hotkeyOverlay(n *document.Node) error {
	if len(n.Arguments) != 0 || len(n.Properties) != 0 {
		return fmt.Errorf("`%s` takes child nodes only", nodeName(n))
	}
	for _, child := range n.Children {
		if err := noValue(child); err != nil {
			return err
		}
		switch nodeName(child) {
		case "skip-at-startup":
			c.HotkeyOverlay.SkipAtStartup = true
		case "hide-not-bound":
			c.HotkeyOverlay.HideNotBound = true
		default:
			return fmt.Errorf("unexpected node `%s`", nodeName(child))
		}
	}
	return nil
}

func (c *Config) switchEvents(n *document.Node) error {
	if len(n.Arguments) != 0 || len(n.Properties) != 0 {
		return fmt.Errorf("`%s` takes no arguments or properties", nodeName(n))
	}
	seen := make(map[string]bool, len(n.Children))
	for _, event := range n.Children {
		name := nodeName(event)
		if seen[name] {
			return fmt.Errorf("duplicate switch event `%s`", name)
		}
		seen[name] = true
		if len(event.Arguments) != 0 || len(event.Properties) != 0 || len(event.Children) != 1 {
			return fmt.Errorf("switch event `%s` needs one spawn action", name)
		}
		spawn := event.Children[0]
		if nodeName(spawn) != "spawn" || len(spawn.Children) != 0 || len(spawn.Properties) != 0 {
			return fmt.Errorf("switch event `%s` only supports spawn", name)
		}
		argv, err := stringArgs(spawn, 1, -1)
		if err != nil {
			return fmt.Errorf("switch event `%s`: %w", name, err)
		}
		switch name {
		case "lid-open":
			c.SwitchEvents.LidOpen = argv
		case "lid-close":
			c.SwitchEvents.LidClose = argv
		case "tablet-mode-on":
			c.SwitchEvents.TabletModeOn = argv
		case "tablet-mode-off":
			c.SwitchEvents.TabletModeOff = argv
		default:
			return fmt.Errorf("unexpected switch event `%s`", name)
		}
	}
	return nil
}

func actionArgs(n *document.Node) ([]string, error) {
	args := make([]string, 0, len(n.Arguments))
	for _, arg := range n.Arguments {
		switch value := arg.Value.(type) {
		case string:
			args = append(args, value)
		case int64:
			args = append(args, strconv.FormatInt(value, 10))
		default:
			return nil, fmt.Errorf("argument %v must be a string or integer", arg.Value)
		}
	}
	return args, nil
}

func (c *Config) xkb(n *document.Node) error {
	if err := childrenOnly(n); err != nil {
		return err
	}
	fields := map[string]*string{
		"rules": &c.Keyboard.Rules, "model": &c.Keyboard.Model, "layout": &c.Keyboard.Layout,
		"variant": &c.Keyboard.Variant, "options": &c.Keyboard.Options, "file": &c.Keyboard.File,
	}
	for _, f := range n.Children {
		dst, ok := fields[nodeName(f)]
		if !ok {
			return fmt.Errorf("xkb: unexpected node `%s`", nodeName(f))
		}
		v, err := stringArgs(f, 1, 1)
		if err != nil {
			return fmt.Errorf("xkb %s: %w", nodeName(f), err)
		}
		*dst = v[0]
	}
	return nil
}

func nodeName(n *document.Node) string { return n.Name.ValueString() }

// childrenOnly rejects a section that holds anything besides child nodes.
func childrenOnly(n *document.Node) error {
	if len(n.Arguments) != 0 || len(n.Properties) != 0 {
		return fmt.Errorf("`%s` takes child nodes only", nodeName(n))
	}
	return nil
}

// argumentsOnly rejects a setting that holds anything besides arguments.
func argumentsOnly(n *document.Node) error {
	for key := range n.Properties {
		return fmt.Errorf("`%s`: unexpected property `%s`", nodeName(n), key)
	}
	if len(n.Children) != 0 {
		return fmt.Errorf("`%s`: unexpected node `%s`", nodeName(n), nodeName(n.Children[0]))
	}
	return nil
}

// stringArgs reads a node that holds between min and max string arguments
// (max < 0 is unbounded) and nothing else.
func stringArgs(n *document.Node, min, max int) ([]string, error) {
	if err := argumentsOnly(n); err != nil {
		return nil, err
	}
	return leadingStrings(n, min, max)
}

// leadingStrings is stringArgs for a node that may also hold properties or
// children, which the caller checks.
func leadingStrings(n *document.Node, min, max int) ([]string, error) {
	if len(n.Arguments) < min || (max >= 0 && len(n.Arguments) > max) {
		return nil, fmt.Errorf("wrong number of arguments (%d)", len(n.Arguments))
	}
	out := make([]string, 0, len(n.Arguments))
	for _, a := range n.Arguments {
		s, ok := a.Value.(string)
		if !ok {
			return nil, fmt.Errorf("argument %v is not a string", a.Value)
		}
		out = append(out, s)
	}
	return out, nil
}

func intArg(n *document.Node, min, max int64) (int, error) {
	if err := argumentsOnly(n); err != nil {
		return 0, err
	}
	if len(n.Arguments) != 1 {
		return 0, fmt.Errorf("`%s` takes one number", nodeName(n))
	}
	v, ok := n.Arguments[0].Value.(int64)
	if !ok || v < min || v > max {
		return 0, fmt.Errorf("`%s` must be a whole number from %d to %d", nodeName(n), min, max)
	}
	return int(v), nil
}

func floatArg(n *document.Node, min, max float64) (float64, error) {
	value, err := numberArg(n)
	if err != nil {
		return 0, err
	}
	if value <= min || value > max {
		return 0, fmt.Errorf("`%s` must be greater than %v and at most %v", nodeName(n), min, max)
	}
	return value, nil
}

// rangeArg reads one number from min to max, both allowed.
func rangeArg(n *document.Node, min, max float64) (float64, error) {
	value, err := numberArg(n)
	if err != nil {
		return 0, err
	}
	if value < min || value > max {
		return 0, fmt.Errorf("`%s` must be from %v to %v", nodeName(n), min, max)
	}
	return value, nil
}

func numberArg(n *document.Node) (float64, error) {
	if len(n.Arguments) != 1 || len(n.Children) != 0 || len(n.Properties) != 0 {
		return 0, fmt.Errorf("`%s` takes one number", nodeName(n))
	}
	var value float64
	switch v := n.Arguments[0].Value.(type) {
	case int64:
		value = float64(v)
	case float64:
		value = v
	default:
		return 0, fmt.Errorf("`%s` must be a number", nodeName(n))
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("`%s` must be a finite number", nodeName(n))
	}
	return value, nil
}

// Path selects one named config or the user and system search paths. Searches
// run again on each load so a config created after startup is found.
type Path struct {
	Named  string
	Search []string
}

// Locate uses -c, then SYSC_COMPOSITOR_CONFIG, then user and system configs.
func Locate(flag string, getenv func(string) string) Path {
	if flag != "" {
		return Path{Named: flag}
	}
	if p := getenv("SYSC_COMPOSITOR_CONFIG"); p != "" {
		return Path{Named: p}
	}
	var search []string
	if p := UserPath(getenv); p != "" {
		search = append(search, p)
	}
	return Path{Search: append(search, "/etc/sysc-compositor/config.kdl")}
}

// UserPath is the user config path, or empty when no config home can be formed.
func UserPath(getenv func(string) string) string { return userPath("sysc-compositor", getenv) }

// NiriUserPath identifies the optional source of the one-time config import.
func NiriUserPath(getenv func(string) string) string { return userPath("niri", getenv) }

func userPath(name string, getenv func(string) string) string {
	if x := getenv("XDG_CONFIG_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, name, "config.kdl")
	}
	if h := getenv("HOME"); h != "" {
		return filepath.Join(h, ".config", name, "config.kdl")
	}
	return ""
}

// Resolve is the file to load now. It returns "" when nothing was named and
// no searched file exists.
func (p Path) Resolve() string {
	if p.Named != "" {
		return p.Named
	}
	for _, candidate := range p.Search {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// Load reads and parses path; "" is the default config.
func Load(path string) (*Config, error) {
	result, err := LoadWithSources(path)
	return result.Config, err
}

// LoadWithSources reads a config and returns the root and include paths used
// during parsing, even when a read or parse fails.
func LoadWithSources(path string) (LoadResult, error) {
	if path == "" {
		return LoadResult{Config: Default()}, nil
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return LoadResult{}, err
	}
	root = filepath.Clean(root)
	src, err := os.ReadFile(root)
	if err != nil {
		return LoadResult{Root: root, Sources: []string{root}}, err
	}
	return ParseWithSources(root, src)
}
