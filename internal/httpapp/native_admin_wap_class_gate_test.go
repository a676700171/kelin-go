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

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func nativeAdminWAPGateTestPage() nativeMemberResolvedPage {
	return nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "7", SID: "actual-request-sid", SiteName: "actual site", Lang: "0"},
		display: auth.NativeMemberDisplay{Ver: legacy.TextFromString("3"), Lang: legacy.TextFromString("0")}, ip: "127.0.0.1",
		user: &auth.UserInfo{ManagerLevel: "01"}, layout: &frontend.NativePageLayout{Template: "actual selected view shell"}}
}

func TestNativeAdminWAPGateUsesActualSnapshotAndNeverEchoesPassword(t *testing.T) {
	page := nativeAdminWAPGateTestPage()
	values, err := legacy.ParseRequestValues("siteid=1000&classid=7&action=gomod&classname=query-first&needpassword=private-query", []byte("classname=form-second&needpassword=private-form&password=class-secret&n=renamed-secret&g=submit"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	gate, err := nativeAdminWAPGateView(page, values, NativeAdminWAPLayoutPath, frontend.AdminLayoutClassPasswordRequired, "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a<br/>", false)
	if err != nil {
		t.Fatal(err)
	}
	if gate.Password == nil || gate.Password.FormActionURL != NativeAdminWAPLayoutPath || gate.Password.ClientIP != page.ip || !gate.Password.ShowDisableHint || gate.Home.URL != "/wapindex.html?siteid=1000" || gate.Return.URL != "" || gate.CustomLayout == page.layout || !reflect.DeepEqual(gate.CustomLayout, page.layout) {
		t.Fatal("actual same-page gate/layout/IP/home projection changed", gate)
	}
	fields := map[string]string{}
	for _, field := range gate.Password.HiddenFields {
		if nativeAdminWAPGateSecret(field.Name) {
			t.Fatal("gate echoed credential/control", field.Name)
		}
		fields[field.Name] = field.Value
	}
	if fields["classname"] != "query-first" || fields["action"] != "gomod" || fields["sid"] != page.context.SID || fields["siteid"] != "1000" || fields["classid"] != "7" {
		t.Fatal("gate reread/merged differently or invented actual context", fields)
	}
	if err := frontend.ValidateAdminLayoutClassGateView(frontend.AdminLayoutClassLayout, *gate); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminWAPRejectedAndDeniedGatesKeepOriginalIndependentBranches(t *testing.T) {
	page := nativeAdminWAPGateTestPage()
	rejected, err := nativeAdminWAPGateView(page, legacy.RequestValues{}, NativeAdminWAPClassAddPath, frontend.AdminLayoutClassPasswordRejected, "<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>", false)
	if err != nil || rejected.Password == nil || rejected.Message.Template != "<b>{{.Values.gate}}</b><br>" {
		t.Fatal("original rejected bold TIP was escaped as literal markup", rejected, err)
	}
	for _, path := range []string{NativeAdminWAPLayoutPath, NativeAdminWAPClassAddPath, NativeAdminWAPClassModifyPath} {
		denied, err := nativeAdminWAPGateView(page, legacy.RequestValues{}, path, frontend.AdminLayoutClassAccessDenied, "actual denial", true)
		if err != nil || denied.Password != nil || denied.CustomLayout != nil || denied.Message.Values["error0"] != "actual denial" {
			t.Fatal("denied tip reused password/private view layout", denied, err)
		}
		back, err := url.Parse(denied.Return.URL)
		if err != nil || back.Query().Get("siteid") != "1000" {
			t.Fatal("denied original return changed", denied)
		}
		if path == NativeAdminWAPLayoutPath {
			if back.Path != "/admin/basesitemodifywml.html" || len(back.Query()) != 1 {
				t.Fatal("07 original management return changed", denied.Return)
			}
		} else if back.Path != path || back.Query().Get("classid") != "7" {
			t.Fatal("editor denied return changed own class scope", denied.Return)
		}
	}
	early, err := nativeAdminWAPGateView(page, legacy.RequestValues{}, NativeAdminWAPClassAddPath, frontend.AdminLayoutClassAccessDenied, "actual early admission notice", false)
	if err != nil || early.Return.URL != "" {
		t.Fatal("base-page empty backurl acquired a fabricated return", early, err)
	}
}

func TestNativeAdminWAPGateNestedReturnRejectsCredentialAndScopeChanges(t *testing.T) {
	good, err := nativeAdminWAPGateBackURL("/hjw/addClassWAP.aspx?siteid=1000&classid=7", "1000", 0)
	if err != nil || good != NativeAdminWAPClassAddPath+"?classid=7&siteid=1000" {
		t.Fatal("pinned original target did not migrate", good, err)
	}
	for _, raw := range []string{
		"/admin/addclasswap.html?siteid=2000&classid=7", "/admin/addclasswap.html?siteid=1000&needpassword=secret",
		"/admin/addclasswap.html?siteid=1000&n=secret", "/admin/addclasswap.html?siteid=1000&sid=secret",
		"/admin/addclasswap.html?siteid=1000&backurl=" + url.QueryEscape("/admin/modifyclasswap.html?siteid=1000&logpass=secret"),
		"/hjw/unknown.aspx?siteid=1000", "https://example.invalid/admin/addclasswap.html?siteid=1000",
	} {
		if _, err := nativeAdminWAPGateBackURL(raw, "1000", 0); err == nil {
			t.Fatal("gate accepted nested credential/unproven target/scope", raw)
		}
	}
}

type nativeAdminWAPUnreadBody struct{ reads int }

func (b *nativeAdminWAPUnreadBody) Read([]byte) (int, error) {
	b.reads++
	return 0, errors.New("request body must stay untouched at MIME rejection")
}
func (*nativeAdminWAPUnreadBody) Close() error { return nil }

func TestNativeAdminWAP07POSTMIMERejectionIsExplicitZeroViewNativeTerminal(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := repository.Users{DB: db, Timeout: time.Second}
	pool := repository.NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second}
	pages := NativeMemberPages{Profiles: users, Classes: users, Requests: NativeMemberRequestResolver{Sites: users}, Settings: &legacy.AppSettings{},
		Matching:    auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }},
		Application: &auth.WAPApplicationState{}, Prelude: &NativeMemberPreludeExecutor{Store: NativeMemberCommonEffectsAdapter{Repository: repository.NativeMemberCommonEffectsRepository{DB: db}}}}
	service, err := NewNativeAdminWAPClassService(pages, &ASPNETSessionStore{}, repository.NativeAdminClassRepository{Pool: pool}, auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { t.Fatal("MIME terminal evaluated password clock"); return time.Time{}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	provider := &NativeAdminLayoutClassProvider{Class: service, Presentation: &NativeGamesPagePresentation{}}
	u, _ := url.Parse(NativeAdminWAPLayoutPath)
	body := &nativeAdminWAPUnreadBody{}
	r := &http.Request{Method: http.MethodPost, URL: u, Header: http.Header{"Content-Type": {"application/json"}}, Body: body}
	result, err := provider.ResolveAdminLayoutClassPage(context.Background(), r, frontend.AdminLayoutClassLayout)
	if err != nil || result.Status != http.StatusForbidden || result.Gate != nil || result.RedirectURL != "" || result.ModuleUnavailable != nil || !reflect.DeepEqual(result.View, frontend.AdminLayoutClassPageView{}) || body.reads != 0 {
		t.Fatal("07 POST was rejected as invalid owner or MIME status entered an ordinary view", result, err, body.reads)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("MIME terminal performed a SQL query", err)
	}
	var _ io.ReadCloser = body
}

func TestNativeAdminWAPRegistrarRequiresAllThreeGETAndPOSTHandlers(t *testing.T) {
	engine := gin.New()
	admin := &NativeAdminSite{registeredEngine: engine}
	owner := &NativeAdminLayoutClassRegistrar{admin: admin, engine: engine}
	admin.layoutClassRoutes = owner
	for _, path := range []string{NativeAdminWAPLayoutPath, NativeAdminWAPClassAddPath, NativeAdminWAPClassModifyPath} {
		engine.GET(path, func(*gin.Context) {})
		if path != NativeAdminWAPLayoutPath {
			engine.POST(path, func(*gin.Context) {})
		}
	}
	if owner.registered() {
		t.Fatal("settings claimed installed 07 capability without the real same-page password POST")
	}
	engine.POST(NativeAdminWAPLayoutPath, func(*gin.Context) {})
	if !owner.registered() {
		t.Fatal("all actual native GET/POST handlers were not recognized")
	}
	other := gin.New()
	for _, path := range []string{NativeAdminWAPLayoutPath, NativeAdminWAPClassAddPath, NativeAdminWAPClassModifyPath} {
		other.GET(path, func(*gin.Context) {})
		other.POST(path, func(*gin.Context) {})
	}
	owner.engine = other
	if owner.registered() {
		t.Fatal("same route strings on another engine manufactured settings capabilities")
	}
}

func TestNativeAdminWAPSettingsNeverAdvertisesMissing07POSTOrOtherEngine(t *testing.T) {
	s, engine, _, _, session := nativeAdminSiteTestFixture(t)
	nativeAdminSiteTestLogin(t, engine, session)
	owner := &NativeAdminLayoutClassRegistrar{admin: s, engine: engine}
	s.layoutClassRoutes = owner
	engine.GET(NativeAdminWAPSettingsPath, owner.mobileSettingsHandler)
	engine.POST(NativeAdminWAPSettingsPath, owner.mobileSettingsHandler)
	for _, path := range []string{NativeAdminWAPLayoutPath, NativeAdminWAPClassAddPath, NativeAdminWAPClassModifyPath} {
		engine.GET(path, func(*gin.Context) {})
		if path != NativeAdminWAPLayoutPath {
			engine.POST(path, func(*gin.Context) {})
		}
	}
	page := nativeAdminWAPGateTestPage()
	page.layout = nil
	page.envelope.Site = &auth.SiteInfo{SiteID: 1000}
	page.user.UserID = 1000
	values, err := legacy.ParseRequestValues("siteid=999&sid=untrusted", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	// Synthetic post-gate continuation fixture, not evidence that the member
	// resolver admitted these supplied credentials. The production handler
	// obtains this result only from its actual Class/Pages/gate request lease.
	result := &NativeAdminWAPClassPageResult{Status: http.StatusOK, resolved: &page, requestValues: values}
	renderMobile := func() (string, error) {
		r, err := owner.mobileSettingsResponse(context.Background(), result)
		return string(r.Body), err
	}
	if body, err := renderMobile(); err == nil || body != "" {
		t.Fatal("mobile settings advertised 07 without same-page POST")
	}
	engine.POST(NativeAdminWAPLayoutPath, func(*gin.Context) {})
	body, err := renderMobile()
	if err != nil || !strings.Contains(body, `data-native-page="admin-settings-mobile"`) || !strings.Contains(body, `data-settings-key="layout_one" href="`+NativeAdminWAPLayoutPath+`?`) || strings.Contains(body, "untrusted") || strings.Contains(body, "siteid=999") {
		t.Fatal("actual six-handler capability failed or reflected submitted settings scope")
	}
	desktop, err := s.settingsTree(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, "/admin/sitebasetree.html", session.ID(), nil))
	if err != nil || strings.Contains(string(desktop.Body), `data-settings-key="layout_one"`) {
		t.Fatal("mobile 07 was added to original desktop inventory", err)
	}
	owner.engine = gin.New()
	if body, err := renderMobile(); err == nil || body != "" {
		t.Fatal("settings advertised route capability from another engine")
	}

	witness := &render.NativeAdminSettingsLayoutOwner{SiteID: "1000", SID: "actual-request-sid"}
	good := render.NativeAdminSettingsCapability{URL: nativeAdminLayoutLink(NativeAdminWAPLayoutPath, "1000", "0", "sid", witness.SID).URL, Registered: true, LayoutOwner: witness}
	checkMenu := func(key string, capability render.NativeAdminSettingsCapability) string {
		return render.NativeAdminSettingsMobileBody(render.NativeAdminSettingsScope{Links: map[string]render.NativeAdminSettingsCapability{key: capability}})
	}
	if !strings.Contains(checkMenu("layout_one", good), `data-settings-key="layout_one" href="`) {
		t.Fatal("positive witnessed mobile menu did not contain real 07")
	}
	for _, tc := range []struct {
		name, key, raw string
		owner          *render.NativeAdminSettingsLayoutOwner
		registered     bool
	}{
		{"unwitnessed", "layout_one", good.URL, nil, true},
		{"other-menu", "defaults", good.URL, witness, true},
		{"other-path", "layout_one", strings.Replace(good.URL, NativeAdminWAPLayoutPath, NativeAdminWAPClassAddPath, 1), witness, true},
		{"submitted-site", "layout_one", strings.Replace(good.URL, "siteid=1000", "siteid=999", 1), witness, true},
		{"submitted-sid", "layout_one", strings.Replace(good.URL, witness.SID, "untrusted", 1), witness, true},
		{"duplicate-site", "layout_one", good.URL + "&siteid=1000", witness, true},
		{"extra-query", "layout_one", good.URL + "&action=gomod", witness, true},
		{"unregistered", "layout_one", good.URL, witness, false},
		{"raw-space", "layout_one", " " + good.URL, witness, true},
		{"raw-tab", "layout_one", good.URL + "\t", witness, true},
		{"raw-crlf", "layout_one", good.URL + "\r\n", witness, true},
		{"raw-backslash", "layout_one", good.URL + "\\", witness, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := checkMenu(tc.key, render.NativeAdminSettingsCapability{URL: tc.raw, Registered: tc.registered, LayoutOwner: tc.owner})
			if !strings.Contains(output, `data-settings-key="layout_one"`) || strings.Contains(output, `data-settings-key="`+tc.key+`" href="`) {
				t.Fatal("nonvacuous mobile owner rejection failed", tc.name)
			}
		})
	}
}
