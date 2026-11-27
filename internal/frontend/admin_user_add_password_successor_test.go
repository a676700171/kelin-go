package frontend

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func adminAddPasswordFixture(outcome AdminUserAddOutcome) AdminUserAddView {
	return AdminUserAddView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "actual site", Lang: "0",
			Navigation: &NativeAccountNavigation{State: NativeAccountMember,
				LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000",
				LogoutURL: LogoutPath + "?siteid=1000", RegistrationPendingReason: "actual unavailable registration"}},
		Outcome: outcome,
		PasswordPrompt: &MemberPasswordPrompt{FormActionURL: AdminUserAddPath, ClientIP: "192.0.2.1", ShowDisableHint: true,
			HiddenFields: []NativeHiddenField{{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "csrf", Value: "actual-prompt-token"}}},
	}
}
func adminAddOnlyEngine(t *testing.T, service *adminEditorsAddServiceStub) *gin.Engine {
	t.Helper()
	f, err := NewAdminUserAddFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err = f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAdminUserAddOnlyConstructorAndRoutesKeepModifyAbsent(t *testing.T) {
	var typedNil *adminEditorsAddServiceStub
	for _, service := range []AdminUserAddPageService{nil, typedNil} {
		if _, err := NewAdminUserAddFrontend(service); err == nil {
			t.Fatal("missing add service accepted")
		}
	}
	var missing *AdminUserAddFrontend
	r := gin.New()
	if missing.RegisterNativeRoutes(r) == nil || (&AdminUserAddFrontend{}).RegisterNativeRoutes(r) == nil || len(r.Routes()) != 0 {
		t.Fatal("uninitialized add-only frontend changed routes")
	}
	add := &adminEditorsAddServiceStub{}
	f, err := NewAdminUserAddFrontend(add)
	if err != nil {
		t.Fatal(err)
	}
	if f.RegisterNativeRoutes(nil) == nil {
		t.Fatal("nil engine accepted")
	}
	if _, err = NewAdminUserEditorsFrontend(nil, add); err == nil {
		t.Fatal("paired constructor silently became add-only")
	}
	if err = f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	expected := map[string]bool{"GET " + AdminUserAddPath: true, "POST " + AdminUserAddPath: true,
		"GET " + AdminUserEditorsCSSPath: true, "GET " + AdminUserEditorsJSPath: true}
	if len(r.Routes()) != len(expected) {
		t.Fatal("add-only batch invented routes")
	}
	for _, route := range r.Routes() {
		if !expected[route.Method+" "+route.Path] {
			t.Fatal("unexpected add-only route", route)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, AdminUserModifyPath, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatal("unavailable modify capability was registered")
		}
	}
	if len(add.requests) != 0 {
		t.Fatal("modify path invoked the add service")
	}
	for _, item := range []struct{ path, contentType string }{{AdminUserEditorsCSSPath, "text/css"}, {AdminUserEditorsJSPath, "text/javascript"}} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, item.path, nil))
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), item.contentType) || rec.Body.Len() == 0 {
			t.Fatal("existing editor asset was not reused", item.path)
		}
	}
}

func TestAdminUserAddOnlyRegistrationIsAtomicAndKeepsPairedBatch(t *testing.T) {
	f, err := NewAdminUserAddFrontend(&adminEditorsAddServiceStub{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ method, path string }{{http.MethodGet, AdminUserAddPath}, {http.MethodPost, AdminUserAddPath},
		{http.MethodGet, AdminUserEditorsCSSPath}, {http.MethodGet, AdminUserEditorsJSPath}} {
		r := gin.New()
		r.Handle(item.method, item.path, func(c *gin.Context) { c.Status(http.StatusNoContent) })
		before := len(r.Routes())
		if f.RegisterNativeRoutes(r) == nil || len(r.Routes()) != before {
			t.Fatal("conflict caused a partial add-only batch", item)
		}
	}
	r := gin.New()
	r.GET(StylesheetPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	if err = f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	before := len(r.Routes())
	if before != 5 || f.RegisterNativeRoutes(r) == nil || len(r.Routes()) != before {
		t.Fatal("add-only duplicated or replaced site assets")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, StylesheetPath, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatal("site asset ownership changed")
	}
	paired, err := NewAdminUserEditorsFrontend(&adminEditorsModifyServiceStub{}, &adminEditorsAddServiceStub{})
	if err != nil {
		t.Fatal(err)
	}
	if paired.RegisterNativeRoutes(r) == nil || len(r.Routes()) != before {
		t.Fatal("paired upgrade hid a route conflict")
	}
	pairedEngine := gin.New()
	if err = paired.RegisterNativeRoutes(pairedEngine); err != nil || len(pairedEngine.Routes()) != 6 {
		t.Fatal("old paired batch changed", err)
	}
}

func TestAdminUserAddPasswordCommonPromptMatchesLatestSourceAndRepeats(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		for _, outcome := range []AdminUserAddOutcome{AdminUserAddPasswordRequired, AdminUserAddPasswordRejected} {
			v := adminAddPasswordFixture(outcome)
			v.Lang = lang
			v.PasswordPrompt.ClientIP = "192.0.2.1<ip>"
			before := adminAddPasswordFixture(outcome)
			before.Lang = lang
			before.PasswordPrompt.ClientIP = v.PasswordPrompt.ClientIP
			var first string
			for attempt := 0; attempt < 2; attempt++ {
				out := adminEditorsRenderedAdd(t, v)
				if attempt == 0 {
					first = out
				} else if out != first {
					t.Fatal("password render changed after executing its template")
				}
				if !reflect.DeepEqual(v, before) {
					t.Fatal("password renderer mutated the backend view")
				}
				for _, literal := range []string{
					"class=\"subtitle\"", "class=\"tip\"", "class=\"content\"", "class=\"ipline\"", "class=\"btBox\"", "class=\"bt1\"",
					"name=\"go\" action=\"/admin/add-user.html\" method=\"post\"",
					"\u8f93\u5165\u5bc6\u7801", "\u5f53\u524dIP:192.0.2.1&lt;ip&gt;",
					"\u5982\u679c\u8001\u662f\u63d0\u793a\u8f93\u5165\u5bc6\u7801\uff0c\u770bIP\u662f\u5426\u8001\u662f\u5728\u53d8\u3002",
					"KL_WAPAdmin_NeedPassWord\u8bbe\u4e3a1\u5173\u95ed\u3002",
				} {
					if !strings.Contains(out, literal) {
						t.Fatal("original common prompt binding omitted", literal)
					}
				}
				title, subtitle, home := "\u8bf7\u8f93\u5165\u5bc6\u7801", "\u6e29\u99a8\u63d0\u793a\uff1a", "\u8fd4\u56de\u9996\u9875"
				if lang == "1" {
					home = "\u8fd4\u56de\u9996\u9801"
				}
				if lang == "2" {
					title, subtitle, home = "show my password", "Tips:", "back Index"
				}
				for _, literal := range []string{"<title>" + title, subtitle, ">" + home + "</a>"} {
					if !strings.Contains(out, literal) {
						t.Fatal("original prompt language binding changed", lang, literal)
					}
				}
				message := "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a"
				if outcome == AdminUserAddPasswordRejected {
					message = "<b>\u5bc6\u7801\u9519\u8bef\uff01</b>"
				}
				if !strings.Contains(out, message) {
					t.Fatal("original required/rejected TIP changed", outcome, lang)
				}
				control := adminEditorsControl(t, out, "needpassword")
				if adminEditorsAttr(control, "type") != "password" || adminEditorsAttr(control, "value") != "" || adminEditorsAttr(control, "class") != "txt" {
					t.Fatal("original empty password control changed")
				}
				var submits []html.Token
				goNames, goForms := 0, 0
				for _, token := range adminEditorsTokens(t, out) {
					if adminEditorsAttr(token, "name") != "go" {
						continue
					}
					goNames++
					if token.Data == "form" {
						goForms++
					} else if token.Data == "input" && adminEditorsAttr(token, "type") == "submit" {
						submits = append(submits, token)
					} else {
						t.Fatal("original go name bound to a non-submit control")
					}
				}
				if goNames != 2 || goForms != 1 || len(submits) != 1 || adminEditorsAttr(submits[0], "class") != "btn" {
					t.Fatal("original password form/single submit count changed")
				}
				if adminEditorsAttr(submits[0], "value") != "\u786e\u5b9a" {
					t.Fatal("modern source confirmation was translated or replaced")
				}
				last := -1
				for _, field := range v.PasswordPrompt.HiddenFields {
					at := strings.Index(out, "name=\""+field.Name+"\"")
					if at <= last || adminEditorsAttr(adminEditorsControl(t, out, field.Name), "value") != field.Value {
						t.Fatal("actual safe hidden order/value changed")
					}
					last = at
				}
				for _, forbidden := range []string{"name=\"sid\"", "name=\"action\"", "value=\"goadd\"", "name=\"tousername\"", "name=\"topassword\"",
					"name=\"codecheck\"", "name=\"g\"", "name=\"f\"", ".aspx", "<anchor", "<ip>"} {
					if strings.Contains(out, forbidden) {
						t.Fatal("password prompt exposed registration or legacy data", forbidden)
					}
				}
				if _, err := adminUserAddTemplate.Clone(); err != nil {
					t.Fatal("password render executed the reusable base", err)
				}
			}
		}
	}
}

func TestAdminUserAddPasswordRejectsMixedOrSecretBindingsAtomically(t *testing.T) {
	changes := []func(*AdminUserAddView){
		func(v *AdminUserAddView) { v.PasswordPrompt = nil },
		func(v *AdminUserAddView) { v.Navigation = nil },
		func(v *AdminUserAddView) {
			v.Navigation.State = NativeAccountGuest
			v.Navigation.MyFileURL = ""
			v.Navigation.LogoutURL = ""
		},
		func(v *AdminUserAddView) { v.SID = "private-sid" },
		func(v *AdminUserAddView) { v.PasswordPrompt.ClientIP = "" },
		func(v *AdminUserAddView) { v.PasswordPrompt.ClientIP = string([]byte{0xff}) },
		func(v *AdminUserAddView) { v.PasswordPrompt.ShowDisableHint = false },
		func(v *AdminUserAddView) { v.PasswordPrompt.FormActionURL += "?siteid=1000" },
		func(v *AdminUserAddView) { v.PasswordPrompt.FormActionURL += "#main" },
		func(v *AdminUserAddView) { v.PasswordPrompt.FormActionURL = "/hjw/admin_WapReg.aspx" },
		func(v *AdminUserAddView) { v.PasswordPrompt.FormActionURL = AdminUserModifyPath },
		func(v *AdminUserAddView) { v.PasswordPrompt.HiddenFields = v.PasswordPrompt.HiddenFields[1:] },
		func(v *AdminUserAddView) { v.PasswordPrompt.HiddenFields[0].Value = "2000" },
		func(v *AdminUserAddView) { v.PasswordPrompt.HiddenFields[1].Value = "1" },
		func(v *AdminUserAddView) { v.PasswordPrompt.HiddenFields[2].Value = " " },
		func(v *AdminUserAddView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, v.PasswordPrompt.HiddenFields[0])
		},
		func(v *AdminUserAddView) { v.Form = adminEditorsAddFixture().Form },
		func(v *AdminUserAddView) { v.Receipt = &AdminUserAddReceipt{CreatedPassword: "suspended-new-password"} },
		func(v *AdminUserAddView) { v.ErrorText = "suspended-registration-error" },
		func(v *AdminUserAddView) { v.WaitingSeconds = "1" },
		func(v *AdminUserAddView) { v.MinimumUsernameLength = "3" },
		func(v *AdminUserAddView) { v.RegisterOwnerURL = "/admin/register-site.html?siteid=1000" },
	}
	for i, change := range changes {
		v := adminAddPasswordFixture(AdminUserAddPasswordRequired)
		change(&v)
		var out bytes.Buffer
		if RenderAdminUserAdd(&out, v) == nil || out.Len() != 0 {
			t.Fatal("unsafe password binding wrote bytes", i)
		}
	}
	for _, name := range []string{"sid", "SID", "SiteID", "CSRF", "action", "goadd", "newmember", "tositeid", "tousername", "tonickname", "topassword",
		"tomobile", "tosex", "toemail", "codecheck", "codechecks", "needpassword", "password", "go", "g", "n", "backurl"} {
		v := adminAddPasswordFixture(AdminUserAddPasswordRequired)
		v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, NativeHiddenField{Name: name, Value: "not-for-display"})
		var out bytes.Buffer
		if RenderAdminUserAdd(&out, v) == nil || out.Len() != 0 {
			t.Fatal("non-context field accepted", name)
		}
	}
	v := adminEditorsAddFixture()
	v.PasswordPrompt = adminAddPasswordFixture(AdminUserAddPasswordRequired).PasswordPrompt
	var out bytes.Buffer
	if RenderAdminUserAdd(&out, v) == nil || out.Len() != 0 {
		t.Fatal("normal registration accepted a password prompt")
	}
	source := adminAddPasswordFixture(AdminUserAddPasswordRequired)
	prompt, err := adminUserAddPasswordPrepare(source)
	if err != nil {
		t.Fatal(err)
	}
	source.PasswordPrompt.HiddenFields[0].Value = "2000"
	source.PasswordPrompt.ClientIP = "changed"
	if prompt.HiddenFields[0].Value != "1000" || prompt.ClientIP != "192.0.2.1" {
		t.Fatal("password snapshot aliases backend context")
	}
}

func TestAdminUserAddPasswordStatusAndBothMethodsForwardOneActualRequest(t *testing.T) {
	service := &adminEditorsAddServiceStub{}
	r := adminAddOnlyEngine(t, service)
	for _, item := range []struct {
		outcome AdminUserAddOutcome
		status  int
	}{
		{AdminUserAddPasswordRequired, http.StatusOK}, {AdminUserAddPasswordRejected, http.StatusForbidden},
	} {
		service.result = AdminUserAddResult{Status: item.status, View: adminAddPasswordFixture(item.outcome)}
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			raw := "needpassword=current-test-only&siteid=1000&classid=0&csrf=actual-prompt-token&go=confirm"
			req := httptest.NewRequest(method, AdminUserAddPath+"?siteid=1000&untouched=one%2Btwo", strings.NewReader(raw))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			before := len(service.requests)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != item.status || !strings.Contains(rec.Body.String(), "name=\"needpassword\"") {
				t.Fatal("real prompt status/render lost", item, method, rec.Code)
			}
			if len(service.requests) != before+1 || service.requests[before] != req || req.URL.RawQuery != "siteid=1000&untouched=one%2Btwo" || req.Form != nil || req.PostForm != nil {
				t.Fatal("frontend parsed or replaced the actual gate request")
			}
			unread, err := io.ReadAll(req.Body)
			if err != nil || string(unread) != raw {
				t.Fatal("frontend consumed service-owned credentials")
			}
			if rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), "current-test-only") {
				t.Fatal("password response was cacheable or reflected the request")
			}
		}
	}
}

func TestAdminUserAddPasswordMismatchAndRenderFailuresCannotCommitCookies(t *testing.T) {
	service := &adminEditorsAddServiceStub{}
	r := adminAddOnlyEngine(t, service)
	cases := []AdminUserAddResult{
		{Status: http.StatusForbidden, View: adminAddPasswordFixture(AdminUserAddPasswordRequired)},
		{Status: http.StatusOK, View: adminAddPasswordFixture(AdminUserAddPasswordRejected)},
		{Status: http.StatusUnauthorized, View: adminAddPasswordFixture(AdminUserAddPasswordRejected)},
		{Status: http.StatusTooManyRequests, View: adminAddPasswordFixture(AdminUserAddPasswordRequired)},
		{Status: http.StatusForbidden, View: adminEditorsAddFixture()},
	}
	bad := adminAddPasswordFixture(AdminUserAddPasswordRequired)
	bad.PasswordPrompt.HiddenFields = append(bad.PasswordPrompt.HiddenFields, NativeHiddenField{Name: "topassword", Value: "never-commit"})
	cases = append(cases, AdminUserAddResult{Status: http.StatusOK, View: bad})
	for _, result := range cases {
		result.SetCookies = []string{"candidate=never-commit; Path=/; HttpOnly; SameSite=Lax"}
		service.result = result
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, AdminUserAddPath, nil))
		if rec.Code != http.StatusServiceUnavailable || len(rec.Header().Values("Set-Cookie")) != 0 ||
			strings.Contains(rec.Body.String(), "never-commit") || strings.Contains(rec.Body.String(), "name=\"needpassword\"") {
			t.Fatal("failed gate projection committed cookie or form", rec.Code)
		}
	}
	service.err = errors.New("real gate source unavailable")
	service.result = AdminUserAddResult{Status: http.StatusOK, View: adminAddPasswordFixture(AdminUserAddPasswordRequired), SetCookies: []string{"candidate=never-commit; Path=/"}}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, AdminUserAddPath, nil))
	if rec.Code != http.StatusServiceUnavailable || len(rec.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("service error committed a gate cookie")
	}
}

func TestAdminUserAddPasswordValidationRedirectHasZeroViewAndNoImplicitAdd(t *testing.T) {
	service := &adminEditorsAddServiceStub{result: AdminUserAddResult{Status: http.StatusSeeOther, RedirectURL: AdminUserAddPath + "?siteid=1000&classid=0"}}
	r := adminAddOnlyEngine(t, service)
	req := httptest.NewRequest(http.MethodPost, AdminUserAddPath, strings.NewReader("needpassword=current-only&go=confirm"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != service.result.RedirectURL || len(service.requests) != 1 || req.Form != nil {
		t.Fatal("backend-only gate validation redirect was changed")
	}
	if strings.Contains(rec.Body.String(), "<form") || strings.Contains(rec.Body.String(), "current-only") || strings.Contains(rec.Header().Get("Location"), "goadd") {
		t.Fatal("gate validation implicitly submitted registration")
	}
	service.result.View = adminAddPasswordFixture(AdminUserAddPasswordRequired)
	service.result.SetCookies = []string{"candidate=must-not-commit; Path=/"}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, AdminUserAddPath, nil))
	if rec.Code != http.StatusServiceUnavailable || len(rec.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("redirect with a prompt view was accepted")
	}
}

func TestAdminUserAddPasswordCustomLayoutPreservesTheProtectedPrompt(t *testing.T) {
	v := adminAddPasswordFixture(AdminUserAddPasswordRejected)
	v.CustomLayout = &NativePageLayout{Template: "<!doctype html><html lang=\"{{.Layout.HTMLLang}}\" data-kelin-unified=\"1\"><head>{{template \"native-page-head\" .}}</head><body class=\"kl-native kl-native-reference\"><div class=\"original-common-wrapper\">{{template \"native-header\" .Layout}}{{template \"native-page-body\" .Page}}{{template \"native-footer\" .Layout}}</div></body></html>"}
	out := adminEditorsRenderedAdd(t, v)
	if !strings.Contains(out, "original-common-wrapper") || !strings.Contains(out, "name=\"needpassword\"") {
		t.Fatal("original custom document lost the gate body")
	}
	v.CustomLayout = &NativePageLayout{Template: strings.Replace(v.CustomLayout.Template, "{{template \"native-page-body\" .Page}}", "", 1)}
	var body bytes.Buffer
	if RenderAdminUserAdd(&body, v) == nil || body.Len() != 0 {
		t.Fatal("custom document bypassed the protected password prompt")
	}
}
