package restoredassets

import (
	"bytes"
	"net/http"
	"path"
	"reflect"
	"strings"
	"time"
)

// This is the existing validated in-memory asset snapshot and GET handler,
// with an inspectable binding. Lookup never reads disk or trusts a caller's
// manifest record and cannot declare an uninstalled future public route.
type publicAssetHandler struct {
	assets map[string]publicAsset
	next   http.Handler
}

func (h *publicAssetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		requestPath := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(r.URL.Path, "/") && cleanPublicPath(requestPath) {
			if asset, ok := h.assets["/"+strings.ToLower(requestPath)]; ok {
				w.Header().Set("Content-Type", asset.contentType)
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("ETag", asset.etag)
				http.ServeContent(w, r, path.Base(requestPath), time.Time{}, bytes.NewReader(asset.data))
				return
			}
		}
	}
	h.next.ServeHTTP(w, r)
}

// PublicGETResource resolves against the exact concrete handler returned by
// NewHandler. Its canonical URL is the exact lookup key used by ServeHTTP.
// An arbitrary wrapper or a manifest-only resource list cannot pass.
func PublicGETResource(installed, next http.Handler, requested string) (string, bool) {
	handler, ok := installed.(*publicAssetHandler)
	if !ok || handler == nil || next == nil || !reflect.TypeOf(next).Comparable() || handler.next != next || !strings.HasPrefix(requested, "/") || !cleanPublicPath(strings.TrimPrefix(requested, "/")) {
		return "", false
	}
	key := "/" + strings.ToLower(strings.TrimPrefix(requested, "/"))
	asset, found := handler.assets[key]
	if !found || asset.contentType != "image/gif" && asset.contentType != "image/png" && asset.contentType != "image/jpeg" && asset.contentType != "image/webp" || len(asset.data) == 0 || asset.etag == "" {
		return "", false
	}
	return key, true
}
