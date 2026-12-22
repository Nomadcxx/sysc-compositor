package session

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

type scopeProperty struct {
	Name  string
	Value dbus.Variant
}

type scopeAux struct {
	Name       string
	Properties []scopeProperty
}

var scopeBus = sync.OnceValues(func() (*dbus.Conn, error) { return dbus.ConnectSessionBus() })

// StartScope moves a spawned process into a transient systemd scope of its
// own, as Niri does, so that the OOM killer does not take the compositor down
// with a misbehaving client. Call it before the process is waited for: until
// then its PID cannot be reused.
func StartScope(command string, pid int) error {
	conn, err := scopeBus()
	if err != nil {
		return fmt.Errorf("systemd scope: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	call := conn.Object("org.freedesktop.systemd1", "/org/freedesktop/systemd1").CallWithContext(ctx,
		"org.freedesktop.systemd1.Manager.StartTransientUnit", 0, scopeName(command, pid), "fail",
		[]scopeProperty{
			{"PIDs", dbus.MakeVariant([]uint32{uint32(pid)})},
			{"CollectMode", dbus.MakeVariant("inactive-or-failed")},
		}, []scopeAux{})
	if call.Err != nil {
		return fmt.Errorf("systemd scope: %w", call.Err)
	}
	return nil
}

// scopeName escapes the command's base name as Niri and libgnome-desktop do.
func scopeName(command string, pid int) string {
	var name strings.Builder
	for _, b := range []byte(filepath.Base(command)) {
		switch {
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == ':', b == '_', b == '.':
			name.WriteByte(b)
		default:
			fmt.Fprintf(&name, `\x%02x`, b)
		}
	}
	return fmt.Sprintf("app-sysc-%s-%d.scope", name.String(), pid)
}
