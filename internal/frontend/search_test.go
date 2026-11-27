package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

type searchServiceFunc func(context.Context, *http.Request) (SearchResult, error)

func (f searchServiceFunc) LoadSearchPage(ctx context.Context, r *http.Request) (SearchResult, error) {
	return f(ctx, r)
}

func fixtureSearchView() SearchView {
	return SearchView{PageContext: PageContext{SiteID: "1000", ClassID: "12", SID: "QA-only", Lang: "0", SiteName: "Search display fixture"}, Outcome: SearchForm}
}

func searchNodeAttr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func searchWalk(n *html.Node, visit func(*html.Node)) {
	visit(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		searchWalk(child, visit)
	}
}

func TestNativeSearchLatestFormContractAndCustomBody(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		for _, custom := range []bool{false, true} {
			for _, sid := range []string{"", `QA&"><script>not-markup</script>`} {
				view := fixtureSearchView()
				view.Lang, view.SID = lang, sid
				if custom {
					view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
				}
				var body bytes.Buffer
				if err := RenderSearch(&body, view); err != nil {
					t.Fatal(err)
				}
				if err := ValidateSearchView(view); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(body.String(), "<script>not-markup") || strings.Contains(body.String(), ".aspx") ||
					strings.Count(body.String(), `data-native-slot="body"`) != 1 || strings.Contains(body.String(), `data-qa-custom="1"`) != custom {
					t.Fatal("search body was lost, duplicated or unescaped")
				}
				doc, err := html.Parse(strings.NewReader(body.String()))
				if err != nil {
					t.Fatal(err)
				}
				forms := 0
				searchWalk(doc, func(n *html.Node) {
					if n.Type != html.ElementNode {
						return
					}
					if n.Data == "form" {
						forms++
						if searchNodeAttr(n, "id") != "form1" || searchNodeAttr(n, "action") != BookListPath || searchNodeAttr(n, "method") != "get" || searchNodeAttr(n, "accept-charset") != "utf-8" {
							t.Fatal("latest GET search target/encoding changed")
						}
						fields, options := map[string][]string{}, []string{}
						searchWalk(n, func(field *html.Node) {
							if field.Type != html.ElementNode {
								return
							}
							if field.Data == "input" || field.Data == "select" {
								if name := searchNodeAttr(field, "name"); name != "" {
									fields[name] = append(fields[name], searchNodeAttr(field, "value"))
								}
							}
							if field.Data == "option" {
								options = append(options, searchNodeAttr(field, "value"))
							}
							if field.Data == "input" && searchNodeAttr(field, "type") == "submit" && searchNodeAttr(field, "name") != "" {
								t.Fatal("submit button added a parameter")
							}
						})
						if len(fields) != 6 || strings.Join(options, ",") != "title,author,pub,days" {
							t.Fatal("latest search fields/options incomplete")
						}
						for name, value := range map[string]string{"key": "", "action": "search", "siteid": "1000", "classid": "12", "sid": sid} {
							if len(fields[name]) != 1 || fields[name][0] != value {
								t.Fatalf("incorrect/duplicate search field %s", name)
							}
						}
					}
					if n.Data == "div" && searchNodeAttr(n, "class") == "bt2" {
						links := 0
						searchWalk(n, func(link *html.Node) {
							if link.Type != html.ElementNode || link.Data != "a" {
								return
							}
							links++
							parsed, err := url.Parse(searchNodeAttr(link, "href"))
							if err != nil || parsed.Path != "/wapindex.html" || parsed.Query().Get("siteid") != "1000" || parsed.Query().Has("sid") {
								t.Fatal("search return link retained a SID or wrong target")
							}
						})
						if links != 2 {
							t.Fatal("search return links incomplete")
						}
					}
				})
				if forms != 1 {
					t.Fatal("search form omitted/duplicated")
				}
			}
		}
	}
}

func TestNativeSearchDeniedSanitizesDefaultAndCustomContext(t *testing.T) {
	view := fixtureSearchView()
	view.Outcome, view.Message = SearchDenied, "PUBLIC DENIAL ONLY"
	view.SID, view.ClassID = "PRIVATE-SID", "PRIVATE-CLASS"
	for _, custom := range []bool{false, true} {
		if custom {
			view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), `<div class="qa-shell"`, `<aside>{{.Page.SID}}{{.Page.ClassID}}</aside><div class="qa-shell"`, 1)}
		}
		var body bytes.Buffer
		if err := RenderSearch(&body, view); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body.String(), "PRIVATE-") || strings.Contains(body.String(), "<form") || !strings.Contains(body.String(), "PUBLIC DENIAL ONLY") {
			t.Fatal("denied search leaked context or displayed a query form")
		}
	}
}

func TestNativeSearchRejectsIncompleteAndInvalidLayout(t *testing.T) {
	for _, change := range []func(*SearchView){
		func(v *SearchView) { v.SiteID = "" },
		func(v *SearchView) { v.ClassID = " " },
		func(v *SearchView) { v.SID = string([]byte{0xff}) },
		func(v *SearchView) { v.Outcome = "UNKNOWN" },
		func(v *SearchView) { v.Outcome, v.Message = SearchDenied, " " },
		func(v *SearchView) { v.Stylesheets = []string{"https://invalid.test/style.css"} },
		func(v *SearchView) { v.CustomLayout = &NativePageLayout{Template: "<html>missing body</html>"} },
		func(v *SearchView) {
			v.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout() + `<a href="/bbs/book_search.aspx">old</a>`}
		},
	} {
		view := fixtureSearchView()
		change(&view)
		if err := ValidateSearchView(view); err == nil {
			t.Fatal("invalid search context/layout accepted")
		}
	}
}

func TestNativeSearchOriginalGetRequestAndNativeRedirect(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodGet, SearchPath+"?siteid=1000&key=%26query&type=days", nil)
	calls := 0
	f, err := NewSearchFrontend(searchServiceFunc(func(ctx context.Context, r *http.Request) (SearchResult, error) {
		calls++
		if r != request || ctx != request.Context() || r.URL.RawQuery != "siteid=1000&key=%26query&type=days" {
			t.Fatal("frontend rewrote or consumed the search request")
		}
		return SearchResult{Status: http.StatusSeeOther, RedirectURL: "/waplogin.html?siteid=1000"}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, request)
	if calls != 1 || w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/waplogin.html?siteid=1000" {
		t.Fatal("native search admission redirect lost")
	}
	for _, path := range []string{BookListPath, "/bbs/book_search.aspx"} {
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound || calls != 1 {
			t.Fatal("search form invented a query service/ASPX alias")
		}
	}
}

func TestNativeSearchFailureAtomicity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, result := range []SearchResult{
		{Status: 200, View: SearchView{PageContext: fixtureSearchView().PageContext, Outcome: SearchDenied, Message: "Denied"}, SetCookies: []string{"sid=test; Path=/"}},
		{Status: 200, View: SearchView{PageContext: fixtureSearchView().PageContext, Outcome: SearchForm, CustomLayout: &NativePageLayout{Template: "invalid"}}, SetCookies: []string{"sid=test; Path=/"}},
		{Status: 200, View: fixtureSearchView(), SetCookies: []string{"sid=test\r\nInjected: header"}},
		{Status: 302, RedirectURL: "/waplogin.aspx", SetCookies: []string{"sid=test; Path=/"}},
		{Status: 302, RedirectURL: "/waplogin.html", View: fixtureSearchView(), SetCookies: []string{"sid=test; Path=/"}},
	} {
		f, err := NewSearchFrontend(searchServiceFunc(func(context.Context, *http.Request) (SearchResult, error) { return result, nil }))
		if err != nil {
			t.Fatal(err)
		}
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, SearchPath, nil))
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" {
			t.Fatal("failed search preflight emitted cookies/redirect/success")
		}
	}
	if _, err := NewSearchFrontend(nil); err == nil {
		t.Fatal("missing search service accepted")
	}
	var absent searchServiceFunc
	if _, err := NewSearchFrontend(absent); err == nil {
		t.Fatal("typed-nil search service accepted")
	}
	f, _ := NewSearchFrontend(searchServiceFunc(func(context.Context, *http.Request) (SearchResult, error) {
		return SearchResult{}, errors.New("private provider failure")
	}))
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, SearchPath, nil))
	if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "private provider failure") {
		t.Fatal("search provider failure was exposed")
	}
}

func TestNativeSearchConcurrentCustomRendering(t *testing.T) {
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			view := fixtureSearchView()
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			var body bytes.Buffer
			if err := RenderSearch(&body, view); err != nil {
				t.Error(err)
			}
			if strings.Count(body.String(), `id="form1"`) != 1 {
				t.Error("search templates leaked between requests")
			}
		}()
	}
	group.Wait()
}
