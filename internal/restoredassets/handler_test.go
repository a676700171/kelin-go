package restoredassets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func assetFixture(t *testing.T, root, name, contentType string, data []byte) assetRecord {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	return assetRecord{Path: name, Bytes: int64(len(data)), SHA256: strings.ToUpper(hex.EncodeToString(digest[:])), ContentType: contentType}
}

func manifestFixture(t *testing.T, root string, entries []assetRecord) string {
	t.Helper()
	raw, err := json.Marshal(assetManifest{ResourceRoot: root, Assets: entries})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return file
}

func reparseFixture(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.Symlink(target, link); err != nil {
			t.Fatalf("controlled symlink fixture unavailable (not skipped): %v", err)
		}
		return
	}
	if !filepath.IsAbs(target) || !filepath.IsAbs(link) {
		t.Fatal("junction fixture paths must be absolute")
	}
	windowsRoot := os.Getenv("SystemRoot")
	if !filepath.IsAbs(windowsRoot) {
		t.Fatal("system Windows PowerShell location is unavailable")
	}
	// NTFS directory junctions need no symlink privilege. Paths are data, not
	// shell source; this only creates a reparse point inside controlled TempDirs.
	command := `$ErrorActionPreference = 'Stop'; $null = New-Item -ItemType Junction -Path $env:KELIN_RESTORED_ASSETS_LINK -Value $env:KELIN_RESTORED_ASSETS_TARGET; $item = Get-Item -LiteralPath $env:KELIN_RESTORED_ASSETS_LINK -Force; if (($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -eq 0) { throw 'Fixture is not a reparse point' }`
	cmd := exec.Command(filepath.Join(windowsRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", command)
	cmd.Env = append(os.Environ(), "KELIN_RESTORED_ASSETS_LINK="+link, "KELIN_RESTORED_ASSETS_TARGET="+target)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("controlled junction fixture unavailable (not skipped): %v; %s", err, output)
	}
}

func fallbackFixture(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Backend", "preserved")
	w.Header().Set("Set-Cookie", "original=kept; Path=/")
	w.WriteHeader(http.StatusTeapot)
	_, _ = w.Write([]byte(r.Method + " " + r.URL.RequestURI()))
}

func TestRestoredAssetsOriginalBytesFullPathsAndHead(t *testing.T) {
	root := t.TempDir()
	data := []byte{0x2f, 0x2f, 0xd6, 0xd0, 0xce, 0xc4, 0x0d, 0x0a}
	entry := assetFixture(t, root, "Template/JS/original.js", "text/javascript; charset=gb2312", data)
	other := assetFixture(t, root, "css/original.js", "application/javascript", []byte("different"))
	handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry, other}), root, http.HandlerFunc(fallbackFixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/Template/JS/original.js", "/template/js/ORIGINAL.JS?ver=2&sid=unchanged", "/Template/JS/%6friginal.js"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), data) || w.Header().Get("Content-Type") != entry.ContentType || w.Header().Get("Content-Length") != "8" || w.Header().Get("ETag") != `"`+strings.ToLower(entry.SHA256)+`"` || w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Set-Cookie") != "" {
			t.Fatalf("original bytes/headers changed: %q %#v", target, w)
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodHead, "/Template/JS/original.js", nil))
	if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Length") != "8" || w.Header().Get("Content-Type") != entry.ContentType {
		t.Fatalf("HEAD changed: %#v", w)
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/css/original.js", nil))
	if w.Code != 200 || w.Body.String() != "different" {
		t.Fatal("basename aliases merged distinct complete paths", w)
	}
	if err := os.WriteFile(filepath.Join(root, "Template", "JS", "original.js"), []byte("changed after initialization"), 0600); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/Template/JS/original.js", nil))
	if !bytes.Equal(w.Body.Bytes(), data) {
		t.Fatal("handler reread unaudited changed files")
	}
}

func TestRestoredAssetsUnlistedRequestsPreserveBackend(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "css/main.css", "text/css", []byte("body{}"))
	assetFixture(t, root, "css/not-listed.css", "text/css", []byte("must not be served"))
	handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ method, target string }{
		{"GET", "/main.css"}, {"GET", "/other/main.css"}, {"GET", "/css/not-listed.css"},
		{"GET", "/css/../css/main.css"}, {"GET", "/css/%2e%2e/css/main.css"},
		{"GET", "//css/main.css"}, {"GET", "/css%5cmain.css"}, {"GET", "/css/./main.css"},
		{"GET", "/css/main.css:stream"}, {"GET", "/css./main.css"}, {"GET", "/css%20/main.css"},
		{"GET", "/css/main.css%00"}, {"GET", "/UploadFiles/private.zip"}, {"GET", "/bbs/member.png"},
		{"GET", "/css/"}, {"GET", "/WapReg.aspx?sid=original"}, {"HEAD", "/member/private.js"},
		{"POST", "/css/main.css"}, {"PUT", "/css/main.css"}, {"OPTIONS", "/css/main.css"},
	} {
		t.Run(c.method+"/"+c.target, func(t *testing.T) {
			r := httptest.NewRequest(c.method, c.target, strings.NewReader("original body"))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != 418 || w.Header().Get("X-Backend") != "preserved" || w.Header().Get("Set-Cookie") != "original=kept; Path=/" || w.Header().Get("ETag") != "" || w.Header().Get("Cache-Control") != "" || w.Body.String() != c.method+" "+r.URL.RequestURI() {
				t.Fatalf("unlisted request changed backend behavior: %#v", w)
			}
			remaining := new(bytes.Buffer)
			_, _ = remaining.ReadFrom(r.Body)
			if remaining.String() != "original body" {
				t.Fatal("asset middleware consumed fallback body")
			}
		})
	}
}

func TestRestoredAssetsConditionalAndRangeSemantics(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "css/main.css", "text/css", []byte("0123456789"))
	handler, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture))
	if err != nil {
		t.Fatal(err)
	}
	etag := `"` + strings.ToLower(entry.SHA256) + `"`
	for _, c := range []struct {
		name, method, header, value, body string
		status                            int
	}{
		{"matching-etag", "GET", "If-None-Match", etag, "", 304},
		{"weak-etag", "GET", "If-None-Match", "W/" + etag, "", 304},
		{"etag-star", "GET", "If-None-Match", "*", "", 304},
		{"head-etag", "HEAD", "If-None-Match", etag, "", 304},
		{"other-etag", "GET", "If-None-Match", `"other"`, "0123456789", 200},
		{"range", "GET", "Range", "bytes=2-4", "234", 206},
		{"suffix-range", "GET", "Range", "bytes=-2", "89", 206},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, "/css/main.css", nil)
			r.Header.Set(c.header, c.value)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != c.status || w.Body.String() != c.body || w.Header().Get("ETag") != etag {
				t.Fatalf("ServeContent semantics changed: %#v", w)
			}
			if c.status == 304 && w.Header().Get("Content-Length") != "" {
				t.Fatal("304 unexpectedly retained body length")
			}
		})
	}
	r := httptest.NewRequest("GET", "/css/main.css", nil)
	r.Header.Set("Range", "bytes=2-4")
	r.Header.Set("If-Range", `"other"`)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != "0123456789" {
		t.Fatal("If-Range mismatch did not send complete representation", w)
	}
}

func TestRestoredAssetsManifestRejectsPathsTypesAndDigests(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "css/main.css", "text/css; charset=utf-8", []byte("body{}"))
	for _, c := range []struct {
		name   string
		change func(*assetRecord)
	}{
		{"traversal", func(e *assetRecord) { e.Path = "../main.css" }},
		{"absolute", func(e *assetRecord) { e.Path = "/css/main.css" }},
		{"backslash", func(e *assetRecord) { e.Path = "css\\main.css" }},
		{"ads", func(e *assetRecord) { e.Path = "css/main.css:stream" }},
		{"nul", func(e *assetRecord) { e.Path = "css/main.css\x00" }},
		{"dot-segment", func(e *assetRecord) { e.Path = "css/./main.css" }},
		{"windows-dot-alias", func(e *assetRecord) { e.Path = "css./main.css" }},
		{"windows-space-alias", func(e *assetRecord) { e.Path = "css /main.css" }},
		{"bad-hash", func(e *assetRecord) { e.SHA256 = strings.Repeat("0", 64) }},
		{"short-hash", func(e *assetRecord) { e.SHA256 = "bad" }},
		{"nonhex-hash", func(e *assetRecord) { e.SHA256 = strings.Repeat("Z", 64) }},
		{"wrong-length", func(e *assetRecord) { e.Bytes++ }},
		{"negative-length", func(e *assetRecord) { e.Bytes = -1 }},
		{"oversize", func(e *assetRecord) { e.Bytes = maxAssetBytes + 1 }},
		{"html-mime", func(e *assetRecord) { e.ContentType = "text/html" }},
		{"mime-injection", func(e *assetRecord) { e.ContentType = "text/css\r\nX-Test: yes" }},
		{"mime-nul", func(e *assetRecord) { e.ContentType = "text/css\x00" }},
		{"malformed-parameter", func(e *assetRecord) { e.ContentType = "text/css; broken" }},
		{"archive", func(e *assetRecord) { e.Path = "css/private.zip"; e.ContentType = "application/zip" }},
		{"rar", func(e *assetRecord) { e.Path = "css/private.rar"; e.ContentType = "application/vnd.rar" }},
		{"exe", func(e *assetRecord) { e.Path = "css/private.exe"; e.ContentType = "application/octet-stream" }},
	} {
		t.Run(c.name, func(t *testing.T) {
			changed := entry
			c.change(&changed)
			if h, err := NewHandler(manifestFixture(t, root, []assetRecord{changed}), root, http.HandlerFunc(fallbackFixture)); err == nil || h != nil {
				t.Fatalf("invalid entry accepted: %#v, %v", changed, err)
			}
		})
	}
	for _, name := range []string{"UploadFiles/private.css", "bbs/private.css", "article/private.css", "album/private.css", "picture/private.css", "shop/private.css", "temp/private.css", "bin/private.css", "chat/private.css", "im/private.css", "wp-content/private.css", "Template/UPLOADS/private.css", "Template/upload/private.css", "Template/UploadFiles/private.css", "Template/attachment/private.css", "Template/attachments/private.css", "Template/.git/private.css", "Template/.tools/private.css"} {
		t.Run(name, func(t *testing.T) {
			changed := entry
			changed.Path = name
			if _, err := NewHandler(manifestFixture(t, root, []assetRecord{changed}), root, http.HandlerFunc(fallbackFixture)); err == nil {
				t.Fatal("private content storage admitted", name)
			}
		})
	}
	changed := entry
	changed.Path = "CSS/MAIN.CSS"
	if _, err := NewHandler(manifestFixture(t, root, []assetRecord{entry, changed}), root, http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("case-colliding path admitted")
	}
	if _, err := NewHandler(manifestFixture(t, root, []assetRecord{entry, entry}), root, http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("duplicate path admitted")
	}
}

func TestRestoredAssetsManifestEnvelopeAndBudget(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "css/main.css", "text/css", []byte("body{}"))
	file := manifestFixture(t, root, []assetRecord{entry})
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		raw  []byte
	}{
		{"extra-object", append(append([]byte{}, raw...), []byte(" {}")...)},
		{"trailing-junk", append(append([]byte{}, raw...), []byte(" junk")...)},
		{"unknown-field", []byte(strings.Replace(string(raw), "{", `{"unexpected":1,`, 1))},
		{"unknown-entry-field", []byte(strings.Replace(string(raw), `"path":`, `"unexpected":1,"path":`, 1))},
		{"not-object", []byte("[]")},
		{"null", []byte("null")},
	} {
		t.Run(c.name, func(t *testing.T) {
			badFile := filepath.Join(t.TempDir(), "manifest.json")
			if err := os.WriteFile(badFile, c.raw, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := NewHandler(badFile, root, http.HandlerFunc(fallbackFixture)); err == nil {
				t.Fatal("invalid manifest envelope admitted")
			}
		})
	}
	if err := os.WriteFile(file, append([]byte{0xef, 0xbb, 0xbf}, raw...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHandler(file, root, http.HandlerFunc(fallbackFixture)); err != nil {
		t.Fatal("original UTF-8 BOM rejected", err)
	}
	if _, err := NewHandler(file, filepath.Join(root, "wrong-root"), http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("wrong resource root admitted")
	}
	if _, err := NewHandler(file, "relative-root", http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("relative required root admitted")
	}
	if _, err := NewHandler(manifestFixture(t, "relative-root", []assetRecord{entry}), "relative-root", http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("relative manifest root admitted")
	}
	if _, err := NewHandler(manifestFixture(t, root, nil), root, http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("empty allowlist admitted")
	}
	if _, err := NewHandler(file, root, nil); err == nil {
		t.Fatal("nil fallback admitted")
	}
	if _, err := NewHandler(filepath.Join(root, "missing.json"), root, http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("missing manifest admitted")
	}
	var entries []assetRecord
	for i := 0; i < 9; i++ {
		copy := entry
		copy.Path, copy.Bytes = fmt.Sprintf("css/large-%d.css", i), maxAssetBytes
		entries = append(entries, copy)
	}
	if _, err := NewHandler(manifestFixture(t, root, entries), root, http.HandlerFunc(fallbackFixture)); err == nil || !strings.Contains(err.Error(), "256 MiB") {
		t.Fatal("declared aggregate budget was not rejected before payload I/O", err)
	}
}

func TestRestoredAssetsSkinTypesAndNestedPictureRemainAllowed(t *testing.T) {
	root := t.TempDir()
	var entries []assetRecord
	for _, c := range []struct{ name, media string }{
		{"Template/skin/static/picture/a.png", "image/png"},
		{"css/main.CSS", "TEXT/CSS; charset=utf-8"},
		{"Template/font/a.woff", "font/woff"}, {"Template/font/a.woff2", "font/woff2"},
		{"Template/font/a.ttf", "font/ttf"}, {"Template/font/a.otf", "font/otf"},
		{"Template/font/a.eot", "application/vnd.ms-fontobject"},
		{"Template/a.svg", "image/svg+xml"}, {"Template/a.webp", "image/webp"},
		{"Template/a.jpeg", "image/jpeg"}, {"Template/a.jpg", "image/jpeg"},
		{"Template/a.gif", "image/gif"}, {"Template/a.bmp", "image/bmp"},
		{"Template/a.ico", "image/x-icon"},
		{"Template/empty.js", "application/javascript; charset=windows-1252"},
	} {
		entries = append(entries, assetFixture(t, root, c.name, c.media, []byte{}))
	}
	handler, err := NewHandler(manifestFixture(t, root, entries), root, http.HandlerFunc(fallbackFixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/"+entry.Path, nil))
		if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Type") != entry.ContentType || w.Header().Get("Content-Length") != "0" {
			t.Fatal("approved skin type/empty representation rejected", entry.Path, w)
		}
	}
}

func TestRestoredAssetsRejectsMissingDirectoriesAndReparsePaths(t *testing.T) {
	root := t.TempDir()
	entry := assetFixture(t, root, "css/main.css", "text/css", []byte("body{}"))
	entry.Path = "css/missing.css"
	if _, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("missing asset admitted")
	}
	entry.Path = "css/directory.css"
	if err := os.Mkdir(filepath.Join(root, "css", "directory.css"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHandler(manifestFixture(t, root, []assetRecord{entry}), root, http.HandlerFunc(fallbackFixture)); err == nil {
		t.Fatal("directory asset admitted")
	}
	entry.Path = "css/main.css"
	for _, mode := range []string{"root", "ancestor", "directory", "file"} {
		t.Run(mode, func(t *testing.T) {
			base := t.TempDir()
			link := filepath.Join(base, "link")
			linkTarget := root
			declaredRoot, candidate := root, entry
			switch mode {
			case "root":
				declaredRoot = link
			case "ancestor":
				declaredRoot = filepath.Join(link, "css")
				candidate.Path = "main.css"
			case "directory":
				link = filepath.Join(root, "linked-css")
				candidate.Path = "linked-css/main.css"
				linkTarget = filepath.Join(root, "css")
			case "file":
				link = filepath.Join(root, "css", "linked.css")
				candidate.Path = "css/linked.css"
				linkTarget = filepath.Join(root, "css", "main.css")
				if runtime.GOOS == "windows" {
					// A .css leaf junction proves directory/reparse rejection,
					// not regular-file symlink behavior on this unprivileged host.
					linkTarget = filepath.Join(root, "css")
				}
			}
			reparseFixture(t, linkTarget, link)
			if _, err := NewHandler(manifestFixture(t, declaredRoot, []assetRecord{candidate}), declaredRoot, http.HandlerFunc(fallbackFixture)); err == nil {
				t.Fatal("reparse/symlink path admitted", mode)
			}
		})
	}
}
