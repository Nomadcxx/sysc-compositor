package session

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

const (
	shellName                  = "org.gnome.Shell"
	shellPath  dbus.ObjectPath = "/org/gnome/Shell"
	shellIface                 = "org.gnome.Shell"

	// gnomePortalName is the one program that may grab keys. It asks the
	// owner before each new shortcut; GNOME Shell checks its callers too.
	gnomePortalName = "org.freedesktop.impl.portal.desktop.gnome"
)

// shortcutQueue bounds signals waiting for the bus: input never waits for it.
const shortcutQueue = 256

type shortcutGrab struct {
	bind.GlobalShortcut
	owner string
}

type shortcutSignal struct {
	id      uint32
	pressed bool
	time    uint32
	token   string
}

// GlobalShortcuts serves the part of org.gnome.Shell that
// xdg-desktop-portal-gnome uses for the GlobalShortcuts portal, as Niri does.
type GlobalShortcuts struct {
	conn    *dbus.Conn
	changed func([]bind.GlobalShortcut)
	signals chan *dbus.Signal
	fired   chan shortcutSignal
	done    chan struct{}
	stopped sync.Once
	dropped atomic.Bool

	mu     sync.Mutex
	grabs  []shortcutGrab
	lastID uint32
}

// StartGlobalShortcuts serves the interface on the session bus. changed gets
// the whole list after every change, in order, on any goroutine; it must not
// call back into the service.
func StartGlobalShortcuts(changed func([]bind.GlobalShortcut)) (*GlobalShortcuts, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	g, err := startGlobalShortcuts(conn, changed)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return g, nil
}

func startGlobalShortcuts(conn *dbus.Conn, changed func([]bind.GlobalShortcut)) (*GlobalShortcuts, error) {
	g := &GlobalShortcuts{conn: conn, changed: changed, signals: make(chan *dbus.Signal, 64),
		fired: make(chan shortcutSignal, shortcutQueue), done: make(chan struct{})}
	// Watch departures before any caller can grab, so none is missed.
	if err := conn.AddMatchSignal(dbus.WithMatchSender("org.freedesktop.DBus"), dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged")); err != nil {
		return nil, err
	}
	conn.Signal(g.signals)
	go g.watch()
	go g.send()
	object := shellObject{g}
	args := []introspect.Arg{{Name: "action", Type: "u"}, {Name: "parameters", Type: "a{sv}"}}
	node := &introspect.Node{Name: string(shellPath), Interfaces: []introspect.Interface{{
		Name: shellIface, Methods: introspect.Methods(object),
		Signals: []introspect.Signal{{Name: "AcceleratorActivated", Args: args}, {Name: "AcceleratorDeactivated", Args: args}},
	}}}
	if err := conn.Export(object, shellPath, shellIface); err != nil {
		g.stop()
		return nil, err
	}
	if err := conn.Export(introspect.NewIntrospectable(node), shellPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		g.stop()
		return nil, err
	}
	reply, err := conn.RequestName(shellName,
		dbus.NameFlagAllowReplacement|dbus.NameFlagReplaceExisting|dbus.NameFlagDoNotQueue)
	if err != nil {
		g.stop()
		return nil, err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner && reply != dbus.RequestNameReplyAlreadyOwner {
		g.stop()
		return nil, fmt.Errorf("%s is owned by another service", shellName)
	}
	return g, nil
}

// Fire tells the portal that shortcut id was pressed or released. token lets
// the app raise its window. It never blocks on the bus.
func (g *GlobalShortcuts) Fire(id uint32, pressed bool, time uint32, token string) {
	select {
	case g.fired <- shortcutSignal{id, pressed, time, token}:
	default:
		if !g.dropped.Swap(true) {
			fmt.Fprintln(os.Stderr, "sysc-compositor: global shortcuts: the bus is not keeping up; dropping key events")
		}
	}
}

func (g *GlobalShortcuts) ownerOf(id uint32) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, grab := range g.grabs {
		if grab.ID == id {
			return grab.owner
		}
	}
	return ""
}

// send emits each queued press or release to the shortcut's owner alone.
func (g *GlobalShortcuts) send() {
	for {
		select {
		case <-g.done:
			return
		case event := <-g.fired:
			owner := g.ownerOf(event.id)
			if owner == "" {
				continue
			}
			member := "AcceleratorDeactivated"
			if event.pressed {
				member = "AcceleratorActivated"
			}
			message := &dbus.Message{Type: dbus.TypeSignal, Headers: map[dbus.HeaderField]dbus.Variant{
				dbus.FieldPath:        dbus.MakeVariant(shellPath),
				dbus.FieldInterface:   dbus.MakeVariant(shellIface),
				dbus.FieldMember:      dbus.MakeVariant(member),
				dbus.FieldDestination: dbus.MakeVariant(owner),
				dbus.FieldSignature:   dbus.MakeVariant(dbus.ParseSignatureMust("ua{sv}")),
			}, Body: []any{event.id, map[string]dbus.Variant{
				"timestamp":        dbus.MakeVariant(event.time),
				"action-mode":      dbus.MakeVariant(uint32(1)), // Shell.ActionMode.NORMAL
				"activation-token": dbus.MakeVariant(event.token),
			}}}
			_ = g.conn.Send(message, nil)
		}
	}
}

// watch ends the grabs of a caller that leaves the bus, and every grab when
// the name is taken over.
func (g *GlobalShortcuts) watch() {
	for {
		select {
		case <-g.done:
			return
		case signal, ok := <-g.signals:
			if !ok {
				g.release(func(shortcutGrab) bool { return true })
				return
			}
			if signal == nil || signal.Sender != "org.freedesktop.DBus" {
				continue
			}
			switch signal.Name {
			case "org.freedesktop.DBus.NameLost":
				if len(signal.Body) == 1 && signal.Body[0] == shellName {
					g.release(func(shortcutGrab) bool { return true })
				}
			case "org.freedesktop.DBus.NameOwnerChanged":
				if len(signal.Body) != 3 {
					continue
				}
				name, _ := signal.Body[0].(string)
				if newOwner, _ := signal.Body[2].(string); newOwner == "" {
					g.release(func(grab shortcutGrab) bool { return grab.owner == name })
				}
			}
		}
	}
}

// release drops the grabs that match and reports whether any did.
func (g *GlobalShortcuts) release(match func(shortcutGrab) bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	var kept []shortcutGrab
	for _, grab := range g.grabs {
		if !match(grab) {
			kept = append(kept, grab)
		}
	}
	if len(kept) == len(g.grabs) {
		return false
	}
	g.grabs = kept
	g.publishLocked()
	return true
}

func (g *GlobalShortcuts) publishLocked() {
	shortcuts := make([]bind.GlobalShortcut, len(g.grabs))
	for i, grab := range g.grabs {
		shortcuts[i] = grab.GlobalShortcut
	}
	g.changed(shortcuts)
}

func (g *GlobalShortcuts) stop() {
	g.stopped.Do(func() { close(g.done) })
	g.conn.RemoveSignal(g.signals)
	_ = g.conn.Export(nil, shellPath, shellIface)
	_ = g.conn.Export(nil, shellPath, "org.freedesktop.DBus.Introspectable")
}

// Close gives up the name, the connection and every grab.
func (g *GlobalShortcuts) Close() {
	g.stop()
	_, _ = g.conn.ReleaseName(shellName)
	_ = g.conn.Close()
	g.release(func(shortcutGrab) bool { return true })
}

func (g *GlobalShortcuts) isPortal(sender string) bool {
	var owner string
	err := g.conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, gnomePortalName).Store(&owner)
	return err == nil && owner == sender
}

// shellObject carries only the interface's D-Bus methods.
type shellObject struct{ g *GlobalShortcuts }

type accelerator struct {
	Accelerator      string
	ModeFlags, Flags uint32
}

// GrabAccelerators returns one id per key, 0 for one that cannot be grabbed.
// The mode and grab flags are GNOME Shell's and mean nothing here.
func (o shellObject) GrabAccelerators(sender dbus.Sender, accelerators []accelerator) ([]uint32, *dbus.Error) {
	g, owner := o.g, string(sender)
	if !g.isPortal(owner) {
		return nil, dbus.MakeFailedError(errors.New("only the desktop portal may grab keys"))
	}
	ids := make([]uint32, len(accelerators))
	g.mu.Lock()
	for i, item := range accelerators {
		chord, err := bind.ParseAccelerator(item.Accelerator)
		if err != nil {
			fmt.Fprintf(os.Stderr, "sysc-compositor: global shortcuts: %v\n", err)
			continue
		}
		g.lastID++
		ids[i] = g.lastID
		g.grabs = append(g.grabs, shortcutGrab{bind.GlobalShortcut{ID: g.lastID, Chord: chord}, owner})
	}
	g.publishLocked()
	g.mu.Unlock()
	// A caller that left before the grabs were stored has had its departure
	// signal already.
	if !g.isPortal(owner) {
		g.release(func(grab shortcutGrab) bool { return grab.owner == owner })
	}
	return ids, nil
}

func (o shellObject) GrabAccelerator(sender dbus.Sender, name string, modeFlags, grabFlags uint32) (uint32, *dbus.Error) {
	ids, err := o.GrabAccelerators(sender, []accelerator{{name, modeFlags, grabFlags}})
	if err != nil {
		return 0, err
	}
	return ids[0], nil
}

// UngrabAccelerators drops the caller's own grabs among ids.
func (o shellObject) UngrabAccelerators(sender dbus.Sender, ids []uint32) (bool, *dbus.Error) {
	return o.g.release(func(grab shortcutGrab) bool {
		if grab.owner != string(sender) {
			return false
		}
		for _, id := range ids {
			if grab.ID == id {
				return true
			}
		}
		return false
	}) || len(ids) == 0, nil
}

func (o shellObject) UngrabAccelerator(sender dbus.Sender, id uint32) (bool, *dbus.Error) {
	return o.UngrabAccelerators(sender, []uint32{id})
}
