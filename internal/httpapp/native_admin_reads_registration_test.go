package httpapp

import (
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	nethtml "golang.org/x/net/html"
	"kelin-go/internal/legacy"
)

// Future promotion prerequisite: NativeAdminSiteDependencies.Reads is optional,
// validates its dependencies/shared Session, and joins the single site registrar
// preflight map. No second server or separate read registrar is used below.
func nativeAdminReadsRegistrationFixture(t *testing.T) (NativeAdminSiteDependencies, *nativeAdminReadsFixture, *ASPNETSession) {
	return nativeAdminReadsRegistrationFixtureRole(t, "01")
}

func nativeAdminReadsRegistrationFixtureRole(t *testing.T, role string) (NativeAdminSiteDependencies, *nativeAdminReadsFixture, *ASPNETSession) {
	t.Helper()
	reads, _, data, accounts, session := nativeAdminReadsTestFixture(t, role)
	_, _, defaults, _ := newNativeDefaultsController(t, "67", false)
	return NativeAdminSiteDependencies{
		Sessions: reads.dependencies.Sessions, Accounts: accounts, Menus: accounts,
		Defaults: defaults, Settings: reads.dependencies.Settings,
		Matching: reads.dependencies.Matching, Now: reads.dependencies.Now,
		OfficialDomain: "fixture.test", Reads: reads,
	}, data, session
}

func TestNativeAdminReadsSiteMenusOnlyExposeWiredRoleRoutes(t *testing.T) {
	for _, role := range []string{"00", "01", "04", "03"} {
		t.Run(role, func(t *testing.T) {
			d, data, session := nativeAdminReadsRegistrationFixtureRole(t, role)
			accounts := d.Accounts.(*nativeAdminSiteAccountsFixture)
			defaults := d.Defaults.(*nativeDefaultsControllerFixture)
			beforeAccountEvents := slices.Clone(accounts.events)
			beforeDefaults := slices.Clone(defaults.trace)
			site, err := NewNativeAdminSite(d)
			if err != nil {
				t.Fatal(err)
			}
			router := gin.New()
			if err := site.RegisterNativeRoutes(router); err != nil {
				t.Fatal(err)
			}
			registered := map[string]bool{}
			for _, route := range router.Routes() {
				registered[route.Path] = true
			}
			allowed := map[string]bool{"/admin/index.html": true, "/admin/logout.html": true, "/admin/welcome.html": true}
			if role == "00" || role == "01" {
				for _, path := range []string{"/admin/sitebasetree.html", "/admin/settingstip.html", "/admin/sitedefaults.html", "/admin/usermanage.html", "/admin/forum.html"} {
					allowed[path] = true
				}
			} else if role == "04" {
				allowed["/admin/forum.html"] = true
			}
			available := map[string]bool{}
			for _, path := range site.nativeAdminShellAvailablePaths(role) {
				if !registered[path] {
					t.Fatal("role availability included an unregistered route", role, path)
				}
				available[path] = true
			}
			if !reflect.DeepEqual(available, allowed) {
				t.Fatal("registered role availability changed", role, available, allowed)
			}
			left := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/left.html", session, false))
			index := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/index.html", session, false))
			if left.Code != http.StatusOK || index.Code != http.StatusOK || len(data.events) != 0 ||
				!reflect.DeepEqual(accounts.events, beforeAccountEvents) || !reflect.DeepEqual(defaults.trace, beforeDefaults) ||
				len(left.Result().Cookies()) != 0 || len(index.Result().Cookies()) != 0 {
				t.Fatal("navigation queried private providers or mutated business state", left.Code, index.Code, data.events)
			}
			links, superGroup := map[string]int{}, false
			nativeAdminReadTestWalk(nativeAdminReadTestHTML(t, left.Body.String()), func(n *nethtml.Node) {
				if n.Type != nethtml.ElementNode {
					return
				}
				if nativeAdminReadTestAttr(n, "id") == "sysadmins" {
					superGroup = true
				}
				if n.Data != "a" {
					return
				}
				u, err := url.Parse(nativeAdminReadTestAttr(n, "href"))
				if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.RawPath != "" || u.Opaque != "" ||
					!registered[u.Path] || !allowed[u.Path] || nativeAdminReadTestAttr(n, "target") != "main" ||
					nativeAdminReadTestAttr(n, "aria-disabled") != "" || nativeAdminReadTestAttr(n, "data-pending") != "" {
					t.Fatal("original menu activated an unregistered/role-denied route", role, nativeAdminReadTestAttr(n, "href"), err)
				}
				if u.Path == "/admin/usermanage.html" {
					if u.RawQuery != "" && (role != "00" || (u.RawQuery != "DropDownList1=1" && u.RawQuery != "DropDownList2=00_01")) {
						t.Fatal("original superadmin query link broadened scope", role, u.RawQuery)
					}
				} else if u.RawQuery != "" {
					t.Fatal("original menu introduced an unqualified query", role, u.String())
				}
				links[u.Path]++
			})
			wantLinks := map[string]int{}
			if role == "00" || role == "01" {
				wantLinks["/admin/sitebasetree.html"] = 1
				wantLinks["/admin/usermanage.html"] = 1
				if role == "00" {
					wantLinks["/admin/usermanage.html"] = 3
				}
			}
			if !reflect.DeepEqual(links, wantLinks) || superGroup != (role == "00") {
				t.Fatal("original menu hierarchy/superadmin visibility changed", role, links, wantLinks, superGroup)
			}
			// Original settings start at their tree, not a new defaults shortcut.
			main := "/admin/welcome.html"
			if role == "04" {
				main = "/admin/forum.html"
			}
			frames, mainFrames := 0, 0
			nativeAdminReadTestWalk(nativeAdminReadTestHTML(t, index.Body.String()), func(n *nethtml.Node) {
				if n.Type != nethtml.ElementNode || n.Data != "frame" {
					return
				}
				u, err := url.Parse(nativeAdminReadTestAttr(n, "src"))
				if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.RawPath != "" || u.Opaque != "" || u.RawQuery != "" || !registered[u.Path] {
					t.Fatal("main shell activated an unregistered/non-native frame", role, err)
				}
				frames++
				if nativeAdminReadTestAttr(n, "name") == "main" {
					mainFrames++
					if u.Path != main || !allowed[u.Path] {
						t.Fatal("main frame ignored original registered role landing", role, u.Path, main)
					}
				}
			})
			if frames != 4 || mainFrames != 1 || strings.Contains(index.Body.String(), ".aspx") {
				t.Fatal("native original frame surface changed", role, frames, mainFrames)
			}
		})
	}
}

func TestNativeAdminReadsSiteCompositionRegistersOneHTMLSurface(t *testing.T) {
	d, data, session := nativeAdminReadsRegistrationFixture(t)
	accounts := d.Accounts.(*nativeAdminSiteAccountsFixture)
	defaults := d.Defaults.(*nativeDefaultsControllerFixture)
	beforeAccountEvents := slices.Clone(accounts.events)
	beforeDefaults := slices.Clone(defaults.trace)
	site, err := NewNativeAdminSite(d)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := site.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	paths, methodPins := map[string]bool{}, map[string]bool{}
	for _, route := range router.Routes() {
		pin := route.Method + " " + route.Path
		if methodPins[pin] || strings.Contains(strings.ToLower(route.Path), ".aspx") {
			t.Fatal("combined registrar duplicated a method or introduced ASPX", pin)
		}
		methodPins[pin] = true
		paths[route.Path] = true
	}
	expected := []string{
		"/admin/login.html", "/admin/captcha.gif", "/admin/index.html", "/admin/top.html",
		"/admin/left.html", "/admin/mid.html", "/admin/welcome.html", "/admin/logout.html",
		"/admin/sitedefaults.html", "/admin/sitebasetree.html", "/admin/settingstip.html",
		nativeAdminOriginalShellCSSPath, "/admin/usermanage.html", "/admin/forum.html",
	}
	for _, path := range expected {
		if !paths[path] {
			t.Fatal("combined registrar omitted exact native route", path)
		}
	}
	if len(paths) != len(expected) || len(site.registeredPaths) != len(expected) {
		t.Fatal("combined registrar introduced an unqualified route", paths, site.registeredPaths)
	}
	for _, path := range []string{"/admin/sitebasetree.html", "/admin/settingstip.html", nativeAdminOriginalShellCSSPath} {
		response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest(path, session, false))
		if response.Code != http.StatusOK || len(data.events) != 0 ||
			!reflect.DeepEqual(accounts.events, beforeAccountEvents) || !reflect.DeepEqual(defaults.trace, beforeDefaults) ||
			len(response.Result().Cookies()) != 0 {
			t.Fatal("registered original presentation read business state", path, response.Code, data.events)
		}
		if path == nativeAdminOriginalShellCSSPath {
			if !strings.HasPrefix(response.Header().Get("Content-Type"), "text/css") || response.Body.Len() == 0 {
				t.Fatal("registered original shell CSS was not served", response.Header())
			}
			continue
		}
		root := nativeAdminReadTestHTML(t, response.Body.String())
		links, frames := 0, 0
		nativeAdminReadTestWalk(root, func(n *nethtml.Node) {
			if n.Type != nethtml.ElementNode {
				return
			}
			if n.Data == "a" {
				u, err := url.Parse(nativeAdminReadTestAttr(n, "href"))
				if err != nil || u.Scheme != "" || u.Host != "" || u.RawQuery != "" || u.Path != "/admin/sitedefaults.html" || !paths[u.Path] ||
					nativeAdminReadTestAttr(n, "target") != "native-admin-settings" {
					t.Fatal("settings tree exposed an unregistered business link", path, err)
				}
				links++
			}
			if n.Data == "iframe" {
				if nativeAdminReadTestAttr(n, "src") != "/admin/settingstip.html" || !paths["/admin/settingstip.html"] {
					t.Fatal("settings tree did not start at registered original tip")
				}
				frames++
			}
		})
		if (path == "/admin/sitebasetree.html" && (links != 1 || frames != 1)) || (path == "/admin/settingstip.html" && (links != 0 || frames != 0)) {
			t.Fatal("original settings tree/tip hierarchy changed", path, links, frames)
		}
	}
	data.events = nil
	for _, path := range []string{"/admin/usermanage.html", "/admin/forum.html", "/admin/sitebasetree.html", "/admin/settingstip.html", nativeAdminOriginalShellCSSPath} {
		response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPut, path, session.ID(), nil))
		allow := "GET, POST"
		if path == "/admin/sitebasetree.html" || path == "/admin/settingstip.html" {
			allow = "GET"
		} else if path == nativeAdminOriginalShellCSSPath {
			allow = "GET, HEAD"
		}
		if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != allow || len(data.events) != 0 ||
			!reflect.DeepEqual(accounts.events, beforeAccountEvents) || !reflect.DeepEqual(defaults.trace, beforeDefaults) {
			t.Fatal("combined method guard reached provider", path, response.Code, data.events)
		}
	}
	for _, path := range []string{"/Admin/UserManage.aspx", "/Admin/Forum.aspx", "/admin/usermanage.aspx", "/admin/forum.aspx"} {
		response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil))
		if response.Code != http.StatusNotFound || len(data.events) != 0 {
			t.Fatal("combined site routed an old alias", path, response.Code, data.events)
		}
	}
	// Optional Reads still cannot leave dead user/forum handlers behind.
	d.Reads = nil
	core, err := NewNativeAdminSite(d)
	if err != nil {
		t.Fatal(err)
	}
	coreRouter := gin.New()
	if err := core.RegisterNativeRoutes(coreRouter); err != nil {
		t.Fatal(err)
	}
	corePaths := map[string]bool{}
	for _, route := range coreRouter.Routes() {
		corePaths[route.Path] = true
	}
	for _, path := range expected[:len(expected)-2] {
		if !corePaths[path] {
			t.Fatal("core registrar omitted an original presentation route", path)
		}
	}
	if len(corePaths) != len(expected)-2 || corePaths["/admin/usermanage.html"] || corePaths["/admin/forum.html"] {
		t.Fatal("nil optional Reads exposed unavailable handlers", corePaths)
	}
}

func TestNativeAdminReadsSiteAttachmentRejectsUnboundProviderAndSession(t *testing.T) {
	for _, scenario := range []string{"session", "accounts-typed-nil", "users-nil", "users-typed-nil", "forum-nil", "forum-typed-nil"} {
		t.Run(scenario, func(t *testing.T) {
			d, _, _ := nativeAdminReadsRegistrationFixture(t)
			switch scenario {
			case "session":
				other, err := NewDefaultASPNETSessionStore()
				if err != nil {
					t.Fatal(err)
				}
				d.Reads.dependencies.Sessions = other
			case "accounts-typed-nil":
				d.Reads.dependencies.Accounts = (*nativeAdminSiteAccountsFixture)(nil)
			case "users-nil":
				d.Reads.dependencies.Users = nil
			case "users-typed-nil":
				d.Reads.dependencies.Users = (*nativeAdminReadsFixture)(nil)
			case "forum-nil":
				d.Reads.dependencies.Forum = nil
			case "forum-typed-nil":
				d.Reads.dependencies.Forum = (*nativeAdminReadsFixture)(nil)
			}
			if site, err := NewNativeAdminSite(d); err == nil || site != nil {
				t.Fatal("site constructor accepted unbound Reads", scenario, site, err)
			}
		})
	}
}

func TestNativeAdminReadsSitePreflightIsAtomicForReadRouteConflicts(t *testing.T) {
	for _, conflict := range []string{"/admin/usermanage.html", "/admin/forum.html"} {
		t.Run(conflict, func(t *testing.T) {
			d, _, _ := nativeAdminReadsRegistrationFixture(t)
			site, err := NewNativeAdminSite(d)
			if err != nil {
				t.Fatal(err)
			}
			router := gin.New()
			router.GET("/fixture/unrelated", func(c *gin.Context) { c.Status(http.StatusNoContent) })
			router.POST(conflict, func(c *gin.Context) { c.Status(http.StatusNoContent) })
			before := nativeAdminSiteTestRoutePins(router)
			if err := site.RegisterNativeRoutes(router); err == nil {
				t.Fatal("site failed to preflight the read path", conflict)
			}
			if !reflect.DeepEqual(before, nativeAdminSiteTestRoutePins(router)) {
				t.Fatal("read collision left a partially registered site", before, nativeAdminSiteTestRoutePins(router))
			}
		})
	}
	// Attachment is revalidated before any registration, not merely at creation.
	d, _, _ := nativeAdminReadsRegistrationFixture(t)
	site, err := NewNativeAdminSite(d)
	if err != nil {
		t.Fatal(err)
	}
	d.Reads.dependencies.Users = (*nativeAdminReadsFixture)(nil)
	router := gin.New()
	if err := site.RegisterNativeRoutes(router); err == nil || len(router.Routes()) != 0 {
		t.Fatal("mutated unbound read attachment partially registered", err, router.Routes())
	}
}

func TestNativeAdminReadsSiteLoginModuleCSRFAndRendererGETFlow(t *testing.T) {
	d, data, session := nativeAdminReadsRegistrationFixture(t)
	site, err := NewNativeAdminSite(d)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := site.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	// Reissue the completed proof through the combined site's actual login route.
	nativeAdminSiteTestLogin(t, router, session)
	for _, path := range []string{"/admin/usermanage.html", "/admin/forum.html"} {
		response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest(path, session, false))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `value="authorize"`) || !strings.Contains(response.Body.String(), `name="needpassword"`) {
			t.Fatal("combined native page cannot reach real password form", path, response.Code)
		}
	}
	userToken := nativeAdminReadsPasswordToken(t, session, "/admin/usermanage.html")
	forumToken := nativeAdminReadsPasswordToken(t, session, "/admin/forum.html")
	if userToken == forumToken {
		t.Fatal("read modules share one CSRF token")
	}
	for _, scenario := range []struct{ path, token string }{
		{"/admin/usermanage.html", forumToken}, {"/admin/forum.html", userToken},
	} {
		data.events = nil
		response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPost, scenario.path, session.ID(), url.Values{"action": {"authorize"}, "csrf": {scenario.token}, "needpassword": {"fixture-only"}}))
		if response.Code != http.StatusForbidden || len(response.Result().Cookies()) != 0 || len(data.events) != 0 {
			t.Fatal("cross-module CSRF ran permission/private reader or issued Cookie", scenario.path, response.Code, data.events)
		}
	}
	for _, scenario := range []struct{ path, token string }{
		{"/admin/usermanage.html", userToken}, {"/admin/forum.html", forumToken},
	} {
		data.events = nil
		// Even an existing valid gate Cookie cannot turn POST into a business command.
		business := nativeAdminSiteTestRequest(http.MethodPost, scenario.path, session.ID(), url.Values{"action": {"gomod"}, "csrf": {scenario.token}, "needpassword": {"fixture-only"}})
		business.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
		response := nativeAdminSiteTestServe(router, business)
		if response.Code != http.StatusBadRequest || len(response.Result().Cookies()) != 0 || len(data.events) != 0 {
			t.Fatal("combined handler converted business POST to authorization/list", scenario.path, response.Code, data.events)
		}
		response = nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPost, scenario.path, session.ID(), url.Values{"action": {"authorize"}, "csrf": {scenario.token}, "needpassword": {"fixture-only"}}))
		cookies := response.Result().Cookies()
		want := []string(nil)
		if scenario.path == "/admin/forum.html" {
			want = []string{"classes"}
		}
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != scenario.path || len(cookies) != 1 || cookies[0].Name != "GET7" || !reflect.DeepEqual(data.events, want) {
			t.Fatal("combined authorize POST read private data or missed real gate", scenario.path, response.Code, data.events, response.Header())
		}
		data.events = nil
		query := "?sort=myBankMoney&direction=asc&tb_page=2&tb_pagecount=15&TextBox3=%3Csafe%3E"
		if scenario.path == "/admin/forum.html" {
			query = "?classid=2&page=2&pagesize=20&q=%3Csafe%3E"
		}
		get := nativeAdminReadsRequest(scenario.path+query, session, false)
		get.AddCookie(cookies[0])
		response = nativeAdminSiteTestServe(router, get)
		if response.Code != http.StatusOK || len(response.Result().Cookies()) != 0 || strings.Contains(response.Body.String(), `method="post"`) || strings.Contains(response.Body.String(), "__EVENT") {
			t.Fatal("combined native renderer GET exposed legacy/write forms", scenario.path, response.Code, response.Body.String())
		}
		if scenario.path == "/admin/usermanage.html" {
			if !reflect.DeepEqual(data.events, []string{"users", "identities"}) || data.search.Sort != "myBankMoney" || !data.search.Ascending || data.search.Page != 2 || data.search.PageSize != 15 || data.search.Nickname != "&lt;safe&gt;" || !strings.Contains(response.Body.String(), "native-user-read-table") {
				t.Fatal("combined native user renderer ignored sorting/filter/paging", data.search, data.events)
			}
		} else if !reflect.DeepEqual(data.events, []string{"classes", "posts"}) || data.filter.Page != 2 || data.filter.PageSize != 20 || data.filter.ClassID != 2 || !reflect.DeepEqual(data.filter.AllowedClasses, []int64{2, 3}) || !strings.Contains(response.Body.String(), "native-admin-forum-read") {
			t.Fatal("combined native forum renderer lost fresh class scope/paging", data.filter, data.events)
		}
	}
}

func nativeAdminReadTestHTML(t *testing.T, body string) *nethtml.Node {
	t.Helper()
	root, err := nethtml.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func nativeAdminReadTestWalk(node *nethtml.Node, visit func(*nethtml.Node)) {
	visit(node)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		nativeAdminReadTestWalk(child, visit)
	}
}

func nativeAdminReadTestAttr(node *nethtml.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

func nativeAdminReadTestHasAttr(node *nethtml.Node, name string) bool {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return true
		}
	}
	return false
}

func nativeAdminReadTestText(node *nethtml.Node) string {
	var text strings.Builder
	nativeAdminReadTestWalk(node, func(child *nethtml.Node) {
		if child.Type == nethtml.TextNode {
			text.WriteString(child.Data)
		}
	})
	return strings.TrimSpace(text.String())
}
