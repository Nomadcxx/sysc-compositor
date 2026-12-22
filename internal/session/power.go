package session

import (
	"context"
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

// InhibitPowerKey keeps logind from acting on the power key, which the
// compositor handles, until the returned file is closed.
func InhibitPowerKey() (*os.File, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect system bus: %w", err)
	}
	defer conn.Close()
	return inhibitPowerKey(conn)
}

func inhibitPowerKey(conn *dbus.Conn) (*os.File, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var fd dbus.UnixFD
	if err := conn.Object(loginBus, loginPath).CallWithContext(ctx, loginIface+".Inhibit", 0,
		"handle-power-key", "sysc-compositor", "Power key handling", "block").Store(&fd); err != nil {
		return nil, fmt.Errorf("inhibit the power key: %w", err)
	}
	// A child holding it would keep the inhibitor after the session ends.
	syscall.CloseOnExec(int(fd))
	return os.NewFile(uintptr(fd), "power-key-inhibitor"), nil
}

// Suspend asks logind to suspend the system.
func Suspend() error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("connect system bus: %w", err)
	}
	defer conn.Close()
	return suspend(conn)
}

func suspend(conn *dbus.Conn) error {
	// Interactive, so that polkit may ask for a password.
	if err := conn.Object(loginBus, loginPath).Call(loginIface+".Suspend", 0, true).Err; err != nil {
		return fmt.Errorf("suspend: %w", err)
	}
	return nil
}
