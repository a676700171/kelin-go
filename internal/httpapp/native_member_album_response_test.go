package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeAlbumDownloadFixture() NativeAlbumDownload {
	data := []byte("abcdef")
	return NativeAlbumDownload{Data: data, SHA256: nativeAlbumSHA(data), Name: "5000.PNG", Extension: "PNG", Host: "localhost:8080", Matching: auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}}
}

func TestNativeAlbumLatestRangeHeadersAndClearHeaderBranches(t *testing.T) {
	for _, rangeValue := range []string{"bytes=0-", "bytes=3-", "bytes=3-4", "bytes=99-"} {
		download := nativeAlbumDownloadFixture()
		request := httptest.NewRequest(http.MethodGet, "/temp/picture/5000.PNG", nil)
		request.Header.Set("Range", rangeValue)
		recorder := httptest.NewRecorder()
		recorder.Header().Set("Set-Cookie", "previous=1")
		recorder.Header().Set("X-Previous", "1")
		writer := &nativeAlbumResponseWriter{ResponseWriter: recorder}
		if e := WriteNativeAlbumDownload(context.Background(), writer, request, download); e != nil {
			t.Fatal(e)
		}
		want := ""
		offset := ""
		switch rangeValue {
		case "bytes=0-":
			want = "abcdef"
		case "bytes=3-":
			want = "def"
			offset = "3"
		case "bytes=3-4":
			offset = "34"
		case "bytes=99-":
			offset = "99"
		}
		if !writer.written || recorder.Code != 206 || recorder.Body.String() != want || recorder.Header().Get("Content-Length") != "6" || recorder.Header().Get("Content-Type") != "image/png" || recorder.Header().Get("Set-Cookie") != "" || recorder.Header().Get("X-Previous") != "" {
			t.Fatal(rangeValue, recorder.Header(), recorder.Body.String())
		}
		expected := ""
		if offset != "" {
			expected = "bytes " + offset + "-5/6"
		}
		if recorder.Header().Get("Content-Range") != expected {
			t.Fatal(rangeValue, recorder.Header())
		}
	}
	download := nativeAlbumDownloadFixture()
	download.DownThread = 1
	download.MIME = "application/x-configured-image"
	request := httptest.NewRequest(http.MethodGet, "/temp/picture/5000.PNG", nil)
	request.Header.Set("Range", "bytes=3-")
	recorder := httptest.NewRecorder()
	recorder.Header().Set("Set-Cookie", "previous=1")
	if e := WriteNativeAlbumDownload(context.Background(), recorder, request, download); e != nil {
		t.Fatal(e)
	}
	if recorder.Code != 200 || recorder.Body.String() != "abcdef" || recorder.Header().Get("Content-Type") != download.MIME || recorder.Header().Get("Set-Cookie") != "previous=1" || recorder.Header().Get("Accept-Ranges") != "" {
		t.Fatal(recorder.Header(), recorder.Body.String())
	}
}

type nativeAlbumFailingResponse struct {
	header http.Header
	status int
	writes int
}

func (w *nativeAlbumFailingResponse) Header() http.Header {
	if w.header == nil {
		w.header = http.Header{}
	}
	return w.header
}
func (w *nativeAlbumFailingResponse) WriteHeader(status int) { w.status = status }
func (w *nativeAlbumFailingResponse) Write([]byte) (int, error) {
	w.writes++
	return 0, errors.New("connection failed")
}

func TestNativeAlbumDirectResponseTracksPartialFailureWithoutReplay(t *testing.T) {
	failing := &nativeAlbumFailingResponse{}
	writer := &nativeAlbumResponseWriter{ResponseWriter: failing}
	request := httptest.NewRequest(http.MethodGet, "/temp/picture/5000.PNG", nil)
	if e := WriteNativeAlbumDownload(context.Background(), writer, request, nativeAlbumDownloadFixture()); e == nil || !writer.written || failing.status != 200 || failing.writes != 1 {
		t.Fatal(writer.written, failing, e)
	}
	// A parse failure occurs before status/body; caller can still show its
	// typed safe unavailable result rather than corrupting a sent download.
	recorder := httptest.NewRecorder()
	writer = &nativeAlbumResponseWriter{ResponseWriter: recorder}
	request.Header.Set("Range", "bytes=invalid-")
	if e := WriteNativeAlbumDownload(context.Background(), writer, request, nativeAlbumDownloadFixture()); e == nil || writer.written {
		t.Fatal(writer.written, e)
	}
}
