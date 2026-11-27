package gifpalette

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"io"
	"sync"
)

const ditherMaskGzipBase64 = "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"

var (
	maskOnce      sync.Once
	ditherMasks   [2 * 256 * 13]byte
	ditherMaskErr error
)

var (
	rLevels    = [...]uint8{0, 51, 102, 153, 204, 255}
	gLevels    = [...]uint8{0, 43, 85, 128, 170, 213, 255}
	gifPalette = buildPalette()
)

// EncodeGuestSkin returns the same 10x10 dithered RGB raster as GDI+ for the
// solid color swatches used by the original guest skin page.
func EncodeGuestSkin(source color.Color) ([]byte, error) {
	maskOnce.Do(loadDitherMasks)
	if ditherMaskErr != nil {
		return nil, ditherMaskErr
	}
	red, green, blue := opaqueRGB(source)
	img := image.NewPaletted(image.Rect(0, 0, 10, 10), gifPalette)
	for i := 0; i < 100; i++ {
		x, y := i%10, i/10
		ri := ditherIndex(0, red, i, rLevels[:])
		gi := ditherIndex(1, green, i, gLevels[:])
		bi := ditherIndex(0, blue, i, rLevels[:])
		img.SetColorIndex(x, y, uint8(1+ri*(len(gLevels)*len(rLevels))+gi*len(rLevels)+bi))
	}
	var output bytes.Buffer
	if err := gif.Encode(&output, img, &gif.Options{NumColors: 256}); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func opaqueRGB(source color.Color) (uint8, uint8, uint8) {
	red, green, blue, alpha := source.RGBA()
	a := uint8(alpha >> 8)
	if a == 0 {
		return 0, 0, 0
	}
	return unpremultiply(red>>8, uint32(a)), unpremultiply(green>>8, uint32(a)), unpremultiply(blue>>8, uint32(a))
}

func unpremultiply(channel, alpha uint32) uint8 {
	premultiplied := (channel*alpha + 127) / 255
	reciprocal := (255 * 65536) / alpha
	return uint8((premultiplied * reciprocal) >> 16)
}

func ditherIndex(channel int, value uint8, pixel int, levels []uint8) int {
	low := 0
	for low+1 < len(levels) && levels[low+1] <= value {
		low++
	}
	if low+1 == len(levels) || !maskBit(channel, value, pixel) {
		return low
	}
	return low + 1
}

func maskBit(channel int, value uint8, pixel int) bool {
	offset := (channel*256+int(value))*13 + pixel/8
	return ditherMasks[offset]&(1<<uint(pixel%8)) != 0
}

func buildPalette() color.Palette {
	palette := make(color.Palette, 1, 1+len(rLevels)*len(gLevels)*len(rLevels))
	palette[0] = color.White
	for _, red := range rLevels {
		for _, green := range gLevels {
			for _, blue := range rLevels {
				palette = append(palette, color.RGBA{R: red, G: green, B: blue, A: 255})
			}
		}
	}
	return palette
}

func loadDitherMasks() {
	encoded, err := base64.StdEncoding.DecodeString(ditherMaskGzipBase64)
	if err != nil {
		ditherMaskErr = fmt.Errorf("decode guest skin dither masks: %w", err)
		return
	}
	reader, err := gzip.NewReader(bytes.NewReader(encoded))
	if err != nil {
		ditherMaskErr = fmt.Errorf("open guest skin dither masks: %w", err)
		return
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, int64(len(ditherMasks)+1)))
	if err != nil {
		ditherMaskErr = fmt.Errorf("read guest skin dither masks: %w", err)
		return
	}
	if len(data) != len(ditherMasks) {
		ditherMaskErr = errors.New("guest skin dither masks have an invalid size")
		return
	}
	copy(ditherMasks[:], data)
}
