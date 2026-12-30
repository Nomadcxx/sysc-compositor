// Package bind parses the key and action subset applied by the compositor.
// Key names stay as XKB names so this package does not depend on cgo.
package bind

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

type Modifier uint8

const (
	ModifierCtrl Modifier = 1 << iota
	ModifierShift
	ModifierAlt
	ModifierSuper
	ModifierLevel3
	ModifierLevel5
)

type Modifiers uint8

type Trigger uint8

const (
	TriggerKey Trigger = iota
	TriggerMouse
	TriggerScroll
)

type Chord struct {
	Key       string
	Modifiers Modifiers
	UsesMod   bool
	Trigger   Trigger
}

type Action struct {
	DelayMS        *uint16
	Name           string
	Args           []string
	WorkspaceIndex uint8
	WorkspaceName  string
	ColumnIndex    uint8
	// Index is focus-column's, move-column-to-index's and
	// move-workspace-to-index's 1-based index (Niri's usize; 0 saturates).
	Index         int
	ColumnDisplay string
	Output        string
	// Mode is the key mode of switch-mode.
	Mode string
	// Count and Relative are set-master-count's. set-workspace-layout has its
	// layouts in Args.
	Count    int
	Relative bool
	// Scratchpad names the scratchpad of its two actions; empty is the unnamed one.
	Scratchpad string
	// VirtualOutput is create-virtual-output's and remove-virtual-output's.
	VirtualOutput VirtualOutput
	Focus         bool
	// WriteToDisk and ShowPointer are the screenshot actions' properties;
	// as in Niri, write-to-disk defaults to true, and show-pointer to true
	// for screenshot-screen and false for screenshot-window.
	WriteToDisk bool
	ShowPointer bool
	// SkipConfirmation is quit's skip-confirmation: quit without the exit
	// dialog.
	SkipConfirmation bool
	// Backward, MRUScope and MRUFilter are the window switcher's options:
	// mru-advance goes backward, mru-advance and mru-set-scope name a scope
	// (all, output or workspace; empty keeps the switcher's), and mru-advance
	// sets the filter (all or app-id; empty keeps it).
	Backward  bool
	MRUScope  string
	MRUFilter string
	// Size is the size argument of set-column-width and set-window-height.
	Size layout.SizeChange
	// LayoutTarget is switch-layout's Niri target: Next, Prev, or Index with
	// the layout in Index.
	LayoutTarget string
}

type Binding struct {
	Chord   Chord
	Actions []Action
	Repeat  bool
	// AllowWhenLocked lets the bind's spawn actions run while the session is
	// locked (Niri's allow-when-locked=true).
	AllowWhenLocked bool
	// IgnoresInhibit keeps the bind working while the focused surface
	// inhibits shortcuts (Niri's allow-inhibiting=false).
	IgnoresInhibit bool
	// AllModes keeps a general bind working while a key mode is on.
	AllModes bool
	// Cooldown is Niri's cooldown-ms: the bind runs at most once per
	// Cooldown; zero means no limit.
	Cooldown time.Duration
}

// DefaultMode is the key mode of the general binds.
const DefaultMode = "default"

const (
	ActionDoScreenTransition             = "do-screen-transition"
	ActionSetWindowWidth                 = "set-window-width"
	ActionCenterWindow                   = "center-window"
	ActionSwitchPresetWindowWidth        = "switch-preset-window-width"
	ActionSwitchPresetWindowWidthBack    = "switch-preset-window-width-back"
	ActionToggleWindowRuleOpacity        = "toggle-window-rule-opacity"
	ActionSwitchLayout                   = "switch-layout"
	ActionToggleDebugTint                = "toggle-debug-tint"
	ActionDebugToggleOpaqueRegions       = "debug-toggle-opaque-regions"
	ActionDebugToggleDamage              = "debug-toggle-damage"
	ActionCloseWindow                    = "close-window"
	ActionSpawn                          = "spawn"
	ActionSpawnSh                        = "spawn-sh"
	ActionFocusColumnLeft                = "focus-column-left"
	ActionFocusColumnRight               = "focus-column-right"
	ActionFocusColumnFirst               = "focus-column-first"
	ActionFocusColumnLast                = "focus-column-last"
	ActionMoveColumnLeft                 = "move-column-left"
	ActionMoveColumnRight                = "move-column-right"
	ActionMoveColumnToFirst              = "move-column-to-first"
	ActionMoveColumnToLast               = "move-column-to-last"
	ActionFocusWorkspace                 = "focus-workspace"
	ActionConsumeWindowIntoColumn        = "consume-window-into-column"
	ActionExpelWindowFromColumn          = "expel-window-from-column"
	ActionConsumeOrExpelWindowLeft       = "consume-or-expel-window-left"
	ActionConsumeOrExpelWindowRight      = "consume-or-expel-window-right"
	ActionToggleColumnTabbedDisplay      = "toggle-column-tabbed-display"
	ActionSetColumnDisplay               = "set-column-display"
	ActionFocusWindowInColumn            = "focus-window-in-column"
	ActionFocusWindowDown                = "focus-window-down"
	ActionFocusWindowUp                  = "focus-window-up"
	ActionFocusWindowPrevious            = "focus-window-previous"
	ActionMoveWindowDown                 = "move-window-down"
	ActionMoveWindowUp                   = "move-window-up"
	ActionToggleWindowFloating           = "toggle-window-floating"
	ActionToggleOverview                 = "toggle-overview"
	ActionToggleKeyboardShortcutsInhibit = "toggle-keyboard-shortcuts-inhibit"
	ActionPowerOffMonitors               = "power-off-monitors"
	ActionPowerOnMonitors                = "power-on-monitors"
	ActionSuspend                        = "suspend"
	ActionScreenshotScreen               = "screenshot-screen"
	ActionScreenshotWindow               = "screenshot-window"
	ActionScreenshot                     = "screenshot"
	ActionQuit                           = "quit"
	ActionShowHotkeyOverlay              = "show-hotkey-overlay"
	ActionSetDynamicCastWindow           = "set-dynamic-cast-window"
	ActionSetDynamicCastMonitor          = "set-dynamic-cast-monitor"
	ActionClearDynamicCastTarget         = "clear-dynamic-cast-target"
	ActionOpenOverview                   = "open-overview"
	ActionCloseOverview                  = "close-overview"
	ActionMoveWindowToFloating           = "move-window-to-floating"
	ActionMoveWindowToTiling             = "move-window-to-tiling"
	ActionFocusFloating                  = "focus-floating"
	ActionFocusTiling                    = "focus-tiling"
	ActionSwitchFocusFloatingAndTiling   = "switch-focus-between-floating-and-tiling"
	ActionFullscreenWindow               = "fullscreen-window"
	ActionToggleWindowedFullscreen       = "toggle-windowed-fullscreen"
	ActionSetWindowFullscreen            = "set-window-fullscreen"
	ActionUnsetWindowFullscreen          = "unset-window-fullscreen"
	ActionSetWindowMaximizedToEdges      = "set-window-maximized-to-edges"
	ActionUnsetWindowMaximizedToEdges    = "unset-window-maximized-to-edges"
	ActionSetWindowedFullscreen          = "set-windowed-fullscreen"
	ActionUnsetWindowedFullscreen        = "unset-windowed-fullscreen"
	ActionFocusPanelNext                 = "focus-panel-next"
	ActionFocusPanelPrevious             = "focus-panel-previous"
	ActionToggleTouchpad                 = "toggle-touchpad"
	ActionMoveWindowToScratchpad         = "move-window-to-scratchpad"
	ActionSwitchMode                     = "switch-mode"
	ActionSetWorkspaceLayout             = "set-workspace-layout"
	ActionSetMasterCount                 = "set-master-count"
	ActionToggleWindowPinned             = "toggle-window-pinned"
	ActionToggleScratchpad               = "toggle-scratchpad"
	ActionCreateVirtualOutput            = "create-virtual-output"
	ActionRemoveVirtualOutput            = "remove-virtual-output"
	ActionSetWorkspaceName               = "set-workspace-name"
	ActionUnsetWorkspaceName             = "unset-workspace-name"
	ActionMoveWindowToWorkspace          = "move-window-to-workspace"
	ActionMoveWindowToWorkspaceDown      = "move-window-to-workspace-down"
	ActionMoveWindowToWorkspaceUp        = "move-window-to-workspace-up"
	ActionMoveColumnToWorkspace          = "move-column-to-workspace"
	ActionMoveColumnToWorkspaceDown      = "move-column-to-workspace-down"
	ActionMoveColumnToWorkspaceUp        = "move-column-to-workspace-up"
	ActionMoveWindowToNewWorkspaceBelow  = "move-window-to-new-workspace-below"
	ActionMoveWindowToNewWorkspaceAbove  = "move-window-to-new-workspace-above"
	ActionMoveColumnToNewWorkspaceBelow  = "move-column-to-new-workspace-below"
	ActionMoveColumnToNewWorkspaceAbove  = "move-column-to-new-workspace-above"
	ActionMoveWindowToMonitor            = "move-window-to-monitor"
	ActionMoveColumnToMonitor            = "move-column-to-monitor"
	ActionMoveWorkspaceToMonitor         = "move-workspace-to-monitor"
	ActionFocusMonitor                   = "focus-monitor"
	ActionMoveWindowToMonitorLeft        = "move-window-to-monitor-left"
	ActionMoveWindowToMonitorRight       = "move-window-to-monitor-right"
	ActionMoveWindowToMonitorUp          = "move-window-to-monitor-up"
	ActionMoveWindowToMonitorDown        = "move-window-to-monitor-down"
	ActionMoveWindowToMonitorPrevious    = "move-window-to-monitor-previous"
	ActionMoveWindowToMonitorNext        = "move-window-to-monitor-next"
	ActionMoveColumnToMonitorLeft        = "move-column-to-monitor-left"
	ActionMoveColumnToMonitorRight       = "move-column-to-monitor-right"
	ActionMoveColumnToMonitorUp          = "move-column-to-monitor-up"
	ActionMoveColumnToMonitorDown        = "move-column-to-monitor-down"
	ActionMoveColumnToMonitorPrevious    = "move-column-to-monitor-previous"
	ActionMoveColumnToMonitorNext        = "move-column-to-monitor-next"
	ActionMoveWorkspaceToMonitorLeft     = "move-workspace-to-monitor-left"
	ActionMoveWorkspaceToMonitorRight    = "move-workspace-to-monitor-right"
	ActionMoveWorkspaceToMonitorUp       = "move-workspace-to-monitor-up"
	ActionMoveWorkspaceToMonitorDown     = "move-workspace-to-monitor-down"
	ActionMoveWorkspaceToMonitorPrevious = "move-workspace-to-monitor-previous"
	ActionMoveWorkspaceToMonitorNext     = "move-workspace-to-monitor-next"
	ActionFocusMonitorLeft               = "focus-monitor-left"
	ActionFocusMonitorRight              = "focus-monitor-right"
	ActionFocusMonitorUp                 = "focus-monitor-up"
	ActionFocusMonitorDown               = "focus-monitor-down"
	ActionFocusMonitorPrevious           = "focus-monitor-previous"
	ActionFocusMonitorNext               = "focus-monitor-next"
)

// The column width and window height actions of Niri.
const (
	ActionSetColumnWidth               = "set-column-width"
	ActionSwitchPresetColumnWidth      = "switch-preset-column-width"
	ActionSwitchPresetColumnWidthBack  = "switch-preset-column-width-back"
	ActionMaximizeColumn               = "maximize-column"
	ActionMaximizeWindowToEdges        = "maximize-window-to-edges"
	ActionCenterColumn                 = "center-column"
	ActionCenterVisibleColumns         = "center-visible-columns"
	ActionExpandColumnToAvailableWidth = "expand-column-to-available-width"
	ActionSetWindowHeight              = "set-window-height"
	ActionResetWindowHeight            = "reset-window-height"
	ActionSwitchPresetWindowHeight     = "switch-preset-window-height"
	ActionSwitchPresetWindowHeightBack = "switch-preset-window-height-back"
)

// M15 part 1: Niri's remaining navigation and workspace actions.
const (
	ActionFocusWorkspaceDown              = "focus-workspace-down"
	ActionFocusWorkspaceUp                = "focus-workspace-up"
	ActionFocusWorkspacePrevious          = "focus-workspace-previous"
	ActionMoveWorkspaceDown               = "move-workspace-down"
	ActionMoveWorkspaceUp                 = "move-workspace-up"
	ActionMoveWorkspaceToIndex            = "move-workspace-to-index"
	ActionFocusColumn                     = "focus-column"
	ActionFocusColumnRightOrFirst         = "focus-column-right-or-first"
	ActionFocusColumnLeftOrLast           = "focus-column-left-or-last"
	ActionFocusWindowOrMonitorUp          = "focus-window-or-monitor-up"
	ActionFocusWindowOrMonitorDown        = "focus-window-or-monitor-down"
	ActionFocusColumnOrMonitorLeft        = "focus-column-or-monitor-left"
	ActionFocusColumnOrMonitorRight       = "focus-column-or-monitor-right"
	ActionFocusWindowDownOrColumnLeft     = "focus-window-down-or-column-left"
	ActionFocusWindowDownOrColumnRight    = "focus-window-down-or-column-right"
	ActionFocusWindowUpOrColumnLeft       = "focus-window-up-or-column-left"
	ActionFocusWindowUpOrColumnRight      = "focus-window-up-or-column-right"
	ActionFocusWindowOrWorkspaceDown      = "focus-window-or-workspace-down"
	ActionFocusWindowOrWorkspaceUp        = "focus-window-or-workspace-up"
	ActionFocusWindowTop                  = "focus-window-top"
	ActionFocusWindowBottom               = "focus-window-bottom"
	ActionFocusWindowDownOrTop            = "focus-window-down-or-top"
	ActionFocusWindowUpOrBottom           = "focus-window-up-or-bottom"
	ActionMoveColumnLeftOrToMonitorLeft   = "move-column-left-or-to-monitor-left"
	ActionMoveColumnRightOrToMonitorRight = "move-column-right-or-to-monitor-right"
	ActionMoveColumnToIndex               = "move-column-to-index"
	ActionMoveWindowDownOrToWorkspaceDown = "move-window-down-or-to-workspace-down"
	ActionMoveWindowUpOrToWorkspaceUp     = "move-window-up-or-to-workspace-up"
	ActionSwapWindowLeft                  = "swap-window-left"
	ActionSwapWindowRight                 = "swap-window-right"
)

// The window switcher's actions, Niri's knuffel(skip) Mru actions: no bind
// names them; recent-windows binds and the open switcher's keys run them.
const (
	ActionMRUAdvance            = "mru-advance"
	ActionMRUConfirm            = "mru-confirm"
	ActionMRUCancel             = "mru-cancel"
	ActionMRUCloseCurrentWindow = "mru-close-current-window"
	ActionMRUFirst              = "mru-first"
	ActionMRULast               = "mru-last"
	ActionMRUSetScope           = "mru-set-scope"
	ActionMRUCycleScope         = "mru-cycle-scope"
)

// ResolveModKey follows Niri's backend defaults: Super on native/headless,
// Alt in a nested Wayland session. An explicit nested key wins; otherwise the
// nested default flips when mod-key is Alt.
func ResolveModKey(normal, nested string, isNested bool) (Modifier, error) {
	normalKey := ModifierSuper
	if normal != "" {
		parsed, err := parseModifier(normal)
		if err != nil {
			return 0, fmt.Errorf("mod-key: %w", err)
		}
		normalKey = parsed
	}
	if !isNested {
		return normalKey, nil
	}
	if nested != "" {
		parsed, err := parseModifier(nested)
		if err != nil {
			return 0, fmt.Errorf("mod-key-nested: %w", err)
		}
		return parsed, nil
	}
	if normalKey == ModifierAlt {
		return ModifierSuper, nil
	}
	return ModifierAlt, nil
}

func parseModifier(name string) (Modifier, error) {
	switch strings.ToLower(name) {
	case "ctrl", "control":
		return ModifierCtrl, nil
	case "shift":
		return ModifierShift, nil
	case "alt":
		return ModifierAlt, nil
	case "super", "win":
		return ModifierSuper, nil
	case "iso_level3_shift", "mod5":
		return ModifierLevel3, nil
	case "iso_level5_shift", "mod3":
		return ModifierLevel5, nil
	default:
		return 0, fmt.Errorf("invalid modifier %q", name)
	}
}

func ParseModKey(name string) (Modifier, error) {
	return parseModifier(name)
}

// ParseChord parses modifiers followed by an XKB keysym name. compositor is
// the backend-resolved meaning of the special Mod modifier.
func ParseChord(spec string) (Chord, error) {
	parts := strings.Split(spec, "+")
	if len(parts) == 0 || parts[len(parts)-1] == "" {
		return Chord{}, fmt.Errorf("empty key name in bind %q", spec)
	}
	key := parts[len(parts)-1]
	if strings.ContainsAny(key, " \t\r\n") || strings.Contains(key, "+") || isModifierName(key) {
		return Chord{}, fmt.Errorf("invalid XKB key name %q", key)
	}
	var modifiers Modifiers
	usesMod := false
	for _, part := range parts[:len(parts)-1] {
		if part == "" {
			return Chord{}, fmt.Errorf("empty modifier in bind %q", spec)
		}
		if strings.EqualFold(part, "mod") {
			if usesMod {
				return Chord{}, fmt.Errorf("duplicate modifier %q in bind %q", part, spec)
			}
			usesMod = true
			continue
		}
		modifier, err := parseModifier(part)
		if err != nil {
			return Chord{}, fmt.Errorf("bind %q: %w", spec, err)
		}
		if modifiers&Modifiers(modifier) != 0 {
			return Chord{}, fmt.Errorf("duplicate modifier %q in bind %q", part, spec)
		}
		modifiers |= Modifiers(modifier)
	}
	return Chord{Key: key, Modifiers: modifiers, UsesMod: usesMod, Trigger: triggerForKey(key)}, nil
}

func triggerForKey(key string) Trigger {
	switch strings.ToLower(key) {
	case "mouseleft", "mouseright", "mousemiddle", "mouseback", "mouseforward":
		return TriggerMouse
	case "wheelscrolldown", "wheelscrollup", "wheelscrollleft", "wheelscrollright",
		"touchpadscrolldown", "touchpadscrollup", "touchpadscrollleft", "touchpadscrollright":
		return TriggerScroll
	default:
		return TriggerKey
	}
}

// ResolveMod replaces the special Mod token after the backend is known.
func (c Chord) ResolveMod(compositor Modifier) Chord {
	if c.UsesMod {
		c.Modifiers |= Modifiers(compositor)
		c.UsesMod = false
	}
	return c
}

func isModifierName(name string) bool {
	_, err := parseModifier(name)
	return err == nil || strings.EqualFold(name, "mod")
}

// ParseAction returns supported=false for valid action names outside the
// implemented Niri subset. The config loader keeps those names in warnings.
func ParseAction(name string, args []string) (Action, bool, error) {
	action := Action{Name: name, Args: append([]string(nil), args...)}
	switch name {
	case ActionCloseWindow, ActionFocusColumnLeft, ActionFocusColumnRight,
		ActionFocusColumnFirst, ActionFocusColumnLast, ActionMoveColumnLeft,
		ActionMoveColumnRight, ActionMoveColumnToFirst, ActionMoveColumnToLast,
		ActionConsumeWindowIntoColumn, ActionExpelWindowFromColumn,
		ActionConsumeOrExpelWindowLeft, ActionConsumeOrExpelWindowRight,
		ActionToggleColumnTabbedDisplay, ActionFocusWindowDown, ActionFocusWindowUp,
		ActionFocusWindowPrevious,
		ActionMoveWindowDown, ActionMoveWindowUp, ActionToggleWindowFloating, ActionToggleWindowPinned,
		ActionMoveWindowToFloating, ActionMoveWindowToTiling,
		ActionFocusFloating, ActionFocusTiling, ActionSwitchFocusFloatingAndTiling,
		ActionFullscreenWindow, ActionToggleWindowedFullscreen,
		ActionSetWindowFullscreen, ActionUnsetWindowFullscreen, ActionSetWindowMaximizedToEdges, ActionUnsetWindowMaximizedToEdges, ActionSetWindowedFullscreen, ActionUnsetWindowedFullscreen, ActionFocusPanelNext, ActionFocusPanelPrevious, ActionToggleTouchpad,
		ActionToggleOverview, ActionOpenOverview, ActionCloseOverview,
		ActionToggleKeyboardShortcutsInhibit, ActionPowerOffMonitors, ActionPowerOnMonitors, ActionSuspend,
		ActionScreenshotScreen, ActionScreenshotWindow, ActionScreenshot, ActionQuit, ActionShowHotkeyOverlay,
		ActionSetDynamicCastWindow, ActionClearDynamicCastTarget:
		if len(args) != 0 {
			return Action{}, true, fmt.Errorf("%s takes no arguments", name)
		}
		return action, true, nil
	case ActionSpawn:
		if len(args) == 0 {
			return Action{}, true, fmt.Errorf("spawn needs a command")
		}
		return action, true, nil
	case ActionSetDynamicCastMonitor:
		if len(args) > 1 {
			return Action{}, true, fmt.Errorf("%s takes at most one output name", name)
		}
		if len(args) == 1 {
			action.Output = args[0]
		}
		return action, true, nil
	case ActionSpawnSh:
		if len(args) != 1 {
			return Action{}, true, fmt.Errorf("spawn-sh takes one command string")
		}
		return action, true, nil
	case ActionFocusWorkspace:
		if err := parseWorkspaceReference(&action, args); err != nil {
			return Action{}, true, err
		}
		return action, true, nil
	case ActionMoveColumnToWorkspace, ActionMoveWindowToWorkspace:
		if err := parseWorkspaceReference(&action, args); err != nil {
			return Action{}, true, err
		}
		action.Focus = true
		return action, true, nil
	case ActionMoveWindowToNewWorkspaceBelow, ActionMoveWindowToNewWorkspaceAbove, ActionMoveColumnToNewWorkspaceBelow, ActionMoveColumnToNewWorkspaceAbove:
		if len(args) != 0 {
			if err := parseWorkspaceReference(&action, args); err != nil {
				return Action{}, true, err
			}
		}
		action.Focus = true
		return action, true, nil
	case ActionMoveWindowToWorkspaceDown, ActionMoveWindowToWorkspaceUp,
		ActionMoveColumnToWorkspaceDown, ActionMoveColumnToWorkspaceUp:
		if len(args) != 0 {
			return Action{}, true, fmt.Errorf("%s takes no arguments", name)
		}
		action.Focus = true
		return action, true, nil
	case ActionSetWorkspaceLayout:
		if _, err := layout.ParseModes(args); err != nil {
			return Action{}, true, fmt.Errorf("%s: %w", name, err)
		}
		action.Args = args
		return action, true, nil
	case ActionSetMasterCount:
		if len(args) != 1 {
			return Action{}, true, fmt.Errorf("%s takes one count", name)
		}
		var err error
		if action.Count, action.Relative, err = layout.ParseMasterCount(args[0]); err != nil {
			return Action{}, true, fmt.Errorf("%s: %w", name, err)
		}
		return action, true, nil
	case ActionCreateVirtualOutput, ActionRemoveVirtualOutput:
		parse := ParseVirtualOutput
		if name == ActionRemoveVirtualOutput {
			parse = ParseVirtualOutputName
		}
		var err error
		if action.VirtualOutput, err = parse(args); err != nil {
			return Action{}, true, fmt.Errorf("%s: %w", name, err)
		}
		return action, true, nil
	case ActionSwitchMode:
		if len(args) != 1 || args[0] == "" {
			return Action{}, true, fmt.Errorf("%s takes one mode name", name)
		}
		action.Mode = args[0]
		return action, true, nil
	case ActionMoveWindowToScratchpad, ActionToggleScratchpad:
		if len(args) > 1 || len(args) == 1 && args[0] == "" {
			return Action{}, true, fmt.Errorf("%s takes at most one scratchpad name", name)
		}
		if len(args) == 1 {
			action.Scratchpad = args[0]
		}
		return action, true, nil
	case ActionSetWorkspaceName:
		if len(args) != 1 || args[0] == "" {
			return Action{}, true, fmt.Errorf("set-workspace-name takes one non-empty name")
		}
		action.WorkspaceName = args[0]
		return action, true, nil
	case ActionUnsetWorkspaceName:
		if len(args) != 0 {
			return Action{}, true, fmt.Errorf("unset-workspace-name takes no arguments")
		}
		return action, true, nil
	case ActionMoveWindowToMonitor, ActionMoveColumnToMonitor, ActionMoveWorkspaceToMonitor, ActionFocusMonitor:
		if len(args) != 1 || args[0] == "" {
			return Action{}, true, fmt.Errorf("%s takes one non-empty output name", name)
		}
		action.Output = args[0]
		return action, true, nil
	case ActionMoveWindowToMonitorLeft, ActionMoveWindowToMonitorRight,
		ActionMoveWindowToMonitorUp, ActionMoveWindowToMonitorDown,
		ActionMoveWindowToMonitorPrevious, ActionMoveWindowToMonitorNext,
		ActionMoveColumnToMonitorLeft, ActionMoveColumnToMonitorRight,
		ActionMoveColumnToMonitorUp, ActionMoveColumnToMonitorDown,
		ActionMoveColumnToMonitorPrevious, ActionMoveColumnToMonitorNext,
		ActionMoveWorkspaceToMonitorLeft, ActionMoveWorkspaceToMonitorRight,
		ActionMoveWorkspaceToMonitorUp, ActionMoveWorkspaceToMonitorDown,
		ActionMoveWorkspaceToMonitorPrevious, ActionMoveWorkspaceToMonitorNext,
		ActionFocusMonitorLeft, ActionFocusMonitorRight, ActionFocusMonitorUp,
		ActionFocusMonitorDown, ActionFocusMonitorPrevious, ActionFocusMonitorNext:
		if len(args) != 0 {
			return Action{}, true, fmt.Errorf("%s takes no arguments", name)
		}
		return action, true, nil
	case ActionFocusWindowInColumn:
		if len(args) != 1 {
			return Action{}, true, fmt.Errorf("focus-window-in-column takes one index")
		}
		index, err := strconv.ParseUint(args[0], 10, 8)
		if err != nil || index == 0 {
			return Action{}, true, fmt.Errorf("focus-window-in-column index must be from 1 to 255")
		}
		action.ColumnIndex = uint8(index)
		return action, true, nil
	case ActionFocusWorkspaceDown, ActionFocusWorkspaceUp, ActionFocusWorkspacePrevious, ActionMoveWorkspaceDown, ActionMoveWorkspaceUp, ActionFocusColumnRightOrFirst, ActionFocusColumnLeftOrLast, ActionFocusWindowOrMonitorUp, ActionFocusWindowOrMonitorDown, ActionFocusColumnOrMonitorLeft, ActionFocusColumnOrMonitorRight, ActionFocusWindowDownOrColumnLeft, ActionFocusWindowDownOrColumnRight, ActionFocusWindowUpOrColumnLeft, ActionFocusWindowUpOrColumnRight, ActionFocusWindowOrWorkspaceDown, ActionFocusWindowOrWorkspaceUp, ActionFocusWindowTop, ActionFocusWindowBottom, ActionFocusWindowDownOrTop, ActionFocusWindowUpOrBottom, ActionMoveColumnLeftOrToMonitorLeft, ActionMoveColumnRightOrToMonitorRight, ActionMoveWindowDownOrToWorkspaceDown, ActionMoveWindowUpOrToWorkspaceUp, ActionSwapWindowLeft, ActionSwapWindowRight:
		if len(args) != 0 {
			return Action{}, true, fmt.Errorf("%s takes no arguments", name)
		}
		return action, true, nil
	case ActionFocusColumn, ActionMoveColumnToIndex, ActionMoveWorkspaceToIndex:
		if len(args) != 1 {
			return Action{}, true, fmt.Errorf("%s takes one index", name)
		}
		index, err := strconv.ParseUint(args[0], 10, 31)
		if err != nil {
			return Action{}, true, fmt.Errorf("%s index must be a non-negative integer", name)
		}
		action.Index = int(index)
		return action, true, nil
	case ActionSetColumnDisplay:
		if len(args) != 1 || (args[0] != "normal" && args[0] != "tabbed") {
			return Action{}, true, fmt.Errorf("set-column-display takes `normal` or `tabbed`")
		}
		action.ColumnDisplay = args[0]
		return action, true, nil
	case ActionSetColumnWidth, ActionSetWindowHeight, ActionSetWindowWidth:
		if len(args) != 1 {
			return Action{}, true, fmt.Errorf("%s takes one size", name)
		}
		size, err := layout.ParseSizeChange(args[0])
		if err != nil {
			return Action{}, true, fmt.Errorf("%s: %w", name, err)
		}
		action.Size = size
		return action, true, nil
	case ActionSwitchLayout:
		if len(args) != 1 {
			return Action{}, true, fmt.Errorf(`switch-layout takes "next", "prev" or a layout index`)
		}
		switch args[0] {
		case "next":
			action.LayoutTarget = "Next"
		case "prev":
			action.LayoutTarget = "Prev"
		default:
			index, err := strconv.ParseUint(args[0], 10, 8)
			if err != nil {
				return Action{}, true, fmt.Errorf(`switch-layout takes "next", "prev" or a layout index`)
			}
			action.LayoutTarget, action.Index = "Index", int(index)
		}
		return action, true, nil
	case ActionDoScreenTransition, ActionSwitchPresetWindowWidth, ActionSwitchPresetWindowWidthBack, ActionCenterWindow, ActionToggleWindowRuleOpacity, ActionSwitchPresetColumnWidth, ActionSwitchPresetColumnWidthBack,
		ActionToggleDebugTint, ActionDebugToggleOpaqueRegions, ActionDebugToggleDamage,
		ActionMaximizeColumn, ActionMaximizeWindowToEdges, ActionCenterColumn,
		ActionCenterVisibleColumns, ActionExpandColumnToAvailableWidth,
		ActionResetWindowHeight, ActionSwitchPresetWindowHeight,
		ActionSwitchPresetWindowHeightBack:
		if len(args) != 0 {
			return Action{}, true, fmt.Errorf("%s takes no arguments", name)
		}
		return action, true, nil
	default:
		return action, false, nil
	}
}

func parseWorkspaceReference(action *Action, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("%s takes one index or name", action.Name)
	}
	index, err := strconv.ParseUint(args[0], 10, 64)
	if err == nil {
		if index == 0 || index > 255 {
			return fmt.Errorf("%s index must be from 1 to 255", action.Name)
		}
		action.WorkspaceIndex = uint8(index)
		return nil
	}
	if args[0] == "" {
		return fmt.Errorf("%s name must not be empty", action.Name)
	}
	action.WorkspaceName = args[0]
	return nil
}

func IsSupportedAction(name string) bool {
	switch name {
	case ActionDoScreenTransition, ActionSetWindowWidth, ActionCenterWindow, ActionSwitchPresetWindowWidth, ActionSwitchPresetWindowWidthBack, ActionToggleWindowRuleOpacity,
		ActionSwitchLayout, ActionToggleDebugTint, ActionDebugToggleOpaqueRegions, ActionDebugToggleDamage:
		return true
	case ActionCloseWindow, ActionSpawn, ActionSpawnSh,
		ActionFocusColumnLeft, ActionFocusColumnRight, ActionFocusColumnFirst,
		ActionFocusColumnLast, ActionMoveColumnLeft, ActionMoveColumnRight,
		ActionMoveColumnToFirst, ActionMoveColumnToLast, ActionFocusWorkspace,
		ActionConsumeWindowIntoColumn, ActionExpelWindowFromColumn,
		ActionConsumeOrExpelWindowLeft, ActionConsumeOrExpelWindowRight,
		ActionToggleColumnTabbedDisplay, ActionSetColumnDisplay, ActionFocusWindowInColumn,
		ActionFocusWindowDown, ActionFocusWindowUp, ActionFocusWindowPrevious,
		ActionMoveWindowDown, ActionMoveWindowUp,
		ActionToggleWindowPinned, ActionToggleWindowFloating, ActionMoveWindowToFloating, ActionMoveWindowToTiling,
		ActionFocusFloating, ActionFocusTiling, ActionSwitchFocusFloatingAndTiling,
		ActionFullscreenWindow, ActionToggleWindowedFullscreen,
		ActionSetWindowFullscreen, ActionUnsetWindowFullscreen, ActionSetWindowMaximizedToEdges, ActionUnsetWindowMaximizedToEdges, ActionSetWindowedFullscreen, ActionUnsetWindowedFullscreen, ActionFocusPanelNext, ActionFocusPanelPrevious, ActionToggleTouchpad,
		ActionToggleOverview, ActionOpenOverview, ActionCloseOverview,
		ActionToggleKeyboardShortcutsInhibit, ActionPowerOffMonitors, ActionPowerOnMonitors, ActionSuspend,
		ActionScreenshotScreen, ActionScreenshotWindow, ActionScreenshot, ActionQuit, ActionShowHotkeyOverlay,
		ActionSetDynamicCastWindow, ActionSetDynamicCastMonitor, ActionClearDynamicCastTarget,
		ActionSetWorkspaceName, ActionUnsetWorkspaceName, ActionSwitchMode, ActionSetWorkspaceLayout, ActionSetMasterCount, ActionMoveWindowToScratchpad, ActionToggleScratchpad,
		ActionCreateVirtualOutput, ActionRemoveVirtualOutput,
		ActionMoveWindowToWorkspace, ActionMoveWindowToWorkspaceDown, ActionMoveWindowToWorkspaceUp,
		ActionMoveColumnToWorkspace, ActionMoveColumnToWorkspaceDown, ActionMoveColumnToWorkspaceUp,
		ActionMoveWindowToNewWorkspaceBelow, ActionMoveWindowToNewWorkspaceAbove, ActionMoveColumnToNewWorkspaceBelow, ActionMoveColumnToNewWorkspaceAbove,
		ActionMoveWindowToMonitor, ActionMoveColumnToMonitor, ActionMoveWorkspaceToMonitor, ActionFocusMonitor,
		ActionMoveWindowToMonitorLeft, ActionMoveWindowToMonitorRight,
		ActionMoveWindowToMonitorUp, ActionMoveWindowToMonitorDown,
		ActionMoveWindowToMonitorPrevious, ActionMoveWindowToMonitorNext,
		ActionMoveColumnToMonitorLeft, ActionMoveColumnToMonitorRight,
		ActionMoveColumnToMonitorUp, ActionMoveColumnToMonitorDown,
		ActionMoveColumnToMonitorPrevious, ActionMoveColumnToMonitorNext,
		ActionMoveWorkspaceToMonitorLeft, ActionMoveWorkspaceToMonitorRight,
		ActionMoveWorkspaceToMonitorUp, ActionMoveWorkspaceToMonitorDown,
		ActionMoveWorkspaceToMonitorPrevious, ActionMoveWorkspaceToMonitorNext,
		ActionFocusMonitorLeft, ActionFocusMonitorRight, ActionFocusMonitorUp,
		ActionFocusMonitorDown, ActionFocusMonitorPrevious, ActionFocusMonitorNext,
		ActionFocusWorkspaceDown, ActionFocusWorkspaceUp, ActionFocusWorkspacePrevious, ActionMoveWorkspaceDown, ActionMoveWorkspaceUp, ActionFocusColumnRightOrFirst, ActionFocusColumnLeftOrLast, ActionFocusWindowOrMonitorUp, ActionFocusWindowOrMonitorDown, ActionFocusColumnOrMonitorLeft, ActionFocusColumnOrMonitorRight, ActionFocusWindowDownOrColumnLeft, ActionFocusWindowDownOrColumnRight, ActionFocusWindowUpOrColumnLeft, ActionFocusWindowUpOrColumnRight, ActionFocusWindowOrWorkspaceDown, ActionFocusWindowOrWorkspaceUp, ActionFocusWindowTop, ActionFocusWindowBottom, ActionFocusWindowDownOrTop, ActionFocusWindowUpOrBottom, ActionMoveColumnLeftOrToMonitorLeft, ActionMoveColumnRightOrToMonitorRight, ActionMoveWindowDownOrToWorkspaceDown, ActionMoveWindowUpOrToWorkspaceUp, ActionSwapWindowLeft, ActionSwapWindowRight, ActionFocusColumn, ActionMoveColumnToIndex, ActionMoveWorkspaceToIndex, ActionSetColumnWidth, ActionSwitchPresetColumnWidth, ActionSwitchPresetColumnWidthBack, ActionMaximizeColumn, ActionMaximizeWindowToEdges, ActionCenterColumn, ActionCenterVisibleColumns, ActionExpandColumnToAvailableWidth, ActionSetWindowHeight, ActionResetWindowHeight, ActionSwitchPresetWindowHeight, ActionSwitchPresetWindowHeightBack:
		return true
	default:
		return false
	}
}
