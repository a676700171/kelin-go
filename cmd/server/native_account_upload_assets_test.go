package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
)

func TestNativeAccountUploadedAssetsReadBackLinkImage(t *testing.T) {
	site := t.TempDir()
	link := filepath.Join(site, "link")
	if err := os.Mkdir(link, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(site)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	files := httpapp.NativeWAPLinkFiles{Root: link, BackupRoot: t.TempDir(), SiteID: 1000}
	date, err := legacy.WAPAlbumUploadDatePath(func() (legacy.CLRDateTimeValue, error) {
		return legacy.CLRBusinessDateTime(time.Date(2026, 11, 26, 12, 34, 56, 0, legacy.Shanghai()), 2)
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := "upload/1000/" + date.String()
	if err := files.EnsureDirectory(context.Background(), legacy.TextFromString(dir)); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	target := dir + "42_1234560.png"
	for name, body := range map[string][]byte{target: data.Bytes(), dir + "42_1234561.png": []byte("not an image")} {
		if _, err := files.SaveAs(context.Background(), legacy.TextFromString(name), body); err != nil {
			t.Fatal(err)
		}
	}
	handler := nativeAccountUploadAssets(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(418) }), root)
	for _, m := range []string{"GET", "HEAD"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(m, "/link/"+target, nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-Content-Type-Options") != "nosniff" ||
			m == "GET" && !bytes.Equal(w.Body.Bytes(), data.Bytes()) || m == "HEAD" && w.Body.Len() != 0 {
			t.Fatal(m, w.Code, w.Header(), w.Body.Len())
		}
	}
	for _, tc := range []struct {
		method, target string
		status         int
	}{
		{"GET", dir + "42_1234561.png", 404}, {"GET", dir + "42_1234562.png", 418},
		{"GET", dir + "42_1234560.svg", 418}, {"GET", dir, 418}, {"POST", target, 418},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tc.method, "/link/"+tc.target, nil))
		if w.Code != tc.status {
			t.Fatalf("%s %s: status %d, want %d", tc.method, tc.target, w.Code, tc.status)
		}
	}
}

func TestNativeAccountUploadedAssetsServeRealBytesAndRanges(t *testing.T) {
	data, resources := nativeAccountStorageFixture(t)
	paths, err := nativeAccountStoragePaths(data, resources)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.AlbumRoot, "upload", "actual.txt"), []byte("0123456789"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := OpenNativeAccountSiteRoot(paths.SiteRoot, resources)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	fallthroughs := 0
	handler := nativeAccountUploadAssets(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallthroughs++
		http.NotFound(w, r)
	}), root)
	for _, test := range []struct {
		method, rangeHeader, body string
		status                    int
	}{
		{http.MethodGet, "", "0123456789", 200}, {http.MethodHead, "", "", 200}, {http.MethodGet, "bytes=2-4", "234", 206},
	} {
		request := httptest.NewRequest(test.method, "/album/upload/actual.txt", nil)
		request.Header.Set("Range", test.rangeHeader)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.status || response.Body.String() != test.body {
			t.Fatalf("actual upload response: %d %q", response.Code, response.Body.String())
		}
	}
	if fallthroughs != 0 {
		t.Fatal("real file delegated to immutable fallback")
	}
}

func TestNativeAccountUploadedAssetsPreserveFallbackAndProtectPrivatePaths(t *testing.T) {
	data, resources := nativeAccountStorageFixture(t)
	paths, err := nativeAccountStoragePaths(data, resources)
	if err != nil {
		t.Fatal(err)
	}
	root, err := OpenNativeAccountSiteRoot(paths.SiteRoot, resources)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	fallthroughs := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fallthroughs++; w.WriteHeader(418) })
	handler := nativeAccountUploadAssets(next, root)
	for _, uri := range []string{"/album/upload/missing.jpg", "/Template/default.css", "/backup/private"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, uri, nil))
		if response.Code != 418 {
			t.Fatal("unowned resource did not reach original handler")
		}
	}
	for _, uri := range []string{"/album/upload/../private", "/album/upload/"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, uri, nil))
		if response.Code != http.StatusNotFound {
			t.Fatal("non-file or escaped path was published")
		}
	}
	if fallthroughs != 3 {
		t.Fatal("unowned fallback count changed")
	}
}
