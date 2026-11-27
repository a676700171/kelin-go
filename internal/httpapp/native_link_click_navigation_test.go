package httpapp

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func TestNativeLinkNavigationIndexSearchAndReturnTargets(t *testing.T) {
	x := legacy.TextFromString
	paths := auth.WAPLinkPagePaths{List: NativeWAPLinkListPath, Search: NativeWAPLinkSearchPath, Home: "/"}
	module := &NativeWAPLinkFrontend{runtime: WAPHomepageRuntime{LegacyFlow: LegacyFlow{WAPLinkPaths: paths}}}
	router := gin.New()
	home := NativeHomepageService{LinkIndexRegistered: module.IndexRegistered}
	page := frontend.PageContext{SiteID: "1000", ClassID: "8", SID: "private-session"}
	if got, _, err := home.moduleTarget("link/index.aspx", page); err == nil || got != "" {
		t.Fatal("unregistered friend-link column became active", got, err)
	}
	if err := module.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	entry, external, err := home.moduleTarget("link/index.aspx", page)
	if err != nil || external != "" || entry != NativeWAPLinkIndexPath+"?classid=8&siteid=1000" {
		t.Fatal("registered column entry or original session omission differed", entry, external, err)
	}
	has := func(method, path string) bool {
		for _, route := range router.Routes() {
			if route.Method == method && route.Path == path {
				return true
			}
		}
		return false
	}
	index := httptest.NewRecorder()
	router.ServeHTTP(index, httptest.NewRequest(http.MethodGet, entry, nil))
	loc, err := url.Parse(index.Header().Get("Location"))
	if err != nil || index.Code != http.StatusFound || !has(http.MethodGet, loc.Path) || loc.Path != paths.List ||
		loc.Query().Encode() != "action=class&classid=8&go=first&sid=&siteid=1000" || !has(http.MethodGet, paths.Search) {
		t.Fatal("column entry failed to dispatch to the registered list", index.Code, loc, err)
	}
	for _, wrapper := range []string{"", "<main>[view]</main>"} {
		state := auth.NewWAPLinkSearchState()
		state.SiteID, state.ClassID, state.SID, state.Ver = x("1000"), x("8"), x("abc"), x("2")
		state.WML, state.LinkPaths = &auth.WAPWMLContext{}, paths
		var out bytes.Buffer
		cfg := render.WAPLinkSearchRenderSteps{Latest: true, WAPMobileAdminRenderSteps: render.WAPMobileAdminRenderSteps{
			WAPBookLockRenderSteps: render.WAPBookLockRenderSteps{
				Top:   func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil },
				Down:  func(*auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil },
				WEB:   func(legacy.Text) (legacy.Text, error) { return x(wrapper), nil },
				Clear: func() error { out.Reset(); return nil }, End: func() error { return nil },
				Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil },
				Write:   func(v legacy.Text) error { out.WriteString(v.String()); return nil },
			},
		}}
		ended, err := render.RenderWAPLinkSearch(state, cfg)
		if err != nil || ended != (wrapper != "") {
			t.Fatal("render", ended, err)
		}
		root, err := html.Parse(strings.NewReader(out.String()))
		if err != nil {
			t.Fatal(err)
		}
		attr := func(n *html.Node, key string) string {
			for _, a := range n.Attr {
				if a.Key == key {
					return a.Val
				}
			}
			return ""
		}
		var links []string
		var action, method string
		values := url.Values{}
		var selectType bool
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				switch n.Data {
				case "form":
					action, method = attr(n, "action"), strings.ToUpper(attr(n, "method"))
				case "select":
					selectType = attr(n, "name") == "type"
				case "input":
					if name := attr(n, "name"); name != "" {
						values.Add(name, attr(n, "value"))
					}
				case "a":
					links = append(links, attr(n, "href"))
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(root)
		if len(links) != 2 || links[0] != "/?siteid=1000&classid=8" || links[1] != "/?siteid=1000" || !has(method, action) || action != loc.Path || method != "GET" ||
			!selectType || values.Encode() != "action=search&classid=8&key=&sid=abc&siteid=1000" ||
			!strings.Contains(out.String(), "站长昵称") || !strings.Contains(out.String(), "<div class=\"btBox\"><div class=\"bt2\">") {
			t.Fatalf("bad search control (wrapper=%q): targets=%v %s %s %v", wrapper, links, method, action, values)
		}
	}
}
