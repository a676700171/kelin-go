package restoredassets

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRestoredAssetsUserAvatarRequiresItsOwnDeclaration(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "album/upload/1000/avatar.jpeg", "image/jpeg", layoutImageJPEG(t))
	for _, tc := range []struct {
		name           string
		avatar, layout bool
		allowed        bool
	}{
		{"undeclared", false, false, false},
		{"avatar-only", true, false, true},
		{"old-layout-flag", false, true, false},
		{"conflicting-flags", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := entry
			changed.UserAvatar, changed.LayoutImage = tc.avatar, tc.layout
			handler, err := NewHandler(manifestFixture(t, root, []assetRecord{changed}), root, http.HandlerFunc(fallbackFixture))
			if tc.allowed {
				if err != nil || handler == nil {
					t.Fatal("explicit avatar declaration rejected", err)
				}
			} else if err == nil || handler != nil || permittedStorage(changed) {
				t.Fatal("other flags admitted album storage", tc.name, err)
			}
		})
	}
}

func TestRestoredAssetsUserAvatarExactRequestsAndBackend(t *testing.T) {
	root := t.TempDir()
	const name = "album/upload/1000/2026/02/12/S1000_0850080.jpeg"
	const cookie = "ASP.NET_SessionId=original; preference=%26+"
	data := layoutImageJPEG(t)
	entry := assetFixture(t, root, name, "image/jpeg", data)
	entry.UserAvatar = true
	style := assetFixture(t, root, "css/main.css", "text/css", []byte("body{}"))
	assetFixture(t, root, "album/upload/1000/2026/02/12/other.jpeg", "image/jpeg", data)
	var expected *http.Request
	nextCalls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalls++
		if r != expected || r.Header.Get("Cookie") != cookie {
			t.Fatal("avatar middleware changed fallback request or cookie")
		}
		fallbackFixture(w, r)
	})
	handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry, style}), root, next)
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, target := range []string{
			"/" + name,
			"/ALBUM/UPLOAD/1000/2026/02/12/s1000_0850080.JPEG?sid=original&sid=%26&raw=+&flag",
			"/album/upload/1000/2026/02/12/%531000_0850080.jpeg?v=%2F&v=two",
		} {
			t.Run(method+target, func(t *testing.T) {
				request := httptest.NewRequest(method, target, strings.NewReader("original body"))
				request.Header.Set("Cookie", cookie)
				uri, rawQuery, rawPath := request.URL.RequestURI(), request.URL.RawQuery, request.URL.RawPath
				before := nextCalls
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, request)
				if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("Content-Length") != fmt.Sprint(len(data)) || w.Header().Get("ETag") != `"`+strings.ToLower(entry.SHA256)+`"` || w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Set-Cookie") != "" || nextCalls != before {
					t.Fatal("avatar bytes/headers or exact dispatch changed", w.Code, w.Header(), nextCalls)
				}
				if method == http.MethodHead {
					if w.Body.Len() != 0 {
						t.Fatal("avatar HEAD emitted a body")
					}
				} else if !bytes.Equal(w.Body.Bytes(), data) {
					t.Fatal("avatar GET did not return pinned bytes")
				}
				remaining := new(bytes.Buffer)
				if _, err := remaining.ReadFrom(request.Body); err != nil || remaining.String() != "original body" || request.URL.RequestURI() != uri || request.URL.RawQuery != rawQuery || request.URL.RawPath != rawPath || request.Header.Get("Cookie") != cookie {
					t.Fatal("asset dispatch mutated URI/query/cookie/body", err)
				}
			})
		}
	}
	for _, tc := range []struct{ method, target string }{
		{"GET", "/album/upload/1000/2026/02/12/other.jpeg?sid=old&x=%26+"},
		{"HEAD", "/album/upload/1000/2026/02/12/other.jpeg"},
		{"GET", "/album/"}, {"GET", "/album/upload/1000/"},
		{"GET", "/album/book_view.aspx?siteid=1000&id=7"},
		{"GET", "/album/upload/1000/private.svg"}, {"GET", "/album/upload/1000/private.js"},
		{"GET", "/album/upload/1000/private.html"}, {"GET", "/album/upload/1000/private.zip"},
		{"GET", "/S1000_0850080.jpeg"}, {"GET", "//" + name},
		{"GET", "/album/upload/1000/../1000/2026/02/12/S1000_0850080.jpeg"},
		{"GET", "/album%5cupload/1000/2026/02/12/S1000_0850080.jpeg"},
		{"GET", "/" + name + ":stream"},
		{"POST", "/" + name}, {"PUT", "/" + name}, {"DELETE", "/" + name},
		{"PATCH", "/" + name}, {"OPTIONS", "/" + name},
	} {
		t.Run(tc.method+tc.target, func(t *testing.T) {
			expected = httptest.NewRequest(tc.method, tc.target, strings.NewReader("original body"))
			expected.Header.Set("Cookie", cookie)
			uri, rawQuery, rawPath := expected.URL.RequestURI(), expected.URL.RawQuery, expected.URL.RawPath
			before := nextCalls
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, expected)
			if nextCalls != before+1 || w.Code != http.StatusTeapot || w.Body.String() != tc.method+" "+uri || w.Header().Get("X-Backend") != "preserved" || w.Header().Get("Set-Cookie") != "original=kept; Path=/" || w.Header().Get("ETag") != "" {
				t.Fatal("unlisted album request did not retain its backend", w.Code, w.Header(), w.Body.String())
			}
			remaining := new(bytes.Buffer)
			if _, err := remaining.ReadFrom(expected.Body); err != nil || remaining.String() != "original body" || expected.URL.RequestURI() != uri || expected.URL.RawQuery != rawQuery || expected.URL.RawPath != rawPath || expected.Header.Get("Cookie") != cookie {
				t.Fatal("fallback URI/query/cookie/body changed", err)
			}
		})
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/css/main.css", nil))
	if w.Code != http.StatusOK || w.Body.String() != "body{}" {
		t.Fatal("avatar flag changed ordinary style dispatch", w.Code)
	}
}

func TestRestoredAssetsUserAvatarMatchingRasterTypes(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var pngData, gifData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&gifData, img, nil); err != nil {
		t.Fatal(err)
	}
	webpData, err := base64.StdEncoding.DecodeString("UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ext, media string
		data       []byte
	}{
		{"jpg", "image/jpeg", layoutImageJPEG(t)},
		{"JPEG", "IMAGE/JPEG", layoutImageJPEG(t)},
		{"png", "image/png", pngData.Bytes()},
		{"gif", "image/gif", gifData.Bytes()},
		{"webp", "image/webp", webpData},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			root := t.TempDir()
			entry := assetFixture(t, root, "album/upload/1000/avatar."+tc.ext, tc.media, tc.data)
			entry.UserAvatar = true
			if handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err != nil || handler == nil {
				t.Fatal("matching avatar raster rejected", err)
			}
		})
	}
}

func TestRestoredAssetsUserAvatarRejectsOtherPathsTypesAndPayloads(t *testing.T) {
	for _, tc := range []struct{ name, path, media string }{
		{"no-subdirectory", "album/upload/avatar.jpeg", "image/jpeg"},
		{"not-album", "picture/upload/1000/avatar.jpeg", "image/jpeg"},
		{"not-upload", "album/photos/1000/avatar.jpeg", "image/jpeg"},
		{"nested-album", "Template/album/upload/1000/avatar.jpeg", "image/jpeg"},
		{"layout-storage", "UploadFiles/1000/avatar.jpeg", "image/jpeg"},
		{"nested-uploadfiles", "album/upload/1000/UploadFiles/avatar.jpeg", "image/jpeg"},
		{"nested-upload", "album/upload/1000/upload/avatar.jpeg", "image/jpeg"},
		{"nested-uploads", "album/upload/1000/uploads/avatar.jpeg", "image/jpeg"},
		{"attachment", "album/upload/1000/attachment/avatar.jpeg", "image/jpeg"},
		{"attachments", "album/upload/1000/attachments/avatar.jpeg", "image/jpeg"},
		{"private-bbs-root", "album/upload/bbs/avatar.jpeg", "image/jpeg"},
		{"private-bin-root", "album/upload/bin/avatar.jpeg", "image/jpeg"},
		{"git", "album/upload/1000/.git/avatar.jpeg", "image/jpeg"},
		{"tools", "album/upload/1000/.tools/avatar.jpeg", "image/jpeg"},
		{"svg", "album/upload/1000/avatar.svg", "image/svg+xml"},
		{"script", "album/upload/1000/avatar.js", "text/javascript"},
		{"html", "album/upload/1000/avatar.html", "text/html"},
		{"zip", "album/upload/1000/avatar.zip", "application/zip"},
		{"bmp", "album/upload/1000/avatar.bmp", "image/bmp"},
		{"ico", "album/upload/1000/avatar.ico", "image/x-icon"},
		{"wrong-mime", "album/upload/1000/avatar.jpeg", "text/html"},
		{"wrong-raster-mime", "album/upload/1000/avatar.jpeg", "image/png"},
		{"header-injection", "album/upload/1000/avatar.jpeg", "image/jpeg\r\nX-Proof: yes"},
		{"traversal", "album/upload/1000/../1000/avatar.jpeg", "image/jpeg"},
		{"absolute", "/album/upload/1000/avatar.jpeg", "image/jpeg"},
		{"backslash", "album\\upload/1000/avatar.jpeg", "image/jpeg"},
		{"windows-alias", "album/upload/1000./avatar.jpeg", "image/jpeg"},
		{"stream", "album/upload/1000/avatar.jpeg:stream", "image/jpeg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			entry := assetFixture(t, root, "album/upload/1000/avatar.jpeg", "image/jpeg", layoutImageJPEG(t))
			entry.Path, entry.ContentType, entry.UserAvatar = tc.path, tc.media, true
			if cleanPublicPath(entry.Path) && permittedStorage(entry) && permittedType(entry.Path, entry.ContentType) {
				t.Fatal("unsafe declaration passed preflight before file I/O", tc.name)
			}
			if handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil || handler != nil {
				t.Fatal("avatar flag admitted unsafe declaration", tc.name)
			}
		})
	}
	for _, payload := range []string{"", "not an image", "<svg></svg>", "<html><script>1</script></html>", "var fakeImage = true;"} {
		t.Run("payload/"+payload, func(t *testing.T) {
			root := t.TempDir()
			entry := assetFixture(t, root, "album/upload/1000/avatar.jpeg", "image/jpeg", []byte(payload))
			entry.UserAvatar = true
			if handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil || handler != nil {
				t.Fatal("renamed non-image admitted as avatar")
			}
		})
	}
	root := t.TempDir()
	entry := assetFixture(t, root, "album/upload/1000/avatar.png", "image/png", layoutImageJPEG(t))
	entry.UserAvatar = true
	if handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil || handler != nil {
		t.Fatal("avatar content signature did not match its extension and MIME")
	}
}

func TestRestoredAssetsUserAvatarKeepsLengthDigestAndBudget(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "album/upload/1000/avatar.jpeg", "image/jpeg", layoutImageJPEG(t))
	entry.UserAvatar = true
	for _, tc := range []struct {
		name   string
		change func(*assetRecord)
	}{
		{"digest", func(e *assetRecord) { e.SHA256 = strings.Repeat("0", 64) }},
		{"malformed-digest", func(e *assetRecord) { e.SHA256 = "not hex" }},
		{"length", func(e *assetRecord) { e.Bytes++ }},
		{"negative", func(e *assetRecord) { e.Bytes = -1 }},
		{"oversize", func(e *assetRecord) { e.Bytes = maxAssetBytes + 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := entry
			tc.change(&changed)
			if handler, err := NewHandler(manifestFixture(t, root, []assetRecord{changed}), root, http.HandlerFunc(fallbackFixture)); err == nil || handler != nil {
				t.Fatal("avatar flag bypassed length/digest/budget checks", tc.name)
			}
		})
	}
	var entries []assetRecord
	for i := 0; i < 9; i++ {
		changed := entry
		changed.Path, changed.Bytes = fmt.Sprintf("album/upload/1000/large-%d.jpeg", i), maxAssetBytes
		entries = append(entries, changed)
	}
	if handler, err := NewHandler(manifestFixture(t, root, entries), root, http.HandlerFunc(fallbackFixture)); err == nil || handler != nil || !strings.Contains(err.Error(), "256 MiB") {
		t.Fatal("avatar aggregate budget was not checked before payload I/O", err)
	}
}

func TestRestoredAssetsUserAvatarRejectsReparsePaths(t *testing.T) {
	for _, mode := range []string{"directory", "file"} {
		t.Run(mode, func(t *testing.T) {
			root, target := t.TempDir(), t.TempDir()
			entry := assetFixture(t, target, "upload/1000/avatar.jpeg", "image/jpeg", layoutImageJPEG(t))
			entry.UserAvatar, entry.Path = true, "album/upload/1000/avatar.jpeg"
			if mode == "directory" {
				reparseFixture(t, target, filepath.Join(root, "album"))
			} else {
				assetFixture(t, root, "album/upload/1000/ordinary.jpeg", "image/jpeg", layoutImageJPEG(t))
				linkTarget := filepath.Join(target, "upload", "1000", "avatar.jpeg")
				if runtime.GOOS == "windows" {
					linkTarget = filepath.Join(target, "upload", "1000")
				}
				reparseFixture(t, linkTarget, filepath.Join(root, "album", "upload", "1000", "avatar.jpeg"))
			}
			if handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil || handler != nil {
				t.Fatal("avatar flag bypassed the non-reparse requirement", mode)
			}
		})
	}
}
