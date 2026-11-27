package auth

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPAlbumUploadThumbnailSteps struct {
	Backend   legacy.WAPGDIBackend
	Lower     func(legacy.Text) (legacy.Text, error)
	EndsWith  func(legacy.Text, legacy.Text) (bool, error)
	IsPending func(error) bool
	Observe   func(string) error
}

type WAPAlbumUploadThumbnailGeometry struct {
	Width, Height, SourceWidth, SourceHeight int32
}

type wapThumbnailFailure struct{ err error }

func wapThumbnailRecover(err *error) {
	if value := recover(); value != nil {
		if failure, ok := value.(wapThumbnailFailure); ok {
			*err = failure.err
		} else {
			panic(value)
		}
	}
}
func wapThumbnailCheck(err error) {
	if err != nil {
		panic(wapThumbnailFailure{err})
	}
}
func wapThumbnailOperation[T any](p WAPAlbumUploadThumbnailSteps, stage string, operation func() (T, error)) T {
	if p.Observe != nil {
		wapThumbnailCheck(p.Observe(stage))
	}
	value, err := operation()
	wapThumbnailCheck(err)
	return value
}
func wapThumbnailDo(p WAPAlbumUploadThumbnailSteps, stage string, operation func() error) {
	wapThumbnailOperation(p, stage, func() (bool, error) { return true, operation() })
}
func wapThumbnailPending(stage string) error {
	return fmt.Errorf("%w: %s", legacy.ErrWAPGDIPending, stage)
}

// Multiplication is unchecked Int32. Exceptional division domains remain
// explicit Pending until their native CLR exception/text qualification exists.
func wapThumbnailDivide(value, divisor int32) int32 {
	if divisor == 0 || value == math.MinInt32 && divisor == -1 {
		wapThumbnailCheck(wapThumbnailPending("Int32 thumbnail division exception"))
	}
	return value / divisor
}

func WAPAlbumUploadThumbnailSize(reference bool, width, height int32, mode legacy.Text, getWidth, getHeight func() (int32, error)) (result WAPAlbumUploadThumbnailGeometry, err error) {
	defer wapThumbnailRecover(&err)
	if getWidth == nil || getHeight == nil {
		return result, wapThumbnailPending("Image.Width/Height dependencies")
	}
	w, h := min(width, int32(1000)), min(height, int32(1000))
	read := func(fn func() (int32, error)) int32 { value, err := fn(); wapThumbnailCheck(err); return value }
	sw, sh := read(getWidth), read(getHeight)
	switch {
	case slices.Equal(mode, legacy.TextFromString("HW")):
	case slices.Equal(mode, legacy.TextFromString("W")):
		factor := width
		if reference {
			if read(getWidth) <= w {
				w = read(getWidth)
			}
			factor = w
		}
		numerator := read(getHeight) * factor
		h = min(wapThumbnailDivide(numerator, read(getWidth)), int32(1000))
	case slices.Equal(mode, legacy.TextFromString("H")):
		factor := height
		if reference {
			if read(getHeight) <= h {
				h = read(getHeight)
			}
			factor = h
		}
		numerator := read(getWidth) * factor
		w = min(wapThumbnailDivide(numerator, read(getHeight)), int32(1000))
	default:
		return result, wapThumbnailPending("thumbnail mode outside first W/H/HW slice")
	}
	return WAPAlbumUploadThumbnailGeometry{Width: w, Height: h, SourceWidth: sw, SourceHeight: sh}, nil
}

func runWAPAlbumUploadThumbnail(reference bool, source, target legacy.Text, width, height int32, mode legacy.Text, p WAPAlbumUploadThumbnailSteps) (err error) {
	defer wapThumbnailRecover(&err)
	if p.Backend == nil {
		return wapThumbnailPending("actual image backend is missing")
	}
	b := p.Backend
	image := wapThumbnailOperation(p, "from-file", func() (*legacy.WAPGDIImage, error) { return b.LoadImage(source) })
	geometry, err := WAPAlbumUploadThumbnailSize(reference, width, height, mode,
		func() (int32, error) {
			return wapThumbnailOperation(p, "width", func() (int32, error) { return b.Width(image) }), nil
		},
		func() (int32, error) {
			return wapThumbnailOperation(p, "height", func() (int32, error) { return b.Height(image) }), nil
		})
	wapThumbnailCheck(err)
	bitmap := wapThumbnailOperation(p, "bitmap", func() (*legacy.WAPGDIImage, error) { return b.Bitmap(geometry.Width, geometry.Height) })
	graphics := wapThumbnailOperation(p, "graphics", func() (*legacy.WAPGDIGraphics, error) { return b.Graphics(bitmap) })
	wapThumbnailDo(p, "interpolation", func() error { return b.Interpolation(graphics, 2) })
	wapThumbnailDo(p, "smoothing", func() error { return b.Smoothing(graphics, 2) })
	wapThumbnailDo(p, "clear", func() error { return b.Clear(graphics, 0x00ffffff) })
	wapThumbnailDo(p, "draw", func() error {
		return b.DrawImage(graphics, image, 0, 0, geometry.Width, geometry.Height, 0, 0, geometry.SourceWidth, geometry.SourceHeight, 2)
	})
	// F enters its try here and rethrows ordinary errors; S's try started at
	// FromFile. No finally/defer releases resources on a failed earlier stage.
	wapThumbnailDo(p, "dispose-source", func() error { return b.DisposeImage(image) })
	wapThumbnailDo(p, "dispose-graphics", func() error { return b.DisposeGraphics(graphics) })
	quality := uint32(90)
	codecs := wapThumbnailOperation(p, "codecs", b.Codecs)
	var jpeg *legacy.WAPGDICodec
	for _, codec := range codecs {
		if codec == nil || codec.FormatDescription == nil {
			wapThumbnailCheck(legacy.ErrCLRNullString)
		}
		if slices.Equal(codec.FormatDescription, legacy.TextFromString("JPEG")) {
			jpeg = codec
			break
		}
	}
	ends := func(suffix string) bool {
		lower := wapThumbnailOperation(p, "lower", func() (legacy.Text, error) {
			if p.Lower == nil {
				return nil, wapThumbnailPending("target ToLower dependency")
			}
			return p.Lower(target)
		})
		return wapThumbnailOperation(p, "ends:"+suffix, func() (bool, error) {
			if p.EndsWith == nil {
				return false, wapThumbnailPending("target culture EndsWith dependency")
			}
			return p.EndsWith(lower, legacy.TextFromString(suffix))
		})
	}
	switch {
	case ends(".jpg") || ends(".jpeg"):
		if jpeg != nil {
			wapThumbnailDo(p, "save-encoder", func() error { return b.Save(bitmap, target, jpeg, &quality) })
		} else {
			wapThumbnailDo(p, "save-JPEG", func() error { return b.SaveFormat(bitmap, target, "JPEG") })
		}
	case ends(".gif"):
		wapThumbnailDo(p, "save-GIF", func() error { return b.SaveFormat(bitmap, target, "GIF") })
	case ends(".png"):
		wapThumbnailDo(p, "save-PNG", func() error { return b.SaveFormat(bitmap, target, "PNG") })
	case ends(".bmp"):
		wapThumbnailDo(p, "save-BMP", func() error { return b.SaveFormat(bitmap, target, "BMP") })
	default:
		wapThumbnailDo(p, "save-default", func() error { return b.SaveDefault(bitmap, target) })
	}
	wapThumbnailDo(p, "dispose-output", func() error { return b.DisposeImage(bitmap) })
	return nil
}

// Static owner Ensure belongs to the caller, outside the original S method's
// catch. Missing/unsupported backend and other known Pending never mean success.
func MakeWAPAlbumUploadThumbnail(reference bool, source, target legacy.Text, width, height int32, mode legacy.Text, p WAPAlbumUploadThumbnailSteps) error {
	err := runWAPAlbumUploadThumbnail(reference, source, target, width, height, mode, p)
	if reference && err != nil && !errors.Is(err, legacy.ErrWAPGDIPending) && !(p.IsPending != nil && p.IsPending(err)) {
		return nil
	}
	return err
}
