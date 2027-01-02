package wlr

/*
#cgo pkg-config: wayland-server

#include <wayland-server-core.h>
*/
import "C"

import "errors"

// clientBufferLimit is how many bytes of events may wait for a client that has
// stopped reading. libwayland's own limit is one page, 4096 bytes, after which
// it disconnects the client: a program that stalls for a moment, such as a
// terminal closing one of its windows, then loses every window it has. This is
// the limit GNOME and KDE use. The memory is taken only while events wait.
const clientBufferLimit = 1 << 20

func newDisplay() (*C.struct_wl_display, error) {
	display := C.wl_display_create()
	if display == nil {
		return nil, errors.New("wl_display_create failed")
	}
	C.wl_display_set_default_max_buffer_size(display, clientBufferLimit)
	return display, nil
}

// displayClient is a bare display serving one client, for a test that needs no
// window: a compositor would open one.
type displayClient struct{ display *C.struct_wl_display }

func newDisplayClient(fd int) (*displayClient, error) {
	display, err := newDisplay()
	if err != nil {
		return nil, err
	}
	if C.wl_client_create(display, C.int(fd)) == nil {
		C.wl_display_destroy(display)
		return nil, errors.New("wl_client_create failed")
	}
	return &displayClient{display}, nil
}

// serve answers the requests that have come in.
func (d *displayClient) serve() {
	C.wl_event_loop_dispatch(C.wl_display_get_event_loop(d.display), 0)
	C.wl_display_flush_clients(d.display)
}

func (d *displayClient) close() {
	C.wl_display_destroy_clients(d.display)
	C.wl_display_destroy(d.display)
}
