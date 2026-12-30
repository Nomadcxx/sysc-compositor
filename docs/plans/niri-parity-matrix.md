# niri parity matrix

Fill as milestones land. Do not duplicate this list in the design doc.

Pin: **niri-ipc 26.4.0**. Behaviour: niri **26.04**.

Legend: `[ ]` missing · `[~]` partial · `[x]` done.

Audited 2026-12-23: main `8bd3aa8` against Niri 26.04's source, the two validators and the globals a running
Niri 26.04 advertises. The audit read source and ran no nested or native session. Open gaps name their issue.

## Requests (16)

| Request | Status | Milestone |
|---|---|---|
| Version | [x] | M2 — `sysc-compositor <version> (niri-ipc 26.4.0)` |
| Outputs | [x] | M3 — wlroots output snapshots |
| Workspaces | [x] | M3/M5/M6 — stable per-output IDs, names, active plus trailing empty workspace, dynamic indices |
| Windows | [x] | M4 — mapped toplevels with stable IDs and logical geometry; M12 retires IDs on unmap and issues fresh IDs on remap while retaining placement (`TestWindowRemapRetiresItsPublicID`); offscreen centers fall back to the focused output; the record carries an `is_fullscreen` flag, which Niri 26.04 does not send, so a shell can step aside for a fullscreen window |
| Layers | [x] | M3 — mapped layer-shell surfaces |
| KeyboardLayouts | [x] | M9 — configured XKB names and active index; `SwitchLayout` updates the active layout |
| FocusedOutput | [x] | M3/M6 — active output follows keyboard focus; first connected output is the initial and disconnect fallback; monitor focus warps the pointer to output center |
| FocusedWindow | [x] | M4 — actual keyboard-focused mapped window, otherwise null |
| PickWindow | [x] | M15 part 4 — a click returns the window under it, or null for empty space or Escape; the click and its release reach no client, and the request ends with its client, a lock or a newer pick (`TestWindowPickerReturnsWindowAndSuppressesItsClick`, `TestNiriPickerRequestsReturnTheirCorrelatedResult`, `TestNiriPickerDisconnectCancelsTheRequest`) |
| PickColor | [x] | M15 part 4 — the M12 picker now answers the IPC request that asked, and cancels when that client goes away (same tests) |
| Action | [~] | M2: all 141 decode; per-action below |
| Output | [x] | M15 — transient output actions through the shared apply engine; missing-output edits survive reconnect, reload restores file config; IPC/D-Bus end-to-end test |
| EventStream | [x] | M3–M12 — bounded subscribers, current baseline and all 19 event variants, including mixed PipeWire/legacy cast activity |
| ReturnError | [x] | M2 |
| OverviewState | [x] | M7 — Niri 26.04 query returns open state |
| Casts | [x] | M12 — immutable PipeWire and legacy damage-copy activity, shared unique IDs, pending dynamic targets, peer PID, queue-head output and inactivity expiry (`sysc-2042`); VM gate: OBS 33's portal cast and a dynamic target's Nothing-to-Output change |

## Events (19)

| Event | Status | Milestone |
|---|---|---|
| WorkspacesChanged | [x] | M3 — workspace topology changes |
| WorkspaceUrgencyChanged | [x] | M6 — urgency state transitions and clearing on focus |
| WorkspaceActivated | [x] | M3 — focus and activation changes |
| WorkspaceActiveWindowChanged | [x] | M4 — retained layout-focused window per output workspace, even while a layer owns keyboard focus |
| WindowsChanged | [x] | M4 — populated initial EventStream snapshot |
| WindowOpenedOrChanged | [x] | M4 — map and metadata changes |
| WindowClosed | [x] | M4 — unmap/destroy |
| WindowFocusChanged | [x] | M4 — focus changes and clear, following Niri event semantics |
| WindowFocusTimestampChanged | [x] | M4 — monotonic timestamp after Niri's debounce (`recent-windows.debounce-ms`, M11); a key sent to the focused window commits it at once |
| WindowUrgencyChanged | [x] | M6 — urgency actions and state transitions |
| WindowLayoutsChanged | [x] | M5 — tile order, position, and size changes |
| KeyboardLayoutsChanged | [x] | M3/M9 — publishes configured layouts and active-index changes |
| KeyboardLayoutSwitched | [x] | M3/M9 — publishes XKB layout changes and `SwitchLayout` actions |
| OverviewOpenedOrClosed | [x] | M7 — initial state and open/close transitions |
| ConfigLoaded | [x] | M3/M9 — initial config result and successful or failed reloads |
| ScreenshotCaptured | [x] | M11 — path written or null (`TestScreenshotScreenWritesThePNGAndReportsIt`) |
| CastsChanged | [x] | M12 — mixed PipeWire and legacy activity in the current baseline |
| CastStartedOrChanged | [x] | M12 — PipeWire target/node/activity and legacy damage-copy start/output changes |
| CastStopped | [x] | M12 — PipeWire session/target/daemon retirement and legacy timeout/caller/frame cleanup; mixed-producer isolation tested |

## Actions (141)

Until implemented, decode and reply `Err` with `unimplemented: <Name>`. Tick when the action does what niri does.

### Session

| Action | Status | Milestone |
|---|---|---|
| Quit | [x] | M2/M11 — `skip_confirmation` quits at once; otherwise Niri's exit dialog asks first, over the lock screen too; Enter quits, any other key, button or scroll closes it. IPC and the `quit` bind (`skip-confirmation`, allowed while locked) |
| PowerOffMonitors | [x] | M10 (owner Q8) — keeps output and workspace state; injected input is refused while every output is off, user input wakes them (`TestPowerOffPreservesOutputAndWorkspaceStateAndRestoresOnlyItsOutputs`, `TestIdleNotifiesOnlyUserActivityAndHonoursInhibitors`) |
| PowerOnMonitors | [x] | M10 (owner Q8) — restores only the outputs PowerOffMonitors turned off |
| Spawn | [x] | M2. 2026-12-23: bind, switch and IPC spawns carry an activation token (`TestSpawnPassesTheActivationToken`), which lets a window take the focus from a fullscreen one (`TestActivationTokenFocusesOverAFullscreenWindow`); under systemd each command gets its own scope |
| SpawnSh | [~] | M2; as Spawn |
| DoScreenTransition | [x] | M15 part 4 — display, screenshot and screencast frames are frozen apart, held for `delay-ms` (default 250) and faded over 500 ms of real time, under the config notification, exit dialog and lock; a lock or a stricter capture rule drops them (`TestScreenTransitionUsesUnadjustedDelayAndFade`, `TestScreenTransitionRetainsPixelsAndClearsOnLock`, `TestScreenTransitionReplyFollowsTheSnapshot`) |
| LoadConfigFile | [x] | M9 — reloads the active config or switches roots after a successful explicit load; M12 VM gate: without a named config every load searches the user then the system path again, and both are watched, so a config created after startup loads (`TestConfigCreatedAfterStartupLoads`) |
| ToggleKeyboardShortcutsInhibit | [x] | M10 — IPC action and `toggle-keyboard-shortcuts-inhibit` bind (`TestShortcutsInhibitPassesBindsToTheFocusedClient`) |
| SwitchLayout | [x] | M9 — next, previous, or indexed XKB layout |
| ShowHotkeyOverlay | [x] | M11 — IPC and the `show-hotkey-overlay` bind; Niri's action list, bind preference, `hotkey-overlay-title` (string or null) and key names |

### Screenshot

| Action | Status | Milestone |
|---|---|---|
| Screenshot | [~] | M11 — interactive UI: frozen outputs, dimmed outside a dragged selection, Niri's help panel and capture button, Space/Return save, Ctrl+C clipboard only, P toggles the frozen pointer (`show_pointer`), Escape cancels, a click selects 32×32 (`TestScreenshotUISelectsAndCapturesARegion`, `TestScreenshotUIHintTogglesThePointerAndCaptures`); the move, monitor-move, quit and power binds act during it as Niri's allowed_during_screenshot (`TestScreenshotUIMovesTheSelectionByBinds`); M15 part 4: the size binds resize the selection in physical pixels, at fractional scales and rotations (`TestScreenshotSizingPreservesPhysicalPixels`, `TestScreenshotSizingUsesUprightFractionalOutput`), and the open animation uses Niri's easing |
| ScreenshotScreen | [x] | M11 — PNG to clipboard and screenshot-path, IPC and bind; `show_pointer` draws the theme or client pointer image (`TestScreenshotScreenDrawsThePointerWhenAsked`) |
| ScreenshotWindow | [x] | M11 — the window alone at its output scale, IPC (with id) and bind; `show_pointer` draws the pointer where it is over the window |

### Window focus and workspace

| Action | Status | Milestone |
|---|---|---|
| FocusWindow | [x] | M4 — stable mapped-window ID |
| CloseWindow | [x] | M4 — sends xdg-toplevel close for an explicit ID or the retained Niri layout focus |
| FocusWorkspace | [x] | M4/M5/M6 — stable ID, current-output index, or named workspace |
| FocusWindowDown/Up | [x] | M6 — adjacent tiled window or nearest floating window in the vertical direction |
| FocusWindowPrevious | [x] | M11 — newest focus timestamp other than the layout-focused window; commits the pending stamp first (`TestFocusWindowPreviousCommitsTheWindowItLeaves`) |
| MoveWindowDown/Up | [x] | M6 — reorder a tiled window within its column or move a floating window by 50 logical pixels |
| MoveWindowToWorkspaceDown/Up | [x] | M6 — move the active window between adjacent workspaces, with focus following by default |
| MoveColumnToWorkspaceDown/Up | [x] | M6 — move the focused column with its tabs; a focused floating window moves alone |
| MoveWindowToWorkspace / MoveColumnToWorkspace | [x] | M6 — explicit index or name target, preserving stable window/workspace IDs |
| SetWorkspaceName / UnsetWorkspaceName | [x] | M6 — explicit or focused workspace; names are unique case-insensitively |
| MoveFloatingWindow | [x] | M6 — fixed/proportional position changes for an explicit or focused window; scene position and saved position across floating toggles verified |

### M6 columns, floating, fullscreen, urgency, and monitors

| Action | Status | Milestone |
|---|---|---|
| ConsumeWindowIntoColumn / ExpelWindowFromColumn | [x] | M6 — move windows into and out of a focused column |
| ConsumeOrExpelWindowLeft/Right | [x] | M6 — directional consume/expel, including explicit-window IPC targets |
| ToggleColumnTabbedDisplay / SetColumnDisplay | [x] | M6 — normal and tabbed columns; inactive tabs are hidden and excluded from hit testing |
| FocusWindowInColumn | [x] | M6 — focus a tab by 1-based index |
| ToggleWindowFloating / MoveWindowToFloating / MoveWindowToTiling | [x] | M6 — preserve floating placement and restore tiled geometry |
| FocusFloating / FocusTiling / SwitchFocusBetweenFloatingAndTiling | [x] | M6 — switch keyboard focus between the two layouts |
| FullscreenWindow / ToggleWindowedFullscreen | [x] | M6 — windowed fullscreen sets XDG fullscreen state while retaining ordinary placement. 2026-12-26 (`sysc-2488`): a fullscreen window is a column that covers its output, as in Niri: focus scrolls away from it and back (`TestFullscreenWindowIsAColumnOfTheStrip`), tabs go fullscreen together, a stacked window gets its own column, and floating windows hide behind it unless one has the focus. A window that opens meanwhile does not move it (`TestWindowOpenedBehindFullscreenLeavesItAlone`). A tiled window stays on its own output (`sysc-2493`): one wholly past the edge is not drawn (`TestScrolledColumnStaysOffTheNextOutput`) and still shows in the overview (`TestOverviewShowsColumnsPastTheEdge`); one partly past it is cut at the edge, which needs `wlr_scene_node_set_clip_box` from our SceneFX fork (`TestPartlyVisibleColumnStaysOffTheNextOutput`), and with the stock SceneFX still shows on the next output. 2026-12-30: only black shows through a fullscreen window or around a smaller one, which is centred, as in Niri; the wallpaper no longer costs either of them direct scanout (`TestFullscreenWindowHidesWhatIsBehindIt`) |
| ToggleWindowUrgent / SetWindowUrgent / UnsetWindowUrgent | [x] | M6 — urgency updates flow into window and workspace snapshots and events |
| FocusMonitor / FocusMonitorLeft/Right/Up/Down/Previous/Next | [x] | M6 — output selection and pointer warp; multi-output hardware behavior remains unproven on the one-output testbench |
| MoveWindowToMonitor / MoveWindowToMonitorLeft/Right/Up/Down/Previous/Next | [x] | M6 — explicit output and relative-output moves |
| MoveColumnToMonitor / MoveColumnToMonitorLeft/Right/Up/Down/Previous/Next | [x] | M6 — move a tiled column, or the focused floating window |
| MoveWorkspaceToMonitor / MoveWorkspaceToMonitorLeft/Right/Up/Down/Previous/Next | [x] | M6 — move the selected or focused workspace between outputs |

### Column width and window height

The family Niri's own default config binds, and which the compositor used to accept without
applying. Niri's semantics, the deliberate differences and the code are in
[the sizing plan](2026-11-03-column-width-and-window-height.md).

| Action | Status | Milestone |
|---|---|---|
| MaximizeColumn | [x] | 2026-11-03 — toggles the focused column's full width and restores the stored width (`TestToggleMaximizeColumnFillsTheWidthAndRestoresIt`) |
| MaximizeWindowToEdges | [x] | 2026-11-03 — toggles the column to the full width and the window to the column height, hiding the other windows of the column (`TestMaximizeWindowToEdgesFillsTheColumnAndHidesTheRest`) |
| CenterColumn | [x] | 2026-11-03 — scrolls the focused column into the middle of the working area (`TestCenterColumnCentersTheFocusedColumn`) |
| CenterVisibleColumns | [x] | 2026-11-03 — centres the columns that are fully visible, as Niri does |
| ExpandColumnToAvailableWidth | [x] | 2026-11-03 — grows the focused column into the free space; toggles full width when it is the only visible column (`TestExpandColumnToAvailableWidthUsesTheFreeSpace`) |
| SetColumnWidth | [x] | 2026-11-03 — `SetFixed`, `SetProportion`, `AdjustFixed`, `AdjustProportion`; a fixed size gives the focused window that width (`TestSetColumnWidthUsesTheWorkingWidth`) |
| SwitchPresetColumnWidth / SwitchPresetColumnWidthBack | [x] | 2026-11-03 — cycles `1/3`, `1/2`, `2/3` of the working width (`TestSwitchPresetColumnWidthCyclesThePresets`) |
| SetWindowHeight | [x] | 2026-11-03 — the same four shapes against the working height (`TestSetWindowHeightSplitsTheColumn`) |
| ResetWindowHeight | [x] | 2026-11-03 — the window goes back to its automatic height |
| SwitchPresetWindowHeight / SwitchPresetWindowHeightBack | [x] | 2026-11-03 — cycles the height presets (`TestSwitchPresetWindowHeightCyclesThePresets`) |
| SwitchPresetWindowWidth / SwitchPresetWindowWidthBack | [x] | M15 part 4 — a tiled window's presets size its column; a floating window cycles its own width; with `SetWindowWidth` and `CenterWindow` they take a window ID without moving focus (`TestWindowWidthAndCenterActionsTargetWithoutChangingFocus`, `TestFloatingSizingUsesItsOwnGeometryAndPresets`, `TestWindowSizingTargetsTheWorkspaceAndRetainsFloatingGeometry`) |

### Window / column / workspace / monitor / floating / overview / cast / debug

Track the rest against niri-ipc 26.4.0 `Action` as they are implemented in M4–M15. First landing of each group:

- Window focus/close: M4
- Columns + workspaces + core binds: M5
- Consume/expel, tabs, floating, fullscreen, named workspaces, monitor moves: M6
- Overview: M7
- Cast: M12 — `SetDynamicCastWindow`, `SetDynamicCastMonitor`, `ClearDynamicCastTarget` and `StopCast`; three dynamic KDL actions, with StopCast IPC-only as Niri
- Debug tint / opaque / damage: M15 part 4 — drawn on the output's own frame and read back from it (`TestDebugVisualisationsReachTheDisplay`); KDL binds and IPC

M5 applies `Spawn`, `SpawnSh`, `CloseWindow`, `FocusColumnLeft/Right/First/Last`,
`MoveColumnLeft/Right/ToFirst/ToLast`, and `FocusWorkspace` by stable ID or current-output index.
M6 adds the window, column, floating, fullscreen, urgency, named-workspace, and monitor actions above.

### M7 overview

| Action | Status | Milestone |
|---|---|---|
| ToggleOverview | [x] | M7 — toggles overview state |
| OpenOverview / CloseOverview | [x] | M7 — idempotent state actions |

### Navigation and workspace (M15 part 1)

Every action here is a KDL bind and an IPC action (`TestNavigationActionArguments`,
`TestIndexActionsDecodeNiriShapes`, `TestNavigationActionsAreHandled`), driven through real binds in
`TestNavigationBindsDriveTheCompositor`; `validate` applies all of them on Niri's default config and
the owner's (`TestDefaultConfigNavigationBindsApply`). VM gate:
[the M15 part 1 plan](2026-10-31-m15-navigation-binds.md).

| Action | Status | Milestone |
|---|---|---|
| FocusWorkspaceDown/Up | [x] | M15 — Niri's `switch_workspace_down/up`, clamped at the ends (`TestFocusWorkspaceUpDownAndPreviousFollowNiri`) |
| FocusWorkspacePrevious | [x] | M15 — each output keeps its own previous workspace, as Niri's `Monitor` does (`TestFocusWorkspaceUpDownAndPreviousFollowNiri`) |
| MoveWorkspaceDown/Up | [x] | M15 — keeps the previous workspace and the trailing empty one (`TestMoveWorkspaceDownKeepsPreviousAndTrailingEmpty`) |
| MoveWorkspaceToIndex | [x] | M15 — one-based index, clamped, with an optional workspace reference (`TestMoveWorkspaceToIndexClampsAndResolvesReference`) |
| FocusColumn / MoveColumnToIndex | [x] | M15 — one-based, `saturating_sub(1)` and clamped (`TestStripIndexActionsClampLikeNiri`) |
| FocusColumnRightOrFirst / FocusColumnLeftOrLast | [x] | M15 — wrap around the strip (`TestStripWrapAndOrFallbacks`) |
| FocusWindowTop/Bottom / FocusWindowDownOrTop / FocusWindowUpOrBottom | [x] | M15 (`TestStripWrapAndOrFallbacks`) |
| FocusWindowDownOrColumnLeft/Right / FocusWindowUpOrColumnLeft/Right | [x] | M15 (`TestStripWrapAndOrFallbacks`) |
| SwapWindowLeft/Right | [x] | M15 (`TestSwapWindowMatchesNiri`) |
| FocusColumnOrMonitorLeft/Right / FocusWindowOrMonitorUp/Down / MoveColumnLeftOrToMonitorLeft / MoveColumnRightOrToMonitorRight | [x] | M15 — cross to the next monitor only at the edge, otherwise the plain action (`TestOrMonitorCompositesCrossOnlyAtTheEdge`); in the screenshot UI the moves move the selection (`TestScreenshotUIMovesTheSelectionByOrActions`) |
| FocusWindowOrWorkspaceDown/Up / MoveWindowDownOrToWorkspaceDown / MoveWindowUpOrToWorkspaceUp | [x] | M15 — fall back to the workspace action at the column's end (`TestOrWorkspaceCompositesFallBackToWorkspace`) |

## Config sections

| Section | Status | Milestone |
|---|---|---|
| input | [~] | M2 keyboard xkb + repeat; M5 nested Mod defaults, core key binds, Mod+drag, and edge resize with tile dimensions retained across unmap/remap; M12 transfers those dimensions to each fresh mapped-window ID; M6 adds its keyboard action subset; M7 adds overview gestures, hot corners, tiled insert hints, and DND edge scrolling; M9 adds layout switching and session locale defaults; physical input and client gesture delivery remain unverified; the 2026-11-02 pointing-device tranche decodes touchpad/mouse/trackpoint/trackball, applies libinput settings on add/reload, restores device defaults when sections disappear, and scales touchpad/mouse axes; the physical touchpad gate passed on the archThink on 2026-11-05 (tap, natural two-finger scroll, three-finger workspace swipe, and tap turned off by a config reload without a restart); M12 applies `input.tablet` `off`, `map-to-output` and `map-to-focused-output` (`left-handed` and `calibration-matrix` warn until libinput device settings land); 2026-11-03 applies `input.touch` `off` and `map-to-output` (`calibration-matrix` warns) and routes a finger to the window under it as Niri does, with the touch capability advertised and no mouse emulation (`TestTouchReachesTheClientThatAskedForIt`, `TestTouchOffKeepsTheSeatSilent`, `TestTouchReachesNothingWhileTheSessionIsLocked`); the evidence route for the gate is built — `sysc-compositor touch-probe` binds `wl_seat.get_touch` and prints every event, and the compositor logs the seat's capabilities and every finger (`TestTouchProbeSeesTheFinger`); **the physical touchscreen gate passed on 2026-11-03** on the archThink: the seat advertised `pointer|keyboard|touch`, the ELAN panel was seen as a touch device, and a finger on the panel reached the probe's own window as a whole stroke (down, motion, up); 2026-11-06: a tap focuses the tile under it even when its client never bound `wl_touch`, and a finger already down is lifted on lock or modal open (`TestTouchFocusesWindowThatDidNotRequestTouch`, `TestSessionLockEndsAnActiveTouch`, `TestModalOpeningEndsAnActiveTouch`); the tile-focus gate passed on the archThink with build `a76110f`; M15 part 4: `workspace-auto-back-and-forth` for binds and IPC that name the focused workspace (`TestExplicitWorkspaceFocusHonorsAutoBackAndForth`). 2026-12-23: `keyboard` `numlock` and `track-layout` (`TestKeyboardsKeepTheGroupsNumLockAndLayout`, `TestTrackLayoutWindowRestoresEachWindowsLayout`) and `disable-power-key-handling` (`TestPowerKeySuspends`). `focus-follows-mouse` with `max-scroll-amount` and `warp-mouse-to-focus` with its modes (`sysc-2458`; `TestFocusFollowsMouseAcrossOutputs`, `TestWarpMouseToFocusCentersOnTheWindow`). Mod+middle pans the view or the workspaces, a double Mod+right (or client resize) toggles full width or resets the height, a right click in a window move toggles floating, and a sideways title bar drag pans (`sysc-2462`; `TestModMiddleDragPans`, `TestDoubleResizeClick`, `TestRightClickInAMoveTogglesFloating`). Open: the calibration matrices and tablet `left-handed` (`sysc-2470`) |
| output | [~] | M15 part 3 — parsed output keys apply on connect/reload: mode/custom mode/modeline, guessed or configured scale, panel-relative transform, position, off, VRR/on-demand, startup focus, layout, backdrop and hot corners. IPC, output-management and DisplayConfig share the tested apply path. Whole workspaces migrate and return on reconnect; mixed-DPI screenshots and touch pass under vkms + headless outputs. See [execution record](2026-11-08-m15-outputs.md#6-execution-records); physical VRR and the owner's two-monitor session remain acceptance gates. Open: `layout.empty-workspace-above-first` and `layout.insert-hint` warn and are not applied per output (`sysc-2471`) |
| layout | [~] | M5 gaps, default column width, scrolling columns, client min/max size bounds, centered window offsets, and retained pointer-resized dimensions; M7 insert hints and tiled drag placement; M8 focus ring, window shadow, rounded outer subsurface corners, geometry clipping, and clipped snapshot bounds. shadows follow each corner with our SceneFX fork, and the top-left radius with the stock one; direct-session visual calibration remains unverified. 2026-11-03: the column width and the window height can be changed at run time, so the maximize, center, expand and preset actions have something to act on; a workspace may set its own gaps and column width in `workspace.layout`, merged over the layout of the output (slice 4a of the config surface plan). 2026-11-04 (slice 4b): `preset-column-widths`, `preset-window-heights`, `default-column-display`, `center-focused-column` and `struts` are parsed config-wide and per workspace and applied; the struts cut the layout strip's bounds inside the usable area, negative edges widen it. 2026-11-06 (slice 5b): `focus-ring`, `border` and `shadow` parse as Niri's partial rules in `layout` and `workspace.layout` and merge field by field; the border is drawn around every window in its urgent, active or inactive colour and the tiled window is configured two border widths smaller; the focus ring takes `urgent-color`; the shadow takes `inactive-color` and `draw-behind-window` and is cut out from under the tile (`TestNiriDecorationPartsMergeAcrossLayoutWorkspaceAndRules`, `TestBorderDrawsAroundTheWindowAndShrinksIt`). `tab-indicator` draws one tab per window of a tabbed column, keeps room with `place-within-column` and activates a window on a click (`TestTabIndicatorRectsFollowNiri`, `TestTabbedColumnKeepsRoomForItsTabIndicator`, `TestTabIndicatorDrawsTabbedColumnsAndActivatesTabs`); Insert-hint gradients now validate angle, reference space and interpolation and restore solid color on removal (`TestGradientCoordinatesAndPremultipliedInterpolation`, `TestInsertHintGradientRendersAndRestoresSolidColor`). 2026-11-07: the shadow follows Niri's geometry: the tile grown by `spread`, blurred with sigma `softness / 2` (`TestShadowStyleMatchesNiriBoxShadow`); the slice 5b compositor tests pass in lane 2 in the laptop VM; 2026-11-07 (slice 6): `always-center-single-column` centers a lone column config-wide and per workspace (`TestAlwaysCenterSingleColumnCentersALoneColumn`, `TestWorkspaceAlwaysCenterSingleColumnFollowsTheConfig`); `empty-workspace-above-first` keeps an empty workspace above the first one and collapses two empty ones, as Niri's Monitor, and is refused inside `workspace.layout`, as in Niri (`TestEmptyWorkspaceAboveFirstKeepsAnEmptyWorkspaceOnTop`, `TestLayoutFlagsReachTheModel`). 2026-11-08 (slice 7): `background-color` fills each output below its background layer in the active workspace's colour, config-wide and per workspace, and accepts `"transparent"`; the default stays black, a difference from Niri's 25% grey that the owner chose (`TestBackgroundColorIsParsed`, `TestBackgroundColorFillsTheOutputBelowTheBackgroundLayer`). Ring, border and tab-indicator gradients draw as images (`sysc-2468`; `TestBorderDrawsAroundTheWindowAndShrinksIt`), and colors take every CSS form (`sysc-2466`). 2026-12-26: closing a just-opened window returns to the one before, a column removed on the left leaves the focused one in place, and unmaximizing restores the view (`sysc-2483`, `sysc-2484`, `sysc-2485`; `TestClosingANewWindowReturnsToTheOneBefore`, `TestRemovingAColumnToTheLeftKeepsTheFocusedOneInPlace`, `TestUnmaximizingRestoresTheView`). Open: fractional `gaps` and `struts` (`sysc-2467`) and an empty `default-column-width` (`sysc-2477`). Proportional widths follow the output size, a rule's proportional width leaves room for the gaps, and an expelled window keeps its column's width (`sysc-2487`; `TestColumnWidthFollowsTheWorkingArea`, `TestRuleColumnWidthLeavesRoomForTheGaps`, `TestExpelledWindowKeepsItsColumnsWidth`) |
| binds | [~] | M5 core key subset plus M6 window, workspace, urgency, and monitor actions; M7 overview actions; M15 part 1: the navigation and workspace actions, `WheelScroll*`, `TouchpadScroll*` (finger and continuous sources) and `Mouse*` triggers and `cooldown-ms` on the compositor's clock (`TestWheelBindsInterceptOnlyBoundModifiers`, `TestWheelCooldownIgnoresEventTimestamps`, `TestTouchpadScrollBindsUseFingerTicks`, `TestMouseBindSuppressesItsRelease`, `TestScrollTrackerMatchesNiri`). 2026-11-03: the column and window sizing actions apply, so the shipped default config leaves no accepted-but-unapplied action (`TestShippedDefaultConfigIsValid`); M15 part 4: every Niri bind action applies, including `switch-layout` and the debug toggles; the other names still refused are IPC-only in Niri (`TestLayoutAndDebugBindsParse`, `TestRemainingWindowActionsParse`) |
| switch-events | [x] | M9 — lid and tablet switch spawn actions; login1 also updates lid state. 2026-11-13 (`sysc-2286`): either source drives Niri's laptop-panel policy: a closed lid turns `eDP-`/`LVDS`/`DSI-` panels off only while another connector is connected, derived on every apply without touching config; config-off, IPC/output-management preparation and apply, hotplug, unplug restore and PowerOffMonitors hold (`TestLaptopPanelPolicyMatchesNiri`, `TestLidPolicyTurnsLaptopPanelOffOnlyWhileExternalOutputExists`, headless VM); output config changed while the session is inactive waits for resume, as Niri (`TestOutputConfigWaitsForTheSessionToResume`); physical lid acceptance awaits the owner |
| window-rule | [~] | M6 app-id/title match and exclude, ordered placement/fullscreen overrides, and default size fields; M8 ordered `geometry-corner-radius` and `clip-to-geometry`; M12 `block-out-from` `"screencast"`/`"screen-capture"` for casts, screenshots and capture protocols (capture privacy tests; VM gate with portal casts, screenshots and OBS); 2026-11-03: `open-maximized`, `open-maximized-to-edges`, `open-focused`, `min-width`/`max-width`/`min-height`/`max-height`, `default-column-display` and `default-floating-position` are parsed and applied (slice 1 of the config surface plan); the match properties `is-focused`, `is-urgent`, `is-active-in-column`, `is-floating` and `at-startup` are evaluated against the state of the window they apply to (slice 2); `is-active` and `is-window-cast-target` are evaluated too, so every match property Niri has works (slice 3); 2026-11-04: `scroll-factor` is parsed and scales the scroll that reaches the focused window; 2026-11-05: `opacity` parses and resolves by last match, clamps at render time, composes with opening opacity, applies to xdg popup buffers, and is ignored for fullscreen windows (`TestNiriWindowRuleOpacityIsParsedAndResolved`, `TestWindowRuleOpacityComposesWithOpeningAndResizeSnapshots`, `TestWindowRuleOpacityTracksUrgencyAndFullscreen`, `TestWindowRuleOpacityChangesRenderedPixels`, `TestPopupDrawsBesideItsParent`). The rendered-pixel test checks the 50% blend, transparent urgency, fullscreen entry and exit, and rule-removal restoration. The config test passes locally; CI run 42006897511 on 0d4416b passed both `check` and `compositor` under vkms. Fullscreen opacity changes immediately instead of interpolating as Niri does; 2026-11-06: `focus-ring`, `border`, `shadow`, `draw-border-with-background`, the `tab-indicator` colours and `background-effect` `blur` apply per window, merged over the workspace's layout in rule order (slice 5b); 2026-11-07: a mapped window's rules are resolved again when its title or app-id changes, as in Niri (`TestWindowRuleBlurForcesTheBackgroundEffect`); 2026-11-07 (slice 6): `tiled-state` decides the tiled state, else the negotiated decoration mode or prefer-no-csd, as Niri's `update_tiled_state` (`TestWindowRuleTiledStateOverridesTheDecorationDefault`); `popups` draws the window's xdg popups at the window's opacity times its own and gives a forced popup blur its corner radius (`TestPopupsRuleDrawsPopupsWithTheirOwnOpacityAndBlur`); `baba-is-float` bobs the window, input included (`TestBabaIsFloatBobsTheWindow`); `is-window-cast-target` is true while a PipeWire cast shows the window (`TestWindowRuleIsWindowCastTargetFollowsTheCasts`). 2026-11-09 (M15): `variable-refresh-rate` applies to on-demand output VRR while a matching window has a visible surface on that output (`TestOutputOnDemandVRRFollowsVisibleSurfaces`, `sysc-2265`). Open: `background-effect` `noise` and `saturation`, in `popups` too (`sysc-2469`) |
| layer-rule | [~] | M6 parses namespace matching and `place-within-backdrop`; M15 part 4 draws `place-within-backdrop` background surfaces over the overview backdrop and background/bottom surfaces into each workspace (`TestOverviewProjectsBackgroundLayersAndBackdropRules`); 2026-11-06 (slice 5c): `opacity`, `geometry-corner-radius`, `shadow` (the layout's shadow turned off, merged with the rule's) and `block-out-from` apply to the layer surface, and `background-effect` `blur` forces the blur on or off (`TestNiriLayerRuleAppearanceIsParsedAndResolved`, `TestLayerRuleAppearanceAndBlockOut`); `xray`, and with our SceneFX fork `noise` and `saturation`, apply per window (`TestWindowRuleSaturationChangesItsBlurOnly`); `popups`, `baba-is-float` and the `at-startup`/`layer` matches remain (slice 6); 2026-11-07 (slice 6): the `at-startup` and `layer` matches (`TestLayerRuleMatchesTheLayerAndTheStartup`), `popups` (opacity over the layer's, which now reaches popups that map later) and `baba-is-float` apply; 2026-11-25: outside the overview too, `place-within-backdrop` surfaces draw in the backdrop under the workspace `background-color` and take no pointer input, as Niri's `render_inner`, so an opaque colour hides them (`TestPlaceWithinBackdropDrawsUnderTheWorkspaceColour`). `xray` applies; `background-effect` `noise` and `saturation` still warn, in `popups` too (`sysc-2469`) |
| blur | [x] | M10 — off, passes, offset, noise and saturation with Niri's defaults, applied to SceneFX blur at start and on reload (`TestBlurDefaultsMatchNiriAndUnnamedFieldsStay`) |
| animations | [~] | M8 applies the seven laptop spring kinds and animates overview, workspace, window, movement, and resize transitions; M11 adds `exit-confirmation-open-close` (Niri's default spring 0.6/500/0.01). M15 part 4: Niri's easing curves (cubic-bezier included), `slowdown`, and custom open/close/resize shaders compiled with Niri's prelude in a SceneFX GLES pass; a shader that does not compile keeps the last good program (`TestEasingCurvesAndBezierInvertTime`, `TestAnimationEasingHonorsSlowdownAndRetargets`, `TestCustomAnimationShadersRenderPixelsAndRetainValidProgram`) |
| gestures | [~] | M7 swipe, hot-corner, and DND edge-scroll logic passes synthetic nested tests; M15 part 4: the three-finger vertical swipe follows the fingers, 300 px a workspace with Niri's rubber band, and settles on the projected workspace with the workspace-switch spring (`TestWorkspaceGestureFollowsAndSettlesAsNiri`, `TestWorkspaceGestureFlingsAndClampsAtTheEnds`, `TestWorkspaceSwipeFollowsTheFingers`); 2026-11-13: keyboard switches and swipes share the 10% gap and moving lower layers, with transformed-buffer clipping, projected-layer input and stacked-output isolation; DND workspace scrolling has dwell, 1500 pixels/workspace, clamped reversal and native pointer/touch grabs (`TestNativeDragRequestsValidateSerialAndPreserveTouchThroughOverview`); a touch drag survives its origin surface and a source-less one ends safely on lift under wlroots 0.20.2 (`TestNativeTouchDragEndsAfterItsSurfaceIsGone`); physical touchpad input, bound-client forwarding of unsupported gestures, and live client DND remain unverified. Open: Mod+middle pan, double-click resize gestures and the right-click float toggle during a move (`sysc-2462`). 2026-12-26: pinch and hold go to the client under the pointer (`sysc-2486`, `TestPinchAndHoldReachTheClient`) |
| overview | [~] | M7 IPC, backdrop, window projection, and pointer selection; spring animation is M8; M15 part 1 adds Niri's overview wheel: the wheel switches the workspace under the pointer, and Shift+wheel or a horizontal wheel moves the column focus (`TestOverviewWheelSwitchesWorkspaceUnderPointer`). Top and overlay layer surfaces and their popups keep the pointer, scrolls and clicks in the overview (`TestOverviewWheelOverTopLayerReachesTheLayer`, `TestOverviewLayerPopupTakesThePointer`; VM: a waybar menu). A touchpad or continuous scroll is Niri's overview swipe: horizontal moves the hovered row's view, vertical moves the rows with the fingers and switches at the scroll stop (`TestOverviewTouchpadScrollSwipes`). M15 part 4: background and bottom layers are drawn into every workspace and `place-within-backdrop` surfaces over the backdrop (`TestOverviewProjectsBackgroundLayersAndBackdropRules`). Workspace shadows use Niri defaults and output-height/1080 × zoom normalization, with on/off and extreme negative-spread pixel checks (`TestOverviewWorkspaceShadowRendersAndTurnsOff`, `TestOverviewShadowExtremeNegativeSpreadIsEmpty`). 2026-12-23: a left drag moves a window to the workspace under the pointer, or to a new one between two, with the overview left open; a click selects when it is let go; a right drag pans the workspace and snaps to a column (`TestOverviewLeftDragMovesTheWindow`, `TestOverviewRightDragPansTheWorkspace`, `TestOverviewDragBetweenWorkspacesMakesOne`) |
| clipboard | [x] | `disable-primary` hides the primary selection from clients that connect after it is set, as in Niri (`TestDisablePrimaryHidesTheSelectionFromNewClients`) |
| hotkey-overlay | [x] | M11 — shown at startup unless `skip-at-startup`; `hide-not-bound` |
| environment | [x] | M2 (applied to spawns) |
| cursor | [~] | M5 theme/size and child environment; M10 cursor-shape-v1 from the pointer's client; per-output scale M15. `hide-when-typing` and `hide-after-inactive-ms` hide the drawn pointer until it is used again (`sysc-2459`) |
| screenshot-path | [x] | M11 — Niri default, null, strftime and ~ (`TestScreenshotPathDefaultsToNiriAndTakesNull`, `TestScreenshotPathExpandsStrftimeAndHome`) |
| prefer-no-csd | [x] | M8 exposes xdg-decoration and KDE server-decoration with server-side defaults; both accept client-side requests, and undecorated clients receive tiled-edge state; 2026-11-07: one function sets the tiled state, Niri's `update_tiled_state`, and a `tiled-state` rule overrides it |
| spawn-at-startup / spawn-sh-at-startup | [x] | M2 |
| workspace | [~] | M6 named workspace declarations and output placement; 2026-11-03 to 2026-11-07: `workspace.layout` applies every layout key the layout section does except `empty-workspace-above-first` and `insert-hint`, which Niri refuses there; see the layout row |
| xwayland-satellite | [~] | M13 — on-demand socket handoff, config/reload and DISPLAY; `TestX11SatelliteMapsAndSharesNativeFocus` proves X11/native focus and close in the VM; complete application gates remain in the M13 plan |
| recent-windows | [~] | M11 — every option, the binds block and `recent-windows-close`; the switcher with previews, titles, the scope panel, highlight, Niri's keys, modifier release, pointer selection and the close fade (`TestWindowSwitcherSelectsConfirmsAndCancels`). the view springs to the selection; previews slide with window-movement when a window goes or the scope or filter changes (`TestWindowSwitcherPreviewsMoveAsNiri`) and are clipped to the window geometry and corner radius (`TestWindowSwitcherClipsPreviewsToGeometry`). M15 part 1 adds Niri's opened binds for the or-first, or-monitor and window-or-column focus actions on every trigger, scroll and mouse included (`TestSwitcherDynamicBindsFollowNiri`). New previews fade in with window-open (M15) |
| config-notification | [x] | M15 part 4 — Niri's panel after a failed load or reload, animated in and out and cleared by a good reload; `disable-failed` keeps it hidden (`TestConfigErrorNotificationHonorsDisableAndClears`, `TestConfigNotificationScalesItsPanel`) |
| debug | [~] | M15 part 4 — every key parses with Niri's types across includes; the backend/policy settings act: preview-render, overlay and pointer planes, direct scanout, frame completion, scanout format, connector reset, DRM device selection, zero presentation time, resize throttling, transactions, monitor names, focus and activation policy, VRR pointer updates, the laptop-panel lid override (`TestDebugConfigurationMergesAcrossIncludes`, `TestDebugDeviceSelectionUsesFileIdentity`, `TestDebugActivationPolicyKeepsUrgencyAndSeatBoundaries`, `TestResizeTransactionsWaitForAllClientsAndThrottleSizes`); `dbus-interfaces-in-non-session-instances` starts the normal services on a private bus while keeping ServiceChannel session-only (`TestDebugPortalDoesNotExposeServiceChannel`, `TestNestedServerDoesNotAcquirePortalNames`); `force-pipewire-invalid-modifier` leaves only the implicit modifier in the DMA-BUF cast formats (`TestDMABufCastNegotiation`); no debug key warns; hardware-only paths await the physical gate |
| include | [x] | M3 positional merge |

Acceptance file: `/home/nomadx/.config/niri/config.kdl` + `sysc-shell.kdl`. Parser must accept it at M3; unimplemented actions error at `niri validate` once the parser knows the name.

## CLI

| Command | Status | Milestone |
|---|---|---|
| `niri` / `sysc-compositor` no args / `--session` | [x] | M0 binary; M9 publishes session sockets with `--session`; the session script runs the notify service bound to `graphical-session.target` and clears activation state on shutdown |
| `completions`, trailing `-- command` | [x] | `sysc-2475` (#164): bash, fish and zsh; Niri also has Elvish, PowerShell and Nushell |
| Packaging | [~] | Tranche 3 — `make install` with `PREFIX` and `DESTDIR`; the release workflow builds the vendor tarball and a Debian forky `.deb` it smoke-checks; recipes for Arch (AUR, tracked in Nomadcxx/sysc `aur/`), Fedora 44, openSUSE Tumbleweed (with SceneFX 0.5), Void, Gentoo and Nix build and pass `packaging/smoke.sh` in each distribution's container ([execution record](2026-11-02-packaging.md#execution-record)); publishing to the AUR, COPR, OBS and GURU follows the v0.1.0 tag |
| `-c` / `--config` | [x] | M2; then `$SYSC_COMPOSITOR_CONFIG`, the user config and `/etc/sysc-compositor/config.kdl` |
| `niri msg` / `sysc-compositor msg` | [~] | M2/M4 actions; M9 adds all 16 request forms, output actions, `SwitchLayout`, and `LoadConfigFile`; M15 part 4: `msg action` parses all 141 pinned actions and round-trips their fields (`TestEveryActionCLIProducesNiriWire`, `TestActionCLIRejectsMalformedArguments`). Without `--json` it prints the text Niri prints (`sysc-2475`); `event-stream` prints JSON for lists and windows, where Niri prints Rust values |
| `niri validate` | [x] | M3 command and parser accept the laptop config; unapplied sections warn. 2026-12-23 (`sysc-2453`): a node or property Niri does not know fails anywhere in the config, and every key accepted but not applied is named (`TestNiriKeysLoadAndUnappliedOnesWarn`, `TestUnknownNodesAndPropertiesFailEverywhere`) |
| `niri msg action spawn` | [x] | M2 (sysc-launch L0) |
| `niri msg action quit --skip-confirmation` | [x] | M2 (sysc-greet) |
| `niri msg action focus-window --id`, `close-window [--id]`, `focus-workspace <index|name>` | [x] | M4/M5; stable IDs, dynamic current-output indices, and mapped windows |

## Wayland globals

Design §7's globals beyond the M1 core, with the milestone each is assigned (owner decision Q9). A
global is ticked only with its handler and a test (Q7). `TestNiriGlobalsAdvertised` checks the whole list Niri offers. Versions follow the wlroots 0.20 managers.

| Global | Status | Milestone | Proof |
|---|---|---|---|
| ext_session_lock_manager_v1 | [x] | M10 | `TestSessionLockCoversEveryOutputAndRoutesInputOnlyToLockSurfaces`, `TestLockerCrashKeepsSessionSealed` |
| ext_idle_notifier_v1 | [x] | M10 | `TestIdleNotifiesOnlyUserActivityAndHonoursInhibitors` |
| zwp_idle_inhibit_manager_v1 | [x] | M10 | same test (visible-surface inhibitor) |
| wp_cursor_shape_manager_v1 | [x] | M10 | the pointer-shape test in `cursor_shape_test.go`; version 2, as in Niri (`sysc-2474`) |
| ext_background_effect_manager_v1 | [x] | M10 | `TestBackgroundEffectDrawsFrostUnderTheRegion` (SceneFX blur, Niri's `blur {}`) |
| zwp_keyboard_shortcuts_inhibit_manager_v1 | [x] | M10 | `TestShortcutsInhibitPassesBindsToTheFocusedClient` |
| zwp_relative_pointer_manager_v1 | [x] | M10 | `TestLockedPointerStaysAndReportsRelativeMotion` |
| zwp_pointer_constraints_v1 | [~] | M10 | lock tested; confine implemented, untested |
| zwp_text_input_manager_v3 | [x] | M10 | `TestTextInputRelaysToTheInputMethod` |
| zwp_input_method_manager_v2 | [x] | M10/M12 | relay/popups and protocol grab regressions; baremetal `TestNativeIBusComposesInGTK` proves packaged IBus/GTK preedit, composed text and one returned Backspace press/release |
| zwlr_output_power_manager_v1 | [x] | M10/M15 | `TestOutputPowerProtocolKeepsTheOutputLayout`: wire power-off/on preserves layout and workspaces |
| ext_data_control_manager_v1, zwlr_data_control_manager_v1 | [x] | M11 | `TestDataControlServesTheSelectionWithoutFocus` (wl-copy → wl-paste, no focus); sysc-clipboard records selections through it (M11 laptop gate) |
| zwlr_screencopy_manager_v1 | [x] | M11/M12 | filtered SHM capture; `TestLegacyScreencopyPrivacyRegionAndDamage` and `TestLegacyScreencopyFractionalRegionPreservesPhysicalEdges` drive the legacy wire protocol, including privacy, damage, clipping, malformed buffers and fractional edge pixels |
| ext_image_copy_capture_manager_v1 (output source) | [x] | M11/M12 | grim and protocol clients; privacy reload, lock/subsurface commits, screenshot UI, hotkeys/exit/overview and delayed switcher damage; retained snapshots stay private without changing display pixels |
| wp_presentation | [~] | M11 | advertised; the SceneFX scene sends feedback; no feedback test yet |
| wp_single_pixel_buffer_manager_v1 | [~] | M11 | advertised; scene-handled; no client test yet |
| wp_alpha_modifier_v1 | [~] | M11 | advertised; scene-handled; no client test yet |
| ext_foreign_toplevel_list_v1 | [x] | M12 | `TestForeignToplevelIdentifierMatchesIPCFromFirstAnnouncement`: decimal IPC identity, early/late binding, metadata, stop, destruction and remap |
| zwlr_foreign_toplevel_manager_v1 | [~] | M12 | `TestForeignToplevelRequestsUseWindowPolicy`: metadata, focus/fullscreen/output state, activate/close/fullscreen, lock gating and inert handles; M15 part 4: maximize/unmaximize share the native request's restore policy (`TestNativeAndForeignMaximizeShareRestorePolicy`) |
| foreign-toplevel image-capture source | [x] | M12 | `TestWindowCaptureTracksDamageResizeAndUnmap` and `TestCapturePointerMetadataAndImageLifetime`: decimal-ID join, initial/damaged frames, unchanged hold, child damage, resize, unmap/stale handles, pointer metadata and image lifetime |
| zwp_virtual_keyboard_manager_v1, zwlr_virtual_pointer_manager_v1 | [x] | M12 | `TestVirtualInputPreservesSeatAndLockBoundaries`, held-key/focus/device-retirement regressions and `TestKeyboardFocusPreservesActiveSourceMetadata`; 15 named protocol tests passed on the laptop bench |
| zwlr_gamma_control_manager_v1 | [x] | M12 | SceneFX's gamma integration; `TestGammaControlAppliesAndRestoresOutputRamp`, `TestGammaControlRejectsInvalidRampsAndReleasesOwnership` and `TestGammaCapturePreservesPendingRamp` on CI's vkms DRM outputs (apply/restore, exclusivity, power cycle, malformed ramps, captures); `TestGammaControlRejectsUnsupportedOutput` for LUT-less outputs. A physical panel has not qualified it yet |
| wp_tearing_control_manager_v1 | [x] | M12 | hints recorded, presentation always vsynced as in Niri (owner decision 2026-10-29); `TestTearingHintKeepsVsyncPresentation`: a focused fullscreen window's async hint is recorded, every frame it paints commits vsynced, and destroying the control drops the hint. Game pacing parity is `sysc-2056`. 2026-12-30: an output with `allow-tearing` tears for a fullscreen window that asks for it or that an `allow-tearing` window rule picks, as Mango and Hyprland do after an opt-in; while the driver refuses, frames stay vsynced and the log says so (`TestTearing`) |
| wp_fifo_manager_v1, wp_commit_timing_manager_v1 | [x] | beyond Niri 26.04 | 2026-12-30: not in wlroots 0.20, so `internal/wlr/pacing.go` holds commits back itself. A frame also waits for one that is still queued, which wlroots' proposed version would replace unseen. `TestFifoDrawsEveryFrame`, `TestFifoMovesOnWhileHidden`, `TestFifoInTheOverview`, `TestCommitTiming`, `TestPacingErrors`; not yet tried with a real game |
| wp_linux_drm_syncobj_manager_v1 | [x] | M12 | offered only when the renderer and backend take DRM syncobj timelines (Mango's gate; Niri 26.04 has no explicit sync); `TestExplicitSyncAdvertisedOnlyWithTimelineSupport`, and `TestExplicitSyncVulkanClientPresentsAndReleases` (vkcube on Intel ANV, headless backend, laptop bench: 100 synced presents plus a window screenshot through its acquire wait). It also passed on NVIDIA (RTX 4060, driver 615.78.08, headless backend, 2026-10-31). DRM presentation on NVIDIA is not yet observed |
| zwp_tablet_manager_v2 | [x] | M12 | tools as Niri (output mapping with aspect ratio, tip focus), pads and pointer emulation for clients without tablet-v2 as Mango/Hyprland (owner decision 2026-10-29); `TestTabletToolFocusButtonsAndRemoval`, `TestTabletEmulatesPointerForPlainClients`, `TestTabletRespectsLockAndInjectedSeats`, `TestTabletPointFollowsNiriMapping` drive wlroots' tablet objects through fake devices; pads follow the last active tablet (no libinput device groups); no physical tablet qualified |
| zwlr_output_manager_v1 | [x] | M15 | `TestOutputManagementPublishesTestsAndApplies`: head publication, test-only, apply, disable/enable and explicit adaptive-sync off |
| zwp_primary_selection_device_manager_v1 | [x] | M15 | `TestPrimarySelectionCrossesClients` (wl-copy → wl-paste, no data control) |
| wp_security_context_manager_v1 | [x] | M15 | sandboxed clients lose the globals Niri restricts, plus the image-capture and output-power globals Niri does not offer (`TestSecurityContextHidesPrivilegedGlobals`) |
| ext_workspace_manager_v1 | [x] | M15 | `TestExtWorkspaceFollowsTheModel`: groups are outputs, only named workspaces have an id, activate and assign apply on commit; hidden from sandboxed clients |
| zxdg_exporter_v2, zxdg_importer_v2 | [x] | M15 | `TestXDGForeignSetsTheParent` |
| wp_drm_lease_device_v1 | [x] | — | VR headsets (outputs the kernel marks non-desktop) are offered for lease and never get a workspace (`TestHeadsetIsLeasedNotUsed` on vkms, `TestNonDesktopOutputIsNoMonitor`); not tried with a real headset |
| wl_drm, mutter_x11_interop | [x] | — | `TestLegacyGlobalsAreOffered`; as in Niri, `mutter_x11_interop` accepts requests and does nothing. NVIDIA apps pick the same buffers with and without `wl_drm` |

## Window opening

| Behaviour | Status | Notes |
|---|---|---|
| Windows with a parent or a fixed height open floating | [x] | Niri's `compute_open_floating`; a dialog opens on its parent's workspace, centred over it, and takes the focus only when the parent has it (`TestOpensFloatingFollowsNiri`, `TestDialogOpensOverItsParentWithoutSwitchingWorkspace`, `TestDialogOpensFloatingOverItsParent`, `TestFixedHeightWindowOpensFloating`) |
| Initial configure carries size and bounds | [x] | `TestInitialConfigureCarriesTheTileSize`, `TestFloatingOpenSizeLeavesTheClientFree`; a toplevel that unmaps is configured again when it comes back |

## D-Bus

| Name | Status | Milestone |
|---|---|---|
| org.gnome.Mutter.DisplayConfig | [x] | M12/M15 — immutable state, serials and changes; validated verify/apply through the output engine, transient temporary/persistent methods; private-bus tests and `TestDisplayConfigAndIPCShareTheOutputEngine` |
| org.gnome.Mutter.ServiceChannel | [x] | M12 — native privileged Wayland clients with unknown peer PID; descriptor ownership, caller/connection cancellation, independent callers and malformed-wire checks |
| org.gnome.Mutter.ScreenCast | [~] | M12 — Version 4 sessions/streams, monitor/window frames, pointer modes, dynamic target, privacy/lock/resize/loss and caller-owned cleanup; private-bus and baremetal PipeWire checks pass. VM gate through xdg-desktop-portal-gnome 51: monitor, window and dynamic casts, cursor modes 1/2/4, `block-out-from`, Firefox 159, Chromium 156 and OBS 33 ([record](2026-10-24-m12-capture-portals.md#execution-record-vm-gate-2026-10-2930)). 2026-12-23: casts offer DMA-BUF in every modifier the renderer draws into (BGRx, and BGRA for windows), settle the layout by a test allocation, draw on the GPU and queue the frame when its fence signals; consumers with no modifier in common get MemFd (`TestDMABufCastsMatchMemFd`, `TestDMABufCastNegotiation`, `sysc-2472`). Open: OBS, Firefox and Chromium over DMA-BUF on real GPUs |
| org.gnome.Shell.Screenshot | [x] | M12 — correlated screenshot and PickColor replies, capture privacy, cancellation and write failures; unique private temporary PNGs preserve the clipboard; one-output screenshot limit matches Niri |
| org.gnome.Shell.Introspect | [x] | M12 — mapped IPC IDs, title and desktop app ID, immutable snapshots and WindowsChanged |
| org.freedesktop.ScreenSaver | [x] | M10 — Inhibit/UnInhibit at both of Niri's paths, cookies per caller, dropped when the caller leaves; started in `--session`, feeds idle inhibition (`TestScreenSaverInhibitsPerSenderAndDropsDepartedCallers`) |
| org.gnome.Shell (GlobalShortcuts portal) | [x] | Follows Niri PR #4744, ahead of 26.04: `GrabAccelerators`, `UngrabAccelerators` and the activated/deactivated signals (`TestGlobalShortcutsServeThePortal`, `TestGlobalShortcutFiresWhileAnotherWindowHasFocus`, `TestOwnBindWinsOverGlobalShortcut`, `TestGlobalShortcutStaysQuietWhileLocked`). Stricter than Niri: only the portal may grab, and locking releases a held key. Checked with xdg-desktop-portal-gnome 51.0 on a private bus. Needs a `GlobalShortcutsProvider` (gnome-control-center or a desktop shell) for the confirmation |
| org.freedesktop.a11y.KeyboardMonitor | [x] | M14 — Niri's grab, watch and key-grab rules (`TestKeyboardMonitorGrabsLikeNiri`), served as `org.freedesktop.a11y.Manager` in `--session` only (`TestKeyboardMonitorServesCallersOnPrivateBus`, `TestSessionServesKeyboardMonitor`, `TestNestedServerDoesNotAcquirePortalNames`); grabbed keys skip binds and clients and a grabbed modifier's single tap leaves XKB state alone (`TestKeyboardMonitorBlocksGrabbedKeysBeforeBinds`, `TestKeyboardMonitorFirstModifierPressKeepsXKBState`, `TestKeyboardMonitorKeepsGrabbedKeysFromClients`). VM gate: Orca 51.1's key echo and Orca+T ([record](2026-10-31-m14-accessibility.md#execution-record-2026-10-31)) |
| AT-SPI announcements (Niri's AccessKit tree) | [x] | M14 — a Go AT-SPI application while `org.a11y.Status.IsEnabled` (`TestAnnouncementsReachAnATSPIListener`, `TestRecentWindowsAndDescriptionsReachTheTree`); workspace switches, config error, hotkey overlay, and focus for the screenshot UI, exit dialog, overview and recent windows (`TestA11yFocusFollowsCompositorUI`, `TestA11yRecentWindowsNamesTheSelection`, `TestHotkeyOverlayActionIsAnnounced`, `TestWorkspaceAnnouncementFollowsTheFocusedWorkspace`, `TestFailedConfigReloadIsAnnounced`). VM gate: Orca 51.1 spoke each one |
| locale1 client | [x] | M9 — XKB defaults and property changes, overridden by explicit KDL settings |
| login1 | [x] | M9 — initial and changed lid state; sleep remains owned by wlroots. 2026-12-23: a session holds the `handle-power-key` inhibitor, and the power key and `suspend` call `Suspend` (`TestPowerKeyInhibitorAndSuspendCallLogin1`) |

## Deliberate exclusions (recorded, not missing)

Things this product will **not** match niri on, and why. A row here is a decision. A row in the tables
above is a debt.

| Exclusion | Decision | Reason | Item |
|---|---|---|---|
| General user-authored WM policy or scene runtime | Excluded from current scope; revisit through a separate design | No concrete workflow beyond Niri's KDL and the planned Go behavior is identified. Lua/Luau conflicts with the Go+cgo rule; a new KDL dialect or external layout process adds compatibility and lifecycle cost | gh#264 / sysc-1212 |

The [Tier 3 design](2026-10-15-tier3-wm-scene-equivalent-design.md#owner-update-2026-10-20-selected-capabilities-under-the-niri-contract)
records the selected agent-seat and window-capture work. Any KDL or IPC extension needs a concrete user
workflow and owner review.

## Sibling (not this repo)

| Work | Status | Plan |
|---|---|---|
| L0 sysc-launch compositor PATH | [ ] | `2026-10-02-sysc-launch.md` |
| S0 sysc-shell go.mod bump | [ ] | orchestration Task 4 |
| G0 sysc-greet installer copy | [ ] | after M2 |
| W0 sysc-walls version detect | [ ] | after M2 (drop-in may suffice) |
