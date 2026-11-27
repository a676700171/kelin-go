package httpapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeAlbumFiles struct {
	// Root is the configured site's physical album directory, not a caller
	// path. BackupRoot and FontPath are separately explicit configuration.
	Root, SiteRoot, BackupRoot, FontPath string
	// Kept for ABI compatibility; original image loading has no pixel budget.
	MaxImagePixels int64
}

func nativeAlbumFileName(value legacy.Text) (string, error) {
	if value == nil || !slices.Equal(legacy.TextFromString(value.String()), value) {
		return "", auth.ErrNativeMemberAlbum
	}
	name := strings.ReplaceAll(value.String(), "\\", "/")
	name = strings.TrimPrefix(name, "/album/")
	if strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\x00:\r\n?#") || path.Clean(name) != name || name == "." || name == ".." || strings.HasPrefix(name, "../") || !strings.HasPrefix(name, "upload/") {
		return "", auth.ErrNativeMemberAlbum
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || strings.TrimRight(part, ". ") != part {
			return "", auth.ErrNativeMemberAlbum
		}
	}
	return name, nil
}

func (f NativeAlbumFiles) open() (*os.Root, error) {
	if !filepath.IsAbs(f.Root) || !filepath.IsAbs(f.BackupRoot) {
		return nil, auth.ErrNativeMemberAlbum
	}
	return os.OpenRoot(f.Root)
}

func nativeAlbumReadFile(root *os.Root, name string) (data []byte, err error) {
	file, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, auth.ErrNativeMemberAlbum
	}
	return io.ReadAll(file)
}

func nativeAlbumSHA(data []byte) string {
	hash := sha256.Sum256(data)
	return strings.ToUpper(hex.EncodeToString(hash[:]))
}

func (f NativeAlbumFiles) backup(data []byte) error {
	root, e := os.OpenRoot(f.BackupRoot)
	if e != nil {
		return e
	}
	defer root.Close()
	name := nativeAlbumSHA(data) + ".original"
	output, e := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(e, os.ErrExist) {
		saved, e := nativeAlbumReadFile(root, name)
		if e != nil {
			return e
		}
		if !bytes.Equal(saved, data) {
			return auth.ErrNativeMemberAlbum
		}
		return nil
	}
	if e != nil {
		return e
	}
	_, writeErr := output.Write(data)
	e = errors.Join(writeErr, output.Close())
	if e != nil {
		return e
	}
	saved, e := nativeAlbumReadFile(root, name)
	if e != nil {
		return e
	}
	if !bytes.Equal(saved, data) {
		return auth.ErrNativeMemberAlbum
	}
	return nil
}

func (f NativeAlbumFiles) EnsureDirectory(ctx context.Context, value legacy.Text) error {
	if ctx == nil {
		return auth.ErrNativeMemberAlbum
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	directory := slices.Clone(value)
	if len(directory) > 0 && directory[len(directory)-1] == '/' {
		directory = directory[:len(directory)-1]
	}
	name, e := nativeAlbumFileName(directory)
	if e != nil {
		return e
	}
	root, e := f.open()
	if e != nil {
		return e
	}
	defer root.Close()
	return root.MkdirAll(filepath.FromSlash(name), 0755)
}

func (f NativeAlbumFiles) SaveAs(ctx context.Context, value legacy.Text, data []byte) (out auth.NativeAlbumReceipt, err error) {
	out.Stage = "album-file-save"
	if ctx == nil {
		return out, auth.ErrNativeMemberAlbum
	}
	if e := ctx.Err(); e != nil {
		return out, e
	}
	name, e := nativeAlbumFileName(value)
	if e != nil {
		return out, e
	}
	out.Path = name
	root, e := f.open()
	if e != nil {
		return out, e
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	old, e := nativeAlbumReadFile(root, name)
	if e == nil {
		out.BeforeSHA256 = nativeAlbumSHA(old)
		if e := f.backup(old); e != nil {
			return out, e
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return out, e
	}
	if e := ctx.Err(); e != nil {
		return out, e
	}
	out.Attempted = true
	output, e := root.OpenFile(filepath.FromSlash(name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if e != nil {
		return out, e
	}
	count, e := output.Write(data)
	closeErr := output.Close()
	if e != nil || closeErr != nil || count != len(data) {
		return out, errors.Join(e, closeErr, io.ErrShortWrite)
	}
	out.Committed = true
	out.Bytes = int64(count)
	saved, e := nativeAlbumReadFile(root, name)
	if e != nil {
		return out, e
	}
	out.AfterSHA256 = nativeAlbumSHA(saved)
	if !bytes.Equal(saved, data) {
		return out, auth.ErrNativeMemberAlbum
	}
	out.ReadBackVerified = true
	return out, nil
}

func (f NativeAlbumFiles) decode(value legacy.Text) (image.Image, error) {
	data, e := f.imageData(value)
	if e != nil {
		return nil, e
	}
	result, _, e := image.Decode(bytes.NewReader(data))
	return result, e
}

func (f NativeAlbumFiles) imageData(value legacy.Text) ([]byte, error) {
	name, e := nativeAlbumFileName(value)
	if e != nil {
		return nil, e
	}
	root, e := f.open()
	if e != nil {
		return nil, e
	}
	defer root.Close()
	data, e := nativeAlbumReadFile(root, name)
	if e != nil {
		return nil, e
	}
	return data, nil
}

func nativeAlbumEncode(value legacy.Text, img image.Image) ([]byte, error) {
	var result bytes.Buffer
	switch strings.ToLower(path.Ext(value.String())) {
	case ".jpg", ".jpeg":
		if e := jpeg.Encode(&result, img, &jpeg.Options{Quality: 90}); e != nil {
			return nil, e
		}
	case ".png":
		if e := png.Encode(&result, img); e != nil {
			return nil, e
		}
	case ".gif":
		if e := gif.Encode(&result, img, &gif.Options{NumColors: 256}); e != nil {
			return nil, e
		}
	case ".bmp":
		if e := bmp.Encode(&result, img); e != nil {
			return nil, e
		}
	default:
		if e := png.Encode(&result, img); e != nil {
			return nil, e
		}
	}
	return result.Bytes(), nil
}

func (f NativeAlbumFiles) Thumbnail(ctx context.Context, source, target legacy.Text, width, height int32, mode string) (out auth.NativeAlbumReceipt, err error) {
	out.Stage = "album-thumbnail"
	if ctx == nil {
		return out, auth.ErrNativeMemberAlbum
	}
	original, e := f.imageData(source)
	if e != nil {
		return out, e
	}
	data, e := nativeAlbumThumbnailData(f, original, target, width, height, mode)
	if e != nil {
		return out, e
	}
	out, e = f.SaveAs(ctx, target, data)
	out.Stage = "album-thumbnail"
	return out, e
}

func (f NativeAlbumFiles) Watermark(ctx context.Context, target legacy.Text, host string, logo legacy.Text, size int64, hexColor legacy.Text) (out auth.NativeAlbumReceipt, err error) {
	out.Stage = "album-watermark"
	if ctx == nil {
		return out, auth.ErrNativeMemberAlbum
	}
	original, e := f.imageData(target)
	if e != nil {
		return out, e
	}
	if data, used, noop, e := nativeAlbumPlatformWatermark(f, original, target, host, logo, size, hexColor); used {
		if e != nil {
			return out, errors.Join(auth.ErrNativeMemberAlbum, e)
		}
		if noop {
			out.Committed, out.ReadBackVerified = true, true
			out.Path = target.String()
			out.BeforeSHA256 = nativeAlbumSHA(original)
			out.AfterSHA256 = out.BeforeSHA256
			out.Bytes = int64(len(original))
			return out, nil
		}
		out, e = f.SaveAs(ctx, target, data)
		out.Stage = "album-watermark"
		return out, e
	}
	img, _, e := image.Decode(bytes.NewReader(original))
	if e != nil {
		return out, e
	}
	result := image.NewNRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	xdraw.Draw(result, result.Bounds(), img, img.Bounds().Min, xdraw.Src)
	configuredLogo := logo.String()
	// Branch on the original configured text before any native path mapping.
	// A leading / without : originally selects text, not AddWaterPic.
	if len(logo) != 0 && strings.Index(configuredLogo, ":") > 0 {
		// Original AddWaterPic opens a configured physical file, not an HTTP
		// fetch. This path is configuration-only and must not come from POST.
		if !filepath.IsAbs(configuredLogo) || !filepath.IsAbs(f.SiteRoot) {
			return out, auth.ErrNativeMemberAlbum
		}
		name, e := filepath.Rel(f.SiteRoot, configuredLogo)
		if e != nil || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			return out, auth.ErrNativeMemberAlbum
		}
		root, e := os.OpenRoot(f.SiteRoot)
		if e != nil {
			return out, e
		}
		data, e := nativeAlbumReadFile(root, filepath.ToSlash(name))
		closeErr := root.Close()
		if e != nil || closeErr != nil {
			return out, errors.Join(e, closeErr)
		}
		config, _, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil {
			return out, e
		}
		if config.Width <= 0 || config.Height <= 0 {
			return out, auth.ErrNativeMemberAlbum
		}
		mark, _, e := image.Decode(bytes.NewReader(data))
		if e != nil {
			return out, e
		}
		if _, indexed := img.(*image.Paletted); indexed {
			return out, errors.Join(auth.ErrNativeMemberAlbum, errors.New("original Graphics.FromImage rejects indexed pixel format"))
		}
		point := image.Pt(result.Bounds().Dx()-mark.Bounds().Dx(), result.Bounds().Dy()-mark.Bounds().Dy())
		xdraw.Draw(result, image.Rectangle{Min: point, Max: result.Bounds().Max}, mark, mark.Bounds().Min, xdraw.Over)
	} else {
		if result.Bounds().Dx() < 100 {
			out.Committed, out.ReadBackVerified = true, true
			out.Path = target.String()
			out.BeforeSHA256 = nativeAlbumSHA(original)
			out.AfterSHA256 = out.BeforeSHA256
			out.Bytes = int64(len(original))
			return out, nil
		}
		if _, indexed := img.(*image.Paletted); indexed {
			return out, errors.Join(auth.ErrNativeMemberAlbum, errors.New("original Graphics.FromImage rejects indexed pixel format"))
		}
		// Original text branch redraws the image over itself before text. This
		// matters for partially transparent pixels; picture watermarks do not.
		xdraw.Draw(result, result.Bounds(), img, img.Bounds().Min, xdraw.Over)
		if size < 10 || size > 100 {
			size = 18
		}
		colorText := hexColor.String()
		if len(colorText) != 6 {
			colorText = "FAE264"
		}
		rgb, e := strconv.ParseUint(colorText, 16, 24)
		if e != nil {
			return out, e
		}
		if !filepath.IsAbs(f.FontPath) {
			return out, auth.ErrNativeMemberAlbum
		}
		data, e := os.ReadFile(f.FontPath)
		if e != nil {
			return out, e
		}
		collection, e := opentype.ParseCollection(data)
		if e != nil {
			return out, e
		}
		typeface, e := collection.Font(0)
		if e != nil {
			return out, e
		}
		face, e := opentype.NewFace(typeface, &opentype.FaceOptions{Size: float64(size), DPI: 96, Hinting: font.HintingFull})
		if e != nil {
			return out, e
		}
		defer face.Close()
		drawer := font.Drawer{Dst: result, Src: image.NewUniform(color.NRGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 255}), Face: face, Dot: fixed.Point26_6{X: fixed.I(2), Y: fixed.I(2) + face.Metrics().Ascent}}
		drawer.DrawString(host)
	}
	data, e := nativeAlbumEncode(target, result)
	if e != nil {
		return out, e
	}
	out, e = f.SaveAs(ctx, target, data)
	out.Stage = "album-watermark"
	return out, e
}

type NativeAlbumDeleteFileDenied struct{ Extension string }

func (e *NativeAlbumDeleteFileDenied) Error() string {
	return "\u6b64\u6269\u5c55\u540d" + e.Extension + "\u6587\u4ef6\u4e0d\u5141\u8bb8\u5220\u9664\uff01"
}

func (f NativeAlbumFiles) DeletePhotoFiles(ctx context.Context, book *auth.WAPAlbumBook, siteID int64, managerLevel string, denied legacy.Text, matching auth.WAPCultureSteps) (out auth.NativeAlbumReceipt, err error) {
	out.Stage = "album-files-delete"
	if ctx == nil || book == nil || siteID <= 0 || matching.IndexOf == nil || matching.StartsWith == nil {
		return out, auth.ErrNativeMemberAlbum
	}
	paths := []legacy.Text{}
	for _, name := range strings.Split(book.File.String()+"|"+book.Image.String(), "|") {
		paths = append(paths, legacy.TextFromString(name))
	}
	root, e := f.open()
	if e != nil {
		return out, e
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, value := range paths {
		lower, e := legacy.CLRLowerZhCN(value)
		if e != nil {
			return out, e
		}
		http, e := matching.IndexOf(lower, legacy.TextFromString("http"))
		if e != nil {
			return out, e
		}
		absolute, e := matching.StartsWith(value, legacy.TextFromString("/"))
		if e != nil {
			return out, e
		}
		dot, e := matching.IndexOf(value, legacy.TextFromString("."))
		if e != nil {
			return out, e
		}
		if http >= 0 || absolute || dot <= 0 {
			continue
		}
		name, e := nativeAlbumFileName(value)
		if e != nil {
			return out, e
		}
		data, e := nativeAlbumReadFile(root, name)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return out, e
		}
		extension := strings.Split(value.String(), ".")
		ext, e := legacy.CLRLowerZhCN(legacy.TextFromString(extension[len(extension)-1]))
		if e != nil {
			return out, e
		}
		block, e := legacy.CLRLowerZhCN(denied)
		if e != nil {
			return out, e
		}
		blocked, e := matching.IndexOf(block, ext)
		if e != nil {
			return out, e
		}
		if blocked >= 0 {
			if managerLevel != "00" {
				return out, &NativeAlbumDeleteFileDenied{Extension: ext.String()}
			}
			break
		}
		if managerLevel != "00" {
			site, e := matching.IndexOf(value, legacy.TextFromString("/"+strconv.FormatInt(siteID, 10)+"/"))
			if e != nil {
				return out, e
			}
			if site < 0 {
				break
			}
		}
		if e := f.backup(data); e != nil {
			return out, e
		}
		if e := ctx.Err(); e != nil {
			return out, e
		}
		out.Attempted = true
		if e := root.Remove(filepath.FromSlash(name)); e != nil {
			return out, e
		}
		out.Committed = true
		out.Rows++
		if _, e := nativeAlbumReadFile(root, name); !errors.Is(e, os.ErrNotExist) {
			return out, errors.Join(auth.ErrNativeMemberAlbum, e)
		}
	}
	// An all-missing File.Exists/Delete path is a verified original no-op.
	out.Committed, out.ReadBackVerified = true, true
	return out, nil
}
