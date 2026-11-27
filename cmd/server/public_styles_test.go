package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPublicStyleHandlerDisabledPreservesBusiness(t *testing.T) {
	next := http.NewServeMux()
	handler, err := publicStyleHandler(next, "", "")
	if err != nil || handler != next {
		t.Fatalf("disabled wrapper changed handler: %v", err)
	}
}

func TestPublicStyleHandlerRejectsIncompleteConfiguration(t *testing.T) {
	for _, pair := range [][2]string{{"manifest.json", ""}, {"", "resource-root"}, {"missing.json", t.TempDir()}} {
		if h, err := publicStyleHandler(http.NotFoundHandler(), pair[0], pair[1]); err == nil || h != nil {
			t.Fatalf("invalid asset configuration accepted: %q", pair)
		}
	}
}

func TestPublicStyleHandlerDoesNotRewriteOldBusiness(t *testing.T) {
	root := t.TempDir()
	css := []byte("body { color: orange; }\r\n")
	if err := os.WriteFile(filepath.Join(root, "old.css"), css, 0600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(css)
	raw, err := json.Marshal(map[string]any{
		"resource_root": root,
		"assets":        []map[string]any{{"path": "old.css", "bytes": len(css), "sha256": hex.EncodeToString(digest[:]), "content_type": "text/css"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	called := 0
	old := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		w.Header().Set("Set-Cookie", "old-session=kept; Path=/")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("[ui]old[/ui]\r\n" + r.Method + " " + r.URL.RequestURI()))
	})
	handler, err := publicStyleHandler(old, manifest, root)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/old.css?v=1", nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), css) || called != 0 {
		t.Fatal("asset response changed bytes or reached business")
	}
	for _, entry := range [][2]string{{"GET", "/login.aspx?sid=original"}, {"POST", "/reg.aspx"}, {"GET", "/bbs/uploadfiles/private.zip"}, {"POST", "/old.css"}, {"GET", "/wapindex.aspx"}} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(entry[0], entry[1], nil))
		want := "[ui]old[/ui]\r\n" + entry[0] + " " + entry[1]
		if w.Code != http.StatusAccepted || w.Body.String() != want || w.Header().Get("Set-Cookie") != "old-session=kept; Path=/" {
			t.Fatalf("old response rewritten: %q", entry)
		}
	}
	if called != 5 {
		t.Fatalf("business fallback calls = %d", called)
	}
}
