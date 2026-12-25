package wlr

import (
	"os"
	"os/exec"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestCopyBeatsAClipboardManager: an application drops its last copy before it
// offers the next, and a clipboard manager may put the old text back between
// the two. The key press is older than that, and its copy still counts.
func TestCopyBeatsAClipboardManager(t *testing.T) {
	requireTools(t, "wl-copy")
	pointerBindHarness(t, "binds {}\n", func(c *Compositor, client *testclient.ToplevelClient,
		_ *fakePointer, keyboard *fakeKeyboard, view *toplevelView) {
		selection := func() (source unsafe.Pointer) {
			onCompositor(t, c, func() { source = unsafe.Pointer(c.seat.selection_source) })
			return source
		}
		onCompositor(t, c, func() {
			c.focusView(view)
			keyboard.key(30, true)
			keyboard.key(30, false)
		})
		if err := client.SyncInput(); err != nil {
			t.Error(err)
			return
		}
		if client.InputEvents().Presses == 0 {
			t.Error("the client got no key press to copy with")
			return
		}
		manager := exec.Command("wl-copy", "--foreground", "restored")
		manager.Env = append(os.Environ(), "WAYLAND_DISPLAY="+c.SocketName())
		if err := manager.Start(); err != nil {
			t.Error(err)
			return
		}
		defer func() {
			_ = manager.Process.Kill()
			_ = manager.Wait()
		}()
		var restored unsafe.Pointer
		for deadline := time.Now().Add(3 * time.Second); restored == nil && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
			restored = selection()
		}
		if restored == nil {
			t.Error("the clipboard manager never set the clipboard")
			return
		}
		if err := client.Copy(); err != nil {
			t.Error(err)
			return
		}
		if got := selection(); got == nil || got == restored {
			t.Error("the copy lost to the text the clipboard manager put back")
		}
	})
}
