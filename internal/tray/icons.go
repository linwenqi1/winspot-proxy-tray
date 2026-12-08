package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// IconKind maps proxy states to distinct tray icon colors.
type IconKind string

const (
	IconStopped  IconKind = "stopped"
	IconStarting IconKind = "starting"
	IconRunning  IconKind = "running"
	IconWarning  IconKind = "warning"
	IconError    IconKind = "error"
)

var (
	icoStopped  []byte
	icoStarting []byte
	icoRunning  []byte
	icoWarning  []byte
	icoError    []byte
)

func init() {
	icoStopped = BuildHotspotICO(color.NRGBA{R: 100, G: 116, B: 139, A: 255}, []int{16, 32})  // Slate gray
	icoStarting = BuildHotspotICO(color.NRGBA{R: 37, G: 99, B: 235, A: 255}, []int{16, 32})   // Royal blue
	icoRunning = BuildHotspotICO(color.NRGBA{R: 16, G: 185, B: 129, A: 255}, []int{16, 32})   // Emerald green
	icoWarning = BuildHotspotICO(color.NRGBA{R: 245, G: 158, B: 11, A: 255}, []int{16, 32})   // Amber
	icoError = BuildHotspotICO(color.NRGBA{R: 239, G: 68, B: 68, A: 255}, []int{16, 32})      // Crimson
}

// IconBytes returns the pre-rendered Windows .ico payload for kind.
func IconBytes(kind IconKind) []byte {
	switch kind {
	case IconStarting:
		return icoStarting
	case IconRunning:
		return icoRunning
	case IconWarning:
		return icoWarning
	case IconError:
		return icoError
	default:
		return icoStopped
	}
}

// AppIconICO builds a multi-resolution Windows application icon (.ico) suitable for executable resources.
func AppIconICO() []byte {
	return BuildHotspotICO(color.NRGBA{R: 16, G: 185, B: 129, A: 255}, []int{16, 24, 32, 48, 64})
}

// BuildHotspotICO renders an anti-aliased rounded hotspot badge with Wi-Fi signal arcs
// into a standard multi-size 32-bit BGRA Windows ICO file.
func BuildHotspotICO(bg color.NRGBA, sizes []int) []byte {
	imgs := make([]*image.NRGBA, 0, len(sizes))
	for _, sz := range sizes {
		imgs = append(imgs, renderHotspotBadge(sz, bg))
	}
	return encodeICO(imgs)
}

func renderHotspotBadge(size int, bg color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const samples = 4 // 4x4 supersampling for crisp edges at 16px and 32px
	invS := 1.0 / float64(size)
	subStep := 1.0 / float64(samples)

	// Signal glyph geometry in normalized [0, 1] coordinates.
	cx, cy := 0.50, 0.72
	dotR := 0.095
	arc1Inner, arc1Outer := 0.21, 0.31
	arc2Inner, arc2Outer := 0.41, 0.51

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var bgHits, fgHits int
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					nx := (float64(x) + (float64(sx)+0.5)*subStep) * invS
					ny := (float64(y) + (float64(sy)+0.5)*subStep) * invS

					if !insideRoundedSquare(nx, ny, 0.04, 0.96, 0.24) {
						continue
					}
					bgHits++

					dx := nx - cx
					dy := ny - cy
					dist := math.Hypot(dx, dy)
					if dist <= dotR {
						fgHits++
						continue
					}
					// Upper cone of Wi-Fi arcs (-135deg to -45deg => dy < 0 and |dx| <= -dy*1.05)
					if dy < 0 && math.Abs(dx) <= -dy*1.08 {
						if (dist >= arc1Inner && dist <= arc1Outer) || (dist >= arc2Inner && dist <= arc2Outer) {
							fgHits++
						}
					}
				}
			}

			total := float64(samples * samples)
			if bgHits == 0 {
				continue
			}
			bgCov := float64(bgHits) / total
			fgRatio := float64(fgHits) / float64(bgHits)

			// Slight vertical gradient on the badge for a refined Windows 11 look.
			grad := 1.0 - 0.14*(float64(y)*invS)
			br := clampByte(float64(bg.R) * grad)
			bgC := clampByte(float64(bg.G) * grad)
			bb := clampByte(float64(bg.B) * grad)

			r := clampByte(float64(br)*(1-fgRatio) + 255.0*fgRatio)
			g := clampByte(float64(bgC)*(1-fgRatio) + 255.0*fgRatio)
			b := clampByte(float64(bb)*(1-fgRatio) + 255.0*fgRatio)
			a := clampByte(255.0 * bgCov)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func insideRoundedSquare(x, y, minV, maxV, radius float64) bool {
	if x < minV || x > maxV || y < minV || y > maxV {
		return false
	}
	innerMin := minV + radius
	innerMax := maxV - radius
	var cx, cy float64
	switch {
	case x < innerMin:
		cx = innerMin
	case x > innerMax:
		cx = innerMax
	default:
		cx = x
	}
	switch {
	case y < innerMin:
		cy = innerMin
	case y > innerMax:
		cy = innerMax
	default:
		cy = y
	}
	return math.Hypot(x-cx, y-cy) <= radius
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// encodeICO packs one or more NRGBA images into a standard Windows 32-bit DIB ICO stream.
func encodeICO(imgs []*image.NRGBA) []byte {
	count := len(imgs)
	dibs := make([][]byte, count)
	for i, img := range imgs {
		dibs[i] = encodeBMPDIB(img)
	}

	var buf bytes.Buffer
	// ICONDIR header (6 bytes)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))     // reserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))     // type: ICO
	_ = binary.Write(&buf, binary.LittleEndian, uint16(count)) // count

	offset := uint32(6 + 16*count)
	for i, img := range imgs {
		b := img.Bounds()
		w, h := b.Dx(), b.Dy()
		wb, hb := uint8(w), uint8(h)
		if w >= 256 {
			wb = 0
		}
		if h >= 256 {
			hb = 0
		}
		buf.WriteByte(wb)
		buf.WriteByte(hb)
		buf.WriteByte(0) // palette colors
		buf.WriteByte(0) // reserved
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))            // color planes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))           // bpp
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(dibs[i]))) // data size
		_ = binary.Write(&buf, binary.LittleEndian, offset)               // data offset
		offset += uint32(len(dibs[i]))
	}
	for _, dib := range dibs {
		buf.Write(dib)
	}
	return buf.Bytes()
}

func encodeBMPDIB(img *image.NRGBA) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	andRowBytes := ((w + 31) / 32) * 4
	xorBytes := w * h * 4
	andBytes := andRowBytes * h

	var buf bytes.Buffer
	buf.Grow(40 + xorBytes + andBytes)

	// BITMAPINFOHEADER (40 bytes); biHeight is doubled for XOR + AND masks in ICO format.
	_ = binary.Write(&buf, binary.LittleEndian, uint32(40))
	_ = binary.Write(&buf, binary.LittleEndian, int32(w))
	_ = binary.Write(&buf, binary.LittleEndian, int32(h*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))  // planes
	_ = binary.Write(&buf, binary.LittleEndian, uint16(32)) // bit count
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))  // BI_RGB
	_ = binary.Write(&buf, binary.LittleEndian, uint32(xorBytes+andBytes))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))

	// XOR mask: bottom-up BGRA pixels.
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(b.Min.X+x, b.Min.Y+y)
			buf.WriteByte(c.B)
			buf.WriteByte(c.G)
			buf.WriteByte(c.R)
			buf.WriteByte(c.A)
		}
	}

	// AND mask: bottom-up 1bpp transparency mask (1 = fully transparent, 0 = opaque/alpha-blended).
	andRow := make([]byte, andRowBytes)
	for y := h - 1; y >= 0; y-- {
		clear(andRow)
		for x := 0; x < w; x++ {
			if img.NRGBAAt(b.Min.X+x, b.Min.Y+y).A == 0 {
				andRow[x/8] |= 1 << uint(7-(x%8))
			}
		}
		buf.Write(andRow)
	}
	return buf.Bytes()
}
