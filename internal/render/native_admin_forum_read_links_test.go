package render

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	nethtml "golang.org/x/net/html"
	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

// The registered frontend reaches only this controlled read stub, never a real
// detail repository. Returning302 with zero View cannot render private data or
// execute a detail-page counter/write service.
type nativeAdminForumReadRouteShape struct {
	paths   []string
	queries []url.Values
}

func (s *nativeAdminForumReadRouteShape) LoadBookViewPage(_ context.Context, request *http.Request) (frontend.BookViewResult, error) {
	s.paths = append(s.paths, request.URL.Path)
	s.queries = append(s.queries, request.URL.Query())
	return frontend.BookViewResult{Status: http.StatusFound, RedirectURL: frontend.LoginPath + "?siteid=1000"}, nil
}

func TestNativeAdminForumReadTitleUsesActualFrontendRouteAndThreeIDs(t *testing.T) {
	provider := &nativeAdminForumReadRouteShape{}
	detail, err := frontend.NewBookViewFrontend(provider)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := detail.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	getRoutes := map[string]int{}
	for _, route := range router.Routes() {
		if route.Method == http.MethodGet {
			getRoutes[route.Path]++
		}
		if route.Path == "/bbs/book_view.html" || strings.Contains(strings.ToLower(route.Path), ".aspx") {
			t.Fatal("native detail registrar introduced a compatibility alias", route.Path)
		}
	}
	if getRoutes[frontend.BookViewPath] != 1 {
		t.Fatal("actual frontend detail GET was not registered exactly once", getRoutes)
	}
	page := AdminForumPage{
		SiteID: "1000",
		Filter: repository.AdminForumFilter{Status: "active", Page: 1, PageSize: 20},
		List: repository.AdminForumList{
			Posts: []repository.AdminForumPost{{ID: 91, SiteID: 1000, ClassID: 7, Title: "actual native title"}},
			Total: 1, Page: 1, Pages: 1, PageSize: 20,
		},
	}
	root, err := nethtml.Parse(strings.NewReader(NativeAdminForumRead(page)))
	if err != nil {
		t.Fatal(err)
	}
	var titleLinks []*url.URL
	var walk func(*nethtml.Node)
	walk = func(node *nethtml.Node) {
		if node.Type == nethtml.ElementNode && node.Data == "a" {
			for _, attr := range node.Attr {
				if attr.Key != "href" || !strings.HasPrefix(attr.Val, "/bbs/") {
					continue
				}
				u, err := url.Parse(attr.Val)
				if err != nil {
					t.Fatal("invalid forum result title URL", attr.Val, err)
				}
				titleLinks = append(titleLinks, u)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	if len(titleLinks) != 1 {
		t.Fatal("expected one actual result title link", titleLinks)
	}
	u := titleLinks[0]
	if u.Scheme != "" || u.Host != "" || u.Fragment != "" || u.Path != frontend.BookViewPath || getRoutes[u.Path] != 1 {
		t.Fatal("native admin title does not match the actual frontend GET route", u, frontend.BookViewPath, getRoutes)
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 3 {
		t.Fatal("detail title query must contain only its three IDs", u, err)
	}
	for key, value := range map[string]string{"siteid": "1000", "classid": "7", "id": "91"} {
		if len(query[key]) != 1 || query.Get(key) != value {
			t.Fatal("native title changed or duplicated a detail identity", key, query)
		}
	}
	if query.Get("sid") != "" || len(provider.queries) != 0 {
		t.Fatal("renderer/route registration injected SID or prematurely called provider", query, provider.queries)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, u.String(), nil))
	if response.Code != http.StatusFound || response.Header().Get("Location") != frontend.LoginPath+"?siteid=1000" || len(response.Result().Cookies()) != 0 || response.Body.Len() != 0 {
		t.Fatal("actual frontend route failed the controlled zero-View login redirect", response.Code, response.Header(), response.Body.String())
	}
	if len(provider.queries) != 1 || len(provider.paths) != 1 || provider.paths[0] != frontend.BookViewPath || len(provider.queries[0]) != 3 {
		t.Fatal("rendered title did not reach the actual frontend detail provider", provider.paths, provider.queries)
	}
	for key, value := range map[string]string{"siteid": "1000", "classid": "7", "id": "91"} {
		if len(provider.queries[0][key]) != 1 || provider.queries[0].Get(key) != value {
			t.Fatal("actual frontend route changed/duplicated detail identity", key, provider.queries)
		}
	}
	wrong := httptest.NewRecorder()
	router.ServeHTTP(wrong, httptest.NewRequest(http.MethodGet, "/bbs/book_view.html?"+query.Encode(), nil))
	if wrong.Code != http.StatusNotFound || len(provider.queries) != 1 {
		t.Fatal("unregistered pseudo-native alias unexpectedly reached detail provider", wrong.Code, provider.queries)
	}
}
