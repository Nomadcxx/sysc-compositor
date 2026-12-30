package wlr

import (
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// TestPlainCommitPostsNothing: a window that only draws, with nothing
// recording, does not send the compositor round its event loop again, and a
// screenshot client still learns that the screen changed.
func TestPlainCommitPostsNothing(t *testing.T) {
	c := newNested(t)
	withFocusedClient(t, c, func(client *testclient.ToplevelClient) error {
		var posts, generation uint64
		onCompositor(t, c, func() { posts, generation = c.post.count, c.capture.generation })
		const commits = 20
		for range commits {
			if err := client.CommitBuffer(); err != nil {
				return err
			}
		}
		onCompositor(t, c, func() {
			// One is this function's own.
			if got := c.post.count - posts - 1; got > commits/4 {
				t.Errorf("%d commits made %d posts", commits, got)
			}
			if c.capture.generation == generation {
				t.Error("the captures were not told")
			}
		})
		return nil
	})
}
