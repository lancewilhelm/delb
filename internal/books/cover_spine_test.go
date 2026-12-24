package books

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"testing"
)

// Text colors in BookshelfSpine.vue, and the strongest gloss in main.css.
var (
	lightInk = color.RGBA{255, 255, 255, 255}
	darkInk  = color.RGBA{31, 28, 24, 255}
)

func glossed(c color.RGBA, overlay, alpha float64) [3]float64 {
	var out [3]float64
	for i, v := range [3]uint8{c.R, c.G, c.B} {
		out[i] = srgbToLinear[uint8(float64(v)*(1-alpha)+overlay*alpha+0.5)]
	}
	return out
}

func contrast(a, b float64) float64 {
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}

func TestCoverSpineKeepsTextReadable(t *testing.T) {
	random := rand.New(rand.NewPCG(4, 4))
	paint := func(at func(x, y int) color.RGBA) image.Image {
		img := image.NewRGBA(image.Rect(0, 0, 320, 480))
		for y := range 480 {
			for x := range 320 {
				img.SetRGBA(x, y, at(x, y))
			}
		}
		return img
	}
	flat := func(c color.RGBA) image.Image {
		return paint(func(int, int) color.RGBA { return c })
	}
	covers := map[string]struct {
		img  image.Image
		pale bool
	}{
		"black":  {flat(color.RGBA{0, 0, 0, 255}), false},
		"white":  {flat(color.RGBA{255, 255, 255, 255}), true},
		"gray":   {flat(color.RGBA{128, 128, 128, 255}), false},
		"red":    {flat(color.RGBA{220, 20, 20, 255}), false},
		"yellow": {flat(color.RGBA{250, 220, 20, 255}), true},
		"clear":  {image.NewRGBA(image.Rect(0, 0, 320, 480)), true},
		"stripes": {paint(func(_, y int) color.RGBA {
			if y/30%2 == 0 {
				return color.RGBA{255, 255, 255, 255}
			}
			return color.RGBA{0, 0, 0, 255}
		}), true},
		"blocks": {paint(func(x, y int) color.RGBA {
			r := rand.New(rand.NewPCG(uint64(x/20), uint64(y/20)))
			return color.RGBA{uint8(r.IntN(120)), uint8(r.IntN(120)), uint8(r.IntN(256)), 255}
		}), false},
		"noise": {paint(func(int, int) color.RGBA {
			v := uint8(random.IntN(256))
			return color.RGBA{v, v, v, 255}
		}), false},
		"tiny": {image.NewGray(image.Rect(0, 0, 1, 1)), false},
	}
	for name, cover := range covers {
		t.Run(name, func(t *testing.T) {
			source, err := EncodePNG(cover.img)
			if err != nil {
				t.Fatal(err)
			}
			data, err := GenerateCoverSpine(source)
			if err != nil {
				t.Fatal(err)
			}
			spine, err := jpeg.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			wantWidth, ink := coverSpineWidth, lightInk
			if cover.pale {
				wantWidth, ink = coverSpineWidth+1, darkInk
			}
			if got := spine.Bounds().Size(); got != image.Pt(wantWidth, coverSpineHeight) {
				t.Fatalf("size = %v, want %dx%d", got, wantWidth, coverSpineHeight)
			}
			if len(data) > 24<<10 {
				t.Errorf("spine takes %d bytes", len(data))
			}
			// JPEG moves single pixels a little. Text sees small areas, so
			// average 3x3 blocks before checking.
			worst := 21.0
			for y := 0; y+3 <= coverSpineHeight; y += 3 {
				for x := 0; x+3 <= coverSpineWidth; x += 3 {
					var r, g, b int
					for i := range 9 {
						c := color.RGBAModel.Convert(spine.At(x+i%3, y+i/3)).(color.RGBA)
						r, g, b = r+int(c.R), g+int(c.G), b+int(c.B)
					}
					c := color.RGBA{uint8(r / 9), uint8(g / 9), uint8(b / 9), 255}
					for _, gloss := range [][2]float64{{0, 0}, {255, 0.16}, {0, 0.2}} {
						worst = min(worst, contrast(
							luminance(glossed(c, gloss[0], gloss[1])),
							luminance(glossed(ink, gloss[0], gloss[1])),
						))
					}
				}
			}
			if worst < 4.5 {
				t.Errorf("text contrast = %.2f, want at least 4.5", worst)
			}
		})
	}
}

// A mid-toned cover becomes a dark spine that still shows its light and shade.
func TestCoverSpineKeepsMidToneDetail(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 480))
	for y := range 480 {
		for x := range 320 {
			c := color.RGBA{143, 163, 127, 255}
			if y/36%2 == 0 {
				c = color.RGBA{180, 195, 160, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	spine := coverSpine(img)
	if spine.Bounds().Dx() != coverSpineWidth {
		t.Fatal("a mid-toned cover became a pale spine")
	}
	light := luminance(linearRGB(spine.Pix[spine.PixOffset(40, 15):]))
	shade := luminance(linearRGB(spine.Pix[spine.PixOffset(40, 45):]))
	if light < 1.3*shade {
		t.Errorf("light = %.3f and shade = %.3f, want the detail kept", light, shade)
	}
}

func BenchmarkGenerateCoverSpine(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 480))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 7 / 5)
	}
	source, err := EncodeWebP(img)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := GenerateCoverSpine(source); err != nil {
			b.Fatal(err)
		}
	}
}
