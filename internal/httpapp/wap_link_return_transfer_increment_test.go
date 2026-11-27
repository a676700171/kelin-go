package httpapp

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkReturnTransferIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("same-request-form-query-cookie-response", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		r := httptest.NewRequest("POST", "http://links.example/link/gourl.aspx?id=1000_7&siteid=old", strings.NewReader("siteid=2000&unchanged=one&unchanged=two"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		r.Header.Set("Cookie", "sidlinks=prior; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
		c.Request = r
		// This transport fixture supplies the collection-reader seam. Full
		// live filter/tip binding is verified only by actual homepage HTTP.
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
			return auth.ReadWAPRequestValue(name, auth.WAPRequestValueFromValues(values, auth.WAPRequestValueSteps{
				Lower: legacy.CLRLowerZhCN, Numeric: auth.WAPRequestNumeric,
				ToHtm: func(value legacy.Text) (legacy.Text, error) {
					if value.String() != "2000" {
						return nil, errors.New("unexpected transport fixture value")
					}
					return value, nil
				},
			}))
		}})
		cookie, err := h.responseCookie(x("sidlinks"))
		if err != nil {
			t.Fatal(err)
		}
		if err := cookie.SetValue(x("")); err != nil {
			t.Fatal(err)
		}
		if err := h.Write(x("source-prefix|")); err != nil {
			t.Fatal(err)
		}
		calls := 0
		err = executeLinkReturnTransfer(h, x("/wapindex.aspx?siteid=1000&classid=42"), func() error {
			calls++
			values, err := h.Values()
			if err != nil || values.Query.Get("siteid").String() != "1000" || values.Query.Get("classid").String() != "42" || values.Query.Get("id") != nil || values.Form.Get("unchanged").String() != "one,two" {
				t.Fatal("target collections changed", values, err)
			}
			site, err := h.RequestValue(x("siteid"))
			if err != nil || site.String() != "2000" || c.Request != r || r.URL.RawQuery != "id=1000_7&siteid=old" || r.Header.Get("Cookie") != "sidlinks=prior; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx" {
				t.Fatal("original request/form precedence changed", site, err)
			}
			if err := h.Write(x("target-homepage")); err != nil {
				return err
			}
			return h.Complete()
		})
		if err != nil || calls != 1 || w.Code != 200 || w.Body.String() != "source-prefix|target-homepage" || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "sidlinks=; path=/" {
			t.Fatal("transfer became new request/redirect", calls, w.Code, w.Header(), w.Body.String(), err)
		}
	})
	t.Run("generated-target-domain", func(t *testing.T) {
		for _, target := range []string{"/wapindex.aspx?siteid=0", "/wapindex.aspx?siteid=001000&classid=-2", "/wapindex.aspx?siteid=+1000&classid=42"} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", "/link/gourl.aspx?id=old", nil)
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			if err := executeLinkReturnTransfer(h, x(target), func() error {
				v, err := h.Values()
				want := strings.TrimPrefix(strings.Split(target, "&")[0], "/wapindex.aspx?siteid=")
				want = strings.ReplaceAll(want, "+", " ")
				if err != nil || v.Query.Get("siteid").String() != want {
					t.Fatal("target numeric query normalized", v, err)
				}
				return nil
			}); err != nil {
				t.Fatal(target, err)
			}
		}
		// Negative F sites are covered by the new binding-domain delta, not a
		// replay of this historical CLOSED transport gate.
		for _, target := range []string{"https://other/", "//other/", "/bbs/book_view.aspx?KL_route=1", "/wapindex.aspx?siteid=9223372036854775808", "/wapindex.aspx?siteid=1000&extra=1", "/wapindex.aspx?siteid=1000&classid=42&classid=43", "/wapindex.aspx?siteid=1000#fragment", "/wapindex.aspx?siteid=1+2"} {
			if _, err := linkReturnTransferURL(x(target)); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal("unproven transfer accepted", target, err)
			}
		}
		if _, err := linkReturnTransferURL(nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null target changed", err)
		}
		native, err := linkReturnTransferURL(x("/?siteid=1000&classid=42"), "/")
		if err != nil || native.Path != "/" || native.RawQuery != "siteid=1000&classid=42" {
			t.Fatal("native homepage transfer path was not preserved", native, err)
		}
		if _, err := linkReturnTransferURL(x("/wapindex.aspx?siteid=1000"), "/"); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("configured homepage accepted an old page path", err)
		}
		if _, err := referenceLayoutTransferURL(x("/wapindex.aspx?siteid=1000")); !errors.Is(err, auth.ErrWAPReferencePageModePending) {
			t.Fatal("old forum transfer domain widened", err)
		}
	})
	t.Run("failure-loop-end-boundaries", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/link/gourl.aspx?id=1000_7", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		target := x("/wapindex.aspx?siteid=1000")
		failure := errors.New("target reached native failure")
		if err := executeLinkReturnTransfer(h, target, func() error { return failure }); err != failure {
			t.Fatal("target error swallowed", err)
		}
		if err := executeLinkReturnTransfer(h, target, func() error { t.Fatal("loop executed"); return nil }); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("loop not bounded", err)
		}
		h.ended = true
		if err := executeLinkReturnTransfer(h, target, func() error { t.Fatal("ended target executed"); return nil }); !errors.Is(err, ErrWAPHomepageResponseEnded) {
			t.Fatal("ended request resumed", err)
		}
		if err := executeLinkReturnTransfer(nil, target, func() error { return nil }); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null response changed", err)
		}
		if err := (WAPHomepageRuntime{}).dispatchLinkReturnTransfer(h, failure); err != failure {
			t.Fatal("non-transfer error swallowed", err)
		}
	})
	t.Run("actual-homepage-entry-missing-session", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/link/gourl.aspx?id=1000_7", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		// The unconfigured runtime must reach its real missing prerequisite,
		// not fabricate a successful homepage or invoke another HTTP request.
		err := (WAPHomepageRuntime{}).dispatchLinkReturnTransfer(h, newWAPLinkReturnTransfer(x("/wapindex.aspx?siteid=1000")))
		if !errors.Is(err, ErrSessionStoreDependencies) || w.Header().Get("Location") != "" || w.Body.Len() != 0 || c.Request.URL.Path != "/link/gourl.aspx" {
			t.Fatal("unconfigured homepage fabricated success", w.Code, w.Body.String(), err)
		}
		values, parseErr := h.Values()
		if parseErr != nil || values.Query.Get("siteid").String() != "1000" {
			t.Fatal("real load did not receive target query", values, parseErr)
		}
	})
}
