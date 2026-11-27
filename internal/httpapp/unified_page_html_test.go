package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
	"kelin-go/internal/staticassets"
)

const unifiedTestPage = `<html lang="zh"><head><meta http-equiv="refresh" content="2;url=/old?sid=token"/><title>Old</title></head><body class="original"><form name="f" action="/waplogin.aspx" method="post"><input type="hidden" name="sid" value="token"/><input name="logname"/><input name="logpass" type="password"/><button name="submit" value="Login">Login</button></form><a href="/myfile.aspx?sid=token">My file</a></body></html>`

func removeUnifiedStyle(body []byte) []byte {
	v := bytes.Replace(body, []byte(` data-kelin-unified="1"`), nil, 1)
	return bytes.Replace(v, []byte(`<link rel="stylesheet" id="kelin-unified-style" href="`+unifiedPageCSS+`"/>`+"\n"), nil, 1)
}

func TestUnifiedPageHTMLAddsOnlyPresentationTokens(t *testing.T) {
	for _, source := range []string{
		unifiedTestPage,
		strings.ReplaceAll(strings.ReplaceAll(unifiedTestPage, "html", "HTML"), "head", "HEAD"),
		strings.Replace(unifiedTestPage, "<title>", `<!-- </head><html> --><script>var x="</head><html><body>";</script><title>`, 1),
		strings.Replace(unifiedTestPage, "<title>", `<style>p:after{content:"</head>"}</style><title>`, 1),
		strings.Replace(unifiedTestPage, "Old", "\u767b\u5f55\U0001f600\xff", 1),
		`<html><title>Original missing-record tip</title><body>No record.<br/><a href="/">Home</a></body></html>`,
	} {
		raw := []byte(source)
		copy := bytes.Clone(raw)
		got := decorateUnifiedHTTPBody(raw, 200, http.Header{"Content-Type": {"text/html; charset=utf-8"}})
		if bytes.Equal(got, raw) || !bytes.Equal(removeUnifiedStyle(got), raw) || !bytes.Equal(raw, copy) || bytes.Count(got, []byte(`id="kelin-unified-style"`)) != 1 {
			t.Fatal("decoration rewrote original HTML or modified its input", string(got))
		}
		if twice := decorateUnifiedHTTPBody(got, 200, nil); !bytes.Equal(twice, got) {
			t.Fatal("decoration is not idempotent")
		}
	}
}

func TestUnifiedPageHTMLSkipsNonPageResponses(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		status       int
		header       http.Header
	}{
		{"plain", unifiedTestPage, 200, http.Header{"Content-Type": {"text/plain"}}},
		{"WML", `<wml><card><p>old</p></card></wml>`, 200, nil},
		{"fragment", `<div><form action="/old">old</form></div>`, 200, nil},
		{"number", "1", 200, nil},
		{"json", `{"html":"` + unifiedTestPage + `"}`, 200, http.Header{"Content-Type": {"application/json"}}},
		{"redirect", unifiedTestPage, 302, nil},
		{"location", unifiedTestPage, 200, http.Header{"Location": {"/next"}}},
		{"error", unifiedTestPage, 500, nil},
		{"download", unifiedTestPage, 200, http.Header{"Content-Disposition": {"attachment; filename=page.html"}}},
		{"compressed", unifiedTestPage, 200, http.Header{"Content-Encoding": {"gzip"}}},
		{"incomplete", `<html><head></head><body>`, 200, nil},
		{"no-head-start", strings.Replace(unifiedTestPage, "<head>", "", 1), 200, nil},
		{"no-head-end", strings.Replace(unifiedTestPage, "</head>", "", 1), 200, nil},
		{"two-bodies", strings.Replace(unifiedTestPage, "</body>", "<body></body>", 1), 200, nil},
		{"frameset", `<html><head></head><frameset><frame src="/admin/left.aspx"/><noframes><body>text</body></noframes></frameset></html>`, 200, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(tc.source)
			if got := decorateUnifiedHTTPBody(body, tc.status, tc.header); !bytes.Equal(got, body) {
				t.Fatal("non-page response changed", string(got))
			}
		})
	}
}

func TestUnifiedPageHTMLKeepsExistingStylesheetOnce(t *testing.T) {
	for _, link := range []string{`<link rel="stylesheet" href="` + unifiedPageCSS + `"/>`, `<LINK REL="STYLESHEET" HREF="/template/UNIFIED/kelin-compat.css?v=existing">`} {
		source := []byte(strings.Replace(unifiedTestPage, "</head>", link+"</head>", 1))
		got := decorateUnifiedHTTPBody(source, 200, nil)
		if !bytes.Equal(bytes.Replace(got, []byte(` data-kelin-unified="1"`), nil, 1), source) {
			t.Fatal("existing stylesheet duplicated or rewritten", string(got))
		}
	}
}

func TestUnifiedPageHTMLImplicitHeadKeepsExistingStyleAndEnd(t *testing.T) {
	page := `<html><title>Missing</title><link rel="stylesheet" href="` + unifiedPageCSS + `"/><body>Original tip</body></html>`
	got := decorateUnifiedHTTPBody([]byte(page), 200, nil)
	if string(bytes.Replace(got, []byte(` data-kelin-unified="1"`), nil, 1)) != page {
		t.Fatal("implicit head duplicated an existing stylesheet")
	}
	for _, enabled := range []bool{false, true} {
		h, w := homepageHTTPForTest(httptest.NewRequest("GET", "/bbs-0.html", nil), WAPHomepageHTTPOptions{UnifiedPageStyle: enabled})
		if err := h.Write(legacy.TextFromString(page)); err != nil {
			t.Fatal(err)
		}
		if err := h.End(); !errors.Is(err, ErrWAPHomepageResponseEnded) {
			t.Fatal(err)
		}
		want := page
		if enabled {
			want = string(got)
		}
		if w.Body.String() != want || w.Code != 200 {
			t.Fatal("implicit head End changed the original response")
		}
	}
}

func TestUnifiedPageHTTPFinalClearAndEndKeepOldTransport(t *testing.T) {
	for _, ending := range []string{"complete", "end", "clear-end"} {
		t.Run(ending, func(t *testing.T) {
			h, w := homepageHTTPForTest(httptest.NewRequest("GET", "/waplogin.aspx", nil), WAPHomepageHTTPOptions{UnifiedPageStyle: true})
			h.context.Writer.Header().Add("Set-Cookie", "existing=1; Path=/")
			if ending == "clear-end" {
				if err := h.Write(legacy.TextFromString("DISCARDED")); err != nil {
					t.Fatal(err)
				}
				if err := h.Clear(); err != nil {
					t.Fatal(err)
				}
			}
			if err := h.Write(legacy.TextFromString(unifiedTestPage)); err != nil {
				t.Fatal(err)
			}
			var err error
			if ending == "complete" {
				err = h.Complete()
			} else {
				err = h.End()
			}
			if ending == "complete" && err != nil || ending != "complete" && !errors.Is(err, ErrWAPHomepageResponseEnded) {
				t.Fatal(err)
			}
			if !bytes.Equal(removeUnifiedStyle(w.Body.Bytes()), []byte(unifiedTestPage)) || strings.Contains(w.Body.String(), "DISCARDED") || w.Code != 200 || w.Header().Get("Set-Cookie") != "existing=1; Path=/" || !h.ended {
				t.Fatal("styled Complete/End changed original output or headers")
			}
		})
	}
}

func TestUnifiedPageHTTPNeverRestylesFlushedOutput(t *testing.T) {
	for _, first := range []string{"", "prefix", unifiedTestPage} {
		h, w := homepageHTTPForTest(httptest.NewRequest("GET", "/myfile.aspx", nil), WAPHomepageHTTPOptions{UnifiedPageStyle: true})
		if err := h.Write(legacy.TextFromString(first)); err != nil {
			t.Fatal(err)
		}
		if err := h.Flush(); err != nil {
			t.Fatal(err)
		}
		if err := h.Clear(); err != nil {
			t.Fatal(err)
		}
		if err := h.Write(legacy.TextFromString(unifiedTestPage)); err != nil {
			t.Fatal(err)
		}
		if err := h.Complete(); err != nil {
			t.Fatal(err)
		}
		if w.Body.String() != first+unifiedTestPage {
			t.Fatal("Flush semantics changed", w.Body.String())
		}
	}
	h, w := homepageHTTPForTest(httptest.NewRequest("GET", "/waplogin.aspx", nil), WAPHomepageHTTPOptions{})
	_ = h.Write(legacy.TextFromString(unifiedTestPage))
	if err := h.Complete(); err != nil || w.Body.String() != unifiedTestPage {
		t.Fatal("default transport changed", err)
	}
}

func TestUnifiedPageResponsePreservesHeaderOwnerAndSkipsHEAD(t *testing.T) {
	r := Response{Status: 200, Header: http.Header{"Content-Type": {"text/html"}, "Content-Length": {"1"}, "Set-Cookie": {"a=1", "b=2"}}, Body: []byte(unifiedTestPage)}
	before := r.Header.Clone()
	got := unifiedPageResponse(httptest.NewRequest("GET", "/wapreg.aspx", nil), r, true)
	if got.Header.Get("Content-Length") != "" || !reflect.DeepEqual(got.Header.Values("Set-Cookie"), r.Header.Values("Set-Cookie")) || !reflect.DeepEqual(r.Header, before) || !bytes.Equal(removeUnifiedStyle(got.Body), r.Body) {
		t.Fatal("response header/body owner changed")
	}
	for _, method := range []string{"HEAD", "PUT", "DELETE"} {
		if got := unifiedPageResponse(httptest.NewRequest(method, "/wapreg.aspx", nil), r, true); !reflect.DeepEqual(got, r) {
			t.Fatal("unqualified method changed", method)
		}
	}
}

type unifiedRouterFlow struct{ enabled bool }

func (f unifiedRouterFlow) UnifiedPageStyleEnabled() bool { return f.enabled }
func (f unifiedRouterFlow) ServeLogin(context.Context, *http.Request, LoginKind) (Response, error) {
	return Response{Status: 200, Header: http.Header{"Content-Type": {"text/html"}, "Set-Cookie": {"first=1", "second=2"}}, Body: []byte(unifiedTestPage)}, nil
}
func (f unifiedRouterFlow) ServeRegistration(ctx context.Context, r *http.Request) (Response, error) {
	return f.ServeLogin(ctx, r, WAPLogin)
}
func (f unifiedRouterFlow) ServeAdminCaptcha(context.Context, *http.Request) (Response, error) {
	return Response{Status: 200, Header: http.Header{"Content-Type": {"image/png"}}, Body: []byte("PNG-original")}, nil
}

func TestUnifiedPageRouterDirectResponsesAndPublicAsset(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		f := unifiedRouterFlow{enabled: enabled}
		router := Router(f, nil, f)
		for _, path := range []string{"/admin/login.aspx", "/waplogin.aspx", "/wapreg.aspx"} {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			want := []byte(unifiedTestPage)
			if enabled {
				want = decorateUnifiedHTTPBody(want, 200, nil)
			}
			if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), want) || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), []string{"first=1", "second=2"}) {
				t.Fatal("direct response path changed", path, enabled, w.Code)
			}
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/admin/creatimage.aspx", nil))
		if w.Body.String() != "PNG-original" || w.Header().Get("Content-Type") != "image/png" {
			t.Fatal("binary response styled")
		}
		w = httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", unifiedPageCSS, nil))
		css, contentType, found := staticassets.Read("/Template/unified/kelin-compat.css")
		if !found || w.Code != 200 || !bytes.Equal(css, w.Body.Bytes()) || !strings.HasPrefix(contentType, "text/css") || !bytes.Contains(css, []byte("html[data-kelin-unified]")) {
			t.Fatal("common stylesheet not served from embedded source", w.Code)
		}
	}
}
