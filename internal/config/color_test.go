package config

import (
	"math"
	"testing"
)

func TestColorsTakeEveryCSSForm(t *testing.T) {
	for value, want := range map[string]Color{
		"#f00":                 {1, 0, 0, 1},
		"#ff000080":            {1, 0, 0, 128.0 / 255},
		"00ff00":               {0, 1, 0, 1},
		"transparent":          {},
		"RebeccaPurple":        {0.4, 0.2, 0.6, 1},
		"rgb(255, 0, 0)":       {1, 0, 0, 1},
		"rgb(0 0 255 / 50%)":   {0, 0, 1, 0.5},
		"rgba(300, 0, 0, 0.5)": {1, 0, 0, 0.5},
		"hsl(120deg 100% 50%)": {0, 1, 0, 1},
		"hwb(240 0% 0%)":       {0, 0, 1, 1},
		"oklch(100% 0 0)":      {1, 1, 1, 1},
	} {
		got, err := parseColor(value)
		if err != nil {
			t.Errorf("%s: %v", value, err)
			continue
		}
		for _, d := range []float64{got.R - want.R, got.G - want.G, got.B - want.B, got.A - want.A} {
			if math.Abs(d) > 0.002 {
				t.Errorf("%s = %+v, want %+v", value, got, want)
				break
			}
		}
	}
	for _, bad := range []string{"", "#12", "#ggg", "reddish", "rgb(1,2)"} {
		if _, err := parseColor(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
	if _, err := Parse("test", []byte(`layout { focus-ring { active-color "tomato"; }; }`)); err != nil {
		t.Fatal(err)
	}
}
