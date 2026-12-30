package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <stdlib.h>
#include <wlr/backend.h>
#include <wlr/backend/headless.h>
#include <wlr/backend/multi.h>
#include <wlr/types/wlr_output.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// virtualOutput is an output with no monitor behind it, for streaming to
// another device. Each has a headless backend of its own, so it is named
// before anyone hears of it and goes with its backend.
type virtualOutput struct {
	backend *C.struct_wlr_backend
	mode    config.OutputMode
}

// CreateVirtualOutput adds an output that behaves as a monitor of that size:
// its output section applies, and its own mode is what the section leaves out.
// Call it on the compositor thread.
func (c *Compositor) CreateVirtualOutput(v bind.VirtualOutput) error {
	if err := v.Validate(); err != nil {
		return err
	}
	for pointer := range c.backendOutputs {
		if outputName(pointer) == v.Name {
			return fmt.Errorf("output %s already exists", v.Name)
		}
	}
	if !bool(C.wlr_backend_is_multi(c.backend)) {
		return errors.New("this session cannot add outputs")
	}
	backend := C.wlr_headless_backend_create(c.loop)
	if backend == nil {
		return errors.New("creating a headless backend failed")
	}
	// The backend announces the output once it starts, by then with its name.
	output := C.wlr_headless_add_output(backend, C.uint(v.Width), C.uint(v.Height))
	if output == nil {
		C.wlr_backend_destroy(backend)
		return errors.New("creating a headless output failed")
	}
	name, description := C.CString(v.Name), C.CString("Virtual output "+v.Name)
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(description))
	C.wlr_output_set_name(output, name)
	C.wlr_output_set_description(output, description)
	refresh := v.Refresh
	if refresh == 0 {
		refresh = 60
	}
	if c.virtualOutputs == nil {
		c.virtualOutputs = map[string]virtualOutput{}
	}
	c.virtualOutputs[v.Name] = virtualOutput{backend: backend,
		mode: config.OutputMode{Width: v.Width, Height: v.Height, Refresh: refresh, Custom: true}}
	if !bool(C.wlr_multi_backend_add(c.backend, backend)) || !bool(C.wlr_backend_start(backend)) {
		delete(c.virtualOutputs, v.Name)
		C.wlr_backend_destroy(backend)
		return errors.New("starting the headless backend failed")
	}
	return nil
}

// RemoveVirtualOutput takes a virtual output away as an unplug does: its
// workspaces go to another output. Call it on the compositor thread.
func (c *Compositor) RemoveVirtualOutput(name string) error {
	v, ok := c.virtualOutputs[name]
	if !ok {
		return fmt.Errorf("no virtual output %s", name)
	}
	delete(c.virtualOutputs, name)
	C.wlr_backend_destroy(v.backend)
	return nil
}

// virtualOutputMode is the mode a virtual output was created with, else nil.
func (c *Compositor) virtualOutputMode(pointer unsafe.Pointer) *config.OutputMode {
	if v, ok := c.virtualOutputs[outputName(pointer)]; ok {
		return &v.mode
	}
	return nil
}

// hasRealOutput reports whether an output in use is more than a virtual one.
func (c *Compositor) hasRealOutput() bool {
	for pointer := range c.sceneOutputs {
		if c.virtualOutputMode(pointer) == nil {
			return true
		}
	}
	return false
}
