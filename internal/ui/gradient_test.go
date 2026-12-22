package ui

import (
	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"image"
	"testing"
)

func TestGradientCoordinatesAndPremultipliedInterpolation(t *testing.T) {
	g := config.Gradient{From: config.Color{R: 1, A: 1}, To: config.Color{B: 1, A: 1}, Angle: 90}
	full := image.Rect(0, 0, 100, 100)
	horizontal := GradientImage(full, full, g)
	if a, b := horizontal.RGBAAt(0, 50), horizontal.RGBAAt(99, 50); a.R < 250 || a.B > 3 || b.B < 250 || b.R > 3 {
		t.Fatalf("horizontal endpoints: %v %v", a, b)
	}
	g.Angle = 180
	vertical := GradientImage(full, full, g)
	if a, b := vertical.RGBAAt(50, 0), vertical.RGBAAt(50, 99); a.R < 250 || b.B < 250 {
		t.Fatalf("vertical endpoints: %v %v", a, b)
	}
	g.Angle = 90
	sub := GradientImage(image.Rect(50, 0, 100, 100), full, g)
	if got := sub.RGBAAt(0, 50); got != horizontal.RGBAAt(50, 50) {
		t.Errorf("workspace-relative sample: %v", got)
	}
	g.From.A = 0
	got := gradientMixer(g)(.5)
	if got.R != 0 || got.B != 128 || got.A != 128 {
		t.Errorf("transparent red must not bleed into blue: %v", got)
	}
	g.From.A = 1
	g.Interpolation = "srgb-linear"
	got = gradientMixer(g)(.5)
	if got.R < 185 || got.R > 187 || got.B != got.R {
		t.Errorf("linear-light midpoint: %v", got)
	}
	for _, space := range []string{"srgb", "srgb-linear", "oklab", "oklch shorter hue", "oklch longer hue", "oklch increasing hue", "oklch decreasing hue"} {
		g.Interpolation = space
		a, b := gradientMixer(g)(0), gradientMixer(g)(1)
		if a.R < 254 || a.G > 1 || a.B > 1 || b.R > 1 || b.G > 1 || b.B < 254 {
			t.Errorf("%s changed endpoints: %v %v", space, a, b)
		}
	}
	g.Interpolation = "oklch shorter hue"
	shorter := gradientMixer(g)(.5)
	g.Interpolation = "oklch longer hue"
	longer := gradientMixer(g)(.5)
	if shorter.G >= longer.G || shorter.B <= longer.B {
		t.Errorf("hue routes did not follow opposite arcs: shorter=%v longer=%v", shorter, longer)
	}
}

func TestGradientFramePartsMatchTheWholeBox(t *testing.T) {
	gradient := config.Gradient{From: config.Color{R: 1, A: 1}, To: config.Color{B: 1, A: 1}, Angle: 45, Interpolation: "srgb"}
	frame := GradientFrame{Size: image.Pt(400, 300), Area: image.Rect(-50, -20, 500, 400), Gradient: gradient,
		Border: 4, Hole: true, Outer: config.CornerRadius{14, 14, 14, 14}, Inner: config.CornerRadius{10, 10, 10, 10}, Scale: 2}
	pixels := 0
	for _, part := range frame.Parts() {
		pixels += part.Image.Rect.Dx() * part.Image.Rect.Dy()
	}
	if pixels > 2*2*4*14*14+4*32*50 {
		t.Errorf("a ring took %d pixels, want its corners and scaled-down edges only", pixels)
	}
	at := func(x, y int) (r, b, a uint8) {
		for _, part := range frame.Parts() {
			if image.Pt(x, y).In(part.Box) {
				sx := (x - part.Box.Min.X) * part.Image.Rect.Dx() / part.Box.Dx()
				sy := (y - part.Box.Min.Y) * part.Image.Rect.Dy() / part.Box.Dy()
				c := part.Image.RGBAAt(sx, sy)
				return c.R, c.B, c.A
			}
		}
		return 0, 0, 0
	}
	for _, p := range []image.Point{{0, 0}, {399, 299}, {200, 150}, {200, 10}} {
		if _, _, a := at(p.X, p.Y); a != 0 {
			t.Errorf("ring at %v has alpha %d, want a rounded corner or the hole", p, a)
		}
	}
	whole := GradientImage(image.Rect(0, 0, 400, 300), frame.Area, gradient)
	points := []image.Point{{200, 1}, {200, 298}, {1, 150}, {398, 150}}
	for _, hole := range []bool{true, false} {
		if frame.Hole = hole; !hole {
			points = append(points, image.Pt(200, 150), image.Pt(200, 10))
		}
		for _, p := range points {
			want := whole.RGBAAt(p.X, p.Y)
			if r, b, a := at(p.X, p.Y); a != 255 || max(r, want.R)-min(r, want.R) > 3 || max(b, want.B)-min(b, want.B) > 3 {
				t.Errorf("hole %v at %v = %d, %d, %d, want %v", hole, p, r, b, a, want)
			}
		}
	}
}
