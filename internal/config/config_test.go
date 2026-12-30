package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
)

func TestXwaylandSatelliteConfig(t *testing.T) {
	for _, tc := range []struct {
		src, path string
		off       bool
	}{
		{``, "xwayland-satellite", false},
		{`xwayland-satellite { off; }`, "xwayland-satellite", true},
		{`xwayland-satellite { on; off; path "~/bin/satellite"; }`, "~/bin/satellite", false},
	} {
		cfg, err := Parse("satellite", []byte(tc.src))
		if err != nil {
			t.Fatal(err)
		}
		if len(cfg.Warnings) != 0 {
			t.Fatalf("satellite config is still unapplied: %v", cfg.Warnings)
		}
		if cfg.XwaylandSatellite.Path != tc.path || cfg.XwaylandSatellite.Off != tc.off {
			t.Fatalf("satellite config = %+v", cfg.XwaylandSatellite)
		}
	}
	for _, src := range []string{`xwayland-satellite { path ""; }`, `xwayland-satellite { off true; }`, `xwayland-satellite { typo; }`, `xwayland-satellite "bad"`} {
		if _, err := Parse("satellite", []byte(src)); err == nil {
			t.Errorf("accepted malformed satellite config: %s", src)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "included.kdl"), []byte(`xwayland-satellite { off; path "/old"; }`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(filepath.Join(dir, "config.kdl"), []byte("include \"included.kdl\"\nxwayland-satellite { on; }\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.XwaylandSatellite.Off || cfg.XwaylandSatellite.Path != "/old" {
		t.Fatalf("positional satellite merge = %+v", cfg.XwaylandSatellite)
	}
}

// TestGreeterConfig is design §12: sysc-greet's greeter config, copied
// unmodified from sysc-greet ccfcdde (config/niri-greeter-config.kdl), must
// parse, and its startup commands and keyboard must come out as written.
func TestGreeterConfig(t *testing.T) {
	c, err := Load("testdata/niri-greeter-config.kdl")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.SpawnAtStartup) != 0 {
		t.Errorf("spawn-at-startup %v, want none", c.SpawnAtStartup)
	}
	want := []string{
		"HOME=/var/lib/greeter /usr/local/bin/sysc-greet --wallpaper-daemon",
		"XDG_CACHE_HOME=/tmp/greeter-cache HOME=/var/lib/greeter kitty --start-as=fullscreen " +
			"--config=/etc/greetd/kitty.conf /usr/local/bin/sysc-greet; niri msg action quit --skip-confirmation",
	}
	if !reflect.DeepEqual(c.SpawnShAtStartup, want) {
		t.Errorf("spawn-sh-at-startup\n got %q\nwant %q", c.SpawnShAtStartup, want)
	}
	if kb := (Keyboard{Layout: "us", RepeatDelay: 400, RepeatRate: 40}); c.Keyboard != kb {
		t.Errorf("keyboard %+v, want %+v", c.Keyboard, kb)
	}
	if !c.Animations.Off {
		t.Error("greeter animations should be off")
	}
	if !c.HotkeyOverlay.SkipAtStartup {
		t.Error("the greeter must not show the hotkey overlay at startup")
	}
}

func TestParse(t *testing.T) {
	c, err := Parse("t", []byte(`
spawn-at-startup "kitty" "-e" "htop"
/-spawn-at-startup "skipped"
environment {
    QT_QPA_PLATFORM "wayland"
    DISPLAY null
}
input { keyboard { xkb { layout "us,de"; options "grp:alt_shift_toggle"; }; }; }
binds { }
`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.SpawnAtStartup, [][]string{{"kitty", "-e", "htop"}}) {
		t.Errorf("spawn-at-startup %q", c.SpawnAtStartup)
	}
	if v, ok := c.Environment["QT_QPA_PLATFORM"]; !ok || v == nil || *v != "wayland" {
		t.Errorf("QT_QPA_PLATFORM = %v", v)
	}
	if v, ok := c.Environment["DISPLAY"]; !ok || v != nil {
		t.Errorf("DISPLAY null should unset, got %v (present %v)", v, ok)
	}
	if c.Keyboard.Layout != "us,de" || c.Keyboard.Options != "grp:alt_shift_toggle" || c.Keyboard.RepeatRate != 25 {
		t.Errorf("keyboard %+v", c.Keyboard)
	}
}

func TestSuspendBindAndPowerKeySetting(t *testing.T) {
	cfg, err := Parse("suspend.kdl", []byte(`
input {
    disable-power-key-handling
    keyboard { numlock; track-layout "window"; }
}
binds { Mod+W { suspend; }; }
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 1 || cfg.Binds[0].Actions[0].Name != "suspend" {
		t.Errorf("binds = %+v, want suspend", cfg.Binds)
	}
	if !cfg.Input.DisablePowerKeyHandling || !cfg.Keyboard.Numlock || !cfg.Keyboard.TrackLayoutWindow {
		t.Errorf("input = %+v, keyboard = %+v", cfg.Input, cfg.Keyboard)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("warnings = %q, want none", cfg.Warnings)
	}
}

func TestParseM5SettingsAndBinds(t *testing.T) {
	cfg, err := Parse("m5.kdl", []byte(`
input {
    mod-key "Alt"
    mod-key-nested "Super"
    keyboard { xkb { layout "us"; }; }
}

layout {
    gaps 16
    default-column-width { proportion 0.5; }
}
cursor {
    xcursor-theme "Adwaita"
    xcursor-size 28
}
binds {
    Mod+Q repeat=false { close-window; }
    Mod+Return { spawn "kitty" "--class" "test"; }
    Mod+Ctrl+L { move-column-right; }
    Mod+1 { focus-workspace 1; }
    Mod+O { toggle-overview; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Input.ModKey != "Alt" || cfg.Input.ModKeyNested != "Super" {
		t.Errorf("input modifier keys = %+v", cfg.Input)
	}
	if cfg.Layout.Gaps != 16 || cfg.Layout.ColumnWidthProportion != 0.5 {
		t.Errorf("layout sizing = %+v", cfg.Layout)
	}
	if cfg.Cursor.Theme != "Adwaita" || cfg.Cursor.Size != 28 {
		t.Errorf("cursor = %+v", cfg.Cursor)
	}
	if len(cfg.Binds) != 5 || cfg.Binds[1].Actions[0].Args[0] != "kitty" || cfg.Binds[3].Actions[0].WorkspaceIndex != 1 ||
		cfg.Binds[4].Actions[0].Name != "toggle-overview" {
		t.Errorf("applied binds = %+v", cfg.Binds)
	}
}

func TestBindRepeatDefaultsTrueAndCanBeDisabled(t *testing.T) {
	cfg, err := Parse("bind-repeat.kdl", []byte(`
binds {
    Mod+Q { close-window; }
    Mod+W repeat=false { close-window; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 2 {
		t.Fatalf("binds = %d, want 2", len(cfg.Binds))
	}
	if !cfg.Binds[0].Repeat {
		t.Error("repeat defaults to false, want true")
	}
	if cfg.Binds[1].Repeat {
		t.Error("repeat=false was not retained")
	}
}

func TestBindRepeatRequiresBoolean(t *testing.T) {
	if _, err := Parse("bind-repeat.kdl", []byte(`
binds {
    Mod+Q repeat="false" { close-window; }
}
`)); err == nil {
		t.Fatal("string repeat property parsed, want boolean validation error")
	}
}

func TestBindAllowWhenLockedDefaultsFalse(t *testing.T) {
	cfg, err := Parse("bind-locked.kdl", []byte(`
binds {
    Mod+Q { close-window; }
    XF86AudioMute allow-when-locked=true { spawn "wpctl" "set-mute" "@DEFAULT_AUDIO_SINK@" "toggle"; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 2 {
		t.Fatalf("binds = %d, want 2", len(cfg.Binds))
	}
	if cfg.Binds[0].AllowWhenLocked {
		t.Error("allow-when-locked defaults to true, want false")
	}
	if !cfg.Binds[1].AllowWhenLocked {
		t.Error("allow-when-locked=true was not retained")
	}
	if _, err := Parse("bind-locked.kdl", []byte(`
binds {
    Mod+Q allow-when-locked="yes" { close-window; }
}
`)); err == nil {
		t.Error("string allow-when-locked parsed, want boolean validation error")
	}
}

func TestM7OverviewGesturesAndInsertHintConfig(t *testing.T) {
	cfg, err := Parse("m7.kdl", []byte(`
overview {
    zoom 0.6
    backdrop-color "#11223380"
}
gestures {
    hot-corners {
        top-right
        bottom-left
    }
    dnd-edge-view-scroll {
        trigger-width 45
        delay-ms 150
        max-speed 900
    }
}
layout {
    insert-hint {
        off
        color 20 30 40 50
    }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Overview.Zoom != 0.6 || cfg.Overview.BackdropColor != (Color{17.0 / 255, 34.0 / 255, 51.0 / 255, 128.0 / 255}) {
		t.Errorf("overview config = %+v, want zoom 0.6 and #11223380", cfg.Overview)
	}
	if cfg.Gestures.HotCorners != (HotCorners{TopRight: true, BottomLeft: true}) {
		t.Errorf("hot corners = %+v", cfg.Gestures.HotCorners)
	}
	if cfg.Gestures.DNDEdgeViewScroll != (DNDEdgeViewScroll{TriggerWidth: 45, DelayMS: 150, MaxSpeed: 900}) {
		t.Errorf("DND edge view scroll = %+v", cfg.Gestures.DNDEdgeViewScroll)
	}
	if cfg.Layout.InsertHint != (InsertHint{Off: true, Color: Color{20.0 / 255, 30.0 / 255, 40.0 / 255, 50.0 / 255}}) {
		t.Errorf("insert hint = %+v", cfg.Layout.InsertHint)
	}
	if slices.Contains(cfg.Warnings, "overview") || slices.Contains(cfg.Warnings, "gestures") || slices.Contains(cfg.Warnings, "layout.insert-hint") {
		t.Errorf("M7 config sections remain unapplied: %v", cfg.Warnings)
	}
}

func TestM7ConfigDefaultsAndRangeValidation(t *testing.T) {
	cfg := Default()
	if cfg.Overview.Zoom != 0.5 || cfg.Overview.BackdropColor != (Color{0.15, 0.15, 0.15, 1}) {
		t.Errorf("overview defaults = %+v", cfg.Overview)
	}
	if cfg.Gestures.DNDEdgeViewScroll != (DNDEdgeViewScroll{TriggerWidth: 30, DelayMS: 100, MaxSpeed: 1500}) {
		t.Errorf("DND edge scroll defaults = %+v", cfg.Gestures.DNDEdgeViewScroll)
	}
	if cfg.Layout.InsertHint != (InsertHint{Color: Color{127.0 / 255, 200.0 / 255, 1, 128.0 / 255}}) {
		t.Errorf("insert hint defaults = %+v", cfg.Layout.InsertHint)
	}

	for src, want := range map[string]string{
		`overview { zoom -0.1; }`:                                   "zoom",
		`overview { zoom 1.1; }`:                                    "zoom",
		`overview { backdrop-color "#12xz"; }`:                      "color",
		`overview { backdrop-color 0 0 256 255; }`:                  "color",
		`gestures { dnd-edge-view-scroll { trigger-width -1; }; }`:  "trigger-width",
		`gestures { dnd-edge-view-scroll { delay-ms 65536; }; }`:    "delay-ms",
		`gestures { dnd-edge-view-scroll { max-speed 1000001; }; }`: "max-speed",
		`layout { insert-hint { color 1 2 3 256; }; }`:              "color",
	} {
		if _, err := Parse("bad-m7.kdl", []byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) error = %v, want containing %q", src, err, want)
		}
	}
}

func TestConfiguredLaptopNiriM8Values(t *testing.T) {
	path := os.Getenv("SYSC_NIRI_CONFIG")
	if path == "" {
		t.Skip("SYSC_NIRI_CONFIG is not set")
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Overview.Zoom != 0.5 || cfg.Overview.BackdropColor != (Color{0, 0, 0, 1}) {
		t.Errorf("laptop overview = %+v, want zoom 0.5 and #000", cfg.Overview)
	}
	if !cfg.Gestures.HotCorners.Off {
		t.Errorf("laptop hot corners = %+v, want off", cfg.Gestures.HotCorners)
	}
	if cfg.Gestures.DNDEdgeViewScroll != (DNDEdgeViewScroll{TriggerWidth: 30, DelayMS: 100, MaxSpeed: 1500}) {
		t.Errorf("laptop DND edge scroll = %+v, want Niri defaults", cfg.Gestures.DNDEdgeViewScroll)
	}
	if cfg.Layout.InsertHint.Off || cfg.Layout.InsertHint.Color != (Color{1, 1, 1, 34.0 / 255}) {
		t.Errorf("laptop insert hint = %+v, want #ffffff22 enabled", cfg.Layout.InsertHint)
	}
	if !cfg.PreferNoCSD {
		t.Error("laptop prefer-no-csd was not applied")
	}
	if got := cfg.Layout.FocusRing; got.Off || got.Width != 4 ||
		got.ActiveColor != (Color{55.0 / 255, 244.0 / 255, 153.0 / 255, 1}) ||
		got.InactiveColor != (Color{80.0 / 255, 80.0 / 255, 80.0 / 255, 1}) {
		t.Errorf("laptop focus ring = %+v", got)
	}
	if got := cfg.Layout.Shadow; !got.On || got.Softness != 20 || got.Spread != 5 || got.OffsetX != 0 || got.OffsetY != 5 {
		t.Errorf("laptop shadow = %+v", got)
	}
	wantSprings := []SpringConfig{
		{DampingRatio: 1, Stiffness: 700, Epsilon: 0.0001},
		{DampingRatio: 1, Stiffness: 700, Epsilon: 0.1},
		{DampingRatio: 1, Stiffness: 800, Epsilon: 0.001},
		{DampingRatio: 1, Stiffness: 600, Epsilon: 0.0001},
		{DampingRatio: 1, Stiffness: 900, Epsilon: 0.0001},
		{DampingRatio: 1, Stiffness: 800, Epsilon: 0.00001},
		{DampingRatio: 1, Stiffness: 700, Epsilon: 0.0001},
	}
	gotAnimations := []Animation{
		cfg.Animations.WindowOpen, cfg.Animations.WindowClose, cfg.Animations.WindowResize,
		cfg.Animations.WindowMovement, cfg.Animations.OverviewOpenClose,
		cfg.Animations.WorkspaceSwitch, cfg.Animations.HorizontalViewMovement,
	}
	for i, want := range wantSprings {
		if got := gotAnimations[i]; got.Spring == nil || *got.Spring != want || got.Off {
			t.Errorf("laptop animation %d = %+v, want spring %+v", i, got, want)
		}
	}
	appearance := cfg.ResolveWindowRules("test-app", "test-title", UnmappedWindowState(false))
	if appearance.GeometryCornerRadius == nil || *appearance.GeometryCornerRadius != (CornerRadius{20, 20, 20, 20}) ||
		appearance.ClipToGeometry == nil || !*appearance.ClipToGeometry {
		t.Errorf("laptop window geometry appearance = %+v", appearance)
	}
	for _, warning := range cfg.Warnings {
		if strings.HasPrefix(warning, "animations") {
			t.Errorf("laptop's supported spring settings produced warning %q", warning)
		}
	}
}

// TestBindsAreNotReportedUnapplied: binds have been applied since M5, so
// validate warns only about the actions not built yet.
func TestBindsAreNotReportedUnapplied(t *testing.T) {
	cfg, err := Parse("binds.kdl", []byte("binds {\n    Mod+T { spawn \"foot\"; }\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(cfg.Warnings, "binds") {
		t.Errorf("binds reported as not applied: %v", cfg.Warnings)
	}
}

func TestM6WorkspaceAndRuleSectionsAreApplied(t *testing.T) {
	cfg, err := Parse("m6.kdl", []byte(`
workspace "Work" { open-on-output "DP-1"; }
window-rule {
    match app-id="terminal"
    exclude title="hidden"
    open-floating true
    open-on-output "DP-1"
    default-column-width { proportion 0.4; }
}
window-rule {
    match app-id="terminal" title="dialog"
    open-floating false
    open-fullscreen true
    open-on-workspace "Work"
    default-window-height { fixed 480; }
}
layer-rule {
    match namespace="sysc-shell"
    place-within-backdrop true
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("M6 sections remain unapplied: %v", cfg.Warnings)
	}
	if !reflect.DeepEqual(cfg.Workspaces, []WorkspaceConfig{{Name: "Work", OpenOnOutput: "DP-1"}}) {
		t.Errorf("workspaces = %+v", cfg.Workspaces)
	}
	resolved := cfg.ResolveWindowRules("x-terminal-test", "open dialog", UnmappedWindowState(false))
	if resolved.OpenFloating == nil || *resolved.OpenFloating || resolved.OpenFullscreen == nil || !*resolved.OpenFullscreen ||
		resolved.OpenOnWorkspace == nil || *resolved.OpenOnWorkspace != "Work" || resolved.OpenOnOutput == nil || *resolved.OpenOnOutput != "DP-1" {
		t.Errorf("ordered window rule result = %+v", resolved)
	}
	if resolved.DefaultColumnWidth == nil || resolved.DefaultColumnWidth.Fixed || resolved.DefaultColumnWidth.Value != 0.4 ||
		resolved.DefaultWindowHeight == nil || !resolved.DefaultWindowHeight.Fixed || resolved.DefaultWindowHeight.Value != 480 {
		t.Errorf("default sizes = %+v, %+v", resolved.DefaultColumnWidth, resolved.DefaultWindowHeight)
	}
	if got := cfg.ResolveWindowRules("x-terminal-test", "hidden", UnmappedWindowState(false)); got.OpenFloating != nil {
		t.Errorf("excluded window got rules = %+v", got)
	}
	if !cfg.ResolveLayerRules("sysc-shell-panel", LayerState{}).PlaceWithinBackdrop || cfg.ResolveLayerRules("other", LayerState{}).PlaceWithinBackdrop {
		t.Error("layer namespace rule did not match only sysc-shell namespaces")
	}
}

func TestWindowRuleProportionClampsLikeNiri(t *testing.T) {
	cfg, err := Parse("zero-proportion.kdl", []byte(`
window-rule {
    default-column-width { proportion 0.0; }
    default-window-height { proportion 0.0; }
}
window-rule {
    default-column-width { proportion -1.0; }
    default-window-height { proportion 10001.0; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	result := cfg.ResolveWindowRules("app", "title", UnmappedWindowState(false))
	if result.DefaultColumnWidth == nil || result.DefaultColumnWidth.Value != 0 ||
		result.DefaultWindowHeight == nil || result.DefaultWindowHeight.Value != 10000 {
		t.Fatalf("clamped proportion rules = %+v", result)
	}
}

func TestNiriWindowRuleOpacityIsParsedAndResolved(t *testing.T) {
	cfg, err := Parse("window-rule-opacity.kdl", []byte(`
window-rule {
    match app-id="test"
    opacity 0.25
}
window-rule {
    match app-id="test" title="dialog"
    opacity 0.75
}
window-rule {
    match app-id="transparent"
    opacity 0
}
window-rule {
    match app-id="clamped"
    opacity 1.5
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("supported opacity rules produced warnings: %v", cfg.Warnings)
	}
	for _, tc := range []struct {
		app, title string
		want       float64
		wantSet    bool
	}{
		{app: "test", title: "dialog", want: 0.75, wantSet: true},
		{app: "test", title: "other", want: 0.25, wantSet: true},
		{app: "transparent", wantSet: true},
		{app: "clamped", want: 1.5, wantSet: true},
		{app: "no-match"},
	} {
		got := cfg.ResolveWindowRules(tc.app, tc.title, UnmappedWindowState(false)).Opacity
		if (got != nil) != tc.wantSet || got != nil && *got != tc.want {
			t.Errorf("opacity for %q/%q = %v, want %v", tc.app, tc.title, got, tc.want)
		}
	}

	for _, src := range []string{
		`window-rule { opacity "invalid"; }`,
		`window-rule { opacity NaN; }`,
		`window-rule { opacity 1e999; }`,
	} {
		if _, err := Parse("bad-opacity.kdl", []byte(src)); err == nil {
			t.Errorf("accepted malformed or non-finite opacity: %s", src)
		}
	}

	unsupported, err := Parse("unsupported-window-rule.kdl", []byte(`
window-rule {
    opacity 0.5
    variable-refresh-rate true
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(unsupported.Warnings, "window-rule") {
		t.Errorf("applied VRR rule still warns: %v", unsupported.Warnings)
	}
}

func TestNiriDecorationPartsMergeAcrossLayoutWorkspaceAndRules(t *testing.T) {
	cfg, err := Parse("decorations.kdl", []byte(`
layout {
    focus-ring {
        urgent-color "#ff00ff"
    }
    border {
        on
        width 2
        inactive-color "#202020"
    }
    shadow {
        inactive-color "#00000040"
        draw-behind-window true
        offset x=3
    }
}
workspace "thick" {
    layout {
        border { width 8; }
        focus-ring { off; }
        shadow { on; softness 10; }
    }
}
window-rule {
    match app-id="a"
    border { active-color "#ff0000"; }
    focus-ring { width 6; }
}
window-rule {
    match app-id="a" title="t"
    border { off; }
    shadow { on; color "#00ff00"; }
    draw-border-with-background false
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("supported decoration keys produced warnings: %v", cfg.Warnings)
	}

	red, green := Color{1, 0, 0, 1}, Color{0, 1, 0, 1}
	defaults := Default().Layout
	ring, border, shadow := cfg.Layout.FocusRing, cfg.Layout.Border, cfg.Layout.Shadow
	if want := (FocusRing{Width: 4, ActiveColor: defaults.FocusRing.ActiveColor,
		InactiveColor: defaults.FocusRing.InactiveColor, UrgentColor: Color{1, 0, 1, 1}}); ring != want {
		t.Errorf("layout focus ring = %+v, want %+v", ring, want)
	}
	if want := (FocusRing{Width: 2, ActiveColor: defaults.Border.ActiveColor,
		InactiveColor: Color{0x20 / 255.0, 0x20 / 255.0, 0x20 / 255.0, 1},
		UrgentColor:   defaults.Border.UrgentColor}); border != want {
		t.Errorf("layout border = %+v, want %+v", border, want)
	}
	if shadow.On || !shadow.DrawBehindWindow || shadow.OffsetX != 3 || shadow.OffsetY != 0 ||
		shadow.InactiveColor == nil || *shadow.InactiveColor != (Color{0, 0, 0, 0x40 / 255.0}) {
		t.Errorf("layout shadow = %+v, want off, drawn behind, offset 3,0 and an inactive colour", shadow)
	}
	if !defaults.Border.Off || defaults.Border.Width != 4 ||
		defaults.Border.ActiveColor != (Color{1, 200 / 255.0, 127 / 255.0, 1}) ||
		defaults.FocusRing.UrgentColor != (Color{155 / 255.0, 0, 0, 1}) {
		t.Errorf("defaults = border %+v ring %+v, want Niri's", defaults.Border, defaults.FocusRing)
	}

	workspace := cfg.Workspaces[0].Layout
	if workspace == nil || workspace.Border.Width == nil || *workspace.Border.Width != 8 ||
		workspace.Border.On || workspace.Border.Off || workspace.Border.ActiveColor != nil ||
		!workspace.FocusRing.Off || !workspace.Shadow.On || workspace.Shadow.Softness == nil ||
		*workspace.Shadow.Softness != 10 {
		t.Fatalf("workspace layout = %+v, want only the set fields", workspace)
	}

	rules := cfg.ResolveWindowRules("a", "t", UnmappedWindowState(false))
	if !rules.Border.Off || rules.Border.ActiveColor == nil || *rules.Border.ActiveColor != red ||
		rules.FocusRing.Width == nil || *rules.FocusRing.Width != 6 ||
		!rules.Shadow.On || rules.Shadow.Color == nil || *rules.Shadow.Color != green ||
		rules.DrawBorderWithBackground == nil || *rules.DrawBorderWithBackground {
		t.Errorf("rules for a/t = %+v, want the parts merged in rule order", rules)
	}

	// The rule's one colour keeps the workspace's width and the layout's other colours.
	got := border.Merged(workspace.Border).Merged(cfg.ResolveWindowRules("a", "", UnmappedWindowState(false)).Border)
	if got.Off || got.Width != 8 || got.ActiveColor != red || got.InactiveColor != border.InactiveColor {
		t.Errorf("merged border = %+v, want on, width 8, red active and the layout's inactive colour", got)
	}
	if got := border.Merged(workspace.Border).Merged(rules.Border); !got.Off {
		t.Errorf("a rule's off did not turn the border off: %+v", got)
	}
	if got := ring.Merged(workspace.FocusRing).Merged(rules.FocusRing); !got.Off || got.Width != 6 {
		t.Errorf("merged focus ring = %+v, want off with width 6", got)
	}
	if got := ring.Merged(BorderRule{On: true}); got.Off {
		t.Errorf("on did not turn the focus ring back on: %+v", got)
	}
	gotShadow := shadow.Merged(workspace.Shadow).Merged(rules.Shadow)
	if !gotShadow.On || gotShadow.Softness != 10 || gotShadow.Color != green || !gotShadow.DrawBehindWindow {
		t.Errorf("merged shadow = %+v, want on, softness 10, green and drawn behind", gotShadow)
	}

	gradients, err := Parse("gradients.kdl", []byte(`
layout { border { active-gradient from="#000" to="#fff"; }; }
window-rule { focus-ring { urgent-gradient from="#000" to="#fff"; }; }
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(gradients.Warnings) != 0 || gradients.Layout.Border.Gradients.Active == nil ||
		gradients.WindowRules[0].Decorations.FocusRing.Gradients.Urgent == nil {
		t.Errorf("warnings = %v, border gradients = %+v, want them read without a warning",
			gradients.Warnings, gradients.Layout.Border.Gradients)
	}
	blue, first, second := Color{B: 1, A: 1}, &Gradient{Angle: 1}, &Gradient{Angle: 2}
	graded := FocusRing{Gradients: Gradients{Active: first, Inactive: first, Urgent: first}}.Merged(
		BorderRule{ActiveColor: &blue, UrgentColor: &blue, Gradients: Gradients{Urgent: second}})
	if want := (Gradients{Inactive: first, Urgent: second}); graded.Gradients != want {
		t.Errorf("merged gradients = %+v, want a color to replace one and a gradient to win", graded.Gradients)
	}

	for src, want := range map[string]string{
		`window-rule { border { width -1; }; }`:                 "width",
		`window-rule { shadow { softness 2000; }; }`:            "softness",
		`window-rule { draw-border-with-background "yes"; }`:    "boolean",
		`workspace "w" { layout { focus-ring { size 1; }; }; }`: "unexpected node",
		`layout { border 1 {}; }`:                               "takes child",
	} {
		if _, err := Parse("bad-decoration.kdl", []byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) error = %v, want containing %q", src, err, want)
		}
	}
}

func TestNiriTabIndicatorIsParsedAndMerged(t *testing.T) {
	cfg, err := Parse("tab-indicator.kdl", []byte(`
layout {
    tab-indicator {
        hide-when-single-tab
        place-within-column false
        gap -2
        width 6
        length total-proportion=1.0
        position "top"
        gaps-between-tabs 2
        corner-radius 3
        active-color "#ff0000"
    }
}
workspace "w" {
    layout {
        tab-indicator { place-within-column; width 10; }
    }
}
window-rule {
    match app-id="a"
    tab-indicator { urgent-color "#0000ff"; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("supported tab indicator keys produced warnings: %v", cfg.Warnings)
	}
	red, blue := Color{1, 0, 0, 1}, Color{0, 0, 1, 1}
	if got := Default().Layout.TabIndicator; got.Off || got.Gap != 5 || got.Width != 4 || got.Length != 0.5 ||
		got.Position != TabIndicatorLeft || got.ActiveColor != nil {
		t.Errorf("default tab indicator = %+v, want Niri's", got)
	}
	got := cfg.Layout.TabIndicator
	if got.Off || !got.HideWhenSingleTab || got.PlaceWithinColumn || got.Gap != -2 || got.Width != 6 ||
		got.Length != 1 || got.Position != TabIndicatorTop || got.GapsBetweenTabs != 2 || got.CornerRadius != 3 ||
		got.ActiveColor == nil || *got.ActiveColor != red || got.InactiveColor != nil {
		t.Errorf("layout tab indicator = %+v", got)
	}
	merged := got.Merged(cfg.Workspaces[0].Layout.TabIndicator)
	if !merged.PlaceWithinColumn || merged.Width != 10 || merged.Gap != -2 || !merged.HideWhenSingleTab {
		t.Errorf("workspace tab indicator = %+v, want place-within-column and width 10 over the layout", merged)
	}
	rule := cfg.ResolveWindowRules("a", "", UnmappedWindowState(false)).TabIndicator
	if withRule := merged.Merged(rule); withRule.UrgentColor == nil || *withRule.UrgentColor != blue ||
		*withRule.ActiveColor != red || withRule.Width != 10 {
		t.Errorf("rule tab indicator = %+v, want the urgent colour over the workspace's", withRule)
	}
	if bare, err := Parse("length.kdl", []byte(`layout { tab-indicator { length; }; }`)); err != nil ||
		bare.Layout.TabIndicator.Length != 0.5 {
		t.Errorf("length without total-proportion = %v, %v; want Niri's 0.5", bare, err)
	}

	for src, want := range map[string]string{
		`window-rule { tab-indicator { width 4; }; }`:           "unexpected node",
		`layout { tab-indicator { position "middle"; }; }`:      "position",
		`layout { tab-indicator { width -1; }; }`:               "width",
		`layout { tab-indicator { hide-when-single-tab 1; }; }`: "boolean",
		`layout { tab-indicator { length proportion=1; }; }`:    "length",
	} {
		if _, err := Parse("bad-tab-indicator.kdl", []byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) error = %v, want containing %q", src, err, want)
		}
	}
}

func TestNiriLayerRuleAppearanceIsParsedAndResolved(t *testing.T) {
	cfg, err := Parse("layer-rules.kdl", []byte(`
layer-rule {
    match namespace="^panel$"
    opacity 0.5
    geometry-corner-radius 8
    shadow { on; softness 10; }
    block-out-from "screencast"
    background-effect { blur true; xray true; }
}
layer-rule {
    match namespace="^panel$"
    opacity 0.75
    shadow { spread 2; }
    background-effect { xray false; }
    background-effect { blur false; }
}
window-rule {
    match app-id="a"
    background-effect { blur true; xray true; }
}
window-rule {
    match app-id="a"
    background-effect { xray false; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("supported layer rule keys produced warnings: %v", cfg.Warnings)
	}
	panel := cfg.ResolveLayerRules("panel", LayerState{})
	if panel.Opacity == nil || *panel.Opacity != 0.75 ||
		panel.GeometryCornerRadius == nil || *panel.GeometryCornerRadius != (CornerRadius{8, 8, 8, 8}) ||
		!panel.Shadow.On || panel.Shadow.Softness == nil || *panel.Shadow.Softness != 10 ||
		panel.Shadow.Spread == nil || *panel.Shadow.Spread != 2 ||
		panel.BackgroundEffect.Blur == nil || *panel.BackgroundEffect.Blur ||
		panel.BackgroundEffect.Xray == nil || *panel.BackgroundEffect.Xray {
		t.Errorf("panel layer rules = %+v, want the later rule over the earlier, field by field", panel)
	}
	if !panel.BlocksCapture(CaptureCast) || panel.BlocksCapture(CaptureScreen) || panel.BlocksCapture(CaptureDisplay) {
		t.Error("block-out-from screencast should hide the layer from casts only")
	}
	if other := cfg.ResolveLayerRules("other", LayerState{}); other.Opacity != nil || other.Shadow.On || other.BlockOutFrom != nil {
		t.Errorf("unmatched layer got rules = %+v", other)
	}
	window := cfg.ResolveWindowRules("a", "", UnmappedWindowState(false)).BackgroundEffect
	if window.Blur == nil || !*window.Blur || window.Xray == nil || *window.Xray {
		t.Errorf("window background effect = %+v, want blur true and xray false", window)
	}

	effects, err := Parse("effects.kdl", []byte(`
layer-rule { background-effect { noise 0.1; }; }
window-rule { background-effect { saturation 2; noise 0.3; }; popups { background-effect { saturation 0; }; }; }
window-rule { background-effect { noise 0; }; }
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(effects.Warnings) != 0 {
		t.Errorf("own noise and saturation warn: %v", effects.Warnings)
	}
	layer := effects.ResolveLayerRules("a", LayerState{}).BackgroundEffect
	if layer.Noise == nil || *layer.Noise != 0.1 || layer.Saturation != nil {
		t.Errorf("layer background effect = %+v, want noise 0.1 only", layer)
	}
	resolved := effects.ResolveWindowRules("a", "", UnmappedWindowState(false))
	window = resolved.BackgroundEffect
	if window.Noise == nil || *window.Noise != 0 || window.Saturation == nil || *window.Saturation != 2 {
		t.Errorf("window background effect = %+v, want the later noise 0 and saturation 2", window)
	}
	if popups := resolved.Popups.BackgroundEffect; popups.Saturation == nil || *popups.Saturation != 0 || popups.Noise != nil {
		t.Errorf("popups background effect = %+v, want saturation 0 only", popups)
	}
	for src, want := range map[string]string{
		`layer-rule { opacity "x"; }`:                        "opacity",
		`layer-rule { block-out-from "everything"; }`:        "screen-capture or screencast",
		`window-rule { background-effect { blur 1; }; }`:     "boolean",
		`layer-rule { background-effect { xray "yes"; }; }`:  "boolean",
		`layer-rule { background-effect { glow true; }; }`:   "unexpected node",
		`window-rule { background-effect { noise 2000; }; }`: "noise",
	} {
		if _, err := Parse("bad-layer-rule.kdl", []byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) error = %v, want containing %q", src, err, want)
		}
	}
}

func TestM6RulesRejectBadRegexDuplicateNamesAndValues(t *testing.T) {
	for src, want := range map[string]string{
		`window-rule { match app-id="["; }`:                       "regular expression",
		`workspace "Work"; workspace "work";`:                     "duplicate workspace name",
		`window-rule { open-floating "yes"; }`:                    "boolean",
		`layer-rule { match namespace="("; }`:                     "regular expression",
		`window-rule { default-column-width { fixed -1; }; }`:     "whole number",
		`window-rule { default-column-width { proportion 1; }; }`: "decimal number",
	} {
		if _, err := Parse("bad-m6.kdl", []byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) error = %v, want containing %q", src, err, want)
		}
	}
}

func TestM6WindowRulesAcceptEmptyDefaultSizes(t *testing.T) {
	cfg, err := Parse("empty-default-size.kdl", []byte(`
window-rule {
    match app-id="test"
    default-column-width {}
    default-window-height {}
}
`))
	if err != nil {
		t.Fatalf("Parse() rejected Niri's empty default sizes: %v", err)
	}
	if len(cfg.WindowRules) != 1 || cfg.WindowRules[0].DefaultColumnWidth == nil || cfg.WindowRules[0].DefaultWindowHeight == nil {
		t.Fatalf("empty size overrides = %+v, want both overrides preserved", cfg.WindowRules)
	}
	if !cfg.WindowRules[0].DefaultColumnWidth.WindowChooses || !cfg.WindowRules[0].DefaultWindowHeight.WindowChooses {
		t.Fatalf("empty size overrides = %+v, want client-chosen dimensions", cfg.WindowRules[0])
	}
}

func TestM6WorkspaceAndMonitorBindsAreApplied(t *testing.T) {
	cfg, err := Parse("m6-binds.kdl", []byte(`
binds {
    Mod+1 { focus-workspace "Work"; }
    Mod+N { set-workspace-name "Work"; }
    Mod+Shift+N { unset-workspace-name; }
    Mod+Alt+Right { move-column-to-monitor "DP-2"; }
    Mod+Alt+Left { move-column-to-monitor-left; }
    Mod+Alt+W { move-window-to-workspace "Work" focus=false; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 6 {
		t.Fatalf("bind count = %d, want 6: %+v", len(cfg.Binds), cfg.Binds)
	}
	if got := cfg.Binds[1].Actions[0].WorkspaceName; got != "Work" {
		t.Errorf("set-workspace-name = %q, want Work", got)
	}
	if got := reflect.ValueOf(cfg.Binds[3].Actions[0]).FieldByName("Output"); !got.IsValid() || got.String() != "DP-2" {
		t.Errorf("move-column-to-monitor output = %v, want DP-2", got)
	}
	if got := cfg.Binds[4].Actions[0].Name; got != "move-column-to-monitor-left" {
		t.Errorf("directional move = %q, want move-column-to-monitor-left", got)
	}
	if got := cfg.Binds[5].Actions[0]; got.WorkspaceName != "Work" ||
		!reflect.ValueOf(got).FieldByName("Focus").IsValid() || reflect.ValueOf(got).FieldByName("Focus").Bool() {
		t.Errorf("move-window-to-workspace = %+v, want Work with focus=false", got)
	}
}

func TestM6RelativeWorkspaceMoveBindsAreApplied(t *testing.T) {
	cfg, err := Parse("relative-workspace-binds.kdl", []byte(`
binds {
    Mod+Ctrl+Page_Down { move-column-to-workspace-down focus=false; }
    Mod+Ctrl+Page_Up { move-window-to-workspace-up; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 2 {
		t.Fatalf("relative workspace binds = %+v; want two", cfg.Binds)
	}
	if got := cfg.Binds[0].Actions[0]; got.Name != "move-column-to-workspace-down" || got.Focus {
		t.Errorf("move-column-to-workspace-down = %+v, want focus=false", got)
	}
	if got := cfg.Binds[1].Actions[0]; got.Name != "move-window-to-workspace-up" || !got.Focus {
		t.Errorf("move-window-to-workspace-up = %+v, want default focus=true", got)
	}
}

func TestParseRejectsMalformedM5Binds(t *testing.T) {
	for src, want := range map[string]string{
		`binds {
    Mod+Bogus+H { close-window; }
}`: "invalid modifier",
		`binds {
    Mod+Q { spawn; }
}`: "spawn needs a command",
		`input {
    mod-key "Meta"
}`: "invalid modifier",
		`layout {
    gaps -1
}`: "from 0 to",
		`cursor {
    xcursor-size 256
}`: "from 0 to 255",
	} {
		if _, err := Parse("m5-invalid.kdl", []byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) error = %v, want %q", src, err, want)
		}
	}
}

func TestParseM8SettingsAreApplied(t *testing.T) {
	cfg, err := Parse("m8.kdl", []byte(`
prefer-no-csd
layout {
    focus-ring {
        width 4
        active-color "#7fc8ff"
        inactive-color "#505050"
    }
    shadow {
        on
        softness 20
        spread 5
        offset x=0 y=5
    }
}
animations {
    window-open { spring damping-ratio=1.0 stiffness=700 epsilon=0.0001; }
    window-close { spring damping-ratio=1.0 stiffness=700 epsilon=0.1; }
    window-resize { spring damping-ratio=1.0 stiffness=800 epsilon=0.001; }
    window-movement { spring damping-ratio=1.0 stiffness=600 epsilon=0.0001; }
    overview-open-close { spring damping-ratio=1.0 stiffness=900 epsilon=0.0001; }
    workspace-switch { spring damping-ratio=1.0 stiffness=800 epsilon=0.00001; }
    horizontal-view-movement { spring damping-ratio=1.0 stiffness=700 epsilon=0.0001; }
}
window-rule {
    geometry-corner-radius 20
    clip-to-geometry true
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("M8 settings were reported unapplied: %v", cfg.Warnings)
	}
	if !cfg.PreferNoCSD {
		t.Error("prefer-no-csd was not applied")
	}
	if got := cfg.Layout.FocusRing; got.Off || got.Width != 4 ||
		got.ActiveColor != (Color{127.0 / 255, 200.0 / 255, 1, 1}) ||
		got.InactiveColor != (Color{80.0 / 255, 80.0 / 255, 80.0 / 255, 1}) {
		t.Errorf("focus ring = %+v", got)
	}
	if got := cfg.Layout.Shadow; !got.On || got.Softness != 20 || got.Spread != 5 || got.OffsetX != 0 || got.OffsetY != 5 {
		t.Errorf("shadow = %+v", got)
	}
	want := map[string]SpringConfig{
		"window-open":              {DampingRatio: 1, Stiffness: 700, Epsilon: 0.0001},
		"window-close":             {DampingRatio: 1, Stiffness: 700, Epsilon: 0.1},
		"window-resize":            {DampingRatio: 1, Stiffness: 800, Epsilon: 0.001},
		"window-movement":          {DampingRatio: 1, Stiffness: 600, Epsilon: 0.0001},
		"overview-open-close":      {DampingRatio: 1, Stiffness: 900, Epsilon: 0.0001},
		"workspace-switch":         {DampingRatio: 1, Stiffness: 800, Epsilon: 0.00001},
		"horizontal-view-movement": {DampingRatio: 1, Stiffness: 700, Epsilon: 0.0001},
	}
	got := map[string]Animation{
		"window-open": cfg.Animations.WindowOpen, "window-close": cfg.Animations.WindowClose,
		"window-resize": cfg.Animations.WindowResize, "window-movement": cfg.Animations.WindowMovement,
		"overview-open-close": cfg.Animations.OverviewOpenClose, "workspace-switch": cfg.Animations.WorkspaceSwitch,
		"horizontal-view-movement": cfg.Animations.HorizontalViewMovement,
	}
	for name, params := range want {
		if got[name].Off || got[name].Spring == nil || *got[name].Spring != params {
			t.Errorf("%s animation = %+v, want spring %+v", name, got[name], params)
		}
	}
	if got := cfg.ResolveWindowRules("app", "title", UnmappedWindowState(false)); got.GeometryCornerRadius == nil || *got.GeometryCornerRadius != (CornerRadius{20, 20, 20, 20}) ||
		got.ClipToGeometry == nil || !*got.ClipToGeometry {
		t.Errorf("window appearance rule = %+v", got)
	}
}

func TestM8WindowRuleCornersUseCSSOrderAndLastMatch(t *testing.T) {
	cfg, err := Parse("m8-rules.kdl", []byte(`
window-rule {
    geometry-corner-radius 1 2 3 4
    clip-to-geometry false
}
window-rule {
    match app-id="special"
    geometry-corner-radius 20
    clip-to-geometry true
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.ResolveWindowRules("other", "title", UnmappedWindowState(false)); got.GeometryCornerRadius == nil || *got.GeometryCornerRadius != (CornerRadius{1, 2, 3, 4}) ||
		got.ClipToGeometry == nil || *got.ClipToGeometry {
		t.Errorf("general window appearance = %+v", got)
	}
	if got := cfg.ResolveWindowRules("special", "title", UnmappedWindowState(false)); got.GeometryCornerRadius == nil || *got.GeometryCornerRadius != (CornerRadius{20, 20, 20, 20}) ||
		got.ClipToGeometry == nil || !*got.ClipToGeometry {
		t.Errorf("last matching window appearance = %+v", got)
	}
}

func TestPreferNoCSDAcceptsExplicitFalse(t *testing.T) {
	cfg, err := Parse("prefer-no-csd.kdl", []byte("prefer-no-csd false"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PreferNoCSD {
		t.Fatal("prefer-no-csd false enabled the preference")
	}
}

func TestClipboardDisablePrimary(t *testing.T) {
	for src, want := range map[string]bool{
		"":                                     false,
		"clipboard { disable-primary; }":       true,
		"clipboard { disable-primary false; }": false,
	} {
		cfg, err := Parse("clipboard.kdl", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.DisablePrimarySelection != want {
			t.Errorf("%q: DisablePrimarySelection = %v, want %v", src, cfg.DisablePrimarySelection, want)
		}
	}
}

func TestM8AnimationOffAndEasingSettings(t *testing.T) {
	// Niri rejects a repeated `animations` within one file, so the later
	// block that turns animations back on comes from an include.
	dir := t.TempDir()
	root := filepath.Join(dir, "config.kdl")
	for path, content := range map[string]string{
		root: `animations { off; }
include "animations.kdl"
`,
		filepath.Join(dir, "animations.kdl"): `animations {
    on
    window-open { off; }
    window-close {
        duration-ms 150
        curve "ease-out-expo"
    }
    slowdown 2
}
`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Animations.Off || !cfg.Animations.WindowOpen.Off {
		t.Errorf("global/per-kind animation off = %v/%v", cfg.Animations.Off, cfg.Animations.WindowOpen.Off)
	}
	if cfg.Animations.WindowClose.Spring != nil || cfg.Animations.WindowClose.Easing == nil || cfg.Animations.WindowClose.Unsupported || cfg.Animations.Slowdown == nil || *cfg.Animations.Slowdown != 2 {
		t.Errorf("easing or slowdown not applied: %+v", cfg.Animations)
	}
	for _, warning := range cfg.Warnings {
		if strings.HasPrefix(warning, "animations.") {
			t.Errorf("applied animation warns: %s", warning)
		}
	}
}

func TestParseRejectsInvalidM8Settings(t *testing.T) {
	for src, want := range map[string]string{
		`animations { window-open { spring damping-ratio=0.0 stiffness=700 epsilon=0.0001; }; }`: "damping ratio",
		`animations { window-open { spring damping-ratio=1.0 stiffness=0 epsilon=0.0001; }; }`:   "stiffness",
		`animations { window-open { spring damping-ratio=1.0 stiffness=700 epsilon=0.2; }; }`:    "epsilon",
		`layout { focus-ring { width -1; }; }`:                                                   "width",
		`layout { shadow { softness 1025; }; }`:                                                  "softness",
		`layout { focus-ring 1 {}; }`:                                                            "takes child",
		`layout { focus-ring { width 4 unit="px"; }; }`:                                          "width",
		`layout { shadow extra=true {}; }`:                                                       "takes child",
		`layout { shadow { softness 20 extra=true; }; }`:                                         "softness",
		`animations { slowdown 2 extra=true; }`:                                                  "slowdown",
		`animations { window-open { duration-ms 150 extra=true; }; }`:                            "duration-ms",
		`animations { window-open { custom-shader "shader" extra=true; }; }`:                     "custom-shader",
		`window-rule { geometry-corner-radius -1; }`:                                             "radius",
		`window-rule { clip-to-geometry "yes"; }`:                                                "boolean",
	} {
		if _, err := Parse("bad-m8.kdl", []byte(src)); err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) {
			t.Errorf("Parse(%q) error = %v, want containing %q", src, err, want)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for src, want := range map[string]string{
		`frobnicate 1`:                                 "unexpected node `frobnicate`",
		`spawn-at-startup`:                             "wrong number of arguments",
		`spawn-sh-at-startup "a" "b"`:                  "wrong number of arguments",
		`spawn-at-startup 1`:                           "not a string",
		`input { keyboard { repeat-rate 300; }; }`:     "from 0 to 255",
		`input { keyboard { xkb { colour "x"; }; }; }`: "unexpected node `colour`",
		`layout {`: "parse failed",
	} {
		_, err := Parse("t", []byte(src))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err %v, want it to mention %q", src, err, want)
		}
	}
}

func TestLoadMergesNestedIncludesAtTheirSourcePosition(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "config.kdl")
	outer := filepath.Join(dir, "parts", "outer.kdl")
	inner := filepath.Join(dir, "parts", "nested", "inner.kdl")
	for path, content := range map[string]string{
		root: `spawn-at-startup "root-before"
include "parts/outer.kdl"
include "missing-optional.kdl" optional=true
spawn-at-startup "root-after"
`,
		outer: `spawn-at-startup "outer-before"
include "nested/inner.kdl"
spawn-at-startup "outer-after"
`,
		inner: `spawn-at-startup "inner"
`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"root-before"}, {"outer-before"}, {"inner"}, {"outer-after"}, {"root-after"}}
	if !reflect.DeepEqual(c.SpawnAtStartup, want) {
		t.Errorf("spawn-at-startup = %q, want positional merge %q", c.SpawnAtStartup, want)
	}
}

func TestLoadLaterBindsOverrideIncludedBinds(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "config.kdl")
	base := filepath.Join(dir, "base.kdl")
	if err := os.WriteFile(base, []byte("binds {\n    Mod+Q { spawn \"old\"; }\n}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root, []byte("include \"base.kdl\"\nbinds {\n    Mod+Q { spawn \"new\"; }\n}"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Binds) != 1 || len(c.Binds[0].Actions) != 1 || !reflect.DeepEqual(c.Binds[0].Actions[0].Args, []string{"new"}) {
		t.Fatalf("binds = %+v, want the later bind only", c.Binds)
	}
}

func TestParseRejectsDuplicateBindsWithinSection(t *testing.T) {
	source := []byte(`binds {
    Mod+Q { spawn "one"; }
    Mod+Q { spawn "two"; }
}`)
	if _, err := Parse("duplicate-binds.kdl", source); err == nil {
		t.Fatal("Parse accepted duplicate binds in one section")
	}
}

func TestLoadWithSourcesTracksNestedAndOptionalIncludes(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "config.kdl")
	child := filepath.Join(dir, "parts", "child.kdl")
	grandchild := filepath.Join(dir, "parts", "nested", "inner.kdl")
	missing := filepath.Join(dir, "parts", "optional.kdl")
	for path, source := range map[string]string{
		root:       "include \"parts/child.kdl\"\ninclude \"parts/optional.kdl\" optional=true",
		child:      "include \"nested/inner.kdl\"",
		grandchild: "spawn-at-startup \"nested\"",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	result, err := LoadWithSources(root)
	if err != nil {
		t.Fatal(err)
	}
	if result.Root != filepath.Clean(root) {
		t.Fatalf("root = %q, want absolute root %q", result.Root, filepath.Clean(root))
	}
	want := []string{root, child, grandchild, missing}
	for i := range want {
		want[i] = filepath.Clean(want[i])
	}
	if !reflect.DeepEqual(result.Sources, want) {
		t.Fatalf("sources = %q, want %q", result.Sources, want)
	}
	if result.Config == nil || !reflect.DeepEqual(result.Config.SpawnAtStartup, [][]string{{"nested"}}) {
		t.Fatalf("loaded config = %+v, want nested config", result.Config)
	}
}

func TestLoadWithSourcesReportsMissingIncludeOnReadFailure(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "config.kdl")
	missing := filepath.Join(dir, "missing.kdl")
	if err := os.WriteFile(root, []byte("include \"missing.kdl\""), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := LoadWithSources(root)
	if err == nil {
		t.Fatal("LoadWithSources() unexpectedly loaded a missing required include")
	}
	want := []string{filepath.Clean(root), filepath.Clean(missing)}
	if !reflect.DeepEqual(result.Sources, want) {
		t.Fatalf("sources after failed include read = %q, want %q", result.Sources, want)
	}
}

func TestLoadWithSourcesReportsIncludeOnParseFailure(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "config.kdl")
	child := filepath.Join(dir, "broken.kdl")
	if err := os.WriteFile(root, []byte("include \"broken.kdl\""), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(child, []byte("binds {"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := LoadWithSources(root)
	if err == nil {
		t.Fatal("LoadWithSources() unexpectedly parsed a malformed include")
	}
	want := []string{filepath.Clean(root), filepath.Clean(child)}
	if !reflect.DeepEqual(result.Sources, want) {
		t.Fatalf("sources after include parse failure = %q, want %q", result.Sources, want)
	}
}

func TestLoadSwitchEventsMergeIncludedConfig(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.kdl")
	root := filepath.Join(dir, "config.kdl")
	if err := os.WriteFile(base, []byte("switch-events { lid-close { spawn \"old\"; }; tablet-mode-on { spawn \"tablet\" \"on\"; }; }"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root, []byte("include \"base.kdl\"\nswitch-events { lid-close { spawn \"new\"; }; lid-open { spawn \"open\"; }; tablet-mode-off { spawn \"tablet\" \"off\"; }; }"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(c.Warnings, "switch-events") {
		t.Fatalf("switch-events was left unapplied: %v", c.Warnings)
	}
	for name, want := range map[string][]string{
		"LidClose": {"new"}, "LidOpen": {"open"}, "TabletModeOn": {"tablet", "on"}, "TabletModeOff": {"tablet", "off"},
	} {
		var got []string
		switch name {
		case "LidOpen":
			got = c.SwitchEvents.LidOpen
		case "LidClose":
			got = c.SwitchEvents.LidClose
		case "TabletModeOn":
			got = c.SwitchEvents.TabletModeOn
		case "TabletModeOff":
			got = c.SwitchEvents.TabletModeOff
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("SwitchEvents.%s = %v, want %v", name, got, want)
		}
	}
}

func TestParseRejectsDuplicateSwitchEventsSections(t *testing.T) {
	source := []byte(`switch-events {
    lid-open { spawn "one"; }
}
switch-events {
    lid-close { spawn "two"; }
}`)
	if _, err := Parse("duplicate-switch-events.kdl", source); err == nil {
		t.Fatal("Parse accepted duplicate switch-events sections in one file")
	} else if !strings.Contains(err.Error(), "duplicate node") {
		t.Fatalf("Parse failed for the wrong reason: %v", err)
	}
}

func TestParseRejectsMalformedSwitchEvents(t *testing.T) {
	for _, source := range []string{
		"switch-events { lid-open { spawn; } }",
		"switch-events { power-button { spawn \"power\"; } }",
		"switch-events { lid-open { spawn \"one\"; }; lid-open { spawn \"two\"; } }",
	} {
		if _, err := Parse("switch-events.kdl", []byte(source)); err == nil {
			t.Errorf("Parse(%q) succeeded, want malformed switch-events error", source)
		}
	}
}

func TestLoadRejectsRecursiveIncludes(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root.kdl")
	child := filepath.Join(dir, "child.kdl")
	if err := os.WriteFile(root, []byte(`include "child.kdl"`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(child, []byte(`include "root.kdl"`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "recursive include") {
		t.Fatalf("Load() error = %v, want recursive include", err)
	}
}

func TestLocate(t *testing.T) {
	dir := t.TempDir()
	user := filepath.Join(dir, "sysc-compositor", "config.kdl")
	env := map[string]string{"XDG_CONFIG_HOME": dir, "HOME": "/nonexistent"}
	getenv := func(k string) string { return env[k] }
	search := Locate("", getenv)
	if want := []string{user, "/etc/sysc-compositor/config.kdl"}; !reflect.DeepEqual(search.Search, want) || search.Named != "" {
		t.Fatalf("search: %+v, want %q", search, want)
	}
	if got := search.Resolve(); got != "" && got != "/etc/sysc-compositor/config.kdl" {
		t.Errorf("no user config: %q", got)
	}
	if err := os.MkdirAll(filepath.Dir(user), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(user, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// The search runs again, so a config created after startup is found.
	if got := search.Resolve(); got != user {
		t.Errorf("user config: %q, want %q", got, user)
	}
	env["SYSC_COMPOSITOR_CONFIG"] = "/from/env.kdl"
	if got := Locate("", getenv); got.Resolve() != "/from/env.kdl" || got.Search != nil {
		t.Errorf("SYSC_COMPOSITOR_CONFIG: %+v", got)
	}
	if got := Locate("/from/flag.kdl", getenv); got.Resolve() != "/from/flag.kdl" || got.Search != nil {
		t.Errorf("-c: %+v", got)
	}
}

func TestBlurDefaultsMatchNiriAndUnnamedFieldsStay(t *testing.T) {
	cfg, err := Parse("blur.kdl", []byte(``))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Blur{Passes: 3, Offset: 3, Noise: 0.02, Saturation: 1.5}); cfg.Blur != want {
		t.Errorf("default blur = %+v, want Niri's %+v", cfg.Blur, want)
	}
	cfg, err = Parse("blur.kdl", []byte(`
blur {
    passes 2
    noise 0
    off
    saturation 1.2
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Blur{Off: true, Passes: 2, Offset: 3, Noise: 0, Saturation: 1.2}); cfg.Blur != want {
		t.Errorf("partial blur = %+v, want %+v (offset keeps its default)", cfg.Blur, want)
	}
	for _, warning := range cfg.Warnings {
		if warning == "blur" {
			t.Error("blur is still reported as accepted but not applied")
		}
	}
	if _, err := Parse("blur.kdl", []byte("blur {\n    noise 2\n}\n")); err == nil {
		t.Error("noise 2 parsed, want a range error")
	}
}

func TestBindAllowInhibitingAndToggleShortcutsInhibit(t *testing.T) {
	cfg, err := Parse("bind-inhibit.kdl", []byte(`
binds {
    Mod+Q { close-window; }
    Mod+Escape allow-inhibiting=false { toggle-keyboard-shortcuts-inhibit; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 2 {
		t.Fatalf("binds = %+v", cfg.Binds)
	}
	if cfg.Binds[0].IgnoresInhibit {
		t.Error("a bind without allow-inhibiting ignores inhibitors, want it inhibitable")
	}
	if !cfg.Binds[1].IgnoresInhibit || cfg.Binds[1].Actions[0].Name != "toggle-keyboard-shortcuts-inhibit" {
		t.Errorf("toggle bind = %+v, want allow-inhibiting=false kept", cfg.Binds[1])
	}
}

func TestScreenshotPathDefaultsToNiriAndTakesNull(t *testing.T) {
	cfg, err := Parse("shot.kdl", []byte(``))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ScreenshotPath == nil || *cfg.ScreenshotPath != DefaultScreenshotPath {
		t.Errorf("default screenshot-path = %v, want Niri's %q", cfg.ScreenshotPath, DefaultScreenshotPath)
	}
	cfg, err = Parse("shot.kdl", []byte("screenshot-path \"~/Shots/%Y.png\"\n"))
	if err != nil || cfg.ScreenshotPath == nil || *cfg.ScreenshotPath != "~/Shots/%Y.png" {
		t.Errorf("screenshot-path = %v, %v", cfg.ScreenshotPath, err)
	}
	cfg, err = Parse("shot.kdl", []byte("screenshot-path null\n"))
	if err != nil || cfg.ScreenshotPath != nil {
		t.Errorf("screenshot-path null = %v, %v; want nil", cfg.ScreenshotPath, err)
	}
	for _, w := range cfg.Warnings {
		if w == "screenshot-path" {
			t.Error("screenshot-path is still reported as not applied")
		}
	}
}

func TestScreenshotScreenBindProperties(t *testing.T) {
	cfg, err := Parse("shot.kdl", []byte(`
binds {
    Print { screenshot-screen; }
    Ctrl+Print { screenshot-screen write-to-disk=false show-pointer=false; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 2 {
		t.Fatalf("binds = %+v", cfg.Binds)
	}
	if a := cfg.Binds[0].Actions[0]; !a.WriteToDisk || !a.ShowPointer {
		t.Errorf("default screenshot-screen = %+v, want write-to-disk and show-pointer true", a)
	}
	if a := cfg.Binds[1].Actions[0]; a.WriteToDisk || a.ShowPointer {
		t.Errorf("screenshot-screen with both false = %+v", a)
	}
}

func TestScreenshotWindowBindDefaultsHideThePointer(t *testing.T) {
	cfg, err := Parse("shot.kdl", []byte("binds {\n    Alt+Print { screenshot-window; }\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 1 {
		t.Fatalf("binds = %+v", cfg.Binds)
	}
	if a := cfg.Binds[0].Actions[0]; !a.WriteToDisk || a.ShowPointer {
		t.Errorf("screenshot-window = %+v, want write-to-disk true and show-pointer false as in Niri", a)
	}
}

func TestScreenshotBindTakesShowPointerOnly(t *testing.T) {
	cfg, err := Parse("shot.kdl", []byte("binds {\n    Print { screenshot show-pointer=false; }\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 1 || cfg.Binds[0].Actions[0].ShowPointer {
		t.Fatalf("binds = %+v", cfg.Binds)
	}
	if _, err := Parse("shot.kdl", []byte("binds {\n    Print { screenshot write-to-disk=false; }\n}\n")); err == nil {
		t.Error("screenshot took write-to-disk, which Niri's screenshot action does not have")
	}
}

func TestQuitBindTakesSkipConfirmation(t *testing.T) {
	cfg, err := Parse("quit.kdl", []byte(`
binds {
    Mod+Shift+E { quit; }
    Ctrl+Alt+Delete { quit skip-confirmation=true; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Binds) != 2 {
		t.Fatalf("binds = %+v", cfg.Binds)
	}
	if a := cfg.Binds[0].Actions[0]; a.Name != "quit" || a.SkipConfirmation {
		t.Errorf("quit = %+v, want the confirmation", a)
	}
	if a := cfg.Binds[1].Actions[0]; !a.SkipConfirmation {
		t.Errorf("quit skip-confirmation=true = %+v", a)
	}
	for _, bad := range []string{"quit force=true", "quit skip-confirmation=1", "quit \"now\""} {
		if _, err := Parse("quit.kdl", []byte("binds {\n    Mod+Q { "+bad+"; }\n}\n")); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestExitConfirmationAnimationDefaultsToNiri(t *testing.T) {
	cfg, err := Parse("exit.kdl", []byte(``))
	if err != nil {
		t.Fatal(err)
	}
	if s := cfg.Animations.ExitConfirmationOpenClose.Spring; s == nil || *s != (SpringConfig{DampingRatio: 0.6, Stiffness: 500, Epsilon: 0.01}) {
		t.Errorf("default exit-confirmation-open-close = %+v", cfg.Animations.ExitConfirmationOpenClose)
	}
	cfg, err = Parse("exit.kdl", []byte(`
animations {
    exit-confirmation-open-close { spring damping-ratio=1.0 stiffness=800 epsilon=0.001; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if s := cfg.Animations.ExitConfirmationOpenClose.Spring; s == nil || *s != (SpringConfig{DampingRatio: 1, Stiffness: 800, Epsilon: 0.001}) {
		t.Errorf("exit-confirmation-open-close = %+v", cfg.Animations.ExitConfirmationOpenClose)
	}
	for _, w := range cfg.Warnings {
		if w == "animations.exit-confirmation-open-close" {
			t.Error("exit-confirmation-open-close is still reported as not applied")
		}
	}
}

func TestHotkeyOverlaySectionAndBindTitles(t *testing.T) {
	cfg, err := Parse("overlay.kdl", []byte(`
hotkey-overlay {
    skip-at-startup
    hide-not-bound
}
binds {
    Mod+T hotkey-overlay-title="Terminal" { spawn "foot"; }
    Mod+R hotkey-overlay-title=null { switch-preset-column-width; }
    Ctrl+Alt+Delete { quit skip-confirmation=true; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HotkeyOverlay != (HotkeyOverlay{SkipAtStartup: true, HideNotBound: true}) {
		t.Errorf("hotkey-overlay = %+v", cfg.HotkeyOverlay)
	}
	if len(cfg.OverlayBinds) != 3 {
		t.Fatalf("overlay binds = %+v", cfg.OverlayBinds)
	}
	if b := cfg.OverlayBinds[0]; b.Action != "spawn" || len(b.Args) != 1 || b.Title == nil || *b.Title != "Terminal" {
		t.Errorf("titled spawn = %+v", b)
	}
	// An action this compositor does not apply still reaches the overlay.
	if b := cfg.OverlayBinds[1]; b.Action != "switch-preset-column-width" || !b.TitleHidden || b.Title != nil {
		t.Errorf("null-titled bind = %+v", b)
	}
	if b := cfg.OverlayBinds[2]; b.Action != "quit" || !b.SkipConfirmation {
		t.Errorf("quit = %+v", b)
	}
	for _, w := range cfg.Warnings {
		if w == "hotkey-overlay" {
			t.Error("hotkey-overlay is still reported as not applied")
		}
	}
	for _, bad := range []string{"hotkey-overlay { show-always; }", "hotkey-overlay { skip-at-startup true; }",
		"binds {\n    Mod+T hotkey-overlay-title=1 { spawn \"foot\"; }\n}"} {
		if _, err := Parse("overlay.kdl", []byte(bad+"\n")); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// TestParseTablet decodes Niri's input.tablet section.
func TestParseTablet(t *testing.T) {
	cfg, err := Parse("tablet.kdl", []byte(`
input {
    tablet {
        off
        map-to-output "eDP-1"
        map-to-focused-output
        left-handed
        calibration-matrix 1.0 2.0 3.0 4.0 5.0 6.0
    }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	matrix := &CalibrationMatrix{1, 2, 3, 4, 5, 6}
	if want := (Tablet{Off: true, MapToOutput: "eDP-1", MapToFocusedOutput: true, LeftHanded: true, CalibrationMatrix: matrix}); !reflect.DeepEqual(cfg.Input.Tablet, want) {
		t.Errorf("tablet = %+v, want %+v", cfg.Input.Tablet, want)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("warnings = %v, want none", cfg.Warnings)
	}
	short, err := Parse("short.kdl", []byte("input { tablet { calibration-matrix 1 0 0; }; }\n"))
	if err != nil {
		t.Fatal(err)
	}
	if short.Input.Tablet.CalibrationMatrix != nil || !slices.Contains(short.Warnings, "input.tablet.calibration-matrix") {
		t.Errorf("a three-number matrix = %v, warnings %v, want none and a warning", short.Input.Tablet.CalibrationMatrix, short.Warnings)
	}
	plain, err := Parse("plain.kdl", []byte("input { tablet { map-to-output \"HDMI-A-1\"; }; }\n"))
	if err != nil {
		t.Fatal(err)
	}
	if plain.Input.Tablet != (Tablet{MapToOutput: "HDMI-A-1"}) || len(plain.Warnings) != 0 {
		t.Errorf("tablet = %+v, warnings %v", plain.Input.Tablet, plain.Warnings)
	}
	for _, bad := range []string{
		`input { tablet { map-to-output; }; }`,
		`input { tablet { off 1; }; }`,
		`input { tablet { calibration-matrix "x"; }; }`,
		`input { tablet { pressure-curve 1; }; }`,
	} {
		if _, err := Parse("bad.kdl", []byte(bad)); err == nil {
			t.Errorf("%s parsed", bad)
		}
	}
}

// TestParseTouch decodes Niri's input.touch section.
func TestParseTouch(t *testing.T) {
	cfg, err := Parse("touch.kdl", []byte(`
input {
    touch {
        off
        map-to-output "eDP-1"
        calibration-matrix 1.0 2.0 3.0 4.0 5.0 6.0
    }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	matrix := &CalibrationMatrix{1, 2, 3, 4, 5, 6}
	if want := (Touch{Off: true, MapToOutput: "eDP-1", CalibrationMatrix: matrix}); !reflect.DeepEqual(cfg.Input.Touch, want) {
		t.Errorf("touch = %+v, want %+v", cfg.Input.Touch, want)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("warnings = %v, want none", cfg.Warnings)
	}
	plain, err := Parse("plain.kdl", []byte("input { touch { map-to-output \"HDMI-A-1\"; }; }\n"))
	if err != nil {
		t.Fatal(err)
	}
	if plain.Input.Touch != (Touch{MapToOutput: "HDMI-A-1"}) || len(plain.Warnings) != 0 {
		t.Errorf("touch = %+v, warnings %v", plain.Input.Touch, plain.Warnings)
	}
	for _, bad := range []string{
		`input { touch { map-to-output; }; }`,
		`input { touch { off 1; }; }`,
		`input { touch { calibration-matrix "x"; }; }`,
		`input { touch { map-to-focused-output; }; }`,
	} {
		if _, err := Parse("bad.kdl", []byte(bad)); err == nil {
			t.Errorf("%s parsed", bad)
		}
	}
}

// niriDefaultConfig is the pinned Niri checkout's default config; tests that
// read it skip where the checkout is absent (CI).
const niriDefaultConfig = "/home/nomadx/references/niri/resources/default-config.kdl"

func TestDefaultConfigNavigationBindsApply(t *testing.T) {
	data, err := os.ReadFile(niriDefaultConfig)
	if err != nil {
		t.Skipf("Niri's default config is not available: %v", err)
	}
	cfg, err := Parse("default-config.kdl", data)
	if err != nil {
		t.Fatal(err)
	}
	bound := map[string]bool{}
	for _, binding := range cfg.Binds {
		for _, action := range binding.Actions {
			bound[action.Name] = true
		}
	}
	for _, name := range []string{"focus-workspace-down", "focus-workspace-up", "move-workspace-down", "move-workspace-up"} {
		if !bound[name] {
			t.Errorf("default config's key bind for %s was not applied", name)
		}
	}
}

func TestScrollBindsParseWithCooldown(t *testing.T) {
	cfg, err := Parse("scroll.kdl", []byte(`
binds {
    Mod+WheelScrollDown cooldown-ms=150 { focus-workspace-down; }
    Mod+MouseMiddle { close-window; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	var wheel *Binding
	for i := range cfg.Binds {
		if cfg.Binds[i].Chord.Key == "WheelScrollDown" {
			wheel = &cfg.Binds[i]
		}
	}
	if wheel == nil || wheel.Chord.Trigger != bind.TriggerScroll || wheel.Cooldown != 150*time.Millisecond ||
		len(wheel.Actions) != 1 || wheel.Actions[0].Name != bind.ActionFocusWorkspaceDown {
		t.Fatalf("wheel bind = %+v, want a 150 ms scroll bind of focus-workspace-down", wheel)
	}
	if _, err := Parse("bad.kdl", []byte("binds {\n    Mod+T cooldown-ms=-1 { spawn \"foot\"; }\n}\n")); err == nil {
		t.Fatal("cooldown-ms=-1 parsed")
	}
}

func TestNiriWindowRuleOpenKeysAreParsedAndResolved(t *testing.T) {
	cfg, err := Parse("open-rules.kdl", []byte(`
window-rule {
    match app-id="firefox"
    open-maximized true
    open-maximized-to-edges true
    open-focused false
    min-width 400
    max-width 1200
    min-height 300
    max-height 900
    default-column-display "tabbed"
    default-floating-position x=100 y=50 relative-to="bottom-right"
    scroll-factor 0.5
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("the window rule keys of Niri still warn: %v", cfg.Warnings)
	}
	resolved := cfg.ResolveWindowRules("firefox", "page", UnmappedWindowState(false))
	if resolved.OpenMaximized == nil || !*resolved.OpenMaximized {
		t.Errorf("open-maximized = %+v, want true", resolved.OpenMaximized)
	}
	if resolved.OpenMaximizedToEdges == nil || !*resolved.OpenMaximizedToEdges {
		t.Errorf("open-maximized-to-edges = %+v, want true", resolved.OpenMaximizedToEdges)
	}
	if resolved.OpenFocused == nil || *resolved.OpenFocused {
		t.Errorf("open-focused = %+v, want false", resolved.OpenFocused)
	}
	if resolved.MinWidth == nil || *resolved.MinWidth != 400 || resolved.MaxWidth == nil || *resolved.MaxWidth != 1200 {
		t.Errorf("width limits = %+v, %+v, want 400 and 1200", resolved.MinWidth, resolved.MaxWidth)
	}
	if resolved.MinHeight == nil || *resolved.MinHeight != 300 || resolved.MaxHeight == nil || *resolved.MaxHeight != 900 {
		t.Errorf("height limits = %+v, %+v, want 300 and 900", resolved.MinHeight, resolved.MaxHeight)
	}
	if resolved.DefaultColumnDisplay == nil || *resolved.DefaultColumnDisplay != ColumnDisplayTabbed {
		t.Errorf("default-column-display = %+v, want tabbed", resolved.DefaultColumnDisplay)
	}
	position := resolved.DefaultFloatingPosition
	if position == nil || position.X != 100 || position.Y != 50 || position.RelativeTo != RelativeToBottomRight {
		t.Errorf("default-floating-position = %+v, want x=100 y=50 relative to bottom-right", position)
	}
	if resolved.ScrollFactor == nil || *resolved.ScrollFactor != 0.5 {
		t.Errorf("scroll-factor = %+v, want 0.5", resolved.ScrollFactor)
	}
	if other := cfg.ResolveWindowRules("other", "page", UnmappedWindowState(false)); other.OpenMaximized != nil {
		t.Errorf("a window that does not match got rules = %+v", other)
	}
}

func TestNiriWindowRuleOpenKeysRejectBadValues(t *testing.T) {
	for src, want := range map[string]string{
		`window-rule { min-width -5; }`:                                      "whole number",
		`window-rule { max-width 70000; }`:                                   "whole number",
		`window-rule { open-maximized "yes"; }`:                              "boolean",
		`window-rule { default-column-display "weird"; }`:                    "normal or tabbed",
		`window-rule { default-floating-position x="left"; }`:                "must be a number",
		`window-rule { default-floating-position relative-to="middle"; }`:    "relative-to must be one of",
		`window-rule { default-floating-position x=1 y=2 sideways="left"; }`: "unexpected default-floating-position property",
		`window-rule { scroll-factor 200; }`:                                 "greater than 0",
		`window-rule { scroll-factor 0; }`:                                   "greater than 0",
		`window-rule { scroll-factor "fast"; }`:                              "number",
	} {
		if _, err := Parse("bad-open-rules.kdl", []byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) error = %v, want containing %q", src, err, want)
		}
	}
}

func TestWindowRuleStatePropertiesAreParsed(t *testing.T) {
	cfg, err := Parse("state-rules.kdl", []byte(`
window-rule {
    match is-focused=true
    match is-urgent=true
    match is-active-in-column=true
    match is-floating=true
    match at-startup=true
    open-maximized true
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("the state match properties still warn: %v", cfg.Warnings)
	}
	if len(cfg.WindowRules) != 1 {
		t.Fatalf("window rules = %d, want 1", len(cfg.WindowRules))
	}
	matches := cfg.WindowRules[0].Matches
	if len(matches) != 5 {
		t.Fatalf("match lines = %d, want 5", len(matches))
	}
	for i, want := range []struct {
		name string
		got  *bool
	}{
		{"is-focused", matches[0].IsFocused},
		{"is-urgent", matches[1].IsUrgent},
		{"is-active-in-column", matches[2].IsActiveInColumn},
		{"is-floating", matches[3].IsFloating},
		{"at-startup", matches[4].AtStartup},
	} {
		if want.got == nil {
			t.Errorf("match line %d did not parse %s", i, want.name)
			continue
		}
		if !*want.got {
			t.Errorf("match line %d parsed %s = false, want true", i, want.name)
		}
	}
}

func TestWindowRuleStatePropertiesMatchTheWindowState(t *testing.T) {
	for _, tc := range []struct {
		match string
		state WindowState
		want  bool
	}{
		{"is-focused=true", WindowState{IsFocused: true}, true},
		{"is-focused=true", WindowState{IsFocused: false}, false},
		{"is-focused=false", WindowState{IsFocused: false}, true},
		{"is-urgent=true", WindowState{IsUrgent: true}, true},
		{"is-urgent=true", WindowState{IsUrgent: false}, false},
		{"is-active-in-column=true", WindowState{IsActiveInColumn: true}, true},
		{"is-active-in-column=true", WindowState{IsActiveInColumn: false}, false},
		{"is-floating=true", WindowState{IsFloating: true}, true},
		{"is-floating=true", WindowState{IsFloating: false}, false},
		{"at-startup=true", WindowState{AtStartup: true}, true},
		{"at-startup=true", WindowState{AtStartup: false}, false},
	} {
		src := "window-rule {\n    match " + tc.match + "\n    open-maximized true\n}\n"
		cfg, err := Parse("state-rule.kdl", []byte(src))
		if err != nil {
			t.Fatalf("Parse(%q): %v", src, err)
		}
		if len(cfg.Warnings) != 0 {
			t.Fatalf("Parse(%q) warned: %v", src, cfg.Warnings)
		}
		resolved := cfg.ResolveWindowRules("app", "title", tc.state)
		got := resolved.OpenMaximized != nil && *resolved.OpenMaximized
		if got != tc.want {
			t.Errorf("match %s against %+v applied = %v, want %v", tc.match, tc.state, got, tc.want)
		}
	}
}

func TestWindowRuleActiveAndCastTargetPropertiesAreParsed(t *testing.T) {
	cfg, err := Parse("active-rule.kdl", []byte(`
window-rule {
    match is-active=true
    open-maximized true
}
window-rule {
    match is-window-cast-target=false
    open-floating true
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("the active and cast target match properties still warn: %v", cfg.Warnings)
	}
	active := cfg.ResolveWindowRules("app", "title", WindowState{IsActive: true, IsActiveInColumn: true})
	if active.OpenMaximized == nil {
		t.Errorf("the active window rule did not apply to an active window")
	}
	if active.OpenFloating == nil {
		t.Errorf("the cast target rule did not apply to a window that is not a cast target")
	}
	other := cfg.ResolveWindowRules("app", "title", WindowState{IsActiveInColumn: true})
	if other.OpenMaximized != nil {
		t.Errorf("the active window rule applied to a window that is not active: %+v", other.OpenMaximized)
	}
	if other.OpenFloating == nil {
		t.Errorf("the cast target rule did not apply to a window that is not a cast target")
	}
}

func TestWindowRuleUnknownMatchPropertyIsRejected(t *testing.T) {
	src := `window-rule { match is-unknown=true; }`
	if _, err := Parse("bad-match.kdl", []byte(src)); err == nil || !strings.Contains(err.Error(), "unexpected match property") {
		t.Errorf("Parse(%q) error = %v, want an unknown match property error", src, err)
	}
}

// TestLayerRuleStateMatchesAreParsedAndEvaluated: a layer-rule match takes
// Niri's at-startup and layer properties next to the namespace, and they are
// ANDed within one match line.
func TestLayerRuleStateMatchesAreParsedAndEvaluated(t *testing.T) {
	cfg, err := Parse("layer-state.kdl", []byte(`
layer-rule {
    match namespace="^waybar$" layer="top"
    opacity 0.5
}
layer-rule {
    match at-startup=true
    exclude layer="background"
    place-within-backdrop true
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("warnings = %q, want none", cfg.Warnings)
	}
	top := LayerState{Layer: LayerTop}
	if got := cfg.ResolveLayerRules("waybar", top).Opacity; got == nil || *got != 0.5 {
		t.Errorf("waybar on top: opacity = %v, want 0.5", got)
	}
	if got := cfg.ResolveLayerRules("waybar", LayerState{Layer: LayerBottom}).Opacity; got != nil {
		t.Errorf("waybar on bottom: opacity = %v, want none", *got)
	}
	if !cfg.ResolveLayerRules("panel", LayerState{Layer: LayerTop, AtStartup: true}).PlaceWithinBackdrop {
		t.Error("a top layer at startup did not match at-startup=true")
	}
	if cfg.ResolveLayerRules("panel", top).PlaceWithinBackdrop {
		t.Error("a layer after startup matched at-startup=true")
	}
	if cfg.ResolveLayerRules("wall", LayerState{Layer: LayerBackground, AtStartup: true}).PlaceWithinBackdrop {
		t.Error("the excluded background layer matched")
	}
	for _, src := range []string{
		`layer-rule { match layer="middle"; }`,
		`layer-rule { match layer=1; }`,
		`layer-rule { match at-startup="yes"; }`,
	} {
		if _, err := Parse("bad.kdl", []byte(src)); err == nil {
			t.Errorf("%s parsed, want an error", src)
		}
	}
}

// TestNiriWindowRuleTiledStateIsParsedAndResolved: tiled-state overrides the
// tiled state the compositor would derive from the decoration mode, and the
// last matching rule wins.
func TestNiriWindowRuleTiledStateIsParsedAndResolved(t *testing.T) {
	cfg, err := Parse("tiled.kdl", []byte(`
window-rule {
    tiled-state true
}
window-rule {
    match app-id="^round$"
    tiled-state false
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("warnings = %q, want none", cfg.Warnings)
	}
	state := UnmappedWindowState(false)
	if got := cfg.ResolveWindowRules("term", "", state).TiledState; got == nil || !*got {
		t.Errorf("term tiled-state = %v, want true", got)
	}
	if got := cfg.ResolveWindowRules("round", "", state).TiledState; got == nil || *got {
		t.Errorf("round tiled-state = %v, want false", got)
	}
	if got := ResolveWindowRules(nil, "term", "", state).TiledState; got != nil {
		t.Errorf("no rule: tiled-state = %v, want unset", *got)
	}
	if _, err := Parse("bad.kdl", []byte(`window-rule { tiled-state "yes"; }`)); err == nil {
		t.Error("a string tiled-state parsed, want an error")
	}
}

// TestNiriPopupsRuleIsParsedAndResolved: the popups part of a window or layer
// rule merges field by field in rule order, as Niri's ResolvedPopupsRules.
func TestNiriPopupsRuleIsParsedAndResolved(t *testing.T) {
	cfg, err := Parse("popups.kdl", []byte(`
window-rule {
    popups {
        opacity 0.5
        geometry-corner-radius 6
        background-effect { xray true; }
    }
}
window-rule {
    match app-id="^menu$"
    popups {
        background-effect { blur true; xray false; }
    }
}
layer-rule {
    match namespace="^bar$"
    popups { opacity 0.25; }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("warnings = %q, want none", cfg.Warnings)
	}
	popups := cfg.ResolveWindowRules("menu", "", UnmappedWindowState(false)).Popups
	if popups.Opacity == nil || *popups.Opacity != 0.5 {
		t.Errorf("popup opacity = %v, want 0.5 kept from the first rule", popups.Opacity)
	}
	if popups.GeometryCornerRadius == nil || popups.GeometryCornerRadius[0] != 6 {
		t.Errorf("popup corner radius = %+v, want 6", popups.GeometryCornerRadius)
	}
	if popups.BackgroundEffect.Blur == nil || !*popups.BackgroundEffect.Blur {
		t.Errorf("popup blur = %v, want true", popups.BackgroundEffect.Blur)
	}
	if popups.BackgroundEffect.Xray == nil || *popups.BackgroundEffect.Xray {
		t.Errorf("popup xray = %v, want false from the later rule", popups.BackgroundEffect.Xray)
	}
	if got := cfg.ResolveLayerRules("bar", LayerState{}).Popups.Opacity; got == nil || *got != 0.25 {
		t.Errorf("layer popup opacity = %v, want 0.25", got)
	}
	for _, src := range []string{
		`window-rule { popups { opacity "half"; } }`,
		`window-rule { popups { geometry-corner-radius -1; } }`,
		`layer-rule { popups 1; }`,
		`window-rule { popups { shadow { on; }; }; }`,
	} {
		if _, err := Parse("bad.kdl", []byte(src)); err == nil {
			t.Errorf("%s parsed, want an error", src)
		}
	}
}

// TestNiriBabaIsFloatIsParsedAndResolved: baba-is-float applies to window
// and layer rules, and the last matching rule wins.
func TestNiriBabaIsFloatIsParsedAndResolved(t *testing.T) {
	cfg, err := Parse("baba.kdl", []byte(`
window-rule {
    baba-is-float true
}
window-rule {
    match app-id="^still$"
    baba-is-float false
}
layer-rule {
    match namespace="^bar$"
    baba-is-float true
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("warnings = %q, want none", cfg.Warnings)
	}
	state := UnmappedWindowState(false)
	if got := cfg.ResolveWindowRules("term", "", state).BabaIsFloat; got == nil || !*got {
		t.Errorf("term baba-is-float = %v, want true", got)
	}
	if got := cfg.ResolveWindowRules("still", "", state).BabaIsFloat; got == nil || *got {
		t.Errorf("still baba-is-float = %v, want false", got)
	}
	if !cfg.ResolveLayerRules("bar", LayerState{}).BabaIsFloat || cfg.ResolveLayerRules("other", LayerState{}).BabaIsFloat {
		t.Error("the layer rule's baba-is-float did not reach only the bar")
	}
	for _, src := range []string{`window-rule { baba-is-float 1; }`, `layer-rule { baba-is-float "yes"; }`} {
		if _, err := Parse("bad.kdl", []byte(src)); err == nil {
			t.Errorf("%s parsed, want an error", src)
		}
	}
}

func TestOverviewWorkspaceShadowParsesWithoutWarnings(t *testing.T) {
	cfg, err := Parse("overview.kdl", []byte(`overview { workspace-shadow { softness 10; spread 30; offset x=40 y=0; color "#ff0000"; }; }`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("workspace shadow warns: %v", cfg.Warnings)
	}
	shadow := cfg.Overview.WorkspaceShadow
	if !shadow.On || shadow.Softness != 10 || shadow.Spread != 30 || shadow.OffsetX != 40 || shadow.OffsetY != 0 || shadow.Color != (Color{1, 0, 0, 1}) {
		t.Fatalf("workspace shadow = %+v", shadow)
	}
	defaults := Default().Overview.WorkspaceShadow
	if !defaults.On || defaults.Softness != 40 || defaults.Spread != 10 || defaults.OffsetY != 10 || defaults.Color.A != 80.0/255 {
		t.Fatalf("default workspace shadow = %+v", defaults)
	}
	off, err := Parse("off.kdl", []byte(`overview { workspace-shadow { off; }; }`))
	if err != nil || off.Overview.WorkspaceShadow.On {
		t.Fatalf("off shadow = %+v, %v", off, err)
	}
	for _, src := range []string{
		`overview { workspace-shadow { softness -1; }; }`,
		`overview { workspace-shadow { offset z=1; }; }`,
		`overview { workspace-shadow { color "invalid"; }; }`,
		`overview { workspace-shadow { draw-behind-window true; }; }`,
	} {
		if _, err := Parse("bad.kdl", []byte(src)); err == nil {
			t.Errorf("accepted invalid shadow: %s", src)
		}
	}
}

func TestInsertHintGradientParsesWithoutWarnings(t *testing.T) {
	cfg, err := Parse("gradient.kdl", []byte(`layout { insert-hint { gradient from="#ff000080" to="#0000ff" angle=90 relative-to="workspace-view" in="oklch longer hue"; }; }`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("gradient warns: %v", cfg.Warnings)
	}
	for _, source := range []string{
		`layout { insert-hint { gradient from="#f00"; }; }`,
		`layout { insert-hint { gradient from="#f00" to="#00f" angle=0.5; }; }`,
		`layout { insert-hint { gradient from="#f00" to="#00f" relative-to="output"; }; }`,
		`layout { insert-hint { gradient from="#f00" to="#00f" in="oklch sideways hue"; }; }`,
	} {
		if _, err := Parse("bad.kdl", []byte(source)); err == nil {
			t.Errorf("accepted invalid gradient: %s", source)
		}
	}
}

func TestDndEdgeWorkspaceSwitchConfig(t *testing.T) {
	cfg, err := Parse("dnd.kdl", []byte(`gestures { dnd-edge-workspace-switch { trigger-height 40; delay-ms 20; max-speed 150000; }; }`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("DND workspace switch warns: %v", cfg.Warnings)
	}
	for _, source := range []string{`gestures { dnd-edge-workspace-switch { trigger-height -1; }; }`, `gestures { dnd-edge-workspace-switch { delay-ms 0.1; }; }`, `gestures { dnd-edge-workspace-switch { trigger-width 10; }; }`} {
		if _, err := Parse("bad.kdl", []byte(source)); err == nil {
			t.Errorf("invalid DND config accepted: %s", source)
		}
	}
}
