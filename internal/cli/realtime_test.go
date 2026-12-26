package cli

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// TestRealtimeCoversOnlyTheCompositorThread: the calling thread becomes
// real-time, and what it starts does not. Without the right to it, nothing
// changes.
func TestRealtimeCoversOnlyTheCompositorThread(t *testing.T) {
	// The thread ends with the goroutine, as it is never unlocked.
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		err := requestRealtime()
		attr, getErr := unix.SchedGetAttr(0, 0)
		if getErr != nil {
			t.Error(getErr)
			return
		}
		if err != nil {
			if attr.Policy != unix.SCHED_NORMAL {
				t.Errorf("refused (%v), and the policy is %d", err, attr.Policy)
			}
			return
		}
		if attr.Policy != unix.SCHED_RR || attr.Priority != 1 {
			t.Errorf("policy %d priority %d, want round-robin at 1", attr.Policy, attr.Priority)
		}
		// Field 41 of stat is the policy; the name in field 2 is "cat".
		stat, err := exec.Command("cat", "/proc/self/stat").Output()
		if fields := strings.Fields(string(stat)); err != nil || len(fields) < 41 || fields[40] != "0" {
			t.Errorf("a child has the stat %q (%v), want policy 0", stat, err)
		}
	}()
	<-done
}
