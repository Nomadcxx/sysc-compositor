package wlr

import (
	"testing"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// TestHDRMissing: the log names the first thing that keeps an output SDR.
func TestHDRMissing(t *testing.T) {
	seen := map[string]bool{}
	for _, support := range []hdrSupport{
		{},
		{scene: true},
		{scene: true, renderer: true},
		{scene: true, renderer: true, pq: true},
	} {
		reason := support.missing()
		if reason == "" || seen[reason] {
			t.Errorf("%+v gives %q, want a reason of its own", support, reason)
		}
		seen[reason] = true
	}
	if reason := (hdrSupport{scene: true, renderer: true, pq: true, bt2020: true}).missing(); reason != "" {
		t.Errorf("full support gives %q", reason)
	}
}

// TestOutputHDR follows an output through HDR and back. VRR is never given up
// for HDR.
func TestOutputHDR(t *testing.T) {
	c := newNested(t)
	backend, output, err := addHDRTestOutput(c, 640, 480)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.destroy()
	if reason := c.hdrSupport(output).missing(); reason != "" {
		t.Skip(reason)
	}

	scale := 1.0
	configure := func(mode config.HDRMode, vrr *config.VRR) func() {
		return func() {
			if err := c.Reconfigure(Options{Animations: config.Animations{Off: true}, Outputs: []config.OutputConfig{{
				Name: outputName(output), Scale: &scale, VRR: vrr, HDR: config.HDRConfig{Mode: mode, SDRWhite: 203}}}}); err != nil {
				t.Error(err)
			}
		}
	}
	always := &config.VRR{}
	steps := []struct {
		name string
		do   func()
		want outputSignalForTest
	}{
		{"off", configure(config.HDROff, always), outputSignalForTest{VRR: true, Format: formatXRGB8888}},
		{"on", configure(config.HDROn, always), outputSignalForTest{HDR: true, VRR: true, Format: formatXBGR2101010}},
		{"reload", configure(config.HDROn, always), outputSignalForTest{HDR: true, VRR: true, Format: formatXBGR2101010}},
		{"off again", configure(config.HDROff, always), outputSignalForTest{VRR: true, Format: formatXRGB8888}},
		{"first format refused", func() {
			refuseHDRForTest(false, false, formatXBGR2101010)
			configure(config.HDROn, always)()
		}, outputSignalForTest{HDR: true, VRR: true, Format: formatXRGB2101010}},
		{"HDR refused", func() {
			configure(config.HDROff, always)()
			runFrames(t, c)
			refuseHDRForTest(true, false, 0)
			configure(config.HDROn, always)()
		}, outputSignalForTest{VRR: true, Format: formatXRGB8888}},
		{"HDR refused with VRR", func() {
			refuseHDRForTest(false, true, 0)
			configure(config.HDROn, always)()
		}, outputSignalForTest{VRR: true, Format: formatXRGB8888}},
		{"HDR without VRR", configure(config.HDROn, nil), outputSignalForTest{HDR: true, Format: formatXBGR2101010}},
		// As when a game starts and VRR is on demand.
		{"VRR wanted during HDR", func() {
			c.outputConfig(output).VRR = always
		}, outputSignalForTest{VRR: true, Format: formatXRGB8888}},
		{"HDR without VRR again", configure(config.HDROn, nil), outputSignalForTest{HDR: true, Format: formatXBGR2101010}},
		// As a mode that has no bandwidth left for ten bits.
		{"reload refused with HDR", func() {
			refuseHDRForTest(true, false, 0)
			scale = 1.25
			configure(config.HDROn, always)()
		}, outputSignalForTest{VRR: true, Format: formatXRGB8888}},
	}
	for _, step := range steps {
		step.do()
		runFrames(t, c)
		if got := outputSignalNow(output); got != step.want {
			t.Errorf("%s: %+v, want %+v", step.name, got, step.want)
		}
		if got := outputScaleNow(output); got != scale {
			t.Errorf("%s: scale %g, want %g", step.name, got, scale)
		}
	}
}

// runFrames runs the compositor long enough for a few frames of every output.
func runFrames(t *testing.T, c *Compositor) {
	t.Helper()
	for i := range 6 {
		time.AfterFunc(time.Duration(i)*40*time.Millisecond, func() {
			_ = c.Post(func() {
				scheduleFramesForTest(c)
			})
		})
	}
	time.AfterFunc(300*time.Millisecond, c.Terminate)
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
}
