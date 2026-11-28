// Package appicon draws the Job Tracker icon (a white briefcase with a check
// mark on a blue rounded square) in code, so no image files are needed.
package appicon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
)

// PNG returns the icon as a 256x256 PNG.
var PNG = sync.OnceValue(func() []byte { return encodePNG(Draw(256)) })

// ICO returns a Windows .ico file with 16, 24, 32, 48, 64 and 256 px images.
var ICO = sync.OnceValue(func() []byte {
	sizes := []int{16, 24, 32, 48, 64, 256}
	images := make([][]byte, len(sizes))
	for i, s := range sizes {
		images[i] = encodePNG(Draw(s))
	}
	var b bytes.Buffer
	le := binary.LittleEndian
	binary.Write(&b, le, [3]uint16{0, 1, uint16(len(sizes))}) // reserved, type=icon, count
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		dim := uint8(s)
		if s >= 256 {
			dim = 0 // 0 means 256
		}
		b.Write([]byte{dim, dim, 0, 0})        // width, height, palette, reserved
		binary.Write(&b, le, [2]uint16{1, 32}) // planes, bits per pixel
		binary.Write(&b, le, [2]uint32{uint32(len(images[i])), uint32(offset)})
		offset += len(images[i])
	}
	for _, img := range images {
		b.Write(img)
	}
	return b.Bytes()
})

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

// Draw renders the icon at size x size pixels. Shapes are defined on a
// 256-unit canvas and scaled.
func Draw(size int) *image.NRGBA {
	const ss = 4 // supersampling per axis for smooth edges
	bg := color.NRGBA{0x2f, 0x6f, 0xde, 0xff}
	fg := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	scale := 256 / float64(size)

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
	// 0 = transparent, 1 = background, 2 = briefcase, 3 = check (background colour)
	layer := func(x, y float64) int {
		if !inRR(x, y, 8, 8, 248, 248, 52) {
			return 0
		}
		if inRR(x, y, 50, 92, 206, 206, 18) {
			if seg(x, y, 94, 150, 118, 174) <= 11 || seg(x, y, 118, 174, 164, 124) <= 11 {
				return 3
			}
			return 2
		}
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
					x := (float64(px) + (float64(sx)+0.5)/ss) * scale
					y := (float64(py) + (float64(sy)+0.5)/ss) * scale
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
	return img
}
