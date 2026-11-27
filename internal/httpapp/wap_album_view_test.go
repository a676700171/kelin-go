package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type albumViewDispatchFlow struct {
	PendingLoginFlow
	wrapper, book func(*gin.Context) error
}

func (f albumViewDispatchFlow) ServeWAPAlbumView(c *gin.Context) error {
	return f.wrapper(c)
}

func (f albumViewDispatchFlow) ServeWAPAlbumBookView(c *gin.Context) error {
	return f.book(c)
}

func TestWAPAlbumViewRoutesCanonicalCaseAndShortAlias(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, tc := range []struct {
			path, query string
			alias       bool
		}{
			{"/album/view.aspx", "id=30&ID=31&x=%2526&X=+", false},
			{"/ALBUM/View.ASPX", "id=30&ID=31&x=%2526&X=+", false},
			{"/album-30.html", "ID=31&x=%2526&X=+", true},
			{"/ALBUM-00030.HTML", "ID=31&x=%2526&X=+", true},
		} {
			t.Run(method+tc.path, func(t *testing.T) {
				raw := tc.path + "?" + tc.query
				r := httptest.NewRequest(method, raw, strings.NewReader("id=499&x=form"))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.Header.Set("Cookie", "kept=opaque; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
				originalURL, originalValue, calls := r.URL, *r.URL, 0
				flow := albumViewDispatchFlow{
					book: func(*gin.Context) error { t.Fatal("short alias bypassed Page wrapper"); return nil },
					wrapper: func(c *gin.Context) error {
						calls++
						if c.Request != r || r.RequestURI != raw || r.Method != method || r.Header.Get("Cookie") != "kept=opaque; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx" {
							t.Fatal("router replaced request or cookie", r)
						}
						wantQuery, wantID := tc.query, "30,31"
						if tc.alias {
							id := "30"
							if strings.Contains(tc.path, "00030") {
								id = "00030"
							}
							wantQuery, wantID = "id="+id+"&"+tc.query, id+",31"
							if r.URL == originalURL || r.URL.Path != "/album/view.aspx" {
								t.Fatal("alias must replace only effective URL", r.URL)
							}
						} else if r.URL != originalURL || !reflect.DeepEqual(*r.URL, originalValue) {
							t.Fatal("canonical route changed effective URL", r.URL)
						}
						if r.URL.RawQuery != wantQuery || !reflect.DeepEqual(*originalURL, originalValue) {
							t.Fatal("alias overwrote duplicate keys or old URL object", r.URL)
						}
						v, err := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}).Values()
						if err != nil || v.Query.Get("id").String() != wantID || v.Query.Get("x").String() != "%26, " {
							t.Fatal("original query order/decoding", v, err)
						}
						if method == http.MethodPost && v.Form.Get("id").String() != "499" {
							t.Fatal("rewrite replaced POST Form", v)
						}
						c.String(http.StatusOK, "album wrapper")
						return nil
					},
				}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != http.StatusOK || w.Body.String() != "album wrapper" || w.Header().Get("Location") != "" {
					t.Fatal("wrapper must dispatch once without redirect", calls, w.Code, w.Body.String())
				}
			})
		}
	}
}

func TestWAPAlbumViewAliasRejectsUnqualifiedPathsAndMethods(t *testing.T) {
	for _, path := range []string{"/album-.html", "/album--1.html", "/album-1-2.html", "/album-1.html/", "/album-1.htm", "/album-%31.html", "/%61lbum-1.html", "/album-\uff11.html", "/album/view.aspx?id=1"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		originalURL, originalValue, raw := r.URL, *r.URL, r.RequestURI
		if rewriteAlbumViewPseudoStatic(r) || r.URL != originalURL || !reflect.DeepEqual(*r.URL, originalValue) || r.RequestURI != raw {
			t.Fatal("unqualified alias changed request", path, r.URL)
		}
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		for _, path := range []string{"/album-30.html", "/album/view.aspx", "/ALBUM/VIEW.ASPX"} {
			calls := 0
			serve := func(*gin.Context) error { calls++; return nil }
			r := httptest.NewRequest(method, path, nil)
			originalURL := r.URL
			if rewriteAlbumViewPseudoStatic(r) || r.URL != originalURL {
				t.Fatal("non-GET/POST alias", method, path)
			}
			w := httptest.NewRecorder()
			Router(albumViewDispatchFlow{wrapper: serve, book: serve}, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 0 || w.Code != http.StatusNotFound {
				t.Fatal("unsupported method reached wrapper", method, path, calls, w.Code)
			}
		}
	}
	for _, r := range []*http.Request{nil, {}, {Method: http.MethodGet, URL: &url.URL{Path: "/album-1.html", RawPath: "/album-%31.html"}}} {
		if rewriteAlbumViewPseudoStatic(r) {
			t.Fatal("null/raw-path alias must remain unmatched", r)
		}
	}
}

func TestWAPAlbumViewRouteFailureIsNotBlankSuccess(t *testing.T) {
	for _, path := range []string{"/album/view.aspx?id=30", "/ALBUM/VIEW.ASPX?id=30", "/album-30.html"} {
		calls := 0
		flow := albumViewDispatchFlow{
			wrapper: func(*gin.Context) error { calls++; return auth.ErrWAPAlbumViewPending },
			book:    func(*gin.Context) error { t.Fatal("target bypassed wrapper"); return nil },
		}
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if calls != 1 || w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
			t.Fatal(path, calls, w.Code, w.Body.String())
		}
	}
}

func TestWAPAlbumViewTransferAcceptsOnlyExactTargetPath(t *testing.T) {
	x := legacy.TextFromString
	for _, target := range []legacy.Text{
		nil, x(""), x("/album/book_view.aspx"), x("album/book_view.aspx?id=1"),
		x("https://example.invalid/album/book_view.aspx?id=1"), x("//example.invalid/album/book_view.aspx?id=1"),
		x("/album/view.aspx?id=1"), x("/album-1.html?id=1"), x("/bbs/book_view.aspx?id=1"),
		x("/album/%62ook_view.aspx?id=1"), x("/album/book_view.aspx/?id=1"), x("/album/book_view.aspx#fragment?id=1"),
		x("/album\\book_view.aspx?id=1"), append(x("/album/book_view.aspx"), 0xd800, '?'),
	} {
		if err := transferWAPAlbumView(nil, target, func(*WAPHomepageHTTP) error { t.Fatal("unknown target executed"); return nil }); !errors.Is(err, auth.ErrWAPAlbumViewPending) {
			t.Fatal("target validation must precede HTTP access", target, err)
		}
	}
	if err := transferWAPAlbumView(nil, x("/album/book_view.aspx?"), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("valid target reaches null HTTP boundary", err)
	}
}

func TestWAPAlbumViewTransferPreservesHTTPObjectsAndFormPriority(t *testing.T) {
	x := legacy.TextFromString
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "/album/view.aspx?id=30&x=old", strings.NewReader("id=499&x=form&empty="))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c.Request.Header.Set("Cookie", "kept=opaque; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
		c.Request.RequestURI = "/album-30.html?x=old"
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(v legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
			return v.RawValue(name.String()), nil
		}})
		before, err := h.Values()
		if err != nil {
			t.Fatal(err)
		}
		cookie, err := h.RequestCookie(x(ASPNETSessionCookieName))
		if err != nil || cookie == nil {
			t.Fatal(cookie, err)
		}
		session := &ASPNETSession{id: "same-owner"}
		h.referenceSession = session
		r, originalURL, originalValue := c.Request, c.Request.URL, *c.Request.URL
		requestObject, responseObject, cookiesObject := h.request, h.response, h.cookies
		calls := 0
		err = transferWAPAlbumView(h, x("/ALBUM/BOOK_VIEW.ASPX?siteid=10&classid=20&id=568&x=query&empty=query-empty"), func(same *WAPHomepageHTTP) error {
			calls++
			v, err := same.Values()
			currentCookie, cookieErr := same.RequestCookie(x(ASPNETSessionCookieName))
			path, pathErr := same.Path()
			raw, rawErr := same.RawURL()
			if err != nil || cookieErr != nil || pathErr != nil || rawErr != nil || same != h || c.Request != r || r.URL != originalURL || !reflect.DeepEqual(*r.URL, originalValue) || !reflect.DeepEqual(v.Form, before.Form) {
				t.Fatal("Transfer rebuilt transport or Form", v, err, cookieErr, pathErr, rawErr)
			}
			if same.referenceSession != session || same.request != requestObject || same.response != responseObject || same.cookies != cookiesObject || currentCookie != cookie || r.Header.Get("Cookie") != "kept=opaque; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx" {
				t.Fatal("Transfer replaced session/request/response/cookie identities")
			}
			if path.String() != "/album/view.aspx" || raw.String() != "/album-30.html?x=old" || r.URL.RawQuery != "id=30&x=old" || v.Query.Get("id").String() != "568" {
				t.Fatal("Transfer is QueryString replacement, not URL rewrite", path, raw, r.URL, v)
			}
			wantID, wantX := "568", "query"
			if method == http.MethodPost {
				wantID, wantX = "499", "form"
				if len(v.Form) != 0 && &v.Form[0] != &before.Form[0] {
					t.Fatal("Form slice was reconstructed")
				}
			}
			for name, want := range map[string]string{"id": wantID, "x": wantX, "empty": "query-empty"} {
				got, err := same.RequestValue(x(name))
				if err != nil || got.String() != want {
					t.Fatal("Form-before-Query including empty Form fallback", name, got, want, err)
				}
			}
			return nil
		})
		if err != nil || calls != 1 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" || w.Body.Len() != 0 || h.ended {
			t.Fatal("Transfer itself must not emit, redirect or create a session", calls, err, w.Header())
		}
	}
}

func TestWAPAlbumViewTransferASCIIRepeatedEmptyAndUnnamedKeys(t *testing.T) {
	x := legacy.TextFromString
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/album/view.aspx?old=1", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	target := x("/album/book_view.aspx?A=1&a=2&empty=&=named-empty&bare&&tail")
	want := legacy.Values{
		{Name: x("A"), Value: x("1")}, {Name: x("a"), Value: x("2")},
		{Name: x("empty"), Value: x("")}, {Name: x(""), Value: x("named-empty")},
		{Name: nil, Value: x("bare")}, {Name: nil, Value: x("")}, {Name: nil, Value: x("tail")},
	}
	if err := transferWAPAlbumView(h, target, func(same *WAPHomepageHTTP) error {
		v, err := same.Values()
		if err != nil || !reflect.DeepEqual(v.Query, want) || v.Query.Get("A").String() != "1,2" || v.Query.Get("").String() != "named-empty" || v.Query.Get("old") != nil {
			t.Fatal("ASCII name grouping must retain raw order/empty/null distinction", v, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := transferWAPAlbumView(h, x("/album/book_view.aspx?"), func(same *WAPHomepageHTTP) error {
		v, err := same.Values()
		if err != nil || v.Query != nil {
			t.Fatal("empty target query replaces, rather than retains, old keys", v, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAlbumViewTransferCLRStringPercentAndSurrogateValues(t *testing.T) {
	x := legacy.TextFromString
	for _, charset := range []string{"utf-8", "gb2312"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/album/view.aspx?id=30", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestEncoding: charset})
		target := x("/album/book_view.aspx?key=\u4e2d%D6%D0+%2B&encoded=%u4e2d&high=%ud800&low=%udc00&punct=a?b#c&literal=")
		target = append(target, 0xd800, 'X', 0xdc00)
		err := transferWAPAlbumView(h, target, func(same *WAPHomepageHTTP) error {
			v, err := same.Values()
			want := "\u4e2d\ufffd\ufffd +"
			if charset == "gb2312" {
				want = "\u4e2d\u4e2d +"
			}
			if err != nil || v.Query.Get("key").String() != want || v.Query.Get("encoded").String() != "\u4e2d" || v.Query.Get("punct").String() != "a?b#c" {
				t.Fatal("Transfer string literals versus ContentEncoding percent bytes", charset, v, err)
			}
			for name, want := range map[string]legacy.Text{"high": {0xfffd}, "low": {0xfffd}, "literal": {0xfffd, 'X', 0xfffd}} {
				if !slices.Equal(v.Query.Get(name), want) {
					t.Fatal("CLR decoding replaces lone surrogate units", charset, name, v.Query.Get(name), want)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(charset, err)
		}
	}
}

func TestWAPAlbumViewASCIIWrapperAndTransferKeepMethodCollection(t *testing.T) {
	x := legacy.TextFromString
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(method, "/album/view.aspx?id=30&siteid=10&classid=20&X=one&x=two&empty=&ignored&=named", strings.NewReader("id=40&siteid=11&classid=21&X=form&x=two&empty=&ignored&=posted"))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		numericCalls := 0
		target, body, err := auth.ResolveWAPAlbumView(method, auth.WAPAlbumViewSteps{
			Collection: func() (legacy.Values, error) {
				v, err := h.Values()
				if method == http.MethodPost {
					return v.Form, err
				}
				return v.Query, err
			},
			IsNumeric: func(v legacy.Text) (bool, error) {
				numericCalls++
				if v == nil || len(v) != 0 {
					t.Fatal("original wrapper tests its initial empty id, not a parsed request id", v)
				}
				return false, nil
			},
			NewBook: func() (any, error) { t.Fatal("complete site/class unexpectedly opened BLL"); return nil, nil },
		})
		if err != nil || body != nil || target == nil || numericCalls != 1 {
			t.Fatal(target, body, err, numericCalls)
		}
		wantID, wantSite, wantClass, wantX, wantEmptyName := "30", "10", "20", "one,two", "named"
		if method == http.MethodPost {
			wantID, wantSite, wantClass, wantX, wantEmptyName = "40", "11", "21", "form,two", "posted"
		}
		if err := transferWAPAlbumView(h, target, func(same *WAPHomepageHTTP) error {
			v, err := same.Values()
			want := legacy.Values{
				{Name: x("siteid"), Value: x(wantSite)}, {Name: x("classid"), Value: x(wantClass)},
				{Name: x("id"), Value: x(wantID)}, {Name: x("X"), Value: x(wantX)}, {Name: x(""), Value: x(wantEmptyName)},
			}
			if err != nil || !reflect.DeepEqual(v.Query, want) {
				t.Fatal("ASCII AllKeys grouping, empty suppression and unnamed omission", target, v, want, err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPAlbumViewTransferFailureKeepsReachedMutation(t *testing.T) {
	x := legacy.TextFromString
	newHTTP := func(options WAPHomepageHTTPOptions) *WAPHomepageHTTP {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/album/view.aspx?old=1", nil)
		return NewWAPHomepageHTTP(c, options)
	}
	sentinel := errors.New("target failed")
	h := newHTTP(WAPHomepageHTTPOptions{})
	if err := transferWAPAlbumView(h, x("/album/book_view.aspx?id=30"), func(*WAPHomepageHTTP) error { return sentinel }); !errors.Is(err, sentinel) || h.values.Query.Get("id").String() != "30" {
		t.Fatal("target error must preserve assigned Query", err, h.values)
	}
	h = newHTTP(WAPHomepageHTTPOptions{})
	if err := transferWAPAlbumView(h, x("/album/book_view.aspx?id=31"), nil); !errors.Is(err, auth.ErrWAPAlbumViewPending) || h.values.Query.Get("id").String() != "31" {
		t.Fatal("missing target callback is checked after Query replacement", err, h.values)
	}
	h = newHTTP(WAPHomepageHTTPOptions{RequestEncoding: "unsupported-charset"})
	if err := transferWAPAlbumView(h, x("/album/book_view.aspx?id=32"), func(*WAPHomepageHTTP) error { t.Fatal("bad ContentEncoding reached target"); return nil }); !errors.Is(err, ErrWAPHomepageHTTPPending) || h.values.Query != nil {
		t.Fatal("incoming parser error precedes transfer query assignment", err, h.values)
	}
	h = newHTTP(WAPHomepageHTTPOptions{RequestValue: func(legacy.RequestValues, legacy.Text) (legacy.Text, error) {
		t.Fatal("non-ASCII name comparer must not be treated as qualified")
		return nil, nil
	}})
	if err := transferWAPAlbumView(h, x("/album/book_view.aspx?%u4e2d=value"), func(same *WAPHomepageHTTP) error {
		_, err := same.RequestValue(x("id"))
		return err
	}); !errors.Is(err, ErrWAPHomepageHTTPPending) {
		t.Fatal("Unicode value decoding does not qualify non-ASCII AllKeys/request names", err)
	}
}
