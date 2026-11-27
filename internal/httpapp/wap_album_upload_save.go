package httpapp

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Directory is a configuration-owned physical write root, not Server.MapPath
// or a request value. This adapter never creates it or any target parent.
type WAPAlbumUploadSaveOptions struct{ Directory string }

type wapAlbumUploadSaveException struct {
	cause   error
	clrType string
}

func (e *wapAlbumUploadSaveException) Error() string   { return e.cause.Error() }
func (e *wapAlbumUploadSaveException) Unwrap() error   { return e.cause }
func (e *wapAlbumUploadSaveException) CLRType() string { return e.clrType }

func albumUploadSavePending(stage string) error {
	return fmt.Errorf("%w: SaveAs %s", auth.ErrWAPAlbumUploadPending, stage)
}

func albumUploadSavePath(options WAPAlbumUploadSaveOptions, target legacy.Text) (string, error) {
	root, name := options.Directory, target.String()
	for _, path := range []string{root, name} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || len(path) >= 260 || strings.HasPrefix(path, `\\`) {
			return "", albumUploadSavePending("canonical local path profile")
		}
		for _, unit := range legacy.TextFromString(path) {
			if unit < 32 || unit > 126 {
				return "", albumUploadSavePending("path outside qualified ASCII profile")
			}
		}
		if strings.ContainsAny(strings.TrimPrefix(path, filepath.VolumeName(path)), `:<>"|?*`) {
			return "", albumUploadSavePending("path alias/invalid-character profile")
		}
		for _, component := range strings.Split(strings.TrimPrefix(path, filepath.VolumeName(path)), string(filepath.Separator)) {
			if component == "" {
				continue
			}
			if strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") {
				return "", albumUploadSavePending("Windows padded path component")
			}
			base, _, _ := strings.Cut(strings.ToUpper(component), ".")
			if slices.Contains([]string{"CON", "PRN", "AUX", "NUL"}, base) || len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9' {
				return "", albumUploadSavePending("Windows device path")
			}
		}
	}
	relative, err := filepath.Rel(root, name)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", albumUploadSavePending("target outside explicit write root")
	}
	if err := albumUploadSavePathProfile(root, name); err != nil {
		return "", err
	}
	return name, nil
}

func copyAndCloseAlbumUploadSave(target io.WriteCloser, source io.Reader, length int64) (err error) {
	defer func() {
		// CLR finally Close replaces an earlier WriteTo/Flush exception.
		if closeErr := target.Close(); closeErr != nil {
			err = closeErr
		}
	}()
	n, err := io.Copy(target, source)
	if err == nil && n != length {
		return io.ErrUnexpectedEOF
	}
	return err
}

func (file *wapAlbumUploadHTTPFile) saveAs(options WAPAlbumUploadSaveOptions, target legacy.Text) error {
	if _, err := albumUploadHTTPFile(file); err != nil {
		return err
	}
	name, err := albumUploadSavePath(options, target)
	if err != nil {
		return err
	}
	reader, err := file.reader()
	if err != nil {
		return err
	}
	// Open/truncate before reading. A later read/write/close failure leaves the
	// actual target and previous accounting effects intact; no compensation.
	output, err := openAlbumUploadSaveTarget(name)
	if err != nil {
		return err
	}
	return copyAndCloseAlbumUploadSave(output, reader, file.length())
}

func (h *WAPHomepageHTTP) bindAlbumUploadSave(p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	if p.SaveAs != nil || h == nil || h.options.AlbumUploadSave == nil {
		return p
	}
	options := *h.options.AlbumUploadSave
	p.SaveAs = func(owner any, target legacy.Text) error {
		if h.uploadClosed {
			return wapHomepageHTTPPending("expired upload saving frame")
		}
		file, err := albumUploadHTTPFile(owner)
		if err != nil {
			return err
		}
		if !slices.Contains(h.uploadFiles, file) {
			return albumUploadSavePending("file belongs to another request frame")
		}
		return file.saveAs(options, target)
	}
	return p
}
