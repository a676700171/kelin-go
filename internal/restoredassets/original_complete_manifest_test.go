package restoredassets

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOriginalCompleteManifestNewLoadAndServe(t *testing.T) {
	handler, err := NewHandler(
		"D:/kelin-go-runtime/deploy-wapq-20261114/css-js-local-complete-20261114/manifest.json",
		"D:/kelin-go/reference/css-js-complete-20261114", http.NotFoundHandler(),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ path, digest string }{
		{"/shop/css/shoporderlistWEB.css", "65EF7BDF7FC65B139908669B140BF7F0167B6C049CF0019864B6F531B5287E73"},
		{"/chinabank/Alipay/images/layout.css", "25B104D590D04BDFB1AB4A6E0A9DF031BF7B295F8D27504163B952CBBD004606"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, item.path, nil))
		if response.Code != 200 || response.Header().Get("Content-Type") != "text/css" || fmt.Sprintf("%X", sha256.Sum256(response.Body.Bytes())) != item.digest {
			t.Fatalf("original stylesheet response differs: %s", item.path)
		}
	}
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/shop/css/shoporderlistWEB.css", nil),
		httptest.NewRequest(http.MethodGet, "/shop/upload/private.css", nil),
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != 404 {
			t.Fatal("original fallback boundary changed")
		}
	}
}
