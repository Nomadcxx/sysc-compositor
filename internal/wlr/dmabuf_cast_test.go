package wlr

import (
	"fmt"
	"image"
	"os/exec"
	"testing"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/ipc"
	"github.com/Nomadcxx/sysc-compositor/internal/wlr/testclient"
)

// castHarness runs fn with a private PipeWire daemon connected as the server
// connects it.
func castHarness(t *testing.T, opts Options, fn func(c *Compositor, cast func(CastOptions) uint32)) {
	t.Helper()
	dir, pwConfig := privatePipeWireDir(t)
	c := newNestedWith(t, opts)
	runTools(t, c, func(tool func(string, ...string) *exec.Cmd) {
		daemon, _, _, ok := startPrivatePipeWire(t, c, tool, dir, pwConfig)
		if daemon != nil {
			defer func() { _ = daemon.Process.Kill(); _ = daemon.Wait() }()
		}
		if !ok {
			return
		}
		defer onCompositor(t, c, func() { c.stopPipeWire() })
		fn(c, func(options CastOptions) uint32 {
			t.Helper()
			nodes := make(chan uint32, 1)
			options.NodeAdded = func(node uint32) { nodes <- node }
			onCompositor(t, c, func() {
				if err := c.StartCast(options); err != nil {
					t.Error(err)
				}
			})
			select {
			case node := <-nodes:
				return node
			case <-time.After(3 * time.Second):
				t.Fatal("the cast published no node")
				return 0
			}
		})
	})
}

// castFrame is the first frame of this size drawn from now on.
func castFrame(t *testing.T, c *Compositor, stream uint64, consumer *testclient.PipeWireReceiver, w, h int) testclient.PipeWireFrame {
	t.Helper()
	var sequence uint64
	onCompositor(t, c, func() { sequence = uint64(c.casts[stream].stream.native.sequence) })
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		frame, err := consumer.NextFrame(3 * time.Second)
		if err != nil {
			t.Fatal(err)
		}
		// One frame may have been in the GPU's hands already.
		if frame.Sequence > sequence && frame.Width == w && frame.Height == h {
			return frame
		}
	}
	t.Fatalf("stream %d sent no %dx%d frame", stream, w, h)
	return testclient.PipeWireFrame{}
}

// sameCastPixels allows for rounding between the GPU and the readback.
func sameCastPixels(t *testing.T, name string, dmabuf, memfd testclient.PipeWireFrame) {
	t.Helper()
	if !dmabuf.DMABuf || memfd.DMABuf {
		t.Errorf("%s: DMA-BUF consumer got DMA-BUF %v, MemFd consumer got DMA-BUF %v", name, dmabuf.DMABuf, memfd.DMABuf)
		return
	}
	different := 0
	for i := range memfd.Pixels {
		if d := int(dmabuf.Pixels[i]) - int(memfd.Pixels[i]); d > 2 || d < -2 {
			if different++; different == 1 {
				at := image.Pt(i/4%memfd.Width, i/4/memfd.Width)
				t.Errorf("%s: at %v DMA-BUF %v, MemFd %v", name, at, dmabuf.Pixels[i/4*4:i/4*4+4], memfd.Pixels[i/4*4:i/4*4+4])
			}
		}
	}
	if different > 0 {
		t.Errorf("%s: %d of %d channels differ", name, different, len(memfd.Pixels))
	}
}

// TestDMABufCastsMatchMemFd: an output and a window reach a DMA-BUF consumer
// with the pixels a MemFd consumer of the same target gets, on a turned
// output, with the pointer drawn in, after a resize and while locked.
func TestDMABufCastsMatchMemFd(t *testing.T) {
	castHarness(t, Options{Animations: config.Animations{Off: true}}, func(c *Compositor, cast func(CastOptions) uint32) {
		window, err := testclient.StartToplevelClient(c.SocketName(), time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		defer window.Close()
		if err := window.Paint(0xff3498db, 200, 150); err != nil {
			t.Fatal(err)
		}
		var id uint64
		var name string
		var pointer *fakePointer
		var marks []unsafe.Pointer
		defer onCompositor(t, c, func() {
			for _, mark := range marks {
				sceneFXNodeDestroy(mark)
			}
			pointer.remove()
		})
		onCompositor(t, c, func() {
			for _, view := range c.views {
				id = view.id
			}
			name = c.FocusedOutputName()
			pointer = c.addFakePointer()
			box := c.outputLayoutBox(c.outputByName(name))
			// Different marks near the corners tell every transform apart.
			for i, colour := range [][4]float32{{1, 0, 0, 1}, {0, 1, 0, 1}, {0, 0, 1, 1}} {
				mark := sceneFXCreateRect(unsafe.Pointer(&c.scene.tree), 40+20*i, 30, colour)
				sceneFXNodeSetPosition(mark, box.Min.X+[]int{0, 200, 0}[i], box.Min.Y+[]int{0, 0, 200}[i])
				marks = append(marks, mark)
			}
			pointer.moveTo(float64(box.Min.X+120), float64(box.Min.Y+120))
			c.showDefaultImage()
		})
		pair := func(first uint64, target ipc.CastTarget) (dmabuf, memfd *testclient.PipeWireReceiver) {
			t.Helper()
			for i, consumer := range []**testclient.PipeWireReceiver{&dmabuf, &memfd} {
				stream := first + uint64(i)
				node := cast(CastOptions{SessionID: stream, StreamID: stream, Target: target, CursorMode: 1})
				var err error
				if i == 0 {
					*consumer, err = testclient.NewDMABufPipeWireReceiver(node, 640, 480, testclient.ModifierLinear, testclient.ModifierInvalid)
				} else {
					*consumer, err = testclient.NewPipeWireReceiver(node, 640, 480)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			return dmabuf, memfd
		}
		compare := func(label string, first uint64, dmabuf, memfd *testclient.PipeWireReceiver) testclient.PipeWireFrame {
			t.Helper()
			var w, h int
			onCompositor(t, c, func() { w, h, _, _, _, _ = c.casts[first].target() })
			frame := castFrame(t, c, first, dmabuf, w, h)
			sameCastPixels(t, label, frame, castFrame(t, c, first+1, memfd, w, h))
			return frame
		}

		screenGPU, screenShared := pair(1, ipc.CastTarget{Output: &name})
		defer screenGPU.Close()
		defer screenShared.Close()
		for _, transform := range []config.Transform{config.TransformNormal, config.Transform90, config.TransformFlipped90, config.TransformFlipped270} {
			onCompositor(t, c, func() {
				if err := c.Reconfigure(Options{Animations: config.Animations{Off: true}, Outputs: []config.OutputConfig{{Name: name, Transform: transform}}}); err != nil {
					t.Error(err)
				}
				// A new layout may move the pointer: put it on this output again.
				box := c.outputLayoutBox(c.outputByName(name))
				pointer.moveTo(float64(box.Min.X+120), float64(box.Min.Y+120))
				c.showDefaultImage()
			})
			frame := compare(fmt.Sprintf("output transform %v", transform), 1, screenGPU, screenShared)
			if got := [4]byte(frame.Pixels[:4]); got != [4]byte{255, 0, 0, 255} {
				t.Errorf("transform %v: the top left corner is %v, want red", transform, got)
			}
		}

		windowGPU, windowShared := pair(3, ipc.CastTarget{WindowID: &id})
		defer windowGPU.Close()
		defer windowShared.Close()
		compare("window", 3, windowGPU, windowShared)
		if err := window.Paint(0xffdb9834, 240, 180); err != nil {
			t.Fatal(err)
		}
		frame := compare("resized window", 3, windowGPU, windowShared)
		if got := [4]byte(frame.Pixels[len(frame.Pixels)-4:]); got != [4]byte{0xdb, 0x98, 0x34, 255} {
			t.Errorf("the resized window's last pixel is %v", got)
		}
		onCompositor(t, c, func() { c.setSessionLocked(true) })
		frame = compare("locked window", 3, windowGPU, windowShared)
		if got := [4]byte(frame.Pixels[:4]); got != [4]byte{0, 0, 0, 255} {
			t.Errorf("a locked session leaked %v", got)
		}
		onCompositor(t, c, func() { c.setSessionLocked(false) })
	})
}

// TestDMABufCastNegotiation: force-pipewire-invalid-modifier leaves only the
// implicit modifier on offer, and a consumer with no modifier in common gets
// MemFd frames.
func TestDMABufCastNegotiation(t *testing.T) {
	const unknown = uint64(0xfe)<<56 | 0x123456
	castHarness(t, Options{Debug: config.Debug{ForcePipeWireInvalidModifier: true}}, func(c *Compositor, cast func(CastOptions) uint32) {
		var name string
		var w, h int
		onCompositor(t, c, func() { name = c.FocusedOutputName() })
		for i, tc := range []struct {
			modifiers []uint64
			dmabuf    bool
		}{
			{[]uint64{testclient.ModifierLinear, testclient.ModifierInvalid}, true},
			{[]uint64{testclient.ModifierLinear}, false},
			{[]uint64{unknown}, false},
		} {
			stream := uint64(i + 1)
			node := cast(CastOptions{SessionID: stream, StreamID: stream, Target: ipc.CastTarget{Output: &name}})
			onCompositor(t, c, func() { w, h, _, _, _, _ = c.casts[stream].target() })
			consumer, err := testclient.NewDMABufPipeWireReceiver(node, 640, 480, tc.modifiers...)
			if err != nil {
				t.Fatal(err)
			}
			if frame := castFrame(t, c, stream, consumer, w, h); frame.DMABuf != tc.dmabuf {
				t.Errorf("modifiers %x: DMA-BUF %v, want %v", tc.modifiers, frame.DMABuf, tc.dmabuf)
			}
			consumer.Close()
			onCompositor(t, c, func() { c.StopCast(stream) })
		}
	})
}
