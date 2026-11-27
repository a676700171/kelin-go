package httpapp

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The scratch adapter owns copied file images, not the original upload handles.
// Release its returned images after the source routine finishes, before deleting
// the private scratch files; preserve the source routine's error and receipt.
type nativeAlbumScratchImages struct {
	legacy.WAPGDITextBackend
	loaded []*legacy.WAPGDIImage
}

func (owned *nativeAlbumScratchImages) LoadImage(name legacy.Text) (*legacy.WAPGDIImage, error) {
	image, err := owned.WAPGDITextBackend.LoadImage(name)
	if err == nil {
		owned.loaded = append(owned.loaded, image)
	}
	return image, err
}

func (owned *nativeAlbumScratchImages) close() (err error) {
	for index := len(owned.loaded) - 1; index >= 0; index-- {
		err = errors.Join(err, owned.WAPGDITextBackend.DisposeImage(owned.loaded[index]))
	}
	owned.loaded = nil
	return err
}

// Existing pure-Go syscall GDI+ backend, not System.Web, CLR or an ASPX host.
// Scratch files live only under an explicit parent-owned writable backup root.
// Each operation keeps originals separate and returns bytes to SaveAs/readback.
func nativeAlbumGDIScratch(files NativeAlbumFiles, source []byte, target legacy.Text, run func(legacy.WAPGDIBackend, legacy.Text, legacy.Text) (bool, error)) (data []byte, noop bool, err error) {
	if !filepath.IsAbs(files.BackupRoot) {
		return nil, false, auth.ErrNativeMemberAlbum
	}
	backend, e := legacy.NewWAPGDIBackend()
	if e != nil {
		return nil, false, e
	}
	textBackend, ok := backend.(legacy.WAPGDITextBackend)
	if !ok {
		return nil, false, auth.ErrNativeMemberAlbum
	}
	owned := &nativeAlbumScratchImages{WAPGDITextBackend: textBackend}
	directory, e := os.MkdirTemp(files.BackupRoot, "native-album-image-")
	if e != nil {
		return nil, false, e
	}
	input := filepath.Join(directory, "source.image")
	output := filepath.Join(directory, "output"+path.Ext(target.String()))
	defer func() {
		err = errors.Join(err, owned.close())
		for _, name := range []string{input, output, filepath.Join(directory, "logo.image")} {
			if e := os.Remove(name); e != nil && !errors.Is(e, os.ErrNotExist) {
				err = errors.Join(err, e)
			}
		}
		err = errors.Join(err, os.Remove(directory))
	}()
	if e := os.WriteFile(input, source, 0600); e != nil {
		return nil, false, e
	}
	noop, e = run(owned, legacy.TextFromString(input), legacy.TextFromString(output))
	if e != nil {
		return nil, noop, e
	}
	if noop {
		return append([]byte(nil), source...), true, nil
	}
	data, e = os.ReadFile(output)
	return data, false, e
}

func nativeAlbumGDISave(backend legacy.WAPGDIBackend, img *legacy.WAPGDIImage, target legacy.Text) error {
	codecs, e := backend.Codecs()
	if e != nil {
		return e
	}
	var jpeg *legacy.WAPGDICodec
	for _, codec := range codecs {
		if codec != nil && codec.FormatDescription.String() == "JPEG" {
			jpeg = codec
			break
		}
	}
	switch strings.ToLower(path.Ext(target.String())) {
	case ".jpg", ".jpeg":
		if jpeg != nil {
			quality := uint32(90)
			return backend.Save(img, target, jpeg, &quality)
		}
		return backend.SaveFormat(img, target, "JPEG")
	case ".gif":
		return backend.SaveFormat(img, target, "GIF")
	case ".png":
		return backend.SaveFormat(img, target, "PNG")
	case ".bmp":
		return backend.SaveFormat(img, target, "BMP")
	default:
		return backend.SaveDefault(img, target)
	}
}

func nativeAlbumPlatformThumbnail(files NativeAlbumFiles, source []byte, target legacy.Text, width, height int32, mode string) (data []byte, used bool, err error) {
	data, _, err = nativeAlbumGDIScratch(files, source, target, func(backend legacy.WAPGDIBackend, input, output legacy.Text) (noop bool, err error) {
		original, e := backend.LoadImage(input)
		if e != nil {
			return false, e
		}
		defer func() { err = errors.Join(err, backend.DisposeImage(original)) }()
		sw, e := backend.Width(original)
		if e != nil {
			return false, e
		}
		sh, e := backend.Height(original)
		if e != nil {
			return false, e
		}
		size, e := nativeAlbumImageSize(sw, sh, width, height, mode)
		if e != nil {
			return false, e
		}
		bitmap, e := backend.Bitmap(size.Width, size.Height)
		if e != nil {
			return false, e
		}
		defer func() { err = errors.Join(err, backend.DisposeImage(bitmap)) }()
		graphics, e := backend.Graphics(bitmap)
		if e != nil {
			return false, e
		}
		drawErr := backend.Interpolation(graphics, 2)
		if drawErr == nil {
			drawErr = backend.Smoothing(graphics, 2)
		}
		if drawErr == nil {
			drawErr = backend.Clear(graphics, 0x00ffffff)
		}
		if drawErr == nil {
			drawErr = backend.DrawImage(graphics, original, 0, 0, size.Width, size.Height, size.X, size.Y, size.SourceWidth, size.SourceHeight, 2)
		}
		drawErr = errors.Join(drawErr, backend.DisposeGraphics(graphics))
		if drawErr != nil {
			return false, drawErr
		}
		return false, nativeAlbumGDISave(backend, bitmap, output)
	})
	return data, true, err
}

func nativeAlbumPlatformWatermark(files NativeAlbumFiles, source []byte, target legacy.Text, host string, logo legacy.Text, size int64, hexColor legacy.Text) (data []byte, used, noop bool, err error) {
	data, noop, err = nativeAlbumGDIScratch(files, source, target, func(raw legacy.WAPGDIBackend, input, output legacy.Text) (bool, error) {
		backend, ok := raw.(legacy.WAPGDITextBackend)
		if !ok {
			return false, auth.ErrNativeMemberAlbum
		}
		configured := logo.String()
		picture := len(logo) != 0 && strings.Index(configured, ":") > 0
		if picture {
			if !filepath.IsAbs(files.SiteRoot) || !filepath.IsAbs(configured) {
				return false, auth.ErrNativeMemberAlbum
			}
			relative, e := filepath.Rel(files.SiteRoot, configured)
			if e != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				return false, auth.ErrNativeMemberAlbum
			}
			root, e := os.OpenRoot(files.SiteRoot)
			if e != nil {
				return false, e
			}
			bytes, e := nativeAlbumReadFile(root, filepath.ToSlash(relative))
			closeErr := root.Close()
			if e != nil || closeErr != nil {
				return false, errors.Join(e, closeErr)
			}
			mark := filepath.Join(filepath.Dir(input.String()), "logo.image")
			if e := os.WriteFile(mark, bytes, 0600); e != nil {
				return false, e
			}
			defer os.Remove(mark)
			return false, auth.AddWAPAlbumWatermarkPicture(input, output, legacy.TextFromString(mark), auth.WAPAlbumWatermarkPictureSteps{Backend: backend, Lower: legacy.CLRLowerZhCN, EndsWith: func(a, b legacy.Text) (bool, error) { return strings.HasSuffix(a.String(), b.String()), nil }, ExceptionText: func(e error) (legacy.Text, error) { return legacy.TextFromString(e.Error()), nil }})
		}
		small := false
		steps := auth.WAPAlbumWatermarkTextSteps{Backend: backend, IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, NewColorConverter: func() error { return nil }, ConvertColor: func(value legacy.Text) (uint32, error) {
			rgb, e := strconv.ParseUint(strings.TrimPrefix(value.String(), "#"), 16, 24)
			return 0xff000000 | uint32(rgb), e
		}, WAPAlbumWatermarkPictureSteps: auth.WAPAlbumWatermarkPictureSteps{Lower: legacy.CLRLowerZhCN, EndsWith: func(a, b legacy.Text) (bool, error) { return strings.HasSuffix(a.String(), b.String()), nil }, ExceptionText: func(e error) (legacy.Text, error) { return legacy.TextFromString(e.Error()), nil }, Observe: func(stage string) error {
			if stage == "dispose-small-source" {
				small = true
			}
			return nil
		}}}
		e := auth.AddWAPAlbumWatermarkText(input, output, legacy.TextFromString(host), logo, size, hexColor, steps)
		return small, e
	})
	return data, true, noop, err
}
