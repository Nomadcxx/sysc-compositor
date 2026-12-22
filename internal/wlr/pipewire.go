package wlr

/*
#cgo pkg-config: libpipewire-0.3 wayland-server wlroots-0.20 libdrm
#cgo CFLAGS: -DWLR_USE_UNSTABLE -D_GNU_SOURCE
#include <drm_fourcc.h>
#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>
#include <pipewire/pipewire.h>
#if !PW_CHECK_VERSION(1,4,8)
#error PipeWire 1.4.8 or newer is required
#endif
#include <spa/param/video/format-utils.h>
#include <spa/buffer/meta.h>
#include <wayland-server-core.h>
#include <wlr/render/allocator.h>
#include <wlr/render/dmabuf.h>
#include <wlr/render/drm_format_set.h>
#include <wlr/render/drm_syncobj.h>
#include <wlr/render/interface.h>
#include <wlr/render/pass.h>
#include <wlr/render/wlr_renderer.h>
#include <wlr/types/wlr_buffer.h>

extern void sysc_listener_fire(uintptr_t handle, void *data);

// For a frame, target is the DMA-BUF to draw into, or NULL when the buffer is
// a MemFd to copy into. The draw signals point on timeline; with no timeline
// it has to be complete when the frame is submitted.
struct sysc_pw_event {
 int kind; uint32_t node; int active; const char *error; struct pw_buffer *buffer;
 struct wlr_buffer *target; struct wlr_drm_syncobj_timeline *timeline; uint64_t point;
};
struct sysc_pw {
 struct pw_loop *loop;
 struct pw_context *context;
 struct pw_core *core;
 struct spa_hook core_hook;
 struct wl_event_source *source;
 struct wl_event_loop *event_loop;
 uintptr_t token;
 int sync;
 bool entered, listening;
};
struct sysc_pw_stream {
 struct sysc_pw *owner;
 struct pw_stream *stream;
 struct spa_hook hook;
 struct spa_source *timer;
 uintptr_t token;
 uint32_t width, height, rate, negotiated_width, negotiated_height;
 uint64_t sequence;
 bool listening;
 // What DMA-BUF casts can use. offers is empty when only MemFd is offered.
 struct wlr_renderer *renderer;
 struct wlr_allocator *allocator;
 struct wlr_drm_format_set offers;
 bool alpha;
 struct wlr_drm_syncobj_timeline *timeline;
 uint64_t point;
 // The DMA-BUF layout a test allocation chose; planes is 0 when there is none.
 uint32_t fourcc;
 uint64_t modifier;
 int planes;
 bool dmabuf;
 struct wl_list buffers;
 // The buffer the GPU is still drawing, not yet handed to PipeWire.
 struct sysc_pw_buffer *drawing;
};
// The memory behind one pw_buffer: a DMA-BUF or a mapped MemFd.
struct sysc_pw_buffer {
 struct wl_list link;
 struct sysc_pw_stream *stream;
 struct pw_buffer *pw;
 struct wlr_buffer *target;
 void *map;
 size_t size;
 int fd;
 struct wlr_drm_syncobj_timeline_waiter waiter;
};

static void sysc_pw_core_done(void *data, uint32_t id, int seq) {
 struct sysc_pw *p = data;
 if (id == PW_ID_CORE && seq == p->sync) {
  struct sysc_pw_event event = { .kind = 1 };
  sysc_listener_fire(p->token, &event);
 }
}
// Only a broken connection to the daemon ends screencasting, as in Niri
// (pw_utils.rs): an error on the core itself. PipeWire reports a link that
// failed to negotiate as EPIPE on that link or node, and that ends only the
// stream concerned.
static bool sysc_pw_error_fatal(uint32_t id, int res) {
 return id == PW_ID_CORE && (res == -EPIPE || res == -ECONNRESET);
}
static void sysc_pw_core_error(void *data, uint32_t id, int seq, int res, const char *message) {
 struct sysc_pw *p = data;
 if (!sysc_pw_error_fatal(id, res)) return;
 struct sysc_pw_event event = { .kind = 2, .error = message };
 sysc_listener_fire(p->token, &event);
}
static const struct pw_core_events sysc_pw_core_events = {
 PW_VERSION_CORE_EVENTS, .done = sysc_pw_core_done, .error = sysc_pw_core_error,
};
static int sysc_pw_dispatch(int fd, uint32_t mask, void *data) {
 struct sysc_pw *p = data;
 int result = pw_loop_iterate(p->loop, 0);
 if (result < 0 || (mask & (WL_EVENT_HANGUP | WL_EVENT_ERROR))) {
  struct sysc_pw_event event = { .kind = 2, .error = "PipeWire loop disconnected" };
  sysc_listener_fire(p->token, &event);
 }
 return 0;
}
static void sysc_pw_free(struct sysc_pw *p) {
 if (p == NULL) return;
 if (p->source != NULL) wl_event_source_remove(p->source);
 if (p->listening) spa_hook_remove(&p->core_hook);
 if (p->core != NULL) pw_core_disconnect(p->core);
 if (p->context != NULL) pw_context_destroy(p->context);
 if (p->entered) pw_loop_leave(p->loop);
 if (p->loop != NULL) pw_loop_destroy(p->loop);
 free(p);
}
static struct sysc_pw *sysc_pw_new(struct wl_event_loop *owner, uintptr_t token) {
 struct sysc_pw *p = calloc(1, sizeof(*p));
 if (p == NULL) return NULL;
 p->token = token;
 p->event_loop = owner;
 p->loop = pw_loop_new(NULL);
 if (p->loop == NULL) goto failed;
 pw_loop_enter(p->loop);
 p->entered = true;
 p->context = pw_context_new(p->loop, pw_properties_new(PW_KEY_APP_NAME, "sysc-compositor", NULL), 0);
 if (p->context == NULL) goto failed;
 p->core = pw_context_connect(p->context, NULL, 0);
 if (p->core == NULL) goto failed;
 pw_core_add_listener(p->core, &p->core_hook, &sysc_pw_core_events, p);
 p->listening = true;
 p->source = wl_event_loop_add_fd(owner, pw_loop_get_fd(p->loop), WL_EVENT_READABLE,
   sysc_pw_dispatch, p);
 if (p->source == NULL) goto failed;
 p->sync = pw_core_sync(p->core, PW_ID_CORE, 0);
 if (p->sync < 0) goto failed;
 return p;
failed:
 sysc_pw_free(p);
 return NULL;
}

static enum spa_video_format sysc_pw_video_format(uint32_t fourcc) {
 return fourcc == DRM_FORMAT_ARGB8888 ? SPA_VIDEO_FORMAT_BGRA : SPA_VIDEO_FORMAT_BGRx;
}
// One EnumFormat. With no modifiers it is the MemFd format, RGBA.
// The frame rate is variable up to the output's refresh, as Niri offers
// (pw_utils.rs make_video_params). A fixed refresh rate leaves no
// intersection with consumers such as libwebrtc that cap the rate below it.
static const struct spa_pod *sysc_pw_format(struct sysc_pw_stream *s, struct spa_pod_builder *b,
  uint32_t fourcc, const uint64_t *modifiers, size_t count) {
 struct spa_rectangle size = {s->width, s->height};
 struct spa_fraction variable = {0, 1}, slowest = {1, 1}, fastest = {s->rate, 1000};
 struct spa_pod_frame object, choice;
 spa_pod_builder_push_object(b, &object, SPA_TYPE_OBJECT_Format, SPA_PARAM_EnumFormat);
 spa_pod_builder_add(b,
  SPA_FORMAT_mediaType, SPA_POD_Id(SPA_MEDIA_TYPE_video),
  SPA_FORMAT_mediaSubtype, SPA_POD_Id(SPA_MEDIA_SUBTYPE_raw),
  SPA_FORMAT_VIDEO_format, SPA_POD_Id(count == 0 ? SPA_VIDEO_FORMAT_RGBA : sysc_pw_video_format(fourcc)), 0);
 if (count == 1) {
  spa_pod_builder_prop(b, SPA_FORMAT_VIDEO_modifier, SPA_POD_PROP_FLAG_MANDATORY);
  spa_pod_builder_long(b, modifiers[0]);
 } else if (count > 1) {
  spa_pod_builder_prop(b, SPA_FORMAT_VIDEO_modifier, SPA_POD_PROP_FLAG_MANDATORY | SPA_POD_PROP_FLAG_DONT_FIXATE);
  spa_pod_builder_push_choice(b, &choice, SPA_CHOICE_Enum, 0);
  // The first value of an Enum choice is its default.
  spa_pod_builder_long(b, modifiers[0]);
  for (size_t i = 0; i < count; i++) spa_pod_builder_long(b, modifiers[i]);
  spa_pod_builder_pop(b, &choice);
 }
 spa_pod_builder_add(b,
  SPA_FORMAT_VIDEO_size, SPA_POD_Rectangle(&size),
  SPA_FORMAT_VIDEO_framerate, SPA_POD_Fraction(&variable),
  SPA_FORMAT_VIDEO_maxFramerate, SPA_POD_CHOICE_RANGE_Fraction(&fastest, &slowest, &fastest), 0);
 return spa_pod_builder_pop(b, &object);
}
#define SYSC_PW_FORMATS 4
#define SYSC_PW_FORMAT_STORAGE 16384
// Every format on offer, best first: the DMA-BUF layout already chosen, the
// DMA-BUF formats, then MemFd for consumers that take no DMA-BUF.
static uint32_t sysc_pw_formats(struct sysc_pw_stream *s, struct spa_pod_builder *b,
  const struct spa_pod **params) {
 uint32_t count = 0;
 if (s->offers.len > 0 && s->planes > 0) params[count++] = sysc_pw_format(s, b, s->fourcc, &s->modifier, 1);
 const uint32_t fourccs[] = {DRM_FORMAT_XRGB8888, DRM_FORMAT_ARGB8888};
 for (size_t i = 0; i < (s->alpha ? 2 : 1); i++) {
  const struct wlr_drm_format *offer = wlr_drm_format_set_get(&s->offers, fourccs[i]);
  if (offer != NULL && offer->len > 0) params[count++] = sysc_pw_format(s, b, offer->format, offer->modifiers, offer->len);
 }
 params[count++] = sysc_pw_format(s, b, 0, NULL, 0);
 return count;
}
static int sysc_pw_offer(struct sysc_pw_stream *s) {
 uint8_t storage[SYSC_PW_FORMAT_STORAGE];
 struct spa_pod_builder b = SPA_POD_BUILDER_INIT(storage, sizeof(storage));
 const struct spa_pod *params[SYSC_PW_FORMATS];
 uint32_t count = sysc_pw_formats(s, &b, params);
 return pw_stream_update_params(s->stream, params, count);
}
// Collects what this renderer can draw into and the allocator can export.
static void sysc_pw_offers_init(struct sysc_pw_stream *s, bool invalid_only) {
 if ((s->allocator->buffer_caps & WLR_BUFFER_CAP_DMABUF) == 0) return;
 const struct wlr_drm_format_set *formats = s->renderer->WLR_PRIVATE.impl->get_render_formats(s->renderer);
 const uint32_t fourccs[] = {DRM_FORMAT_XRGB8888, DRM_FORMAT_ARGB8888};
 for (size_t i = 0; formats != NULL && i < (s->alpha ? 2 : 1); i++) {
  const struct wlr_drm_format *format = wlr_drm_format_set_get(formats, fourccs[i]);
  // Bounded so that every offer fits the parameter storage.
  for (size_t j = 0; format != NULL && j < format->len && j < 256; j++) {
   if (invalid_only && format->modifiers[j] != DRM_FORMAT_MOD_INVALID) continue;
   wlr_drm_format_set_add(&s->offers, fourccs[i], format->modifiers[j]);
  }
 }
 int drm_fd = wlr_renderer_get_drm_fd(s->renderer);
 if (s->offers.len > 0 && s->renderer->features.timeline && drm_fd >= 0) {
  s->timeline = wlr_drm_syncobj_timeline_create(drm_fd);
 }
}
static struct wlr_buffer *sysc_pw_allocate(struct sysc_pw_stream *s, const struct wlr_drm_format *format,
  struct wlr_dmabuf_attributes *attributes) {
 struct wlr_buffer *buffer = wlr_allocator_create_buffer(s->allocator, s->width, s->height, format);
 if (buffer != NULL && !wlr_buffer_get_dmabuf(buffer, attributes)) {
  wlr_buffer_drop(buffer);
  return NULL;
 }
 return buffer;
}
// Picks a layout among modifiers by allocating a buffer and drawing into it.
static bool sysc_pw_choose(struct sysc_pw_stream *s, uint32_t fourcc, const uint64_t *modifiers, size_t count) {
 s->planes = 0;
 struct wlr_drm_format_set set = {0};
 for (size_t i = 0; i < count; i++) {
  if (wlr_drm_format_set_has(&s->offers, fourcc, modifiers[i])) wlr_drm_format_set_add(&set, fourcc, modifiers[i]);
 }
 const struct wlr_drm_format *format = wlr_drm_format_set_get(&set, fourcc);
 struct wlr_dmabuf_attributes attributes;
 struct wlr_buffer *buffer = format == NULL ? NULL : sysc_pw_allocate(s, format, &attributes);
 if (buffer != NULL) {
  struct wlr_render_pass *pass = wlr_renderer_begin_buffer_pass(s->renderer, buffer, NULL);
  if (pass != NULL) {
   wlr_render_pass_add_rect(pass, &(struct wlr_render_rect_options){
    .box = {.width = s->width, .height = s->height}, .blend_mode = WLR_RENDER_BLEND_MODE_NONE});
   if (wlr_render_pass_submit(pass)) {
    s->fourcc = fourcc;
    s->modifier = attributes.modifier;
    s->planes = attributes.n_planes;
   }
  }
  wlr_buffer_drop(buffer);
 }
 wlr_drm_format_set_finish(&set);
 return s->planes > 0;
}
// The timer draws a frame, queues it and only then runs the graph, so a frame
// the GPU finishes late still goes out as soon as it is done.
static void sysc_pw_stream_tick(void *data, uint64_t expirations) {
 struct sysc_pw_stream *s = data;
 if (s->drawing != NULL || s->negotiated_width != s->width || s->negotiated_height != s->height) return;
 struct pw_buffer *buffer = pw_stream_dequeue_buffer(s->stream);
 if (buffer == NULL) return;
 struct sysc_pw_buffer *memory = buffer->user_data;
 if (memory == NULL) {
  pw_stream_return_buffer(s->stream, buffer);
  return;
 }
 struct sysc_pw_event event = { .kind = 4, .buffer = buffer, .target = memory->target };
 if (memory->target != NULL && s->timeline != NULL) {
  event.timeline = s->timeline;
  event.point = ++s->point;
 }
 sysc_listener_fire(s->token, &event);
}
static void sysc_pw_stream_timer(struct sysc_pw_stream *s, bool active) {
 struct timespec first = {0}, interval = {0};
 if (active) {
  uint64_t ns = UINT64_C(1000000000000) / s->rate;
  first.tv_nsec = 1;
  interval.tv_sec = ns / UINT64_C(1000000000);
  interval.tv_nsec = ns % UINT64_C(1000000000);
 }
 pw_loop_update_timer(s->owner->loop, s->timer, &first, &interval, false);
}
static void sysc_pw_stream_state(void *data, enum pw_stream_state old,
  enum pw_stream_state state, const char *error) {
 struct sysc_pw_stream *s = data;
 sysc_pw_stream_timer(s, state == PW_STREAM_STATE_STREAMING);
 struct sysc_pw_event event = { .kind = 3, .node = pw_stream_get_node_id(s->stream),
   .active = state == PW_STREAM_STATE_STREAMING,
   .error = state == PW_STREAM_STATE_ERROR ? error : NULL };
 sysc_listener_fire(s->token, &event);
}
static void sysc_pw_stream_format(void *data, uint32_t id, const struct spa_pod *param) {
 struct sysc_pw_stream *s = data;
 if (id != SPA_PARAM_Format || param == NULL) return;
 struct spa_video_info_raw info = {0};
 s->negotiated_width = s->negotiated_height = 0;
 if (spa_format_video_raw_parse(param, &info) < 0) {
  pw_stream_set_error(s->stream, -EINVAL, "Unsupported screen-cast format");
  return;
 }
 // A size from before the last resize: the answer to the new one follows.
 if (info.size.width != s->width || info.size.height != s->height) return;
 bool dmabuf = (info.flags & SPA_VIDEO_FLAG_MODIFIER) != 0;
 bool known = dmabuf ? info.format == SPA_VIDEO_FORMAT_BGRx || info.format == SPA_VIDEO_FORMAT_BGRA :
   info.format == SPA_VIDEO_FORMAT_RGBA;
 if (!known || (uint64_t)info.size.width * info.size.height * 4 > UINT64_C(64) * 1024 * 1024) {
  pw_stream_set_error(s->stream, -EINVAL, "Unsupported screen-cast format");
  return;
 }
 if (dmabuf) {
  uint32_t fourcc = info.format == SPA_VIDEO_FORMAT_BGRA ? DRM_FORMAT_ARGB8888 : DRM_FORMAT_XRGB8888;
  bool fixate = (info.flags & SPA_VIDEO_FLAG_MODIFIER_FIXATION_REQUIRED) != 0;
  bool chosen = false;
  if (fixate) {
   const struct spa_pod_prop *prop = spa_pod_find_prop(param, NULL, SPA_FORMAT_VIDEO_modifier);
   uint32_t count = 0, choice = 0;
   const struct spa_pod *values = spa_pod_get_values(&prop->value, &count, &choice);
   if (values->type == SPA_TYPE_Long) chosen = sysc_pw_choose(s, fourcc, SPA_POD_BODY_CONST(values), count);
  } else {
   chosen = s->planes > 0 && s->fourcc == fourcc && s->modifier == info.modifier;
   if (!chosen) chosen = sysc_pw_choose(s, fourcc, &info.modifier, 1);
  }
  // No buffer in a layout the consumer takes: carry on with MemFd.
  if (!chosen) wlr_drm_format_set_finish(&s->offers);
  if (fixate || !chosen) {
   if (sysc_pw_offer(s) < 0) pw_stream_set_error(s->stream, -EINVAL, "Renegotiating the screen cast failed");
   return;
  }
 }
 s->dmabuf = dmabuf;
 s->negotiated_width = info.size.width;
 s->negotiated_height = info.size.height;
 uint8_t storage[512];
 struct spa_pod_builder b = SPA_POD_BUILDER_INIT(storage, sizeof(storage));
 const struct spa_pod *params[3];
 params[0] = dmabuf ? spa_pod_builder_add_object(&b, SPA_TYPE_OBJECT_ParamBuffers, SPA_PARAM_Buffers,
   SPA_PARAM_BUFFERS_buffers, SPA_POD_CHOICE_RANGE_Int(4, 2, 4),
   SPA_PARAM_BUFFERS_blocks, SPA_POD_Int(s->planes),
   SPA_PARAM_BUFFERS_dataType, SPA_POD_CHOICE_FLAGS_Int(1 << SPA_DATA_DmaBuf)) :
  spa_pod_builder_add_object(&b, SPA_TYPE_OBJECT_ParamBuffers, SPA_PARAM_Buffers,
   SPA_PARAM_BUFFERS_buffers, SPA_POD_CHOICE_RANGE_Int(4, 2, 4),
   SPA_PARAM_BUFFERS_blocks, SPA_POD_Int(1),
   SPA_PARAM_BUFFERS_size, SPA_POD_Int(s->width * s->height * 4),
   SPA_PARAM_BUFFERS_stride, SPA_POD_Int(s->width * 4),
   SPA_PARAM_BUFFERS_dataType, SPA_POD_CHOICE_FLAGS_Int(1 << SPA_DATA_MemFd));
 params[1] = spa_pod_builder_add_object(&b, SPA_TYPE_OBJECT_ParamMeta, SPA_PARAM_Meta,
   SPA_PARAM_META_type, SPA_POD_Id(SPA_META_Header),
   SPA_PARAM_META_size, SPA_POD_Int(sizeof(struct spa_meta_header)));
 params[2] = spa_pod_builder_add_object(&b, SPA_TYPE_OBJECT_ParamMeta, SPA_PARAM_Meta,
   SPA_PARAM_META_type, SPA_POD_Id(SPA_META_Cursor),
   SPA_PARAM_META_size, SPA_POD_Int(sizeof(struct spa_meta_cursor) + sizeof(struct spa_meta_bitmap) + 384*384*4));
 pw_stream_update_params(s->stream, params, 3);
}
static void sysc_pw_buffer_free(struct sysc_pw_buffer *memory) {
 if (memory == NULL) return;
 if (memory->stream->drawing == memory) {
  wlr_drm_syncobj_timeline_waiter_finish(&memory->waiter);
  memory->stream->drawing = NULL;
 }
 wl_list_remove(&memory->link);
 if (memory->target != NULL) wlr_buffer_drop(memory->target);
 if (memory->map != NULL) munmap(memory->map, memory->size);
 if (memory->fd >= 0) close(memory->fd);
 free(memory);
}
static bool sysc_pw_buffer_dmabuf(struct sysc_pw_stream *s, struct sysc_pw_buffer *memory, struct spa_buffer *buffer) {
 struct wlr_drm_format_set set = {0};
 struct wlr_dmabuf_attributes attributes;
 if (wlr_drm_format_set_add(&set, s->fourcc, s->modifier)) {
  memory->target = sysc_pw_allocate(s, wlr_drm_format_set_get(&set, s->fourcc), &attributes);
 }
 wlr_drm_format_set_finish(&set);
 if (memory->target == NULL || (uint32_t)attributes.n_planes != buffer->n_datas) return false;
 for (uint32_t i = 0; i < buffer->n_datas; i++) {
  struct spa_data *data = &buffer->datas[i];
  if ((data->type & (1 << SPA_DATA_DmaBuf)) == 0) return false;
  data->type = SPA_DATA_DmaBuf;
  data->flags = SPA_DATA_FLAG_READWRITE;
  data->fd = attributes.fd[i];
  data->mapoffset = 0;
  // Consumers ignore the size of a DMA-BUF (PipeWire's dma-buf page).
  data->maxsize = 1;
  data->data = NULL;
  data->chunk->offset = attributes.offset[i];
  data->chunk->stride = attributes.stride[i];
 }
 return true;
}
static bool sysc_pw_buffer_memfd(struct sysc_pw_stream *s, struct sysc_pw_buffer *memory, struct spa_buffer *buffer) {
 struct spa_data *data = &buffer->datas[0];
 if (buffer->n_datas != 1 || (data->type & (1 << SPA_DATA_MemFd)) == 0) return false;
 memory->size = (size_t)s->width * s->height * 4;
 memory->fd = memfd_create("sysc-screen-cast", MFD_CLOEXEC | MFD_ALLOW_SEALING);
 if (memory->fd < 0 || ftruncate(memory->fd, memory->size) < 0) return false;
 // The consumer maps this descriptor: it must not shrink under its reads.
 fcntl(memory->fd, F_ADD_SEALS, F_SEAL_GROW | F_SEAL_SHRINK | F_SEAL_SEAL);
 void *map = mmap(NULL, memory->size, PROT_READ | PROT_WRITE, MAP_SHARED, memory->fd, 0);
 if (map == MAP_FAILED) return false;
 memory->map = map;
 data->type = SPA_DATA_MemFd;
 data->flags = SPA_DATA_FLAG_READWRITE;
 data->fd = memory->fd;
 data->mapoffset = 0;
 data->maxsize = memory->size;
 data->data = map;
 return true;
}
static void sysc_pw_stream_add_buffer(void *data, struct pw_buffer *buffer) {
 struct sysc_pw_stream *s = data;
 buffer->user_data = NULL;
 if (s->negotiated_width == 0) return;
 struct sysc_pw_buffer *memory = calloc(1, sizeof(*memory));
 if (memory == NULL) goto failed;
 memory->stream = s;
 memory->pw = buffer;
 memory->fd = -1;
 wl_list_insert(&s->buffers, &memory->link);
 if (!(s->dmabuf ? sysc_pw_buffer_dmabuf : sysc_pw_buffer_memfd)(s, memory, buffer->buffer)) goto failed;
 buffer->user_data = memory;
 return;
failed:
 sysc_pw_buffer_free(memory);
 pw_stream_set_error(s->stream, -ENOMEM, "Allocating a screen-cast buffer failed");
}
static void sysc_pw_stream_remove_buffer(void *data, struct pw_buffer *buffer) {
 sysc_pw_buffer_free(buffer->user_data);
 buffer->user_data = NULL;
}
static const struct pw_stream_events sysc_pw_stream_events = {
 PW_VERSION_STREAM_EVENTS, .state_changed = sysc_pw_stream_state,
 .param_changed = sysc_pw_stream_format,
 .add_buffer = sysc_pw_stream_add_buffer, .remove_buffer = sysc_pw_stream_remove_buffer,
};
static void sysc_pw_stream_free(struct sysc_pw_stream *s) {
 if (s == NULL) return;
 if (s->timer != NULL) pw_loop_destroy_source(s->owner->loop, s->timer);
 if (s->listening) spa_hook_remove(&s->hook);
 if (s->stream != NULL) pw_stream_destroy(s->stream);
 struct sysc_pw_buffer *memory, *next;
 wl_list_for_each_safe(memory, next, &s->buffers, link) sysc_pw_buffer_free(memory);
 wlr_drm_syncobj_timeline_unref(s->timeline);
 wlr_drm_format_set_finish(&s->offers);
 free(s);
}
static struct sysc_pw_stream *sysc_pw_stream_new(struct sysc_pw *owner,
  uintptr_t token, uint32_t width, uint32_t height, uint32_t rate,
  struct wlr_renderer *renderer, struct wlr_allocator *allocator, bool alpha, bool invalid_only) {
 struct sysc_pw_stream *s = calloc(1, sizeof(*s));
 if (s == NULL) return NULL;
 wl_list_init(&s->buffers);
 s->renderer = renderer; s->allocator = allocator; s->alpha = alpha;
 if (renderer != NULL) sysc_pw_offers_init(s, invalid_only);
 s->owner = owner; s->token = token; s->width = width; s->height = height; s->rate = rate;
 s->timer = pw_loop_add_timer(owner->loop, sysc_pw_stream_tick, s);
 if (s->timer == NULL) goto failed;
 s->stream = pw_stream_new(owner->core, "sysc screen cast", pw_properties_new(
  PW_KEY_MEDIA_TYPE, "Video", PW_KEY_MEDIA_CATEGORY, "Capture", PW_KEY_MEDIA_ROLE, "Screen",
  PW_KEY_NODE_NAME, "sysc-screen-cast", NULL));
 if (s->stream == NULL) goto failed;
 pw_stream_add_listener(s->stream, &s->hook, &sysc_pw_stream_events, s);
 s->listening = true;
 uint8_t storage[SYSC_PW_FORMAT_STORAGE];
 struct spa_pod_builder b = SPA_POD_BUILDER_INIT(storage, sizeof(storage));
 const struct spa_pod *params[SYSC_PW_FORMATS];
 uint32_t count = sysc_pw_formats(s, &b, params);
 if (pw_stream_connect(s->stream, PW_DIRECTION_OUTPUT, PW_ID_ANY,
   PW_STREAM_FLAG_DRIVER | PW_STREAM_FLAG_ALLOC_BUFFERS, params, count) < 0) goto failed;
 return s;
failed:
 sysc_pw_stream_free(s);
 return NULL;
}
// Moves the stream to a renderer that replaces a lost one. Buffers already
// allocated keep working: the new renderer imports them like any DMA-BUF.
static void sysc_pw_stream_set_renderer(struct sysc_pw_stream *s,
  struct wlr_renderer *renderer, struct wlr_allocator *allocator, bool invalid_only) {
 if (s->renderer == NULL) return;
 if (s->drawing != NULL) {
  wlr_drm_syncobj_timeline_waiter_finish(&s->drawing->waiter);
  pw_stream_return_buffer(s->stream, s->drawing->pw);
  s->drawing = NULL;
 }
 wlr_drm_syncobj_timeline_unref(s->timeline);
 s->timeline = NULL;
 s->point = 0;
 wlr_drm_format_set_finish(&s->offers);
 s->renderer = renderer; s->allocator = allocator;
 s->planes = 0;
 sysc_pw_offers_init(s, invalid_only);
 sysc_pw_offer(s);
}
static int sysc_pw_stream_reconfigure(struct sysc_pw_stream *s, uint32_t width, uint32_t height, uint32_t rate) {
 uint32_t old_width=s->width, old_height=s->height, old_rate=s->rate;
 int old_planes=s->planes;
 // Another size may need another layout: choose again.
 if(width!=old_width || height!=old_height) s->planes=0;
 s->width = width; s->height = height; s->rate=rate;
 int result=sysc_pw_offer(s);
 if(result<0) {s->width=old_width; s->height=old_height; s->rate=old_rate; s->planes=old_planes;}
 else sysc_pw_stream_timer(s,pw_stream_get_state(s->stream,NULL)==PW_STREAM_STATE_STREAMING);
 return result;
}
static bool sysc_pw_stream_send(struct sysc_pw_stream *s, struct pw_buffer *buffer) {
 if (pw_stream_queue_buffer(s->stream, buffer) < 0) return false;
 pw_stream_trigger_process(s->stream);
 return true;
}
static void sysc_pw_stream_drawn(struct wlr_drm_syncobj_timeline_waiter *waiter) {
 struct sysc_pw_buffer *memory = wl_container_of(waiter, memory, waiter);
 struct sysc_pw_stream *s = memory->stream;
 wlr_drm_syncobj_timeline_waiter_finish(waiter);
 s->drawing = NULL;
 sysc_pw_stream_send(s, memory->pw);
}
// Copies pixels into a MemFd buffer. A DMA-BUF has none: it was drawn into.
static bool sysc_pw_stream_submit(struct sysc_pw_stream *s, struct pw_buffer *pwbuffer,
  const uint8_t *pixels, int source_stride, const uint8_t *pointer, int pointer_stride,
  uint32_t pointer_width, uint32_t pointer_height, int x, int y, int hotspot_x, int hotspot_y) {
 struct spa_buffer *buffer = pwbuffer->buffer;
 struct sysc_pw_buffer *memory = pwbuffer->user_data;
 if (pixels != NULL) {
  uint32_t stride = s->width * 4, size = stride * s->height;
  if (memory->map == NULL || memory->size < size) return false;
  for (uint32_t row = 0; row < s->height; row++) {
   memcpy((uint8_t *)memory->map + row * stride, pixels + row * source_stride, stride);
  }
  buffer->datas[0].chunk->offset = 0;
  buffer->datas[0].chunk->size = size;
  buffer->datas[0].chunk->stride = stride;
 } else {
  // The size of a DMA-BUF is ignored, but OBS drops frames that say 0.
  buffer->datas[0].chunk->size = 1;
 }
 buffer->datas[0].chunk->flags = 0;
 struct spa_meta_header *header = spa_buffer_find_meta_data(buffer, SPA_META_Header, sizeof(*header));
 if (header != NULL) {
  header->flags = 0; header->offset = 0;
  header->pts = pw_stream_get_nsec(s->stream);
  header->dts_offset = 0; header->seq = s->sequence++;
 }
 size_t cursor_size = sizeof(struct spa_meta_cursor) + sizeof(struct spa_meta_bitmap) + 384*384*4;
 struct spa_meta_cursor *cursor = spa_buffer_find_meta_data(buffer, SPA_META_Cursor, cursor_size);
 if (cursor != NULL) {
  memset(cursor, 0, cursor_size);
  cursor->id = 1;
  cursor->position = SPA_POINT(x, y);
  cursor->hotspot = SPA_POINT(hotspot_x, hotspot_y);
  cursor->bitmap_offset = sizeof(*cursor);
  struct spa_meta_bitmap *bitmap = SPA_PTROFF(cursor, cursor->bitmap_offset, struct spa_meta_bitmap);
  bitmap->format = SPA_VIDEO_FORMAT_RGBA;
  bitmap->size = SPA_RECTANGLE(pointer == NULL ? 1 : pointer_width, pointer == NULL ? 1 : pointer_height);
  bitmap->stride = bitmap->size.width * 4;
  bitmap->offset = sizeof(*bitmap);
  if (pointer != NULL) {
   uint8_t *destination = SPA_PTROFF(bitmap, bitmap->offset, uint8_t);
   for (uint32_t row = 0; row < pointer_height; row++) {
    memcpy(destination + row * bitmap->stride, pointer + row * pointer_stride, bitmap->stride);
   }
  }
 }
 if (memory->target == NULL || s->timeline == NULL) return sysc_pw_stream_send(s, pwbuffer);
 if (!wlr_drm_syncobj_timeline_waiter_init(&memory->waiter, s->timeline, s->point, 0,
   s->owner->event_loop, sysc_pw_stream_drawn)) return false;
 s->drawing = memory;
 return true;
}
static void sysc_pw_stream_return(struct sysc_pw_stream *s, struct pw_buffer *buffer) {
 pw_stream_return_buffer(s->stream, buffer);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"unsafe"
)

var pipeWireInit sync.Once

type pipeWire struct {
	c                           *Compositor
	native                      *C.struct_sysc_pw
	token                       uintptr
	ready, failed, closed       bool
	readyCallback, lostCallback func(error)
	streams                     map[*pipeWireStream]struct{}
}

type pipeWireStream struct {
	p              *pipeWire
	native         *C.struct_sysc_pw_stream
	token          uintptr
	width, height  int
	refreshMilliHz uint32
	closed         bool
	source         castFrames
	changed        func(uint32, bool, error)
	pointer        *pipeWirePointer
}

// castFrames draws a stream's frames. frame returns one to copy into a MemFd,
// or nil to skip it. paint draws one into a DMA-BUF and reports whether it
// did; without paint the stream offers MemFd alone.
type castFrames struct {
	frame func() (*image.NRGBA, error)
	paint func(castBuffer) (bool, error)
	alpha bool // DMA-BUF consumers may take the alpha channel
}

// castBuffer is a DMA-BUF to draw a frame into. The draw signals point on
// timeline, or is complete on return when there is no timeline.
type castBuffer struct {
	target   *C.struct_wlr_buffer
	timeline *C.struct_wlr_drm_syncobj_timeline
	point    C.uint64_t
}

type pipeWirePointer struct {
	Image             *image.RGBA
	Position, Hotspot image.Point
}

// PipeWire and its callbacks share the compositor event loop. In particular,
// a stream's timer may render through wlroots here.
func (c *Compositor) startPipeWire(ready, lost func(error)) error {
	if c.pipewire != nil {
		return errors.New("wlr: PipeWire is already started")
	}
	pipeWireInit.Do(func() { C.pw_init(nil, nil) })
	p := &pipeWire{c: c, readyCallback: ready, lostCallback: lost, streams: make(map[*pipeWireStream]struct{})}
	p.token = Register(func(data unsafe.Pointer) { p.event((*C.struct_sysc_pw_event)(data)) })
	p.native = C.sysc_pw_new(c.loop, C.uintptr_t(p.token))
	if p.native == nil {
		p.closed = true
		Unregister(p.token)
		return errors.New("wlr: connecting to PipeWire failed")
	}
	c.pipewire = p
	return nil
}

// pipeWireErrorFatal reports whether a core error event ends screencasting.
func pipeWireErrorFatal(id uint32, res int) bool {
	return bool(C.sysc_pw_error_fatal(C.uint32_t(id), C.int(res)))
}

func (p *pipeWire) event(event *C.struct_sysc_pw_event) {
	if p.closed || p.failed {
		return
	}
	if event.kind == 1 {
		if p.ready {
			return
		}
		p.ready = true
		_ = p.c.Post(func() {
			if !p.closed && p.readyCallback != nil {
				p.readyCallback(nil)
			}
		})
		return
	}
	if event.kind != 2 {
		return
	}
	p.failed = true
	err := fmt.Errorf("wlr: PipeWire: %s", C.GoString(event.error))
	_ = p.c.Post(func() {
		if p.closed {
			return
		}
		p.c.stopPipeWire()
		if !p.ready && p.readyCallback != nil {
			p.readyCallback(err)
		} else if p.lostCallback != nil {
			p.lostCallback(err)
		}
	})
}

func (c *Compositor) stopPipeWire() {
	p := c.pipewire
	if p == nil {
		return
	}
	for _, cast := range c.casts {
		c.StopCast(cast.state.SessionID)
	}
	c.dynamicCastID = 0
	p.closed = true
	for stream := range p.streams {
		stream.close()
	}
	C.sysc_pw_free(p.native)
	p.native = nil
	Unregister(p.token)
	c.pipewire = nil
}

// setRenderer follows the compositor to a replacement renderer.
func (p *pipeWire) setRenderer() {
	for s := range p.streams {
		C.sysc_pw_stream_set_renderer(s.native, p.c.renderer, p.c.alloc, C.bool(p.c.debugConfig.ForcePipeWireInvalidModifier))
	}
}

func (p *pipeWire) newStream(width, height int, refreshMilliHz uint32, source castFrames, changed func(uint32, bool, error)) (*pipeWireStream, error) {
	if p.closed || p.failed || !p.ready {
		return nil, errors.New("wlr: PipeWire is not ready")
	}
	if _, err := captureAllocation(width, height, width*4); err != nil {
		return nil, err
	}
	if refreshMilliHz == 0 || refreshMilliHz > 1_000_000 {
		return nil, errors.New("wlr: invalid screen-cast refresh rate")
	}
	if source.frame == nil {
		return nil, errors.New("wlr: a screen cast needs a frame handler")
	}
	s := &pipeWireStream{p: p, width: width, height: height, refreshMilliHz: refreshMilliHz, source: source, changed: changed}
	s.token = Register(func(data unsafe.Pointer) { s.event((*C.struct_sysc_pw_event)(data)) })
	var renderer *C.struct_wlr_renderer
	if source.paint != nil {
		renderer = p.c.renderer
	}
	s.native = C.sysc_pw_stream_new(p.native, C.uintptr_t(s.token), C.uint32_t(width), C.uint32_t(height), C.uint32_t(refreshMilliHz),
		renderer, p.c.alloc, C.bool(source.alpha), C.bool(p.c.debugConfig.ForcePipeWireInvalidModifier))
	if s.native == nil {
		s.closed = true
		Unregister(s.token)
		return nil, errors.New("wlr: creating PipeWire stream failed")
	}
	p.streams[s] = struct{}{}
	return s, nil
}

func (s *pipeWireStream) event(event *C.struct_sysc_pw_event) {
	if s.closed {
		return
	}
	if event.kind == 3 {
		node, active := uint32(event.node), bool(event.active != 0)
		var err error
		if event.error != nil {
			err = fmt.Errorf("wlr: PipeWire stream: %s", C.GoString(event.error))
		}
		_ = s.p.c.Post(func() {
			if !s.closed && s.changed != nil {
				s.changed(node, active, err)
			}
		})
		return
	}
	if event.kind != 4 {
		return
	}
	var pixels *C.uint8_t
	var stride C.int
	var drawn bool
	var err error
	if event.target != nil {
		drawn, err = s.source.paint(castBuffer{event.target, event.timeline, event.point})
	} else {
		var img *image.NRGBA
		if img, err = s.source.frame(); err == nil && img != nil {
			if drawn, err = true, s.checkFrame(img); err == nil {
				pixels, stride = (*C.uint8_t)(unsafe.Pointer(&img.Pix[img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y)])), C.int(img.Stride)
			}
		}
	}
	if !drawn && err == nil {
		// The owner may be renegotiating dimensions; never queue an old image.
		C.sysc_pw_stream_return(s.native, event.buffer)
		return
	}
	if err == nil {
		var pointerPixels *C.uint8_t
		var pointerStride, pointerWidth, pointerHeight, x, y, hotspotX, hotspotY C.int
		if pointer := s.pointer; pointer != nil && pointer.Image != nil {
			icon := pointer.Image
			width, height := min(icon.Bounds().Dx(), 384), min(icon.Bounds().Dy(), 384)
			if width > 0 && height > 0 {
				if _, e := captureAllocation(width, height, icon.Stride); e != nil || len(icon.Pix) < (height-1)*icon.Stride+width*4 {
					err = errors.New("wlr: invalid PipeWire pointer image")
				} else {
					pointerPixels = (*C.uint8_t)(unsafe.Pointer(&icon.Pix[0]))
					pointerStride, pointerWidth, pointerHeight = C.int(icon.Stride), C.int(width), C.int(height)
					x, y = C.int(pointer.Position.X), C.int(pointer.Position.Y)
					hotspotX, hotspotY = C.int(pointer.Hotspot.X), C.int(pointer.Hotspot.Y)
				}
			}
		}
		if err == nil && !bool(C.sysc_pw_stream_submit(s.native, event.buffer, pixels, stride,
			pointerPixels, pointerStride, C.uint32_t(pointerWidth), C.uint32_t(pointerHeight), x, y, hotspotX, hotspotY)) {
			err = errors.New("wlr: invalid PipeWire frame buffer")
		}
	}
	if err != nil {
		C.sysc_pw_stream_return(s.native, event.buffer)
		_ = s.p.c.Post(func() {
			if !s.closed && s.changed != nil {
				s.changed(^uint32(0), false, err)
			}
		})
	}
}

func (s *pipeWireStream) checkFrame(img *image.NRGBA) error {
	if img.Bounds().Dx() != s.width || img.Bounds().Dy() != s.height {
		return errors.New("wlr: screen-cast frame does not match negotiated size")
	}
	if _, err := captureAllocation(s.width, s.height, img.Stride); err != nil {
		return err
	}
	if len(img.Pix)-img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y) < (s.height-1)*img.Stride+s.width*4 {
		return errors.New("wlr: short screen-cast image buffer")
	}
	return nil
}

func (s *pipeWireStream) resize(width, height int) error {
	return s.reconfigure(width, height, s.refreshMilliHz)
}

func (s *pipeWireStream) reconfigure(width, height int, refreshMilliHz uint32) error {
	if s.closed {
		return ErrClosed
	}
	if _, err := captureAllocation(width, height, width*4); err != nil {
		return err
	}
	if refreshMilliHz == 0 || refreshMilliHz > 1_000_000 {
		return errors.New("wlr: invalid screen-cast refresh rate")
	}
	if width == s.width && height == s.height && refreshMilliHz == s.refreshMilliHz {
		return nil
	}
	if result := C.sysc_pw_stream_reconfigure(s.native, C.uint32_t(width), C.uint32_t(height), C.uint32_t(refreshMilliHz)); result < 0 {
		return fmt.Errorf("wlr: renegotiating PipeWire stream: %d", result)
	}
	s.width, s.height = width, height
	s.refreshMilliHz = refreshMilliHz
	return nil
}

func (s *pipeWireStream) close() {
	if s.closed {
		return
	}
	s.closed = true
	C.sysc_pw_stream_free(s.native)
	s.native = nil
	delete(s.p.streams, s)
	Unregister(s.token)
}
