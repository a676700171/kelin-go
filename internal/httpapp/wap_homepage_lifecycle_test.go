package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPHomepageLifecycleClosedPageUsesRealSessionAndStops(t *testing.T) {
	for _, header := range []string{"", ASPNETSessionCookieName + "=ABCDEFGHIJKLMNOPQRSTUVWX", ASPNETSessionCookieName + "=invalid"} {
		t.Run(header, func(t *testing.T) {
			now := time.Unix(1000, 0)
			generated := 0
			sessions, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) {
				generated++
				return "abcdefghijklmnopqrstuvwx", nil
			})
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/WapIndex.aspx?siteid=invalid", nil)
			c.Request.Header.Set("Cookie", header)
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			s := auth.NewWAPHomepageState()
			flow := LegacyFlow{Sessions: sessions, WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")},
				Now:       func() time.Time { t.Fatal("closed page reached deployment/body clock"); return time.Time{} },
				TickCount: func() (int32, error) { t.Fatal("closed page reached input Random"); return 0, nil }}
			if err := flow.loadHomepageHTTP(h, s); err != nil {
				t.Fatal(err)
			}
			want := "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>"
			if w.Code != 200 || w.Body.String() != want || !h.ended || s.Site != nil || s.SelfAuthorization.Active || h.encoding != "" {
				t.Fatal("closed branch did not terminate before input/site/deployment", w.Code, w.Body.String())
			}
			cookies := w.Header().Values("Set-Cookie")
			if header == ASPNETSessionCookieName+"=ABCDEFGHIJKLMNOPQRSTUVWX" {
				if generated != 0 || len(cookies) != 0 {
					t.Fatal("valid unknown ID was replaced", generated, cookies)
				}
			} else {
				wantCookie, _ := ASPNETSessionCookieHeader("abcdefghijklmnopqrstuvwx")
				if generated != 1 || len(cookies) != 1 || cookies[0] != wantCookie {
					t.Fatal("missing/invalid session replacement", generated, cookies)
				}
			}
		})
	}
}

func TestWAPHomepageLifecycleMissingSessionDoesNotLoadOrCommit(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/wapindex.aspx", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	flow := LegacyFlow{WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")}}
	if err := flow.loadHomepageHTTP(h, auth.NewWAPHomepageState()); !errors.Is(err, ErrSessionStoreDependencies) {
		t.Fatal("missing infrastructure was replaced", err)
	}
	if h.committed || h.ended || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("failed acquisition committed a page")
	}
}

func TestWAPHomepageCompletionDoesNotPublishPartialOutputOrFakeEnd(t *testing.T) {
	for _, loadErr := range []error{auth.ErrWAPUserVisitDALPending, ErrWAPHomepageResponseEnded, errors.New("native failure")} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/wapindex.aspx", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		s := auth.NewWAPHomepageState()
		s.Output = legacy.TextFromString("unfinished page")
		if err := completeHomepageHTTP(h, s, loadErr); err != loadErr {
			t.Fatal("uncommitted failure was swallowed", err)
		}
		if h.committed || h.ended || w.Body.Len() != 0 {
			t.Fatal("partial output escaped after failed Load")
		}
	}
}

func TestWAPHomepageCompletionWritesOnceAfterNormalReturn(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/wapindex.aspx", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPHomepageState()
	s.Output = legacy.TextFromString("<html>page output</html>")
	if err := completeHomepageHTTP(h, s, nil); err != nil {
		t.Fatal(err)
	}
	if err := completeHomepageHTTP(h, s, ErrWAPHomepageResponseEnded); err != nil {
		t.Fatal(err)
	}
	if !h.ended || !h.committed || w.Body.String() != s.Output.String() {
		t.Fatal("final render was duplicated or omitted", w.Body.String())
	}
}
