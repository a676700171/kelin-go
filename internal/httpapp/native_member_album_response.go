package httpapp

import (
	"bytes"
	"errors"
	"net/http"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

var ErrNativeAlbumDirectResponseRequired = errors.New("native album resize requires the direct response registrar")

type nativeAlbumResponseWriter struct {
	http.ResponseWriter
	written bool
}

func (w *nativeAlbumResponseWriter) WriteHeader(status int) {
	w.written = true
	w.ResponseWriter.WriteHeader(status)
}
func (w *nativeAlbumResponseWriter) Write(data []byte) (int, error) {
	w.written = true
	return w.ResponseWriter.Write(data)
}
func (w *nativeAlbumResponseWriter) Flush() {
	if flush, ok := w.ResponseWriter.(http.Flusher); ok {
		w.written = true
		flush.Flush()
	}
}

// The resize handler owns one complete lifecycle. It never calls a page
// loader again after generating/sending a binary or after a partial failure.
func (s NativeMemberAlbumService) ServeNativeMemberAlbumResize(w http.ResponseWriter, r *http.Request) (written bool, err error) {
	if w == nil || r == nil || r.URL == nil || r.URL.Path != frontend.MemberAlbumResizePath || r.Method != http.MethodGet && r.Method != http.MethodPost {
		return false, auth.ErrNativeMemberAlbum
	}
	result, written, e := s.runResponse(r.Context(), r, frontend.MemberAlbumResize, w)
	if e != nil || written {
		return written, e
	}
	if e := nativeMemberLoginCookies(result.SetCookies); e != nil {
		return false, e
	}
	var body bytes.Buffer
	if result.RedirectURL == "" {
		if e := frontend.RenderMemberAlbum(&body, result.View); e != nil {
			return false, e
		}
	}
	for _, cookie := range result.SetCookies {
		w.Header().Add("Set-Cookie", cookie)
	}
	w.Header().Set("Cache-Control", "no-store")
	if result.RedirectURL != "" {
		http.Redirect(w, r, result.RedirectURL, result.Status)
		return true, nil
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(result.Status)
	_, e = w.Write(body.Bytes())
	return true, e
}
