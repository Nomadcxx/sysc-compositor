package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/ipc"
)

// TestReadableOutputMatchesNiri: the text of niri's src/ipc/client.rs.
func TestReadableOutputMatchesNiri(t *testing.T) {
	str := func(s string) *string { return &s }
	id := func(n uint64) *uint64 { return &n }
	mode, pid := uint32(1), int32(42)
	output := ipc.Output{
		Name: "DP-1", Make: "Dell Inc.", Model: "AW34", PhysicalSize: &[2]uint32{800, 340},
		Modes:       []ipc.Mode{{Width: 1920, Height: 1080, RefreshRate: 60000, IsPreferred: true}, {Width: 3440, Height: 1440, RefreshRate: 174962}},
		CurrentMode: &mode, VrrSupported: true,
		Logical: &ipc.LogicalOutput{X: -10, Y: 0, Width: 2293, Height: 960, Scale: 1.5, Transform: ipc.TransformFlipped180},
	}
	window := ipc.Window{
		ID: 7, Title: str("a \"b\""), PID: &pid, WorkspaceID: id(3), IsFocused: true,
		Layout: ipc.WindowLayout{
			PosInScrollingLayout: &[2]uint32{2, 1}, TileSize: [2]float64{500, 400.5}, WindowSize: [2]int32{492, 392},
			WindowOffsetInTile: [2]float64{4, 4},
		},
	}
	const windowText = `Window ID 7: (focused)
  Title: "a "b""
  App ID: (unset)
  Is floating: no
  PID: 42
  Workspace ID: 3
  Layout:
    Tile size: 500 x 400.50
    Scrolling position: column 2, tile 1
    Window size: 492 x 392
    Window offset in tile: 4 x 4
`
	for _, test := range []struct {
		request string
		value   any
		want    string
	}{
		{"Outputs", map[string]ipc.Output{"DP-1": output}, `Output "Dell Inc. AW34 Unknown" (DP-1)
  Current mode: 3440x1440 @ 174.962 Hz
  Variable refresh rate: supported, disabled
  Physical size: 800x340 mm
  Logical position: -10, 0
  Logical size: 2293x960
  Scale: 1.5
  Transform: flipped vertically
  Available modes:
    1920x1080@60.000 (preferred)
    3440x1440@174.962 (current)

`},
		{"FocusedOutput", nil, "No output is focused.\n"},
		{"FocusedWindow", window, windowText},
		{"Windows", []ipc.Window{window}, windowText + "\n"},
		{"FocusedWindow", nil, "No window is focused.\n"},
		{"PickWindow", nil, "No window selected.\n"},
		{"PickColor", map[string]any{"rgb": []float64{0.25, 0.5, 2}}, "Picked color: rgb(64, 128, 255)\nHex: #4080ff\n"},
		{"PickColor", nil, "No color was picked.\n"},
		{"Workspaces", []ipc.Workspace{
			{Idx: 2, Output: str("DP-2")}, {Idx: 1, Output: str("DP-2"), Name: str("mail"), IsActive: true}, {Idx: 1, Output: str("DP-1")},
		}, "Output \"DP-1\":\n   1\n\nOutput \"DP-2\":\n * 1 \"mail\"\n   2\n"},
		{"Workspaces", []ipc.Workspace{}, "No workspaces.\n"},
		{"Layers", []ipc.LayerSurface{
			{Namespace: "panel", Output: "DP-1", Layer: ipc.LayerTop, KeyboardInteractivity: ipc.LayerKeyboardOnDemand},
			{Namespace: "dock", Output: "DP-1", Layer: ipc.LayerTop, KeyboardInteractivity: ipc.LayerKeyboardNone},
		}, `Output "DP-1":
  Background layer: (empty)

  Bottom layer: (empty)

  Top layer:
    Surface:
      Namespace: "dock"
      Keyboard interactivity: none

    Surface:
      Namespace: "panel"
      Keyboard interactivity: on-demand

  Overlay layer: (empty)

`},
		{"KeyboardLayouts", ipc.KeyboardLayouts{Names: []string{"English (US)", "German"}, CurrentIdx: 1},
			"Keyboard layouts:\n   0 English (US)\n * 1 German\n"},
		{"OverviewState", ipc.OverviewState{IsOpen: true}, "Overview is open.\n"},
		{"Casts", []ipc.Cast{}, "No screencasts.\n"},
		{"Casts", []ipc.Cast{{StreamID: 2, SessionID: 1, Kind: ipc.CastKindWlrScreencopy, Target: ipc.CastTarget{WindowID: id(9)}, PID: &pid}},
			"Cast stream ID 2: (inactive)\n  Session ID: 1\n  Kind: wlr-screencopy\n  Target: window 9\n  PID: 42\n\n"},
	} {
		raw, err := json.Marshal(test.value)
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		if err := printReadable(&got, test.request, raw); err != nil || got.String() != test.want {
			t.Errorf("%s: error %v, got:\n%s\nwant:\n%s", test.request, err, got.String(), test.want)
		}
	}
	bad := uint32(5)
	output.CurrentMode = &bad
	raw, _ := json.Marshal(output)
	if err := printReadable(&bytes.Buffer{}, "FocusedOutput", raw); err == nil {
		t.Error("a current mode that does not exist printed")
	}
}

func TestReadableEvents(t *testing.T) {
	for line, want := range map[string]string{
		`{"WorkspaceActivated":{"id":3,"focused":true}}`:                              "Workspace focused: 3",
		`{"WorkspaceActiveWindowChanged":{"workspace_id":3,"active_window_id":null}}`: "Workspace 3: active window changed to None",
		`{"WindowFocusChanged":{"id":8}}`:                                             "Window focus changed: Some(8)",
		`{"WindowsChanged":{"windows":[]}}`:                                           "Windows changed: []",
		`{"ConfigLoaded":{"failed":false}}`:                                           "Config loaded successfully",
		`{"ScreenshotCaptured":{"path":"/tmp/a b.png"}}`:                              "Screenshot captured: copied to clipboard and saved to /tmp/a b.png",
		`{"ScreenshotCaptured":{"path":null}}`:                                        "Screenshot captured: copied to clipboard",
		`{"FromTheFuture":{"id":1}}`:                                                  `{"FromTheFuture":{"id":1}}`,
	} {
		if got := readableEvent([]byte(line)); got != want {
			t.Errorf("%s printed %q, want %q", line, got, want)
		}
	}
}

func TestReadableHDR(t *testing.T) {
	note := "the driver refused HDR"
	for _, test := range []struct {
		hdr  ipc.OutputHDR
		want string
	}{
		{ipc.OutputHDR{Note: &note}, "  HDR: not supported (the driver refused HDR)\n"},
		{ipc.OutputHDR{Supported: true}, "  HDR: supported, disabled\n"},
		{ipc.OutputHDR{Supported: true, Enabled: true, SDRWhite: 250}, "  HDR: supported, enabled, SDR white 250 cd/m²\n"},
	} {
		var out strings.Builder
		if err := printOutput(&out, ipc.Output{Name: "DP-1", HDR: &test.hdr}); err != nil || !strings.Contains(out.String(), test.want) {
			t.Errorf("%+v printed %q, %v, want %q", test.hdr, out.String(), err, test.want)
		}
	}
}
