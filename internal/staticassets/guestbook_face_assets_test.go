package staticassets_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/staticassets"
)

func TestWAPReferenceGuestbookFaceAssetsOriginalBytes(t *testing.T) {
	manifest, err := os.ReadFile(filepath.Join("testdata", "guestbook-face-hashes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(manifest)) != "0F8C279FE49316317DCFC4CD32AAFFF5A0EBCC979430FDCD29C5D2EE80C36853" {
		t.Fatal("source inventory changed")
	}
	var assets []struct {
		Name   string
		Bytes  int
		SHA256 string
	}
	if err := json.Unmarshal(manifest, &assets); err != nil {
		t.Fatal(err)
	}
	if len(assets) != 22 {
		t.Fatal(len(assets))
	}
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for i, a := range assets {
		name := "face.gif"
		if i > 0 {
			name = strconv.Itoa(i-1) + ".gif"
		}
		if a.Name != name {
			t.Fatal("unexpected face scope", a.Name)
		}
		t.Run(name, func(t *testing.T) {
			original, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", "bbs", "Face", a.Name))
			if err != nil {
				t.Fatal(err)
			}
			if len(original) != a.Bytes || fmt.Sprintf("%X", sha256.Sum256(original)) != a.SHA256 {
				t.Fatal("original changed")
			}
			if decoded, err := gif.DecodeAll(bytes.NewReader(original)); err != nil || len(decoded.Image) == 0 || decoded.Config.Width < 1 || decoded.Config.Height < 1 {
				t.Fatal("not a valid original image", err)
			}
			for _, path := range []string{"/bbs/face/" + name, "/BBS/Face/" + strings.ToUpper(name)} {
				data, mime, ok := staticassets.Read(path)
				if !ok || mime != "image/gif" || !bytes.Equal(original, data) {
					t.Fatal(path, mime, ok)
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path+"?original=1", nil))
				if w.Code != 200 || w.Header().Get("Content-Type") != "image/gif" || !bytes.Equal(w.Body.Bytes(), original) || len(w.Header().Values("Set-Cookie")) != 0 {
					t.Fatal(path, w.Code, w.Header())
				}
			}
		})
	}
	for _, path := range []string{"/bbs/face/", "/bbs/face/21.gif", "/bbs/face/34.gif", "/bbs/face/face.gif.aspx", "/reference/legacy/bbs/Face/face.gif", "/bbs/face/Web.config"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodPut, http.MethodDelete} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/bbs/face/face.gif", nil))
		if w.Code != 404 {
			t.Fatal(method, w.Code)
		}
	}
}
