package wlr

/*
#cgo pkg-config: scenefx-0.5 glesv2
#cgo LDFLAGS: -lm
#include <scenefx/render/fx_renderer/fx_renderer.h>
#include <scenefx/types/wlr_scene.h>
#include <wlr/interfaces/wlr_buffer.h>
#include <wlr/render/drm_syncobj.h>
#include <dlfcn.h>
#include <math.h>
#include <stdlib.h>
#include <time.h>
#include <wlr/types/wlr_compositor.h>
#include <wlr/types/wlr_linux_drm_syncobj_v1.h>
#include <wlr/types/wlr_xdg_shell.h>
#include <wlr/util/log.h>
#include <wlr/util/transform.h>

struct sysc_corner_data {
	struct wlr_surface *root;
	struct fx_corner_radii radii;
	int root_x, root_y, root_width, root_height;
};

static void sysc_set_surface_buffer_corners(struct wlr_scene_buffer *buffer,
		int sx, int sy, void *data) {
	struct sysc_corner_data *corners = data;
	struct wlr_scene_surface *scene_surface = wlr_scene_surface_try_from_buffer(buffer);
	if (scene_surface == NULL || wlr_surface_get_root_surface(scene_surface->surface) != corners->root) {
		return;
	}
	int x, y;
	wlr_scene_node_coords(&buffer->node, &x, &y);
	int right = x + scene_surface->surface->current.width;
	int bottom = y + scene_surface->surface->current.height;
	int root_right = corners->root_x + corners->root_width;
	int root_bottom = corners->root_y + corners->root_height;
	struct fx_corner_radii radii = corner_radii_new(
		x == corners->root_x && y == corners->root_y ? corners->radii.top_left : 0,
		right == root_right && y == corners->root_y ? corners->radii.top_right : 0,
		right == root_right && bottom == root_bottom ? corners->radii.bottom_right : 0,
		x == corners->root_x && bottom == root_bottom ? corners->radii.bottom_left : 0);
	wlr_scene_buffer_set_corner_radii(buffer, radii);
}

static void sysc_find_window_root_buffer(struct wlr_scene_buffer *buffer,
		int sx, int sy, void *data) {
	struct sysc_corner_data *corners = data;
	struct wlr_scene_surface *scene_surface = wlr_scene_surface_try_from_buffer(buffer);
	if (scene_surface == NULL || scene_surface->surface != corners->root) {
		return;
	}
	wlr_scene_node_coords(&buffer->node, &corners->root_x, &corners->root_y);
	corners->root_width = scene_surface->surface->current.width;
	corners->root_height = scene_surface->surface->current.height;
}

static void sysc_scene_set_window_corners(struct wlr_scene_node *node,
		struct wlr_surface *root, int tl, int tr, int br, int bl) {
	struct sysc_corner_data data = {
		.root = root,
		.radii = corner_radii_new(tl, tr, br, bl),
	};
	wlr_scene_node_for_each_buffer(node, sysc_find_window_root_buffer, &data);
	if (data.root_width <= 0 || data.root_height <= 0) {
		return;
	}
	wlr_scene_node_for_each_buffer(node, sysc_set_surface_buffer_corners, &data);
}

static void sysc_scene_set_subsurface_clip(struct wlr_scene_node *node,
		bool enabled, int x, int y, int width, int height) {
	if (!enabled) {
		wlr_scene_subsurface_tree_set_clip(node, NULL);
		return;
	}
	struct wlr_box clip = { .x = x, .y = y, .width = width, .height = height };
	wlr_scene_subsurface_tree_set_clip(node, &clip);
}

static struct wlr_scene_node *sysc_scene_rect_create_node(
		struct wlr_scene_tree *parent, int width, int height, const float color[static 4]) {
	struct wlr_scene_rect *rect = wlr_scene_rect_create(parent, width, height, color);
	return rect == NULL ? NULL : &rect->node;
}

static void sysc_scene_rect_set_corner_radius_node(struct wlr_scene_node *node, int radius) {
	wlr_scene_rect_set_corner_radius(wlr_scene_rect_from_node(node), radius);
}

static void sysc_scene_rect_size_node(struct wlr_scene_node *node, int *width, int *height) {
	struct wlr_scene_rect *rect = wlr_scene_rect_from_node(node);
	*width = rect->width;
	*height = rect->height;
}

static void sysc_scene_shadow_size_node(struct wlr_scene_node *node, int *width, int *height) {
	struct wlr_scene_shadow *shadow = wlr_scene_shadow_from_node(node);
	*width = shadow->width;
	*height = shadow->height;
}

static void sysc_scene_rect_update_ring_node(struct wlr_scene_node *node,
		int x, int y, int width, int height, int border,
		int outer_tl, int outer_tr, int outer_br, int outer_bl,
		int inner_tl, int inner_tr, int inner_br, int inner_bl,
		const float color[static 4]) {
	struct wlr_scene_rect *rect = wlr_scene_rect_from_node(node);
	wlr_scene_node_set_position(node, x, y);
	wlr_scene_rect_set_size(rect, width, height);
	wlr_scene_rect_set_color(rect, color);
	wlr_scene_rect_set_corner_radii(rect, corner_radii_new(outer_tl, outer_tr, outer_br, outer_bl));
	struct clipped_region clip = {
		.area = { .x = border, .y = border,
			.width = width - border * 2, .height = height - border * 2 },
		.corners = corner_radii_new(inner_tl, inner_tr, inner_br, inner_bl),
	};
	wlr_scene_rect_set_clipped_region(rect, clip);
}

static void sysc_scene_rect_update_fill_node(struct wlr_scene_node *node,
		int x, int y, int width, int height,
		int tl, int tr, int br, int bl, const float color[static 4]) {
	struct wlr_scene_rect *rect = wlr_scene_rect_from_node(node);
	wlr_scene_node_set_position(node, x, y);
	wlr_scene_rect_set_size(rect, width, height);
	wlr_scene_rect_set_color(rect, color);
	wlr_scene_rect_set_corner_radii(rect, corner_radii_new(tl, tr, br, bl));
	wlr_scene_rect_set_clipped_region(rect, clipped_region_get_default());
}

static void sysc_scene_shadow_set_clip_node(struct wlr_scene_node *node,
		int x, int y, int width, int height, int tl, int tr, int br, int bl) {
	struct clipped_region clip = clipped_region_get_default();
	if (width > 0 && height > 0) {
		clip.area = (struct wlr_box){ .x = x, .y = y, .width = width, .height = height };
		clip.corners = corner_radii_new(tl, tr, br, bl);
	}
	wlr_scene_shadow_set_clipped_region(wlr_scene_shadow_from_node(node), clip);
}

static int sysc_scene_rect_clip_width(struct wlr_scene_node *node) {
	return wlr_scene_rect_from_node(node)->clipped_region.area.width;
}

static int sysc_scene_shadow_clip_width(struct wlr_scene_node *node) {
	return wlr_scene_shadow_from_node(node)->clipped_region.area.width;
}

struct sysc_snapshot_release {
	struct wlr_addon addon;
	struct wl_listener output_sample;
	struct wlr_buffer *buffer;
	struct wlr_linux_drm_syncobj_surface_v1_state commit;
};

static void sysc_snapshot_release_destroy(struct wlr_addon *addon) {
	struct sysc_snapshot_release *release = wl_container_of(addon, release, addon);
	wl_list_remove(&release->output_sample.link);
	wlr_addon_finish(addon);
	wlr_buffer_unlock(release->buffer);
	free(release);
}

static const struct wlr_addon_interface sysc_snapshot_release_impl = {
	.name = "sysc_snapshot_release",
	.destroy = sysc_snapshot_release_destroy,
};

static struct wlr_linux_drm_syncobj_surface_v1_state *sysc_scene_buffer_sample_commit(
		struct wlr_scene_buffer *buffer) {
	struct wlr_addon *addon = wlr_addon_find(&buffer->node.addons, NULL,
		&sysc_snapshot_release_impl);
	if (addon != NULL) {
		struct sysc_snapshot_release *release = wl_container_of(addon, release, addon);
		return &release->commit;
	}
	struct wlr_scene_surface *scene_surface = wlr_scene_surface_try_from_buffer(buffer);
	if (scene_surface == NULL || scene_surface->surface->buffer == NULL ||
			&scene_surface->surface->buffer->base != buffer->buffer) {
		return NULL;
	}
	struct wlr_linux_drm_syncobj_surface_v1_state *commit =
		wlr_linux_drm_syncobj_v1_get_surface_state(scene_surface->surface);
	if (commit == NULL || commit->acquire_timeline != buffer->WLR_PRIVATE.wait_timeline ||
			commit->acquire_point != buffer->WLR_PRIVATE.wait_point) {
		return NULL;
	}
	return commit;
}

// Animation shaders render outside the scene output pass. Use the same
// release bookkeeping with their own render completion point.
bool sysc_scene_buffer_add_release_point(struct wlr_scene_buffer *buffer,
		struct wlr_drm_syncobj_timeline *timeline, uint64_t point, struct wl_event_loop *loop) {
	struct wlr_linux_drm_syncobj_surface_v1_state *commit = sysc_scene_buffer_sample_commit(buffer);
	if (commit == NULL || commit->WLR_PRIVATE.release_merger == NULL) {
		return false;
	}
	return timeline != NULL && wlr_linux_drm_syncobj_v1_state_add_release_point(
		commit, timeline, point, loop);
}

static void sysc_snapshot_output_sample(struct wl_listener *listener, void *data) {
	struct sysc_snapshot_release *release = wl_container_of(listener, release, output_sample);
	const struct wlr_scene_output_sample_event *event = data;
	// Follow SceneFX surface sampling: wlroots waits for prospective scene
	// points to materialize, including when a later frame has to replace one.
	if (event->release_timeline != NULL && wlr_linux_drm_syncobj_v1_state_add_release_point(
			&release->commit, event->release_timeline, event->release_point,
			event->output->output->event_loop)) {
		return;
	}
	if (!event->direct_scanout) {
		// The draw already reached GL. Complete it before an untracked release.
		wlr_log(WLR_ERROR, "Waiting for a snapshot draw after release fence registration failed");
		glFinish();
	}
	// Direct scanout retains the DMA-BUF itself in the output state/backend.
}

static bool sysc_snapshot_retain_commit(struct wlr_scene_buffer *copy,
		struct wlr_linux_drm_syncobj_surface_v1_state *commit) {
	struct sysc_snapshot_release *release = calloc(1, sizeof(*release));
	if (release == NULL) {
		return false;
	}
	struct wlr_client_buffer *client = wlr_client_buffer_get(copy->buffer);
	struct wlr_buffer *buffer = client != NULL && client->source != NULL ? client->source : copy->buffer;
	release->buffer = wlr_buffer_lock(buffer);
	// Keep the original commit's merger until this buffer is released.
	// The live surface state can already refer to a different commit by
	// the next draw. Copy only the borrowed, now-retained merger pointer.
	if (!wlr_linux_drm_syncobj_v1_state_signal_release_with_buffer(commit, buffer)) {
		wlr_buffer_unlock(buffer);
		free(release);
		return false;
	}
	release->commit.WLR_PRIVATE.release_merger = commit->WLR_PRIVATE.release_merger;
	wlr_addon_init(&release->addon, &copy->node.addons, NULL, &sysc_snapshot_release_impl);
	release->output_sample.notify = sysc_snapshot_output_sample;
	wl_signal_add(&copy->events.output_sample, &release->output_sample);
	return true;
}

struct sysc_scene_clone_context {
	struct wlr_scene_tree *tree;
	int origin_x, origin_y;
	int count;
	bool failed;
};

static void sysc_clone_scene_buffer(struct wlr_scene_buffer *source,
		int x, int y, void *data) {
	struct sysc_scene_clone_context *context = data;
	if (context->failed || source->buffer == NULL) {
		return;
	}
	struct wlr_linux_drm_syncobj_surface_v1_state *commit = sysc_scene_buffer_sample_commit(source);
	bool track_release = commit != NULL && commit->WLR_PRIVATE.release_merger != NULL;
	if (source->WLR_PRIVATE.wait_timeline != NULL && !track_release &&
			wlr_client_buffer_get(source->buffer) != NULL) {
		context->failed = true;
		return;
	}
	struct wlr_scene_buffer *copy = wlr_scene_buffer_create(context->tree, NULL);
	if (copy == NULL) {
		context->failed = true;
		return;
	}
	// The snapshot reads the same client buffer, so it must wait on the
	// same acquire point even after the live node moves to another buffer.
	struct wlr_scene_buffer_set_buffer_options options = {
		.wait_timeline = source->WLR_PRIVATE.wait_timeline,
		.wait_point = source->WLR_PRIVATE.wait_point,
	};
	wlr_scene_buffer_set_buffer_with_options(copy, source->buffer, &options);
	if (track_release && !sysc_snapshot_retain_commit(copy, commit)) {
		context->failed = true;
		return;
	}
	wlr_scene_node_set_position(&copy->node, x - context->origin_x, y - context->origin_y);
	wlr_scene_buffer_set_transform(copy, source->transform);
	wlr_scene_buffer_set_opacity(copy, source->opacity);
	wlr_scene_buffer_set_filter_mode(copy, source->filter_mode);
	wlr_scene_buffer_set_corner_radii(copy, source->corners);
	if (source->src_box.width > 0 && source->src_box.height > 0) {
		wlr_scene_buffer_set_source_box(copy, &source->src_box);
	}
	if (source->dst_width > 0 && source->dst_height > 0) {
		wlr_scene_buffer_set_dest_size(copy, source->dst_width, source->dst_height);
	}
	context->count++;
}

static struct wlr_scene_tree *sysc_scene_clone_view(struct wlr_scene_tree *parent,
		struct wlr_scene_tree *source, int *count) {
	int origin_x = 0, origin_y = 0;
	if (!wlr_scene_node_coords(&source->node, &origin_x, &origin_y)) {
		*count = 0;
		return NULL;
	}
	struct wlr_scene_tree *copy = wlr_scene_tree_create(parent);
	if (copy == NULL) {
		*count = 0;
		return NULL;
	}
	wlr_scene_node_set_position(&copy->node, origin_x, origin_y);
	struct sysc_scene_clone_context context = {
		.tree = copy, .origin_x = origin_x, .origin_y = origin_y,
	};
	wlr_scene_node_for_each_buffer(&source->node, sysc_clone_scene_buffer, &context);
	*count = context.failed ? 0 : context.count;
	if (*count == 0) {
		wlr_scene_node_destroy(&copy->node);
		return NULL;
	}
	return copy;
}

static void sysc_test_snapshot_buffer_destroy(struct wlr_buffer *buffer) {
	(void)buffer;
}

static bool sysc_test_snapshot_acquire_point(void) {
	static const struct wlr_buffer_impl impl = {
		.destroy = sysc_test_snapshot_buffer_destroy,
	};
	// Keep one reference on the stack so this checks ownership without a DRM fd.
	struct wlr_drm_syncobj_timeline timeline = {.WLR_PRIVATE.n_refs = 1};
	struct wlr_buffer buffer;
	wlr_buffer_init(&buffer, &impl, 10, 10);
	struct wlr_scene *scene = wlr_scene_create();
	struct wlr_scene_tree *source = wlr_scene_tree_create(&scene->tree);
	struct wlr_scene_buffer *node = wlr_scene_buffer_create(source, NULL);
	struct wlr_scene_buffer_set_buffer_options options = {
		.wait_timeline = &timeline, .wait_point = 42,
	};
	wlr_scene_buffer_set_buffer_with_options(node, &buffer, &options);
	int count = 0;
	struct wlr_scene_tree *snapshot = sysc_scene_clone_view(&scene->tree, source, &count);
	wlr_scene_node_destroy(&source->node);
	bool ok = false;
	if (snapshot != NULL && count == 1) {
		struct wlr_scene_node *child = wl_container_of(snapshot->children.next, child, link);
		struct wlr_scene_buffer *copy = wlr_scene_buffer_from_node(child);
		ok = copy->WLR_PRIVATE.wait_timeline == &timeline &&
			copy->WLR_PRIVATE.wait_point == 42 && timeline.WLR_PRIVATE.n_refs == 2;
	}
	wlr_scene_node_destroy(&scene->tree.node);
	wlr_buffer_drop(&buffer);
	return ok && timeline.WLR_PRIVATE.n_refs == 1;
}

// Our SceneFX fork can round each corner of a shadow and give a blur its own
// noise and saturation. With the stock one a shadow takes the top-left radius.
typedef void (*sysc_shadow_corners_func)(struct wlr_scene_shadow *, struct fx_corner_radii);
typedef void (*sysc_blur_effects_func)(struct wlr_scene_blur *, float, float);

static void *sysc_scene_symbol(void **symbol, bool *looked, const char *name) {
	if (!*looked) {
		*looked = true;
		*symbol = dlsym(RTLD_DEFAULT, name);
	}
	return *symbol;
}

static void sysc_scene_shadow_set_corners(struct wlr_scene_shadow *shadow, int tl, int tr, int br, int bl) {
	static void *symbol;
	static bool looked;
	sysc_shadow_corners_func set = (sysc_shadow_corners_func)sysc_scene_symbol(&symbol, &looked,
		"wlr_scene_shadow_set_corner_radii");
	if (set != NULL) {
		set(shadow, corner_radii_new(tl, tr, br, bl));
	} else {
		wlr_scene_shadow_set_corner_radius(shadow, tl);
	}
}

static sysc_blur_effects_func sysc_blur_effects(void) {
	static void *symbol;
	static bool looked;
	return (sysc_blur_effects_func)sysc_scene_symbol(&symbol, &looked, "wlr_scene_blur_set_effects");
}

static bool sysc_can_set_blur_effects(void) {
	return sysc_blur_effects() != NULL;
}

static void sysc_scene_blur_set_effects(struct wlr_scene_node *node, float noise, float saturation) {
	sysc_blur_effects_func set = sysc_blur_effects();
	if (set != NULL) {
		set(wlr_scene_blur_from_node(node), noise, saturation);
	}
}

// Our SceneFX fork can keep a node inside a box in layout coordinates; the stock
// one cannot.
typedef void (*sysc_set_clip_box_func)(struct wlr_scene_node *, const struct wlr_box *);

static sysc_set_clip_box_func sysc_clip_box_func(void) {
	static sysc_set_clip_box_func set;
	static bool looked;
	if (!looked) {
		looked = true;
		set = (sysc_set_clip_box_func)dlsym(RTLD_DEFAULT, "wlr_scene_node_set_clip_box");
	}
	return set;
}

static bool sysc_can_clip_nodes(void) {
	return sysc_clip_box_func() != NULL;
}

static void sysc_scene_node_set_clip_box(struct wlr_scene_node *node,
		int x, int y, int width, int height) {
	sysc_set_clip_box_func set = sysc_clip_box_func();
	if (set != NULL) {
		struct wlr_box box = { .x = x, .y = y, .width = width, .height = height };
		set(node, &box);
	}
}

static int sysc_test_snapshot_release_point(void) {
	// Create the same merger as a client commit without requiring a DRM device.
	// These constructors are internal to wlroots and used here only for the test.
	struct wlr_drm_syncobj_merger *(*create)(struct wlr_drm_syncobj_timeline *, uint64_t) =
		dlsym(RTLD_DEFAULT, "wlr_drm_syncobj_merger_create");
	void (*unref)(struct wlr_drm_syncobj_merger *) =
		dlsym(RTLD_DEFAULT, "wlr_drm_syncobj_merger_unref");
	if (create == NULL || unref == NULL) {
		return -1;
	}
	static const struct wlr_buffer_impl impl = {
		.destroy = sysc_test_snapshot_buffer_destroy,
	};
	struct wlr_drm_syncobj_timeline timeline = {.drm_fd = -1, .WLR_PRIVATE.n_refs = 1};
	struct wlr_linux_drm_syncobj_surface_v1_state commit = {
		.WLR_PRIVATE.release_merger = create(&timeline, 42),
	};
	if (commit.WLR_PRIVATE.release_merger == NULL) {
		return 0;
	}
	struct wlr_buffer buffer;
	wlr_buffer_init(&buffer, &impl, 10, 10);
	struct wlr_scene *scene = wlr_scene_create();
	struct wlr_scene_buffer *copy = wlr_scene_buffer_create(&scene->tree, &buffer);
	bool ok = sysc_snapshot_retain_commit(copy, &commit);
	unref(commit.WLR_PRIVATE.release_merger);
	struct wlr_linux_drm_syncobj_surface_v1_state *sample_commit =
		sysc_scene_buffer_sample_commit(copy);
	ok = ok && sample_commit != NULL &&
		sample_commit->WLR_PRIVATE.release_merger == commit.WLR_PRIVATE.release_merger &&
		timeline.WLR_PRIVATE.n_refs == 2;
	wlr_scene_node_destroy(&scene->tree.node);
	wlr_buffer_drop(&buffer);
	return ok && timeline.WLR_PRIVATE.n_refs == 1;
}

struct sysc_scene_scale_context {
	int root_x, root_y;
	double ratio_x, ratio_y;
};

static void sysc_scale_scene_buffer(struct wlr_scene_buffer *buffer,
		int x, int y, void *data) {
	struct sysc_scene_scale_context *context = data;
	int width = buffer->dst_width, height = buffer->dst_height;
	if (width <= 0 || height <= 0) {
		width = buffer->buffer->width;
		height = buffer->buffer->height;
		if (buffer->transform == WL_OUTPUT_TRANSFORM_90 ||
				buffer->transform == WL_OUTPUT_TRANSFORM_270 ||
				buffer->transform == WL_OUTPUT_TRANSFORM_FLIPPED_90 ||
				buffer->transform == WL_OUTPUT_TRANSFORM_FLIPPED_270) {
			int swap = width;
			width = height;
			height = swap;
		}
	}
	int scaled_x = (int)lround((x - context->root_x) * context->ratio_x);
	int scaled_y = (int)lround((y - context->root_y) * context->ratio_y);
	int scaled_width = (int)lround(width * context->ratio_x);
	int scaled_height = (int)lround(height * context->ratio_y);
	if (scaled_width < 1) scaled_width = 1;
	if (scaled_height < 1) scaled_height = 1;
	wlr_scene_node_set_position(&buffer->node, scaled_x, scaled_y);
	wlr_scene_buffer_set_dest_size(buffer, scaled_width, scaled_height);
}

static void sysc_scene_scale_tree(struct wlr_scene_tree *tree,
		double ratio_x, double ratio_y) {
	int root_x = 0, root_y = 0;
	wlr_scene_node_coords(&tree->node, &root_x, &root_y);
	struct sysc_scene_scale_context context = {
		.root_x = root_x, .root_y = root_y,
		.ratio_x = ratio_x, .ratio_y = ratio_y,
	};
	wlr_scene_node_for_each_buffer(&tree->node, sysc_scale_scene_buffer, &context);
}

// The walk reaches disabled nodes too, unlike wlr_scene_node_for_each_buffer:
// a popup's tree stays disabled until the popup maps, and its buffers must
// already carry the parent's opacity then.
static void sysc_scene_node_set_opacity(struct wlr_scene_node *node, float opacity) {
	if (node->type == WLR_SCENE_NODE_BUFFER) {
		wlr_scene_buffer_set_opacity(wlr_scene_buffer_from_node(node), opacity);
	} else if (node->type == WLR_SCENE_NODE_TREE) {
		struct wlr_scene_node *child;
		wl_list_for_each(child, &wlr_scene_tree_from_node(node)->children, link) {
			sysc_scene_node_set_opacity(child, opacity);
		}
	}
}

static void sysc_scene_tree_set_opacity(struct wlr_scene_tree *tree, float opacity) {
	sysc_scene_node_set_opacity(&tree->node, opacity);
}

struct sysc_scene_opacity_ratio { float ratio; };

static void sysc_scene_multiply_buffer_opacity(struct wlr_scene_buffer *buffer,
		int x, int y, void *data) {
	(void)x; (void)y;
	struct sysc_scene_opacity_ratio *context = data;
	wlr_scene_buffer_set_opacity(buffer, buffer->opacity * context->ratio);
}

static void sysc_scene_tree_scale_opacity(struct wlr_scene_tree *tree, float ratio) {
	struct sysc_scene_opacity_ratio context = { .ratio = ratio };
	wlr_scene_node_for_each_buffer(&tree->node, sysc_scene_multiply_buffer_opacity, &context);
}

static void sysc_scene_tree_enable(struct wlr_scene_tree *tree, bool enabled) {
	wlr_scene_node_set_enabled(&tree->node, enabled);
}

static void sysc_scene_tree_set_position_node(struct wlr_scene_tree *tree, int x, int y) {
	wlr_scene_node_set_position(&tree->node, x, y);
}

struct sysc_scene_clip {
	int x, y, width, height;
	struct fx_corner_radii radii;
};

// sysc_clip_scene_buffer crops a buffer to the clip box, hiding it when it
// lies outside, and rounds the box's corners it reaches.
static void sysc_clip_scene_buffer(struct wlr_scene_buffer *buffer, int x, int y, void *data) {
	struct sysc_scene_clip *clip = data;
	int raw_width = buffer->WLR_PRIVATE.buffer_width;
	int raw_height = buffer->WLR_PRIVATE.buffer_height;
	if (raw_width <= 0 || raw_height <= 0) {
		return;
	}
	int width = buffer->dst_width, height = buffer->dst_height;
	if (width <= 0 || height <= 0) {
		width = (buffer->transform & 1) ? raw_height : raw_width;
		height = (buffer->transform & 1) ? raw_width : raw_height;
	}
	int left = x > clip->x ? x : clip->x;
	int top = y > clip->y ? y : clip->y;
	int right = x + width < clip->x + clip->width ? x + width : clip->x + clip->width;
	int bottom = y + height < clip->y + clip->height ? y + height : clip->y + clip->height;
	if (right <= left || bottom <= top) {
		wlr_scene_node_set_enabled(&buffer->node, false);
		return;
	}
	if (left != x || top != y || right != x + width || bottom != y + height) {
		struct wlr_fbox src = buffer->src_box;
		if (src.width <= 0 || src.height <= 0) {
			src = (struct wlr_fbox){ .width = raw_width, .height = raw_height };
		}
		struct wlr_fbox uv = {
			.x = (double)(left - x) / width, .y = (double)(top - y) / height,
			.width = (double)(right - left) / width, .height = (double)(bottom - top) / height,
		};
		wlr_fbox_transform(&uv, &uv, wlr_output_transform_invert(buffer->transform), 1, 1);
		struct wlr_fbox crop = {
			.x = src.x + uv.x * src.width, .y = src.y + uv.y * src.height,
			.width = uv.width * src.width, .height = uv.height * src.height,
		};
		wlr_scene_buffer_set_source_box(buffer, &crop);
		wlr_scene_buffer_set_dest_size(buffer, right - left, bottom - top);
		wlr_scene_node_set_position(&buffer->node, buffer->node.x + left - x, buffer->node.y + top - y);
	}
	int clip_right = clip->x + clip->width, clip_bottom = clip->y + clip->height;
	wlr_scene_buffer_set_corner_radii(buffer, corner_radii_new(
		left == clip->x && top == clip->y ? clip->radii.top_left : 0,
		right == clip_right && top == clip->y ? clip->radii.top_right : 0,
		right == clip_right && bottom == clip_bottom ? clip->radii.bottom_right : 0,
		left == clip->x && bottom == clip_bottom ? clip->radii.bottom_left : 0));
}

static void sysc_scene_node_position(struct wlr_scene_node *node, int *x, int *y) {
	*x = node->x;
	*y = node->y;
}

static void sysc_scene_clip_tree(struct wlr_scene_tree *tree, int x, int y, int width, int height,
		int tl, int tr, int br, int bl) {
	struct sysc_scene_clip clip = {
		.x = x, .y = y, .width = width, .height = height,
		.radii = corner_radii_new(tl, tr, br, bl),
	};
	wlr_scene_node_for_each_buffer(&tree->node, sysc_clip_scene_buffer, &clip);
}

struct sysc_scene_buffer_probe {
	int width, height;
	int origin_x, origin_y;
	float opacity;
	uint16_t corner_radii[4];
	bool corner_radii_found;
	struct wlr_surface *surface;
	int surface_x, surface_y, surface_width, surface_height;
	uint16_t surface_corner_radii[4];
	bool surface_found;
	bool found;
};

struct sysc_scene_bounds_probe {
	int origin_x, origin_y;
	int left, top, right, bottom;
	bool found;
};

static void sysc_scene_accumulate_buffer_bounds(struct wlr_scene_buffer *buffer,
		int x, int y, void *data) {
	if (buffer->buffer == NULL) {
		return;
	}
	struct sysc_scene_bounds_probe *probe = data;
	int width = buffer->dst_width, height = buffer->dst_height;
	if (width <= 0 || height <= 0) {
		width = buffer->buffer->width;
		height = buffer->buffer->height;
		if (buffer->transform == WL_OUTPUT_TRANSFORM_90 ||
				buffer->transform == WL_OUTPUT_TRANSFORM_270 ||
				buffer->transform == WL_OUTPUT_TRANSFORM_FLIPPED_90 ||
				buffer->transform == WL_OUTPUT_TRANSFORM_FLIPPED_270) {
			int swap = width;
			width = height;
			height = swap;
		}
	}
	x -= probe->origin_x;
	y -= probe->origin_y;
	if (!probe->found) {
		probe->left = x;
		probe->top = y;
		probe->right = x + width;
		probe->bottom = y + height;
		probe->found = true;
		return;
	}
	if (x < probe->left) probe->left = x;
	if (y < probe->top) probe->top = y;
	if (x + width > probe->right) probe->right = x + width;
	if (y + height > probe->bottom) probe->bottom = y + height;
}

static void sysc_scene_tree_bounds(struct wlr_scene_tree *tree,
		struct sysc_scene_bounds_probe *probe) {
	wlr_scene_node_coords(&tree->node, &probe->origin_x, &probe->origin_y);
	wlr_scene_node_for_each_buffer(&tree->node, sysc_scene_accumulate_buffer_bounds, probe);
}

static void sysc_scene_probe_buffer(struct wlr_scene_buffer *buffer,
		int x, int y, void *data) {
	(void)x; (void)y;
	struct sysc_scene_buffer_probe *probe = data;
	if (buffer->buffer == NULL) {
		return;
	}
	if (!probe->found) {
		probe->width = buffer->dst_width > 0 ? buffer->dst_width : buffer->buffer->width;
		probe->height = buffer->dst_height > 0 ? buffer->dst_height : buffer->buffer->height;
		probe->opacity = buffer->opacity;
		probe->found = true;
	}
	if (!probe->corner_radii_found &&
			(buffer->corners.top_left || buffer->corners.top_right || buffer->corners.bottom_right || buffer->corners.bottom_left)) {
		probe->corner_radii[0] = buffer->corners.top_left;
		probe->corner_radii[1] = buffer->corners.top_right;
		probe->corner_radii[2] = buffer->corners.bottom_right;
		probe->corner_radii[3] = buffer->corners.bottom_left;
		probe->corner_radii_found = true;
	}
	struct wlr_scene_surface *scene_surface = wlr_scene_surface_try_from_buffer(buffer);
	if (probe->surface != NULL && scene_surface != NULL && scene_surface->surface == probe->surface) {
		probe->surface_x = x - probe->origin_x;
		probe->surface_y = y - probe->origin_y;
		probe->surface_width = buffer->dst_width > 0 ? buffer->dst_width : buffer->buffer->width;
		probe->surface_height = buffer->dst_height > 0 ? buffer->dst_height : buffer->buffer->height;
		probe->surface_corner_radii[0] = buffer->corners.top_left;
		probe->surface_corner_radii[1] = buffer->corners.top_right;
		probe->surface_corner_radii[2] = buffer->corners.bottom_right;
		probe->surface_corner_radii[3] = buffer->corners.bottom_left;
		probe->surface_found = true;
	}
}

static void sysc_scene_tree_probe(struct wlr_scene_tree *tree,
		struct sysc_scene_buffer_probe *probe) {
	wlr_scene_node_coords(&tree->node, &probe->origin_x, &probe->origin_y);
	wlr_scene_node_for_each_buffer(&tree->node, sysc_scene_probe_buffer, probe);
}

// SceneFX forks struct wlr_scene, so Go code here never names it.
static void sysc_scene_set_blur_data(void *scene, int passes, int radius, float noise,
		float saturation) {
	wlr_scene_set_blur_data(scene, passes, radius, noise, 1.0f, 1.0f, saturation);
}

static void sysc_scene_blur_box(struct wlr_scene_node *node, int *x, int *y, int *width, int *height) {
	struct wlr_scene_blur *blur = wlr_scene_blur_from_node(node);
	*x = node->x;
	*y = node->y;
	*width = blur->width;
	*height = blur->height;
}

static void sysc_scene_blur_set_corners(struct wlr_scene_node *node, int tl, int tr, int br, int bl) {
	wlr_scene_blur_set_corner_radii(wlr_scene_blur_from_node(node), corner_radii_new(tl, tr, br, bl));
}

static int sysc_scene_blur_top_left_corner(struct wlr_scene_node *node) {
	return wlr_scene_blur_from_node(node)->corners.top_left;
}

static void *sysc_scene_node_destroy_signal(struct wlr_scene_node *node) {
	return &node->events.destroy;
}

// sysc_surface_has_pacing_output is wlroots' get_surface_frame_pacing_output
// (types/scene/surface.c) as a test: an output repaint answers a surface's
// frame callbacks only through an unsuspended output the surface has entered.
// A disabled, fully covered or offscreen buffer leaves every output.
static bool sysc_surface_has_pacing_output(struct wlr_surface *surface) {
	struct wlr_surface_output *surface_output;
	wl_list_for_each(surface_output, &surface->current_outputs, link) {
		if (!surface_output->WLR_PRIVATE.suspended) {
			return true;
		}
	}
	return false;
}

// sysc_scene_node_send_fallback_frame_done walks disabled subtrees too, which
// wlr_scene_node_for_each_buffer skips: hidden workspaces are disabled trees.
static void sysc_scene_node_send_fallback_frame_done(struct wlr_scene_node *node,
		const struct timespec *now) {
	if (node->type == WLR_SCENE_NODE_TREE) {
		struct wlr_scene_tree *tree = wlr_scene_tree_from_node(node);
		struct wlr_scene_node *child;
		wl_list_for_each(child, &tree->children, link) {
			sysc_scene_node_send_fallback_frame_done(child, now);
		}
		return;
	}
	if (node->type != WLR_SCENE_NODE_BUFFER) {
		return;
	}
	struct wlr_scene_surface *scene_surface =
		wlr_scene_surface_try_from_buffer(wlr_scene_buffer_from_node(node));
	if (scene_surface == NULL || !scene_surface->surface->mapped ||
			sysc_surface_has_pacing_output(scene_surface->surface)) {
		return;
	}
	wlr_surface_send_frame_done(scene_surface->surface, now);
}

// sysc_scene_tree_on_output reports whether an output shows any surface of the
// tree.
static bool sysc_scene_tree_on_output(struct wlr_scene_node *node) {
	if (node->type == WLR_SCENE_NODE_TREE) {
		struct wlr_scene_node *child;
		wl_list_for_each(child, &wlr_scene_tree_from_node(node)->children, link) {
			if (sysc_scene_tree_on_output(child)) {
				return true;
			}
		}
		return false;
	}
	if (node->type != WLR_SCENE_NODE_BUFFER) {
		return false;
	}
	struct wlr_scene_surface *scene_surface =
		wlr_scene_surface_try_from_buffer(wlr_scene_buffer_from_node(node));
	return scene_surface != NULL && sysc_surface_has_pacing_output(scene_surface->surface);
}

static void sysc_scene_send_fallback_frame_done(void *node) {
	struct timespec now;
	clock_gettime(CLOCK_MONOTONIC, &now);
	sysc_scene_node_send_fallback_frame_done(node, &now);
}
*/
import "C"

import (
	"log"
	"slices"
	"sync"
	"unsafe"

	"github.com/Nomadcxx/sysc-compositor/internal/layout"
)

func createSceneFXRenderer(backend unsafe.Pointer) unsafe.Pointer {
	return unsafe.Pointer(C.fx_renderer_create((*C.struct_wlr_backend)(backend)))
}

func (c *Compositor) createAppearanceTrees() bool {
	c.windowShadowTree = C.wlr_scene_tree_create(&c.scene.tree)
	c.windowAnimationTree = C.wlr_scene_tree_create(&c.scene.tree)
	c.windowBorderTree = C.wlr_scene_tree_create(&c.scene.tree)
	c.windowFocusTree = C.wlr_scene_tree_create(&c.scene.tree)
	c.tabIndicatorTree = C.wlr_scene_tree_create(&c.scene.tree)
	c.backgroundTree = C.wlr_scene_tree_create(&c.scene.tree)
	c.backdropLayerTree = C.wlr_scene_tree_create(&c.scene.tree)
	c.blurBackdropTree = C.wlr_scene_tree_create(&c.scene.tree)
	if c.windowShadowTree == nil || c.windowAnimationTree == nil || c.windowBorderTree == nil ||
		c.windowFocusTree == nil || c.tabIndicatorTree == nil || c.backgroundTree == nil ||
		c.backdropLayerTree == nil || c.blurBackdropTree == nil {
		return false
	}
	// Niri's backdrop draws under the workspace background colour, which an
	// opaque colour hides outside the overview.
	C.wlr_scene_node_place_below(&c.backgroundTree.node, &c.layerTrees[layerBackground].node)
	C.wlr_scene_node_place_below(&c.backdropLayerTree.node, &c.backgroundTree.node)
	C.wlr_scene_node_place_above(&c.blurBackdropTree.node, &c.layerTrees[layerBackground].node)
	// For tiled windows: shadows, borders, then animation snapshots, which stand
	// in for hidden windows. A client-decorated window's border fills its
	// whole tile and would cover a snapshot drawn under it.
	C.wlr_scene_node_place_below(&c.windowShadowTree.node, &c.layerTrees[layerWindows].node)
	C.wlr_scene_node_place_below(&c.windowBorderTree.node, &c.layerTrees[layerWindows].node)
	C.wlr_scene_node_place_below(&c.windowAnimationTree.node, &c.layerTrees[layerWindows].node)
	C.wlr_scene_node_place_below(&c.windowFocusTree.node, &c.layerTrees[layerTop].node)
	C.wlr_scene_node_place_below(&c.tabIndicatorTree.node, &c.layerTrees[layerTop].node)
	return true
}

func (c *Compositor) windowAnimationLayer(view *toplevelView) *C.struct_wlr_scene_tree {
	if view.floating {
		return c.layerTrees[layerFloatingWindows]
	}
	return c.windowAnimationTree
}

// Keep each floating window's underlays immediately beneath its content.
// Both window layers are at (0, 0), so reparenting preserves layout coordinates.
func (c *Compositor) syncViewStacking(view *toplevelView) {
	parent := c.layerTrees[layerWindows]
	if view.floating {
		parent = c.layerTrees[layerFloatingWindows]
	}
	next := &view.tree.node
	C.wlr_scene_node_reparent(next, parent)
	under := func(pointer unsafe.Pointer, tiledLayer *C.struct_wlr_scene_tree) {
		if pointer == nil {
			return
		}
		node := (*C.struct_wlr_scene_node)(pointer)
		if view.floating {
			C.wlr_scene_node_reparent(node, parent)
			C.wlr_scene_node_place_below(node, next)
			next = node
		} else {
			C.wlr_scene_node_reparent(node, tiledLayer)
		}
	}
	if c.animationShaders != nil {
		for _, property := range []string{"open-opacity", "resize-shader"} {
			if effect := c.animationShaders.effects[animationKey{owner: view.id, property: property}]; effect != nil {
				under(unsafe.Pointer(&effect.node.node), c.windowAnimationTree)
			}
		}
	}
	under(view.resizeSnapshot, c.windowAnimationTree)
	under(view.borderNode, c.windowBorderTree)
	under(view.shadowNode, c.windowShadowTree)
	if view.closeSnapshot != nil {
		C.wlr_scene_node_reparent((*C.struct_wlr_scene_node)(view.closeSnapshot), c.windowAnimationLayer(view))
	}
}

// stackFloatingViews draws the floating views in order, bottom first. Whatever
// else is in their layer, such as a closing window's snapshot, stays above them.
func (c *Compositor) stackFloatingViews(order []uint64) {
	if slices.Equal(order, c.floatingOrder) {
		return
	}
	c.floatingOrder = order
	views := make(map[uint64]*toplevelView, len(order))
	for _, view := range c.views {
		if view != nil && view.tree != nil && view.floating {
			views[view.id] = view
		}
	}
	for _, id := range slices.Backward(order) {
		if view := views[id]; view != nil {
			C.wlr_scene_node_lower_to_bottom(&view.tree.node)
			c.syncViewStacking(view)
		}
	}
}

func (c *Compositor) usesSceneFXRenderer() bool {
	return c.renderer != nil && C.fx_get_renderer(c.renderer) != nil
}

func sceneFXCreateShadow(parent unsafe.Pointer, width, height, radius int, softness float64, color [4]float32) unsafe.Pointer {
	rgba := [4]C.float{C.float(color[0]), C.float(color[1]), C.float(color[2]), C.float(color[3])}
	shadow := C.wlr_scene_shadow_create((*C.struct_wlr_scene_tree)(parent),
		C.int(width), C.int(height), C.int(radius), C.float(softness), &rgba[0])
	return unsafe.Pointer(shadow)
}

func sceneFXCreateRoundedRect(parent unsafe.Pointer, width, height, radius int, color [4]float32) unsafe.Pointer {
	rgba := [4]C.float{C.float(color[0]), C.float(color[1]), C.float(color[2]), C.float(color[3])}
	node := C.sysc_scene_rect_create_node((*C.struct_wlr_scene_tree)(parent),
		C.int(width), C.int(height), &rgba[0])
	if node == nil {
		return nil
	}
	C.sysc_scene_rect_set_corner_radius_node(node, C.int(radius))
	return unsafe.Pointer(node)
}

func sceneFXCreateRect(parent unsafe.Pointer, width, height int, color [4]float32) unsafe.Pointer {
	rgba := [4]C.float{C.float(color[0]), C.float(color[1]), C.float(color[2]), C.float(color[3])}
	return unsafe.Pointer(C.sysc_scene_rect_create_node((*C.struct_wlr_scene_tree)(parent), C.int(width), C.int(height), &rgba[0]))
}

// sceneFXSetBlurData sets the scene-wide blur. Brightness and contrast stay
// neutral; Niri's blur section has no setting for them.
func sceneFXSetBlurData(scene unsafe.Pointer, passes, radius int, noise, saturation float64) {
	C.sysc_scene_set_blur_data(scene, C.int(passes), C.int(radius), C.float(noise), C.float(saturation))
}

func sceneFXCreateBlurNode(parent unsafe.Pointer, width, height int) unsafe.Pointer {
	blur := C.wlr_scene_blur_create((*C.struct_wlr_scene_tree)(parent), C.int(width), C.int(height))
	if blur == nil {
		return nil
	}
	return unsafe.Pointer(&blur.node)
}

// sceneFXOwnBlurEffects reports whether a blur can have its own noise and
// saturation.
func sceneFXOwnBlurEffects() bool { return bool(C.sysc_can_set_blur_effects()) }

var logSceneBlurEffects = sync.OnceFunc(func() {
	log.Print("sysc-compositor: background-effect noise and saturation need the sysc build of SceneFX; using the blur section's")
})

// sceneFXSetBlurEffects gives a blur its own noise and saturation, or the
// blur section's where nil. The stock SceneFX always draws the section's.
func sceneFXSetBlurEffects(node unsafe.Pointer, noise, saturation *float64) {
	value := func(own *float64) C.float {
		if own == nil {
			return -1
		}
		return C.float(*own)
	}
	if (noise != nil || saturation != nil) && !sceneFXOwnBlurEffects() {
		logSceneBlurEffects()
	}
	C.sysc_scene_blur_set_effects((*C.struct_wlr_scene_node)(node), value(noise), value(saturation))
}

func sceneFXPlaceBelow(node, sibling unsafe.Pointer) {
	C.wlr_scene_node_place_below((*C.struct_wlr_scene_node)(node), (*C.struct_wlr_scene_node)(sibling))
}

func sceneFXRectUpdateRing(node unsafe.Pointer, x, y, width, height, border int,
	outer, inner [4]uint16, color [4]float32) {
	rgba := [4]C.float{C.float(color[0]), C.float(color[1]), C.float(color[2]), C.float(color[3])}
	C.sysc_scene_rect_update_ring_node((*C.struct_wlr_scene_node)(node),
		C.int(x), C.int(y), C.int(width), C.int(height), C.int(border),
		C.int(outer[0]), C.int(outer[1]), C.int(outer[2]), C.int(outer[3]),
		C.int(inner[0]), C.int(inner[1]), C.int(inner[2]), C.int(inner[3]), &rgba[0])
}

// sceneFXRectIgnoreInput keeps a drawn rectangle out of pointer hit tests,
// so the surface under it still takes the pointer.
func sceneFXRectIgnoreInput(node unsafe.Pointer) {
	if node != nil {
		C.wlr_scene_rect_from_node((*C.struct_wlr_scene_node)(node)).accepts_input = false
	}
}

// sceneFXNodeLowerToBottom puts a node under its siblings.
func sceneFXNodeLowerToBottom(node unsafe.Pointer) {
	if node != nil {
		C.wlr_scene_node_lower_to_bottom((*C.struct_wlr_scene_node)(node))
	}
}

// sceneFXBackgroundChanged compares the pixels and geometry of an output fill.
func sceneFXBackgroundChanged(node unsafe.Pointer, x, y, width, height int, color [4]float32, enabled bool) bool {
	n := (*C.struct_wlr_scene_node)(node)
	r := C.wlr_scene_rect_from_node(n)
	return n.enabled != C.bool(enabled) || n.x != C.int(x) || n.y != C.int(y) ||
		r.width != C.int(width) || r.height != C.int(height) ||
		r.color != [4]C.float{C.float(color[0]), C.float(color[1]), C.float(color[2]), C.float(color[3])}
}

// sceneFXRectUpdateFill draws the whole rectangle, with no cut-out.
func sceneFXRectUpdateFill(node unsafe.Pointer, x, y, width, height int, radii [4]uint16, color [4]float32) {
	rgba := [4]C.float{C.float(color[0]), C.float(color[1]), C.float(color[2]), C.float(color[3])}
	C.sysc_scene_rect_update_fill_node((*C.struct_wlr_scene_node)(node),
		C.int(x), C.int(y), C.int(width), C.int(height),
		C.int(radii[0]), C.int(radii[1]), C.int(radii[2]), C.int(radii[3]), &rgba[0])
}

// sceneFXShadowClip cuts the shadow out of a node-relative rectangle; an empty
// rectangle removes the cut-out.
func sceneFXShadowClip(node unsafe.Pointer, x, y, width, height int, radii [4]uint16) {
	C.sysc_scene_shadow_set_clip_node((*C.struct_wlr_scene_node)(node),
		C.int(x), C.int(y), C.int(width), C.int(height),
		C.int(radii[0]), C.int(radii[1]), C.int(radii[2]), C.int(radii[3]))
}

// sceneFXRectClipWidth and sceneFXShadowClipWidth report the width of a node's
// cut-out, zero when it has none.
func sceneFXRectClipWidth(node unsafe.Pointer) int {
	return int(C.sysc_scene_rect_clip_width((*C.struct_wlr_scene_node)(node)))
}

func sceneFXShadowClipWidth(node unsafe.Pointer) int {
	return int(C.sysc_scene_shadow_clip_width((*C.struct_wlr_scene_node)(node)))
}

func sceneFXShadowUpdate(node unsafe.Pointer, x, y, width, height int, radii [4]uint16, softness float64, color [4]float32) {
	shadow := (*C.struct_wlr_scene_shadow)(node)
	rgba := [4]C.float{C.float(color[0]), C.float(color[1]), C.float(color[2]), C.float(color[3])}
	C.wlr_scene_node_set_position(&shadow.node, C.int(x), C.int(y))
	C.wlr_scene_shadow_set_size(shadow, C.int(width), C.int(height))
	C.sysc_scene_shadow_set_corners(shadow, C.int(radii[0]), C.int(radii[1]), C.int(radii[2]), C.int(radii[3]))
	C.wlr_scene_shadow_set_blur_sigma(shadow, C.float(softness))
	C.wlr_scene_shadow_set_color(shadow, &rgba[0])
}

func sceneFXSetNodeEnabled(node unsafe.Pointer, enabled bool) {
	if node != nil {
		C.wlr_scene_node_set_enabled((*C.struct_wlr_scene_node)(node), C.bool(enabled))
	}
}

func sceneFXNodeEnabled(node unsafe.Pointer) bool {
	if node == nil {
		return false
	}
	var x, y C.int
	return bool(C.wlr_scene_node_coords((*C.struct_wlr_scene_node)(node), &x, &y))
}

// sceneFXSendFallbackFrameDone answers the frame callbacks of every mapped
// surface no output repaint reaches.
func sceneFXSendFallbackFrameDone(node unsafe.Pointer) {
	C.sysc_scene_send_fallback_frame_done(node)
}

// sceneFXTreeOnOutput reports whether an output shows any surface of a tree.
func sceneFXTreeOnOutput(tree unsafe.Pointer) bool {
	return bool(C.sysc_scene_tree_on_output((*C.struct_wlr_scene_node)(tree)))
}

// sceneFXNodeDestroySignal is the node's destroy signal, for a listener.
func sceneFXNodeDestroySignal(node unsafe.Pointer) unsafe.Pointer {
	return C.sysc_scene_node_destroy_signal((*C.struct_wlr_scene_node)(node))
}

func sceneFXNodeDestroy(node unsafe.Pointer) {
	if node != nil {
		C.wlr_scene_node_destroy((*C.struct_wlr_scene_node)(node))
	}
}

func sceneFXSetWindowCorners(node, surface unsafe.Pointer, radii [4]uint16) {
	C.sysc_scene_set_window_corners((*C.struct_wlr_scene_node)(node), (*C.struct_wlr_surface)(surface),
		C.int(radii[0]), C.int(radii[1]), C.int(radii[2]), C.int(radii[3]))
}

func sceneFXSetBlurCorners(node unsafe.Pointer, radii [4]uint16) {
	C.sysc_scene_blur_set_corners((*C.struct_wlr_scene_node)(node),
		C.int(radii[0]), C.int(radii[1]), C.int(radii[2]), C.int(radii[3]))
}

// sceneFXBlurTopLeftCorner is a blur node's top-left corner radius.
func sceneFXBlurTopLeftCorner(node unsafe.Pointer) int {
	return int(C.sysc_scene_blur_top_left_corner((*C.struct_wlr_scene_node)(node)))
}

// sceneFXBlurBox is a blur node's position in its parent and its size.
func sceneFXBlurBox(node unsafe.Pointer) rect {
	var x, y, width, height C.int
	C.sysc_scene_blur_box((*C.struct_wlr_scene_node)(node), &x, &y, &width, &height)
	return rect{int(x), int(y), int(width), int(height)}
}

func sceneFXRectSize(node unsafe.Pointer) (int, int) {
	if node == nil {
		return 0, 0
	}
	var width, height C.int
	C.sysc_scene_rect_size_node((*C.struct_wlr_scene_node)(node), &width, &height)
	return int(width), int(height)
}

func sceneFXShadowSize(node unsafe.Pointer) (int, int) {
	if node == nil {
		return 0, 0
	}
	var width, height C.int
	C.sysc_scene_shadow_size_node((*C.struct_wlr_scene_node)(node), &width, &height)
	return int(width), int(height)
}

func sceneFXSetSubsurfaceClip(node unsafe.Pointer, enabled bool, x, y, width, height int) {
	C.sysc_scene_set_subsurface_clip((*C.struct_wlr_scene_node)(node), C.bool(enabled),
		C.int(x), C.int(y), C.int(width), C.int(height))
}

func sceneFXNodeSetPosition(node unsafe.Pointer, x, y int) {
	C.wlr_scene_node_set_position((*C.struct_wlr_scene_node)(node), C.int(x), C.int(y))
}

// sceneFXNodePosition is node's offset from its parent tree.
func sceneFXNodePosition(node unsafe.Pointer) (int, int) {
	var x, y C.int
	C.sysc_scene_node_position((*C.struct_wlr_scene_node)(node), &x, &y)
	return int(x), int(y)
}

func sceneFXCloneView(parent, source unsafe.Pointer) (unsafe.Pointer, int) {
	var count C.int
	tree := C.sysc_scene_clone_view((*C.struct_wlr_scene_tree)(parent),
		(*C.struct_wlr_scene_tree)(source), &count)
	return unsafe.Pointer(tree), int(count)
}

func sceneFXSnapshotReleasePointForTest() int { return int(C.sysc_test_snapshot_release_point()) }

func sceneFXSnapshotAcquirePointForTest() bool { return bool(C.sysc_test_snapshot_acquire_point()) }

func sceneFXScaleTree(tree unsafe.Pointer, previousX, previousY, x, y float64) {
	if tree == nil || previousX <= 0 || previousY <= 0 || x <= 0 || y <= 0 {
		return
	}
	C.sysc_scene_scale_tree((*C.struct_wlr_scene_tree)(tree),
		C.double(x/previousX), C.double(y/previousY))
}

func sceneFXSetTreeOpacity(tree unsafe.Pointer, opacity float64) {
	if tree != nil {
		C.sysc_scene_tree_set_opacity((*C.struct_wlr_scene_tree)(tree), C.float(opacity))
	}
}

func sceneFXScaleTreeOpacity(tree unsafe.Pointer, ratio float64) {
	if tree != nil {
		C.sysc_scene_tree_scale_opacity((*C.struct_wlr_scene_tree)(tree), C.float(ratio))
	}
}

func sceneFXTreeSetEnabled(tree unsafe.Pointer, enabled bool) {
	if tree != nil {
		C.sysc_scene_tree_enable((*C.struct_wlr_scene_tree)(tree), C.bool(enabled))
	}
}

func sceneFXTreeSetPosition(tree unsafe.Pointer, x, y int) {
	if tree != nil {
		C.sysc_scene_tree_set_position_node((*C.struct_wlr_scene_tree)(tree), C.int(x), C.int(y))
	}
}

func sceneFXTreeFirstBuffer(tree unsafe.Pointer) (width, height int, opacity float64, found bool) {
	if tree == nil {
		return 0, 0, 0, false
	}
	var probe C.struct_sysc_scene_buffer_probe
	C.sysc_scene_tree_probe((*C.struct_wlr_scene_tree)(tree), &probe)
	return int(probe.width), int(probe.height), float64(probe.opacity), bool(probe.found)
}

// sceneFXClipTree crops every buffer in tree, whose coordinates start at its
// own origin, to box and rounds box's corners by radii.
func sceneFXClipTree(tree unsafe.Pointer, box rect, radii [4]uint16) {
	if tree == nil {
		return
	}
	C.sysc_scene_clip_tree((*C.struct_wlr_scene_tree)(tree), C.int(box.x), C.int(box.y),
		C.int(box.w), C.int(box.h), C.int(radii[0]), C.int(radii[1]), C.int(radii[2]), C.int(radii[3]))
}

func sceneFXTreeBounds(tree unsafe.Pointer) (bounds rect, found bool) {
	if tree == nil {
		return rect{}, false
	}
	var probe C.struct_sysc_scene_bounds_probe
	C.sysc_scene_tree_bounds((*C.struct_wlr_scene_tree)(tree), &probe)
	return rect{
		x: int(probe.left), y: int(probe.top),
		w: int(probe.right - probe.left), h: int(probe.bottom - probe.top),
	}, bool(probe.found)
}

func sceneFXTreeRoundedBufferCornerRadii(tree unsafe.Pointer) [4]uint16 {
	var probe C.struct_sysc_scene_buffer_probe
	if tree != nil {
		C.sysc_scene_tree_probe((*C.struct_wlr_scene_tree)(tree), &probe)
	}
	return [4]uint16{
		uint16(probe.corner_radii[0]), uint16(probe.corner_radii[1]),
		uint16(probe.corner_radii[2]), uint16(probe.corner_radii[3]),
	}
}

func sceneFXSurfaceCornerRadii(tree, surface unsafe.Pointer) ([4]uint16, bool) {
	if tree == nil || surface == nil {
		return [4]uint16{}, false
	}
	var probe C.struct_sysc_scene_buffer_probe
	probe.surface = (*C.struct_wlr_surface)(surface)
	C.sysc_scene_tree_probe((*C.struct_wlr_scene_tree)(tree), &probe)
	return [4]uint16{
		uint16(probe.surface_corner_radii[0]), uint16(probe.surface_corner_radii[1]),
		uint16(probe.surface_corner_radii[2]), uint16(probe.surface_corner_radii[3]),
	}, bool(probe.surface_found)
}

func sceneFXSurfaceBounds(tree, surface unsafe.Pointer) (rect, bool) {
	if tree == nil || surface == nil {
		return rect{}, false
	}
	var probe C.struct_sysc_scene_buffer_probe
	probe.surface = (*C.struct_wlr_surface)(surface)
	C.sysc_scene_tree_probe((*C.struct_wlr_scene_tree)(tree), &probe)
	return rect{
		x: int(probe.surface_x), y: int(probe.surface_y),
		w: int(probe.surface_width), h: int(probe.surface_height),
	}, bool(probe.surface_found)
}

// sceneFXCanClipNodes reports whether sceneFXSetClipBox does anything.
func sceneFXCanClipNodes() bool {
	return bool(C.sysc_can_clip_nodes())
}

// sceneFXSetClipBox keeps a node inside box, in layout coordinates; an empty box
// ends that.
func sceneFXSetClipBox(node unsafe.Pointer, box layout.Bounds) {
	if node != nil {
		C.sysc_scene_node_set_clip_box((*C.struct_wlr_scene_node)(node),
			C.int(box.X), C.int(box.Y), C.int(box.Width), C.int(box.Height))
	}
}
