package ui

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// GradientImage samples Niri's CSS-angle gradient in layout coordinates.
// The caller bounds the allocation before requesting a raster.
func GradientImage(bounds, area image.Rectangle, gradient config.Gradient) *image.RGBA {
	return gradientRaster(bounds, area, gradient.Angle, gradientTable(gradient), 1, nil)
}

// gradientColors is a gradient's colors in even steps, more of them than a
// channel has values, so no step shows.
type gradientColors [1025]color.RGBA

func gradientTable(gradient config.Gradient) *gradientColors {
	var colors gradientColors
	mix := gradientMixer(gradient)
	for i := range colors {
		colors[i] = mix(float64(i) / float64(len(colors)-1))
	}
	return &colors
}

// gradientRaster draws box at scale. coverage is how much of the pixel at a
// layout point is drawn, nil for all of it.
func gradientRaster(box, area image.Rectangle, degrees int, colors *gradientColors, scale float64, coverage func(x, y float64) float64) *image.RGBA {
	// A short side keeps its pixels, so a scaled-down one still shows the gradient.
	pixels := func(size int) int { return max(1, min(size, 32), int(math.Round(float64(size)*scale))) }
	width, height := pixels(box.Dx()), pixels(box.Dy())
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	angle := float64(degrees-90) * math.Pi / 180
	dx, dy := math.Cos(angle), math.Sin(angle)
	length := math.Abs(float64(area.Dx())*dx) + math.Abs(float64(area.Dy())*dy)
	if length == 0 {
		return img
	}
	cx, cy := float64(area.Min.X+area.Max.X)/2, float64(area.Min.Y+area.Max.Y)/2
	stepX, stepY := float64(box.Dx())/float64(width), float64(box.Dy())/float64(height)
	for y := range height {
		ly := float64(box.Min.Y) + (float64(y)+.5)*stepY
		for x := range width {
			lx := float64(box.Min.X) + (float64(x)+.5)*stepX
			t := min(max(.5+((lx-cx)*dx+(ly-cy)*dy)/length, 0), 1)
			pixel := colors[int(t*float64(len(colors)-1)+.5)]
			if coverage != nil {
				a := coverage(lx, ly)
				if a <= 0 {
					continue
				}
				if a < 1 {
					part := func(v uint8) uint8 { return uint8(float64(v)*a + .5) }
					pixel = color.RGBA{R: part(pixel.R), G: part(pixel.G), B: part(pixel.B), A: part(pixel.A)}
				}
			}
			img.SetRGBA(x, y, pixel)
		}
	}
	return img
}

// GradientFrame is a rounded box filled with a gradient, at the origin. Area is
// what the gradient spans, relative to the box. Hole leaves out everything
// inside Border, with Inner corners.
type GradientFrame struct {
	Size         image.Point
	Area         image.Rectangle
	Gradient     config.Gradient
	Border       int
	Hole         bool
	Outer, Inner config.CornerRadius
	Scale        float64
}

// GradientPart is one image of a frame and the box it covers.
type GradientPart struct {
	Image *image.RGBA
	Box   image.Rectangle
}

// Parts draws the frame: its corners at full size, and the edges and the middle
// between them, which have no detail beyond the gradient, at an eighth of the
// size to be scaled up. A large window costs little more than a small one.
func (f GradientFrame) Parts() []GradientPart {
	w, h := f.Size.X, f.Size.Y
	depth := float64(f.Border)
	for i := range f.Outer {
		depth = max(depth, math.Ceil(f.Outer[i]), float64(f.Border)+math.Ceil(f.Inner[i]))
	}
	corner := int(depth)
	coverage := func(x, y float64) float64 {
		a := roundedCoverage(x, y, float64(w), float64(h), f.Outer, f.Scale)
		if f.Hole {
			b := float64(f.Border)
			a *= 1 - roundedCoverage(x-b, y-b, float64(w)-2*b, float64(h)-2*b, f.Inner, f.Scale)
		}
		return a
	}
	colors := gradientTable(f.Gradient)
	var parts []GradientPart
	add := func(x0, y0, x1, y1 int, scale float64, coverage func(x, y float64) float64) {
		if box := image.Rect(x0, y0, x1, y1); x0 < x1 && y0 < y1 {
			parts = append(parts, GradientPart{gradientRaster(box, f.Area, f.Gradient.Angle, colors, scale, coverage), box})
		}
	}
	if 2*corner >= w || 2*corner >= h {
		add(0, 0, w, h, f.Scale, coverage)
		return parts
	}
	add(0, 0, corner, corner, f.Scale, coverage)
	add(w-corner, 0, w, corner, f.Scale, coverage)
	add(w-corner, h-corner, w, h, f.Scale, coverage)
	add(0, h-corner, corner, h, f.Scale, coverage)
	const smooth = .125
	edge := corner
	if f.Hole {
		edge = f.Border
	}
	add(corner, 0, w-corner, edge, smooth, nil)
	add(corner, h-edge, w-corner, h, smooth, nil)
	add(0, corner, edge, h-corner, smooth, nil)
	add(w-edge, corner, w, h-corner, smooth, nil)
	if !f.Hole {
		add(corner, corner, w-corner, h-corner, smooth, nil)
	}
	return parts
}

// roundedCoverage is how much of the pixel at x, y lies in a rounded box.
func roundedCoverage(x, y, w, h float64, radii config.CornerRadius, scale float64) float64 {
	if x < 0 || y < 0 || x > w || y > h {
		return 0
	}
	var r, cx, cy float64
	switch {
	case x < radii[0] && y < radii[0]:
		r, cx, cy = radii[0], radii[0], radii[0]
	case x > w-radii[1] && y < radii[1]:
		r, cx, cy = radii[1], w-radii[1], radii[1]
	case x > w-radii[2] && y > h-radii[2]:
		r, cx, cy = radii[2], w-radii[2], h-radii[2]
	case x < radii[3] && y > h-radii[3]:
		r, cx, cy = radii[3], radii[3], h-radii[3]
	default:
		return 1
	}
	return min(max((r-math.Hypot(x-cx, y-cy))*scale+.5, 0), 1)
}

func gradientMixer(g config.Gradient) func(float64) color.RGBA {
	fields := strings.Fields(g.Interpolation)
	space, hue := "srgb", "shorter"
	if len(fields) > 0 {
		space = fields[0]
	}
	if len(fields) > 1 {
		hue = fields[1]
	}
	a, b := [3]float64{g.From.R, g.From.G, g.From.B}, [3]float64{g.To.R, g.To.G, g.To.B}
	if space != "srgb" {
		for i := range 3 {
			a[i] = math.Pow(a[i], 2.2)
			b[i] = math.Pow(b[i], 2.2)
		}
		if space == "oklab" || space == "oklch" {
			a = linearToOKLab(a)
			b = linearToOKLab(b)
		}
		if space == "oklch" {
			a = labToLCH(a)
			b = labToLCH(b)
		}
	}
	hueDelta := b[2] - a[2]
	if space == "oklch" {
		switch hue {
		case "shorter":
			if hueDelta > 180 {
				hueDelta -= 360
			}
			if hueDelta < -180 {
				hueDelta += 360
			}
		case "longer":
			if hueDelta >= 0 && hueDelta <= 180 {
				hueDelta -= 360
			} else if hueDelta < 0 && hueDelta >= -180 {
				hueDelta += 360
			}
		case "increasing":
			if hueDelta < 0 {
				hueDelta += 360
			}
		case "decreasing":
			if hueDelta >= 0 {
				hueDelta -= 360
			}
		}
	}
	return func(t float64) color.RGBA {
		alpha := g.From.A*(1-t) + g.To.A*t
		var mixed [3]float64
		for i := range 3 {
			mixed[i] = a[i]*g.From.A*(1-t) + b[i]*g.To.A*t
		}
		if space != "srgb" {
			if alpha > 0 {
				for i := range 3 {
					mixed[i] /= alpha
				}
			}
			if space == "oklch" {
				mixed[2] = a[2] + hueDelta*t
				mixed = lchToLab(mixed)
			}
			if space == "oklab" || space == "oklch" {
				mixed = okLabToLinear(mixed)
			}
			for i := range 3 {
				mixed[i] = math.Pow(min(max(mixed[i], 0), 1), 1/2.2) * alpha
			}
		}
		byteValue := func(v float64) uint8 { return uint8(math.Round(min(max(v, 0), 1) * 255)) }
		return color.RGBA{R: byteValue(mixed[0]), G: byteValue(mixed[1]), B: byteValue(mixed[2]), A: byteValue(alpha)}
	}
}

// These matrices and gamma 2.2 match Niri 26.04's border.frag.
func linearToOKLab(c [3]float64) [3]float64 {
	l := math.Cbrt(.4122214708*c[0] + .5363325363*c[1] + .0514459929*c[2])
	m := math.Cbrt(.2119034982*c[0] + .6806995451*c[1] + .1073969566*c[2])
	s := math.Cbrt(.0883024619*c[0] + .2817188376*c[1] + .6299787005*c[2])
	return [3]float64{.2104542553*l + .793617785*m - .0040720468*s, 1.9779984951*l - 2.428592205*m + .4505937099*s, .0259040371*l + .7827717662*m - .808675766*s}
}
func okLabToLinear(c [3]float64) [3]float64 {
	l := math.Pow(c[0]+.3963377774*c[1]+.2158037573*c[2], 3)
	m := math.Pow(c[0]-.1055613458*c[1]-.0638541728*c[2], 3)
	s := math.Pow(c[0]-.0894841775*c[1]-1.291485548*c[2], 3)
	return [3]float64{4.0767416621*l - 3.3077115913*m + .2309699292*s, -1.2684380046*l + 2.6097574011*m - .3413193965*s, -.0041960863*l - .7034186147*m + 1.707614701*s}
}
func labToLCH(c [3]float64) [3]float64 {
	hue := math.Atan2(c[2], c[1]) * 180 / math.Pi
	if hue <= 0 {
		hue += 360
	}
	return [3]float64{c[0], math.Hypot(c[1], c[2]), hue}
}
func lchToLab(c [3]float64) [3]float64 {
	return [3]float64{c[0], c[1] * math.Cos(c[2]*math.Pi/180), c[1] * math.Sin(c[2]*math.Pi/180)}
}
