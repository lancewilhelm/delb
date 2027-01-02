package books

import (
	"context"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"os"
	"sync"
)

const (
	tabletColorCacheLimit = 4096
	tabletColorWorkers    = 4
	// A thumbnail is small. The limit matters only when a cover has no
	// thumbnail and the original image is read instead.
	tabletColorMaxPixels = 40_000_000
	tabletColorSamples   = 64

	tabletLightText = "#ffffff"
	tabletDarkText  = "#1a1a1a"
)

// tabletCoverColor is the dominant color of a cover. Hue is in degrees, and
// Saturation and Lightness are between 0 and 1.
type tabletCoverColor struct {
	Hex        string
	TextHex    string
	Hue        float64
	Saturation float64
	Lightness  float64
	IsNeutral  bool
}

// tabletColorCache keeps cover colors by book and cover version. The zero
// value is ready to use.
type tabletColorCache struct {
	mu     sync.RWMutex
	colors map[string]tabletCoverColor
}

func (c *tabletColorCache) get(key string) (tabletCoverColor, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.colors[key]
	return v, ok
}

func (c *tabletColorCache) put(key string, v tabletCoverColor) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.colors == nil {
		c.colors = make(map[string]tabletCoverColor)
	}
	if _, exists := c.colors[key]; !exists && len(c.colors) >= tabletColorCacheLimit {
		// Any entry can go: a color that is needed again is read again.
		for old := range c.colors {
			delete(c.colors, old)
			break
		}
	}
	c.colors[key] = v
}

// tabletCoverColors returns the cover color of each row, in order.
func (s *Service) tabletCoverColors(ctx context.Context, rows []tabletBookRow) []tabletCoverColor {
	out := make([]tabletCoverColor, len(rows))
	slots := make(chan struct{}, tabletColorWorkers)
	var wg sync.WaitGroup
	for i, row := range rows {
		updatedAt := row.coverUpdatedAt()
		if updatedAt == nil {
			out[i] = fallbackCoverColor(row.id)
			continue
		}
		key := row.id + "|" + *updatedAt
		if cached, ok := s.tabletColors.get(key); ok {
			out[i] = cached
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			out[i] = s.readCoverColor(ctx, key, row)
		})
	}
	wg.Wait()
	return out
}

// readCoverColor reads the color from the cover file and caches it under key.
// A file that cannot be read is not cached, because it may return.
func (s *Service) readCoverColor(ctx context.Context, key string, row tabletBookRow) tabletCoverColor {
	fallback := fallbackCoverColor(row.id)
	if ctx.Err() != nil {
		return fallback
	}
	file, err := coverThumbFile(s.libraryDir, row.coverPath)
	if err != nil || file == "" {
		return fallback
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return fallback
	}
	result := fallback
	if meta, err := SniffImageMeta(data); err == nil && int64(meta.Width)*int64(meta.Height) <= tabletColorMaxPixels {
		if img, _, err := DecodeImageAndOrient(data); err == nil {
			if c, ok := dominantColor(img); ok {
				result = newTabletCoverColor(c)
			}
		}
	}
	s.tabletColors.put(key, result)
	return result
}

// dominantColor groups a grid of sampled pixels into coarse color buckets and
// returns the average of the heaviest one. Colorful pixels weigh more than gray
// ones, so that a strong color wins over a plain background of similar size.
// It reports false when the image has no opaque pixels.
func dominantColor(img image.Image) (color.NRGBA, bool) {
	type bucket struct {
		r, g, b, n int
		weight     float64
	}
	var buckets [512]bucket
	bounds := img.Bounds()
	stepX := max(1, bounds.Dx()/tabletColorSamples)
	stepY := max(1, bounds.Dy()/tabletColorSamples)
	for y := bounds.Min.Y; y < bounds.Max.Y; y += stepY {
		for x := bounds.Min.X; x < bounds.Max.X; x += stepX {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 128 {
				continue
			}
			b := &buckets[int(c.R>>5)<<6|int(c.G>>5)<<3|int(c.B>>5)]
			b.r += int(c.R)
			b.g += int(c.G)
			b.b += int(c.B)
			b.n++
			chroma := max(c.R, c.G, c.B) - min(c.R, c.G, c.B)
			b.weight += 0.35 + float64(chroma)/255
		}
	}
	best := &buckets[0]
	for i := range buckets {
		if buckets[i].weight > best.weight {
			best = &buckets[i]
		}
	}
	if best.n == 0 {
		return color.NRGBA{}, false
	}
	mean := func(sum int) uint8 { return uint8((sum + best.n/2) / best.n) }
	return color.NRGBA{R: mean(best.r), G: mean(best.g), B: mean(best.b), A: 255}, true
}

func newTabletCoverColor(c color.NRGBA) tabletCoverColor {
	h, s, l := rgbToHSL(c)
	return tabletCoverColor{
		Hex:        fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B),
		TextHex:    readableTextColor(c),
		Hue:        h,
		Saturation: s,
		Lightness:  l,
		IsNeutral:  s < 0.14 || l < 0.12 || l > 0.90,
	}
}

// fallbackCoverColor is a muted color that is always the same for a book.
func fallbackCoverColor(bookID string) tabletCoverColor {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(bookID))
	sum := hash.Sum32()
	return newTabletCoverColor(hslToRGB(float64(sum%360), 0.26+float64(sum>>9%10)/100, 0.36+float64(sum>>16%12)/100))
}

func rgbToHSL(c color.NRGBA) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	d := hi - lo
	if d == 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, min(s, 1), l
}

func hslToRGB(h, s, l float64) color.NRGBA {
	a := s * min(l, 1-l)
	channel := func(n float64) uint8 {
		k := math.Mod(n+h/30, 12)
		return uint8(math.Round(255 * (l - a*max(-1, min(k-3, 9-k, 1)))))
	}
	return color.NRGBA{R: channel(0), G: channel(8), B: channel(4), A: 255}
}

// readableTextColor returns the text color with the higher WCAG contrast ratio
// against background.
func readableTextColor(background color.NRGBA) string {
	bg := relativeLuminance(background)
	light := 1.05 / (bg + 0.05)
	dark := (bg + 0.05) / (relativeLuminance(color.NRGBA{R: 0x1a, G: 0x1a, B: 0x1a, A: 255}) + 0.05)
	if light >= dark {
		return tabletLightText
	}
	return tabletDarkText
}

func relativeLuminance(c color.NRGBA) float64 {
	linear := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}
