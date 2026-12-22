package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// TestStartupCommandRunsInTheSession: the command line's own command starts
// with the compositor, as a client of it.
func TestStartupCommandRunsInTheSession(t *testing.T) {
	s := newConfigReloadTestServerAt(t, config.LoadResult{}, config.Path{})
	seen := filepath.Join(t.TempDir(), "display")
	s.SetStartupCommand([]string{"sh", "-c", `printf %s "$WAYLAND_DISPLAY" > "$1.new" && mv "$1.new" "$1"`, "sh", seen})
	go func() {
		defer s.Terminate()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(seen); err == nil {
				return
			}
		}
	}()
	if err := s.Run(); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(seen); err != nil || string(got) != s.SocketName() {
		t.Errorf("the command saw WAYLAND_DISPLAY %q, error %v, want %q", got, err, s.SocketName())
	}
}
