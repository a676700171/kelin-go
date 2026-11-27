package httpapp

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"kelin-go/internal/legacy"
)

// The immutable restored-assets manifest is not a live upload directory.
// Only this explicitly configured album tree overlays the existing handler.
func NewWAPAlbumUploadResourceHandler(next http.Handler, options WAPAlbumUploadPathOptions) (http.Handler, error) {
	root, err := albumUploadPathRoot(options)
	if err != nil {
		return nil, err
	}
	if next == nil {
		return nil, albumUploadPathPending("live resource fallback handler")
	}
	directory := filepath.Join(root, "album", "upload")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const prefix = "/album/upload/"
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || len(r.URL.Path) <= len(prefix) || !strings.EqualFold(r.URL.Path[:len(prefix)], prefix) {
			next.ServeHTTP(w, r)
			return
		}
		relative := r.URL.Path[len(prefix):]
		if strings.ContainsAny(relative, "\\:\x00") || path.Clean(relative) != relative || relative == "." || relative == ".." || strings.HasPrefix(relative, "../") {
			next.ServeHTTP(w, r)
			return
		}
		name, err := albumUploadSavePath(WAPAlbumUploadSaveOptions{Directory: directory}, legacy.TextFromString(filepath.Join(directory, filepath.FromSlash(relative))))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		file, err := os.Open(name)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			next.ServeHTTP(w, r)
			return
		}
		http.ServeContent(w, r, info.Name(), info.ModTime(), file)
	}), nil
}
