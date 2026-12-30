package wlr

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// globalsAt lists the globals a client sees on a socket.
func globalsAt(t *testing.T, tool func(string, ...string) *exec.Cmd, socket string) []string {
	t.Helper()
	cmd := tool("wayland-info")
	cmd.Env = append(cmd.Env, "WAYLAND_DISPLAY="+socket)
	out, err := cmd.Output()
	if err != nil {
		t.Errorf("wayland-info on %s: %v", socket, err)
		return nil
	}
	globals, _ := advertised(strings.Split(string(out), "\n"))
	names := make([]string, 0, len(globals))
	for name := range globals {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// TestSecurityContextHidesPrivilegedGlobals: a sandboxed client loses exactly
// the restricted globals. The list is exact, so a new global fails here until
// someone decides whether a sandbox may have it.
func TestSecurityContextHidesPrivilegedGlobals(t *testing.T) {
	requireTools(t, "wayland-info")
	c := newNestedWith(t, Options{PreferNoCSD: true})
	allowed := []string{
		"ext_background_effect_manager_v1", "ext_idle_notifier_v1",
		"org_kde_kwin_server_decoration_manager", "wl_compositor", "wl_data_device_manager",
		"wl_output", "wl_seat", "wl_shm", "wl_subcompositor", "wp_alpha_modifier_v1",
		"wp_cursor_shape_manager_v1", "wp_fractional_scale_manager_v1",
		"wp_linux_drm_syncobj_manager_v1", "wp_presentation", "wp_single_pixel_buffer_manager_v1",
		"wp_tearing_control_manager_v1", "wp_viewporter", "xdg_activation_v1", "xdg_wm_base",
		"zwp_idle_inhibit_manager_v1", "zwp_keyboard_shortcuts_inhibit_manager_v1",
		"zwp_linux_dmabuf_v1", "zwp_pointer_constraints_v1", "zwp_pointer_gestures_v1",
		"zwp_primary_selection_device_manager_v1", "zwp_relative_pointer_manager_v1",
		"zwp_tablet_manager_v2", "zwp_text_input_manager_v3", "zxdg_decoration_manager_v1",
		"zxdg_exporter_v2", "zxdg_importer_v2", "zxdg_output_manager_v1",
		// Each lets a client describe its own window only, as a title does.
		"wp_content_type_manager_v1", "xdg_toplevel_tag_manager_v1", "xdg_wm_dialog_v1",
		// Moves the pointer only within the window that already has it.
		"wp_pointer_warp_v1",
		// Each only delays the frames of the client's own surface.
		"wp_commit_timing_manager_v1", "wp_fifo_manager_v1",
		// VR headsets only, buffers as in linux-dmabuf, and nothing at all.
		"wp_drm_lease_device_v1", "wl_drm", "mutter_x11_interop",
	}
	restricted := []string{
		"ext_data_control_manager_v1", "ext_foreign_toplevel_image_capture_source_manager_v1",
		"ext_foreign_toplevel_list_v1", "ext_image_copy_capture_manager_v1",
		"ext_output_image_capture_source_manager_v1", "ext_session_lock_manager_v1",
		"ext_workspace_manager_v1", "wp_security_context_manager_v1", "zwlr_data_control_manager_v1",
		"zwlr_foreign_toplevel_manager_v1", "zwlr_gamma_control_manager_v1",
		"zwlr_layer_shell_v1", "zwlr_output_manager_v1", "zwlr_output_power_manager_v1",
		"zwlr_screencopy_manager_v1", "zwlr_virtual_pointer_manager_v1",
		"zwp_input_method_manager_v2", "zwp_virtual_keyboard_manager_v1",
	}
	socket := filepath.Join(t.TempDir(), "sandbox")
	runTools(t, c, func(tool func(string, ...string) *exec.Cmd) {
		sandbox, err := testclient.StartSandbox(c.SocketName(), socket)
		if err != nil {
			t.Error(err)
			return
		}
		defer sandbox.Close()
		ordinary, sandboxed := globalsAt(t, tool, c.SocketName()), globalsAt(t, tool, socket)
		for _, name := range restricted {
			if !slices.Contains(ordinary, name) {
				t.Errorf("%s is hidden from an ordinary client", name)
			}
			if slices.Contains(sandboxed, name) {
				t.Errorf("%s is offered to a sandboxed client", name)
			}
		}
		for _, name := range ordinary {
			if slices.Contains(restricted, name) {
				continue
			}
			if !slices.Contains(allowed, name) {
				t.Errorf("%s: decide whether a sandboxed client may have it", name)
			}
			if !slices.Contains(sandboxed, name) {
				t.Errorf("%s is hidden from a sandboxed client", name)
			}
		}
	})
}

// TestPrimarySelectionCrossesClients: one client sets the primary selection
// and another reads it. The two are sandboxed, so wl-clipboard has no data
// control and uses the protocol ordinary applications use.
func TestPrimarySelectionCrossesClients(t *testing.T) {
	requireTools(t, "wl-copy", "wl-paste")
	c := newNested(t)
	keyboard := c.addFakeKeyboard()
	defer keyboard.remove()
	socket := filepath.Join(t.TempDir(), "sandbox")
	runTools(t, c, func(tool func(string, ...string) *exec.Cmd) {
		sandbox, err := testclient.StartSandbox(c.SocketName(), socket)
		if err != nil {
			t.Error(err)
			return
		}
		defer sandbox.Close()
		sandboxed := func(name string, args ...string) *exec.Cmd {
			cmd := tool(name, args...)
			cmd.Env = append(cmd.Env, "WAYLAND_DISPLAY="+socket, "WAYLAND_DEBUG=1")
			return cmd
		}
		copyCmd := sandboxed("wl-copy", "--primary", "--foreground", "sysc-primary-probe")
		var copyLog strings.Builder
		copyCmd.Stderr = &copyLog
		if err := copyCmd.Start(); err != nil {
			t.Error(err)
			return
		}
		var text, pasteLog string
		for deadline := time.Now().Add(5 * time.Second); text == "" && time.Now().Before(deadline); {
			time.Sleep(100 * time.Millisecond)
			paste := sandboxed("wl-paste", "--primary", "--no-newline")
			var stderr strings.Builder
			paste.Stderr = &stderr
			out, _ := paste.Output()
			text, pasteLog = string(out), stderr.String()
		}
		_ = copyCmd.Process.Kill()
		_ = copyCmd.Wait()
		if text != "sysc-primary-probe" {
			t.Errorf("wl-paste --primary read %q\nwl-copy:\n%s\nwl-paste:\n%s", text, copyLog.String(), pasteLog)
		}
		if !strings.Contains(pasteLog, "zwp_primary_selection_device_v1") {
			t.Error("wl-paste did not use the primary selection protocol")
		}
	})
}

// TestDisablePrimaryHidesTheSelectionFromNewClients: clipboard.disable-primary
// hides the global from clients that connect after it is set, in either
// direction of a reload. A client that already saw the global can still bind
// it: refusing the bind would be a protocol error and kill the client.
func TestDisablePrimaryHidesTheSelectionFromNewClients(t *testing.T) {
	requireTools(t, "wayland-info")
	const primary = "zwp_primary_selection_device_manager_v1"
	c := newNestedWith(t, Options{DisablePrimarySelection: true})
	reconfigure := func(opts Options) {
		done := make(chan error, 1)
		if err := c.Post(func() { done <- c.Reconfigure(opts) }); err != nil {
			t.Error(err)
			return
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	runTools(t, c, func(tool func(string, ...string) *exec.Cmd) {
		if slices.Contains(globalsAt(t, tool, c.SocketName()), primary) {
			t.Error("the primary selection is offered while it is disabled")
		}
		reconfigure(Options{})
		if !slices.Contains(globalsAt(t, tool, c.SocketName()), primary) {
			t.Error("the primary selection is not offered after a reload enables it")
		}
		connected, err := testclient.StartToplevelClient(c.SocketName(), time.Minute)
		if err != nil {
			t.Error(err)
			return
		}
		defer connected.Close()
		reconfigure(Options{DisablePrimarySelection: true})
		if err := connected.BindPrimarySelection(); err != nil {
			t.Errorf("a client from before the reload lost the primary selection: %v", err)
		}
		if slices.Contains(globalsAt(t, tool, c.SocketName()), primary) {
			t.Error("the primary selection is offered after a reload disables it")
		}
	})
}

// TestXDGForeignSetsTheParent: a handle one client exports makes its window
// the parent of another client's window.
func TestXDGForeignSetsTheParent(t *testing.T) {
	c := newNested(t)
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		parent, err := testclient.StartToplevelClient(c.SocketName(), time.Minute)
		if err != nil {
			t.Error(err)
			return
		}
		defer parent.Close()
		if err := parent.SetIdentity("parent", "foreign.parent"); err != nil {
			t.Error(err)
		}
		child, err := testclient.StartToplevelClient(c.SocketName(), time.Minute)
		if err != nil {
			t.Error(err)
			return
		}
		defer child.Close()
		if err := child.SetIdentity("child", "foreign.child"); err != nil {
			t.Error(err)
		}
		handle, err := parent.ExportToplevel()
		if err != nil {
			t.Error(err)
			return
		}
		if err := child.SetForeignParent(handle); err != nil {
			t.Error(err)
			return
		}
		got := make(chan string, 1)
		if err := c.Post(func() {
			id := ""
			for _, view := range c.views {
				if cString(view.toplevel.app_id) == "foreign.child" && view.toplevel.parent != nil {
					id = cString(view.toplevel.parent.app_id)
				}
			}
			got <- id
		}); err != nil {
			t.Error(err)
			return
		}
		if id := <-got; id != "foreign.parent" {
			t.Errorf("the child's parent has app-id %q, want foreign.parent", id)
		}
	})
}
