package server

import (
	"errors"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/Nomadcxx/sysc-compositor/internal/ipc"
)

// TestVirtualOutputReplyFollowsTheResult: a script that creates an output
// learns whether it is there before it goes on.
func TestVirtualOutputReplyFollowsTheResult(t *testing.T) {
	var got []ipc.Action
	var result error
	h := niriHandler{virtualOutput: func(a ipc.Action) error { got = append(got, a); return result }}
	send := func(line string) ipc.Reply {
		t.Helper()
		request, err := ipc.DecodeRequest([]byte(line))
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		reply, after := h.handle(request)
		if after != nil {
			t.Fatalf("%s replied before it was done", line)
		}
		return reply
	}
	if reply := send(`{"Action":{"CreateVirtualOutput":{"name":"TV","width":1920,"height":1080,"refresh":null}}}`); string(reply.Ok) != string(ipc.Handled) {
		t.Fatalf("create reply = %+v", reply)
	}
	if want := (bind.VirtualOutput{Name: "TV", Width: 1920, Height: 1080}); got[0].VirtualOutput != want {
		t.Fatalf("create = %+v, want %+v", got[0].VirtualOutput, want)
	}
	result = errors.New("no virtual output TV")
	if reply := send(`{"Action":{"RemoveVirtualOutput":{"name":"TV"}}}`); reply.Err != "no virtual output TV" {
		t.Fatalf("remove reply = %+v", reply)
	}
	for _, line := range []string{
		`{"Action":{"CreateVirtualOutput":{"name":"TV","width":0,"height":1080,"refresh":null}}}`,
		`{"Action":{"CreateVirtualOutput":{"width":1920,"height":1080}}}`, `{"Action":{"RemoveVirtualOutput":{}}}`,
	} {
		if _, err := ipc.DecodeRequest([]byte(line)); err == nil {
			t.Errorf("%s was accepted", line)
		}
	}
}
