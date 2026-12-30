package perf

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestBenchmarkDiagnostics(t *testing.T) {
	if s, err := Start(""); err != nil || s != nil || Enabled() {
		t.Fatalf("disabled diagnostics: %v %v", s, err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "perf.sock")
	s, err := Start(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("socket permissions: %v %v", info, err)
	}
	RecordSnapshot(time.Now().Add(-time.Millisecond))
	OutputFrame(true, time.Millisecond)
	OutputFrame(false, time.Millisecond)
	RecordBlurCacheRebuild()
	OutputPresent(true, 0x9)
	OutputPresent(false, 0)
	FrameShown(0, 4*time.Millisecond)
	FrameShown(2, 20*time.Millisecond)
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &now); err != nil {
		t.Fatal(err)
	}
	nowMS := uint32(now.Nano() / int64(time.Millisecond))
	RecordInputDelay(InputMotion, nowMS-5)
	RecordInputDelay(InputMotion, nowMS-30)
	RecordInputDelay(InputMotion, nowMS+1000)
	RecordInputDelay(InputKey, nowMS-120_000)
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) { return net.Dial("unix", path) },
	}}
	defer client.CloseIdleConnections()
	response, err := client.Get("http://localhost/metrics")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Snapshots         uint64         `json:"snapshots"`
		SnapshotNS        uint64         `json:"snapshot_ns"`
		OutputFrames      uint64         `json:"output_frames"`
		SceneCommits      uint64         `json:"scene_commits"`
		SceneWorkNS       uint64         `json:"scene_work_ns"`
		BlurCacheRebuilds uint64         `json:"blur_cache_rebuilds"`
		Presented         uint64         `json:"presented"`
		Discarded         uint64         `json:"discarded"`
		ZeroCopy          uint64         `json:"zero_copy_presents"`
		TimedFrames       uint64         `json:"timed_frames"`
		MissedRefreshes   uint64         `json:"missed_refreshes"`
		DrawToShowNS      uint64         `json:"draw_to_show_ns"`
		Runtime           map[string]any `json:"runtime"`
		InputDelay        map[string]struct {
			Count  uint64   `json:"count"`
			SumMS  uint64   `json:"sum_ms"`
			MaxMS  uint64   `json:"max_ms"`
			Slow   uint64   `json:"over_20ms"`
			Bounds []uint64 `json:"bounds_ms"`
			Counts []uint64 `json:"counts"`
		} `json:"input_delay"`
	}
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if got.Snapshots != 1 || got.SnapshotNS < 1e6 || got.OutputFrames != 2 || got.SceneCommits != 1 || len(got.Runtime) == 0 {
		t.Fatalf("metrics: %+v", got)
	}
	if got.SceneWorkNS != 2e6 || got.BlurCacheRebuilds != 1 || got.Presented != 1 || got.Discarded != 1 || got.ZeroCopy != 1 {
		t.Fatalf("presentation counters: %+v", got)
	}
	if got.TimedFrames != 2 || got.MissedRefreshes != 2 || got.DrawToShowNS != 24e6 {
		t.Fatalf("shown frames: %+v", got)
	}
	motion, key := got.InputDelay["motion"], got.InputDelay["key"]
	if motion.Count != 2 || motion.MaxMS < 30 || motion.MaxMS > 40 || motion.Slow != 1 || len(motion.Counts) != len(motion.Bounds)+1 {
		t.Fatalf("motion delay: %+v", motion)
	}
	if motion.Counts[3] != 1 || motion.Counts[6] != 1 || key.Count != 0 || len(got.InputDelay) != 4 {
		t.Fatalf("delay buckets: %+v", got.InputDelay)
	}
	response, err = client.Get("http://localhost/debug/pprof/goroutine?debug=1")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 200 || len(body) == 0 {
		t.Fatalf("pprof response: %v %s", err, body)
	}
	if _, err := Start(path); err == nil {
		t.Fatal("accepted duplicate diagnostics server")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if Enabled() {
		t.Fatal("counters still enabled after close")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("socket survived close: %v", err)
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Start(path); err == nil {
		t.Fatal("accepted publicly accessible socket directory")
	}
}
