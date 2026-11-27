package restoredassets

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func layoutImageJPEG(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestRestoredAssetsLayoutImageRequiresExplicitDeclaration(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "UploadFiles/1000/logo.jpeg", "image/jpeg", layoutImageJPEG(t))
	for _, declared := range []bool{false, true} {
		entry.LayoutImage = declared
		handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture))
		if declared {
			if err != nil || handler == nil {
				t.Fatal("explicit raster layout image rejected", err)
			}
		} else if err == nil || handler != nil {
			t.Fatal("UploadFiles image admitted without explicit layout declaration")
		}
	}
}

func TestRestoredAssetsLayoutImageServesExactLogoAndPreservesFallback(t *testing.T) {
	root := t.TempDir()
	const name = "UploadFiles/1000/2025/09/24/1000_2324490.jpeg"
	data := layoutImageJPEG(t)
	entry := assetFixture(t, root, name, "image/jpeg", data)
	entry.LayoutImage = true
	style := assetFixture(t, root, "css/main.css", "text/css", []byte("body{}"))
	assetFixture(t, root, "UploadFiles/1000/other.jpeg", "image/jpeg", data)
	handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry, style}), root, http.HandlerFunc(fallbackFixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/" + name, "/uploadfiles/1000/2025/09/24/1000_2324490.JPEG?sid=original&v=2", "/UploadFiles/1000/2025/09/24/%31%3000_2324490.jpeg"} {
		t.Run(target, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
			if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), data) || w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("Content-Length") != fmt.Sprint(len(data)) || w.Header().Get("ETag") != `"`+strings.ToLower(entry.SHA256)+`"` || w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Set-Cookie") != "" {
				t.Fatal("declared logo bytes/headers changed", w.Code, w.Header())
			}
		})
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodHead, "/"+name, nil))
	if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get("Content-Length") != fmt.Sprint(len(data)) {
		t.Fatal("declared logo HEAD changed", w.Code, w.Header())
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/css/main.css", nil))
	if w.Code != http.StatusOK || w.Body.String() != "body{}" {
		t.Fatal("ordinary style asset behavior changed", w.Code)
	}
	for _, tc := range []struct{ method, target string }{
		{"GET", "/1000_2324490.jpeg"}, {"GET", "/UploadFiles/1000/other.jpeg"},
		{"GET", "/UploadFiles/1000/private.zip"}, {"GET", "/UploadFiles/1000/private.svg"},
		{"GET", "/UploadFiles/1000/private.js"}, {"GET", "/UploadFiles/"},
		{"GET", "/UploadFiles/1000/../1000/other.jpeg"},
		{"GET", "/UploadFiles/%2e%2e/css/main.css"}, {"GET", "/UploadFiles%5c1000/logo.jpeg"},
		{"GET", "/" + name + ":stream"}, {"GET", "//" + name},
		{"HEAD", "/UploadFiles/1000/other.jpeg"},
		{"POST", "/" + name}, {"PUT", "/" + name}, {"DELETE", "/" + name},
	} {
		t.Run(tc.method+tc.target, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.target, strings.NewReader("original body"))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, request)
			if w.Code != http.StatusTeapot || w.Body.String() != tc.method+" "+request.URL.RequestURI() || w.Header().Get("X-Backend") != "preserved" || w.Header().Get("Set-Cookie") != "original=kept; Path=/" || w.Header().Get("ETag") != "" {
				t.Fatal("unlisted upload or method did not retain original backend", w.Code, w.Header(), w.Body.String())
			}
			remaining := new(bytes.Buffer)
			_, _ = remaining.ReadFrom(request.Body)
			if remaining.String() != "original body" {
				t.Fatal("layout middleware consumed fallback request")
			}
		})
	}
}

func TestRestoredAssetsLayoutImageAllowsOnlyMatchingRasterTypes(t *testing.T) {
	var pngData, gifData bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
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
			entry := assetFixture(t, root, "UploadFiles/1000/logo."+tc.ext, tc.media, tc.data)
			entry.LayoutImage = true
			handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture))
			if err != nil || handler == nil {
				t.Fatal("matching raster type rejected", err)
			}
		})
	}
}

func TestRestoredAssetsLayoutImageRejectsUnsafeTypesPathsAndPayloads(t *testing.T) {
	for _, tc := range []struct{ name, path, media string }{
		{"svg", "UploadFiles/logo.svg", "image/svg+xml"},
		{"script", "UploadFiles/logo.js", "text/javascript"},
		{"html", "UploadFiles/logo.html", "text/html"},
		{"zip", "UploadFiles/logo.zip", "application/zip"},
		{"bmp", "UploadFiles/logo.bmp", "image/bmp"},
		{"ico", "UploadFiles/logo.ico", "image/x-icon"},
		{"wrong-raster-mime", "UploadFiles/logo.jpeg", "image/png"},
		{"wrong-mime", "UploadFiles/logo.jpeg", "text/html"},
		{"header-injection", "UploadFiles/logo.jpeg", "image/jpeg\r\nX-Proof: yes"},
		{"outside-UploadFiles", "Template/logo.jpeg", "image/jpeg"},
		{"other-uploads", "uploads/logo.jpeg", "image/jpeg"},
		{"nested-UploadFiles", "Template/UploadFiles/logo.jpeg", "image/jpeg"},
		{"nested-private-storage", "UploadFiles/1000/attachments/logo.jpeg", "image/jpeg"},
		{"traversal", "UploadFiles/../logo.jpeg", "image/jpeg"},
		{"absolute", "/UploadFiles/logo.jpeg", "image/jpeg"},
		{"backslash", "UploadFiles\\logo.jpeg", "image/jpeg"},
		{"windows-alias", "UploadFiles/1000./logo.jpeg", "image/jpeg"},
		{"stream", "UploadFiles/logo.jpeg:stream", "image/jpeg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			entry := assetFixture(t, root, "UploadFiles/logo.jpeg", "image/jpeg", layoutImageJPEG(t))
			entry.Path, entry.ContentType, entry.LayoutImage = tc.path, tc.media, true
			if handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil || handler != nil {
				t.Fatal("layout flag admitted forbidden type/path", tc.name)
			}
		})
	}
	for _, payload := range []string{"<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>", "<html><script>alert(1)</script></html>", "var fakeImage = true;", "", "not a raster image"} {
		t.Run("payload/"+payload, func(t *testing.T) {
			root := t.TempDir()
			entry := assetFixture(t, root, "UploadFiles/logo.jpeg", "image/jpeg", []byte(payload))
			entry.LayoutImage = true
			if handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil || handler != nil {
				t.Fatal("renamed non-image admitted as layout raster")
			}
		})
	}
	root := t.TempDir()
	entry := assetFixture(t, root, "UploadFiles/logo.png", "image/png", layoutImageJPEG(t))
	entry.LayoutImage = true
	if _, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("mismatched actual raster type admitted")
	}
}

func TestRestoredAssetsLayoutImageKeepsDigestLengthAndBudgetChecks(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "UploadFiles/1000/logo.jpeg", "image/jpeg", layoutImageJPEG(t))
	entry.LayoutImage = true
	for _, tc := range []struct {
		name   string
		change func(*assetRecord)
	}{
		{"digest", func(e *assetRecord) { e.SHA256 = strings.Repeat("0", 64) }},
		{"length", func(e *assetRecord) { e.Bytes++ }},
		{"negative", func(e *assetRecord) { e.Bytes = -1 }},
		{"oversize", func(e *assetRecord) { e.Bytes = maxAssetBytes + 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := entry
			tc.change(&changed)
			if _, err := NewHandler(manifestFixture(t, root, []assetRecord{changed}), root, http.HandlerFunc(fallbackFixture)); err == nil {
				t.Fatal("layout flag bypassed hash/length/budget validation", tc.name)
			}
		})
	}
	var entries []assetRecord
	for i := 0; i < 9; i++ {
		changed := entry
		changed.Path, changed.Bytes = fmt.Sprintf("UploadFiles/1000/large-%d.jpeg", i), maxAssetBytes
		entries = append(entries, changed)
	}
	if _, err := NewHandler(manifestFixture(t, root, entries), root, http.HandlerFunc(fallbackFixture)); err == nil || !strings.Contains(err.Error(), "256 MiB") {
		t.Fatal("layout flag bypassed aggregate preflight budget", err)
	}
}

func TestRestoredAssetsLayoutImageRejectsReparsePaths(t *testing.T) {
	for _, mode := range []string{"directory", "file"} {
		t.Run(mode, func(t *testing.T) {
			root, target := t.TempDir(), t.TempDir()
			entry := assetFixture(t, target, "1000/logo.jpeg", "image/jpeg", layoutImageJPEG(t))
			entry.LayoutImage = true
			if mode == "directory" {
				entry.Path = "UploadFiles/1000/logo.jpeg"
				reparseFixture(t, target, filepath.Join(root, "UploadFiles"))
			} else {
				assetFixture(t, root, "UploadFiles/1000/ordinary.jpeg", "image/jpeg", layoutImageJPEG(t))
				entry.Path = "UploadFiles/1000/logo.jpeg"
				linkTarget := filepath.Join(target, "1000", "logo.jpeg")
				if runtime.GOOS == "windows" {
					linkTarget = filepath.Join(target, "1000")
				}
				reparseFixture(t, linkTarget, filepath.Join(root, "UploadFiles", "1000", "logo.jpeg"))
			}
			if handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil || handler != nil {
				t.Fatal("layout flag bypassed non-reparse requirement", mode)
			}
		})
	}
}
