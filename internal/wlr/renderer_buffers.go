package wlr

/*
#cgo pkg-config: wlroots-0.20 wayland-server
#cgo CFLAGS: -DWLR_USE_UNSTABLE
#include <wlr/types/wlr_compositor.h>
#include <wlr/types/wlr_buffer.h>
*/
import "C"

import (
	"time"
	"unsafe"
)

const (
	// A surface streams once this many commits followed each other closely.
	rendererStreamCommits = 8
	rendererStreamGap     = 100 * time.Millisecond
	// rendererQuiet is how long a stream has to rest before its last frame is
	// read back from the renderer.
	rendererQuiet = 250 * time.Millisecond
)

// commitPace tells a stream of commits from an occasional one.
type commitPace struct {
	last time.Time
	fast int
}

func (p *commitPace) streaming(now time.Time) bool {
	if !p.last.IsZero() && now.Sub(p.last) < rendererStreamGap {
		p.fast++
	} else {
		p.fast = 0
	}
	p.last = now
	return p.fast >= rendererStreamCommits
}

type rendererBuffer struct {
	pixels  *C.struct_wlr_buffer
	destroy *Listener
}

type rendererSurface struct {
	pending map[uint32]*C.struct_wlr_buffer
	// backup holds the surface's newest submitted SHM contents. Each commit
	// patches in only its damage, as wlroots does for the client texture.
	backup *C.struct_wlr_buffer
	pace   commitPace
	// stale: a stream's commits were left out of backup, and refreshBackup
	// will read the last one back. A renderer lost before that shows the
	// frame from before the stream until the client commits again.
	stale                    bool
	commit, applied, destroy *Listener
}

// Preserve submitted SHM contents, including cached subsurface commits, before
// wlroots uploads them and releases the client's buffer. Its client-buffer
// cache may reuse a texture without updating its weak source pointer.
//
// Every holder of a pixel buffer takes a lock and releases it with unlock. A
// cached commit shares the surface's backup, so recovery may restore pixels a
// queued commit already sent, which is no older than what that commit shows.
func (c *Compositor) watchRendererBuffers() {
	c.rendererBuffers = map[*C.struct_wlr_client_buffer]*rendererBuffer{}
	c.rendererSurfaces = map[*C.struct_wlr_surface]*rendererSurface{}
	c.keep(AddListener(unsafe.Pointer(&c.comp.events.new_surface), func(data unsafe.Pointer) {
		surface := (*C.struct_wlr_surface)(data)
		watch := &rendererSurface{pending: map[uint32]*C.struct_wlr_buffer{}}
		c.rendererSurfaces[surface] = watch
		watch.commit = AddListener(unsafe.Pointer(&surface.events.client_commit), func(unsafe.Pointer) {
			if surface.pending.committed&C.WLR_SURFACE_STATE_BUFFER == 0 || surface.pending.buffer == nil {
				return
			}
			// A buffer the CPU cannot read has no backup to refresh.
			if watch.pace.streaming(time.Now()) && watch.backup != nil && !watch.stale {
				watch.stale = true
				c.scheduleBackupRefresh(surface, watch, rendererQuiet)
			}
			if watch.stale && watch.backup != nil && backupMatches(watch.backup, surface.pending.buffer) {
				// The texture has these pixels; copying them too would double
				// the cost of every frame.
			} else if c.rendererCopies++; watch.backup == nil || !patchBufferPixels(watch.backup, unsafe.Pointer(surface)) {
				if watch.backup != nil {
					C.wlr_buffer_unlock(watch.backup)
					watch.backup = nil
				}
				if copied := copyBufferPixels(surface.pending.buffer); copied != nil {
					watch.backup = C.wlr_buffer_lock(copied)
					C.wlr_buffer_drop(copied)
				}
			}
			var pixels *C.struct_wlr_buffer
			if watch.backup != nil {
				pixels = C.wlr_buffer_lock(watch.backup)
			}
			if old := watch.pending[uint32(surface.pending.seq)]; old != nil {
				C.wlr_buffer_unlock(old)
			}
			watch.pending[uint32(surface.pending.seq)] = pixels
		})
		watch.applied = AddListener(unsafe.Pointer(&surface.events.commit), func(unsafe.Pointer) {
			seq := uint32(surface.current.seq)
			pixels, present := watch.pending[seq]
			if !present {
				return
			}
			delete(watch.pending, seq)
			client := surface.buffer
			if pixels == nil {
				if backup := c.rendererBuffers[client]; backup != nil {
					C.wlr_buffer_unlock(backup.pixels)
					c.drop(backup.destroy)
					delete(c.rendererBuffers, client)
				}
				return
			}
			if client == nil {
				if pixels != nil {
					C.wlr_buffer_unlock(pixels)
				}
				return
			}
			if backup := c.rendererBuffers[client]; backup != nil {
				C.wlr_buffer_unlock(backup.pixels)
				backup.pixels = pixels
				return
			}
			backup := &rendererBuffer{pixels: pixels}
			backup.destroy = AddListener(unsafe.Pointer(&client.base.events.destroy), func(unsafe.Pointer) {
				C.wlr_buffer_unlock(backup.pixels)
				delete(c.rendererBuffers, client)
				c.drop(backup.destroy)
			})
			c.rendererBuffers[client] = backup
			c.keep(backup.destroy)
		})
		watch.destroy = AddListener(unsafe.Pointer(&surface.events.destroy), func(unsafe.Pointer) {
			watch.release()
			delete(c.rendererSurfaces, surface)
			c.drop(watch.commit)
			c.drop(watch.applied)
			c.drop(watch.destroy)
		})
		c.keep(watch.commit, watch.applied, watch.destroy)
	}))
}

// scheduleBackupRefresh reads a stream's last frame back after it rested for
// rendererQuiet. One timer runs per stream, not one per commit.
func (c *Compositor) scheduleBackupRefresh(surface *C.struct_wlr_surface, watch *rendererSurface, wait time.Duration) {
	time.AfterFunc(wait, func() {
		_ = c.Post(func() {
			if c.rendererSurfaces[surface] != watch {
				return // the surface is gone
			}
			if rest := rendererQuiet - time.Since(watch.pace.last); rest > 0 {
				c.scheduleBackupRefresh(surface, watch, rest)
				return
			}
			if len(watch.pending) != 0 { // a cached commit is not in the texture yet
				c.scheduleBackupRefresh(surface, watch, rendererQuiet)
				return
			}
			if watch.backup != nil && surface.buffer != nil {
				readBufferPixels(watch.backup, surface.buffer.texture)
			}
			watch.stale = false
		})
	})
}

func (c *Compositor) finishRendererBuffers() {
	for _, backup := range c.rendererBuffers {
		C.wlr_buffer_unlock(backup.pixels)
		c.drop(backup.destroy)
	}
	for _, watch := range c.rendererSurfaces {
		watch.release()
		c.drop(watch.commit)
		c.drop(watch.applied)
		c.drop(watch.destroy)
	}
	c.rendererBuffers = nil
	c.rendererSurfaces = nil
}

func (watch *rendererSurface) release() {
	for _, pixels := range watch.pending {
		if pixels != nil {
			C.wlr_buffer_unlock(pixels)
		}
	}
	if watch.backup != nil {
		C.wlr_buffer_unlock(watch.backup)
		watch.backup = nil
	}
}
