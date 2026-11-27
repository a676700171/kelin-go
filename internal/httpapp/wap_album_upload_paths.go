package httpapp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// ApplicationRoot is a configuration-owned physical root for a root-mounted
// app. The qualified execution directory is the original /album/ route.
type WAPAlbumUploadPathOptions struct{ ApplicationRoot string }

type wapAlbumUploadPathException struct {
	cause   error
	clrType string
}

func (e *wapAlbumUploadPathException) Error() string   { return e.cause.Error() }
func (e *wapAlbumUploadPathException) Unwrap() error   { return e.cause }
func (e *wapAlbumUploadPathException) CLRType() string { return e.clrType }

func albumUploadPathPending(stage string) error {
	return fmt.Errorf("%w: filesystem %s", auth.ErrWAPAlbumUploadPending, stage)
}

func albumUploadPathRoot(options WAPAlbumUploadPathOptions) (string, error) {
	root := options.ApplicationRoot
	if runtime.GOOS != "windows" || !filepath.IsAbs(root) || filepath.Clean(root) != root || len(root) >= 260 || strings.HasPrefix(root, `\\`) || root == filepath.VolumeName(root)+string(filepath.Separator) {
		return "", albumUploadPathPending("canonical local Windows application root")
	}
	for _, unit := range legacy.TextFromString(root) {
		if unit < 32 || unit > 126 {
			return "", albumUploadPathPending("application root outside qualified ASCII profile")
		}
	}
	if strings.ContainsAny(strings.TrimPrefix(root, filepath.VolumeName(root)), `:<>"|?*`) {
		return "", albumUploadPathPending("invalid application root characters")
	}
	for _, component := range strings.Split(root, string(filepath.Separator)) {
		if strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") {
			return "", albumUploadPathPending("padded application root component")
		}
	}
	return root, nil
}

func albumUploadMapPath(options WAPAlbumUploadPathOptions, value legacy.Text) (legacy.Text, error) {
	root, err := albumUploadPathRoot(options)
	if err != nil {
		return nil, err
	}
	for _, unit := range value {
		if unit < 32 || unit > 126 || strings.ContainsRune(`<>"|?*`, rune(unit)) {
			return nil, albumUploadPathPending("virtual path outside qualified character profile")
		}
	}
	path := strings.ReplaceAll(value.String(), `\`, "/")
	if path == "" {
		return legacy.TextFromString(filepath.Join(root, "album")), nil
	}
	httpError := func() error {
		return &wapAlbumUploadPathException{cause: errors.New("original Server.MapPath rejected virtual path"), clrType: "System.Web.HttpException"}
	}
	if strings.Contains(path, ":") {
		return nil, httpError()
	}
	if strings.HasPrefix(path, "//") || strings.Contains(path, "~") && !strings.HasPrefix(path, "~/") {
		return nil, albumUploadPathPending("unqualified virtual alias")
	}
	parts := []string{"album"}
	if strings.HasPrefix(path, "~/") {
		path, parts = path[2:], nil
	} else if strings.HasPrefix(path, "/") {
		path, parts = path[1:], nil
	}
	trailing := strings.HasSuffix(path, "/") || path == ""
	for _, part := range strings.Split(path, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return nil, httpError()
			}
			parts = parts[:len(parts)-1]
		default:
			if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
				return nil, albumUploadPathPending("unqualified padded virtual component")
			}
			parts = append(parts, part)
		}
	}
	name := filepath.Join(append([]string{root}, parts...)...)
	if trailing {
		name += string(filepath.Separator)
	}
	return legacy.TextFromString(name), nil
}

func albumUploadDirectoryPath(options WAPAlbumUploadPathOptions, value legacy.Text) (string, error) {
	root, err := albumUploadPathRoot(options)
	if err != nil {
		return "", err
	}
	name := strings.TrimSuffix(value.String(), string(filepath.Separator))
	for _, unit := range value {
		if unit < 32 || unit > 126 {
			return "", albumUploadPathPending("directory outside qualified ASCII profile")
		}
	}
	if !filepath.IsAbs(name) || filepath.Clean(name) != name || len(name) >= 260 {
		return "", albumUploadPathPending("canonical directory argument")
	}
	if strings.ContainsAny(strings.TrimPrefix(name, filepath.VolumeName(name)), `:<>"|?*`) {
		return "", albumUploadPathPending("invalid directory characters")
	}
	for _, component := range strings.Split(name, string(filepath.Separator)) {
		base, _, _ := strings.Cut(strings.ToUpper(component), ".")
		if strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") || base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9' {
			return "", albumUploadPathPending("unqualified directory alias")
		}
	}
	relative, err := filepath.Rel(root, name)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", albumUploadPathPending("directory outside configured application root")
	}
	// Reuse only the existing-ancestor/reparse scope check, not SaveAs's
	// no-parent-creation behavior. Directory.CreateDirectory creates parents.
	if err := albumUploadSavePathProfile(root, name); err != nil {
		return "", err
	}
	return name, nil
}

func (h *WAPHomepageHTTP) bindAlbumUploadPaths(p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	if h == nil || h.options.AlbumUploadPaths == nil {
		return p
	}
	options := *h.options.AlbumUploadPaths
	if p.MapPath == nil {
		p.MapPath = func(value legacy.Text) (legacy.Text, error) {
			if h.uploadClosed {
				return nil, albumUploadPathPending("expired mapping frame")
			}
			return albumUploadMapPath(options, value)
		}
	}
	if p.DirectoryExists == nil {
		p.DirectoryExists = func(value legacy.Text) (bool, error) {
			if h.uploadClosed {
				return false, albumUploadPathPending("expired directory frame")
			}
			name, err := albumUploadDirectoryPath(options, value)
			if err != nil {
				return false, err
			}
			info, err := os.Stat(name)
			// The original Directory.Exists returns false for ordinary I/O failures.
			return err == nil && info.IsDir(), nil
		}
	}
	if p.CreateDirectory == nil {
		p.CreateDirectory = func(value legacy.Text) error {
			if h.uploadClosed {
				return albumUploadPathPending("expired directory frame")
			}
			name, err := albumUploadDirectoryPath(options, value)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(name, 0700); err != nil {
				var pathError *os.PathError
				if errors.As(err, &pathError) && pathError.Path == name && (errors.Is(err, syscall.ENOTDIR) || errors.Is(err, os.ErrExist)) {
					return &wapAlbumUploadPathException{cause: err, clrType: "System.IO.IOException"}
				}
				return err // Other native exception type/text domains are not claimed.
			}
			return nil
		}
	}
	return p
}
