package auth

import (
	"errors"
	"fmt"
	"runtime"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPAlbumWatermarkPictureSteps struct {
	Backend       legacy.WAPGDIBitmapBackend
	Lower         func(legacy.Text) (legacy.Text, error)
	EndsWith      func(legacy.Text, legacy.Text) (bool, error)
	ExceptionText func(error) (legacy.Text, error)
	IsPending     func(error) bool
	Observe       func(string) error
}

// new Exception(ex.ToString()) has a message, not an InnerException/cause.
type WAPAlbumWatermarkException struct{ Message legacy.Text }

func (e *WAPAlbumWatermarkException) Error() string { return e.Message.String() }
func (*WAPAlbumWatermarkException) CLRType() string { return "System.Exception" }

type WAPAlbumWatermarkNullReference struct{ Stage string }

func (e *WAPAlbumWatermarkNullReference) Error() string {
	return "System.NullReferenceException at " + e.Stage
}
func (*WAPAlbumWatermarkNullReference) CLRType() string { return "System.NullReferenceException" }

type wapWatermarkPictureFailure struct{ err error }

func watermarkPictureCheck(err error) {
	if err != nil {
		panic(wapWatermarkPictureFailure{err})
	}
}
func watermarkPicturePending(stage string) error {
	return fmt.Errorf("%w: AddWaterPic %s", legacy.ErrWAPGDIPending, stage)
}
func watermarkPictureObserve(p WAPAlbumWatermarkPictureSteps, stage string) error {
	if p.Observe != nil {
		return p.Observe(stage)
	}
	return nil
}
func watermarkPictureOperation[T any](p WAPAlbumWatermarkPictureSteps, stage string, fn func() (T, error)) T {
	watermarkPictureCheck(watermarkPictureObserve(p, stage))
	value, err := fn()
	watermarkPictureCheck(err)
	return value
}
func watermarkPictureDo(p WAPAlbumWatermarkPictureSteps, stage string, fn func() error) {
	watermarkPictureOperation(p, stage, func() (bool, error) { return true, fn() })
}

type wapWatermarkPictureLocals struct {
	source, logo, output *legacy.WAPGDIImage
	graphics             *legacy.WAPGDIGraphics
}

func (l *wapWatermarkPictureLocals) catch(p WAPAlbumWatermarkPictureSteps, inner error) error {
	if errors.Is(inner, legacy.ErrWAPGDIPending) || p.IsPending != nil && p.IsPending(inner) {
		return inner
	}
	if err := watermarkPictureObserve(p, "catch-dispose-source"); err != nil {
		return err
	}
	if l.source == nil {
		return &WAPAlbumWatermarkNullReference{Stage: "AddWaterPic.catch.image.Dispose"}
	}
	if err := p.Backend.DisposeImage(l.source); err != nil {
		return err
	}
	l.source = nil
	if err := watermarkPictureObserve(p, "catch-clear-source"); err != nil {
		return err
	}
	l.logo = nil
	if err := watermarkPictureObserve(p, "catch-clear-logo"); err != nil {
		return err
	}
	if p.ExceptionText == nil {
		return watermarkPicturePending("Exception.ToString dependency")
	}
	if err := watermarkPictureObserve(p, "catch-exception-text"); err != nil {
		return err
	}
	message, err := p.ExceptionText(inner)
	if err != nil {
		return err
	}
	if message == nil {
		return watermarkPicturePending("new Exception(null) default message")
	}
	return &WAPAlbumWatermarkException{Message: slices.Clone(message)}
}

// Both F and S use this same logo-watermark chain. S does not swallow its
// ordinary errors as it does in the five-argument thumbnail method.
func AddWAPAlbumWatermarkPicture(source, target, logo legacy.Text, p WAPAlbumWatermarkPictureSteps) (err error) {
	if p.Backend == nil {
		return watermarkPicturePending("actual image backend")
	}
	b := p.Backend
	l := &wapWatermarkPictureLocals{}
	defer func() {
		if value := recover(); value != nil {
			failure, ok := value.(wapWatermarkPictureFailure)
			if !ok {
				panic(value)
			}
			err = l.catch(p, failure.err)
		}
		// No compensating Dispose for logo, Graphics or output is present in
		// the original catch. Keep native wrappers through this call only.
		runtime.KeepAlive(l.source)
		runtime.KeepAlive(l.logo)
		runtime.KeepAlive(l.graphics)
		runtime.KeepAlive(l.output)
	}()
	l.source = watermarkPictureOperation(p, "load-source", func() (*legacy.WAPGDIImage, error) { return b.LoadImage(source) })
	l.logo = watermarkPictureOperation(p, "load-logo", func() (*legacy.WAPGDIImage, error) { return b.LoadImage(logo) })
	l.graphics = watermarkPictureOperation(p, "graphics", func() (*legacy.WAPGDIGraphics, error) { return b.Graphics(l.source) })
	width := func(image *legacy.WAPGDIImage) int32 {
		return watermarkPictureOperation(p, "width", func() (int32, error) { return b.Width(image) })
	}
	height := func(image *legacy.WAPGDIImage) int32 {
		return watermarkPictureOperation(p, "height", func() (int32, error) { return b.Height(image) })
	}
	// Preserve all repeated getters and unchecked Int32 subtractions. Large
	// logos get negative destination coordinates; they are not resized.
	dx := width(l.source) - width(l.logo)
	dy := height(l.source) - height(l.logo)
	dw, dh := width(l.logo), height(l.logo)
	sw, sh := width(l.logo), height(l.logo)
	watermarkPictureDo(p, "draw-logo", func() error { return b.DrawImage(l.graphics, l.logo, dx, dy, dw, dh, 0, 0, sw, sh, 2) })
	watermarkPictureDo(p, "dispose-graphics", func() error { return b.DisposeGraphics(l.graphics) })
	l.output = watermarkPictureOperation(p, "bitmap-copy", func() (*legacy.WAPGDIImage, error) { return legacy.CopyWAPGDIBitmap(b, l.source) })
	watermarkPictureDo(p, "dispose-source", func() error { return b.DisposeImage(l.source) })
	quality := uint32(90)
	codecs := watermarkPictureOperation(p, "codecs", b.Codecs)
	var jpeg *legacy.WAPGDICodec
	for _, codec := range codecs {
		if codec == nil || codec.FormatDescription == nil {
			watermarkPictureCheck(&WAPAlbumWatermarkNullReference{Stage: "AddWaterPic.codec.FormatDescription.Equals"})
		}
		if slices.Equal(codec.FormatDescription, legacy.TextFromString("JPEG")) {
			jpeg = codec
			break
		}
	}
	ends := func(suffix string) bool {
		lower := watermarkPictureOperation(p, "lower", func() (legacy.Text, error) {
			if p.Lower == nil {
				return nil, watermarkPicturePending("String.ToLower dependency")
			}
			return p.Lower(target)
		})
		return watermarkPictureOperation(p, "ends:"+suffix, func() (bool, error) {
			if p.EndsWith == nil {
				return false, watermarkPicturePending("culture EndsWith dependency")
			}
			return p.EndsWith(lower, legacy.TextFromString(suffix))
		})
	}
	switch {
	case ends(".jpg") || ends(".jpeg"):
		if jpeg != nil {
			watermarkPictureDo(p, "save-encoder", func() error { return b.Save(l.output, target, jpeg, &quality) })
		} else {
			watermarkPictureDo(p, "save-JPEG", func() error { return b.SaveFormat(l.output, target, "JPEG") })
		}
	case ends(".gif"):
		watermarkPictureDo(p, "save-GIF", func() error { return b.SaveFormat(l.output, target, "GIF") })
	case ends(".png"):
		watermarkPictureDo(p, "save-PNG", func() error { return b.SaveFormat(l.output, target, "PNG") })
	case ends(".bmp"):
		watermarkPictureDo(p, "save-BMP", func() error { return b.SaveFormat(l.output, target, "BMP") })
	default:
		watermarkPictureDo(p, "save-default", func() error { return b.SaveDefault(l.output, target) })
	}
	watermarkPictureDo(p, "dispose-output", func() error { return b.DisposeImage(l.output) })
	return nil
}
