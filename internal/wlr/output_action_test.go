package wlr

import (
	"encoding/json"
	"testing"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

func TestOutputActionEditsConfig(t *testing.T) {
	section := config.OutputConfig{Name: "DP-1", Off: true, Modeline: &config.Modeline{}}
	for _, raw := range []string{`"On"`, `{"CustomMode":{"mode":{"width":1280,"height":720,"refresh":60}}}`, `{"Scale":{"scale":{"Specific":1.5}}}`, `{"Transform":{"transform":"Flipped90"}}`, `{"Position":{"position":{"Specific":{"x":-100,"y":20}}}}`, `{"Vrr":{"vrr":{"vrr":true,"on_demand":true}}}`} {
		var err error
		section, err = editOutputConfig(section, json.RawMessage(raw))
		if err != nil {
			t.Fatal(err)
		}
	}
	if section.Off || section.Mode == nil || !section.Mode.Custom || section.Mode.Width != 1280 || section.Modeline != nil || section.Scale == nil || *section.Scale != 1.5 || section.Transform != config.TransformFlipped90 || section.Position == nil || section.Position.X != -100 || section.VRR == nil || !section.VRR.OnDemand {
		t.Fatalf("edited config = %+v", section)
	}
	for _, raw := range []string{`{"Mode":{"mode":"Automatic"}}`, `{"Scale":{"scale":"Automatic"}}`, `{"Position":{"position":"Automatic"}}`, `{"Vrr":{"vrr":{"vrr":false,"on_demand":false}}}`} {
		var err error
		section, err = editOutputConfig(section, json.RawMessage(raw))
		if err != nil {
			t.Fatal(err)
		}
	}
	if section.Mode != nil || section.Scale != nil || section.Position != nil || section.VRR != nil {
		t.Fatalf("automatic config = %+v", section)
	}
	for _, raw := range []string{`{"CustomMode":{"mode":{"width":1280,"height":720,"refresh":null}}}`, `{"CustomMode":{"mode":{"width":0,"height":720,"refresh":60}}}`, `{"Scale":{"scale":{"Specific":null}}}`, `{"Scale":{"scale":{"Specific":"big"}}}`, `{"wat":{}}`} {
		if _, err := editOutputConfig(section, json.RawMessage(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

// TestHDRActionEditsConfig: a mode alone keeps the brightness of SDR white.
func TestHDRActionEditsConfig(t *testing.T) {
	section := config.OutputConfig{Name: "DP-1"}
	for _, step := range []struct {
		raw  string
		want config.HDRConfig
	}{
		{`{"Hdr":{"mode":"on"}}`, config.HDRConfig{Mode: config.HDROn, SDRWhite: 203}},
		{`{"Hdr":{"mode":"on","sdr_white":250}}`, config.HDRConfig{Mode: config.HDROn, SDRWhite: 250}},
		{`{"Hdr":{"mode":"off","sdr_white":null}}`, config.HDRConfig{Mode: config.HDROff, SDRWhite: 250}},
		{`{"Hdr":{"mode":"auto","sdr_white":80}}`, config.HDRConfig{Mode: config.HDRAuto, SDRWhite: 80}},
	} {
		var err error
		if section, err = editOutputConfig(section, json.RawMessage(step.raw)); err != nil || section.HDR != step.want {
			t.Errorf("%s = %+v, %v, want %+v", step.raw, section.HDR, err, step.want)
		}
	}
	for _, raw := range []string{`"Hdr"`, `{"Hdr":{}}`, `{"Hdr":{"mode":"yes"}}`, `{"Hdr":{"mode":"on","sdr_white":79}}`,
		`{"Hdr":{"mode":"on","sdr_white":1001}}`, `{"Hdr":{"mode":"on","sdr_white":"203"}}`, `{"Hdr":{"mode":"on","peak":400}}`} {
		if edited, err := editOutputConfig(section, json.RawMessage(raw)); err == nil {
			t.Errorf("accepted %s: %+v", raw, edited.HDR)
		}
	}
}
