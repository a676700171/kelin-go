package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type siteDefaultNewRouterFixture struct {
	called                  bool
	path, uri, method, body string
	err                     error
	prefix                  bool
}

func (f *siteDefaultNewRouterFixture) ServeLogin(context.Context, *http.Request, LoginKind) (Response, error) {
	return Response{}, nil
}

func (f *siteDefaultNewRouterFixture) ServeWAPSiteSetDefault(c *gin.Context) error {
	f.called, f.path, f.uri, f.method = true, c.Request.URL.Path, c.Request.RequestURI, c.Request.Method
	f.body = c.PostForm("par29")
	if f.prefix {
		c.String(http.StatusOK, "original-prefix")
	}
	if f.err != nil {
		return f.err
	}
	if !f.prefix {
		c.String(http.StatusOK, "site-default-form")
	}
	return nil
}

func TestWAPSiteSetDefaultHTTPNewOriginalRoutesAndRequest(t *testing.T) {
	for _, path := range []string{"/admin/sitesetdefault.aspx", "/Admin/SiteSetDefault.aspx", "/ADMIN/SITESETDEFAULT.ASPX"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			f := &siteDefaultNewRouterFixture{}
			uri := path + "?siteid=1000&action=gomod"
			req := httptest.NewRequest(method, uri, strings.NewReader("par29=original%7Cvalue"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			Router(f, nil).ServeHTTP(w, req)
			if w.Code != http.StatusOK || !f.called || f.path != path || f.uri != uri || f.method != method {
				t.Fatalf("original request changed: %s %s -> %d", method, path, w.Code)
			}
			if method == http.MethodPost && f.body != "original|value" {
				t.Fatal("routing changed original form data", f.body)
			}
		}
	}
}

func TestWAPSiteSetDefaultHTTPNewUnwrittenFailureAndMissingFlow(t *testing.T) {
	f := &siteDefaultNewRouterFixture{err: errors.New("pending")}
	w := httptest.NewRecorder()
	Router(f, nil).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/admin/sitesetdefault.aspx", nil))
	if w.Code != http.StatusServiceUnavailable || !f.called || strings.Contains(w.Body.String(), "site-default-form") {
		t.Fatal("pending save became success", w.Code)
	}
	r := gin.New()
	r.GET("/admin/sitesetdefault.aspx", func(c *gin.Context) { serveWAPSiteSetDefault(nil, c) })
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/sitesetdefault.aspx", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("unimplemented flow became successful page", w.Code)
	}
}

func TestWAPSiteSetDefaultHTTPNewPartialResponseAndAliasDomain(t *testing.T) {
	f := &siteDefaultNewRouterFixture{prefix: true, err: errors.New("writer ended")}
	w := httptest.NewRecorder()
	Router(f, nil).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/Admin/SiteSetDefault.aspx", nil))
	if w.Code != http.StatusOK || w.Body.String() != "original-prefix" {
		t.Fatal("previous response overwritten after error", w.Code, w.Body.String())
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodPut, "/admin/sitesetdefault.aspx"}, {http.MethodHead, "/Admin/SiteSetDefault.aspx"},
		{http.MethodGet, "/admin/sitesetdefault.aspx/extra"}, {http.MethodPost, "/admin/not-sitesetdefault.aspx"},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(tc.method, tc.path, nil)
		if serveWAPSiteSetDefaultAlias(f, c) {
			t.Fatal("alias widened outside original route/method", tc)
		}
	}
}
