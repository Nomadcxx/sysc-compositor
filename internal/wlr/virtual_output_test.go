package wlr

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

func virtualMode(t *testing.T, c *Compositor, name string) string {
	t.Helper()
	output, known := outputSnapshotNamed(c, name)
	if !known {
		return "gone"
	}
	if output.Logical == nil || output.CurrentMode == nil {
		return "off"
	}
	mode := output.Modes[*output.CurrentMode]
	return fmt.Sprintf("%dx%d@%d", mode.Width, mode.Height, mode.RefreshRate)
}

// TestVirtualOutputTakesItsModeAndGoes: a virtual output has the size and
// refresh rate asked for, its output section wins over them, a reload keeps
// them, and only a virtual output can be removed.
func TestVirtualOutputTakesItsModeAndGoes(t *testing.T) {
	c := newNested(t)
	physical := c.FocusedOutputName()
	if err := c.CreateVirtualOutput(bind.VirtualOutput{Name: "TV", Width: 1280, Height: 800, Refresh: 120}); err != nil {
		t.Fatal(err)
	}
	if got := virtualMode(t, c, "TV"); got != "1280x800@120000" {
		t.Fatalf("TV is %s, want 1280x800@120000", got)
	}
	if got := c.FocusedOutputName(); got != physical {
		t.Errorf("creating it moved the focus to %s", got)
	}
	for _, name := range []string{"TV", physical} {
		if err := c.CreateVirtualOutput(bind.VirtualOutput{Name: name, Width: 640, Height: 480}); err == nil || !strings.Contains(err.Error(), "exists") {
			t.Errorf("a second output %s: %v, want an error", name, err)
		}
	}
	if err := c.CreateVirtualOutput(bind.VirtualOutput{Name: "bad name", Width: 640, Height: 480}); err == nil {
		t.Error("a name with a space was accepted")
	}
	if err := c.CreateVirtualOutput(bind.VirtualOutput{Name: "second", Width: 640, Height: 480}); err != nil {
		t.Fatal(err)
	}
	if got := virtualMode(t, c, "second"); got != "640x480@60000" {
		t.Errorf("second is %s, want the default 60 Hz", got)
	}

	if err := c.Reconfigure(Options{Outputs: []config.OutputConfig{{Name: "TV", Mode: &config.OutputMode{Width: 800, Height: 600, Refresh: 75, Custom: true}}}}); err != nil {
		t.Fatal(err)
	}
	if got := virtualMode(t, c, "TV"); got != "800x600@75000" {
		t.Errorf("with a section TV is %s, want 800x600@75000", got)
	}
	if err := c.Reconfigure(Options{}); err != nil {
		t.Fatal(err)
	}
	if got := virtualMode(t, c, "TV"); got != "1280x800@120000" {
		t.Errorf("without the section TV is %s, want its own mode back", got)
	}

	if err := c.RemoveVirtualOutput(physical); err == nil {
		t.Errorf("removed the real output %s", physical)
	}
	if err := c.RemoveVirtualOutput("TV"); err != nil {
		t.Fatal(err)
	}
	if got := virtualMode(t, c, "TV"); got != "gone" {
		t.Errorf("removed TV is %s", got)
	}
	if err := c.RemoveVirtualOutput("TV"); err == nil {
		t.Error("removed TV twice")
	}
	if err := c.CreateVirtualOutput(bind.VirtualOutput{Name: "TV", Width: 640, Height: 480}); err != nil {
		t.Errorf("a removed name could not be used again: %v", err)
	}
	// "second" and the new "TV" are left for the shutdown to clean up.
}

// TestRemovingVirtualOutputReturnsItsWindows: a window moved to a virtual
// output is drawn there, and comes back when the output goes.
func TestRemovingVirtualOutputReturnsItsWindows(t *testing.T) {
	c := newNestedWith(t, Options{Binds: []bind.Binding{
		keyBind(t, "Ctrl+A", "create-virtual-output", "TV", "1280", "800"),
		keyBind(t, "Ctrl+B", "remove-virtual-output", "TV"),
	}})
	kb := attachFakeKeyboard(t, c)
	physical := c.FocusedOutputName()
	withFocusedClient(t, c, func(client *testclient.ToplevelClient) error {
		output := func() (name string) {
			onCompositor(t, c, func() { name = c.WorkspaceSnapshot().Windows[0].Output })
			return name
		}
		press := func(key uint32) error {
			return typeKeys(t, c, kb, client, [2]uint32{keyLeftCtrl, 1}, [2]uint32{key, 1}, [2]uint32{key, 0}, [2]uint32{keyLeftCtrl, 0})
		}
		if err := press(keyA); err != nil {
			return err
		}
		onCompositor(t, c, func() { c.executeBindAction(bind.Action{Name: bind.ActionMoveWindowToMonitor, Output: "TV"}) })
		if got := output(); got != "TV" {
			return fmt.Errorf("the window is on %s, want TV", got)
		}
		if err := client.SyncInput(); err != nil {
			return err
		}
		if err := press(keyB); err != nil {
			return err
		}
		if got := output(); got != physical {
			return fmt.Errorf("after removal the window is on %q, want %s", got, physical)
		}
		return client.SyncInput()
	})
}
