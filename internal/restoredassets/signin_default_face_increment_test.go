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
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSigninDefaultFaceAssetsIncrement(t *testing.T) {
	if os.Getenv("KELIN_SIGNIN_FACE_HTTP_ISOLATED") != "1" {
		t.Skip("explicit default Signin face resource increment")
	}
	const manifest = `D:\kelin-go-runtime\layout-signin-default-face-assets-449a1d72339c414599edc4318f469a8a\manifest.json`
	const root = `D:\kelin-go\reference\kelin-cyou-resources-20261108`
	run := os.Getenv("KELIN_SIGNIN_FACE_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-signin-default-face-http-")
	_, err := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || len(nonce) != 32 || err != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("missing nonce resource evidence directory")
	}
	raw, err := os.ReadFile(manifest)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "0F6425D62C015338D8B43829587E8BE37572D02E28231268979E261E89BE34F2" {
		t.Fatal("derived manifest differs", err)
	}
	fallback := 0
	handler, err := NewHandler(manifest, root, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallback++
		w.WriteHeader(299)
	}))
	if err != nil {
		t.Fatal("production public asset handler", err)
	}
	type observation struct {
		Method, Path, ContentType, ETag, SHA256 string
		Status, Bytes                           int
	}
	var observations []observation
	request := func(method, path string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, "http://127.0.0.1:8080"+path, nil))
		observations = append(observations, observation{Method: method, Path: path, Status: w.Code, Bytes: w.Body.Len(), ContentType: w.Header().Get("Content-Type"), ETag: w.Header().Get("ETag"), SHA256: fmt.Sprintf("%X", sha256.Sum256(w.Body.Bytes()))})
		return w
	}
	for i := 1; i <= 20; i++ {
		path := fmt.Sprintf("/Signin/face/%d.gif", i)
		original, err := os.ReadFile(filepath.Join(root, "Signin", "face", fmt.Sprintf("%d.gif", i)))
		if err != nil {
			t.Fatal(err)
		}
		get := request("GET", path)
		head := request("HEAD", path)
		etag := fmt.Sprintf(`"%x"`, sha256.Sum256(original))
		if get.Code != 200 || !bytes.Equal(get.Body.Bytes(), original) || get.Header().Get("Content-Type") != "image/gif" || get.Header().Get("ETag") != etag || get.Header().Get("X-Content-Type-Options") != "nosniff" || head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(len(original)) || head.Header().Get("ETag") != etag {
			t.Fatal("default face GET/HEAD original bytes or headers differ", path)
		}
	}
	alias := request("GET", "/sIgNiN/fAcE/1.GIF")
	if alias.Code != 200 || alias.Body.Len() == 0 {
		t.Fatal("case-insensitive public asset lookup differs")
	}
	// Sentinel fallback proves whitelist delegation, not the serving Router's
	// 404 or dynamic endpoint semantics. This test opens no TCP listener.
	for _, item := range [][2]string{{"GET", "/Signin/face/21.gif"}, {"GET", "/Signin/face/"}, {"POST", "/Signin/face/1.gif"}} {
		if w := request(item[0], item[1]); w.Code != 299 {
			t.Fatal("unlisted/directory/non-read request bypassed fallback", item)
		}
	}
	if len(observations) != 44 || fallback != 3 {
		t.Fatal("unexpected resource request/delegation count", len(observations), fallback)
	}
	evidence, err := json.MarshalIndent(observations, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "http-observations.json"), evidence, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("SIGNIN_FACE_HTTP_WITNESS default_faces=20 GET=20 HEAD=20 alias=1 fallback=3 total=44; public-handler-only; no TCP/publication")
}
