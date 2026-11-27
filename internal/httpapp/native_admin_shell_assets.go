package httpapp

import (
	"context"
	"net/http"
	"strconv"

	"kelin-go/internal/staticassets"
)

const nativeAdminOriginalShellCSSPath = "/Template/unified/kelin-admin-original-shell.css"

// staticassets embeds the audited files tree; no reference/runtime file is read.
func serveNativeAdminOriginalShellCSS(_ context.Context, r *http.Request) (Response, error) {
	if r == nil || r.URL == nil || r.URL.Path != nativeAdminOriginalShellCSSPath || r.URL.RawPath != "" {
		return Response{Status: http.StatusNotFound}, nil
	}
	if response, ok := nativeAdminMethod(r, http.MethodGet, http.MethodHead); !ok {
		return response, nil
	}
	data, contentType, ok := staticassets.Read(nativeAdminOriginalShellCSSPath)
	if !ok || len(data) == 0 || contentType != "text/css" {
		return Response{}, ErrNativeAdminSiteDependencies
	}
	header := http.Header{
		"Content-Type":           {"text/css; charset=utf-8"},
		"Content-Length":         {strconv.Itoa(len(data))},
		"X-Content-Type-Options": {"nosniff"},
	}
	if r.Method == http.MethodHead {
		data = nil
	}
	return Response{Status: http.StatusOK, Header: header, Body: data}, nil
}
