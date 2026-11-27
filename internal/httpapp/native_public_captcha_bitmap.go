package httpapp

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"io"
	"math"

	"kelin-go/internal/legacy"
)

const nativePublicCaptchaAtlasSHA256 = "091b202fddf5bee66e1174ed3bf053ab8feb29fa41bdb9d78f449deb03a9a3af"
const nativePublicCaptchaWidth, nativePublicCaptchaHeight = 50, 20
const nativePublicCaptchaAtlasBytes = 10000 * nativePublicCaptchaWidth * nativePublicCaptchaHeight

var ErrNativePublicCaptchaImage = errors.New("native public captcha image unavailable")

// This immutable asset is the original Arial 15 Regular DrawString bitmap,
// not a replacement font. Production does not load fonts or invoke GDI/.NET.
//
//go:embed assets/public-captcha-glyphs.gz
var nativePublicCaptchaAtlasFS embed.FS

type NativePublicCaptchaBitmap struct{ atlas []byte }

func NewNativePublicCaptchaBitmap() (*NativePublicCaptchaBitmap, error) {
	compressed, err := nativePublicCaptchaAtlasFS.ReadFile("assets/public-captcha-glyphs.gz")
	if err != nil {
		return nil, ErrNativePublicCaptchaImage
	}
	return nativePublicCaptchaLoadAtlas(compressed)
}

func nativePublicCaptchaLoadAtlas(compressed []byte) (*NativePublicCaptchaBitmap, error) {
	digest := sha256.Sum256(compressed)
	if hex.EncodeToString(digest[:]) != nativePublicCaptchaAtlasSHA256 {
		return nil, ErrNativePublicCaptchaImage
	}
	z, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, ErrNativePublicCaptchaImage
	}
	data, readErr := io.ReadAll(io.LimitReader(z, nativePublicCaptchaAtlasBytes+1))
	closeErr := z.Close()
	if readErr != nil || closeErr != nil || len(data) != nativePublicCaptchaAtlasBytes {
		return nil, ErrNativePublicCaptchaImage
	}
	for _, alpha := range data {
		if alpha != 0 && alpha != 255 {
			return nil, ErrNativePublicCaptchaImage
		}
	}
	return &NativePublicCaptchaBitmap{atlas: data}, nil
}

func nativePublicCaptchaCodeIndex(code string) (int, error) {
	if len(code) != 4 {
		return 0, ErrNativePublicCaptchaImage
	}
	index := 0
	for i := range code {
		if code[i] < '0' || code[i] > '9' {
			return 0, ErrNativePublicCaptchaImage
		}
		index = index*10 + int(code[i]-'0')
	}
	return index, nil
}

func nativePublicCaptchaCreateCode(random *legacy.FrameworkRandom) (string, error) {
	if random == nil {
		return "", ErrNativePublicCaptchaImage
	}
	const digits = "1234567890"
	var code [4]byte
	for i := range code {
		index, err := random.NextRange(0, len(digits))
		if err != nil {
			return "", ErrNativePublicCaptchaImage
		}
		code[i] = digits[index]
	}
	return string(code[:]), nil
}

func nativePublicCaptchaPalette() color.Palette {
	p := color.Palette{color.RGBA{250, 226, 100, 255}, color.RGBA{211, 211, 211, 255}, color.White, color.RGBA{192, 192, 192, 255}}
	for i := 0; i <= 128; i++ {
		p = append(p, color.RGBA{uint8(i), uint8(i), uint8(255 - int(math.Round(float64(i)*127/128))), 255})
	}
	return p
}

// Retain the original angle-scalable rectangle gradient. GDI raster tie rules
// and its GIF quantizer still require the parent's original-image comparison.
func nativePublicCaptchaGradientIndex(x, y int) uint8 {
	angle := 1.2 * math.Pi / 180
	c, s := math.Cos(angle), math.Sin(angle)
	t := .5 + ((float64(x)+.5-25)*c/50+(float64(y)+.5-10)*s/20)/(math.Abs(c)+math.Abs(s))
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return uint8(4 + int(math.Round(t*128)))
}

func nativePublicCaptchaLine(bitmap *image.Paletted, x, y, x2, y2 int) {
	dx, dy := x2-x, y2-y
	sx, sy := 1, 1
	if dx < 0 {
		dx = -dx
		sx = -1
	}
	if dy < 0 {
		dy = -dy
		sy = -1
	}
	err := dx - dy
	for {
		bitmap.SetColorIndex(x, y, 1)
		if x == x2 && y == y2 {
			return
		}
		twice := 2 * err
		if twice > -dy {
			err -= dy
			x += sx
		}
		if twice < dx {
			err += dx
			y += sy
		}
	}
}

func (r *NativePublicCaptchaBitmap) Render(code string, noise *legacy.FrameworkRandom) ([]byte, error) {
	if r == nil || len(r.atlas) != nativePublicCaptchaAtlasBytes || noise == nil {
		return nil, ErrNativePublicCaptchaImage
	}
	index, err := nativePublicCaptchaCodeIndex(code)
	if err != nil {
		return nil, err
	}
	bitmap := image.NewPaletted(image.Rect(0, 0, 50, 20), nativePublicCaptchaPalette())
	for i := 0; i < 12; i++ {
		x, err := noise.NextRange(0, 50)
		if err != nil {
			return nil, ErrNativePublicCaptchaImage
		}
		x2, err := noise.NextRange(0, 50)
		if err != nil {
			return nil, ErrNativePublicCaptchaImage
		}
		y, err := noise.NextRange(0, 20)
		if err != nil {
			return nil, ErrNativePublicCaptchaImage
		}
		y2, err := noise.NextRange(0, 20)
		if err != nil {
			return nil, ErrNativePublicCaptchaImage
		}
		nativePublicCaptchaLine(bitmap, x, y, x2, y2)
	}
	mask := r.atlas[index*1000 : (index+1)*1000]
	for y := 0; y < 20; y++ {
		for x := 0; x < 50; x++ {
			if mask[y*50+x] == 255 {
				bitmap.SetColorIndex(x, y, nativePublicCaptchaGradientIndex(x, y))
			}
		}
	}
	for i := 0; i < 10; i++ {
		x, err := noise.NextRange(0, 50)
		if err != nil {
			return nil, ErrNativePublicCaptchaImage
		}
		y, err := noise.NextRange(0, 20)
		if err != nil {
			return nil, ErrNativePublicCaptchaImage
		}
		bitmap.SetColorIndex(x, y, 2)
	}
	for x := 0; x < 50; x++ {
		bitmap.SetColorIndex(x, 0, 3)
		bitmap.SetColorIndex(x, 19, 3)
	}
	for y := 0; y < 20; y++ {
		bitmap.SetColorIndex(0, y, 3)
		bitmap.SetColorIndex(49, y, 3)
	}
	var output bytes.Buffer
	if err := gif.Encode(&output, bitmap, nil); err != nil {
		return nil, ErrNativePublicCaptchaImage
	}
	return output.Bytes(), nil
}
