package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	nethtml "golang.org/x/net/html"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAdminReadsFixture struct {
	events   []string
	search   repository.AdminUserSearch
	filter   repository.AdminForumFilter
	userRows []repository.AdminManagedUser
	classes  []repository.AdminForumClass
	posts    []repository.AdminForumPost
	failure  string
}

func (f *nativeAdminReadsFixture) AdminManagedUsers(_ context.Context, search repository.AdminUserSearch) ([]repository.AdminManagedUser, int, int, error) {
	f.events = append(f.events, "users")
	f.search = search
	if f.failure == "users" {
		return nil, 0, 0, errors.New("owned user read failure")
	}
	return f.userRows, len(f.userRows), 1, nil
}
func (f *nativeAdminReadsFixture) AdminUserIdentities(_ context.Context, siteID int64) ([]repository.AdminUserIdentity, error) {
	if siteID != 7 {
		panic("untrusted identity site")
	}
	f.events = append(f.events, "identities")
	if f.failure == "identities" {
		return nil, errors.New("owned identity read failure")
	}
	return []repository.AdminUserIdentity{{ID: 1, Name: "actual"}}, nil
}
func (f *nativeAdminReadsFixture) Classes(_ context.Context, siteID int64) ([]repository.AdminForumClass, error) {
	if siteID != 7 {
		panic("untrusted forum site")
	}
	f.events = append(f.events, "classes")
	if f.failure == "classes" {
		return nil, errors.New("owned class read failure")
	}
	return f.classes, nil
}
func (f *nativeAdminReadsFixture) List(_ context.Context, siteID int64, filter repository.AdminForumFilter) (repository.AdminForumList, error) {
	if siteID != 7 {
		panic("untrusted forum list site")
	}
	f.events = append(f.events, "posts")
	f.filter = filter
	if f.failure == "posts" {
		return repository.AdminForumList{}, errors.New("owned post read failure")
	}
	return repository.AdminForumList{Posts: f.posts, Total: int64(len(f.posts)), Page: 1, Pages: 1, PageSize: filter.PageSize}, nil
}

// Existing source-only unit fixtures simulate dependencies; they are not
// evidence that a real qualified direct provider was wired or queried.
func nativeAdminReadsTestFixture(t *testing.T, level string) (*NativeAdminReads, *gin.Engine, *nativeAdminReadsFixture, *nativeAdminSiteAccountsFixture, *ASPNETSession) {
	t.Helper()
	site, loginRouter, accounts, _, session := nativeAdminSiteTestFixture(t)
	accounts.account.Profile.ManagerLevel = level
	accounts.account.Profile.SIDTimeOut = "existing-digest"
	nativeAdminSiteTestLogin(t, loginRouter, session)
	data := &nativeAdminReadsFixture{
		userRows: []repository.AdminManagedUser{{UserID: 71, SiteID: 7, Values: map[string]string{"userid": "71", "siteid": "7", "nickname": "&lt;safe&gt;"}, AccessExpiry: &repository.NativeAdminUserAccessExpirySnapshot{UserID: 71, SiteID: 7}}},
		classes:  []repository.AdminForumClass{{ID: 2, Name: "permitted", Admin: "7"}, {ID: 3, Name: "not-permitted", Admin: "17"}},
		posts:    []repository.AdminForumPost{{ID: 9, SiteID: 7, ClassID: 2, ClassAdmin: "7", Title: "&lt;safe&gt;", Date: "2026-11-16 12:00:00"}},
	}
	controller, err := NewNativeAdminReads(NativeAdminReadsDependencies{Sessions: session.store, Accounts: accounts,
		Settings: site.dependencies.Settings, Matching: site.dependencies.Matching, Now: site.dependencies.Now, Users: data, Forum: data})
	if err != nil {
		t.Fatal(err)
	}
	// This NULL-expiry test provider cannot manufacture a real command receipt.
	expiry := &NativeAdminUserAccessExpiryService{reads: controller, command: func(repository.NativeAdminUserAccessExpiryAuthorizer) (repository.NativeAdminUserAccessExpiryWriter, error) {
		return nil, repository.ErrNativeAdminUserAccessExpiryDependency
	}}
	if err := controller.InstallNativeAdminUserAccessExpiry(expiry); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := controller.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	return controller, router, data, accounts, session
}

func nativeAdminReadsRequest(path string, session *ASPNETSession, cookie bool) *http.Request {
	request := nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)
	if cookie {
		request.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
	}
	return request
}

func TestNativeAdminReadsRequireCompletedProofRealProviderAndGET(t *testing.T) {
	controller, router, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
	unlock := session.LockRequest()
	nativeAdminClearLoginProof(session)
	unlock()
	accounts.reads = nil
	for _, path := range []string{"/admin/usermanage.html", "/admin/forum.html"} {
		response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest(path, session, true))
		if response.Code != http.StatusFound || response.Header().Get("Location") != "/admin/login.html" || len(data.events) != 0 || len(accounts.reads) != 0 {
			t.Fatal("cached role/member SID admitted read", response.Code, data.events, accounts.reads)
		}
		response = nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPut, path, session.ID(), nil))
		if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "GET, POST" || len(data.events) != 0 {
			t.Fatal("unsupported verb exposed a command path", response.Code)
		}
	}
	for _, which := range []string{"users", "forum", "typed-nil"} {
		d := controller.dependencies
		if which == "users" {
			d.Users = nil
		}
		if which == "forum" {
			d.Forum = nil
		}
		if which == "typed-nil" {
			d.Users = (*nativeAdminReadsFixture)(nil)
		}
		if got, err := NewNativeAdminReads(d); got != nil || !errors.Is(err, errNativeAdminReads) {
			t.Fatal("unbound provider admitted", got, err)
		}
	}
}

func TestNativeAdminReadsUserCookieFilterPaginationAndPendingWrites(t *testing.T) {
	_, router, data, _, session := nativeAdminReadsTestFixture(t, "01")
	response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, false))
	if response.Code != http.StatusOK || len(data.events) != 0 || !strings.Contains(response.Body.String(), `name="needpassword"`) || !strings.Contains(response.Body.String(), `value="authorize"`) || strings.Contains(response.Body.String(), "disabled") {
		t.Fatal("user list preceded actual Cookie gate", response.Code, data.events)
	}
	response = nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html?siteid=99&userid=99&Super=1&tb_page=2&tb_pagecount=15&TextBox3=%3Csafe%3E&TextBox8=000123", session, true))
	body := response.Body.String()
	if response.Code != http.StatusOK || !reflect.DeepEqual(data.events, []string{"users", "identities"}) || data.search.SiteID != 7 || data.search.Super || data.search.Page != 2 || data.search.PageSize != 15 || data.search.Nickname != "&lt;safe&gt;" || data.search.QQ != "000123" || data.search.Sort != "userid" {
		t.Fatal("native user filter/scope/pagination changed", response.Code, data.search, data.events)
	}
	if strings.Contains(body, `method="post"`) || strings.Contains(body, `href="/Admin/UserModify`) || strings.Contains(body, `href="/Admin/admin_wapregsite`) ||
		!strings.Contains(body, "&lt;safe&gt;") || strings.Contains(body, "__EVENT") {
		t.Fatal("read-only HTML exposed active writes/legacy state or unsafe stored data")
	}
	root := nativeAdminReadTestHTML(t, body)
	forms, buttons := map[string]bool{}, map[string]bool{}
	sortColumns := map[string]int{}
	named := map[string]int{}
	var table, pager, query, form *nethtml.Node
	var selected, queryOrder, buttonOrder []string
	links, disabledLinks, checkboxes, submits := 0, 0, 0, 0
	ownerForm := func(n *nethtml.Node) *nethtml.Node {
		for parent := n.Parent; parent != nil; parent = parent.Parent {
			if parent.Type == nethtml.ElementNode && parent.Data == "form" {
				return parent
			}
		}
		return nil
	}
	nativeAdminReadTestWalk(root, func(n *nethtml.Node) {
		if n.Type != nethtml.ElementNode {
			return
		}
		if name := nativeAdminReadTestAttr(n, "name"); name != "" {
			named[name]++
			if ownerForm(n) != form {
				t.Fatal("named user control left original single form1", name)
			}
			if strings.HasPrefix(name, "TextBox") || strings.HasPrefix(name, "DropDownList") {
				queryOrder = append(queryOrder, name)
			}
			if strings.HasPrefix(name, "TextBox") || strings.HasPrefix(name, "DropDownList") || name == "tb_page" || name == "tb_pagecount" || name == "bt_DoSearch" || name == "bt_go" || name == "CommandType" || name == "hidHangBiaoShis" || name == "chkAll" {
				if nativeAdminReadTestAttr(n, "id") != name {
					t.Fatal("original single-form control ID changed", name)
				}
			}
		}
		switch n.Data {
		case "form":
			id := nativeAdminReadTestAttr(n, "id")
			if forms[id] || id != "form1" ||
				nativeAdminReadTestAttr(n, "method") != "get" || nativeAdminReadTestAttr(n, "action") != "/admin/usermanage.html" {
				t.Fatal("original single form1 became duplicate, legacy or write form", id)
			}
			forms[id] = true
			form = n
			if nativeAdminReadTestAttr(n, "data-user-page") != "1" {
				t.Fatal("Search does not retain actual provider page")
			}
		case "div":
			if id := nativeAdminReadTestAttr(n, "id"); id == "native-user-query" {
				if query != nil || ownerForm(n) != form {
					t.Fatal("query panel is duplicated/outside form1")
				}
				query = n
			} else if id == "native-user-pager" {
				if pager != nil || ownerForm(n) != form {
					t.Fatal("pager panel is duplicated/outside form1")
				}
				pager = n
			}
		case "input":
			name, kind := nativeAdminReadTestAttr(n, "name"), nativeAdminReadTestAttr(n, "type")
			switch name {
			case "action", "needpassword", "__EVENTTARGET", "__VIEWSTATE", "Super", "siteid", "userid":
				t.Fatal("user read exposed business/authority/postback field", name)
			case "csrf", "CommandType", "hidHangBiaoShis":
				if kind != "hidden" || !nativeAdminReadTestHasAttr(n, "disabled") || nativeAdminReadTestAttr(n, "value") != "" {
					t.Fatal("no-writer single form exposed actionable write state", name)
				}
				if name == "csrf" && nativeAdminReadTestAttr(n, "id") != "native-user-csrf" {
					t.Fatal("original CSRF control ID changed")
				}
			}
			if kind == "button" {
				id := nativeAdminReadTestAttr(n, "id")
				if buttons[id] || !nativeAdminReadTestHasAttr(n, "disabled") || nativeAdminReadTestAttr(n, "aria-disabled") != "true" ||
					nativeAdminReadTestAttr(n, "onclick") != "" || nativeAdminReadTestAttr(n, "data-user-command") != "" || nativeAdminReadTestAttr(n, "data-user-navigation") != "" {
					t.Fatal("unwired original business control became actionable", id)
				}
				buttons[id] = true
				buttonOrder = append(buttonOrder, id)
			} else if kind == "submit" {
				if name != "bt_DoSearch" && name != "bt_go" {
					t.Fatal("read-only form introduced a business submit", name)
				}
				if nativeAdminReadTestHasAttr(n, "disabled") {
					t.Fatal("genuine read event was disabled with absent writer", name)
				}
				submits++
			} else if kind == "checkbox" {
				if (name != "chkAll" && name != "chkSelect") || nativeAdminReadTestAttr(n, "form") != "" || ownerForm(n) != form {
					t.Fatal("original selection checkbox left form1 or gained another form", name)
				}
				if name == "chkSelect" {
					selected = append(selected, nativeAdminReadTestAttr(n, "value"))
				}
				checkboxes++
			}
		case "table":
			if nativeAdminReadTestAttr(n, "id") == "DataGrid1" {
				if table != nil {
					t.Fatal("original user result table duplicated")
				}
				table = n
			}
		case "a":
			u, err := url.Parse(nativeAdminReadTestAttr(n, "href"))
			if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.RawPath != "" || u.Opaque != "" || u.Path != "/admin/usermanage.html" ||
				u.Query().Has("action") || u.Query().Has("CommandType") || u.Query().Has("Super") || u.Query().Has("siteid") || u.Query().Has("userid") ||
				u.Query().Has("csrf") || u.Query().Has("hidHangBiaoShis") || u.Query().Has("chkSelect") || u.Query().Has("needpassword") ||
				u.Query().Get("TextBox3") != "<safe>" || u.Query().Get("TextBox8") != "000123" || u.Query().Get("tb_pagecount") != "15" || u.Query().Get("tb_page") != "1" {
				t.Fatal("original sorting/paging link changed scoped query or exposed write route", nativeAdminReadTestAttr(n, "href"), err)
			}
			column, direction := u.Query().Get("sort"), "desc"
			if column == "userid" {
				direction = "asc"
			}
			if n.Parent == nil || n.Parent.Data != "th" || u.Query().Get("direction") != direction {
				t.Fatal("original header sort toggled the wrong direction or became a row command", column)
			}
			sortColumns[column]++
			links++
		case "span":
			if nativeAdminReadTestAttr(n, "role") == "link" {
				if nativeAdminReadTestAttr(n, "aria-disabled") != "true" || nativeAdminReadTestAttr(n, "href") != "" || nativeAdminReadTestAttr(n, "onclick") != "" {
					t.Fatal("unwired row operation link became active")
				}
				disabledLinks++
			}
		case "safe", "iframe":
			t.Fatal("stored nickname became markup or user read became another page", n.Data)
		}
	})
	wantButtons := map[string]bool{"Button9": true, "Button11": true, "Button1": true, "Button3": true, "Button13": true, "Button5": true,
		"Button2": true, "Button12": true, "Button7": true, "Button8": true, "Button10": true}
	wantSortColumns := map[string]int{"userid": 1, "siteid": 1, "username": 1, "managerlvl": 2, "LockUser": 1, "RMB": 1, "money": 1,
		"myBankMoney": 1, "expr": 1, "mobile": 1, "LastLoginTime": 1, "LoginTimes": 1}
	if len(forms) != 1 || form == nil || query == nil || pager == nil || table == nil || !reflect.DeepEqual(buttons, wantButtons) ||
		!reflect.DeepEqual(sortColumns, wantSortColumns) || links != 13 || disabledLinks != 7 || checkboxes != 2 || submits != 2 {
		t.Fatal("original query/table/disabled role toolbar/pager contract changed", forms, buttons, links, disabledLinks, checkboxes, submits)
	}
	if !reflect.DeepEqual(selected, []string{"71"}) || !reflect.DeepEqual(queryOrder, []string{"DropDownList2", "DropDownList1", "DropDownList3", "TextBox1", "TextBox2", "TextBox3", "TextBox8", "TextBox5", "TextBox7", "TextBox4", "TextBox6"}) || !reflect.DeepEqual(buttonOrder, []string{"Button9", "Button11", "Button1", "Button3", "Button13", "Button5", "Button2", "Button12", "Button7", "Button8", "Button10"}) {
		t.Fatal("original DOM selection/query/toolbar order changed", selected, queryOrder, buttonOrder)
	}
	for _, name := range []string{"csrf", "CommandType", "hidHangBiaoShis", "sort", "direction", "tb_page", "tb_pagecount", "TextBox1", "TextBox2", "TextBox3", "TextBox4", "TextBox5", "TextBox6", "TextBox7", "TextBox8", "DropDownList1", "DropDownList2", "DropDownList3", "bt_DoSearch", "bt_go", "chkAll", "chkSelect"} {
		if named[name] != 1 {
			t.Fatal("single form named control missing/duplicated", name, named[name])
		}
	}
	// Provider clamps the requested page 2 to observed page 1 for this one-row
	// fixture. Assert the actual page, not a fabricated requested-page result.
	if nativeAdminReadTestAttr(table, "data-total") != "1" || nativeAdminReadTestAttr(table, "data-page") != "1" || nativeAdminReadTestAttr(table, "data-page-size") != "15" {
		t.Fatal("original table replaced provider count/page with request values")
	}
	var headers []string
	nativeAdminReadTestWalk(table, func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode && n.Data == "th" {
			headers = append(headers, nativeAdminReadTestText(n))
		}
	})
	wantHeaders := []string{"", "\u5e8f\u53f7", "\u4f1a\u5458ID", "\u7f51\u7ad9ID", "\u7528\u6237\u540d", "\u7ba1\u7406\u6743\u9650", "\u8bbf\u95ee\u7ea7\u522b", "\u72b6\u6001",
		"RMB\uFFE5", "\u865a\u62df\u5e01", "\u94f6\u884c\u5b58\u6b3e", "\u7ecf\u9a8c", "\u624b\u673a", "\u767b\u5f55\u65f6\u95f4", "\u5728\u7ebf(\u79d2)"}
	if !reflect.DeepEqual(headers, wantHeaders) {
		t.Fatal("original fifteen result columns/order changed", headers)
	}
	fields := func(form *nethtml.Node) map[string]string {
		values := map[string]string{}
		nativeAdminReadTestWalk(form, func(n *nethtml.Node) {
			if n.Type == nethtml.ElementNode && n.Data == "input" && nativeAdminReadTestAttr(n, "name") != "" {
				values[nativeAdminReadTestAttr(n, "name")] = nativeAdminReadTestAttr(n, "value")
			}
		})
		return values
	}
	values := fields(form)
	if values["TextBox3"] != "<safe>" || values["TextBox8"] != "000123" || values["sort"] != "userid" || values["direction"] != "desc" || values["tb_page"] != "1" || values["tb_pagecount"] != "15" {
		t.Fatal("original single-form GET control changed raw/stored nickname, QQ or provider sort/page", values)
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != "text/html; charset=utf-8" || len(response.Result().Cookies()) != 0 {
		t.Fatal("read response changed MIME/Cookie effects")
	}
}

func TestNativeAdminReadsUserRolesAndProviderFailuresNeverRenderPrivateRows(t *testing.T) {
	for _, scenario := range []string{"role04", "role02", "users", "identities", "row-site", "row-identity", "action"} {
		t.Run(scenario, func(t *testing.T) {
			level := "01"
			if scenario == "role04" {
				level = "04"
			}
			if scenario == "role02" {
				level = "02"
			}
			_, router, data, _, session := nativeAdminReadsTestFixture(t, level)
			if scenario == "users" || scenario == "identities" {
				data.failure = scenario
			}
			if scenario == "row-site" {
				data.userRows[0].SiteID = 8
				data.userRows[0].Values["siteid"] = "8"
			}
			if scenario == "row-identity" {
				data.userRows[0].Values["userid"] = "99"
			}
			path := "/admin/usermanage.html"
			if scenario == "action" {
				path += "?CommandType=Lock"
			}
			response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest(path, session, true))
			want := http.StatusServiceUnavailable
			if scenario == "role04" || scenario == "role02" {
				want = http.StatusForbidden
			}
			if scenario == "action" {
				want = http.StatusBadRequest
			}
			if response.Code != want || strings.Contains(response.Body.String(), "&lt;safe&gt;") {
				t.Fatal("denied/failed user request leaked rows", response.Code, data.events)
			}
			if (scenario == "role04" || scenario == "role02" || scenario == "action") && len(data.events) != 0 {
				t.Fatal("denied command/role reached private reader")
			}
		})
	}
}

func TestNativeAdminReadsForumActualClassScopeGlobal04AndPending03(t *testing.T) {
	for _, level := range []string{"01", "04", "02", "03"} {
		t.Run(level, func(t *testing.T) {
			_, router, data, _, session := nativeAdminReadsTestFixture(t, level)
			response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/forum.html?siteid=99&classid=2&page=2&pagesize=20&q=%3Csafe%3E", session, true))
			if response.Code != http.StatusOK || !reflect.DeepEqual(data.events, []string{"classes", "posts"}) || !data.filter.Restricted || data.filter.ClassID != 2 || data.filter.Page != 2 || data.filter.PageSize != 20 || data.filter.StorageKeyword == nil {
				t.Fatal("real forum class/pagination path failed", response.Code, data.events, data.filter)
			}
			want := []int64{2}
			if level == "01" || level == "04" {
				want = []int64{2, 3}
			}
			if !reflect.DeepEqual(data.filter.AllowedClasses, want) || strings.Contains(response.Body.String(), `method="post"`) || strings.Contains(response.Body.String(), `href="/bbs/adduser`) || !strings.Contains(response.Body.String(), "data-pending") {
				t.Fatal("forum rights or write demotion changed", data.filter, response.Body.String())
			}
			if len(response.Result().Cookies()) != 0 {
				t.Fatal("GET renewed management Cookie")
			}
		})
	}
	_, router, data, _, session := nativeAdminReadsTestFixture(t, "03")
	data.classes[0].Admin = "17"
	response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/forum.html", session, true))
	if response.Code != http.StatusServiceUnavailable || !reflect.DeepEqual(data.events, []string{"classes"}) {
		t.Fatal("unwitnessed global03 was silently granted", response.Code, data.events)
	}
}

func TestNativeAdminReadsForumRejectsWrongClassCookieAndMalformedPagination(t *testing.T) {
	for _, scenario := range []string{"cookie", "wrong-class", "fake-class-admin", "page", "pagesize", "status", "row-scope", "row-admin", "classes", "posts", "action"} {
		t.Run(scenario, func(t *testing.T) {
			_, router, data, _, session := nativeAdminReadsTestFixture(t, "02")
			path, cookie := "/admin/forum.html", true
			want := http.StatusBadRequest
			switch scenario {
			case "cookie":
				cookie = false
				want = http.StatusOK
			case "wrong-class":
				path += "?classid=3"
				want = http.StatusForbidden
			case "fake-class-admin":
				data.classes[0].Admin = "17"
				path += "?classadmin=7"
				want = http.StatusForbidden
			case "page":
				path += "?page=2147483648"
			case "pagesize":
				path += "?pagesize=101"
			case "status":
				path += "?status=unknown"
			case "row-scope":
				data.posts[0].ClassID = 3
				want = http.StatusServiceUnavailable
			case "row-admin":
				data.posts[0].ClassAdmin = "17"
				want = http.StatusServiceUnavailable
			case "classes", "posts":
				data.failure = scenario
				want = http.StatusServiceUnavailable
			case "action":
				path += "?action=softdelete"
			}
			response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest(path, session, cookie))
			if response.Code != want || strings.Contains(response.Body.String(), "&lt;safe&gt;") {
				t.Fatal("invalid/forbidden forum response leaked list", response.Code, data.events)
			}
			if scenario == "cookie" || scenario == "wrong-class" || scenario == "fake-class-admin" || scenario == "page" || scenario == "pagesize" || scenario == "status" || scenario == "classes" || scenario == "action" {
				for _, event := range data.events {
					if event == "posts" {
						t.Fatal("private List ran before decisive denial")
					}
				}
			}
		})
	}
}

func nativeAdminReadsPasswordToken(t *testing.T, session *ASPNETSession, path string) string {
	t.Helper()
	key := "NativeAdminUserRead:CSRF"
	if path == "/admin/forum.html" {
		key = "NativeAdminForumRead:CSRF"
	}
	token, _ := session.GetString(key)
	if len(token) != 64 {
		t.Fatal("password page did not retain real module CSRF", key, token)
	}
	return token
}

func TestNativeAdminReadsPasswordPOSTThenCookieGETUsesRealIdentity(t *testing.T) {
	for _, scenario := range []struct{ path, role string }{
		{"/admin/usermanage.html", "00"}, {"/admin/usermanage.html", "01"},
		{"/admin/forum.html", "00"}, {"/admin/forum.html", "01"}, {"/admin/forum.html", "04"}, {"/admin/forum.html", "02"},
	} {
		t.Run(scenario.path+scenario.role, func(t *testing.T) {
			controller, router, data, _, session := nativeAdminReadsTestFixture(t, scenario.role)
			controller.dependencies.Settings = adminAuthenticationTestSettings(t, map[string]string{"KL_CHECKCODE": "actual-master"})
			// Global04 must succeed without a fabricated class-admin identity.
			if scenario.role == "04" {
				data.classes[0].Admin = "17"
			}
			response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest(scenario.path, session, false))
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `method="post"`) || !strings.Contains(response.Body.String(), `value="authorize"`) || strings.Contains(response.Body.String(), "disabled") {
				t.Fatal("missing active real password confirmation", response.Code, response.Body.String())
			}
			token := nativeAdminReadsPasswordToken(t, session, scenario.path)
			data.events = nil
			clockSamples := 0
			controller.dependencies.Now = func() time.Time {
				clockSamples++
				return time.Date(2026, 11, 16, 12, 0, 0, 0, legacy.Shanghai())
			}
			password := "fixture-only"
			if scenario.role == "00" {
				code, err := controller.dependencies.Settings.GetAppString(legacy.TextFromString("KL_CHECKCODE"))
				if err != nil {
					t.Fatal(err)
				}
				password = code.String()
			}
			post := nativeAdminSiteTestRequest(http.MethodPost, scenario.path, session.ID(), url.Values{"action": {"authorize"}, "csrf": {token}, "needpassword": {password}})
			response = nativeAdminSiteTestServe(router, post)
			cookies := response.Result().Cookies()
			if response.Code != http.StatusSeeOther || response.Header().Get("Location") != scenario.path || len(cookies) != 1 || cookies[0].Name != "GET7" || cookies[0].Value != legacy.MD5(legacy.MD5(legacy.MD5("716"))) || clockSamples != 3 {
				t.Fatal("real password gate/clock/Cookie branch changed", response.Code, cookies, clockSamples)
			}
			wantEvents := []string(nil)
			if scenario.path == "/admin/forum.html" {
				wantEvents = []string{"classes"}
			}
			if !reflect.DeepEqual(data.events, wantEvents) {
				t.Fatal("authorization POST ran private list reader", data.events)
			}
			data.events, clockSamples = nil, 0
			get := nativeAdminReadsRequest(scenario.path, session, false)
			get.AddCookie(cookies[0])
			response = nativeAdminSiteTestServe(router, get)
			if response.Code != http.StatusOK || strings.Contains(response.Body.String(), `method="post"`) || len(response.Result().Cookies()) != 0 || clockSamples != 1 {
				t.Fatal("Cookie GET failed or renewed Cookie", response.Code, data.events, clockSamples)
			}
			if scenario.path == "/admin/usermanage.html" && !reflect.DeepEqual(data.events, []string{"users", "identities"}) {
				t.Fatal("user Cookie GET did not query true provider", data.events)
			}
			if scenario.path == "/admin/forum.html" && !reflect.DeepEqual(data.events, []string{"classes", "posts"}) {
				t.Fatal("forum Cookie GET did not query true provider", data.events)
			}
		})
	}
}

func TestNativeAdminReadsPasswordPOSTRejectsMalformedBusinessAndCSRFBeforePrivateReads(t *testing.T) {
	for _, path := range []string{"/admin/usermanage.html", "/admin/forum.html"} {
		for _, scenario := range []string{"csrf", "business", "extra-field", "missing-password", "wrong-password", "query-action", "query-repeat", "form-repeat", "cookie-repeat", "utf8", "mime"} {
			t.Run(path+scenario, func(t *testing.T) {
				_, router, data, _, session := nativeAdminReadsTestFixture(t, "01")
				nativeAdminSiteTestServe(router, nativeAdminReadsRequest(path, session, false))
				token := nativeAdminReadsPasswordToken(t, session, path)
				data.events = nil
				form := url.Values{"action": {"authorize"}, "csrf": {token}, "needpassword": {"fixture-only"}}
				want := http.StatusBadRequest
				requestPath := path
				switch scenario {
				case "csrf":
					form.Set("csrf", "wrong")
					want = http.StatusForbidden
				case "business":
					form.Set("action", "softdelete")
				case "extra-field":
					form.Set("CommandType", "Lock")
				case "missing-password":
					form.Del("needpassword")
				case "wrong-password":
					form.Set("needpassword", "wrong")
					want = http.StatusForbidden
				case "query-action":
					requestPath += "?action=authorize"
				case "query-repeat":
					requestPath += "?q=one&q=two"
					want = http.StatusServiceUnavailable
					if path == "/admin/usermanage.html" {
						want = http.StatusBadRequest
					}
				case "form-repeat":
					form["needpassword"] = []string{"one", "two"}
					want = http.StatusServiceUnavailable
					if path == "/admin/usermanage.html" {
						want = http.StatusBadRequest
					}
				case "utf8":
					form.Set("needpassword", string([]byte{0xff}))
					want = http.StatusServiceUnavailable
					if path == "/admin/usermanage.html" {
						want = http.StatusBadRequest
					}
				case "mime":
					want = http.StatusUnsupportedMediaType
				}
				request := nativeAdminSiteTestRequest(http.MethodPost, requestPath, session.ID(), form)
				if scenario == "mime" {
					request.Header.Set("Content-Type", "application/json")
					request.Body = io.NopCloser(strings.NewReader(`{"action":"authorize"}`))
				}
				if scenario == "cookie-repeat" {
					request.AddCookie(&http.Cookie{Name: "GET7", Value: "one"})
					request.AddCookie(&http.Cookie{Name: "GET7", Value: "two"})
				}
				response := nativeAdminSiteTestServe(router, request)
				if response.Code != want || len(response.Result().Cookies()) != 0 || strings.Contains(response.Body.String(), "&lt;safe&gt;") {
					t.Fatal("invalid authorize POST leaked data/issued Cookie", response.Code, data.events, response.Header())
				}
				for _, event := range data.events {
					if event != "classes" {
						t.Fatal("invalid POST reached private reader", data.events)
					}
				}
				if scenario != "wrong-password" && len(data.events) != 0 {
					t.Fatal("invalid form reached permission query", data.events)
				}
			})
		}
	}
}

func TestNativeAdminReadsPasswordPOSTFreshRolesClassAndOwnerAreRechecked(t *testing.T) {
	for _, scenario := range []string{"role", "owner", "class", "global03"} {
		t.Run(scenario, func(t *testing.T) {
			role := "01"
			if scenario == "class" {
				role = "02"
			}
			if scenario == "global03" {
				role = "03"
			}
			_, router, data, accounts, session := nativeAdminReadsTestFixture(t, role)
			nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/forum.html", session, false))
			token := nativeAdminReadsPasswordToken(t, session, "/admin/forum.html")
			data.events = nil
			want := http.StatusFound
			switch scenario {
			case "role":
				accounts.account.Profile.ManagerLevel = "02"
			case "owner":
				accounts.account.Profile.LockUser = 1
			case "class", "global03":
				data.classes[0].Admin = "17"
				want = http.StatusForbidden
				if scenario == "global03" {
					want = http.StatusServiceUnavailable
				}
			}
			request := nativeAdminSiteTestRequest(http.MethodPost, "/admin/forum.html", session.ID(), url.Values{"action": {"authorize"}, "csrf": {token}, "needpassword": {"fixture-only"}})
			response := nativeAdminSiteTestServe(router, request)
			if response.Code != want || len(response.Result().Cookies()) != 0 {
				t.Fatal("stale role/class/owner admitted authorize", response.Code, data.events)
			}
			for _, event := range data.events {
				if event != "classes" {
					t.Fatal("revoked identity reached private List", data.events)
				}
			}
		})
	}
}

func TestNativeAdminReadsWrongSubmittedWithExistingCookieRetainsLatestFallback(t *testing.T) {
	for _, path := range []string{"/admin/usermanage.html", "/admin/forum.html"} {
		role := "01"
		if path == "/admin/forum.html" {
			role = "04"
		}
		controller, router, data, _, session := nativeAdminReadsTestFixture(t, role)
		nativeAdminSiteTestServe(router, nativeAdminReadsRequest(path, session, false))
		token := nativeAdminReadsPasswordToken(t, session, path)
		data.events = nil
		samples := 0
		controller.dependencies.Now = func() time.Time {
			samples++
			return time.Date(2026, 11, 16, 12, 0, 0, 0, legacy.Shanghai())
		}
		request := nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"action": {"authorize"}, "csrf": {token}, "needpassword": {"wrong"}})
		request.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
		response := nativeAdminSiteTestServe(router, request)
		if response.Code != http.StatusSeeOther || len(response.Result().Cookies()) != 0 || samples != 1 {
			t.Fatal("valid Cookie fallback altered/reissued Cookie", path, response.Code, samples, response.Header())
		}
		for _, event := range data.events {
			if event != "classes" {
				t.Fatal("fallback POST reached private read", data.events)
			}
		}
	}
}

func TestNativeAdminReadsNativeSortDirectionIncludesLatestBankAndRegTime(t *testing.T) {
	for _, column := range []string{"userid", "siteid", "username", "nickname", "managerlvl", "SessionTimeout", "LockUser", "sex", "RMB", "money", "myBankMoney", "expr", "mobile", "LastLoginTime", "RegTime", "endTime", "LoginTimes"} {
		for _, direction := range []string{"asc", "desc"} {
			t.Run(column+direction, func(t *testing.T) {
				_, router, data, _, session := nativeAdminReadsTestFixture(t, "01")
				query := url.Values{"sort": {column}, "direction": {direction}, "tb_page": {"2"}, "tb_pagecount": {"15"}, "TextBox3": {"<safe>"}}
				response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html?"+query.Encode(), session, true))
				body := response.Body.String()
				if response.Code != http.StatusOK || data.search.Sort != column || data.search.Ascending != (direction == "asc") || data.search.Nickname != "&lt;safe&gt;" || data.search.Page != 2 || data.search.PageSize != 15 {
					t.Fatal("native sorting ignored/changed filtering or paging", response.Code, data.search)
				}
				if !strings.Contains(body, `name="sort" value="`+column+`"`) || !strings.Contains(body, `name="direction" value="`+direction+`"`) || strings.Contains(body, "__EVENT") {
					t.Fatal("native renderer lost canonical sorting state", body)
				}
				data.events = nil
				response = nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
				if response.Code != http.StatusOK || data.search.Sort != column || data.search.Ascending != (direction == "asc") {
					t.Fatal("original Session sorting persistence changed", response.Code, data.search)
				}
			})
		}
	}
	for _, query := range []string{"sort=not-a-column&direction=asc", "sort=myBankMoney&direction=sideways", "sort=&direction=desc", "direction="} {
		_, router, data, _, session := nativeAdminReadsTestFixture(t, "01")
		response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html?"+query, session, true))
		if response.Code != http.StatusBadRequest || len(data.events) != 0 {
			t.Fatal("invalid native sorting reached user reader", query, response.Code, data.events)
		}
	}
}

func TestNativeAdminReadsGlobal04CannotUseMasterPasswordWithoutRealClassAdmin(t *testing.T) {
	controller, router, data, _, session := nativeAdminReadsTestFixture(t, "04")
	controller.dependencies.Settings = adminAuthenticationTestSettings(t, map[string]string{"KL_CHECKCODE": "actual-master"})
	data.classes[0].Admin = "17"
	nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/forum.html", session, false))
	token := nativeAdminReadsPasswordToken(t, session, "/admin/forum.html")
	data.events = nil
	response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPost, "/admin/forum.html", session.ID(), url.Values{"action": {"authorize"}, "csrf": {token}, "needpassword": {"actual-master"}}))
	if response.Code != http.StatusForbidden || len(response.Result().Cookies()) != 0 || !reflect.DeepEqual(data.events, []string{"classes"}) {
		t.Fatal("global04 was rewritten to role00/01 or fake classadmin", response.Code, data.events, response.Header())
	}
}

func TestNativeAdminReadsFreshDowngradeAndOwnerLockRejectBeforeReaders(t *testing.T) {
	for _, path := range []string{"/admin/usermanage.html", "/admin/forum.html"} {
		_, router, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
		accounts.account.Profile.ManagerLevel = "02"
		response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest(path, session, true))
		if response.Code != http.StatusFound || len(data.events) != 0 {
			t.Fatal("cached role overrode fresh actor", response.Code, data.events)
		}
		_, router, data, accounts, session = nativeAdminReadsTestFixture(t, "01")
		accounts.account.Profile.LockUser = 1
		response = nativeAdminSiteTestServe(router, nativeAdminReadsRequest(path, session, true))
		if response.Code != http.StatusFound || len(data.events) != 0 {
			t.Fatal("locked owner overrode fresh guard", response.Code, data.events)
		}
	}
}
