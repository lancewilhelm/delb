package testfixture

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func SolidPNG(t testing.TB, width, height int, fill color.RGBA) []byte {
	t.Helper()
	image := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			image.SetRGBA(x, y, fill)
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image); err != nil {
		t.Fatalf("encode solid PNG: %v", err)
	}
	return encoded.Bytes()
}
