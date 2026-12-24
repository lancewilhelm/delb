package books

import (
	"image"
	"image/color"
	"math"
	"slices"

	"golang.org/x/image/draw"
)

// A cover spine is the cover's left edge, drawn as if the jacket wrapped around
// the book. The browser prints the title and author over it, so every pixel is
// kept dark enough for white text or pale enough for dark text.
//
// The width tells the browser which text to use, because it can always read an
// image's size: coverSpineWidth is a dark spine, and one pixel more is a pale
// one. app/utils/coverSpine.ts reads it.
const (
	coverSpineWidth  = 96
	coverSpineHeight = 240

	// coverSpineVersion is part of the ETag. Change it when the drawing changes.
	coverSpineVersion = "spine-2"

	// The strip comes from the upper part of the cover, which rarely reaches
	// down to the author's name.
	coverSpineCropHeight = 0.6

	// Relative luminance (WCAG) limits. Text over them keeps 4.5:1 contrast,
	// also under the spine gloss.
	coverSpineMaxDark = 0.095
	coverSpineMinPale = 0.44
	// Strips with a higher mean luminance than this become pale spines. The
	// limit is high because lightening a mid-toned cover washes it out.
	coverSpinePaleFrom = 0.45
	// Darkening keeps the art's own light and shade, slightly softened.
	coverSpineDarkGamma = 0.8
)

// GenerateCoverSpine draws the JPEG spine for a cover image.
func GenerateCoverSpine(coverBytes []byte) ([]byte, error) {
	img, _, err := DecodeImageAndOrient(coverBytes)
	if err != nil {
		return nil, err
	}
	return EncodeJPEG(coverSpine(img), 85)
}

func coverSpine(img image.Image) *image.RGBA {
	b := img.Bounds()
	cropH := max(1, int(float64(b.Dy())*coverSpineCropHeight))
	cropW := min(b.Dx(), max(1, cropH*coverSpineWidth/coverSpineHeight))
	crop := image.Rect(b.Min.X, b.Min.Y, b.Min.X+cropW, b.Min.Y+cropH)

	strip := image.NewRGBA(image.Rect(0, 0, coverSpineWidth, coverSpineHeight))
	draw.Draw(strip, strip.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(strip, strip.Bounds(), img, crop, draw.Over, nil)

	const pixels = coverSpineWidth * coverSpineHeight
	var sum, squares float64
	levels := make([]float64, 0, pixels)
	for i := 0; i < len(strip.Pix); i += 4 {
		l := luminance(linearRGB(strip.Pix[i:]))
		levels = append(levels, l)
		sum += l
		squares += l * l
	}
	mean := sum / pixels
	contrast := math.Sqrt(max(0, squares/pixels-mean*mean))
	// The brightest art, without stray highlights.
	slices.Sort(levels)
	top := levels[pixels*98/100]
	pale := mean > coverSpinePaleFrom
	// Busy covers get a stronger tint, so the art does not compete with the text.
	tint := min(0.5, 0.15+contrast)

	width := coverSpineWidth
	if pale {
		width++
	}
	out := image.NewRGBA(image.Rect(0, 0, width, coverSpineHeight))
	for y := range coverSpineHeight {
		for x := range width {
			i := strip.PixOffset(min(x, coverSpineWidth-1), y)
			rgb := linearRGB(strip.Pix[i:])
			toWhite, scale := 0.0, 1.0
			if pale {
				toWhite = tint
				if l := luminance(rgb); l+(1-l)*tint < coverSpineMinPale {
					toWhite = (coverSpineMinPale - l) / (1 - l)
				}
			} else {
				l := luminance(rgb)
				if top > coverSpineMaxDark && l > 0 {
					// Darken the strip as a whole, so bright areas do not
					// all end up at the limit and lose their detail.
					scale = min(1, coverSpineMaxDark*math.Pow(l/top, coverSpineDarkGamma)/l)
				} else {
					scale = 1 - tint
				}
				if l*scale > coverSpineMaxDark {
					scale = coverSpineMaxDark / l
				}
			}
			for c := range rgb {
				rgb[c] = rgb[c]*scale*(1-toWhite) + toWhite
			}
			out.SetRGBA(x, y, color.RGBA{srgbByte(rgb[0]), srgbByte(rgb[1]), srgbByte(rgb[2]), 255})
		}
	}
	return out
}

var srgbToLinear = func() (table [256]float64) {
	for i := range table {
		v := float64(i) / 255
		if v <= 0.04045 {
			table[i] = v / 12.92
		} else {
			table[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return table
}()

func linearRGB(pix []uint8) [3]float64 {
	return [3]float64{srgbToLinear[pix[0]], srgbToLinear[pix[1]], srgbToLinear[pix[2]]}
}

func srgbByte(v float64) uint8 {
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(math.Round(255 * min(1, max(0, v))))
}

// luminance is the WCAG relative luminance of a linear color.
func luminance(rgb [3]float64) float64 {
	return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
}
