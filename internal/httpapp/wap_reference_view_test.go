package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type referenceViewDispatchFlow struct {
	bookViewDispatchFlow
	wrapper func(*gin.Context) error
}

func (f referenceViewDispatchFlow) ServeWAPReferenceView(c *gin.Context) error { return f.wrapper(c) }

func TestReferenceViewRoutesShortAndCanonicalWithoutRedirect(t *testing.T) {
	for _, path := range []string{"/bbs-568.html?x=%2b", "/BBS-00568.HTML?x=%2b", "/bbs/view.aspx?id=568", "/BBS/View.ASPX?id=568"} {
		request := httptest.NewRequest("GET", path, nil)
		calls := 0
		flow := referenceViewDispatchFlow{wrapper: func(c *gin.Context) error {
			calls++
			if c.Request != request || c.Request.RequestURI != path {
				t.Fatal("raw request replaced")
			}
			if strings.HasPrefix(strings.ToLower(path), "/bbs-") {
				want := "id=568&x=%2b"
				if strings.Contains(path, "00568") {
					want = "id=00568&x=%2b"
				}
				if c.Request.URL.Path != "/bbs/view.aspx" || c.Request.URL.RawQuery != want {
					t.Fatal(c.Request.URL)
				}
			}
			c.Header("Content-Type", "text/html; charset=utf-8")
			c.Status(http.StatusOK)
			_, err := c.Writer.WriteString("dynamic wrapper")
			return err
		}}
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
		if calls != 1 || w.Code != 200 || w.Body.String() != "dynamic wrapper" || w.Header().Get("Location") != "" {
			t.Fatal(calls, w.Code, w.Body.String())
		}
	}
}

func TestReferenceViewTransferPreservesTransportAndForm(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(method, "/bbs/view.aspx?id=568&x=old", strings.NewReader("id=499&x=form"))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c.Request.RequestURI = "/bbs-568.html?x=old"
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		before, err := h.Values()
		if err != nil {
			t.Fatal(err)
		}
		request, originalURL := c.Request, *c.Request.URL
		calls := 0
		err = transferWAPReferenceView(h, legacy.TextFromString("/bbs/book_view.aspx?siteid=42&classid=73&id=568&x=new"), func(same *WAPHomepageHTTP) error {
			calls++
			values, err := same.Values()
			path, _ := same.Path()
			raw, _ := same.RawURL()
			if same != h || err != nil || !reflect.DeepEqual(values.Form, before.Form) || values.Query.Get("x").String() != "new" || path.String() != "/bbs/view.aspx" || raw.String() != "/bbs-568.html?x=old" || c.Request != request || !reflect.DeepEqual(*c.Request.URL, originalURL) {
				t.Fatal("transfer changed preserved state", values, err)
			}
			return nil
		})
		if err != nil || calls != 1 {
			t.Fatal(calls, err)
		}
	}
}

func TestReferenceViewPOSTAliasPreservesFormAndMissingFlowIsNotBlank200(t *testing.T) {
	for _, path := range []string{"/bbs-568.html?x=old", "/bbs/view.aspx?id=568"} {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader("id=499&siteid=42&classid=73"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		calls := 0
		flow := referenceViewDispatchFlow{wrapper: func(c *gin.Context) error {
			calls++
			v, err := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}).Values()
			if err != nil || v.Form.Get("id").String() != "499" || v.Query.Get("id").String() != "568" || c.Request.Method != "POST" || c.Request.RequestURI != path {
				t.Fatal(v, err)
			}
			return auth.ErrWAPReferenceViewPending
		}}
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
		if calls != 1 || w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal(calls, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("GET", "/bbs-568.html", nil))
	if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestReferenceViewUnknownTemplateStaysPending(t *testing.T) {
	for _, target := range []string{"/custom/book.aspx?id=568", "https://example.invalid/bbs/book_view.aspx", "//example.invalid/bbs/book_view.aspx", "/bbs/%62ook_view.aspx", "/bbs/book_view.aspx#x"} {
		if err := transferWAPReferenceView(nil, legacy.TextFromString(target), func(*WAPHomepageHTTP) error { t.Fatal("unknown target executed"); return nil }); !errors.Is(err, auth.ErrWAPReferenceViewPending) {
			t.Fatal(target, err)
		}
	}
}
