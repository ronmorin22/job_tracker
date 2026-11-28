package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"sync"
)

// appIconPNG draws the app icon (a white briefcase with a check mark on a
// blue rounded square) once, as a 256x256 PNG.
var appIconPNG = sync.OnceValue(func() []byte {
	const size, ss = 256, 4 // ss = supersampling per axis for smooth edges
	bg := color.NRGBA{0x2f, 0x6f, 0xde, 0xff}
	fg := color.NRGBA{0xff, 0xff, 0xff, 0xff}

	inRR := func(x, y, x0, y0, x1, y1, r float64) bool {
		cx := math.Max(x0+r, math.Min(x, x1-r))
		cy := math.Max(y0+r, math.Min(y, y1-r))
		return x >= x0 && x <= x1 && y >= y0 && y <= y1 && math.Hypot(x-cx, y-cy) <= r
	}
	// distance from p to segment a-b
	seg := func(px, py, ax, ay, bx, by float64) float64 {
		dx, dy := bx-ax, by-ay
		t := math.Max(0, math.Min(1, ((px-ax)*dx+(py-ay)*dy)/(dx*dx+dy*dy)))
		return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
	}
	// layer returns 0 = transparent, 1 = background, 2 = briefcase, 3 = check (background colour)
	layer := func(x, y float64) int {
		if !inRR(x, y, 8, 8, 248, 248, 52) {
			return 0
		}
		// check mark cut out of the briefcase body
		if inRR(x, y, 50, 92, 206, 206, 18) {
			if seg(x, y, 94, 150, 118, 174) <= 11 || seg(x, y, 118, 174, 164, 124) <= 11 {
				return 3
			}
			return 2
		}
		// handle: outline of a rounded rectangle above the body
		if inRR(x, y, 94, 56, 162, 100, 16) && !inRR(x, y, 108, 70, 148, 100, 6) {
			return 2
		}
		return 1
	}

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := float64(px) + (float64(sx)+0.5)/ss
					y := float64(py) + (float64(sy)+0.5)/ss
					var c color.NRGBA
					switch layer(x, y) {
					case 0:
						continue
					case 2:
						c = fg
					default:
						c = bg
					}
					r += float64(c.R)
					g += float64(c.G)
					b += float64(c.B)
					a++
				}
			}
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{
					uint8(r / a), uint8(g / a), uint8(b / a), uint8(255 * a / (ss * ss)),
				})
			}
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
})

func serveIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=86400")
	w.Write(appIconPNG())
}
