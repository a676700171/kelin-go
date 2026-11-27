package auth

import (
	"errors"
	"fmt"
	"runtime"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPAlbumWatermarkTextSteps struct {
	WAPAlbumWatermarkPictureSteps
	Backend           legacy.WAPGDITextBackend
	IndexOf           func(legacy.Text, legacy.Text) (int, error)
	NewColorConverter func() error
	ConvertColor      func(legacy.Text) (uint32, error)
}

type wapWatermarkTextLocals struct {
	source, output *legacy.WAPGDIImage
	graphics       *legacy.WAPGDIGraphics
	font           *legacy.WAPGDIFont
	brush          *legacy.WAPGDIBrush
}

func watermarkTextPending(stage string) error {
	return fmt.Errorf("%w: AddWater %s", legacy.ErrWAPGDIPending, stage)
}

func (l *wapWatermarkTextLocals) catch(p WAPAlbumWatermarkTextSteps, inner error) error {
	if errors.Is(inner, legacy.ErrWAPGDIPending) || p.IsPending != nil && p.IsPending(inner) {
		return inner
	}
	if err := watermarkPictureObserve(p.WAPAlbumWatermarkPictureSteps, "catch-dispose-graphics"); err != nil {
		return err
	}
	if l.graphics == nil {
		return &WAPAlbumWatermarkNullReference{Stage: "AddWater.catch.graphics.Dispose"}
	}
	if err := p.Backend.DisposeGraphics(l.graphics); err != nil {
		return err
	}
	if err := watermarkPictureObserve(p.WAPAlbumWatermarkPictureSteps, "catch-dispose-source"); err != nil {
		return err
	}
	if l.source == nil {
		return &WAPAlbumWatermarkNullReference{Stage: "AddWater.catch.image.Dispose"}
	}
	if err := p.Backend.DisposeImage(l.source); err != nil {
		return err
	}
	l.source = nil
	if err := watermarkPictureObserve(p.WAPAlbumWatermarkPictureSteps, "catch-clear-source"); err != nil {
		return err
	}
	l.graphics = nil
	if err := watermarkPictureObserve(p.WAPAlbumWatermarkPictureSteps, "catch-clear-graphics"); err != nil {
		return err
	}
	if p.ExceptionText == nil {
		return watermarkTextPending("Exception.ToString dependency")
	}
	if err := watermarkPictureObserve(p.WAPAlbumWatermarkPictureSteps, "catch-exception-text"); err != nil {
		return err
	}
	message, err := p.ExceptionText(inner)
	if err != nil {
		return err
	}
	if message == nil {
		return watermarkTextPending("new Exception(null) default message")
	}
	return &WAPAlbumWatermarkException{Message: slices.Clone(message)}
}

// AddWater's opening, small-image and color-length stages are outside its try.
// Both saved versions use this body; neither swallows ordinary watermark errors.
func AddWAPAlbumWatermarkText(source, target, text, logo legacy.Text, fontSize int64, color legacy.Text, p WAPAlbumWatermarkTextSteps) (err error) {
	if logo == nil {
		return &WAPAlbumWatermarkNullReference{Stage: "AddWater.logourl.IndexOf"}
	}
	if len(logo) != 0 {
		if p.IndexOf == nil {
			return watermarkTextPending("culture String.IndexOf dependency")
		}
		index, indexErr := p.IndexOf(logo, legacy.TextFromString(":"))
		if indexErr != nil {
			return indexErr
		}
		if index > 0 {
			picture := p.WAPAlbumWatermarkPictureSteps
			picture.Backend = p.Backend
			return AddWAPAlbumWatermarkPicture(source, target, logo, picture)
		}
	}
	if p.Backend == nil {
		return watermarkTextPending("actual image/text backend")
	}
	b := p.Backend
	q := p.WAPAlbumWatermarkPictureSteps
	l := &wapWatermarkTextLocals{}
	insideTry := false
	defer func() {
		if value := recover(); value != nil {
			failure, ok := value.(wapWatermarkPictureFailure)
			if !ok {
				panic(value)
			}
			if insideTry {
				err = l.catch(p, failure.err)
			} else {
				err = failure.err
			}
		}
		// Font and Brush are deliberately not explicitly disposed in the
		// original body or catch. This does not claim CLR GC timing parity.
		runtime.KeepAlive(l.source)
		runtime.KeepAlive(l.output)
		runtime.KeepAlive(l.graphics)
		runtime.KeepAlive(l.font)
		runtime.KeepAlive(l.brush)
	}()
	l.source = watermarkPictureOperation(q, "load-source", func() (*legacy.WAPGDIImage, error) { return b.LoadImage(source) })
	width := func() int32 {
		return watermarkPictureOperation(q, "width", func() (int32, error) { return b.Width(l.source) })
	}
	height := func() int32 {
		return watermarkPictureOperation(q, "height", func() (int32, error) { return b.Height(l.source) })
	}
	if width() < 100 {
		watermarkPictureDo(q, "dispose-small-source", func() error { return b.DisposeImage(l.source) })
		return nil
	}
	if fontSize < 10 || fontSize > 100 {
		fontSize = 18
	}
	if color == nil {
		return &WAPAlbumWatermarkNullReference{Stage: "AddWater.color.Length"}
	}
	if len(color) != 6 {
		color = legacy.TextFromString("FAE264")
	}
	color = append(legacy.Text{'#'}, color...)
	insideTry = true
	watermarkPictureDo(q, "new-color-converter", func() error {
		if p.NewColorConverter == nil {
			return watermarkTextPending("WebColorConverter constructor dependency")
		}
		return p.NewColorConverter()
	})
	l.graphics = watermarkPictureOperation(q, "graphics", func() (*legacy.WAPGDIGraphics, error) { return b.Graphics(l.source) })
	w, h := width(), height()
	watermarkPictureDo(q, "draw-source", func() error { return b.DrawImageRect(l.graphics, l.source, 0, 0, w, h) })
	l.font = watermarkPictureOperation(q, "font", func() (*legacy.WAPGDIFont, error) { return b.FontSimSun(float32(fontSize)) })
	argb := watermarkPictureOperation(q, "convert-color", func() (uint32, error) {
		if p.ConvertColor == nil {
			return 0, watermarkTextPending("WebColorConverter.ConvertFromString dependency")
		}
		return p.ConvertColor(color)
	})
	l.brush = watermarkPictureOperation(q, "brush", func() (*legacy.WAPGDIBrush, error) { return b.SolidBrush(argb) })
	watermarkPictureDo(q, "draw-text", func() error { return b.DrawString(l.graphics, text, l.font, l.brush, 2, 2) })
	watermarkPictureDo(q, "dispose-graphics", func() error { return b.DisposeGraphics(l.graphics) })
	l.output = watermarkPictureOperation(q, "bitmap-copy", func() (*legacy.WAPGDIImage, error) { return legacy.CopyWAPGDIBitmap(b, l.source) })
	watermarkPictureDo(q, "dispose-source", func() error { return b.DisposeImage(l.source) })
	quality := uint32(90)
	codecs := watermarkPictureOperation(q, "codecs", b.Codecs)
	var jpeg *legacy.WAPGDICodec
	for _, codec := range codecs {
		if codec == nil || codec.FormatDescription == nil {
			watermarkPictureCheck(&WAPAlbumWatermarkNullReference{Stage: "AddWater.codec.FormatDescription.Equals"})
		}
		if slices.Equal(codec.FormatDescription, legacy.TextFromString("JPEG")) {
			jpeg = codec
			break
		}
	}
	ends := func(suffix string) bool {
		lower := watermarkPictureOperation(q, "lower", func() (legacy.Text, error) {
			if p.Lower == nil {
				return nil, watermarkTextPending("String.ToLower dependency")
			}
			return p.Lower(target)
		})
		return watermarkPictureOperation(q, "ends:"+suffix, func() (bool, error) {
			if p.EndsWith == nil {
				return false, watermarkTextPending("culture EndsWith dependency")
			}
			return p.EndsWith(lower, legacy.TextFromString(suffix))
		})
	}
	switch {
	case ends(".jpg") || ends(".jpeg"):
		if jpeg != nil {
			watermarkPictureDo(q, "save-encoder", func() error { return b.Save(l.output, target, jpeg, &quality) })
		} else {
			watermarkPictureDo(q, "save-JPEG", func() error { return b.SaveFormat(l.output, target, "JPEG") })
		}
	case ends(".gif"):
		watermarkPictureDo(q, "save-GIF", func() error { return b.SaveFormat(l.output, target, "GIF") })
	case ends(".png"):
		watermarkPictureDo(q, "save-PNG", func() error { return b.SaveFormat(l.output, target, "PNG") })
	case ends(".bmp"):
		watermarkPictureDo(q, "save-BMP", func() error { return b.SaveFormat(l.output, target, "BMP") })
	default:
		watermarkPictureDo(q, "save-default", func() error { return b.SaveDefault(l.output, target) })
	}
	watermarkPictureDo(q, "dispose-output", func() error { return b.DisposeImage(l.output) })
	return nil
}
