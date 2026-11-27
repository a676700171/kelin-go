package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/staticassets"
)

func TestNativeAdminOriginalShellCSSIsPublicPinnedEmbedWithoutSessionOrDatabase(t *testing.T) {
	_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
	embedded, kind, ok := staticassets.Read(nativeAdminOriginalShellCSSPath)
	digest := sha256.Sum256(embedded)
	if !ok || kind != "text/css" || hex.EncodeToString(digest[:]) != "32415b33e4e27505184cd2f64ec3116b41ed25d72db11f8a3fd393645ddcedad" {
		t.Fatal("audited original stylesheet embed changed")
	}
	beforeCode, _ := session.GetString("CheckCode")
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		// Duplicate/malformed Session cookies must not reach the public asset path.
		r := nativeAdminSiteTestRequest(method, nativeAdminOriginalShellCSSPath, "bad-session", nil)
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: "another-bad-session"})
		response := nativeAdminSiteTestServe(router, r)
		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "text/css; charset=utf-8" || response.Header().Get("Content-Length") != strconv.Itoa(len(embedded)) || response.Header().Get("X-Content-Type-Options") != "nosniff" || response.Header().Get("Cache-Control") != "no-store" || len(response.Result().Cookies()) != 0 {
			t.Fatal("public embedded stylesheet response differs", method, response.Code, response.Header())
		}
		if method == http.MethodGet && !reflect.DeepEqual(response.Body.Bytes(), embedded) || method == http.MethodHead && response.Body.Len() != 0 {
			t.Fatal("stylesheet GET bytes/HEAD length differ", method)
		}
	}
	if code, _ := session.GetString("CheckCode"); code != beforeCode || len(accounts.events) != 0 || len(accounts.reads) != 0 || len(defaults.trace) != 0 {
		t.Fatal("public CSS touched authentication or persistence")
	}
}

func TestNativeAdminOriginalShellCSSRejectsNoncanonicalPathsAndMethods(t *testing.T) {
	for _, target := range []string{"/Template/unified/missing.css", "/template/unified/kelin-admin-original-shell.css", "/Template/%75nified/kelin-admin-original-shell.css", "/Template/unified/../unified/kelin-admin-original-shell.css"} {
		response, err := serveNativeAdminOriginalShellCSS(context.Background(), httptest.NewRequest(http.MethodGet, target, nil))
		if err != nil || response.Status != http.StatusNotFound || len(response.Body) != 0 {
			t.Fatal("noncanonical stylesheet path became available", target, response.Status, err)
		}
	}
	response, err := serveNativeAdminOriginalShellCSS(context.Background(), nil)
	if err != nil || response.Status != http.StatusNotFound {
		t.Fatal("nil stylesheet request accepted", err)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodOptions} {
		response, err := serveNativeAdminOriginalShellCSS(context.Background(), httptest.NewRequest(method, nativeAdminOriginalShellCSSPath, nil))
		if err != nil || response.Status != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET, HEAD" || len(response.Body) != 0 {
			t.Fatal("stylesheet method guard differs", method, response.Status, err)
		}
	}
}

func TestNativeAdminOriginalShellCSSDuplicatePreflightLeavesRegistrarAndPinsUntouched(t *testing.T) {
	site, _, _, _, _ := nativeAdminSiteTestFixture(t)
	beforePaths := append([]string(nil), site.registeredPaths...)
	conflict := gin.New()
	conflict.HEAD(nativeAdminOriginalShellCSSPath, func(c *gin.Context) { c.Status(http.StatusTeapot) })
	beforeRoutes := nativeAdminSiteTestRoutePins(conflict)
	if err := site.RegisterNativeRoutes(conflict); err == nil || !reflect.DeepEqual(beforeRoutes, nativeAdminSiteTestRoutePins(conflict)) || !reflect.DeepEqual(beforePaths, site.registeredPaths) {
		t.Fatal("CSS collision left partial registration or changed availability", err)
	}
}
