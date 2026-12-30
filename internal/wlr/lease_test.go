package wlr

import (
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestHeadsetIsLeasedNotUsed: a monitor the kernel marks as no desktop, which
// is how a VR headset shows up, is offered for lease and gets no workspace. A
// client can take it, and it comes back when the lease ends. The virtual
// monitor of the test machine stands in for the headset.
func TestHeadsetIsLeasedNotUsed(t *testing.T) {
	c := newNested(t)
	if c.drmLease == nil {
		t.Skip("this backend has no monitors to lease")
	}
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		var name string
		var known int
		onCompositor(t, c, func() {
			for output := range c.sceneOutputs {
				name = outputName(output)
				markNonDesktopForTest(output)
				known = len(c.listeners)
				c.handleNewOutput(output)
				if got := len(c.listeners); got != known {
					t.Errorf("a headset was set up as a monitor: %d new listeners", got-known)
				}
			}
		})
		client, err := testclient.StartLease(c.SocketName())
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		if n, offered := client.Offered(); n != 1 || offered != name {
			t.Errorf("offered %d monitors, last %q, want %q", n, offered, name)
			return
		}
		if ok, err := client.Take(); err != nil || !ok {
			t.Errorf("lease granted %t: %v", ok, err)
			return
		}
		onCompositor(t, c, func() {
			if len(c.sceneOutputs) != 0 {
				t.Error("the leased monitor is still in use")
			}
		})
		if err := client.GiveBack(); err != nil {
			t.Error(err)
			return
		}
		deadline := time.Now().Add(3 * time.Second)
		for back := false; !back; time.Sleep(20 * time.Millisecond) {
			onCompositor(t, c, func() {
				for output := range c.sceneOutputs {
					back = outputName(output) == name
				}
			})
			if time.Now().After(deadline) {
				t.Error("the monitor did not come back after the lease")
				return
			}
		}
	})
}

// TestNonDesktopOutputIsNoMonitor: with nothing to lease it from, such an
// output is still left alone.
func TestNonDesktopOutputIsNoMonitor(t *testing.T) {
	c := newNested(t)
	before := len(c.sceneOutputs)
	headset, err := addNonDesktopTestOutput(c)
	if err != nil {
		t.Fatal(err)
	}
	defer headset.destroy()
	if len(c.sceneOutputs) != before || len(c.backendOutputs) != before {
		t.Error("an output that is no desktop was set up as a monitor")
	}
}

func TestLegacyGlobalsAreOffered(t *testing.T) {
	requireTools(t, "wayland-info")
	c := newNested(t)
	runTools(t, c, func(tool func(string, ...string) *exec.Cmd) {
		globals := globalsAt(t, tool, c.SocketName())
		for _, name := range []string{"mutter_x11_interop", "wl_drm"} {
			if !slices.Contains(globals, name) {
				t.Errorf("%s is not offered", name)
			}
		}
	})
}
