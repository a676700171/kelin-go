package httpapp

import (
	"bytes"
	"image/color"
	"image/gif"
	"testing"

	"kelin-go/internal/legacy"
)

func nativePublicCaptchaBitmapFixture(t *testing.T) *NativePublicCaptchaBitmap {
	t.Helper()
	bitmap, err := NewNativePublicCaptchaBitmap()
	if err != nil {
		t.Fatal("parent must assemble the pinned original glyph asset", err)
	}
	return bitmap
}

func TestNativePublicCaptchaOriginalAtlasPinAndBinaryMask(t *testing.T) {
	bitmap := nativePublicCaptchaBitmapFixture(t)
	if len(bitmap.atlas) != 10000000 {
		t.Fatal("original mask size changed")
	}
	ones := 0
	for _, a := range bitmap.atlas {
		if a != 0 && a != 255 {
			t.Fatal("unexpected alpha")
		}
		if a == 255 {
			ones++
		}
	}
	if ones != 3592000 {
		t.Fatal("original Arial mask occupancy changed", ones)
	}
	data, err := nativePublicCaptchaAtlasFS.ReadFile("assets/public-captcha-glyphs.gz")
	if err != nil {
		t.Fatal(err)
	}
	data = append([]byte(nil), data...)
	data[len(data)/2] ^= 1
	if _, err := nativePublicCaptchaLoadAtlas(data); err == nil {
		t.Fatal("changed compressed glyph asset admitted")
	}
}

func TestNativePublicCaptchaCreateCodeUsesOriginalArrayAndFourCalls(t *testing.T) {
	for _, seed := range []int32{0, 1, -1, 2147483647, -2147483648} {
		random, witness := legacy.NewFrameworkRandom(seed), legacy.NewFrameworkRandom(seed)
		want := ""
		for i := 0; i < 4; i++ {
			n, err := witness.NextRange(0, 10)
			if err != nil {
				t.Fatal(err)
			}
			want += string("1234567890"[n])
		}
		got, err := nativePublicCaptchaCreateCode(random)
		if err != nil || got != want || random.NextInt32() != witness.NextInt32() {
			t.Fatal(seed, got, want, err)
		}
	}
	if _, err := nativePublicCaptchaCreateCode(nil); err == nil {
		t.Fatal("nil Random admitted")
	}
}

func TestNativePublicCaptchaCodeIndexIncludesLeadingZeroAndRejectsOthers(t *testing.T) {
	for code, want := range map[string]int{"0000": 0, "0123": 123, "9999": 9999} {
		got, err := nativePublicCaptchaCodeIndex(code)
		if got != want || err != nil {
			t.Fatal(code, got, err)
		}
	}
	for _, code := range []string{"", "123", "12345", "12a4", " 123", "\uff11\uff12\uff13\uff14"} {
		if _, err := nativePublicCaptchaCodeIndex(code); err == nil {
			t.Fatal("invalid code admitted", code)
		}
	}
}

func TestNativePublicCaptchaGIFRetains50x20PaletteAndLastSilverBorder(t *testing.T) {
	bitmap := nativePublicCaptchaBitmapFixture(t)
	data, err := bitmap.Render("0123", legacy.NewFrameworkRandom(41))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("GIF")) {
		t.Fatal("not GIF")
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(decoded.Image) != 1 || decoded.Config.Width != 50 || decoded.Config.Height != 20 {
		t.Fatal("original extent/format changed", err)
	}
	p := decoded.Image[0]
	for x := 0; x < 50; x++ {
		for _, y := range []int{0, 19} {
			if color.RGBAModel.Convert(p.At(x, y)) != (color.RGBA{192, 192, 192, 255}) {
				t.Fatal("top/bottom border overwritten")
			}
		}
	}
	for y := 0; y < 20; y++ {
		for _, x := range []int{0, 49} {
			if color.RGBAModel.Convert(p.At(x, y)) != (color.RGBA{192, 192, 192, 255}) {
				t.Fatal("left/right border overwritten")
			}
		}
	}
	palette := nativePublicCaptchaPalette()
	for i, want := range []color.Color{color.RGBA{250, 226, 100, 255}, color.RGBA{211, 211, 211, 255}, color.White, color.RGBA{192, 192, 192, 255}, color.RGBA{0, 0, 255, 255}} {
		if color.RGBAModel.Convert(palette[i]) != color.RGBAModel.Convert(want) {
			t.Fatal("original color changed", i)
		}
	}
	if color.RGBAModel.Convert(palette[len(palette)-1]) != (color.RGBA{128, 128, 128, 255}) {
		t.Fatal("Gray endpoint changed")
	}
}

func TestNativePublicCaptchaNoiseConsumesOriginal48Then20Calls(t *testing.T) {
	bitmap := nativePublicCaptchaBitmapFixture(t)
	random, witness := legacy.NewFrameworkRandom(1234), legacy.NewFrameworkRandom(1234)
	if _, err := bitmap.Render("9999", random); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		for _, upper := range []int{50, 50, 20, 20} {
			if _, err := witness.NextRange(0, upper); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := 0; i < 10; i++ {
		for _, upper := range []int{50, 20} {
			if _, err := witness.NextRange(0, upper); err != nil {
				t.Fatal(err)
			}
		}
	}
	if random.NextInt32() != witness.NextInt32() {
		t.Fatal("original noise Random consumption changed")
	}
}

func TestNativePublicCaptchaOriginalAtlasActuallyControlsGlyphShape(t *testing.T) {
	bitmap := nativePublicCaptchaBitmapFixture(t)
	data, err := bitmap.Render("7777", legacy.NewFrameworkRandom(91))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	mask := bitmap.atlas[7777*1000 : 7778*1000]
	visible := 0
	for y := 1; y < 19; y++ {
		for x := 1; x < 49; x++ {
			pixel := color.RGBAModel.Convert(decoded.At(x, y))
			if pixel == (color.RGBA{255, 255, 255, 255}) {
				continue
			}
			if mask[y*50+x] == 255 {
				want := nativePublicCaptchaPalette()[nativePublicCaptchaGradientIndex(x, y)]
				if pixel != color.RGBAModel.Convert(want) {
					t.Fatal("not original DrawString glyph coverage", x, y)
				}
				visible++
			}
		}
	}
	if visible == 0 {
		t.Fatal("empty original glyph")
	}
}

func TestNativePublicCaptchaRendererRejectsMissingAssetAndInvalidCode(t *testing.T) {
	for _, bitmap := range []*NativePublicCaptchaBitmap{nil, {}, {atlas: []byte{255}}} {
		if _, err := bitmap.Render("1234", legacy.NewFrameworkRandom(0)); err == nil {
			t.Fatal("missing atlas admitted")
		}
	}
	bitmap := nativePublicCaptchaBitmapFixture(t)
	if _, err := bitmap.Render("12x4", legacy.NewFrameworkRandom(0)); err == nil {
		t.Fatal("invalid code admitted")
	}
	if _, err := bitmap.Render("1234", nil); err == nil {
		t.Fatal("nil noise admitted")
	}
}
