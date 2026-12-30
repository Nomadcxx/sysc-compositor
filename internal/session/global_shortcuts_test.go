package session

import (
	"reflect"
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/godbus/dbus/v5"
)

type grabRequest struct {
	Accelerator string
	Mode, Flags uint32
}

func shellCall[T any](t *testing.T, conn *dbus.Conn, method string, args ...any) (T, error) {
	t.Helper()
	var result T
	err := conn.Object(shellName, shellPath).Call(shellIface+"."+method, 0, args...).Store(&result)
	return result, err
}

// TestGlobalShortcutsServeThePortal: the GNOME portal's grabs reach the
// compositor, each press and release goes to the portal alone, no other
// program can grab a key, and the grabs end with the portal.
func TestGlobalShortcutsServeThePortal(t *testing.T) {
	address := startPrivateBus(t)
	connect := func() *dbus.Conn {
		conn, err := dbus.Connect(address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	changes := make(chan []bind.GlobalShortcut, 16)
	service, err := startGlobalShortcuts(connect(), func(s []bind.GlobalShortcut) { changes <- s })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	portal, stranger := connect(), connect()
	signals := func(conn *dbus.Conn) chan *dbus.Signal {
		if err := conn.AddMatchSignal(dbus.WithMatchInterface(shellIface)); err != nil {
			t.Fatal(err)
		}
		all, ours := make(chan *dbus.Signal, 16), make(chan *dbus.Signal, 16)
		conn.Signal(all)
		go func() {
			for signal := range all { // the bus's own NameAcquired comes here too
				if signal.Path == shellPath {
					ours <- signal
				}
			}
		}()
		return ours
	}
	portalSignals, strangerSignals := signals(portal), signals(stranger)
	grab := []grabRequest{{"<Control>F9", 1, 2}, {"<Hyper>a", 1, 2}, {"KP_Multiply", 1, 2}}

	if ids, err := shellCall[[]uint32](t, stranger, "GrabAccelerators", grab); err == nil {
		t.Fatalf("a program that is not the portal grabbed keys: %v", ids)
	}
	if reply, err := portal.RequestName(gnomePortalName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("portal RequestName = %v, %v", reply, err)
	}
	ids, err := shellCall[[]uint32](t, portal, "GrabAccelerators", grab)
	if err != nil || len(ids) != 3 || ids[0] == 0 || ids[1] != 0 || ids[2] == 0 || ids[0] == ids[2] {
		t.Fatalf("GrabAccelerators = %v, %v, want two ids around a 0 for the unknown modifier", ids, err)
	}
	want := []bind.GlobalShortcut{
		{ID: ids[0], Chord: bind.Chord{Key: "F9", Modifiers: bind.Modifiers(bind.ModifierCtrl)}},
		{ID: ids[2], Chord: bind.Chord{Key: "KP_Multiply"}},
	}
	if got := receive(t, changes); !reflect.DeepEqual(got, want) {
		t.Fatalf("shortcuts = %+v, want %+v", got, want)
	}

	service.Fire(ids[0], true, 1234, "token-1")
	service.Fire(ids[0], false, 1300, "token-2")
	for i, name := range []string{"AcceleratorActivated", "AcceleratorDeactivated"} {
		got := receive(t, portalSignals)
		parameters, _ := got.Body[1].(map[string]dbus.Variant)
		if got.Name != shellIface+"."+name || got.Path != shellPath || got.Body[0] != ids[0] ||
			parameters["timestamp"].Value() != []uint32{1234, 1300}[i] ||
			parameters["action-mode"].Value() != uint32(1) ||
			parameters["activation-token"].Value() != []string{"token-1", "token-2"}[i] {
			t.Fatalf("signal %d = %s %s %v", i, got.Path, got.Name, got.Body)
		}
	}
	select {
	case got := <-strangerSignals:
		t.Fatalf("another program saw %v", got)
	case <-time.After(200 * time.Millisecond):
	}

	if ok, err := shellCall[bool](t, stranger, "UngrabAccelerators", ids); err == nil && ok {
		t.Fatal("another program released the portal's grabs")
	}
	if ok, err := shellCall[bool](t, portal, "UngrabAccelerator", ids[0]); err != nil || !ok {
		t.Fatalf("UngrabAccelerator = %v, %v", ok, err)
	}
	if got := receive(t, changes); !reflect.DeepEqual(got, want[1:]) {
		t.Fatalf("after one ungrab: %+v, want %+v", got, want[1:])
	}
	if id, err := shellCall[uint32](t, portal, "GrabAccelerator", "F10", uint32(1), uint32(2)); err != nil || id == 0 || id == ids[0] {
		t.Fatalf("GrabAccelerator = %v, %v, want an id never used before", id, err)
	}
	if got := receive(t, changes); len(got) != 2 {
		t.Fatalf("after a second grab: %+v", got)
	}
	_ = portal.Close()
	if got := receive(t, changes); len(got) != 0 {
		t.Fatalf("grabs outlived the portal: %+v", got)
	}
}

// TestGlobalShortcutsEndWithTheName: losing org.gnome.Shell to another
// program ends every grab, since the portal no longer listens to us.
func TestGlobalShortcutsEndWithTheName(t *testing.T) {
	address := startPrivateBus(t)
	connect := func() *dbus.Conn {
		conn, err := dbus.Connect(address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	changes := make(chan []bind.GlobalShortcut, 16)
	service, err := startGlobalShortcuts(connect(), func(s []bind.GlobalShortcut) { changes <- s })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	portal := connect()
	if _, err := portal.RequestName(gnomePortalName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	if _, err := shellCall[[]uint32](t, portal, "GrabAccelerators", []grabRequest{{"F9", 1, 2}}); err != nil {
		t.Fatal(err)
	}
	receive(t, changes)
	if _, err := connect().RequestName(shellName, dbus.NameFlagReplaceExisting|dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, changes); len(got) != 0 {
		t.Fatalf("grabs outlived the name: %+v", got)
	}
}
