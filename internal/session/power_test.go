package session

import (
	"os"
	"syscall"
	"testing"

	"github.com/godbus/dbus/v5"
)

type fakeLogin struct {
	read, write *os.File
	inhibited   chan [4]string
	suspended   chan bool
}

func (l fakeLogin) Inhibit(what, who, why, mode string) (dbus.UnixFD, *dbus.Error) {
	l.inhibited <- [4]string{what, who, why, mode}
	return dbus.UnixFD(l.write.Fd()), nil
}

func (l fakeLogin) Suspend(interactive bool) *dbus.Error {
	l.suspended <- interactive
	return nil
}

// TestPowerKeyInhibitorAndSuspendCallLogin1: the inhibitor blocks only the
// power key and its file is not inherited by spawned commands.
func TestPowerKeyInhibitorAndSuspendCallLogin1(t *testing.T) {
	address := startPrivateBus(t)
	service, err := dbus.Connect(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = read.Close(); _ = write.Close() })
	login := fakeLogin{read, write, make(chan [4]string, 1), make(chan bool, 1)}
	if err := service.Export(login, loginPath, loginIface); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RequestName(loginBus, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	client, err := dbus.Connect(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	lock, err := inhibitPowerKey(client)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if got := receive(t, login.inhibited); got[0] != "handle-power-key" || got[3] != "block" {
		t.Errorf("Inhibit(%q), want handle-power-key blocked", got)
	}
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, lock.Fd(), syscall.F_GETFD, 0)
	if errno != 0 || flags&syscall.FD_CLOEXEC == 0 {
		t.Errorf("the inhibitor would leak to spawned commands: flags %d, %v", flags, errno)
	}
	if err := suspend(client); err != nil {
		t.Fatal(err)
	}
	if !receive(t, login.suspended) {
		t.Error("Suspend was not interactive")
	}
}
