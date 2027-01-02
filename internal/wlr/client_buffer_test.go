package wlr

import (
	"encoding/binary"
	"runtime"
	"syscall"
	"testing"
)

// TestAStalledClientKeepsItsConnection: a client that does not read for a while
// gets every event once it reads again. With libwayland's default limit it was
// disconnected, which closed all windows of a program at once.
func TestAStalledClientKeepsItsConnection(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC|syscall.SOCK_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	client := fds[1]
	defer syscall.Close(client)
	server, err := newDisplayClient(fds[0]) // takes the descriptor
	if err != nil {
		t.Fatal(err)
	}
	defer server.close()

	// wl_display.sync, answered by wl_callback.done and wl_display.delete_id,
	// 12 bytes each.
	const syncs, perRound, answer = 30000, 100, 24
	for sent := 0; sent < syncs; sent += perRound {
		var batch []byte
		for range perRound {
			batch = binary.NativeEndian.AppendUint32(batch, 1)
			batch = binary.NativeEndian.AppendUint32(batch, 12<<16)
			batch = binary.NativeEndian.AppendUint32(batch, 2) // the id is free again after each answer
		}
		if n, err := syscall.Write(client, batch); err != nil || n != len(batch) {
			t.Fatalf("after %d requests: wrote %d of %d: %v", sent, n, len(batch), err)
		}
		server.serve()
	}

	got, buffer := 0, make([]byte, 64<<10)
	for got < syncs*answer {
		n, err := syscall.Read(client, buffer)
		if n <= 0 || err != nil {
			t.Fatalf("read %d of %d bytes, then %d, %v: the client was disconnected", got, syncs*answer, n, err)
		}
		got += n
		server.serve()
	}
}
