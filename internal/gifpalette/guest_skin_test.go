package gifpalette

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func TestEncodeGuestSkinMatchesGDIPlusPixelRasters(t *testing.T) {
	cases := []struct {
		name  string
		color color.RGBA
		want  string
	}{
		{"opaque-blue", color.RGBA{R: 160, G: 194, B: 255, A: 255}, "3cb5f19f989901bcd29eb62a22ec943fd637a8c11a4e699f9b47ce8ea31307f0"},
		{"opaque-dark", color.RGBA{R: 18, G: 52, B: 86, A: 255}, "7b98a24314bb00a178fcb673c59abca0eb3c7b118136a6ec0c64037798550863"},
		{"opaque-gray", color.RGBA{R: 128, G: 128, B: 128, A: 255}, "5fdff747c84b822b292e1e993ad47a0c4a709d4150911ef39db0a68b295a5a6b"},
		{"argb", color.RGBA{R: 160, G: 194, B: 255, A: 128}, "9bf7d1e2c21fff5884d46eb866e6dbff231c09b1993400f69288842ddef0da94"},
		{"transparent", color.RGBA{R: 160, G: 194, B: 255, A: 0}, "d13d4a8b3b8add19b5970157f09d00c12cbda4fed4d74d8493156523f7069b66"},
		{"low-alpha", color.RGBA{R: 253, G: 1, B: 3, A: 1}, "db2d9fc625a54360488bd59beb66b4c51d8d97d5899f62f64aeaae5fced4a3d7"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := EncodeGuestSkin(tc.color)
			if err != nil {
				t.Fatal(err)
			}
			img, err := gif.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 10, 10) {
				t.Fatalf("bounds = %v", img.Bounds())
			}
			pixels := make([]byte, 0, 300)
			for y := 0; y < 10; y++ {
				for x := 0; x < 10; x++ {
					r, g, b, _ := img.At(x, y).RGBA()
					pixels = append(pixels, byte(r>>8), byte(g>>8), byte(b>>8))
				}
			}
			sum := sha256.Sum256(pixels)
			if got := hex.EncodeToString(sum[:]); got != tc.want {
				t.Fatalf("decoded RGB SHA256 = %s, want %s", got, tc.want)
			}
		})
	}
}
