package wlr

import (
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

// TestExtWorkspaceFollowsTheModel: a client is told every workspace the model
// has and each change to it, and its activate and assign requests apply when
// it commits. A second client that binds late is told the same.
func TestExtWorkspaceFollowsTheModel(t *testing.T) {
	c := newNestedWith(t, Options{Workspaces: []wm.WorkspaceConfig{{Name: "web"}, {Name: "mail"}}})
	first := c.FocusedOutputName()
	headless, err := addHeadlessTestOutput(c, 640, 480)
	if err != nil {
		t.Fatal(err)
	}
	defer headless.destroy()
	second := ""
	for output := range c.sceneOutputs {
		if name := outputName(output); name != first {
			second = name
		}
	}
	if second == "" {
		t.Fatal("the second output is missing")
	}
	// Niri's mapping: activate and assign are offered, and only a named
	// workspace has an id.
	expected := func() (want []testclient.Workspace) {
		onCompositor(t, c, func() {
			for _, w := range c.model.Snapshot().Workspaces {
				got := testclient.Workspace{
					Name: strconv.Itoa(int(w.Index)), Output: w.Output,
					Y: uint32(w.Index) - 1, Capabilities: 1 | 8,
				}
				if w.Name != nil {
					got.ID, got.Name = *w.Name, *w.Name
				}
				if w.IsActive {
					got.State = 1
				}
				want = append(want, got)
			}
		})
		return want
	}
	runTools(t, c, func(func(string, ...string) *exec.Cmd) {
		client, err := testclient.StartWorkspaceClient(c.SocketName())
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		check := func(step string, client *testclient.WorkspaceClient) {
			t.Helper()
			want := expected()
			got, err := client.Workspaces()
			if err != nil {
				t.Errorf("%s: %v", step, err)
				return
			}
			order := func(a, b testclient.Workspace) int {
				if by := strings.Compare(a.Output, b.Output); by != 0 {
					return by
				}
				return int(a.Y) - int(b.Y)
			}
			slices.SortFunc(want, order)
			slices.SortFunc(got, order)
			if len(want) == 0 || !slices.Equal(got, want) {
				t.Errorf("%s:\n got %+v\nwant %+v", step, got, want)
			}
		}
		where := func(name string) (output string, focused bool) {
			onCompositor(t, c, func() {
				for _, w := range c.model.Snapshot().Workspaces {
					if w.Name != nil && *w.Name == name {
						output, focused = w.Output, w.IsFocused
					}
				}
			})
			return output, focused
		}
		check("at start", client)

		if err := client.Activate("mail"); err != nil {
			t.Error(err)
		}
		check("before the commit", client)
		if _, focused := where("mail"); focused {
			t.Error("activate applied before the commit")
		}
		if err := client.Commit(); err != nil {
			t.Error(err)
		}
		check("activated", client)
		if _, focused := where("mail"); !focused {
			t.Error("activate did not focus the workspace")
		}

		// The move is applied first whatever the request order.
		if err := client.Activate("web"); err != nil {
			t.Error(err)
		}
		if err := client.Assign("web", second); err != nil {
			t.Error(err)
		}
		if err := client.Commit(); err != nil {
			t.Error(err)
		}
		check("moved and activated", client)
		if output, focused := where("web"); output != second || !focused {
			t.Errorf("web is on %q (focused %v), want it focused on %q", output, focused, second)
		}

		onCompositor(t, c, func() {
			for _, w := range c.model.Snapshot().Workspaces {
				if w.Name != nil && *w.Name == "mail" {
					c.model.SetWorkspaceName(w.ID, "post")
				}
			}
			c.applyWorkspaceModel()
		})
		check("renamed", client)

		late, err := testclient.StartWorkspaceClient(c.SocketName())
		if err != nil {
			t.Error(err)
			return
		}
		defer late.Close()
		check("bound late", late)

		onCompositor(t, c, headless.destroy)
		check("output removed", client)
	})
}
