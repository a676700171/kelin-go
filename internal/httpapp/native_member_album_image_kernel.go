package httpapp

import (
	"bytes"
	"errors"
	"image"

	xdraw "golang.org/x/image/draw"
	"kelin-go/internal/legacy"
)

type nativeAlbumImageGeometry struct{ Width, Height, X, Y, SourceWidth, SourceHeight int32 }

// Latest MakeThumbnail clamps each target axis first. W/H keep an already
// smaller source, Cut centers its source rectangle, and any other mode keeps
// the requested axes. Int32 products intentionally retain unchecked overflow.
func nativeAlbumImageSize(sw, sh, w, h int32, mode string) (nativeAlbumImageGeometry, error) {
	out := nativeAlbumImageGeometry{Width: min(w, 1000), Height: min(h, 1000), SourceWidth: sw, SourceHeight: sh}
	divide := func(value, divisor int32) (int32, error) {
		if divisor == 0 || value == -2147483648 && divisor == -1 {
			return 0, errors.New("original thumbnail Int32 division is invalid")
		}
		return value / divisor, nil
	}
	var e error
	switch mode {
	case "W":
		if sw <= out.Width {
			out.Width = sw
		}
		out.Height, e = divide(sh*out.Width, sw)
		out.Height = min(out.Height, 1000)
	case "H":
		if sh <= out.Height {
			out.Height = sh
		}
		out.Width, e = divide(sw*out.Height, sh)
		out.Width = min(out.Width, 1000)
	case "Cut":
		if float64(sw)/float64(sh) > float64(out.Width)/float64(out.Height) {
			out.SourceWidth, e = divide(sh*out.Width, out.Height)
			out.X = (sw - out.SourceWidth) / 2
		} else {
			out.SourceHeight, e = divide(sw*out.Height, out.Width)
			out.Y = (sh - out.SourceHeight) / 2
		}
	}
	if e != nil {
		return out, e
	}
	if out.Width <= 0 || out.Height <= 0 {
		return out, errors.New("original thumbnail bitmap dimension is invalid")
	}
	return out, nil
}

func nativeAlbumThumbnailData(files NativeAlbumFiles, source []byte, target legacy.Text, width, height int32, mode string) ([]byte, error) {
	if result, used, e := nativeAlbumPlatformThumbnail(files, source, target, width, height, mode); used {
		return result, e
	}
	img, _, e := image.Decode(bytes.NewReader(source))
	if e != nil {
		return nil, e
	}
	size, e := nativeAlbumImageSize(int32(img.Bounds().Dx()), int32(img.Bounds().Dy()), width, height, mode)
	if e != nil {
		return nil, e
	}
	resized := image.NewNRGBA(image.Rect(0, 0, int(size.Width), int(size.Height)))
	rect := image.Rect(img.Bounds().Min.X+int(size.X), img.Bounds().Min.Y+int(size.Y), img.Bounds().Min.X+int(size.X+size.SourceWidth), img.Bounds().Min.Y+int(size.Y+size.SourceHeight))
	xdraw.CatmullRom.Scale(resized, resized.Bounds(), img, rect, xdraw.Src, nil)
	return nativeAlbumEncode(target, resized)
}
