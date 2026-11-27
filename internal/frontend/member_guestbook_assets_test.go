package frontend

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMemberGuestbookAssetsMuxClaimsOnlyTwoAssets(t *testing.T) {
	mux := http.NewServeMux()
	if err := InstallMemberGuestbookAssets(mux); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, MemberGuestbookPath, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatal("asset registrar stole independently owned guestbook page")
	}
}
func TestMemberGuestbookAssetsHaveNativeContentTypesAndNoCache(t *testing.T) {
	for _, spec := range []struct {
		handler          http.HandlerFunc
		path, mime, text string
	}{{MemberGuestbookStylesheetHandler, MemberGuestbookStylesheetPath, "text/css", "min-height: 32px"}, {MemberGuestbookScriptHandler, MemberGuestbookScriptPath, "application/javascript", "formdata"}} {
		w := httptest.NewRecorder()
		spec.handler(w, httptest.NewRequest(http.MethodGet, spec.path, nil))
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), spec.mime) || w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(w.Body.String(), spec.text) {
			t.Fatal("native asset headers/content missing", spec.path)
		}
	}
}
func TestMemberGuestbookAssetsPreflightConflictIsAtomic(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(MemberGuestbookScriptPath, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
	if InstallMemberGuestbookAssets(mux) == nil {
		t.Fatal("occupied script route accepted")
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, MemberGuestbookStylesheetPath, nil))
	if w.Code != 404 {
		t.Fatal("conflict left partial CSS registration")
	}
	if InstallMemberGuestbookAssets(nil) == nil {
		t.Fatal("nil mux accepted")
	}
}
func TestMemberGuestbookGinAssetsAtomicAndRejectWriteMethod(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	if err := RegisterMemberGuestbookAssets(engine); err != nil {
		t.Fatal(err)
	}
	if len(engine.Routes()) != 2 {
		t.Fatal("asset gin registrar claimed page or other routes")
	}
	if RegisterMemberGuestbookAssets(engine) == nil || len(engine.Routes()) != 2 {
		t.Fatal("duplicate assets were non-atomic")
	}
	w := httptest.NewRecorder()
	MemberGuestbookScriptHandler(w, httptest.NewRequest(http.MethodPost, MemberGuestbookScriptPath, nil))
	if w.Code != 405 || w.Header().Get("Allow") != "GET" {
		t.Fatal("asset handler accepted a write method")
	}
}
