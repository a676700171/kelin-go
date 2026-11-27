package main

import (
	"errors"
	"net/http"
	"os"
	"path"
	"strings"

	"kelin-go/internal/httpapp"
)

// New uploads live in the persistent site root; unchanged public assets keep
// using their immutable manifest-backed handler. No directory is published.
func nativeAccountUploadAssets(next http.Handler, site *os.Root) http.Handler {
	if site == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpapp.ServeNativeWAPLinkUploadImage(w, r, site) {
			return
		}
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !strings.HasPrefix(r.URL.Path, "/album/upload/") {
			next.ServeHTTP(w, r)
			return
		}
		if path.Clean(r.URL.Path) != r.URL.Path || strings.ContainsAny(r.URL.Path, "\\\x00") {
			http.NotFound(w, r)
			return
		}
		file, err := site.Open(strings.TrimPrefix(r.URL.Path, "/"))
		if errors.Is(err, os.ErrNotExist) {
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, info.Name(), info.ModTime(), file)
	})
}
