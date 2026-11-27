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

type albumPublicListDispatchFlow struct {
	PendingLoginFlow
	wrapper, book func(*gin.Context) error
}

func (f albumPublicListDispatchFlow) ServeWAPAlbumPublicList(c *gin.Context) error {
	return f.wrapper(c)
}

func (f albumPublicListDispatchFlow) ServeWAPAlbumBookList(c *gin.Context) error {
	return f.book(c)
}

func TestWAPAlbumPublicListRoutesAndOriginalRewriteTargets(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, tc := range []struct {
			path, effective, prefix string
			wrapper                 bool
		}{
			{"/album/list.aspx", "", "", true},
			{"/ALBUM/List.ASPX", "", "", true},
			{"/album/book_list.aspx", "", "", false},
			{"/ALBUM/Book_List.ASPX", "", "", false},
			{"/albumlist-886.html", "/album/list.aspx", "classid=886", true},
			{"/ALBUMLIST-00886-0002.HTML", "/album/list.aspx", "classid=00886&page=0002", true},
			{"/album/list-1000-886.html", "/album/book_list.aspx", "siteid=1000&classid=886", false},
			{"/ALBUM/LIST-01000-00886-0002.HTML", "/album/book_list.aspx", "siteid=01000&classid=00886&page=0002", false},
		} {
			t.Run(method+tc.path, func(t *testing.T) {
				query := "SITEID=9000&CLASSID=9&page=7&action=search&x=%2526&X=+"
				raw := tc.path + "?" + query
				r := httptest.NewRequest(method, raw, strings.NewReader("siteid=8000&classid=8&page=6&x=form"))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.Header.Set("Cookie", "kept=opaque; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
				originalURL, originalValue := r.URL, *r.URL
				calls := 0
				check := func(wrapper bool) func(*gin.Context) error {
					return func(c *gin.Context) error {
						calls++
						if wrapper != tc.wrapper || c.Request != r || r.Method != method || r.RequestURI != raw || r.Header.Get("Cookie") != "kept=opaque; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx" {
							t.Fatal("wrong original endpoint or replaced transport", wrapper, r)
						}
						wantQuery := query
						if tc.prefix != "" {
							wantQuery = tc.prefix + "&" + query
							if r.URL == originalURL || r.URL.Path != tc.effective {
								t.Fatal("alias did not replace only the effective URL", r.URL)
							}
						} else if r.URL != originalURL {
							t.Fatal("canonical path replaced the URL")
						}
						if r.URL.RawQuery != wantQuery || !reflect.DeepEqual(*originalURL, originalValue) {
							t.Fatal("original query bytes/order/URL object changed", r.URL, originalValue)
						}
						v, err := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}).Values()
						if err != nil || v.Query.Get("x").String() != "%26, " || v.Query.Get("action").String() != "search" {
							t.Fatal("alias decoded or dropped the original query", v, err)
						}
						wantSite, wantClass, wantPage := "9000", "9", "7"
						if strings.Contains(tc.prefix, "siteid=01000") {
							wantSite = "01000,9000"
						} else if strings.Contains(tc.prefix, "siteid=1000") {
							wantSite = "1000,9000"
						}
						if strings.Contains(tc.prefix, "classid=00886") {
							wantClass = "00886,9"
						} else if strings.Contains(tc.prefix, "classid=886") {
							wantClass = "886,9"
						}
						if strings.Contains(tc.prefix, "page=0002") {
							wantPage = "0002,7"
						}
						if v.Query.Get("siteid").String() != wantSite || v.Query.Get("classid").String() != wantClass || v.Query.Get("page").String() != wantPage {
							t.Fatal("rewrite overwrote duplicate selectors", v, wantSite, wantClass, wantPage)
						}
						if method == http.MethodPost && (v.Form.Get("siteid").String() != "8000" || v.Form.Get("classid").String() != "8") {
							t.Fatal("rewrite replaced POST Form", v)
						}
						c.String(http.StatusOK, "public album dispatch")
						return nil
					}
				}
				w := httptest.NewRecorder()
				Router(albumPublicListDispatchFlow{wrapper: check(true), book: check(false)}, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != http.StatusOK || w.Body.String() != "public album dispatch" || w.Header().Get("Location") != "" {
					t.Fatal("list route must dispatch once without redirect", calls, w.Code, w.Body.String())
				}
			})
		}
	}
}

func TestWAPAlbumPublicListAliasesRejectUnqualifiedRequests(t *testing.T) {
	for _, tc := range []struct {
		name    string
		rewrite func(*http.Request) bool
		valid   string
		invalid []string
	}{
		{"public", rewriteAlbumPublicListPseudoStatic, "/albumlist-886-2.html", []string{"/albumlist-.html", "/albumlist--1.html", "/albumlist-1-2-3.html", "/albumlist-1.html/", "/albumlist-1.htm", "/albumlist-%31.html", "/%61lbumlist-1.html", "/albumlist-\uff11.html", "/album/list-1000-886.html", "/album-1.html", "/album/albumlist.aspx"}},
		{"direct", rewriteAlbumBookListPseudoStatic, "/album/list-1000-886-2.html", []string{"/album/list-1.html", "/album/list--1-2.html", "/album/list-1-2-3-4.html", "/album/list-1-2.html/", "/album/list-1-2.htm", "/album/list-%31-2.html", "/album/list-\uff11-2.html", "/albumlist-886.html", "/album-1.html", "/album/book_list.aspx"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range tc.invalid {
				r := httptest.NewRequest(http.MethodGet, path, nil)
				old, value, raw := r.URL, *r.URL, r.RequestURI
				if tc.rewrite(r) || r.URL != old || !reflect.DeepEqual(*r.URL, value) || r.RequestURI != raw {
					t.Fatal("invalid alias mutated request", path, r.URL)
				}
			}
			for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
				r := httptest.NewRequest(method, tc.valid, nil)
				old := r.URL
				if tc.rewrite(r) || r.URL != old {
					t.Fatal("unsupported method rewrote URL", method, r.URL)
				}
			}
			for _, r := range []*http.Request{nil, {}, {Method: http.MethodGet, URL: &url.URL{Path: tc.valid, RawPath: "/encoded"}}} {
				if tc.rewrite(r) {
					t.Fatal("nil or RawPath alias accepted", r)
				}
			}
		})
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		for _, path := range []string{"/album/list.aspx", "/ALBUM/LIST.ASPX", "/album/book_list.aspx", "/ALBUM/BOOK_LIST.ASPX", "/albumlist-886.html", "/album/list-1000-886.html"} {
			calls := 0
			serve := func(*gin.Context) error { calls++; return nil }
			w := httptest.NewRecorder()
			Router(albumPublicListDispatchFlow{wrapper: serve, book: serve}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if calls != 0 || w.Code != http.StatusNotFound {
				t.Fatal("unsupported method dispatched", method, path, calls, w.Code)
			}
		}
	}
}

func TestWAPAlbumPublicListRoutePendingIsNotSuccess(t *testing.T) {
	for _, path := range []string{"/album/list.aspx", "/ALBUM/LIST.ASPX", "/albumlist-886-2.html", "/album/book_list.aspx", "/ALBUM/BOOK_LIST.ASPX", "/album/list-1000-886-2.html"} {
		calls := 0
		serve := func(*gin.Context) error { calls++; return auth.ErrWAPAlbumPublicListPending }
		w := httptest.NewRecorder()
		Router(albumPublicListDispatchFlow{wrapper: serve, book: serve}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if calls != 1 || w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
			t.Fatal(path, calls, w.Code, w.Body.String())
		}
	}
}

func TestWAPAlbumPublicListRoutesRequireTheirCapabilities(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, path := range []string{"/album/list.aspx", "/ALBUM/LIST.ASPX", "/albumlist-886.html", "/album/book_list.aspx", "/ALBUM/BOOK_LIST.ASPX", "/album/list-1000-886.html"} {
			w := httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
				t.Fatal("missing capability must not fabricate a working list", method, path, w.Code, w.Header())
			}
		}
	}
}

func TestWAPAlbumPublicListTransferValidatesTargetBeforeHTTP(t *testing.T) {
	x := legacy.TextFromString
	for _, target := range []legacy.Text{nil, x(""), x("/album/book_list.aspx"), x("album/book_list.aspx?x=1"), x("https://example.invalid/album/book_list.aspx?x=1"), x("//example.invalid/album/book_list.aspx?x=1"), x("/album/list.aspx?x=1"), x("/album/albumlist.aspx?x=1"), x("/album/book_view.aspx?x=1"), x("/album/%62ook_list.aspx?x=1"), x("/album/book_list.aspx/?x=1"), x("/album/book_list.aspx#fragment?x=1"), append(x("/album/book_list.aspx"), 0xd800, '?')} {
		if err := transferWAPAlbumPublicList(nil, target, func(*WAPHomepageHTTP) error { t.Fatal("invalid target executed"); return nil }); !errors.Is(err, auth.ErrWAPAlbumPublicListPending) {
			t.Fatal("target validation must precede HTTP access", target, err)
		}
	}
	if err := transferWAPAlbumPublicList(nil, x("/album/book_list.aspx?"), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("valid target should reach null HTTP owner", err)
	}
}

func TestWAPAlbumPublicListTransferPreservesSessionRawURLAndForm(t *testing.T) {
	x := legacy.TextFromString
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "/album/list.aspx?classid=886&page=2&x=old", strings.NewReader("classid=99&page=8&x=form&empty="))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c.Request.Header.Set("Cookie", "kept=opaque; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
		c.Request.RequestURI = "/albumlist-886-2.html?x=old"
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(v legacy.RequestValues, n legacy.Text) (legacy.Text, error) { return v.RawValue(n.String()), nil }})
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
		r, oldURL, oldValue := c.Request, c.Request.URL, *c.Request.URL
		requestObject, responseObject, cookiesObject := h.request, h.response, h.cookies
		calls := 0
		err = transferWAPAlbumPublicList(h, x("/ALBUM/BOOK_LIST.ASPX?siteid=1000&classid=886&page=3&x=query&empty=query-empty"), func(same *WAPHomepageHTTP) error {
			calls++
			v, e := same.Values()
			currentCookie, ce := same.RequestCookie(x(ASPNETSessionCookieName))
			path, pe := same.Path()
			raw, re := same.RawURL()
			if e != nil || ce != nil || pe != nil || re != nil || same != h || c.Request != r || r.URL != oldURL || !reflect.DeepEqual(*r.URL, oldValue) || !reflect.DeepEqual(v.Form, before.Form) {
				t.Fatal("Transfer replaced transport/Form", v, e, ce, pe, re)
			}
			if same.referenceSession != session || same.request != requestObject || same.response != responseObject || same.cookies != cookiesObject || currentCookie != cookie {
				t.Fatal("Transfer replaced session/cookie object identity")
			}
			if path.String() != "/album/list.aspx" || raw.String() != "/albumlist-886-2.html?x=old" || r.URL.RawQuery != "classid=886&page=2&x=old" || v.Query.Get("page").String() != "3" {
				t.Fatal("Transfer must replace QueryString, not rewrite RawURL", path, raw, r.URL, v)
			}
			wantClass, wantPage, wantX := "886", "3", "query"
			if method == http.MethodPost {
				wantClass, wantPage, wantX = "99", "8", "form"
				if len(v.Form) > 0 && &v.Form[0] != &before.Form[0] {
					t.Fatal("Form backing slice replaced")
				}
			}
			for name, want := range map[string]string{"siteid": "1000", "classid": wantClass, "page": wantPage, "x": wantX, "empty": "query-empty"} {
				got, e := same.RequestValue(x(name))
				if e != nil || got.String() != want {
					t.Fatal("Form priority/empty fallback changed", name, got, want, e)
				}
			}
			return nil
		})
		if err != nil || calls != 1 || w.Body.Len() != 0 || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "" || h.ended {
			t.Fatal("Transfer emitted, redirected or created a session", calls, err, w.Header())
		}
	}
}

func TestWAPAlbumPublicListTransferQueryStringDecoder(t *testing.T) {
	x := legacy.TextFromString
	for _, charset := range []string{"utf-8", "gb2312"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/album/list.aspx?old=1", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestEncoding: charset})
		target := append(x("/album/book_list.aspx?A=1&a=2&empty=&=named&bare&&key=\u4e2d%D6%D0+%2B&encoded=%u4e2d&high=%ud800&punct=a?b#c&literal="), 0xd800, 'X', 0xdc00)
		if err := transferWAPAlbumPublicList(h, target, func(same *WAPHomepageHTTP) error {
			v, e := same.Values()
			wantKey := "\u4e2d\ufffd\ufffd +"
			if charset == "gb2312" {
				wantKey = "\u4e2d\u4e2d +"
			}
			prefix := legacy.Values{{Name: x("A"), Value: x("1")}, {Name: x("a"), Value: x("2")}, {Name: x("empty"), Value: x("")}, {Name: x(""), Value: x("named")}, {Name: nil, Value: x("bare")}, {Name: nil, Value: x("")}}
			if e != nil || len(v.Query) < len(prefix) || !reflect.DeepEqual(v.Query[:len(prefix)], prefix) || v.Query.Get("A").String() != "1,2" || v.Query.Get("old") != nil || v.Query.Get("key").String() != wantKey || v.Query.Get("encoded").String() != "\u4e2d" || v.Query.Get("punct").String() != "a?b#c" {
				t.Fatal("transfer query grouping/CLR decoding", charset, v, e)
			}
			if !slices.Equal(v.Query.Get("high"), legacy.Text{0xfffd}) || !slices.Equal(v.Query.Get("literal"), legacy.Text{0xfffd, 'X', 0xfffd}) {
				t.Fatal("lone surrogate replacement", v)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := transferWAPAlbumPublicList(h, x("/album/book_list.aspx?"), func(same *WAPHomepageHTTP) error {
			v, e := same.Values()
			if e != nil || v.Query != nil {
				t.Fatal("empty query retained old keys", v, e)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPAlbumPublicListResolverAndTransferSelectMethodCollection(t *testing.T) {
	x := legacy.TextFromString
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(method, "/album/list.aspx?siteid=1000&classid=886&action=search&key=a%26b&X=one&x=two&empty=&unnamed&=named", strings.NewReader("siteid=2000&classid=887&action=hot&key=form%2b&X=form&x=two&empty=&unnamed&=posted"))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		target, err := auth.ResolveWAPAlbumPublicList(x(method), auth.WAPAlbumPublicListSteps{
			Collection: func(post bool) (legacy.Values, error) {
				v, e := h.Values()
				if post {
					return v.Form, e
				}
				return v.Query, e
			},
			Lower: legacy.CLRLowerZhCN, URLEncode: favoritesURLEncode,
			Host: func() (legacy.Text, error) { t.Fatal("explicit site must bypass host lookup"); return nil, nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		wantSite, wantClass, wantAction, wantKey, wantX, wantName := "1000", "886", "search", "a&b", "one,two", "named"
		if method == http.MethodPost {
			wantSite, wantClass, wantAction, wantKey, wantX, wantName = "2000", "887", "hot", "form+", "form,two", "posted"
		}
		if err := transferWAPAlbumPublicList(h, target, func(same *WAPHomepageHTTP) error {
			v, e := same.Values()
			want := legacy.Values{{Name: x("siteid"), Value: x(wantSite)}, {Name: x("classid"), Value: x(wantClass)}, {Name: x("action"), Value: x(wantAction)}, {Name: x("key"), Value: x(wantKey)}, {Name: x("X"), Value: x(wantX)}, {Name: x(""), Value: x(wantName)}}
			if e != nil || !reflect.DeepEqual(v.Query, want) {
				t.Fatal("wrapper selected merged fields or changed AllKeys order", target, v, want, e)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPAlbumPublicListTransferFailureKeepsOnlyReachedMutation(t *testing.T) {
	x := legacy.TextFromString
	newHTTP := func(options WAPHomepageHTTPOptions) *WAPHomepageHTTP {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/album/list.aspx?old=1", nil)
		return NewWAPHomepageHTTP(c, options)
	}
	stop := errors.New("target failed")
	h := newHTTP(WAPHomepageHTTPOptions{})
	if err := transferWAPAlbumPublicList(h, x("/album/book_list.aspx?page=3"), func(*WAPHomepageHTTP) error { return stop }); err != stop || h.values.Query.Get("page").String() != "3" {
		t.Fatal("target error reverted Query", err, h.values)
	}
	h = newHTTP(WAPHomepageHTTPOptions{})
	if err := transferWAPAlbumPublicList(h, x("/album/book_list.aspx?page=4"), nil); !errors.Is(err, auth.ErrWAPAlbumPublicListPending) || h.values.Query.Get("page").String() != "4" {
		t.Fatal("missing target checked before Query assignment", err, h.values)
	}
	h = newHTTP(WAPHomepageHTTPOptions{RequestEncoding: "unsupported-charset"})
	if err := transferWAPAlbumPublicList(h, x("/album/book_list.aspx?page=5"), func(*WAPHomepageHTTP) error { t.Fatal("parser failure executed target"); return nil }); !errors.Is(err, ErrWAPHomepageHTTPPending) || h.values.Query != nil {
		t.Fatal("incoming parser failure mutated Query", err, h.values)
	}
}
