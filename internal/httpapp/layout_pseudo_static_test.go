package httpapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

type layoutPseudoStaticCase struct {
	path, target, query string
}

func layoutPseudoStaticCases() []layoutPseudoStaticCase {
	return []layoutPseudoStaticCase{
		{"/wapindex-1000-910.html", "/wapindex.aspx", "siteid=1000&classid=910"},
		{"/WAPINDEX-1000-910.HTML", "/wapindex.aspx", "siteid=1000&classid=910"},
		{"/WaPIndex-1000-910.HtMl", "/wapindex.aspx", "siteid=1000&classid=910"},
		{"/wapindex-001000-00910.html", "/wapindex.aspx", "siteid=001000&classid=00910"},
		{"/wapindex-0-0.html", "/wapindex.aspx", "siteid=0&classid=0"},
		{"/bbslist-874.html", "/bbs/book_list.aspx", "classid=874"},
		{"/bbslist-874-1.html", "/bbs/book_list.aspx", "classid=874&page=1"},
		{"/BBSLIST-874-1.HTML", "/bbs/book_list.aspx", "classid=874&page=1"},
		{"/BbSList-00874-001.HtMl", "/bbs/book_list.aspx", "classid=00874&page=001"},
		{"/bbslist-0-0.html", "/bbs/book_list.aspx", "classid=0&page=0"},
	}
}

func TestLayoutPseudoStaticRewriteChangesOnlyEffectiveURL(t *testing.T) {
	const rawQuery = "SITEID=9&classid=8&page=7&A=1&a=2&sid=%2bopaque&sid=raw+sid&escaped=%2526%2F&&empty="
	for _, tc := range layoutPseudoStaticCases() {
		t.Run(tc.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tc.path+"?"+rawQuery, strings.NewReader("raw=get&raw=body"))
			request.Host = "layout.invalid:8080"
			request.Header.Add("X-Proof", "one")
			request.Header.Add("X-Proof", "two")
			request.Header.Set("Cookie", "ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
			request.URL.Fragment, request.URL.RawFragment = "part#two", "part%23two"
			request.URL.Scheme, request.URL.Host = "https", "layout.invalid:9443"
			request.URL.ForceQuery = true
			before := *request
			before.Header = request.Header.Clone()
			originalURL := request.URL
			wantURL := *originalURL
			wantURL.Path, wantURL.RawQuery = tc.target, tc.query+"&"+rawQuery
			if !rewriteLayoutPseudoStatic(request) || request.URL == originalURL || !reflect.DeepEqual(*request.URL, wantURL) {
				t.Fatal("effective URL rewrite changed field positions or raw query", request.URL, wantURL)
			}
			after := *request
			after.URL = originalURL
			if !reflect.DeepEqual(before, after) || originalURL.Path != tc.path || originalURL.RawQuery != rawQuery {
				t.Fatal("rewrite mutated the original URL or other request fields")
			}
			input, err := io.ReadAll(request.Body)
			if err != nil || string(input) != "raw=get&raw=body" {
				t.Fatal("rewrite consumed request body", err)
			}
			values, err := legacy.ParseRequestValues(request.URL.RawQuery, nil, "utf-8")
			if err != nil || values.Query.Get("sid").String() != "+opaque,raw sid" || values.Query.Get("a").String() != "1,2" {
				t.Fatal("raw percent/multi-value query changed", values, err)
			}
			base, err := legacy.ParseRequestValues(tc.query, nil, "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			wantSite := "9"
			if site := base.Query.Get("siteid").String(); site != "" {
				wantSite = site + ",9"
			}
			if values.Query.Get("siteid").String() != wantSite || values.Query.Get("classid").String() != base.Query.Get("classid").String()+",8" {
				t.Fatal("path parameters replaced duplicate query values", values)
			}
			wantPage := "7"
			if page := base.Query.Get("page").String(); page != "" {
				wantPage = page + ",7"
			}
			if values.Query.Get("page").String() != wantPage || values.Query.Get("escaped").String() != "%26/" {
				t.Fatal("page or percent bytes changed", values)
			}
		})
	}
}

func TestLayoutPseudoStaticRouterUsesFormalFlowAndPreservesOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range layoutPseudoStaticCases() {
		t.Run(tc.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tc.path, strings.NewReader("unchanged body"))
			request.Header.Set("Cookie", "ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
			request.Header.Add("X-Proof", "one")
			request.Header.Add("X-Proof", "two")
			request.Host = "layout.invalid:8080"
			request.URL.Fragment = "kept-fragment"
			uri, ctx := request.RequestURI, request.Context()
			body := []byte{'l', 'a', 'y', 'o', 'u', 't', 0, 0xff}
			calls := 0
			serve := func(c *gin.Context) error {
				calls++
				input, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != request || c.Request.Context() != ctx || c.Request.RequestURI != uri || c.Request.URL.Path != tc.target || c.Request.URL.RawQuery != tc.query || c.Request.URL.Fragment != "kept-fragment" || c.Request.Host != "layout.invalid:8080" || string(input) != "unchanged body" || !reflect.DeepEqual(c.Request.Header.Values("X-Proof"), []string{"one", "two"}) || c.Request.Header.Get("Cookie") != "ASP.NET_SessionId=abcdefghijklmnopqrstuvwx" {
					t.Fatal("formal flow received changed input", c.Request.URL, err)
				}
				c.Header("Content-Type", "application/octet-stream")
				c.Header("Cache-Control", "private")
				c.Writer.Header().Add("Set-Cookie", "first=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "second=2; path=/")
				c.Status(http.StatusAccepted)
				_, err = c.Writer.Write(body)
				return err
			}
			var flow LoginFlow = homepageAliasLayoutFlow{full: serve, preview: func(context.Context, *http.Request) (Response, error) {
				t.Fatal("pseudo-static layout entered preview")
				return Response{}, nil
			}}
			if tc.target == "/bbs/book_list.aspx" {
				flow = bookListDispatchFlow{serve: serve}
			}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if calls != 1 || w.Code != http.StatusAccepted || !bytes.Equal(w.Body.Bytes(), body) || w.Header().Get("Content-Type") != "application/octet-stream" || w.Header().Get("Cache-Control") != "private" || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), []string{"first=1; path=/", "second=2; path=/"}) || w.Header().Get("Location") != "" || w.Header().Get("X-Kelin-Preview") != "" {
				t.Fatal("formal output was replaced or redirected", calls, w.Code, w.Header(), w.Body.Bytes())
			}
		})
	}
}

func TestLayoutPseudoStaticFailureKeepsCommittedOrPendingResponse(t *testing.T) {
	for _, path := range []string{"/wapindex-1000-910.html", "/bbslist-874-1.html"} {
		for _, committed := range []bool{false, true} {
			name := path + "/pending"
			if committed {
				name = path + "/committed"
			}
			t.Run(name, func(t *testing.T) {
				calls := 0
				serve := func(c *gin.Context) error {
					calls++
					if committed {
						c.Status(http.StatusOK)
						c.Header("Cache-Control", "private")
						c.Writer.Header().Add("Set-Cookie", "reached=1; path=/")
						_, _ = c.Writer.WriteString("reached original flow")
						c.Writer.Flush()
					}
					return errors.New("controlled pseudo-static failure")
				}
				var flow LoginFlow = homepageDispatchFlow{full: serve, preview: func(context.Context, *http.Request) (Response, error) {
					t.Fatal("failure fell back to preview")
					return Response{}, nil
				}}
				if strings.HasPrefix(path, "/bbslist-") {
					flow = bookListDispatchFlow{serve: serve}
				}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if calls != 1 || w.Header().Get("Location") != "" || w.Header().Get("X-Kelin-Preview") != "" {
					t.Fatal("failure changed flow or redirected", calls, w.Header())
				}
				if committed {
					if w.Code != http.StatusOK || w.Body.String() != "reached original flow" || w.Header().Get("Cache-Control") != "private" || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), []string{"reached=1; path=/"}) {
						t.Fatal("committed output was replaced", w.Code, w.Header(), w.Body.String())
					}
				} else if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || len(w.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("pending flow invented output", w.Code, w.Header(), w.Body.String())
				}
			})
		}
	}
}

func TestLayoutPseudoStaticRejectsNonGETWithoutRewriting(t *testing.T) {
	for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
		t.Run(method, func(t *testing.T) {
			for _, path := range []string{"/wapindex-1000-910.html", "/bbslist-874.html", "/bbslist-874-1.html"} {
				request := httptest.NewRequest(method, path+"?sid=%2bopaque", strings.NewReader("original body"))
				before, originalURL := *request.URL, request.URL
				flow := bookListDispatchFlow{serve: func(*gin.Context) error { t.Fatal("unsupported method reached formal flow"); return nil }}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
				if w.Code != http.StatusNotFound || request.URL != originalURL || !reflect.DeepEqual(*request.URL, before) || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("unsupported method changed URL or dispatched", method, path, w.Code, request.URL)
				}
			}
		})
	}
}

func TestLayoutPseudoStaticRejectsMalformedEscapedAndOtherAliases(t *testing.T) {
	for _, path := range []string{
		"/wapindex-1000.html", "/wapindex-1000-910-1.html", "/wapindex-1000-.html", "/wapindex--1-910.html",
		"/wapindex-1-2.htm", "/wapindex-1-2Xhtml", "/wapindex-1-2.html/", "/prefix/wapindex-1000-910.html",
		"/%77apindex-1000-910.html", "/wapindex-1000-910%2Ehtml", "/bbslist-874-1-2.html", "/bbslist--1.html",
		"/bbslist-874-.html", "/bbs/list.aspx", "/waplogin-1000-910.html", "/articlelist-874-1.html",
		"/BBS/bbslist-874-1.html", "/bbslist-874%2D1.html",
	} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path+"?sid=%2bopaque", nil)
			before, originalURL, uri := *request.URL, request.URL, request.RequestURI
			flow := bookListDispatchFlow{serve: func(*gin.Context) error { t.Fatal("unknown path entered formal flow"); return nil }}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if w.Code != http.StatusNotFound || request.URL != originalURL || !reflect.DeepEqual(*request.URL, before) || request.RequestURI != uri || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("unknown path was rewritten or dispatched", path, w.Code, request.URL)
			}
		})
	}
}

func TestLayoutPseudoStaticMissingFlowFailsClosedWithoutPreview(t *testing.T) {
	for _, path := range []string{"/wapindex-1000-910.html", "/bbslist-874.html", "/bbslist-874-1.html"} {
		t.Run(path, func(t *testing.T) {
			flow := fakeHomepagePreviewFlow{serve: func(context.Context, *http.Request) (Response, error) {
				t.Fatal("missing formal flow used preview")
				return Response{}, nil
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" || w.Header().Get("X-Kelin-Preview") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("missing formal flow invented a layout", path, w.Code, w.Header(), w.Body.String())
			}
		})
	}
}

func TestLayoutPseudoStaticDoesNotRewriteCanonicalASPX(t *testing.T) {
	for _, path := range []string{"/wapindex.aspx", "/WAPINDEX.ASPX", "/bbs/book_list.aspx", "/BBS/BOOK_LIST.ASPX"} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path+"?siteid=1000&classid=874&page=1&sid=%2bopaque", nil)
			before, originalURL, uri := *request.URL, request.URL, request.RequestURI
			if rewriteLayoutPseudoStatic(request) {
				t.Fatal("canonical URL entered pseudo-static rewrite")
			}
			calls := 0
			serve := func(c *gin.Context) error {
				calls++
				if c.Request != request || request.URL != originalURL || !reflect.DeepEqual(*request.URL, before) || request.RequestURI != uri {
					t.Fatal("canonical dispatch rewrote input")
				}
				c.Status(http.StatusNoContent)
				c.Writer.WriteHeaderNow()
				return nil
			}
			var flow LoginFlow = homepageDispatchFlow{full: serve}
			if strings.HasPrefix(strings.ToLower(path), "/bbs/") {
				flow = bookListDispatchFlow{serve: serve}
			}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if calls != 1 || w.Code != http.StatusNoContent || w.Header().Get("Location") != "" {
				t.Fatal("canonical formal dispatch changed", calls, w.Code)
			}
		})
	}
}

func TestLayoutPseudoStaticRejectsIncompleteRequests(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request *http.Request
	}{
		{"nil-request", nil},
		{"nil-url", &http.Request{Method: http.MethodGet}},
		{"empty-method", &http.Request{URL: httptest.NewRequest(http.MethodGet, "/wapindex-1000-910.html", nil).URL}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rewriteLayoutPseudoStatic(tc.request) {
				t.Fatal("incomplete request was rewritten")
			}
		})
	}
}
