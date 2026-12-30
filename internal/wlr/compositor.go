package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE -I${SRCDIR}/protocols

#include <stdlib.h>

#include <wlr/backend.h>
#include <wlr/backend/multi.h>
#include <wlr/backend/session.h>
#include <wlr/backend/wayland.h>
#include <wlr/render/allocator.h>
#include <wlr/render/wlr_renderer.h>
#include <wlr/types/wlr_output_management_v1.h>
#include <wlr/types/wlr_color_management_v1.h>
#include <wlr/types/wlr_compositor.h>
#include <wlr/types/wlr_cursor.h>
#include <wlr/types/wlr_input_device.h>
#include <wlr/types/wlr_keyboard.h>
#include <wlr/types/wlr_keyboard_group.h>
#include <wlr/types/wlr_pointer.h>
#include <wlr/types/wlr_pointer_gestures_v1.h>
#include <wlr/types/wlr_content_type_v1.h>
#include <wlr/types/wlr_cursor.h>
#include <wlr/types/wlr_data_device.h>
#include <wlr/types/wlr_drm_lease_v1.h>
#include <wlr/types/wlr_fractional_scale_v1.h>
#include <wlr/types/wlr_gamma_control_v1.h>
#include <wlr/types/wlr_layer_shell_v1.h>
#include <wlr/types/wlr_idle_inhibit_v1.h>
#include <wlr/types/wlr_idle_notify_v1.h>
#include <wlr/types/wlr_keyboard_shortcuts_inhibit_v1.h>
#include <wlr/types/wlr_input_method_v2.h>
#include <wlr/types/wlr_linux_dmabuf_v1.h>
#include <wlr/types/wlr_linux_drm_syncobj_v1.h>
#include <wlr/types/wlr_text_input_v3.h>
#include <wlr/types/wlr_pointer_constraints_v1.h>
#include <wlr/types/wlr_relative_pointer_v1.h>
#include <wlr/types/wlr_output_layout.h>
#include <wlr/types/wlr_scene.h>
#include <wlr/types/wlr_seat.h>
#include <wlr/types/wlr_shm.h>
#include <wlr/types/wlr_subcompositor.h>
#include <wlr/types/wlr_tablet_v2.h>
#include <wlr/types/wlr_tearing_control_v1.h>
#include <wlr/types/wlr_viewporter.h>
#include <wlr/types/wlr_xdg_foreign_registry.h>
#include <wlr/types/wlr_xdg_foreign_v2.h>
#include <wlr/types/wlr_xdg_output_v1.h>
#include <wlr/types/wlr_xdg_activation_v1.h>
#include <wlr/types/wlr_xdg_shell.h>
#include <wlr/types/wlr_xcursor_manager.h>

// Global versions match what Niri 26.04 advertises (wayland-info on the host,
// 2026-10-16), capped by wlroots 0.20. sysc-shell needs layer-shell 4 at
// least and binds no higher.
const uint32_t sysc_compositor_version = 6;
const uint32_t sysc_shm_version = 2;
const uint32_t sysc_xdg_version = 7;
const uint32_t sysc_layer_shell_version = 5;
const uint32_t sysc_dmabuf_version = 5;

// The automatically selected backend can wrap a nested Wayland backend in a
// multi-backend, so inspect its children before choosing the nested Mod key.
static void sysc_backend_find_wayland(struct wlr_backend *backend, void *data) {
	bool *nested = data;
	if (*nested) {
		return;
	}
	if (wlr_backend_is_wl(backend)) {
		*nested = true;
	} else if (wlr_backend_is_multi(backend)) {
		wlr_multi_for_each_backend(backend, sysc_backend_find_wayland, data);
	}
}

static bool sysc_backend_is_nested(struct wlr_backend *backend) {
	bool nested = false;
	sysc_backend_find_wayland(backend, &nested);
	return nested;
}

// xdg-foreign parents a window to another client's, as portal dialogs need.
// wlroots keeps the registry until the display goes.
static bool sysc_xdg_foreign_create(struct wl_display *display) {
	struct wlr_xdg_foreign_registry *registry = wlr_xdg_foreign_registry_create(display);
	return registry != NULL && wlr_xdg_foreign_v2_create(display, registry) != NULL;
}

// The scene sends each surface its output's fractional scale itself
// (types/scene/surface.c in 0.20), so the manager needs nothing else.
static bool sysc_fractional_scale_create(struct wl_display *display) {
	return wlr_fractional_scale_manager_v1_create(display, 1) != NULL;
}

// dmabuf feedback comes from the scene: it tells clients which buffers can be
// scanned out on the output they are on. A renderer with no dmabuf texture
// formats (pixman) serves wl_shm clients only, so the global is left out, as
// wlr_renderer_init_wl_display does.
static bool sysc_dmabuf_create(struct wl_display *display,
		struct wlr_renderer *renderer, struct wlr_scene *scene) {
	if (wlr_renderer_get_texture_formats(renderer, WLR_BUFFER_CAP_DMABUF) == NULL) {
		return true;
	}
	struct wlr_linux_dmabuf_v1 *dmabuf = wlr_linux_dmabuf_v1_create_with_renderer(
			display, sysc_dmabuf_version, renderer);
	if (dmabuf == NULL) {
		return false;
	}
	wlr_scene_set_linux_dmabuf_v1(scene, dmabuf);
	return true;
}

// Explicit sync is offered only where it can be honoured, as wlroots and
// Mango require: the renderer must wait on acquire points (SceneFX's does on a
// DRM device with syncobj timelines) and the backend must take timelines.
// Elsewhere the global is left out and clients keep implicit sync.
static bool sysc_syncobj_create(struct wl_display *display, struct wlr_renderer *renderer,
		struct wlr_backend *backend, struct wlr_linux_drm_syncobj_manager_v1 **manager) {
	*manager = NULL;
	int drm_fd = wlr_renderer_get_drm_fd(renderer);
	if (drm_fd < 0 || !renderer->features.timeline || !backend->features.timeline) {
		return true;
	}
	*manager = wlr_linux_drm_syncobj_manager_v1_create(display, 1, drm_fd);
	return *manager != NULL;
}
*/
import "C"

import (
	"errors"
	"image"
	"os"
	"reflect"
	"runtime/cgo"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/a11y"
	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

// Compositor holds the wlroots object graph for one running server. Every
// method must be called on the thread that ran LockOSThread.
type Compositor struct {
	debugRuntime              debugRuntime
	resizeTransaction         *resizeTransaction
	collectingResize          int
	screenTransitions         map[unsafe.Pointer]*screenTransition
	animationShaders          *animationShaderSet
	debugConfig               config.Debug
	configNotification        config.ConfigNotification
	configNotice              configNotice
	workspaceAutoBackAndForth bool
	disablePowerKeyHandling   bool
	trackLayoutWindow         bool
	focusFollowsMouse         *config.FocusFollowsMouse
	warpMouseToFocus          *config.WarpMouseToFocus
	pointerHiding             pointerHiding
	tabletInRange             bool
	touchpadsOff              bool // by toggle-touchpad
	surfaceLayouts            map[unsafe.Pointer]*surfaceLayout
	suspend                   func()
	knownOutputs              map[string]config.OutputName
	applyingOutputConfigs     bool
	display                   *C.struct_wl_display
	globalFilter              unsafe.Pointer                     // struct sysc_global_filter
	drmLease                  *C.struct_wlr_drm_lease_v1_manager // nil without monitors to lease
	extWorkspaces             *extWorkspaces
	backend                   *C.struct_wlr_backend
	session                   *C.struct_wlr_session
	renderer                  *C.struct_wlr_renderer
	rendererLost              *Listener
	rendererRecoveryQueued    bool
	rendererBuffers           map[*C.struct_wlr_client_buffer]*rendererBuffer
	rendererSurfaces          map[*C.struct_wlr_surface]*rendererSurface
	rendererCopies            int // commits whose pixels were copied, for tests
	alloc                     *C.struct_wlr_allocator
	comp                      *C.struct_wlr_compositor
	layout                    *C.struct_wlr_output_layout
	scene                     *C.struct_wlr_scene
	capture                   *captureProtocol
	pipewire                  *pipeWire
	casts                     map[uint64]*screenCast
	castTargetWindows         map[uint64]bool // the windows a cast shows, for is-window-cast-target
	dynamicCastID             uint64
	captureNodes              map[*C.struct_wlr_scene_node]*captureNodeOwner
	xdgDecorationManager      unsafe.Pointer
	kdeDecorationManager      unsafe.Pointer
	// toplevelDecorations maps each xdg toplevel to its xdg-decoration
	// object, which tells whether the window is server-side decorated.
	toplevelDecorations map[*C.struct_wlr_xdg_toplevel]*C.struct_wlr_xdg_toplevel_decoration_v1
	windowShadowTree    *C.struct_wlr_scene_tree
	windowAnimationTree *C.struct_wlr_scene_tree
	windowBorderTree    *C.struct_wlr_scene_tree
	tabIndicatorTree    *C.struct_wlr_scene_tree
	tabIndicatorNodes   []unsafe.Pointer
	// gradientNodes holds the decorations drawn as a gradient, by their node.
	gradientNodes      map[unsafe.Pointer]*gradientNode
	tabIndicatorHits   []tabIndicatorHit
	backgroundTree     *C.struct_wlr_scene_tree
	backdropLayerTree  *C.struct_wlr_scene_tree // place-within-backdrop surfaces, under backgroundTree
	blurBackdropTree   *C.struct_wlr_scene_tree
	blurBackdrops      map[unsafe.Pointer]*backdropBlur
	blurBackdropLayers map[*layerSurface]struct{}        // measured at the next repaint
	backgroundNodes    map[unsafe.Pointer]unsafe.Pointer // background-color fill per wlr_output
	windowFocusTree    *C.struct_wlr_scene_tree
	overviewTree       *C.struct_wlr_scene_tree
	insertHintTree     *C.struct_wlr_scene_tree
	insertHintNode     *C.struct_wlr_scene_rect
	insertHintImage    unsafe.Pointer
	seat               *C.struct_wlr_seat
	pointerGestures    *C.struct_wlr_pointer_gestures_v1
	xdgShell           *C.struct_wlr_xdg_shell
	xdgActivation      *C.struct_wlr_xdg_activation_v1
	layerShell         *C.struct_wlr_layer_shell_v1
	socketName         string
	listeners          map[*Listener]struct{}
	// tearingControl records each surface's presentation hint. Frames stay
	// vsynced whatever the hint unless the output allows tearing: Niri never
	// tears, and Mango and Hyprland only after a config opt-in.
	tearingControl *C.struct_wlr_tearing_control_manager_v1
	tearing        map[unsafe.Pointer]*tearing
	contentTypes   *C.struct_wlr_content_type_manager_v1
	tabletManager  *C.struct_wlr_tablet_manager_v2
	tablets        map[unsafe.Pointer]*tablet
	tabletTools    map[*C.struct_wlr_tablet_tool]*tabletTool
	tabletPads     map[unsafe.Pointer]*tabletPad
	activeTablet   *tablet
	tabletConfig   config.Tablet
	touchDevices   map[unsafe.Pointer]*touchDevice
	touchPoints    map[int32]*touchPoint
	touchConfig    config.Touch
	// touchUI is the finger driving the compositor's own UI through the
	// pointer, or nil.
	touchUI *touchUIFinger
	// syncobj is nil where the renderer or backend cannot take timelines.
	syncobj *C.struct_wlr_linux_drm_syncobj_manager_v1

	loop               *C.struct_wl_event_loop
	cursor             *C.struct_wlr_cursor
	xcursorManager     *C.struct_wlr_xcursor_manager
	sceneOutputs       map[unsafe.Pointer]*C.struct_wlr_scene_output
	mapped             map[unsafe.Pointer]bool
	sceneTrees         map[unsafe.Pointer]*C.struct_wlr_scene_tree
	layerTrees         [layerCount]*C.struct_wlr_scene_tree
	topUnderFullscreen *C.struct_wlr_scene_tree // see syncTopLayerStacking
	overviewConfig     config.Overview
	animationConfig    config.Animations
	blurConfig         config.Blur
	screenshotPattern  *string
	screenshotTaken    func(path *string)
	shotUI             *screenshotUI
	pickColor          *colorPicker
	pickWindow         *windowPicker
	serviceClients     map[unsafe.Pointer]uintptr
	hotkeyOverlay      hotkeyOverlay
	exitDialog         exitDialog
	lastShotSelection  image.Rectangle
	lastShotPrecise    *shotSelection
	animations         map[animationKey]*runningAnimation
	animationTimer     *time.Timer
	frameFallbackTimer *time.Timer
	offscreenTimer     *time.Timer
	keyboardMonitor    func(a11y.Key, time.Duration) a11y.Decision
	globalShortcuts    globalShortcuts
	virtualOutputs     map[string]virtualOutput
	processParent      func(pid int) int // tests put their own here
	a11y               a11yState
	activeWorkspaces   map[string]activeWorkspace
	// floatingOrder is the floating windows' stack in the scene, bottom first.
	floatingOrder          []uint64
	closingNodes           map[uint64]unsafe.Pointer
	committedBuffers       map[unsafe.Pointer]unsafe.Pointer
	preferNoCSD            bool
	overviewBackdrops      []overviewBackdrop
	overviewProjections    []overviewProjection
	overviewWorkspaceNodes map[overviewNodeKey]unsafe.Pointer
	hotCorners             config.HotCorners
	hotCornerTracker       wm.HotCornerTracker
	dndEdgeConfig          config.DNDEdgeViewScroll
	dndWorkspaceConfig     config.DNDEdgeWorkspaceSwitch
	dndScroll              *dndEdgeScrollState
	tiledMove              *tiledWindowMoveState
	// pan is held by Mod+middle, or by right in the overview.
	pan *pointerPan
	// overviewDrag is a window held in the overview.
	overviewDrag            *overviewDrag
	layerSurfaces           map[unsafe.Pointer]*layerSurface // by wlr_surface
	backgroundEffects       map[unsafe.Pointer]*backgroundEffect
	backgroundEffectHandle  uintptr
	clientWarpHandle        cgo.Handle
	pacing                  pacing
	scratchpads             []config.Scratchpad
	scratchpadLaunches      map[string]time.Time    // commands whose window has not come yet
	layerOrder              []*layerSurface         // creation order
	usable                  map[unsafe.Pointer]rect // per wlr_output, after exclusive zones
	requested               rect                    // last host-requested output size, for tests
	drawn                   int                     // frames that ran the scene commit, for tests
	popups                  map[*C.struct_wlr_xdg_popup]struct{}
	views                   map[unsafe.Pointer]*toplevelView
	pointerDevices          map[unsafe.Pointer]bool
	pointerKinds            map[unsafe.Pointer]pointerKind
	pointers                config.Pointers
	pointerGestureListeners map[unsafe.Pointer][]*Listener
	pointerSwipeStates      map[unsafe.Pointer]*pointerSwipeState
	overviewScroll          *pointerSwipeState // the overview's touchpad scroll gesture, while it runs
	switchToggleListeners   map[unsafe.Pointer]*Listener
	switchToggle            func(SwitchToggle)
	lidClosed               bool // from the lid switch or login1; see SetLidClosed
	outputConfigOnResume    bool // output config changed while the session was inactive
	keyboardDevices         map[unsafe.Pointer]bool
	suppressedKeys          map[uint32]bool
	keyboardGroup           *C.struct_wlr_keyboard_group
	keyboard                *C.struct_wlr_keyboard // the group's, which the user seat hears
	seatKeyboard            *C.struct_wlr_keyboard // native app-held union exported by wl_seat
	activeKeyboard          *C.struct_wlr_keyboard // source of the current keymap/modifiers
	bindingKeyboard         *C.struct_wlr_keyboard // source of the current bind dispatch
	virtualKeyboards        map[*C.struct_wlr_keyboard]*virtualKeyboard
	virtualPointers         map[*C.struct_wlr_pointer]*virtualPointer
	virtualInputGated       bool
	virtualPointerGuard     unsafe.Pointer
	keyboardRoutes          map[*C.struct_wlr_keyboard]map[uint32]keyboardRoute
	pointerButtons          map[unsafe.Pointer]map[uint32]bool
	keyboardConfig          Keyboard
	keyboardRepeatSource    *C.struct_wl_event_source
	keyboardRepeatKeyboard  *C.struct_wlr_keyboard
	keyboardRepeatToken     uintptr
	keyboardRepeatBinding   bind.Binding
	keyboardRepeatInterval  int
	// atStartup is true during the compositor's first minute. Niri's
	// at-startup window rules match while it holds.
	atStartup             bool
	startupTimerSource    *C.struct_wl_event_source
	startupTimerToken     uintptr
	inputDestroyListeners map[unsafe.Pointer]*Listener
	modifiers             uint32
	focusedView           *toplevelView
	onDemandLayerFocus    *layerSurface
	pointerGrab           *pointerGrab
	grabView              *toplevelView
	grabButton            uint32
	pressedPointerButtons map[uint32]bool
	// pointerBinds is the scroll and mouse bind state (pointer_binds.go).
	pointerBinds           pointerBindState
	pointerSerialButtons   map[uint32]uint32
	consumedPointerButtons map[uint32]bool
	capabilities           int
	// drawnImage is the xcursor name the compositor last drew, or "" while
	// a client's surface is the image. wlroots keeps its own copy private.
	drawnImage                     string
	cursorSurface                  *C.struct_wlr_surface
	cursorHotspotX, cursorHotspotY int
	cursorSurfaceDestroy           *Listener
	cursorSurfaceCommit            *Listener
	cursorClientSet                bool
	// cursorShape is the theme image the pointer's client last asked for
	// through cursor-shape-v1, restored after a compositor grab; "" when it
	// set a surface instead.
	cursorShape string
	// focusOriginX/Y is where the user seat's focused surface starts in
	// layout coordinates, as of the last motion outside an implicit grab.
	focusOriginX, focusOriginY C.double
	focusedOutputName          string
	activeOutputName           string
	stateChanged               func()
	lastWindowState            []WindowInfo
	windowStateQueued          bool // a grab moved a window since the last frame
	foreign                    *foreignToplevelProtocol
	recentWindows              config.RecentWindows
	mruBindings                []bind.Binding
	switcher                   switcher
	focusTimer                 *time.Timer
	pendingFocus               *toplevelView
	pendingFocusStamp          time.Duration
	pendingFocusGeneration     uint64

	// injected is the table of seats fed by the compositor rather than the
	// user's hardware, after the user seat (c.seat) in creation order.
	injected []*injectedSeat

	// Injected input is gated while the session is locked or every output
	// is off (sysc-1260). injectedGated is the gate's last state, so held
	// input is released once, as it closes.
	sessionLocked bool
	injectedGated bool
	// powerOffActive is set between PowerOffMonitors and PowerOnMonitors;
	// actionPoweredOff is the outputs PowerOffMonitors turned off, the only
	// ones PowerOnMonitors turns back on.
	powerOffActive   bool
	actionPoweredOff map[unsafe.Pointer]struct{}

	// backendOutputs is every output the backend announced, sceneOutputs only
	// those in the layout; an output the config turns off is only here.
	// outputConfigs is the output sections applyOutputConfigs follows.
	backendOutputs      map[unsafe.Pointer]struct{}
	outputConfigs       []config.OutputConfig
	outputManager       *C.struct_wlr_output_manager_v1
	outputLogger        *C.struct_wl_protocol_logger
	outputLoggerToken   uintptr
	outputProtocolEdits map[*C.struct_wlr_output_configuration_v1]*outputProtocolEdit
	vrrRequested        map[unsafe.Pointer]bool
	hdrRequested        map[unsafe.Pointer]hdrRequest
	hdrBlocked          map[unsafe.Pointer]bool   // until the config is applied again
	hdrNotes            map[unsafe.Pointer]string // why an output refused HDR
	hdrPolicies         map[unsafe.Pointer]*hdrPolicy
	colorManager        *C.struct_wlr_color_manager_v1 // nil until an output is set to HDR
	scanoutLogs         map[string]*scanoutLog         // by connector

	// The session lock (lock.go). lock is the live locker, or nil; the
	// session can stay sealed (sessionLocked) with no locker after a crash.
	lock          *sessionLock
	lockTree      *C.struct_wlr_scene_tree
	lockBackdrops map[unsafe.Pointer]*C.struct_wlr_scene_rect
	// lockPendingOutputs are the enabled outputs that have not drawn a frame
	// since the lock was accepted; `locked` waits for them. nil once sent.
	lockPendingOutputs map[unsafe.Pointer]struct{}

	// Idle (idle.go). idleInhibited is what the notifier was last told.
	idleNotifier      *C.struct_wlr_idle_notifier_v1
	idleInhibitors    map[*C.struct_wlr_idle_inhibitor_v1]*Listener
	dbusIdleInhibited bool
	idleInhibited     bool

	shortcutsInhibitors map[*C.struct_wlr_keyboard_shortcuts_inhibitor_v1]*shortcutsInhibitor

	// Pointer constraints (pointer_constraints.go). activeConstraint is on
	// the surface with the user seat's pointer focus, or nil.
	relativePointer    *C.struct_wlr_relative_pointer_manager_v1
	pointerConstraints *C.struct_wlr_pointer_constraints_v1
	activeConstraint   *C.struct_wlr_pointer_constraint_v1

	// Text input relayed to the input method (text_input.go).
	textInputs      map[*C.struct_wlr_text_input_v3]*textInput
	activeTextInput *C.struct_wlr_text_input_v3
	inputMethod     *C.struct_wlr_input_method_v2
	inputPopups     map[*C.struct_wlr_input_popup_surface_v2]*inputPopup

	// viewMapped, when set, runs on the compositor thread once a toplevel is
	// mapped and hit-testable. It is the hook tests use to act once a client
	// is on screen.
	viewMapped func(*toplevelView)
	// frameTimed, when set, learns how each frame showed. It exists for tests.
	frameTimed func(frame drawnFrame, missed int, took time.Duration)

	// post carries work from other goroutines onto the compositor thread.
	post postQueue

	model    *wm.Model
	bindings []bind.Binding
	// mode is the key mode that is on, empty for the general binds.
	mode          string
	modeBindings  map[string][]bind.Binding
	windowRules   []config.WindowRule
	layerRules    []config.LayerRule
	modKey        bind.Modifier
	layoutOptions LayoutOptions
	cursorTheme   string
	cursorSize    int
	spawn         func([]string) error
	spawnSh       func(string) error

	// nextViewID and touchCount give windows stable ids and a
	// most-recently-focused order for the control socket.
	nextViewID uint64
	touchCount uint64
}

// Options are the settings a compositor starts with.
type Options struct {
	Debug                     config.Debug
	ConfigNotification        config.ConfigNotification
	WorkspaceAutoBackAndForth bool
	DisablePowerKeyHandling   bool
	// TrackLayoutWindow gives each window its own keyboard layout.
	TrackLayoutWindow bool
	// FocusFollowsMouse and WarpMouseToFocus are nil when they are off.
	FocusFollowsMouse *config.FocusFollowsMouse
	WarpMouseToFocus  *config.WarpMouseToFocus
	// HideCursorAfterInactive is nil when the pointer never hides by itself.
	HideCursorWhenTyping    bool
	HideCursorAfterInactive *time.Duration
	// Numlock turns Num Lock on at startup; a reload leaves the key alone.
	Numlock      bool
	Keyboard     Keyboard
	ModKey       string
	ModKeyNested string
	Layout       *LayoutOptions
	CursorTheme  string
	CursorSize   int
	Binds        []bind.Binding
	Workspaces   []wm.WorkspaceConfig
	WindowRules  []config.WindowRule
	Scratchpads  []config.Scratchpad
	// Modes are the binds of each key mode.
	Modes       map[string][]bind.Binding
	LayerRules  []config.LayerRule
	Overview    config.Overview
	Gestures    config.Gestures
	Animations  config.Animations
	Blur        config.Blur
	Tablet      config.Tablet
	Pointers    config.Pointers
	Touch       config.Touch
	PreferNoCSD bool
	// DisablePrimarySelection hides the primary selection from new clients.
	DisablePrimarySelection bool
	// Outputs are the config's output sections; the first match wins.
	Outputs []config.OutputConfig
	// ScreenshotPath is the screenshot-path pattern, nil for clipboard only.
	ScreenshotPath *string
	// OverlayBinds and HotkeyOverlay feed the hotkey overlay;
	// ShowHotkeyOverlayAtStartup is Niri's default unless skip-at-startup.
	OverlayBinds               []config.OverlayBind
	HotkeyOverlay              config.HotkeyOverlay
	ShowHotkeyOverlayAtStartup bool
	// RecentWindows is the recent-windows section; nil is Niri's default.
	RecentWindows *config.RecentWindows
}

type LayoutOptions struct {
	Gaps                  int
	ColumnWidthProportion float64
	FixedColumnWidth      int
	// WindowsChooseWidth opens each new window at its own width.
	WindowsChooseWidth   bool
	PresetColumnWidths   []layout.PresetSize
	PresetWindowHeights  []layout.PresetSize
	DefaultColumnDisplay layout.ColumnDisplay
	CenterFocusedColumn  layout.CenterFocusedColumn
	Mode                 layout.Mode
	MasterWidth          float64
	// AlwaysCenterSingleColumn centers a lone column whatever
	// CenterFocusedColumn says.
	AlwaysCenterSingleColumn bool
	// EmptyWorkspaceAboveFirst keeps an empty workspace above the first one
	// of every output.
	EmptyWorkspaceAboveFirst bool
	Struts                   layout.Struts
	InsertHint               config.InsertHint
	FocusRing                config.FocusRing
	Border                   config.FocusRing
	Shadow                   config.Shadow
	// WorkspaceDecorations holds each named workspace's decoration parts,
	// keyed by config.WorkspaceKey.
	WorkspaceDecorations map[string]config.Decorations
	TabIndicator         config.TabIndicator
	// TabSpace is the room the tab indicator keeps inside a tabbed column.
	TabSpace layout.TabSpace
	// BackgroundColor fills each output below its background layer surfaces;
	// the zero colour is transparent and draws nothing.
	BackgroundColor config.Color
	// WorkspaceBackgroundColors holds the background-color of each named
	// workspace that sets one, keyed by config.WorkspaceKey.
	WorkspaceBackgroundColors map[string]config.Color
}

// ErrNestedTestNeedsConsent is what NewWith returns inside a test binary unless
// SYSC_NESTED_TESTS=1. A test compositor nests in the live session and maps a
// window on the owner's desktop, so building one takes the owner's say-so.
var ErrNestedTestNeedsConsent = errors.New("nested compositor tests need SYSC_NESTED_TESTS=1: they open a window on the live desktop")

// New is NewWith niri's defaults.
func New() (*Compositor, error) { return NewWith(Options{}) }

// NewWith creates the display, its nested socket, and the globals a client
// needs to map an xdg toplevel. It does not start the event loop. The backend
// starts here and announces its devices at once, so everything they need is
// set before that.
func NewWith(opts Options) (*Compositor, error) {
	if testing.Testing() && os.Getenv("SYSC_NESTED_TESTS") != "1" {
		return nil, ErrNestedTestNeedsConsent
	}
	opts = normalizeOptions(opts)
	c := &Compositor{}
	// Destroy takes a half-built compositor apart, so a failed start leaves no
	// socket, display or backend behind.
	built := false
	defer func() {
		if !built {
			c.Destroy()
		}
	}()
	c.overviewConfig = opts.Overview
	c.tabletConfig = opts.Tablet
	c.pointers = opts.Pointers
	c.touchConfig = opts.Touch
	c.animationConfig = opts.Animations
	c.debugConfig = opts.Debug
	c.configNotification = opts.ConfigNotification
	c.workspaceAutoBackAndForth = opts.WorkspaceAutoBackAndForth
	c.disablePowerKeyHandling = opts.DisablePowerKeyHandling
	c.trackLayoutWindow = opts.TrackLayoutWindow
	c.focusFollowsMouse, c.warpMouseToFocus = opts.FocusFollowsMouse, opts.WarpMouseToFocus
	c.blurConfig = opts.Blur
	c.screenshotPattern = opts.ScreenshotPath
	c.hotkeyOverlay.open = opts.ShowHotkeyOverlayAtStartup
	c.configureHotkeyOverlay(opts.OverlayBinds, opts.HotkeyOverlay)
	c.preferNoCSD = opts.PreferNoCSD
	c.hotCorners = opts.Gestures.HotCorners
	c.dndEdgeConfig = opts.Gestures.DNDEdgeViewScroll
	c.dndWorkspaceConfig = *opts.Gestures.DNDEdgeWorkspaceSwitch
	c.model = wm.New(opts.Workspaces...)
	c.windowRules = slices.Clone(opts.WindowRules)
	c.scratchpads = opts.Scratchpads
	c.layerRules = slices.Clone(opts.LayerRules)
	c.layoutOptions = *opts.Layout
	c.model.SetPresetSizes(opts.Layout.PresetColumnWidths, opts.Layout.PresetWindowHeights)
	c.model.SetDefaultColumnDisplay(opts.Layout.DefaultColumnDisplay)
	c.model.SetCenterFocusedColumn(opts.Layout.CenterFocusedColumn)
	c.model.SetMode(opts.Layout.Mode, opts.Layout.MasterWidth)
	c.model.SetAlwaysCenterSingleColumn(opts.Layout.AlwaysCenterSingleColumn)
	c.model.SetEmptyWorkspaceAboveFirst(opts.Layout.EmptyWorkspaceAboveFirst)
	c.model.SetWindowsChooseWidth(opts.Layout.WindowsChooseWidth)
	c.model.SetStruts(opts.Layout.Struts)
	c.model.SetTabSpace(opts.Layout.TabSpace)
	c.cursorTheme, c.cursorSize = opts.CursorTheme, opts.CursorSize
	c.keyboardConfig = opts.Keyboard
	c.atStartup = true

	c.display = C.wl_display_create()
	if c.display == nil {
		return nil, errors.New("wl_display_create failed")
	}

	name := C.wl_display_add_socket_auto(c.display)
	if name == nil {
		return nil, errors.New("wl_display_add_socket_auto failed: no free wayland socket")
	}
	c.socketName = C.GoString(name)

	c.loop = C.wl_display_get_event_loop(c.display)
	c.armStartupTimer()
	c.listeners = map[*Listener]struct{}{}
	c.sceneOutputs = map[unsafe.Pointer]*C.struct_wlr_scene_output{}
	c.backendOutputs = map[unsafe.Pointer]struct{}{}
	c.outputConfigs = slices.Clone(opts.Outputs)
	c.mapped = map[unsafe.Pointer]bool{}
	c.processParent = processParent
	c.sceneTrees = map[unsafe.Pointer]*C.struct_wlr_scene_tree{}
	c.animations = map[animationKey]*runningAnimation{}
	c.activeWorkspaces = map[string]activeWorkspace{}
	c.closingNodes = map[uint64]unsafe.Pointer{}
	c.layerSurfaces = map[unsafe.Pointer]*layerSurface{}
	c.backgroundEffects = map[unsafe.Pointer]*backgroundEffect{}
	c.usable = map[unsafe.Pointer]rect{}
	c.popups = map[*C.struct_wlr_xdg_popup]struct{}{}
	c.views = map[unsafe.Pointer]*toplevelView{}
	c.pointerDevices = map[unsafe.Pointer]bool{}
	c.pointerGestureListeners = map[unsafe.Pointer][]*Listener{}
	c.pointerSwipeStates = map[unsafe.Pointer]*pointerSwipeState{}
	c.switchToggleListeners = map[unsafe.Pointer]*Listener{}
	c.keyboardDevices = map[unsafe.Pointer]bool{}
	c.suppressedKeys = map[uint32]bool{}
	c.inputDestroyListeners = map[unsafe.Pointer]*Listener{}
	c.pressedPointerButtons = map[uint32]bool{}
	c.pointerSerialButtons = map[uint32]uint32{}
	c.tablets = map[unsafe.Pointer]*tablet{}
	c.tabletTools = map[*C.struct_wlr_tablet_tool]*tabletTool{}
	c.tabletPads = map[unsafe.Pointer]*tabletPad{}
	c.touchDevices = map[unsafe.Pointer]*touchDevice{}
	c.touchPoints = map[int32]*touchPoint{}
	c.consumedPointerButtons = map[uint32]bool{}

	if err := c.createConfiguredBackend(); err != nil {
		return nil, err
	}
	var err error
	c.modKey, err = bind.ResolveModKey(opts.ModKey, opts.ModKeyNested, c.nested())
	if err != nil {
		return nil, err
	}
	c.configureBinds(opts)
	c.configureSwitcher(*opts.RecentWindows)

	c.renderer = (*C.struct_wlr_renderer)(c.createConfiguredRenderer())
	if c.renderer == nil {
		return nil, errors.New("fx_renderer_create failed")
	}

	c.alloc = C.wlr_allocator_autocreate(c.backend, c.renderer)
	if c.comp = C.wlr_compositor_create(c.display, C.sysc_compositor_version, c.renderer); c.comp == nil {
		return nil, errors.New("wlr_compositor_create failed")
	}
	if c.alloc == nil {
		return nil, errors.New("wlr_allocator_autocreate failed")
	}
	c.configureAnimationShaders()
	c.pinRendererContext()

	C.wlr_subcompositor_create(c.display)
	C.wlr_data_device_manager_create(c.display)
	if err := c.createClientGlobals(opts.DisablePrimarySelection); err != nil {
		return nil, err
	}
	if c.pointerGestures = C.wlr_pointer_gestures_v1_create(c.display); c.pointerGestures == nil {
		return nil, errors.New("wlr_pointer_gestures_v1_create failed")
	}
	C.wlr_viewporter_create(c.display)
	if C.wlr_shm_create_with_renderer(c.display, C.sysc_shm_version, c.renderer) == nil {
		return nil, errors.New("wlr_shm_create_with_renderer failed")
	}
	if c.layout = C.wlr_output_layout_create(c.display); c.layout == nil {
		return nil, errors.New("wlr_output_layout_create failed")
	}
	if c.xdgShell = C.wlr_xdg_shell_create(c.display, C.uint32_t(C.sysc_xdg_version)); c.xdgShell == nil {
		return nil, errors.New("wlr_xdg_shell_create failed")
	}
	if err := c.createDecorationManager(opts.PreferNoCSD); err != nil {
		return nil, err
	}
	if !bool(C.sysc_xdg_foreign_create(c.display)) {
		return nil, errors.New("wlr_xdg_foreign_v2_create failed")
	}
	if c.xdgActivation = C.wlr_xdg_activation_v1_create(c.display); c.xdgActivation == nil {
		return nil, errors.New("wlr_xdg_activation_v1_create failed")
	}
	if c.scene = C.wlr_scene_create(); c.scene == nil {
		return nil, errors.New("wlr_scene_create failed")
	}
	gamma := C.wlr_gamma_control_manager_v1_create(c.display)
	if gamma == nil {
		return nil, errors.New("wlr_gamma_control_manager_v1_create failed")
	}
	C.wlr_scene_set_gamma_control_manager_v1(c.scene, gamma)
	if c.tearingControl = C.wlr_tearing_control_manager_v1_create(c.display, 1); c.tearingControl == nil {
		return nil, errors.New("wlr_tearing_control_manager_v1_create failed")
	}
	c.applyBlurConfig()
	if !c.createLayerTrees() {
		return nil, errors.New("wlr_scene_tree_create failed")
	}
	if !c.createAppearanceTrees() {
		return nil, errors.New("window appearance scene tree create failed")
	}
	if !c.createOverviewTree() {
		return nil, errors.New("overview scene tree create failed")
	}
	if !c.createSessionLock() {
		return nil, errors.New("wlr_session_lock_manager_v1_create failed")
	}
	if !c.createIdle() {
		return nil, errors.New("idle notify or idle inhibit manager create failed")
	}
	if !c.createOutputManagement() {
		return nil, errors.New("output management or power manager create failed")
	}
	if !c.createWindowTraits() {
		return nil, errors.New("content type, dialog or toplevel tag manager create failed")
	}
	if !c.createCursorShape() {
		return nil, errors.New("wlr_cursor_shape_manager_v1_create failed")
	}
	if !c.createShortcutsInhibit() {
		return nil, errors.New("wlr_keyboard_shortcuts_inhibit_v1_create failed")
	}
	if !c.createPointerConstraints() {
		return nil, errors.New("relative pointer or pointer constraints manager create failed")
	}
	if !c.createTextInput() {
		return nil, errors.New("text input or input method manager create failed")
	}
	if !c.createCaptureGlobals() {
		return nil, errors.New("capture or clipboard global create failed")
	}
	if err := c.createForeignToplevels(); err != nil {
		return nil, err
	}
	if err := c.createExtWorkspaces(); err != nil {
		return nil, err
	}
	// xdg-output gives clients output names and logical geometry; waybar and
	// grim refuse to start without it, and Niri advertises it.
	if C.wlr_xdg_output_manager_v1_create(c.display, c.layout) == nil {
		return nil, errors.New("wlr_xdg_output_manager_v1_create failed")
	}
	if c.layerShell = C.wlr_layer_shell_v1_create(c.display, C.sysc_layer_shell_version); c.layerShell == nil {
		return nil, errors.New("wlr_layer_shell_v1_create failed")
	}
	if !bool(C.sysc_fractional_scale_create(c.display)) {
		return nil, errors.New("wlr_fractional_scale_manager_v1_create failed")
	}
	if !bool(C.sysc_dmabuf_create(c.display, c.renderer, c.scene)) {
		return nil, errors.New("wlr_linux_dmabuf_v1_create_with_renderer failed")
	}
	if !bool(C.sysc_syncobj_create(c.display, c.renderer, c.backend, &c.syncobj)) {
		return nil, errors.New("wlr_linux_drm_syncobj_manager_v1_create failed")
	}
	if err := c.createBackgroundEffectProtocol(); err != nil {
		return nil, err
	}
	if err := c.createClientWarp(); err != nil {
		return nil, err
	}
	if err := c.createPacing(); err != nil {
		return nil, err
	}
	if err := c.createLegacyProtocols(); err != nil {
		return nil, err
	}
	if c.seat = C.wlr_seat_create(c.display, cCString("seat0")); c.seat == nil {
		return nil, errors.New("wlr_seat_create failed")
	}
	if err := c.createTabletManager(); err != nil {
		return nil, err
	}
	c.watchSelectionRequests()
	if err := c.startKeyboardGroup(opts.Keyboard, opts.Numlock); err != nil {
		return nil, err
	}

	if c.cursor = C.wlr_cursor_create(); c.cursor == nil {
		return nil, errors.New("wlr_cursor_create failed")
	}
	C.wlr_cursor_attach_output_layout(c.cursor, c.layout)
	if !c.createVirtualInput() {
		return nil, errors.New("virtual input manager create failed")
	}

	// wlroots 0.20 raises these itself; the compositor must listen before the
	// backend starts, because wlr_backend_start announces outputs immediately.
	c.keep(
		AddListener(unsafe.Pointer(&c.backend.events.new_output), c.handleNewOutput),
		AddListener(unsafe.Pointer(&c.backend.events.new_input), c.handleNewInput),
		AddListener(c.newPopupSignal(), c.handleNewPopup),
		AddListener(unsafe.Pointer(&c.layerShell.events.new_surface), c.handleNewLayerSurface),
		AddListener(c.newToplevelSignal(), c.handleNewToplevel),
		AddListener(unsafe.Pointer(&c.xdgActivation.events.request_activate), c.handleActivationRequest),
		AddListener(unsafe.Pointer(&c.cursor.events.motion), c.handleCursorMotion),
		AddListener(unsafe.Pointer(&c.cursor.events.motion_absolute), c.handleCursorMotionAbsolute),
		AddListener(unsafe.Pointer(&c.cursor.events.button), c.handleCursorButton),
		AddListener(unsafe.Pointer(&c.cursor.events.axis), c.handleCursorAxis),
		AddListener(unsafe.Pointer(&c.cursor.events.frame), c.handleCursorFrame),
		AddListener(unsafe.Pointer(&c.seat.events.request_set_cursor), c.handleRequestSetCursor),
		AddListener(unsafe.Pointer(&c.seat.events.start_drag), c.handleStartDrag),
	)

	if err := c.startPost(); err != nil {
		return nil, err
	}
	// Its timer posts, so it starts after the queue.
	c.configurePointerHiding(opts.HideCursorWhenTyping, opts.HideCursorAfterInactive)
	if err := c.initializeDebug(); err != nil {
		return nil, err
	}
	c.watchSessionResume()
	c.watchRendererLoss()
	c.watchRendererBuffers()
	if !bool(C.wlr_backend_start(c.backend)) {
		return nil, errors.New("wlr_backend_start failed")
	}
	c.focusDefaultOutput()
	c.scheduleFrameFallback()
	built = true
	return c, nil
}

func normalizeOptions(opts Options) Options {
	defaults := config.Default()
	if opts.Overview == (config.Overview{}) {
		opts.Overview = defaults.Overview
	}
	if opts.Animations == (config.Animations{}) {
		opts.Animations = defaults.Animations
	}
	if opts.Blur == (config.Blur{}) {
		opts.Blur = defaults.Blur
	}
	if opts.Gestures.DNDEdgeViewScroll == (config.DNDEdgeViewScroll{}) {
		opts.Gestures.DNDEdgeViewScroll = defaults.Gestures.DNDEdgeViewScroll
	}
	if opts.Gestures.DNDEdgeWorkspaceSwitch == nil {
		opts.Gestures.DNDEdgeWorkspaceSwitch = defaults.Gestures.DNDEdgeWorkspaceSwitch
	}
	if opts.RecentWindows == nil {
		opts.RecentWindows = &defaults.RecentWindows
	}
	if opts.Layout == nil {
		opts.Layout = &LayoutOptions{
			Gaps: decorationWidth(defaults.Layout.Gaps), ColumnWidthProportion: 0.5,
			InsertHint: defaults.Layout.InsertHint, FocusRing: defaults.Layout.FocusRing,
			Border: defaults.Layout.Border, Shadow: defaults.Layout.Shadow,
			TabIndicator: defaults.Layout.TabIndicator, BackgroundColor: defaults.Layout.BackgroundColor,
		}
	}
	if opts.CursorTheme == "" {
		opts.CursorTheme = "default"
	}
	if opts.CursorSize <= 0 {
		opts.CursorSize = 24
	}
	return opts
}

// Reconfigure applies a parsed candidate on the compositor thread.
func (c *Compositor) Reconfigure(opts Options) error {
	opts = normalizeOptions(opts)
	modKey, err := bind.ResolveModKey(opts.ModKey, opts.ModKeyNested, c.nested())
	if err != nil {
		return err
	}
	decorationChanged := opts.PreferNoCSD != c.preferNoCSD
	if decorationChanged {
		if err := c.setDecorationPreference(opts.PreferNoCSD); err != nil {
			return err
		}
	}
	if opts.Keyboard != c.keyboardConfig {
		if err := c.reconfigureKeyboard(opts.Keyboard); err != nil {
			if decorationChanged {
				_ = c.setDecorationPreference(c.preferNoCSD)
			}
			return err
		}
		c.keyboardConfig = opts.Keyboard
	}

	c.stopKeyboardRepeat()
	c.modKey = modKey
	c.configureBinds(opts)
	c.layoutOptions = *opts.Layout
	c.model.SetPresetSizes(opts.Layout.PresetColumnWidths, opts.Layout.PresetWindowHeights)
	c.model.SetDefaultColumnDisplay(opts.Layout.DefaultColumnDisplay)
	c.model.SetCenterFocusedColumn(opts.Layout.CenterFocusedColumn)
	c.model.SetMode(opts.Layout.Mode, opts.Layout.MasterWidth)
	c.model.SetAlwaysCenterSingleColumn(opts.Layout.AlwaysCenterSingleColumn)
	c.model.SetEmptyWorkspaceAboveFirst(opts.Layout.EmptyWorkspaceAboveFirst)
	c.model.SetWindowsChooseWidth(opts.Layout.WindowsChooseWidth)
	c.model.SetStruts(opts.Layout.Struts)
	c.model.SetTabSpace(opts.Layout.TabSpace)
	c.overviewConfig = opts.Overview
	c.setPointerConfig(opts.Pointers)
	c.setTabletConfig(opts.Tablet)
	c.setTouchConfig(opts.Touch)
	c.animationConfig = opts.Animations
	c.configureAnimationShaders()
	c.debugConfig = opts.Debug
	c.applyDebugSettings()
	c.configNotification = opts.ConfigNotification
	c.workspaceAutoBackAndForth = opts.WorkspaceAutoBackAndForth
	c.disablePowerKeyHandling = opts.DisablePowerKeyHandling
	c.trackLayoutWindow = opts.TrackLayoutWindow
	c.focusFollowsMouse, c.warpMouseToFocus = opts.FocusFollowsMouse, opts.WarpMouseToFocus
	c.configurePointerHiding(opts.HideCursorWhenTyping, opts.HideCursorAfterInactive)
	c.screenshotPattern = opts.ScreenshotPath
	c.configureSwitcher(*opts.RecentWindows)
	c.configureHotkeyOverlay(opts.OverlayBinds, opts.HotkeyOverlay)
	if opts.Blur != c.blurConfig {
		c.blurConfig = opts.Blur
		c.applyBlurConfig()
	}
	c.hotCorners = opts.Gestures.HotCorners
	c.dndEdgeConfig = opts.Gestures.DNDEdgeViewScroll
	c.dndWorkspaceConfig = *opts.Gestures.DNDEdgeWorkspaceSwitch
	rulesChanged := !reflect.DeepEqual(c.windowRules, opts.WindowRules)
	c.windowRules = slices.Clone(opts.WindowRules)
	c.scratchpads = opts.Scratchpads
	if rulesChanged {
		c.clearScreenTransitions()
		// Frozen pixels may outlive the window and its original buffer.
		c.closeScreenshotUI()
	}
	c.layerRules = slices.Clone(opts.LayerRules)
	c.preferNoCSD = opts.PreferNoCSD
	c.setPrimarySelectionDisabled(opts.DisablePrimarySelection)
	c.reconfigureCursor(opts.CursorTheme, opts.CursorSize)
	c.hotCornerTracker = wm.HotCornerTracker{}
	if c.dndScroll != nil {
		c.stopDndEdgeScroll(c.dndScroll)
	}
	workspaces := slices.Clone(opts.Workspaces)
	c.model.SetWorkspaceConfig(workspaces)
	c.reapplyWindowRules()
	c.reapplyLayerRules()
	c.outputConfigs = slices.Clone(opts.Outputs)
	c.applyOutputConfigs()
	for output := range c.sceneOutputs {
		c.syncWorkspaceOutput(output)
	}
	c.applyWorkspaceModel()
	return nil
}

// SocketName is the nested Wayland socket this compositor serves. A smoke script
// spawns clients against it; it is not the compositor's own WAYLAND_DISPLAY.
func (c *Compositor) SocketName() string { return c.socketName }

// SetStateChanged registers a compositor-thread callback for output, layer,
// and focused-output changes. The callback may only copy state into Go-owned
// values; it must not block or perform socket I/O.
func (c *Compositor) SetStateChanged(fn func()) {
	c.stateChanged = fn
	c.refreshState()
}

// SetSpawnHandlers runs KDL spawn actions through the server's child process
// environment. The handlers run on the compositor thread.
func (c *Compositor) SetSpawnHandlers(spawn func([]string) error, spawnSh func(string) error) {
	c.spawn, c.spawnSh = spawn, spawnSh
}

// SetSuspendHandler registers what the suspend action and the power key run on
// the compositor thread. It must not block.
func (c *Compositor) SetSuspendHandler(fn func()) {
	c.suspend = fn
}

// SetSwitchToggleHandler registers the compositor-thread handler for lid and
// tablet-mode input switches.
func (c *Compositor) SetSwitchToggleHandler(fn func(SwitchToggle)) {
	c.switchToggle = fn
}

// WorkspaceSnapshot copies model state to plain Go values on the compositor
// thread, for the server's immutable IPC snapshots.
func (c *Compositor) WorkspaceSnapshot() wm.Snapshot {
	if c.model == nil {
		return wm.Snapshot{}
	}
	return c.model.Snapshot()
}

func (c *Compositor) notifyStateChanged() {
	if c.applyingOutputConfigs {
		return
	}
	c.syncCasts()
	c.syncCapturePrivacy()
	c.syncCaptureSources()
	c.damageCaptureSources()
	c.syncForeignToplevels()
	c.syncExtWorkspaces()
	c.refreshA11y()
	if c.stateChanged != nil {
		c.stateChanged()
	}
}

func (c *Compositor) refreshState() {
	c.focusedOutputName = c.FocusedOutputName()
	c.notifyStateChanged()
}

func (c *Compositor) notifyFocusedOutputChanged() {
	name := c.FocusedOutputName()
	if name != c.focusedOutputName {
		c.focusedOutputName = name
		c.notifyStateChanged()
	}
}

// Display exposes the wl_display for callers that must reach wlroots directly.
func (c *Compositor) Display() unsafe.Pointer { return unsafe.Pointer(c.display) }

// Seat returns the single seat created at New.
func (c *Compositor) Seat() unsafe.Pointer { return unsafe.Pointer(c.seat) }

// Scene returns the scene-graph root clients are mapped into.
func (c *Compositor) Scene() unsafe.Pointer { return unsafe.Pointer(c.scene) }

// Run starts the event loop. It blocks until Terminate is called.
func (c *Compositor) Run() error {
	C.wl_display_run(c.display)
	return nil
}

// nested reports whether c runs in a host window on the nested Wayland
// backend, rather than on DRM or headless.
func (c *Compositor) nested() bool {
	return bool(C.sysc_backend_is_nested(c.backend))
}

// Terminate asks Run to return. It is safe from any goroutine and at any
// time: the terminate is posted to the compositor thread, and once Destroy
// has run there is no loop left to stop, so the call does nothing.
func (c *Compositor) Terminate() {
	_ = c.Post(func() { C.wl_display_terminate(c.display) })
}

// Destroy releases the compositor. Listeners added through AddListener are
// removed first so no token outlives its wl_signal.
func (c *Compositor) Destroy() {
	c.finishResizeTransactions()
	c.finishDebug()
	c.clearScreenTransitions()
	c.clearConfigNotice()
	c.finishAnimationShaders()
	c.stopOutputProtocolEdits()
	c.finishRendererBuffers()
	for output := range c.committedBuffers {
		c.releaseCommitted(output)
	}
	c.stopPipeWire()
	c.finishColorPick([3]float64{}, ErrClosed)
	c.finishWindowPick(0, ErrClosed)
	c.destroyCaptureSources()
	c.destroyCapturePrivacy()
	c.destroyVirtualInputGuard()
	c.stopKeyboardRepeat()
	c.stopStartupTimer()
	if c.focusTimer != nil {
		c.focusTimer.Stop()
		c.focusTimer = nil
	}
	if c.dndScroll != nil && c.dndScroll.timer != nil {
		c.dndScroll.timer.Stop()
		c.dndScroll.timer = nil
	}
	if c.animationTimer != nil {
		c.animationTimer.Stop()
		c.animationTimer = nil
	}
	if c.frameFallbackTimer != nil {
		c.frameFallbackTimer.Stop()
		c.frameFallbackTimer = nil
	}
	if c.offscreenTimer != nil {
		c.offscreenTimer.Stop()
		c.offscreenTimer = nil
	}
	for _, view := range c.views {
		c.closeForeignToplevel(view)
		if view.closeSnapshotTimer != nil {
			view.closeSnapshotTimer.Stop()
			view.closeSnapshotTimer = nil
		}
		if view.closeSnapshot != nil {
			sceneFXNodeDestroy(view.closeSnapshot)
			view.closeSnapshot = nil
		}
		if view.resizeSnapshot != nil {
			sceneFXNodeDestroy(view.resizeSnapshot)
			view.resizeSnapshot = nil
		}
	}
	for id, node := range c.closingNodes {
		sceneFXNodeDestroy(node)
		delete(c.closingNodes, id)
	}
	c.destroyBackgroundEffects()
	c.animations = nil
	c.stopPost()
	// Before any seat goes: wlroots frees a seat's popup grab twice when the
	// seat is destroyed with the grab open (dismissGrabbedPopups).
	c.dismissGrabbedPopups(nil)
	for l := range c.listeners {
		l.Destroy()
	}
	c.listeners = nil
	c.sceneOutputs = nil
	c.mapped = nil
	c.sceneTrees = nil
	c.layerSurfaces = nil
	c.layerOrder = nil
	c.usable = nil
	c.popups = nil
	c.views = nil
	c.pointerDevices = nil
	c.pointerKinds = nil
	c.keyboardDevices = nil
	c.configurePointerHiding(false, nil)
	c.suppressedKeys = nil
	c.virtualOutputs = nil // the main backend destroyed theirs
	c.keyboardRoutes = nil
	c.pointerButtons = nil
	c.virtualKeyboards = nil
	c.virtualPointers = nil
	c.inputDestroyListeners = nil
	c.touchDevices = nil
	c.touchPoints = nil
	c.destroyInjectedSeats()
	c.destroyKeyboardGroup()
	if c.cursor != nil {
		C.wlr_cursor_destroy(c.cursor)
		c.cursor = nil
	}
	if c.xcursorManager != nil {
		C.wlr_xcursor_manager_destroy(c.xcursorManager)
		c.xcursorManager = nil
	}
	if c.display != nil {
		C.wl_display_destroy_clients(c.display)
	}
	c.finishCaptureProtocol()
	// wlroots frees the handles with the display.
	c.extWorkspaces = nil
	for output := range c.pacing.late {
		c.stopLateDrawing(output)
	}
	c.destroyBackend()
	if c.session != nil {
		C.wlr_session_destroy(c.session)
		c.session = nil
	}
	if c.display != nil {
		c.stopPacing()
		C.wl_display_destroy(c.display)
		c.display = nil
	}
	c.destroyPacing()
	c.destroyGlobalFilter()
	c.destroyBackgroundEffectProtocol()
	c.destroyClientWarp()
	if c.foreign != nil {
		c.foreign.handle.Delete()
		c.foreign = nil
	}
}

func (c *Compositor) destroyBackend() {
	if c.backend != nil {
		C.wlr_backend_destroy(c.backend)
		c.backend = nil
	}
}

func cCString(s string) *C.char { return C.CString(s) }

// keep holds listeners until they are dropped or the compositor is destroyed.
func (c *Compositor) keep(ls ...*Listener) {
	for _, l := range ls {
		if l == nil {
			continue
		}
		c.listeners[l] = struct{}{}
	}
}

// drop destroys a listener whose object has gone and forgets it, so windows
// and devices that come and go leave nothing behind.
func (c *Compositor) drop(l *Listener) {
	if l == nil {
		return
	}
	l.Destroy()
	delete(c.listeners, l)
}

// liveListeners is how many listeners the compositor holds, for tests.
func (c *Compositor) liveListeners() int { return len(c.listeners) }
