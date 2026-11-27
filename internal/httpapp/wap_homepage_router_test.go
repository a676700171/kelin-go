package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

type homepageDispatchFlow struct {
	PendingLoginFlow
	full    func(*gin.Context) error
	preview func(context.Context, *http.Request) (Response, error)
}

func (f homepageDispatchFlow) ServeWAPHomepage(c *gin.Context) error { return f.full(c) }
func (f homepageDispatchFlow) ServeHomepagePreview(ctx context.Context, r *http.Request) (Response, error) {
	return f.preview(ctx, r)
}

func TestWAPHomepageRouterPreservesMethodsCasingAndRawRequest(t *testing.T) {
	// Dispatch evidence only; native lifecycle acceptance is a separate gate.
	for _, path := range []string{"/wapindex.aspx", "/WapIndex.aspx", "/WAPINDEX.ASPX"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			request := httptest.NewRequest(method, path+"?siteid=1000&A=1&a=2", strings.NewReader("classid=0&sid=-4-0-0-0-320"))
			called := false
			flow := homepageDispatchFlow{full: func(c *gin.Context) error {
				called = true
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != request || c.Request.URL.Path != path || c.Request.URL.RawQuery != "siteid=1000&A=1&a=2" || string(body) != "classid=0&sid=-4-0-0-0-320" {
					t.Fatal("homepage dispatch rewrote or consumed input")
				}
				c.Status(http.StatusNoContent)
				c.Writer.WriteHeaderNow()
				return nil
			}, preview: func(context.Context, *http.Request) (Response, error) {
				t.Fatal("full WapIndex used the preview")
				return Response{}, nil
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if !called || w.Code != http.StatusNoContent || len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" {
				t.Fatal("homepage dispatch added a guard, cookie or redirect", path, method, w.Code)
			}
		}
	}
}

func TestWAPHomepageRouterRetainsPreviewWithoutFullRuntime(t *testing.T) {
	flow := fakeHomepagePreviewFlow{serve: func(context.Context, *http.Request) (Response, error) {
		return Response{Status: http.StatusOK, Header: http.Header{"Content-Type": {"text/plain"}}, Body: []byte("distinct preview")}, nil
	}}
	for _, path := range []string{"/", "/index.aspx", "/Index.aspx", "/web/index.aspx", "/WEB/INDEX.ASPX"} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || w.Body.String() != "distinct preview" {
			t.Fatal("distinct page preview behavior changed", path)
		}
	}
}

func TestWAPHomepageRouterRetainsCommittedReplyOnFailure(t *testing.T) {
	for _, committed := range []bool{false, true} {
		flow := homepageDispatchFlow{full: func(c *gin.Context) error {
			if committed {
				c.Status(http.StatusOK)
				c.Header("Content-Type", "text/html; charset=utf-8")
				c.Header("Cache-Control", "private")
				c.Writer.Header().Add("Set-Cookie", "first=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "second=2; path=/")
				_, _ = c.Writer.WriteString("already reached output")
				c.Writer.Flush()
			}
			return errors.New("later pending boundary")
		}}
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/WapIndex.aspx", nil))
		if committed {
			if w.Code != http.StatusOK || w.Body.String() != "already reached output" || len(w.Header().Values("Set-Cookie")) != 2 || w.Header().Get("Cache-Control") != "private" {
				t.Fatal("failure overwrote already committed original bytes/headers", w.Code, w.Body.String(), w.Header())
			}
		} else if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") {
			t.Fatal("uncommitted failure fabricated a homepage")
		}
	}
}

func TestWAPHomepageRuntimeRouterUsesActualClosedLoadAndEnd(t *testing.T) {
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	flow := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: sessions, WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")}}}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/WapIndex.aspx?siteid=invalid", strings.NewReader("invalid form")))
		want := "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>"
		if w.Code != http.StatusOK || w.Body.String() != want || len(w.Header().Values("Set-Cookie")) != 1 || w.Header().Get("X-Kelin-Preview") != "" {
			t.Fatal("full route did not execute the terminal original Load", method, w.Code, w.Body.String())
		}
	}
}
