package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE -D_GNU_SOURCE

#include <stdint.h>
#include <sys/timerfd.h>
#include <time.h>
#include <unistd.h>
#include <wayland-server-core.h>
#include <wlr/types/wlr_compositor.h>
#include <wlr/types/wlr_output.h>
#include <wlr/types/wlr_subcompositor.h>

bool sysc_pacing_create(struct wl_display *, uintptr_t, int, struct wl_event_source **);

static int64_t sysc_pacing_now(void) {
	struct timespec now;
	clock_gettime(CLOCK_MONOTONIC, &now);
	return now.tv_sec * INT64_C(1000000000) + now.tv_nsec;
}

static int64_t sysc_pacing_presented(void *event) {
	struct timespec when = ((struct wlr_output_event_present *)event)->when;
	return when.tv_sec * INT64_C(1000000000) + when.tv_nsec;
}

static int sysc_pacing_timer_open(void) {
	return timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
}

// at 0 stops it.
static void sysc_pacing_timer_set(int fd, int64_t at) {
	struct itimerspec spec = {.it_value = {at / 1000000000, at % 1000000000}};
	timerfd_settime(fd, TFD_TIMER_ABSTIME, &spec, NULL);
}

// The output whose repaints answer the surface's frame callbacks, as in
// wlroots: the fastest that shows it.
static struct wlr_output *sysc_pacing_output(struct wlr_surface *surface) {
	struct wlr_output *fastest = NULL;
	struct wlr_surface_output *shown;
	wl_list_for_each(shown, &surface->current_outputs, link) {
		if (!shown->WLR_PRIVATE.suspended && shown->output->enabled &&
				(fastest == NULL || shown->output->refresh > fastest->refresh)) {
			fastest = shown->output;
		}
	}
	return fastest;
}

// A synchronized subsurface shows with its parent, whatever it asks for.
static bool sysc_pacing_synchronized(struct wlr_surface *surface) {
	struct wlr_subsurface *sub;
	while ((sub = wlr_subsurface_try_from_wlr_surface(surface)) != NULL) {
		if (sub->synchronized) {
			return true;
		}
		surface = sub->parent;
	}
	return false;
}
*/
import "C"

import (
	"errors"
	"runtime/cgo"
	"slices"
	"time"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/perf"
)

// fifo-v1 and commit-timing-v1 let a client queue frames: each shows for at
// least one refresh, and not before its timestamp. wlroots 0.20 has neither.

// pacedSurface is a surface with a fifo or a timer.
type pacedSurface struct {
	surface *C.struct_wlr_surface // nil once destroyed
	objects [2]bool               // which of the two it has now
	// What the client asked of its next commit.
	set, wait bool
	timestamp time.Duration
	queue     frameQueue
	listeners []*Listener
}

// pacingObject is one wp_fifo_v1 or wp_commit_timer_v1.
type pacingObject struct {
	c       *Compositor
	surface *pacedSurface
	kind    int
}

// timedCommit is a commit held back until its time.
type timedCommit struct {
	surface      *pacedSurface
	seq          uint32
	target, draw time.Duration
}

type pacing struct {
	handle   cgo.Handle
	surfaces map[unsafe.Pointer]*pacedSurface
	timed    []timedCommit
	timer    C.int
	source   *C.struct_wl_event_source
	shown    map[unsafe.Pointer]time.Duration // when each output last showed a frame
	drawn    map[unsafe.Pointer]drawnFrame    // what each output has yet to show
	late     map[unsafe.Pointer]*lateOutput   // the outputs with late-drawing
}

func (c *Compositor) createPacing() error {
	c.pacing = pacing{surfaces: map[unsafe.Pointer]*pacedSurface{}, shown: map[unsafe.Pointer]time.Duration{},
		drawn: map[unsafe.Pointer]drawnFrame{}, late: map[unsafe.Pointer]*lateOutput{}, timer: C.sysc_pacing_timer_open()}
	if c.pacing.timer < 0 {
		return errors.New("the frame timer could not be created")
	}
	c.pacing.handle = cgo.NewHandle(c)
	if !bool(C.sysc_pacing_create(c.display, C.uintptr_t(c.pacing.handle), c.pacing.timer, &c.pacing.source)) {
		return errors.New("wp_fifo_manager_v1 or wp_commit_timing_manager_v1 global create failed")
	}
	return nil
}

// stopPacing runs before the display goes, destroyPacing after its clients have.
func (c *Compositor) stopPacing() {
	if c.pacing.source != nil {
		C.wl_event_source_remove(c.pacing.source)
		c.pacing.source = nil
	}
}

func (c *Compositor) destroyPacing() {
	if c.pacing.handle != 0 {
		c.pacing.handle.Delete()
		c.pacing.handle = 0
		C.close(c.pacing.timer)
	}
}

func pacingNow() time.Duration { return time.Duration(C.sysc_pacing_now()) }

//export sysc_pacing_new
func sysc_pacing_new(compositor C.uintptr_t, resource *C.struct_wl_resource, kind C.int) C.uintptr_t {
	c := cgo.Handle(compositor).Value().(*Compositor)
	surface := C.wlr_surface_from_resource(resource)
	paced := c.pacing.surfaces[unsafe.Pointer(surface)]
	if paced == nil {
		paced = c.paceSurface(surface)
	}
	if paced.objects[kind] {
		return 0
	}
	paced.objects[kind] = true
	return C.uintptr_t(cgo.NewHandle(&pacingObject{c, paced, int(kind)}))
}

// sysc_pacing_gone: what the object already asked for stands.
//
//export sysc_pacing_gone
func sysc_pacing_gone(handle C.uintptr_t) {
	object := cgo.Handle(handle).Value().(*pacingObject)
	object.surface.objects[object.kind] = false
	cgo.Handle(handle).Delete()
}

//export sysc_pacing_barrier
func sysc_pacing_barrier(handle C.uintptr_t, wait C.int) C.int {
	surface := cgo.Handle(handle).Value().(*pacingObject).surface
	if surface.surface == nil {
		return 0 // surface_destroyed
	}
	if wait != 0 {
		surface.wait = true
	} else {
		surface.set = true
	}
	return -1
}

//export sysc_pacing_timestamp
func sysc_pacing_timestamp(handle C.uintptr_t, sec C.uint64_t, nsec C.uint32_t) C.int {
	surface := cgo.Handle(handle).Value().(*pacingObject).surface
	switch {
	case surface.surface == nil:
		return 2 // surface_destroyed
	case nsec >= 1e9:
		return 0 // invalid_timestamp
	case surface.timestamp != 0:
		return 1 // timestamp_exists
	}
	// A time past what a Duration holds is as good as the last it does.
	const last = (1<<63-1)/1_000_000_000 - 1
	surface.timestamp = max(1, time.Duration(min(uint64(sec), last))*time.Second+time.Duration(nsec))
	return -1
}

func (c *Compositor) paceSurface(surface *C.struct_wlr_surface) *pacedSurface {
	paced := &pacedSurface{surface: surface}
	paced.queue.release = func(seq uint32) { C.wlr_surface_unlock_cached(surface, C.uint32_t(seq)) }
	paced.listeners = []*Listener{
		AddListener(unsafe.Pointer(&surface.events.client_commit), func(unsafe.Pointer) { c.queueCommit(paced) }),
		AddListener(unsafe.Pointer(&surface.events.commit), func(unsafe.Pointer) {
			if paced.queue.applied(uint32(surface.current.seq), bool(surface.mapped), time.Now()) {
				// A commit without damage has to be drawn too to clear it.
				if output := C.sysc_pacing_output(surface); output != nil {
					C.wlr_output_schedule_frame(output)
				}
			}
		}),
		AddListener(unsafe.Pointer(&surface.events.destroy), func(unsafe.Pointer) {
			for _, listener := range paced.listeners {
				c.drop(listener)
			}
			// wlroots drops the commits it held.
			delete(c.pacing.surfaces, unsafe.Pointer(surface))
			c.pacing.timed = slices.DeleteFunc(c.pacing.timed, func(t timedCommit) bool { return t.surface == paced })
			paced.surface, paced.queue = nil, frameQueue{}
		}),
	}
	c.keep(paced.listeners...)
	c.pacing.surfaces[unsafe.Pointer(surface)] = paced
	return paced
}

// queueCommit holds back a commit the client has just made if it has to wait.
func (c *Compositor) queueCommit(paced *pacedSurface) {
	set, wait, target := paced.set, paced.wait, paced.timestamp
	paced.set, paced.wait, paced.timestamp = false, false, 0
	if !set && !wait && target == 0 {
		return
	}
	if bool(C.sysc_pacing_synchronized(paced.surface)) {
		wait, target = false, 0
	}
	seq := uint32(paced.surface.pending.seq)
	if paced.queue.add(seq, set, wait) {
		C.wlr_surface_lock_pending(paced.surface)
	}
	if target == 0 {
		return
	}
	output := unsafe.Pointer(C.sysc_pacing_output(paced.surface))
	if draw := c.screenClock(output).drawAt(target, pacingNow()); draw != 0 {
		C.wlr_surface_lock_pending(paced.surface)
		c.pacing.timed = append(c.pacing.timed, timedCommit{paced, seq, target, draw})
		c.setPacingTimer()
	}
}

func (c *Compositor) screenClock(output unsafe.Pointer) screenClock {
	clock, vrr := c.outputClock(output)
	if vrr {
		return screenClock{}
	}
	return clock
}

// outputClock is the output's clock at its full refresh rate, and whether VRR
// lets it show a frame later than that.
func (c *Compositor) outputClock(pointer unsafe.Pointer) (clock screenClock, vrr bool) {
	output := (*C.struct_wlr_output)(pointer)
	if output == nil || output.refresh <= 0 {
		return screenClock{}, false
	}
	return screenClock{last: c.pacing.shown[pointer], refresh: time.Duration(1e12 / int64(output.refresh))},
		output.adaptive_sync_status == C.WLR_OUTPUT_ADAPTIVE_SYNC_ENABLED
}

func (c *Compositor) framePresented(output, event unsafe.Pointer) {
	present := (*C.struct_wlr_output_event_present)(event)
	if !bool(present.presented) {
		return
	}
	shown := time.Duration(C.sysc_pacing_presented(event))
	c.pacing.shown[output] = shown
	frame, drawn := c.pacing.drawn[output]
	if !drawn || frame.seq != uint32(present.commit_seq) {
		return
	}
	delete(c.pacing.drawn, output)
	if missed, timed := frame.missed(shown); timed {
		c.learnFromFrame(output, frame, missed, uint32(present.flags))
		perf.FrameShown(missed, shown-frame.started)
		if c.frameTimed != nil {
			c.frameTimed(frame, missed, shown-frame.started)
		}
	}
}

func (c *Compositor) setPacingTimer() {
	var first time.Duration
	for _, commit := range c.pacing.timed {
		if first == 0 || commit.draw < first {
			first = commit.draw
		}
	}
	for _, late := range c.pacing.late {
		if late.at != 0 && (first == 0 || late.at < first) {
			first = late.at
		}
	}
	C.sysc_pacing_timer_set(c.pacing.timer, C.int64_t(first))
}

//export sysc_pacing_timer_fired
func sysc_pacing_timer_fired(compositor C.uintptr_t) {
	c := cgo.Handle(compositor).Value().(*Compositor)
	now := pacingNow()
	c.releaseTimed(func(commit timedCommit) bool { return commit.draw <= now })
	c.drawPostponed(now)
	c.setPacingTimer() // also makes the timer unreadable again
}

// releaseTimed lets through the timed commits that are due. Applying one can
// destroy or add others.
func (c *Compositor) releaseTimed(due func(timedCommit) bool) {
	for {
		i := slices.IndexFunc(c.pacing.timed, due)
		if i < 0 {
			return
		}
		commit := c.pacing.timed[i]
		c.pacing.timed = slices.Delete(c.pacing.timed, i, i+1)
		C.wlr_surface_unlock_cached(commit.surface.surface, C.uint32_t(commit.seq))
	}
}

// releaseCommitsDue runs before an output draws, for what it draws now to
// include the commits that are due when it shows.
func (c *Compositor) releaseCommitsDue(output unsafe.Pointer) {
	if len(c.pacing.timed) == 0 {
		return
	}
	limit := c.screenClock(output).next(pacingNow()) + presentSlack
	c.releaseTimed(func(commit timedCommit) bool {
		return commit.target <= limit && unsafe.Pointer(C.sysc_pacing_output(commit.surface.surface)) == output
	})
	c.setPacingTimer()
}

// advanceQueues lets frames through, one or all, on the surfaces that pick
// chooses among those with a barrier.
func (c *Compositor) advanceQueues(advance func(*frameQueue), pick func(*pacedSurface) bool) {
	var picked []*pacedSurface
	for _, paced := range c.pacing.surfaces {
		if paced.queue.barrier && pick(paced) {
			picked = append(picked, paced)
		}
	}
	for _, paced := range picked {
		// Applying a commit for one can destroy another.
		if paced.surface != nil {
			advance(&paced.queue)
		}
	}
}

// clearDrawnBarriers runs after an output draws.
func (c *Compositor) clearDrawnBarriers(output unsafe.Pointer) {
	c.advanceQueues((*frameQueue).drawn, func(paced *pacedSurface) bool {
		return unsafe.Pointer(C.sysc_pacing_output(paced.surface)) == output
	})
}

// skipHiddenFrames runs with the timer that answers the frame callbacks of
// surfaces no output shows. Nobody misses the frames queued there, and one at a
// time would hold up a client with a few of them for seconds. A window with
// offscreen-fps keeps to its own rate.
func (c *Compositor) skipHiddenFrames() {
	now := time.Now()
	c.advanceQueues((*frameQueue).skip, func(paced *pacedSurface) bool {
		if C.sysc_pacing_output(paced.surface) != nil {
			return now.Sub(paced.queue.since) > frameFallbackInterval/2
		}
		view := c.viewForSurface(paced.surface)
		return view == nil || offscreenFPS(view) <= 0
	})
}

// clearWindowBarriers runs where the frame callbacks of one hidden window are
// answered.
func (c *Compositor) clearWindowBarriers(view *toplevelView) {
	c.advanceQueues((*frameQueue).drawn, func(paced *pacedSurface) bool {
		return C.sysc_pacing_output(paced.surface) == nil && c.viewForSurface(paced.surface) == view
	})
}

// clearCopiedBarriers does so for the windows and layer surfaces the overview or
// a workspace switch draws copies of on output.
func (c *Compositor) clearCopiedBarriers(output string) {
	c.advanceQueues((*frameQueue).drawn, func(paced *pacedSurface) bool {
		root := shellSurface(paced.surface)
		return C.sysc_pacing_output(paced.surface) == nil && slices.ContainsFunc(c.overviewProjections, func(p overviewProjection) bool {
			return p.Output == output && (p.view != nil && p.view.toplevel.base.surface == root ||
				p.layer != nil && p.layer.surface.surface == root)
		})
	})
}
