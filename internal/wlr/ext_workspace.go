package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE

#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <wlr/types/wlr_ext_workspace_v1.h>
#include <wlr/types/wlr_output.h>

// ext_workspace_handle_v1.workspace_capabilities: activate and assign, as
// Niri offers. wlroots does not install the protocol header.
enum { sysc_ext_workspace_caps = 1 | 8 };

// sysc_ext_workspace_request reads the activate or assign request at index.
// It returns false past the end; other requests leave the workspace NULL.
static bool sysc_ext_workspace_request(struct wlr_ext_workspace_v1_commit_event *event,
		int index, struct wlr_ext_workspace_handle_v1 **workspace,
		struct wlr_ext_workspace_group_handle_v1 **group) {
	*workspace = NULL;
	*group = NULL;
	struct wlr_ext_workspace_v1_request *request;
	wl_list_for_each(request, event->requests, link) {
		if (index-- > 0) {
			continue;
		}
		if (request->type == WLR_EXT_WORKSPACE_V1_REQUEST_ACTIVATE) {
			*workspace = request->activate.workspace;
		} else if (request->type == WLR_EXT_WORKSPACE_V1_REQUEST_ASSIGN &&
				request->assign.group != NULL) {
			*workspace = request->assign.workspace;
			*group = request->assign.group;
		}
		return true;
	}
	return false;
}
*/
import "C"

import (
	"errors"
	"strconv"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

// extWorkspaces mirrors the workspace model in ext-workspace-v1 as Niri does:
// each output is a group, and a workspace's coordinates are 0 and its place
// on the output. Only a named workspace has an id, since ids are meant to
// last across sessions.
type extWorkspaces struct {
	manager    *C.struct_wlr_ext_workspace_manager_v1
	groups     map[string]*C.struct_wlr_ext_workspace_group_handle_v1
	workspaces map[uint64]*extWorkspace
}

type extWorkspace struct {
	handle *C.struct_wlr_ext_workspace_handle_v1
	id     string
	name   string
}

func (c *Compositor) createExtWorkspaces() error {
	manager := C.wlr_ext_workspace_manager_v1_create(c.display, 1)
	if manager == nil {
		return errors.New("wlr_ext_workspace_manager_v1_create failed")
	}
	c.extWorkspaces = &extWorkspaces{
		manager:    manager,
		groups:     map[string]*C.struct_wlr_ext_workspace_group_handle_v1{},
		workspaces: map[uint64]*extWorkspace{},
	}
	c.keep(AddListener(unsafe.Pointer(&manager.events.commit), c.handleExtWorkspaceCommit))
	return nil
}

// syncExtWorkspaces brings the protocol to the model. wlroots sends only what
// changed, and one done for the lot.
func (c *Compositor) syncExtWorkspaces() {
	e := c.extWorkspaces
	if e == nil || c.model == nil {
		return
	}
	outputs := make(map[string]bool, len(c.sceneOutputs))
	for pointer := range c.sceneOutputs {
		name := outputName(pointer)
		outputs[name] = true
		if e.groups[name] == nil {
			group := C.wlr_ext_workspace_group_handle_v1_create(e.manager, 0)
			if group == nil {
				continue
			}
			e.groups[name] = group
		}
		C.wlr_ext_workspace_group_handle_v1_output_enter(e.groups[name], (*C.struct_wlr_output)(pointer))
	}
	workspaces := c.model.Snapshot().Workspaces
	live := make(map[uint64]bool, len(workspaces))
	for _, workspace := range workspaces {
		live[workspace.ID] = true
		e.syncWorkspace(workspace)
	}
	for id, workspace := range e.workspaces {
		if !live[id] {
			C.wlr_ext_workspace_handle_v1_destroy(workspace.handle)
			delete(e.workspaces, id)
		}
	}
	for name, group := range e.groups {
		if !outputs[name] {
			C.wlr_ext_workspace_group_handle_v1_destroy(group)
			delete(e.groups, name)
		}
	}
}

func (e *extWorkspaces) syncWorkspace(snapshot wm.WorkspaceSnapshot) {
	id, name := "", strconv.Itoa(int(snapshot.Index))
	if snapshot.Name != nil {
		id, name = *snapshot.Name, *snapshot.Name
	}
	workspace := e.workspaces[snapshot.ID]
	// An id cannot change once a client has it, so a renamed workspace is
	// announced again.
	if workspace != nil && workspace.id != id {
		C.wlr_ext_workspace_handle_v1_destroy(workspace.handle)
		delete(e.workspaces, snapshot.ID)
		workspace = nil
	}
	if workspace == nil {
		var native *C.char
		if id != "" {
			native = C.CString(id)
			defer C.free(unsafe.Pointer(native))
		}
		handle := C.wlr_ext_workspace_handle_v1_create(e.manager, native, C.sysc_ext_workspace_caps)
		if handle == nil {
			return
		}
		workspace = &extWorkspace{handle: handle, id: id}
		e.workspaces[snapshot.ID] = workspace
	}
	if workspace.name != name {
		native := C.CString(name)
		C.wlr_ext_workspace_handle_v1_set_name(workspace.handle, native)
		C.free(unsafe.Pointer(native))
		workspace.name = name
	}
	coordinates := [2]C.uint32_t{0, C.uint32_t(snapshot.Index) - 1}
	C.wlr_ext_workspace_handle_v1_set_coordinates(workspace.handle, &coordinates[0], 2)
	C.wlr_ext_workspace_handle_v1_set_active(workspace.handle, C.bool(snapshot.IsActive))
	C.wlr_ext_workspace_handle_v1_set_urgent(workspace.handle, C.bool(snapshot.IsUrgent))
	C.wlr_ext_workspace_handle_v1_set_group(workspace.handle, e.groups[snapshot.Output])
}

// handleExtWorkspaceCommit applies a client's requests in Niri's order: every
// move to another output, then the activations. The requests are read first,
// because applying one can destroy the handles the others name.
func (c *Compositor) handleExtWorkspaceCommit(data unsafe.Pointer) {
	event := (*C.struct_wlr_ext_workspace_v1_commit_event)(data)
	type assignment struct {
		workspace uint64
		output    string
	}
	var assignments []assignment
	var activations []uint64
	for i := 0; ; i++ {
		var workspace *C.struct_wlr_ext_workspace_handle_v1
		var group *C.struct_wlr_ext_workspace_group_handle_v1
		if !C.sysc_ext_workspace_request(event, C.int(i), &workspace, &group) {
			break
		}
		id, ok := c.extWorkspaces.workspaceID(workspace)
		if !ok {
			continue
		}
		if group == nil {
			activations = append(activations, id)
			continue
		}
		for output, candidate := range c.extWorkspaces.groups {
			if candidate == group {
				assignments = append(assignments, assignment{id, output})
			}
		}
	}
	for _, move := range assignments {
		c.MoveWorkspaceToOutput(move.workspace, move.output)
	}
	for _, id := range activations {
		// Not FocusWorkspaceID: workspace-auto-back-and-forth is for binds.
		if c.model.FocusWorkspaceID(id) {
			c.applyWorkspaceModel()
			c.activateWorkspaceFocus()
		}
	}
}

func (e *extWorkspaces) workspaceID(handle *C.struct_wlr_ext_workspace_handle_v1) (uint64, bool) {
	for id, workspace := range e.workspaces {
		if handle != nil && workspace.handle == handle {
			return id, true
		}
	}
	return 0, false
}
