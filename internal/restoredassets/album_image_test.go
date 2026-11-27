package restoredassets

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoredAssetsAlbumImageDeclarationAndConflicts(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "album/upload/1000/photo.jpeg", "image/jpeg", layoutImageJPEG(t))
	for _, tc := range []struct {
		name                           string
		album, avatar, layout, allowed bool
	}{
		{"undeclared", false, false, false, false},
		{"album", true, false, false, true},
		{"legacy-avatar-unchanged", false, true, false, true},
		{"layout-storage-mismatch", false, false, true, false},
		{"album-avatar", true, true, false, false},
		{"album-layout", true, false, true, false},
		{"avatar-layout", false, true, true, false},
		{"all-flags", true, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := entry
			changed.AlbumImage, changed.UserAvatar, changed.LayoutImage = tc.album, tc.avatar, tc.layout
			manifest := manifestFixture(t, root, []assetRecord{changed})
			raw, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if tc.album && !bytes.Contains(raw, []byte(`"album_image":true`)) {
				// The shared fixture may indent JSON; decode behavior is checked below.
				if !bytes.Contains(raw, []byte(`"album_image": true`)) {
					t.Fatal("album flag was not serialized")
				}
			}
			h, err := NewHandler(manifest, root, http.HandlerFunc(fallbackFixture))
			if tc.allowed {
				if err != nil || h == nil {
					t.Fatal("declared image rejected", err)
				}
			} else if err == nil || h != nil || permittedStorage(changed) {
				t.Fatal("conflicting or unqualified image admitted", err)
			}
		})
	}
}

func TestRestoredAssetsAlbumImageExactDispatchAndFallback(t *testing.T) {
	root := t.TempDir()
	const name = "album/upload/1000/2024/11/14/S1000_1745010.jpeg"
	const cookie = "ASP.NET_SessionId=original; preference=%26+"
	data := layoutImageJPEG(t)
	entry := assetFixture(t, root, name, "image/jpeg", data)
	entry.AlbumImage = true
	style := assetFixture(t, root, "css/main.css", "text/css", []byte("body{}"))
	assetFixture(t, root, "album/upload/1000/unlisted.jpeg", "image/jpeg", data)
	var expected *http.Request
	nextCalls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalls++
		if r != expected || r.Header.Get("Cookie") != cookie {
			t.Fatal("fallback request identity changed")
		}
		fallbackFixture(w, r)
	})
	h, err := NewHandler(manifestFixture(t, root, []assetRecord{entry, style}), root, next)
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, target := range []string{"/" + name, "/ALBUM/UPLOAD/1000/2024/11/14/s1000_1745010.JPEG?sid=a&sid=%26+"} {
			r := httptest.NewRequest(method, target, strings.NewReader("original body"))
			r.Header.Set("Cookie", cookie)
			uri, rawPath := r.URL.RequestURI(), r.URL.RawPath
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("Content-Length") != fmt.Sprint(len(data)) || w.Header().Get("ETag") != `"`+strings.ToLower(entry.SHA256)+`"` || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("Set-Cookie") != "" || nextCalls != 0 {
				t.Fatal("declared album dispatch differs", w.Code, w.Header(), nextCalls)
			}
			if method == http.MethodGet && !bytes.Equal(w.Body.Bytes(), data) || method == http.MethodHead && w.Body.Len() != 0 {
				t.Fatal("album bytes or HEAD changed")
			}
			remaining := new(bytes.Buffer)
			if _, err := remaining.ReadFrom(r.Body); err != nil || remaining.String() != "original body" || r.URL.RequestURI() != uri || r.URL.RawPath != rawPath || r.Header.Get("Cookie") != cookie {
				t.Fatal("asset request mutated", err)
			}
		}
	}
	for _, tc := range []struct{ method, target string }{
		{"GET", "/album/upload/1000/unlisted.jpeg?sid=%26+"},
		{"HEAD", "/album/upload/1000/unlisted.jpeg"},
		{"GET", "/album/"}, {"GET", "/album/upload/1000/"},
		{"GET", "/album/myalbum.aspx?siteid=1000"}, {"GET", "/album/book_view.aspx?id=3"},
		{"GET", "/album/upload/1000/private.svg"}, {"GET", "/UploadFiles/1000/photo.jpeg"},
		{"GET", "/album/upload/1000/../1000/unlisted.jpeg"}, {"GET", "//" + name},
		{"GET", "/album%5cupload/1000/photo.jpeg"}, {"GET", "/" + name + ":stream"},
		{"POST", "/" + name}, {"PUT", "/" + name}, {"DELETE", "/" + name}, {"OPTIONS", "/" + name},
	} {
		expected = httptest.NewRequest(tc.method, tc.target, strings.NewReader("original body"))
		expected.Header.Set("Cookie", cookie)
		uri, rawPath := expected.URL.RequestURI(), expected.URL.RawPath
		before := nextCalls
		w := httptest.NewRecorder()
		h.ServeHTTP(w, expected)
		if nextCalls != before+1 || w.Code != http.StatusTeapot || w.Body.String() != tc.method+" "+uri || w.Header().Get("X-Backend") != "preserved" || w.Header().Get("Set-Cookie") != "original=kept; Path=/" || w.Header().Get("ETag") != "" {
			t.Fatal("unlisted request bypassed fallback", tc, w.Code)
		}
		remaining := new(bytes.Buffer)
		if _, err := remaining.ReadFrom(expected.Body); err != nil || remaining.String() != "original body" || expected.URL.RequestURI() != uri || expected.URL.RawPath != rawPath || expected.Header.Get("Cookie") != cookie {
			t.Fatal("fallback request mutated", err)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/css/main.css", nil))
	if w.Code != 200 || w.Body.String() != "body{}" {
		t.Fatal("ordinary style changed")
	}
}

func TestRestoredAssetsAlbumImageStorageAndRasterBoundary(t *testing.T) {
	for _, name := range []string{
		"album/upload/photo.jpeg", "album/photos/1000/photo.jpeg", "picture/upload/1000/photo.jpeg",
		"UploadFiles/1000/photo.jpeg", "Template/album/upload/1000/photo.jpeg",
		"album/upload/bin/photo.jpeg", "album/upload/1000/.git/photo.jpeg", "album/upload/1000/.tools/photo.jpeg",
		"album/upload/1000/attachments/photo.jpeg", "album/upload/1000/upload/photo.jpeg",
		"album/upload/1000/../photo.jpeg", "album/upload/1000./photo.jpeg", "album/upload/1000 /photo.jpeg",
		"/album/upload/1000/photo.jpeg", "album\\upload\\1000\\photo.jpeg", "album/upload/1000/photo.jpeg:stream",
		"album/upload/1000/photo.svg", "album/upload/1000/photo.js", "album/upload/1000/photo.html",
		"album/upload/1000/photo.zip", "album/upload/1000/photo.bmp", "album/upload/1000/photo.ico",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			entry := assetFixture(t, root, "album/upload/1000/photo.jpeg", "image/jpeg", layoutImageJPEG(t))
			entry.Path, entry.AlbumImage = name, true
			if h, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil || h != nil {
				t.Fatal("album flag widened path/type admission", name)
			}
		})
	}
	for _, payload := range [][]byte{[]byte("not an image"), []byte("<svg></svg>"), []byte("<html></html>"), nil} {
		root := t.TempDir()
		entry := assetFixture(t, root, "album/upload/1000/photo.jpeg", "image/jpeg", payload)
		entry.AlbumImage = true
		if h, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil || h != nil {
			t.Fatal("renamed non-raster admitted")
		}
	}
	root := t.TempDir()
	entry := assetFixture(t, root, "album/upload/1000/photo.png", "image/png", layoutImageJPEG(t))
	entry.AlbumImage = true
	if _, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("actual raster MIME mismatch admitted")
	}
}

func TestRestoredAssetsAlbumImageKeepsIntegrityAndBudget(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "album/upload/1000/photo.jpeg", "image/jpeg", layoutImageJPEG(t))
	entry.AlbumImage = true
	for _, change := range []func(*assetRecord){
		func(e *assetRecord) { e.SHA256 = strings.Repeat("0", 64) },
		func(e *assetRecord) { e.Bytes++ },
		func(e *assetRecord) { e.Bytes = -1 },
		func(e *assetRecord) { e.Bytes = maxAssetBytes + 1 },
	} {
		changed := entry
		change(&changed)
		if _, err := NewHandler(manifestFixture(t, root, []assetRecord{changed}), root, http.HandlerFunc(fallbackFixture)); err == nil {
			t.Fatal("album image bypassed integrity/size checks")
		}
	}
	var entries []assetRecord
	for i := 0; i < 9; i++ {
		large := entry
		large.Path, large.Bytes = fmt.Sprintf("album/upload/1000/large-%d.jpeg", i), maxAssetBytes
		entries = append(entries, large)
	}
	if _, err := NewHandler(manifestFixture(t, root, entries), root, http.HandlerFunc(fallbackFixture)); err == nil || !strings.Contains(err.Error(), "256 MiB") {
		t.Fatal("aggregate preflight budget changed", err)
	}
	if _, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), t.TempDir(), http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("exact resource root bypassed")
	}
	collision := entry
	collision.Path = strings.ToUpper(collision.Path)
	if _, err := NewHandler(manifestFixture(t, root, []assetRecord{entry, collision}), root, http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("case-colliding album paths admitted")
	}
}

func TestRestoredAssetsAlbumImageSnapshotsAuditedBytes(t *testing.T) {
	root := t.TempDir()
	data := layoutImageJPEG(t)
	entry := assetFixture(t, root, "album/upload/1000/photo.jpeg", "image/jpeg", data)
	entry.AlbumImage = true
	h, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(entry.Path)), []byte("changed after validation"), 0600); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/"+entry.Path, nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), data) {
		t.Fatal("snapshot changed after initialization")
	}
	r := httptest.NewRequest(http.MethodGet, "/"+entry.Path, nil)
	r.Header.Set("If-None-Match", w.Header().Get("ETag"))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatal("conditional request changed")
	}
}
