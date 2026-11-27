package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
)

// Refresh only this unit fixture's completed snapshot after selecting a role/menu.
func nativeAdminShellTestSnapshot(t *testing.T, session *ASPNETSession, actor *auth.UserModel, menu *auth.NativeAdminMenu) {
	t.Helper()
	defer session.LockRequest()()
	if !session.SetString("Cache:ManagerLvl", actor.ManagerLevel) || !session.SetAdminMenu(menu) {
		t.Fatal("fixture snapshot update failed")
	}
	generation, err := nativeAdminBeginLoginAttempt(session)
	if err != nil {
		t.Fatal(err)
	}
	sid, _ := session.GetString("Cache:SID")
	if err := nativeAdminPublishLoginProof(session, generation, actor.SiteID, actor.UserID, actor.ManagerLevel, sid); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminOriginalLoginControllerKeepsOriginalFieldsAndUnavailableActions(t *testing.T) {
	_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
	response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/login.html?pd=1", session.ID(), nil))
	for _, want := range []string{`form name="Login" id="Login" action="/admin/login.html" method="post"`, `name="ActionStatus" value="login"`, `id="admin-username" name="UserName"`, `id="admin-password" name="Password"`, `id="admin-checkcode" name="CheckCode"`, "name=\"bt\" value=\"\u7acb\u5373\u767b\u5f55\"", `class="tou"`, `id="left_hand"`, `id="right_hand"`, "value=\"\u6ce8\u518c\u7ad9\u957f\" disabled", "value=\"\u5fd8\u8bb0\u5bc6\u7801\" disabled"} {
		if !strings.Contains(response.Body.String(), want) {
			t.Fatal("original login control missing or guessed request pd", want)
		}
	}
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "data-register-url=") || strings.Contains(response.Body.String(), "data-recovery-url=") || len(accounts.events) != 0 || len(accounts.reads) != 0 || len(defaults.trace) != 0 {
		t.Fatal("original login controller activated unavailable feature or persistence")
	}
}

func TestNativeAdminOriginalTopUsesLiveOwnerAndActorWithoutExtraRead(t *testing.T) {
	_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
	owner := *accounts.account.Profile
	owner.SiteImg, owner.SiteName, owner.SiteVIP, owner.IsCheck = "NetImages/owner.gif", "owner title", "1", 1
	accounts.owner = &auth.Account{UserID: 7, Profile: &owner}
	accounts.account.UserID, accounts.account.Profile.UserID = 72, 72
	accounts.account.Profile.SiteImg, accounts.account.Profile.SiteName = "/NetImages/actor.gif", "actor title"
	accounts.account.Profile.SiteVIP, accounts.account.Profile.IsCheck = "0", 0
	code, _ := session.GetString("CheckCode")
	login := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPost, "/admin/login.html", session.ID(), url.Values{"ActionStatus": {"login"}, "UserName": {"fixture"}, "Password": {"fixture-only"}, "CheckCode": {code}}))
	if login.Code != http.StatusFound {
		t.Fatal("actor fixture did not complete actual native authentication", login.Code)
	}
	accounts.reads, accounts.events = nil, nil
	top := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/top.html?siteid=999&userid=888&siteVIP=0&isCheck=0", session.ID(), nil))
	if top.Code != http.StatusOK || !reflect.DeepEqual(accounts.reads, []int64{72, 7}) || len(accounts.events) != 0 || len(defaults.trace) != 0 {
		t.Fatal("top changed original actor/owner read order or added persistence", top.Code, accounts.reads, accounts.events)
	}
	for _, want := range []string{`src="/NetImages/owner.gif"`, `src="/NetImages/vip.gif"`, "fixture nick", "ID\uff1a72", "\u5185\u5bb9\u9700\u8981\u5ba1\u6838", `href="/admin/logout.html"`} {
		if !strings.Contains(top.Body.String(), want) {
			t.Fatal("top omitted admitted live owner/actor field", want)
		}
	}
	for _, unwanted := range []string{"/NetImages/actor.gif", "siteid=999", "userid=888", "\u516c\u544a\u4e0e\u6388\u6743\u5c55\u793a\u63a5\u7ebf\u5f85\u5b8c\u6210", "#check\"", `id="native-admin-quick-trigger"`} {
		if strings.Contains(top.Body.String(), unwanted) {
			t.Fatal("top invented data or activated unsupported original action", unwanted)
		}
	}
	if !session.SetString("Cache:strTitle", "") {
		t.Fatal("fixture title reset failed")
	}
	accounts.reads = nil
	index := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/index.html", session.ID(), nil))
	if index.Code != http.StatusOK || !strings.Contains(index.Body.String(), "<title>owner title</title>") || !strings.Contains(index.Body.String(), `src="/admin/welcome.html"`) || !reflect.DeepEqual(accounts.reads, []int64{72, 7}) {
		t.Fatal("original unavailable statistics did not use safe landing/live owner title", index.Code, accounts.reads)
	}
}

func TestNativeAdminOriginalTopDoesNotTreatZeroVIPOrRemoteLogoAsAvailable(t *testing.T) {
	_, router, accounts, _, session := nativeAdminSiteTestFixture(t)
	nativeAdminSiteTestLogin(t, router, session)
	accounts.account.Profile.SiteVIP = "0"
	accounts.account.Profile.SiteImg = "https://outside.test/logo.gif"
	accounts.account.Profile.IsCheck = 0
	accounts.reads = nil
	response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/top.html", session.ID(), nil))
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), `src="/NetImages/vip.gif"`) || strings.Contains(response.Body.String(), "outside.test") || !strings.Contains(response.Body.String(), "\u5185\u5bb9\u4e0d\u9700\u8981\u5ba1\u6838") || !reflect.DeepEqual(accounts.reads, []int64{7}) {
		t.Fatal("top exposed remote logo, zero VIP or invented owner read", response.Code, accounts.reads)
	}
}

func TestNativeAdminOriginalShellAvailabilityIsSuccessfulRegistrarAndRoleIntersection(t *testing.T) {
	site, router, accounts, _, session := nativeAdminSiteTestFixture(t)
	pathSet := make(map[string]bool)
	for _, route := range router.Routes() {
		pathSet[route.Path] = true
	}
	if len(site.registeredPaths) != 12 || !sort.StringsAreSorted(site.registeredPaths) {
		t.Fatal("registrar did not publish stable successful path snapshot", site.registeredPaths)
	}
	for _, registered := range site.registeredPaths {
		if !pathSet[registered] {
			t.Fatal("availability contains unregistered path", registered)
		}
	}
	for _, level := range []string{"00", "01", "03", "04"} {
		paths := site.nativeAdminShellAvailablePaths(level)
		for _, value := range paths {
			if value == "/admin/forum.html" || value == "/admin/usermanage.html" || value == nativeAdminOriginalShellCSSPath || value == "/admin/login.html" {
				t.Fatal("unregistered/irrelevant business path enabled", level, value)
			}
		}
		wantCount := 3
		if level == "00" || level == "01" {
			wantCount = 6
		}
		if len(paths) != wantCount {
			t.Fatal("role navigation intersection differs", level, paths)
		}
	}
	data := &nativeAdminReadsFixture{}
	reads, err := NewNativeAdminReads(NativeAdminReadsDependencies{Sessions: session.store, Accounts: accounts,
		Settings: site.dependencies.Settings, Matching: site.dependencies.Matching, Now: site.dependencies.Now, Users: data, Forum: data})
	if err != nil {
		t.Fatal(err)
	}
	dependencies := site.dependencies
	dependencies.Reads = reads
	withReads, err := NewNativeAdminSite(dependencies)
	if err != nil {
		t.Fatal(err)
	}
	fullRouter := gin.New()
	if err := withReads.RegisterNativeRoutes(fullRouter); err != nil {
		t.Fatal(err)
	}
	if len(withReads.registeredPaths) != 14 || !reflect.DeepEqual(withReads.nativeAdminShellAvailablePaths("04"), []string{"/admin/forum.html", "/admin/index.html", "/admin/logout.html", "/admin/welcome.html"}) {
		t.Fatal("qualified read registration was not reflected in forum role", withReads.registeredPaths)
	}
	nativeAdminSiteTestLogin(t, fullRouter, session)
	accounts.account.Profile.ManagerLevel = "04"
	nativeAdminShellTestSnapshot(t, session, accounts.account.Profile, nil)
	accounts.reads, accounts.events = nil, nil
	index := nativeAdminSiteTestServe(fullRouter, nativeAdminSiteTestRequest(http.MethodGet, "/admin/index.html", session.ID(), nil))
	if index.Code != http.StatusOK || !strings.Contains(index.Body.String(), `src="/admin/forum.html"`) || len(data.events) != 0 || len(accounts.events) != 0 || !reflect.DeepEqual(accounts.reads, []int64{7}) {
		t.Fatal("forum role landing invented statistics/data reads", index.Code, data.events, accounts.reads)
	}
}

func TestNativeAdminOriginalLeftPreservesSuperadminVisibilityAndActualSettingsPath(t *testing.T) {
	_, router, accounts, _, session := nativeAdminSiteTestFixture(t)
	nativeAdminSiteTestLogin(t, router, session)
	for _, level := range []string{"00", "01", "03", "04"} {
		accounts.account.Profile.ManagerLevel = level
		nativeAdminShellTestSnapshot(t, session, accounts.account.Profile, nil)
		response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/left.html?level=00", session.ID(), nil))
		if response.Code != http.StatusOK || strings.Contains(response.Body.String(), `id="sysadmins"`) != (level == "00") || strings.Contains(response.Body.String(), `href="/admin/sitebasetree.html"`) != (level == "00" || level == "01") {
			t.Fatal("left used posted role or hid actual original settings path", level, response.Code)
		}
		for _, missing := range []string{`href="/admin/siteinfo.html"`, `href="/admin/usermanage.html"`, `href="/bbs/systemindex.html"`, `href="/admin/forum.html"`} {
			if strings.Contains(response.Body.String(), missing) {
				t.Fatal("left activated an unregistered/shortcut path", level, missing)
			}
		}
	}
}

func TestNativeAdminOriginalAssignedMenuFiltersUnregisteredAndRoleDeniedTargets(t *testing.T) {
	_, router, accounts, _, session := nativeAdminSiteTestFixture(t)
	nativeAdminSiteTestLogin(t, router, session)
	menu := &auth.NativeAdminMenu{ID: 2, SiteID: 7, UserIDs: ",7,", Content: `[{"name":"assigned original","smalllistVo":[{"name":"real settings","url":"sitebasetree.aspx","img":"NetImages/left/sitegif.gif"},{"name":"unregistered info","url":"/admin/siteinfo.html","img":"https://outside.test/logo.gif"}]}]`}
	for _, level := range []string{"01", "04"} {
		accounts.account.Profile.ManagerLevel = level
		nativeAdminShellTestSnapshot(t, session, accounts.account.Profile, menu)
		accounts.reads, accounts.events = nil, nil
		left := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/left.html", session.ID(), nil))
		if left.Code != http.StatusOK || !strings.Contains(left.Body.String(), "assigned original") || !strings.Contains(left.Body.String(), `src="/NetImages/left/sitegif.gif"`) || strings.Contains(left.Body.String(), "outside.test") || strings.Contains(left.Body.String(), `href="/admin/siteinfo.html"`) || strings.Contains(left.Body.String(), `href="/admin/sitebasetree.html"`) != (level == "01") || !reflect.DeepEqual(accounts.reads, []int64{7}) || len(accounts.events) != 0 {
			t.Fatal("assigned original menu escaped role/registrar/image filter", level, left.Code, accounts.reads)
		}
		top := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/top.html", session.ID(), nil))
		if top.Code != http.StatusOK || strings.Contains(top.Body.String(), `src="/NetImages/kuaijie.gif"`) || strings.Contains(top.Body.String(), `src="/NetImages/zhishi.gif"`) || strings.Contains(top.Body.String(), `id="Div1"`) {
			t.Fatal("assigned original top exposed nonassigned shortcut/certificate controls", level)
		}
	}
}

func TestNativeAdminOriginalMalformedAssignedMenuIsUnavailableNotDefaultMenu(t *testing.T) {
	_, router, accounts, _, session := nativeAdminSiteTestFixture(t)
	nativeAdminSiteTestLogin(t, router, session)
	menu := &auth.NativeAdminMenu{ID: 2, SiteID: 7, UserIDs: ",7,", Content: `{"not":"an array"}`}
	nativeAdminShellTestSnapshot(t, session, accounts.account.Profile, menu)
	for _, target := range []string{"/admin/index.html", "/admin/top.html", "/admin/left.html"} {
		accounts.reads, accounts.events = nil, nil
		response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, target, session.ID(), nil))
		if response.Code != http.StatusServiceUnavailable || response.Header().Get("Location") != "" || strings.Contains(response.Body.String(), `href="/admin/sitebasetree.html"`) || len(accounts.events) != 0 || !reflect.DeepEqual(accounts.reads, []int64{7}) {
			t.Fatal("broken assigned menu became a default/success shell", target, response.Code, accounts.reads)
		}
	}
	defer session.LockRequest()()
	if _, _, ok := nativeAdminLoginIdentity(session); !ok {
		t.Fatal("presentation parse error rewrote completed authority")
	}
}

func TestNativeAdminShellLocalImageAllowsOnlyCleanLocalResources(t *testing.T) {
	for input, want := range map[string]string{"NetImages/site.gif": "/NetImages/site.gif", "/NetImages/site.gif?v=1": "/NetImages/site.gif?v=1", "": ""} {
		if got := nativeAdminShellLocalImage(input); got != want {
			t.Fatal("local image normalization differs", input, got)
		}
	}
	for _, input := range []string{"https://outside.test/a.gif", "//outside.test/a.gif", "data:image/png;base64,eA==", "javascript:alert(1)", "/NetImages/../a.gif", "/NetImages/%2e%2e/a.gif", "/NetImages//a.gif", "NetImages\\a.gif", "/a.gif#fragment", "/a.gif\r\nHeader:value"} {
		if got := nativeAdminShellLocalImage(input); got != "" {
			t.Fatal("untrusted image accepted", input, got)
		}
	}
}

func TestNativeAdminShellOwnerSinkRemainsEmptyUntilOriginalAdmissionCompletes(t *testing.T) {
	site, _, accounts, _, session := nativeAdminSiteTestFixture(t)
	defer session.LockRequest()()
	page := &adminPageContext{session: session}
	var owner *auth.UserModel
	if actor, ok, err := site.identity(context.Background(), page, &owner); err != nil || ok || actor != nil || owner != nil || len(accounts.reads) != 0 {
		t.Fatal("owner presentation read preceded complete native proof", actor, ok, err, owner)
	}
}
