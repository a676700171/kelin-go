package httpapp

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestRewriteNativeWAPLinkHeaderSearchUsesPinnedCaptureAndPreservesFields(t *testing.T) {
	capture := nativeWAPLinkHeaderSearchCapture(t)
	start := strings.Index(capture, `<a id="search-js"`)
	if start < 0 {
		t.Fatal("fixed source header search anchor missing")
	}
	end := strings.Index(capture[start:], `</a>`)
	if end < 0 {
		t.Fatal("fixed source header search block missing")
	}
	fragment := capture[start : start+end+len(`</a>`)]
	got := rewriteNativeWAPLinkHeaderSearchHTML(legacy.TextFromString(fragment), nativeWAPLinkHeaderSearchWML(), nativeWAPLinkHeaderSearchRoutes()).String()
	for _, want := range []string{
		`<a id="search-js" href="javascript:;" onclick="document.getElementById('search-form').submit();">`,
		`<form id="search-form" name="g" method="get" action="/bbs/book_search.html?siteid=1000&amp;classid=876">`,
		`<input type="hidden" name="siteid" value="1000">`,
		`<input type="hidden" name="classid" value="0">`,
		`<input type="hidden" name="action" value="search">`,
		`<input type="hidden" name="type" value="title">`,
		`<input type="text" name="key" placeholder="请输入关键字">`,
		`</form> <img src="/Template/default/img/search-btn.png"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("native header search lost source markup/field %q: %s", want, got)
		}
	}
	if strings.Contains(got, "/bbs/book_search.aspx") {
		t.Fatalf("legacy form target remains: %s", got)
	}
}

func TestRewriteNativeWAPLinkHeaderSearchPreservesRawActionQueryAndFragment(t *testing.T) {
	for _, input := range []string{
		`<form id="search-form" method="GET" action="/bbs/book_search.aspx?key=a%2Fb&amp;type=title#top" data-keep="x"><input name="key"></form>`,
		`<form id='search-form' method='get' action='https://links.example.test/bbs/book_search.aspx?x=1&amp;y=2#f'><input name='key'></form>`,
	} {
		got := rewriteNativeWAPLinkHeaderSearchHTML(legacy.TextFromString(input), nativeWAPLinkHeaderSearchWML(), nativeWAPLinkHeaderSearchRoutes()).String()
		if strings.Contains(got, "/bbs/book_search.aspx") || !strings.Contains(got, "/bbs/book_search.html?") ||
			!strings.Contains(got, "#") || !strings.Contains(got, "&amp;") || !strings.Contains(got, `data-keep="x"`) && strings.Contains(input, `data-keep="x"`) {
			t.Fatalf("native action did not preserve query/fragment/attributes: %s", got)
		}
		if strings.Contains(input, "a%2Fb") && !strings.Contains(got, "a%2Fb") {
			t.Fatalf("encoded query changed: %s", got)
		}
	}
}

func TestRewriteNativeWAPLinkHeaderSearchRequiresExactSafeUniqueForm(t *testing.T) {
	good := `<div><form id="search-form" method="get" action="/bbs/book_search.aspx?x=1"><input name="key"></form></div>`
	for name, input := range map[string]string{
		"unregistered-owner":        good,
		"post":                      strings.Replace(good, `method="get"`, `method="post"`, 1),
		"missing-explicit-method":   strings.Replace(good, ` method="get"`, ``, 1),
		"duplicate-method":          strings.Replace(good, `method="get"`, `method="get" method="get"`, 1),
		"duplicate-action":          strings.Replace(good, `action="/bbs/book_search.aspx?x=1"`, `action="/bbs/book_search.aspx" action="/bbs/book_search.aspx?x=1"`, 1),
		"duplicate-id":              strings.Replace(good, `id="search-form"`, `id="search-form" id="other"`, 1),
		"two-exact-forms":           good + strings.Replace(good, `x=1`, `x=2`, 1),
		"wrong-form":                strings.Replace(good, `id="search-form"`, `id="other"`, 1),
		"external-host":             strings.Replace(good, `/bbs/book_search.aspx`, `https://other.example.test/bbs/book_search.aspx`, 1),
		"different-port":            strings.Replace(good, `/bbs/book_search.aspx`, `https://links.example.test:444/bbs/book_search.aspx`, 1),
		"protocol-relative":         strings.Replace(good, `/bbs/book_search.aspx`, `//other.example.test/bbs/book_search.aspx`, 1),
		"encoded-path":              strings.Replace(good, `/bbs/book_search.aspx`, `/bbs/%62ook_search.aspx`, 1),
		"other-path":                strings.Replace(good, `/bbs/book_search.aspx`, `/bbs/book_list.aspx`, 1),
		"route-owner-missing":       good,
		"route-owner-post-only":     good,
		"unquoted-action":           `<form id="search-form" method="get" action=/bbs/book_search.aspx><input></form>`,
		"self-closing-form":         `<form id="search-form" method="get" action="/bbs/book_search.aspx"/>`,
		"scheme-only-absolute":      strings.Replace(good, `/bbs/book_search.aspx`, `https:///bbs/book_search.aspx`, 1),
		"ambiguous-form-attributes": strings.Replace(good, `action="/bbs/book_search.aspx?x=1"`, `action="/bbs/book_search.aspx?x=1" novalidate novalidate`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			routes := nativeWAPLinkHeaderSearchRoutes()
			switch name {
			case "unregistered-owner":
				routes = nil
			case "route-owner-missing":
				routes = []gin.RouteInfo{{Method: http.MethodPost, Path: frontend.SearchPath}}
			case "route-owner-post-only":
				routes = []gin.RouteInfo{{Method: http.MethodGet, Path: NativeWAPLinkSearchPath}}
			}
			got := rewriteNativeWAPLinkHeaderSearchHTML(legacy.TextFromString(input), nativeWAPLinkHeaderSearchWML(), routes).String()
			if got != input {
				t.Fatalf("unsafe, ambiguous, non-owner, or non-GET form changed: %s", got)
			}
		})
	}
}

func TestRewriteNativeWAPLinkHeaderSearchLeavesOtherFormsAndMarkupUntouched(t *testing.T) {
	input := `<form id="other" method="get" action="/bbs/book_search.aspx"><input></form>` +
		`<form id="search-form" method="post" action="/bbs/book_search.aspx"><input></form>` +
		`<script>const x = '<form id="search-form" method="get" action="/bbs/book_search.aspx">';</script>`
	got := rewriteNativeWAPLinkHeaderSearchHTML(legacy.TextFromString(input), nativeWAPLinkHeaderSearchWML(), nativeWAPLinkHeaderSearchRoutes()).String()
	if got != input {
		t.Fatalf("unowned form or script changed: %s", got)
	}
}

func TestRewriteNativeWAPLinkHeaderSearchRejectsDuplicateSearchFormIDs(t *testing.T) {
	input := `<form id="search-form" id="search-form" method="get" action="/bbs/book_search.aspx"></form>`
	got := rewriteNativeWAPLinkHeaderSearchHTML(legacy.TextFromString(input), nativeWAPLinkHeaderSearchWML(), nativeWAPLinkHeaderSearchRoutes()).String()
	if got != input {
		t.Fatalf("ambiguous repeated search-form identity changed: %s", got)
	}
}

func nativeWAPLinkHeaderSearchWML() *auth.WAPWMLContext {
	return &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
}

func nativeWAPLinkHeaderSearchRoutes() []gin.RouteInfo {
	return []gin.RouteInfo{{Method: http.MethodGet, Path: frontend.SearchPath}}
}

func nativeWAPLinkHeaderSearchCapture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("testdata/native_member_header_capture_20261116.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(data)) != "10E1BEC418C0C06F282CAB2B6695F38FE74E3562332FA3AF8C0273ACAAB29E67" {
		t.Fatal("fixed header capture changed")
	}
	var capture struct {
		Top string `json:"top"`
	}
	if err := json.Unmarshal(data, &capture); err != nil {
		t.Fatal(err)
	}
	return capture.Top
}
