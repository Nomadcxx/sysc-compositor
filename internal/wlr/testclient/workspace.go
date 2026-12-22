package testclient

/*
#cgo pkg-config: wayland-client
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <wayland-client.h>

// ext-workspace-v1, written out by hand like the other protocols here.
static const struct wl_interface sysc_test_ws_group, sysc_test_ws;
static const struct wl_interface *sysc_test_ws_types[] = {
 &sysc_test_ws_group, &sysc_test_ws, &wl_output_interface, NULL,
};
static const struct wl_message sysc_test_ws_manager_requests[] = {{"commit", "", NULL}, {"stop", "", NULL}};
static const struct wl_message sysc_test_ws_manager_events[] = {
 {"workspace_group", "n", sysc_test_ws_types}, {"workspace", "n", sysc_test_ws_types + 1},
 {"done", "", NULL}, {"finished", "", NULL},
};
static const struct wl_interface sysc_test_ws_manager = {
 "ext_workspace_manager_v1", 1, 2, sysc_test_ws_manager_requests, 4, sysc_test_ws_manager_events,
};
static const struct wl_message sysc_test_ws_group_requests[] = {
 {"create_workspace", "s", sysc_test_ws_types + 3}, {"destroy", "", NULL},
};
static const struct wl_message sysc_test_ws_group_events[] = {
 {"capabilities", "u", sysc_test_ws_types + 3},
 {"output_enter", "o", sysc_test_ws_types + 2}, {"output_leave", "o", sysc_test_ws_types + 2},
 {"workspace_enter", "o", sysc_test_ws_types + 1}, {"workspace_leave", "o", sysc_test_ws_types + 1},
 {"removed", "", NULL},
};
static const struct wl_interface sysc_test_ws_group = {
 "ext_workspace_group_handle_v1", 1, 2, sysc_test_ws_group_requests, 6, sysc_test_ws_group_events,
};
static const struct wl_message sysc_test_ws_requests[] = {
 {"destroy", "", NULL}, {"activate", "", NULL}, {"deactivate", "", NULL},
 {"assign", "o", sysc_test_ws_types}, {"remove", "", NULL},
};
static const struct wl_message sysc_test_ws_events[] = {
 {"id", "s", sysc_test_ws_types + 3}, {"name", "s", sysc_test_ws_types + 3},
 {"coordinates", "a", sysc_test_ws_types + 3}, {"state", "u", sysc_test_ws_types + 3},
 {"capabilities", "u", sysc_test_ws_types + 3}, {"removed", "", NULL},
};
static const struct wl_interface sysc_test_ws = {
 "ext_workspace_handle_v1", 1, 5, sysc_test_ws_requests, 6, sysc_test_ws_events,
};

#define SYSC_TEST_WS_MAX 64
struct sysc_test_ws_output { struct wl_output *proxy; char name[64]; };
struct sysc_test_ws_group_state { struct wl_proxy *proxy; struct wl_output *output; };
struct sysc_test_ws_state {
 struct wl_proxy *proxy, *group;
 char id[64], name[64];
 uint32_t x, y, state, capabilities;
};
struct sysc_test_ws_client {
 struct wl_display *display;
 struct wl_proxy *manager;
 struct sysc_test_ws_output outputs[SYSC_TEST_WS_MAX];
 struct sysc_test_ws_group_state groups[SYSC_TEST_WS_MAX];
 struct sysc_test_ws_state workspaces[SYSC_TEST_WS_MAX];
 uint32_t manager_name;
 bool pending, overflow;
};

// Slots with a NULL proxy are free. The value is read before the loop, whose
// index would otherwise hide a caller's variable of the same name.
#define SYSC_TEST_WS_FIND(list, value) ({ \
 void *find_value = (void *)(value); \
 int find_index = -1; \
 for (int slot = 0; slot < SYSC_TEST_WS_MAX; slot++) \
  if ((void *)(list)[slot].proxy == find_value) { find_index = slot; break; } \
 find_index; })

static void sysc_test_ws_output_geometry(void *data, struct wl_output *output, int32_t x, int32_t y,
 int32_t width, int32_t height, int32_t subpixel, const char *make, const char *model, int32_t transform) {}
static void sysc_test_ws_output_mode(void *data, struct wl_output *output, uint32_t flags,
 int32_t width, int32_t height, int32_t refresh) {}
static void sysc_test_ws_output_done(void *data, struct wl_output *output) {}
static void sysc_test_ws_output_scale(void *data, struct wl_output *output, int32_t scale) {}
static void sysc_test_ws_output_name(void *data, struct wl_output *output, const char *name) {
 struct sysc_test_ws_client *client = data;
 int i = SYSC_TEST_WS_FIND(client->outputs, output);
 if (i >= 0) snprintf(client->outputs[i].name, sizeof(client->outputs[i].name), "%s", name);
}
static void sysc_test_ws_output_description(void *data, struct wl_output *output, const char *text) {}
static const struct wl_output_listener sysc_test_ws_output_listener = {
 .geometry = sysc_test_ws_output_geometry, .mode = sysc_test_ws_output_mode,
 .done = sysc_test_ws_output_done, .scale = sysc_test_ws_output_scale,
 .name = sysc_test_ws_output_name, .description = sysc_test_ws_output_description,
};

static void sysc_test_ws_number(void *data, struct wl_proxy *proxy, uint32_t value) {}
static void sysc_test_ws_group_output_enter(void *data, struct wl_proxy *group, struct wl_output *output) {
 struct sysc_test_ws_client *client = data;
 int i = SYSC_TEST_WS_FIND(client->groups, group);
 if (i >= 0) client->groups[i].output = output;
 client->pending = true;
}
static void sysc_test_ws_group_output_leave(void *data, struct wl_proxy *group, struct wl_output *output) {
 struct sysc_test_ws_client *client = data;
 int i = SYSC_TEST_WS_FIND(client->groups, group);
 if (i >= 0) client->groups[i].output = NULL;
 client->pending = true;
}
static void sysc_test_ws_group_enter(void *data, struct wl_proxy *group, struct wl_proxy *workspace) {
 struct sysc_test_ws_client *client = data;
 int i = SYSC_TEST_WS_FIND(client->workspaces, workspace);
 if (i >= 0) client->workspaces[i].group = group;
 client->pending = true;
}
static void sysc_test_ws_group_leave(void *data, struct wl_proxy *group, struct wl_proxy *workspace) {
 struct sysc_test_ws_client *client = data;
 int i = SYSC_TEST_WS_FIND(client->workspaces, workspace);
 if (i >= 0 && client->workspaces[i].group == group) client->workspaces[i].group = NULL;
 client->pending = true;
}
static void sysc_test_ws_group_removed(void *data, struct wl_proxy *group) {
 struct sysc_test_ws_client *client = data;
 int i = SYSC_TEST_WS_FIND(client->groups, group);
 if (i >= 0) memset(&client->groups[i], 0, sizeof(client->groups[i]));
 wl_proxy_marshal_flags(group, 1, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
 client->pending = true;
}
static void (*sysc_test_ws_group_listener[])(void) = {
 (void (*)(void))sysc_test_ws_number, (void (*)(void))sysc_test_ws_group_output_enter,
 (void (*)(void))sysc_test_ws_group_output_leave, (void (*)(void))sysc_test_ws_group_enter,
 (void (*)(void))sysc_test_ws_group_leave, (void (*)(void))sysc_test_ws_group_removed,
};

static struct sysc_test_ws_state *sysc_test_ws_changed(void *data, struct wl_proxy *workspace) {
 static struct sysc_test_ws_state unknown;
 struct sysc_test_ws_client *client = data;
 int i = SYSC_TEST_WS_FIND(client->workspaces, workspace);
 client->pending = true;
 return i >= 0 ? &client->workspaces[i] : &unknown;
}
static void sysc_test_ws_id(void *data, struct wl_proxy *workspace, const char *id) {
 struct sysc_test_ws_state *state = sysc_test_ws_changed(data, workspace);
 snprintf(state->id, sizeof(state->id), "%s", id);
}
static void sysc_test_ws_name(void *data, struct wl_proxy *workspace, const char *name) {
 struct sysc_test_ws_state *state = sysc_test_ws_changed(data, workspace);
 snprintf(state->name, sizeof(state->name), "%s", name);
}
static void sysc_test_ws_coordinates(void *data, struct wl_proxy *workspace, struct wl_array *array) {
 struct sysc_test_ws_state *state = sysc_test_ws_changed(data, workspace);
 if (array->size == 2 * sizeof(uint32_t)) {
  state->x = ((uint32_t *)array->data)[0];
  state->y = ((uint32_t *)array->data)[1];
 }
}
static void sysc_test_ws_set_state(void *data, struct wl_proxy *workspace, uint32_t value) {
 sysc_test_ws_changed(data, workspace)->state = value;
}
static void sysc_test_ws_capabilities(void *data, struct wl_proxy *workspace, uint32_t value) {
 sysc_test_ws_changed(data, workspace)->capabilities = value;
}
static void sysc_test_ws_removed(void *data, struct wl_proxy *workspace) {
 struct sysc_test_ws_state *state = sysc_test_ws_changed(data, workspace);
 memset(state, 0, sizeof(*state));
 wl_proxy_marshal_flags(workspace, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
}
static void (*sysc_test_ws_listener[])(void) = {
 (void (*)(void))sysc_test_ws_id, (void (*)(void))sysc_test_ws_name,
 (void (*)(void))sysc_test_ws_coordinates, (void (*)(void))sysc_test_ws_set_state,
 (void (*)(void))sysc_test_ws_capabilities, (void (*)(void))sysc_test_ws_removed,
};

static void sysc_test_ws_manager_group(void *data, struct wl_proxy *manager, struct wl_proxy *group) {
 struct sysc_test_ws_client *client = data;
 int i = SYSC_TEST_WS_FIND(client->groups, NULL);
 if (i < 0) { client->overflow = true; return; }
 client->groups[i].proxy = group;
 wl_proxy_add_listener(group, sysc_test_ws_group_listener, client);
 client->pending = true;
}
static void sysc_test_ws_manager_workspace(void *data, struct wl_proxy *manager, struct wl_proxy *workspace) {
 struct sysc_test_ws_client *client = data;
 int i = SYSC_TEST_WS_FIND(client->workspaces, NULL);
 if (i < 0) { client->overflow = true; return; }
 client->workspaces[i].proxy = workspace;
 wl_proxy_add_listener(workspace, sysc_test_ws_listener, client);
 client->pending = true;
}
static void sysc_test_ws_manager_done(void *data, struct wl_proxy *manager) {
 ((struct sysc_test_ws_client *)data)->pending = false;
}
static void sysc_test_ws_manager_finished(void *data, struct wl_proxy *manager) {}
static void (*sysc_test_ws_manager_listener[])(void) = {
 (void (*)(void))sysc_test_ws_manager_group, (void (*)(void))sysc_test_ws_manager_workspace,
 (void (*)(void))sysc_test_ws_manager_done, (void (*)(void))sysc_test_ws_manager_finished,
};

static void sysc_test_ws_global(void *data, struct wl_registry *registry,
 uint32_t name, const char *interface, uint32_t version) {
 struct sysc_test_ws_client *client = data;
 if (strcmp(interface, "ext_workspace_manager_v1") == 0) client->manager_name = name;
 if (strcmp(interface, "wl_output") != 0 || version < 4) return;
 int i = SYSC_TEST_WS_FIND(client->outputs, NULL);
 if (i < 0) { client->overflow = true; return; }
 client->outputs[i].proxy = wl_registry_bind(registry, name, &wl_output_interface, 4);
 wl_output_add_listener(client->outputs[i].proxy, &sysc_test_ws_output_listener, client);
}
static void sysc_test_ws_global_remove(void *data, struct wl_registry *registry, uint32_t name) {}
static const struct wl_registry_listener sysc_test_ws_registry_listener = {
 sysc_test_ws_global, sysc_test_ws_global_remove,
};
static void sysc_test_ws_close(struct sysc_test_ws_client *client) {
 wl_display_disconnect(client->display);
 free(client);
}
// The outputs are bound before the manager, so each group can name its own.
static struct sysc_test_ws_client *sysc_test_ws_start(const char *socket) {
 struct sysc_test_ws_client *client = calloc(1, sizeof(*client));
 if (client == NULL) return NULL;
 client->display = wl_display_connect(socket);
 if (client->display == NULL) { free(client); return NULL; }
 struct wl_registry *registry = wl_display_get_registry(client->display);
 wl_registry_add_listener(registry, &sysc_test_ws_registry_listener, client);
 if (wl_display_roundtrip(client->display) >= 0 && client->manager_name != 0) {
  client->manager = wl_registry_bind(registry, client->manager_name, &sysc_test_ws_manager, 1);
  wl_proxy_add_listener(client->manager, sysc_test_ws_manager_listener, client);
  if (wl_display_roundtrip(client->display) >= 0) return client;
 }
 sysc_test_ws_close(client);
 return NULL;
}
static const char *sysc_test_ws_output_of(struct sysc_test_ws_client *client, struct wl_proxy *group) {
 int i = group == NULL ? -1 : SYSC_TEST_WS_FIND(client->groups, group);
 if (i < 0 || client->groups[i].output == NULL) return "";
 i = SYSC_TEST_WS_FIND(client->outputs, client->groups[i].output);
 return i < 0 ? "" : client->outputs[i].name;
}
static bool sysc_test_ws_activate(struct sysc_test_ws_client *client, const char *name) {
 for (int i = 0; i < SYSC_TEST_WS_MAX; i++) {
  struct sysc_test_ws_state *workspace = &client->workspaces[i];
  if (workspace->proxy == NULL || strcmp(workspace->name, name) != 0) continue;
  wl_proxy_marshal_flags(workspace->proxy, 1, NULL, 1, 0);
  return true;
 }
 return false;
}
static bool sysc_test_ws_assign(struct sysc_test_ws_client *client, const char *name, const char *output) {
 for (int i = 0; i < SYSC_TEST_WS_MAX; i++) {
  struct sysc_test_ws_state *workspace = &client->workspaces[i];
  if (workspace->proxy == NULL || strcmp(workspace->name, name) != 0) continue;
  for (int j = 0; j < SYSC_TEST_WS_MAX; j++) {
   struct wl_proxy *group = client->groups[j].proxy;
   if (group == NULL || strcmp(sysc_test_ws_output_of(client, group), output) != 0) continue;
   wl_proxy_marshal_flags(workspace->proxy, 3, NULL, 1, 0, group);
   return true;
  }
 }
 return false;
}
static int sysc_test_ws_commit(struct sysc_test_ws_client *client) {
 wl_proxy_marshal_flags(client->manager, 0, NULL, 1, 0);
 return wl_display_roundtrip(client->display);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"time"
	"unsafe"
)

// Workspace is what a client was told about one workspace. Output is empty
// while the workspace is in no group.
type Workspace struct {
	ID, Name, Output          string
	X, Y, State, Capabilities uint32
}

// WorkspaceClient follows ext-workspace-v1. It is driven from one goroutine.
type WorkspaceClient struct {
	native *C.struct_sysc_test_ws_client
}

func StartWorkspaceClient(socket string) (*WorkspaceClient, error) {
	name := C.CString(socket)
	defer C.free(unsafe.Pointer(name))
	client := C.sysc_test_ws_start(name)
	if client == nil {
		return nil, errors.New("ext-workspace manager unavailable")
	}
	return &WorkspaceClient{client}, nil
}

// Workspaces returns every workspace once the compositor has sent a done for
// all the changes it announced.
func (c *WorkspaceClient) Workspaces() ([]Workspace, error) {
	for deadline := time.Now().Add(2 * time.Second); ; {
		if C.wl_display_roundtrip(c.native.display) < 0 {
			return nil, errors.New("ext-workspace connection failed")
		}
		if !c.native.pending {
			break
		}
		if time.Now().After(deadline) {
			return nil, errors.New("workspace changes were not followed by done")
		}
	}
	if c.native.overflow {
		return nil, errors.New("too many workspaces, groups or outputs for this client")
	}
	var workspaces []Workspace
	for i := range c.native.workspaces {
		w := &c.native.workspaces[i]
		if w.proxy == nil {
			continue
		}
		workspaces = append(workspaces, Workspace{
			ID: C.GoString(&w.id[0]), Name: C.GoString(&w.name[0]),
			Output: C.GoString(C.sysc_test_ws_output_of(c.native, w.group)),
			X:      uint32(w.x), Y: uint32(w.y), State: uint32(w.state), Capabilities: uint32(w.capabilities),
		})
	}
	return workspaces, nil
}

// Activate asks for the named workspace on the next Commit.
func (c *WorkspaceClient) Activate(name string) error {
	native := C.CString(name)
	defer C.free(unsafe.Pointer(native))
	if !C.sysc_test_ws_activate(c.native, native) {
		return fmt.Errorf("no workspace %q", name)
	}
	return nil
}

// Assign asks to move the named workspace to output on the next Commit.
func (c *WorkspaceClient) Assign(name, output string) error {
	native, target := C.CString(name), C.CString(output)
	defer C.free(unsafe.Pointer(native))
	defer C.free(unsafe.Pointer(target))
	if !C.sysc_test_ws_assign(c.native, native, target) {
		return fmt.Errorf("no workspace %q or no group for %q", name, output)
	}
	return nil
}

// Commit sends the requests and returns once the compositor has applied them.
func (c *WorkspaceClient) Commit() error {
	if C.sysc_test_ws_commit(c.native) < 0 {
		return errors.New("ext-workspace connection failed")
	}
	return nil
}

func (c *WorkspaceClient) Close() { C.sysc_test_ws_close(c.native) }
