package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type styleList01RouterFixture struct {
	called bool
	fail   bool
	path   string
}

func (f *styleList01RouterFixture) ServeLogin(context.Context, *http.Request, LoginKind) (Response, error) {
	return Response{}, nil
}

func (f *styleList01RouterFixture) ServeWAPStyleList01(c *gin.Context) error {
	f.called, f.path = true, c.Request.URL.Path
	if f.fail {
		return errors.New("pending")
	}
	c.String(http.StatusOK, "CSS selection")
	return nil
}

func TestWAPCSSDefaultNewOriginalRoutesAndCasing(t *testing.T) {
	for _, path := range []string{"/wapstyle/style_list01.aspx", "/WapStyle/Style_List01.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			f := &styleList01RouterFixture{}
			r := Router(f, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(method, path+"?siteid=1000", nil))
			if w.Code != http.StatusOK || !f.called || f.path != path {
				t.Fatalf("route/casing changed: %s %s -> %d", method, path, w.Code)
			}
		}
	}
}

func TestWAPCSSDefaultNewRouteFailureIsNotSuccess(t *testing.T) {
	f := &styleList01RouterFixture{fail: true}
	w := httptest.NewRecorder()
	Router(f, nil).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/wapstyle/style_list01.aspx", nil))
	if w.Code != http.StatusServiceUnavailable || !f.called {
		t.Fatalf("pending save became success: %d", w.Code)
	}
}
