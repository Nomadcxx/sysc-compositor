package cli

import "golang.org/x/sys/unix"

// requestRealtime lets the compositor's thread run ahead of ordinary programs,
// so that a busy machine does not make it miss frames. It takes the lowest
// real-time priority, for the calling thread alone: threads and programs that it
// starts are scheduled as usual. It needs CAP_SYS_NICE or an RLIMIT_RTPRIO above
// zero; without either nothing changes.
func requestRealtime() error {
	return unix.SchedSetAttr(0, &unix.SchedAttr{
		Policy: unix.SCHED_RR, Priority: 1, Flags: unix.SCHED_FLAG_RESET_ON_FORK,
	}, 0)
}
