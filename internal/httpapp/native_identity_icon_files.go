package httpapp

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const NativeIdentityIconAssetPath = "/UploadFiles/*identityIconPath"

// Reuse the existing scoped, streaming, backup/readback-qualified file writer.
// Its Root is configured for identity icons, not the active album tree.
type NativeIdentityIconFiles struct{ Files NativeAlbumFiles }

func nativeIdentityIconStoragePath(value legacy.Text) (legacy.Text, error) {
	if value == nil || !strings.HasPrefix(value.String(), "/UploadFiles/") {
		return nil, auth.ErrNativeIdentityIconUpload
	}
	name := strings.TrimPrefix(value.String(), "/UploadFiles/")
	first, _, ok := strings.Cut(name, "/")
	site, err := strconv.ParseInt(first, 10, 64)
	if !ok || err != nil || site <= 0 || strconv.FormatInt(site, 10) != first {
		return nil, auth.ErrNativeIdentityIconUpload
	}
	return legacy.TextFromString("upload/" + name), nil
}

func (s NativeIdentityIconFiles) EnsureDirectory(ctx context.Context, value legacy.Text) error {
	name, err := nativeIdentityIconStoragePath(value)
	if err != nil {
		return err
	}
	name = legacy.TextFromString(strings.TrimSuffix(name.String(), "/"))
	return s.Files.EnsureDirectory(ctx, name)
}

func (s NativeIdentityIconFiles) SaveStream(ctx context.Context, value legacy.Text, reader io.Reader, size int64) (auth.NativeAlbumReceipt, error) {
	name, err := nativeIdentityIconStoragePath(value)
	if err != nil {
		return auth.NativeAlbumReceipt{}, err
	}
	return s.Files.SaveStream(ctx, name, reader, size)
}

func (s NativeIdentityIconFiles) ServeIcon(c *gin.Context) {
	name, err := nativeIdentityIconStoragePath(legacy.TextFromString("/UploadFiles" + c.Param("identityIconPath")))
	if err == nil {
		_, err = nativeAlbumFileName(name)
	}
	if err != nil || !filepath.IsAbs(s.Files.Root) {
		c.Status(http.StatusNotFound)
		return
	}
	root, err := os.OpenRoot(s.Files.Root)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer root.Close()
	file, err := root.Open(filepath.FromSlash(name.String()))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.Status(http.StatusNotFound)
		return
	}
	kind := mime.TypeByExtension(strings.ToLower(path.Ext(name.String())))
	if kind != "image/png" && kind != "image/jpeg" && kind != "image/gif" {
		kind = "application/octet-stream"
	}
	c.Header("Content-Type", kind)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-cache")
	http.ServeContent(c.Writer, c.Request, info.Name(), info.ModTime(), file)
}

func validateNativeIdentityIconFiles(s NativeIdentityIconFiles) error {
	if !filepath.IsAbs(s.Files.Root) || !filepath.IsAbs(s.Files.BackupRoot) ||
		filepath.Clean(s.Files.Root) == filepath.Clean(s.Files.BackupRoot) {
		return errors.New("native identity icon roots must be distinct configured absolute directories")
	}
	return nil
}
