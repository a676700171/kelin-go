package restoredassets

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPublicGETBindingUsesTheActualSameHandlerAndInnerOwner(t *testing.T) {
	next := &testPublicGETFallback{}
	installed := &publicAssetHandler{next: next, assets: map[string]publicAsset{"/games/wabao/wabao.gif": {data: []byte("GIF89a-fixture"), contentType: "image/gif", etag: `"fixture"`}}}
	path, ok := PublicGETResource(installed, next, "/games/waBao/wabao.gif")
	if !ok || path != "/games/wabao/wabao.gif" {
		t.Fatal("exact existing GET key not resolved")
	}
	output := httptest.NewRecorder()
	installed.ServeHTTP(output, httptest.NewRequest(http.MethodGet, path, nil))
	if output.Code != http.StatusOK || output.Header().Get("Content-Type") != "image/gif" || output.Body.String() != "GIF89a-fixture" {
		t.Fatal("binding and actual GET response disagree")
	}
	if _, ok := PublicGETResource(installed, &testPublicGETFallback{}, path); ok {
		t.Fatal("another inner owner accepted")
	}
	if _, ok := PublicGETResource(http.HandlerFunc(installed.ServeHTTP), next, path); ok {
		t.Fatal("unverified wrapper promoted")
	}
	if _, ok := PublicGETResource(installed, next, "/games/waBao/absent.gif"); ok {
		t.Fatal("absent resource promoted")
	}
}

type testPublicGETFallback struct{ identity byte }

func (*testPublicGETFallback) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
}
