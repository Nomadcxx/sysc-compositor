package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/Nomadcxx/sysc-compositor/internal/ipc"
)

// printReadable writes a state query's value the way `niri msg` does without
// --json, so scripts that read that text keep working.
func printReadable(w io.Writer, request string, value json.RawMessage) error {
	switch request {
	case "Outputs":
		outputs, err := decode[map[string]ipc.Output](value)
		if err != nil {
			return err
		}
		names := make([]string, 0, len(outputs))
		for name := range outputs {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			if err := printOutput(w, outputs[name]); err != nil {
				return err
			}
			fmt.Fprintln(w)
		}
	case "FocusedOutput":
		output, err := decode[*ipc.Output](value)
		if err != nil {
			return err
		}
		if output == nil {
			fmt.Fprintln(w, "No output is focused.")
			return nil
		}
		return printOutput(w, *output)
	case "Windows":
		windows, err := decode[[]ipc.Window](value)
		if err != nil {
			return err
		}
		slices.SortFunc(windows, func(a, b ipc.Window) int { return cmp.Compare(a.ID, b.ID) })
		for _, window := range windows {
			printWindow(w, window)
			fmt.Fprintln(w)
		}
	case "FocusedWindow", "PickWindow":
		window, err := decode[*ipc.Window](value)
		switch {
		case err != nil:
			return err
		case window != nil:
			printWindow(w, *window)
		case request == "PickWindow":
			fmt.Fprintln(w, "No window selected.")
		default:
			fmt.Fprintln(w, "No window is focused.")
		}
	case "Workspaces":
		workspaces, err := decode[[]ipc.Workspace](value)
		if err != nil {
			return err
		}
		printWorkspaces(w, workspaces)
	case "Layers":
		layers, err := decode[[]ipc.LayerSurface](value)
		if err != nil {
			return err
		}
		printLayers(w, layers)
	case "KeyboardLayouts":
		layouts, err := decode[ipc.KeyboardLayouts](value)
		if err != nil {
			return err
		}
		fmt.Fprintln(w, "Keyboard layouts:")
		for i, name := range layouts.Names {
			fmt.Fprintf(w, "%s%d %s\n", activeMark(i == int(layouts.CurrentIdx)), i, name)
		}
	case "PickColor":
		color, err := decode[*struct {
			RGB [3]float64 `json:"rgb"`
		}](value)
		if err != nil {
			return err
		}
		if color == nil {
			fmt.Fprintln(w, "No color was picked.")
			return nil
		}
		var rgb [3]uint8
		for i, v := range color.RGB {
			rgb[i] = uint8(math.Round(min(max(v, 0), 1) * 255))
		}
		fmt.Fprintf(w, "Picked color: rgb(%d, %d, %d)\n", rgb[0], rgb[1], rgb[2])
		fmt.Fprintf(w, "Hex: #%02x%02x%02x\n", rgb[0], rgb[1], rgb[2])
	case "OverviewState":
		overview, err := decode[ipc.OverviewState](value)
		if err != nil {
			return err
		}
		state := "closed"
		if overview.IsOpen {
			state = "open"
		}
		fmt.Fprintf(w, "Overview is %s.\n", state)
	case "Casts":
		casts, err := decode[[]ipc.Cast](value)
		if err != nil {
			return err
		}
		if len(casts) == 0 {
			fmt.Fprintln(w, "No screencasts.")
			return nil
		}
		slices.SortFunc(casts, func(a, b ipc.Cast) int {
			return cmp.Or(cmp.Compare(a.SessionID, b.SessionID), cmp.Compare(a.StreamID, b.StreamID))
		})
		for _, cast := range casts {
			printCast(w, cast)
			fmt.Fprintln(w)
		}
	default:
		return fmt.Errorf("no readable form for %s", request)
	}
	return nil
}

func decode[T any](raw json.RawMessage) (T, error) {
	var value T
	err := json.Unmarshal(raw, &value)
	return value, err
}

func activeMark(active bool) string {
	if active {
		return " * "
	}
	return "   "
}

// orUnset is an optional value as text, or what stands for none.
func orUnset[T any](value *T, format, unset string) string {
	if value == nil {
		return unset
	}
	return fmt.Sprintf(format, *value)
}

func printOutput(w io.Writer, output ipc.Output) error {
	fmt.Fprintf(w, "Output \"%s %s %s\" (%s)\n", output.Make, output.Model, orUnset(output.Serial, "%s", "Unknown"), output.Name)
	qualifier := func(preferred, current bool) string {
		var words []string
		if current {
			words = append(words, "current")
			if output.IsCustomMode {
				words = append(words, "custom")
			}
		}
		if preferred {
			words = append(words, "preferred")
		}
		if len(words) == 0 {
			return ""
		}
		return " (" + strings.Join(words, ", ") + ")"
	}
	if output.CurrentMode != nil {
		if int(*output.CurrentMode) >= len(output.Modes) {
			return fmt.Errorf("current mode %d of %s does not exist", *output.CurrentMode, output.Name)
		}
		mode := output.Modes[*output.CurrentMode]
		fmt.Fprintf(w, "  Current mode: %dx%d @ %.3f Hz%s\n", mode.Width, mode.Height, float64(mode.RefreshRate)/1000, qualifier(mode.IsPreferred, false))
	} else {
		fmt.Fprintln(w, "  Disabled")
	}
	vrr := "not supported"
	if output.VrrSupported {
		vrr = "supported, disabled"
		if output.VrrEnabled {
			vrr = "supported, enabled"
		}
	}
	fmt.Fprintf(w, "  Variable refresh rate: %s\n", vrr)
	if hdr := output.HDR; hdr != nil {
		state := "not supported"
		if hdr.Supported {
			state = "supported, disabled"
			if hdr.Enabled {
				state = fmt.Sprintf("supported, enabled, SDR white %g cd/m²", hdr.SDRWhite)
			}
		}
		if hdr.Note != nil {
			state += " (" + *hdr.Note + ")"
		}
		fmt.Fprintf(w, "  HDR: %s\n", state)
	}
	if size := output.PhysicalSize; size != nil {
		fmt.Fprintf(w, "  Physical size: %dx%d mm\n", size[0], size[1])
	} else {
		fmt.Fprintln(w, "  Physical size: unknown")
	}
	if logical := output.Logical; logical != nil {
		fmt.Fprintf(w, "  Logical position: %d, %d\n", logical.X, logical.Y)
		fmt.Fprintf(w, "  Logical size: %dx%d\n", logical.Width, logical.Height)
		fmt.Fprintf(w, "  Scale: %v\n", logical.Scale)
		transform, ok := map[ipc.Transform]string{
			ipc.TransformNormal: "normal", ipc.Transform90: "90° counter-clockwise",
			ipc.Transform180: "180°", ipc.Transform270: "270° counter-clockwise",
			ipc.TransformFlipped:    "flipped horizontally",
			ipc.TransformFlipped90:  "90° counter-clockwise, flipped horizontally",
			ipc.TransformFlipped180: "flipped vertically",
			ipc.TransformFlipped270: "270° counter-clockwise, flipped horizontally",
		}[logical.Transform]
		if !ok {
			transform = string(logical.Transform)
		}
		fmt.Fprintf(w, "  Transform: %s\n", transform)
	}
	fmt.Fprintln(w, "  Available modes:")
	for i, mode := range output.Modes {
		current := output.CurrentMode != nil && int(*output.CurrentMode) == i
		fmt.Fprintf(w, "    %dx%d@%.3f%s\n", mode.Width, mode.Height, float64(mode.RefreshRate)/1000, qualifier(mode.IsPreferred, current))
	}
	return nil
}

func printWindow(w io.Writer, window ipc.Window) {
	state := ""
	if window.IsFocused {
		state = " (focused)"
	}
	if window.IsUrgent {
		state += " (urgent)"
	}
	fmt.Fprintf(w, "Window ID %d:%s\n", window.ID, state)
	fmt.Fprintf(w, "  Title: %s\n", orUnset(window.Title, `"%s"`, "(unset)"))
	fmt.Fprintf(w, "  App ID: %s\n", orUnset(window.AppID, `"%s"`, "(unset)"))
	floating := "no"
	if window.IsFloating {
		floating = "yes"
	}
	fmt.Fprintf(w, "  Is floating: %s\n", floating)
	fmt.Fprintf(w, "  PID: %s\n", orUnset(window.PID, "%d", "(unknown)"))
	fmt.Fprintf(w, "  Workspace ID: %s\n", orUnset(window.WorkspaceID, "%d", "(none)"))
	layout := window.Layout
	fmt.Fprintln(w, "  Layout:")
	fmt.Fprintf(w, "    Tile size: %s x %s\n", rounded(layout.TileSize[0]), rounded(layout.TileSize[1]))
	if pos := layout.PosInScrollingLayout; pos != nil {
		fmt.Fprintf(w, "    Scrolling position: column %d, tile %d\n", pos[0], pos[1])
	}
	if pos := layout.TilePosInWorkspaceView; pos != nil {
		fmt.Fprintf(w, "    Workspace-view position: %s, %s\n", rounded(pos[0]), rounded(pos[1]))
	}
	fmt.Fprintf(w, "    Window size: %d x %d\n", layout.WindowSize[0], layout.WindowSize[1])
	fmt.Fprintf(w, "    Window offset in tile: %s x %s\n", rounded(layout.WindowOffsetInTile[0]), rounded(layout.WindowOffsetInTile[1]))
}

// rounded drops the fraction of a number that is all but whole.
func rounded(x float64) string {
	if r := math.Round(x); math.Abs(r-x) <= 0.005 {
		return fmt.Sprintf("%.0f", r)
	}
	return fmt.Sprintf("%.2f", x)
}

func printWorkspaces(w io.Writer, workspaces []ipc.Workspace) {
	if len(workspaces) == 0 {
		fmt.Fprintln(w, "No workspaces.")
		return
	}
	// Those on no output come first.
	output := func(workspace ipc.Workspace) string {
		return orUnset(workspace.Output, "Output \"%s\":", "No output:")
	}
	slices.SortFunc(workspaces, func(a, b ipc.Workspace) int {
		return cmp.Or(cmp.Compare(output(a), output(b)), cmp.Compare(a.Idx, b.Idx))
	})
	for i, workspace := range workspaces {
		if i == 0 {
			fmt.Fprintln(w, output(workspace))
		} else if output(workspace) != output(workspaces[i-1]) {
			fmt.Fprintf(w, "\n%s\n", output(workspace))
		}
		fmt.Fprintf(w, "%s%d%s\n", activeMark(workspace.IsActive), workspace.Idx, orUnset(workspace.Name, ` "%s"`, ""))
	}
}

func printLayers(w io.Writer, surfaces []ipc.LayerSurface) {
	slices.SortStableFunc(surfaces, func(a, b ipc.LayerSurface) int {
		return cmp.Or(cmp.Compare(a.Output, b.Output), cmp.Compare(a.Namespace, b.Namespace))
	})
	for i, first := range surfaces {
		if i > 0 && surfaces[i-1].Output == first.Output {
			continue
		}
		fmt.Fprintf(w, "Output \"%s\":\n", first.Output)
		for _, layer := range []ipc.Layer{ipc.LayerBackground, ipc.LayerBottom, ipc.LayerTop, ipc.LayerOverlay} {
			fmt.Fprintf(w, "  %s layer:", layer)
			empty := true
			for _, surface := range surfaces {
				if surface.Output != first.Output || surface.Layer != layer {
					continue
				}
				empty = false
				interactivity := map[ipc.LayerKeyboardInteractivity]string{
					ipc.LayerKeyboardNone: "none", ipc.LayerKeyboardExclusive: "exclusive", ipc.LayerKeyboardOnDemand: "on-demand",
				}[surface.KeyboardInteractivity]
				fmt.Fprintf(w, "\n    Surface:\n      Namespace: \"%s\"\n      Keyboard interactivity: %s\n", surface.Namespace, interactivity)
			}
			if empty {
				fmt.Fprint(w, " (empty)\n")
			}
			fmt.Fprintln(w)
		}
	}
}

func printCast(w io.Writer, cast ipc.Cast) {
	state := ""
	if !cast.IsActive {
		state = " (inactive)"
	}
	fmt.Fprintf(w, "Cast stream ID %d:%s\n  Session ID: %d\n", cast.StreamID, state, cast.SessionID)
	kind := string(cast.Kind)
	if cast.Kind == ipc.CastKindWlrScreencopy {
		kind = "wlr-screencopy"
	}
	fmt.Fprintf(w, "  Kind: %s\n", kind)
	switch {
	case cast.Target.Output != nil:
		fmt.Fprintf(w, "  Target: output \"%s\"\n", *cast.Target.Output)
	case cast.Target.WindowID != nil:
		fmt.Fprintf(w, "  Target: window %d\n", *cast.Target.WindowID)
	default:
		fmt.Fprintln(w, "  Target: nothing (cleared)")
	}
	if cast.IsDynamicTarget {
		fmt.Fprintln(w, "  Dynamic cast target")
	}
	if cast.PID != nil {
		fmt.Fprintf(w, "  PID: %d\n", *cast.PID)
	}
	if cast.PWNodeID != nil {
		fmt.Fprintf(w, "  PipeWire node ID: %d\n", *cast.PWNodeID)
	}
}

// readableEvent is one event-stream line as `niri msg event-stream` words it.
// Where Niri prints a Rust value this prints the JSON one, and an event this
// CLI does not know stays JSON.
func readableEvent(line []byte) string {
	var event map[string]map[string]json.RawMessage
	if err := json.Unmarshal(line, &event); err != nil || len(event) != 1 {
		return string(line)
	}
	for name, fields := range event {
		optional := func(field string) string {
			if raw := string(fields[field]); raw != "" && raw != "null" {
				return "Some(" + raw + ")"
			}
			return "None"
		}
		either := func(field, yes, no string) string {
			if string(fields[field]) == "true" {
				return yes
			}
			return no
		}
		switch name {
		case "WorkspacesChanged":
			return fmt.Sprintf("Workspaces changed: %s", fields["workspaces"])
		case "WorkspaceUrgencyChanged":
			return fmt.Sprintf("Workspace %s: urgency changed to %s", fields["id"], fields["urgent"])
		case "WorkspaceActivated":
			return fmt.Sprintf("Workspace %s: %s", either("focused", "focused", "activated"), fields["id"])
		case "WorkspaceActiveWindowChanged":
			return fmt.Sprintf("Workspace %s: active window changed to %s", fields["workspace_id"], optional("active_window_id"))
		case "WindowsChanged":
			return fmt.Sprintf("Windows changed: %s", fields["windows"])
		case "WindowOpenedOrChanged":
			return fmt.Sprintf("Window opened or changed: %s", fields["window"])
		case "WindowClosed":
			return fmt.Sprintf("Window closed: %s", fields["id"])
		case "WindowFocusChanged":
			return fmt.Sprintf("Window focus changed: %s", optional("id"))
		case "WindowFocusTimestampChanged":
			return fmt.Sprintf("Window %s: focus timestamp changed to %s", fields["id"], optional("focus_timestamp"))
		case "WindowUrgencyChanged":
			return fmt.Sprintf("Window %s: urgency changed to %s", fields["id"], fields["urgent"])
		case "WindowLayoutsChanged":
			return fmt.Sprintf("Window layouts changed: %s", fields["changes"])
		case "KeyboardLayoutsChanged":
			return fmt.Sprintf("Keyboard layouts changed: %s", fields["keyboard_layouts"])
		case "KeyboardLayoutSwitched":
			return fmt.Sprintf("Keyboard layout switched: %s", fields["idx"])
		case "OverviewOpenedOrClosed":
			return fmt.Sprintf("Overview toggled: %s", fields["is_open"])
		case "ConfigLoaded":
			return "Config loaded " + either("failed", "with an error", "successfully")
		case "ScreenshotCaptured":
			text := "Screenshot captured: copied to clipboard"
			if path, err := decode[*string](fields["path"]); err == nil && path != nil {
				text += " and saved to " + *path
			}
			return text
		case "CastsChanged":
			return fmt.Sprintf("Casts changed: %s", fields["casts"])
		case "CastStartedOrChanged":
			return fmt.Sprintf("Cast started or changed: %s", fields["cast"])
		case "CastStopped":
			return fmt.Sprintf("Cast stopped: stream id %s", fields["stream_id"])
		}
	}
	return string(line)
}
