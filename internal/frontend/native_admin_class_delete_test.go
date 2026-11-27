package frontend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Synthetic ordinary tests, AUTHORED_NOTRUN. No test proves actual admission,
// password verification, SQL deletion, content preservation or runtime routing.
func adminDeleteTestRich(text string) *HomepageContent {
	return &HomepageContent{Template: `<span>{{index .Values "text"}}</span>`, Values: map[string]string{"text": text}}
}

func adminDeleteTestLink(path string, q url.Values) AdminClassDeleteLink {
	return AdminClassDeleteLink{URL: path + "?" + q.Encode()}
}

func adminDeleteTestView(ver string) AdminClassDeletePageView {
	v := AdminClassDeletePageView{PageContext: PageContext{SiteID: "1", ClassID: "2", SID: "opaque-fixture", Lang: "0", SiteName: "fixture"}, SiteID: "1", ClassID: "2", UserID: "3", SID: "opaque-fixture", Lang: "0", SourceVersion: ver, ID: "9", SelectedClassID: "2", ParentClassID: "0", ClassName: "actual-class", AdmissionConfirmed: true, DisplayConfirmed: true, SelectedConfirmed: true}
	v.Confirm = adminDeleteTestLink(adminClassDeletePath, url.Values{"action": {"godel"}, "id": {v.ID}, "siteid": {v.SiteID}, "classid": {v.ClassID}, "lpage": {""}})
	v.Return = adminDeleteTestLink("/admin/wapindexeditwap.html", url.Values{"siteid": {v.SiteID}, "classid": {v.ParentClassID}, "lpage": {""}, "id": {v.ID}})
	return v
}

func adminDeleteTestSuccess(ver string) AdminClassDeletePageView {
	v := adminDeleteTestView(ver)
	v.Action, v.Info = "godel", "OK"
	v.DeletionAttemptConfirmed, v.DeletionConfirmed = true, true
	v.Confirm = AdminClassDeleteLink{}
	return v
}

func adminDeleteTestGate(ver string, state AdminClassDeleteGateState) AdminClassDeleteGateView {
	v := AdminClassDeleteGateView{PageContext: PageContext{SiteID: "1", ClassID: "2", SID: "opaque-fixture", Lang: "0", SiteName: "fixture"}, State: state, SourceVersion: ver, Confirmed: true, Message: adminDeleteTestRich("REAL-GATE-FIXTURE"), Home: adminDeleteTestLink("/wapindex.html", url.Values{"siteid": {"1"}})}
	if state != AdminClassDeleteAccessDenied {
		v.Password = &MemberPasswordPrompt{FormActionURL: adminClassDeletePath, HiddenFields: []NativeHiddenField{{Name: "siteid", Value: "1"}, {Name: "classid", Value: "2"}, {Name: "sid", Value: "opaque-fixture"}, {Name: "action", Value: "godel"}, {Name: "id", Value: "9"}, {Name: "lpage", Value: ""}}, ClientIP: "127.0.0.1", ShowDisableHint: true}
	}
	return v
}

func adminDeleteTestHTML(t *testing.T, v AdminClassDeletePageView) string {
	t.Helper()
	var out bytes.Buffer
	if err := RenderAdminClassDeletePage(&out, context.Background(), v); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

type adminDeleteTestService struct {
	result  AdminClassDeletePageResult
	err     error
	request *http.Request
	calls   int
}

func (s *adminDeleteTestService) ResolveAdminClassDeletePage(ctx context.Context, r *http.Request) (AdminClassDeletePageResult, error) {
	s.request, s.calls = r, s.calls+1
	return s.result, s.err
}

func adminDeleteTestEngine(t *testing.T, s *adminDeleteTestService) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	f, err := NewAdminClassDeleteFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAdminClassDeleteOriginalCompleteVersionBranches(t *testing.T) {
	explanation := "\u8bf4\u660e:\u53ea\u5220\u9664\u680f\u76ee\uff0c\u680f\u76ee\u5bf9\u5e94\u7684\u5185\u5bb9\u5c06\u4e0d\u5220\u9664\uff0c\u9700\u8981\u5230\u5185\u5bb9\u7ba1\u7406\u540e\u53f0\u5220\u9664\u3002"
	for _, ver := range []string{"1", "2", "3", "4", "01", "other"} {
		v := adminDeleteTestView(ver)
		body := adminDeleteTestHTML(t, v)
		for _, want := range []string{explanation, "actual-class", "\u5220\u9664\u6b64\u680f\u76ee\uff1a", " \u5417\uff1f", `data-native-page="admin-class-delete"`, `data-kelin-unified="1"`, `class="kl-native"`, `class="kl-native-main kl-native-page"`} {
			if !strings.Contains(body, want) {
				t.Fatal("complete original deletion display lost", ver, want)
			}
		}
		if strings.Contains(body, `<div class="subtitle">`) != (ver != "1") || strings.Contains(body, `<div class="btBox">`) != (ver != "1") || strings.Contains(body, `<form`) || strings.Contains(body, "SWITCH") {
			t.Fatal("exact ver1/non1 branch or original no-form/GetVS boundary changed", ver)
		}
	}
}

func TestAdminClassDeleteOriginalThreeLanguageLabels(t *testing.T) {
	for _, row := range []struct{ lang, title, label, back string }{{"0", "\u5220\u9664\u680f\u76ee", "\u786e\u5b9a\u5220\u9664\uff01", "\u8fd4\u56de\u4e0a\u7ea7"}, {"1", "\u522a\u9664\u680f\u76ee", "\u786e\u5b9a\u5220\u9664\uff01", "\u8fd4\u56de\u4e0a\u7d1a"}, {"2", "Delete class", "submit", "Back to admin"}} {
		v := adminDeleteTestView("4")
		v.Lang, v.PageContext.Lang = row.lang, row.lang
		body := adminDeleteTestHTML(t, v)
		for _, text := range []string{row.title, row.label, row.back, "\u5220\u9664\u6b64\u680f\u76ee\uff1a"} {
			if !strings.Contains(body, text) {
				t.Fatal("original translated or literal label changed", row.lang, text)
			}
		}
	}
}

func TestAdminClassDeleteExceptionKeepsErrorBeforeConfirmationAndExplanation(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		v := adminDeleteTestView(ver)
		v.Action, v.DeletionAttemptConfirmed, v.Error = "godel", true, adminDeleteTestRich("ORIGINAL-EXCEPTION")
		body := adminDeleteTestHTML(t, v)
		if v.Info != "" || !strings.Contains(body, "ORIGINAL-EXCEPTION") || strings.Index(body, "ORIGINAL-EXCEPTION") >= strings.Index(body, "actual-class") || !strings.Contains(body, "action=godel") || !strings.Contains(body, "\u5185\u5bb9\u7ba1\u7406\u540e\u53f0\u5220\u9664") || strings.Contains(body, "\u5220\u9664\u6210\u529f") {
			t.Fatal("original exception/empty INFO confirmation flow changed")
		}
	}
}

func TestAdminClassDeleteSuccessKeepsExplanationAndOriginalParentReturn(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		body := adminDeleteTestHTML(t, adminDeleteTestSuccess(ver))
		if !strings.Contains(body, "\u5220\u9664\u6210\u529f\uff01") || !strings.Contains(body, "\u5185\u5bb9\u5c06\u4e0d\u5220\u9664") || !strings.Contains(body, "/admin/wapindexeditwap.html?") || strings.Contains(body, "action=godel") || strings.Contains(body, "actual-class") {
			t.Fatal("original success hides only confirmation and keeps explanation/return")
		}
	}
}

func TestAdminClassDeleteIDIsNotSelectedDeleteTargetAndOriginalLinksAreExact(t *testing.T) {
	v := adminDeleteTestView("4")
	confirm, _ := url.Parse(v.Confirm.URL)
	back, _ := url.Parse(v.Return.URL)
	if confirm.Query().Get("id") != "9" || confirm.Query().Get("classid") != "2" || back.Query().Get("classid") != "0" || back.Query().Get("id") != "9" || len(confirm.Query()["lpage"]) != 1 || confirm.Query().Get("lpage") != "" {
		t.Fatal("source request ID, selected class or parent/default context changed")
	}
	if err := ValidateAdminClassDeletePageView(v); err != nil {
		t.Fatal(err)
	}
	v.SelectedClassID = v.ID
	if ValidateAdminClassDeletePageView(v) == nil {
		t.Fatal("request ID replaced genuine selected deletion class")
	}
}

func TestAdminClassDeleteOriginalUnknownActionAndEmptyLPage(t *testing.T) {
	v := adminDeleteTestView("4")
	v.Action = "other"
	if body := adminDeleteTestHTML(t, v); !strings.Contains(body, "action=godel") {
		t.Fatal("non-godel action lost original confirmation")
	}
	v.LPage = "7"
	if ValidateAdminClassDeletePageView(v) == nil {
		t.Fatal("frontend invented pagination for unassigned original lpage")
	}
}

func TestAdminClassDeleteActualModelAndOutcomeReceiptsFailClosed(t *testing.T) {
	for i, mutate := range []func(*AdminClassDeletePageView){
		func(v *AdminClassDeletePageView) { v.AdmissionConfirmed = false },
		func(v *AdminClassDeletePageView) { v.DisplayConfirmed = false },
		func(v *AdminClassDeletePageView) { v.SelectedConfirmed = false },
		func(v *AdminClassDeletePageView) { v.SiteID = "9" },
		func(v *AdminClassDeletePageView) { v.ParentClassID = "-1" },
		func(v *AdminClassDeletePageView) { v.SourceVersion = "1\n" },
		func(v *AdminClassDeletePageView) { v.Info = "NULL" },
		func(v *AdminClassDeletePageView) { v.Action = "godel" },
		func(v *AdminClassDeletePageView) { v.DeletionConfirmed = true },
		func(v *AdminClassDeletePageView) { v.DeletionAttemptConfirmed = true },
		func(v *AdminClassDeletePageView) { v.Error = adminDeleteTestRich("invented-error") },
	} {
		v := adminDeleteTestView("4")
		mutate(&v)
		var out bytes.Buffer
		if RenderAdminClassDeletePage(&out, context.Background(), v) == nil || out.Len() != 0 {
			t.Fatal("invalid actual view emitted content", i)
		}
	}
	for _, mutate := range []func(*AdminClassDeletePageView){func(v *AdminClassDeletePageView) { v.Error = adminDeleteTestRich("unexpected") }, func(v *AdminClassDeletePageView) { v.Confirm = adminDeleteTestView("4").Confirm }, func(v *AdminClassDeletePageView) { v.Action = "other" }} {
		v := adminDeleteTestSuccess("4")
		mutate(&v)
		if ValidateAdminClassDeletePageView(v) == nil {
			t.Fatal("inconsistent deletion success accepted")
		}
	}
}

func TestAdminClassDeleteNativeDescriptorsNeverAddSIDAliasOrWrongParent(t *testing.T) {
	for _, mutate := range []func(*AdminClassDeletePageView){
		func(v *AdminClassDeletePageView) { v.Confirm.URL += "&sid=fixture" },
		func(v *AdminClassDeletePageView) { v.Confirm.URL = strings.Replace(v.Confirm.URL, ".html", ".aspx", 1) },
		func(v *AdminClassDeletePageView) {
			v.Return.URL = strings.Replace(v.Return.URL, "classid=0", "classid=2", 1)
		},
		func(v *AdminClassDeletePageView) { v.Return.URL += "&extra=1" },
	} {
		v := adminDeleteTestView("4")
		mutate(&v)
		if ValidateAdminClassDeletePageView(v) == nil {
			t.Fatal("changed original native descriptor accepted")
		}
	}
}

func TestAdminClassDeleteViewCloneOwnsErrorCustomAndExactEmptyShapes(t *testing.T) {
	v := adminDeleteTestView("4")
	v.Error = adminDeleteTestRich("BEFORE")
	v.PageContext.Stylesheets, v.PageContext.InlineCSS = []string{}, []string{}
	v.CustomLayout = &NativePageLayout{Template: "BEFORE"}
	clone := CloneAdminClassDeletePageView(v)
	if !reflect.DeepEqual(v, clone) || clone.Error == v.Error || clone.CustomLayout == v.CustomLayout {
		t.Fatal("view clone lost exact source shape or ownership")
	}
	v.Error.Values["text"], v.CustomLayout.Template = "AFTER", "AFTER"
	if clone.Error.Values["text"] != "BEFORE" || clone.CustomLayout.Template != "BEFORE" || clone.Error.Lists != nil {
		t.Fatal("view clone aliases source or canonicalized nil map")
	}
}

func TestAdminClassDeleteRealPasswordGatesCompleteVer1AndNonOne(t *testing.T) {
	for _, ver := range []string{"1", "2", "4", "01"} {
		for _, state := range []AdminClassDeleteGateState{AdminClassDeletePasswordRequired, AdminClassDeletePasswordRejected} {
			gate := adminDeleteTestGate(ver, state)
			var out bytes.Buffer
			if err := RenderAdminClassDeleteGate(&out, context.Background(), gate); err != nil {
				t.Fatal(err)
			}
			body := out.String()
			for _, want := range []string{"REAL-GATE-FIXTURE", `type="password"`, `name="needpassword"`, `method="post"`, `action="` + adminClassDeletePath + `"`, `name="action" value="godel"`, `name="id" value="9"`, `name="lpage" value=""`, `name="sid" value="opaque-fixture"`, `class="kl-native-main kl-native-page"`} {
				if !strings.Contains(body, want) {
					t.Fatal("real original gate context/control missing", want)
				}
			}
			if strings.Contains(body, "actual-class") || strings.Contains(body, "\u53ea\u5220\u9664\u680f\u76ee") || strings.Contains(body, "127.0.0.1") != (ver != "1") || strings.Contains(body, "KL_WAPAdmin_NeedPassWord") != (ver != "1") {
				t.Fatal("gate leaked normal content or changed original IP/hint branch")
			}
		}
	}
}

func TestAdminClassDeleteGateRejectsMissingPromptAndCredentialEcho(t *testing.T) {
	for _, mutate := range []func(*AdminClassDeleteGateView){
		func(v *AdminClassDeleteGateView) { v.Password = nil },
		func(v *AdminClassDeleteGateView) { v.Confirmed = false },
		func(v *AdminClassDeleteGateView) { v.Message = nil },
		func(v *AdminClassDeleteGateView) { v.SourceVersion = "4\n" },
		func(v *AdminClassDeleteGateView) { v.Password.FormActionURL = "/admin/addclasswap.html" },
		func(v *AdminClassDeleteGateView) {
			v.Password.HiddenFields = append(v.Password.HiddenFields, NativeHiddenField{Name: "needpassword", Value: "must-not-echo"})
		},
		func(v *AdminClassDeleteGateView) {
			v.Password.HiddenFields = append(v.Password.HiddenFields, NativeHiddenField{Name: "n", Value: "must-not-echo"})
		},
		func(v *AdminClassDeleteGateView) {
			v.Password.HiddenFields = append(v.Password.HiddenFields, NativeHiddenField{Name: "sessionid", Value: "must-not-echo"})
		},
		func(v *AdminClassDeleteGateView) { v.Return.URL = "/wapindex.html?siteid=1" },
	} {
		v := adminDeleteTestGate("4", AdminClassDeletePasswordRequired)
		mutate(&v)
		var out bytes.Buffer
		if RenderAdminClassDeleteGate(&out, context.Background(), v) == nil || out.Len() != 0 {
			t.Fatal("invalid or credential-bearing gate emitted content")
		}
	}
}

func TestAdminClassDeleteDeniedGateHasActualTipAndNoForm(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		gate := adminDeleteTestGate(ver, AdminClassDeleteAccessDenied)
		gate.Return = adminDeleteTestLink(adminClassDeletePath, url.Values{"siteid": {"1"}, "classid": {"2"}})
		var out bytes.Buffer
		if err := RenderAdminClassDeleteGate(&out, context.Background(), gate); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "REAL-GATE-FIXTURE") || strings.Contains(out.String(), `name="needpassword"`) || strings.Contains(out.String(), "actual-class") {
			t.Fatal("denied standalone tip changed or leaked view")
		}
		gate.Password = adminDeleteTestGate(ver, AdminClassDeletePasswordRequired).Password
		if ValidateAdminClassDeleteGateView(gate) == nil {
			t.Fatal("denied tip acquired password form")
		}
	}
}

func TestAdminClassDeleteGateCloneOwnsHiddenFieldsMessageAndEmptyMaps(t *testing.T) {
	gate := adminDeleteTestGate("4", AdminClassDeletePasswordRequired)
	gate.PageContext.InlineCSS = []string{}
	clone := CloneAdminClassDeleteGateView(gate)
	if !reflect.DeepEqual(gate, clone) || clone.Message == gate.Message || clone.Password == gate.Password || &clone.Password.HiddenFields[0] == &gate.Password.HiddenFields[0] {
		t.Fatal("gate clone changed source shape or ownership")
	}
	gate.Message.Values["text"], gate.Password.HiddenFields[0].Value = "AFTER", "AFTER"
	if clone.Message.Values["text"] != "REAL-GATE-FIXTURE" || clone.Password.HiddenFields[0].Value != "1" || clone.Message.Lists != nil {
		t.Fatal("gate clone aliases or canonicalizes source")
	}
}

func TestAdminClassDeleteRegistrarHasOnlyOriginalGetPostAndConflictIsAtomic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &adminDeleteTestService{}
	f, _ := NewAdminClassDeleteFrontend(s)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r := gin.New()
		r.Handle(method, adminClassDeletePath, func(*gin.Context) {})
		before := len(r.Routes())
		if f.RegisterNativeRoutes(r) == nil || len(r.Routes()) != before {
			t.Fatal("conflicting native owner partially registered")
		}
	}
	r := adminDeleteTestEngine(t, s)
	count := 0
	for _, route := range r.Routes() {
		if strings.HasPrefix(route.Path, "/admin/") {
			count++
			if route.Path != adminClassDeletePath || route.Method != http.MethodGet && route.Method != http.MethodPost {
				t.Fatal("invented admin deletion route")
			}
		}
	}
	if count != 2 {
		t.Fatal("original GET and same-page POST both required")
	}
}

func TestAdminClassDeleteOriginalRequestAndBodyReachResolverExactlyOnce(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		gate := adminDeleteTestGate("4", AdminClassDeletePasswordRejected)
		s := &adminDeleteTestService{result: AdminClassDeletePageResult{Status: 200, Gate: &gate}}
		r := adminDeleteTestEngine(t, s)
		req := httptest.NewRequest(method, adminClassDeletePath+"?action=godel&classid=2&siteid=1&id=9", strings.NewReader("needpassword=fixture&action=godel&id=9"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		out := httptest.NewRecorder()
		r.ServeHTTP(out, req)
		raw, err := io.ReadAll(req.Body)
		if out.Code != 200 || s.calls != 1 || s.request != req || req.Form != nil || req.PostForm != nil || err != nil || string(raw) != "needpassword=fixture&action=godel&id=9" {
			t.Fatal("frontend parsed or replaced original request/body", method)
		}
	}
}

func TestAdminClassDeleteRedirectTerminalIsPrivateZeroAndCredentialFree(t *testing.T) {
	for _, result := range []AdminClassDeletePageResult{{Status: 302, RedirectURL: "/wapindex.html?siteid=1"}, {Status: 302, RedirectURL: "/wapindex.html?siteid=1&sid=must-not-echo"}, {Status: 302, RedirectURL: "/wapindex.html?siteid=1", View: adminDeleteTestView("4")}} {
		s := &adminDeleteTestService{result: result}
		r := adminDeleteTestEngine(t, s)
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, adminClassDeletePath, nil))
		valid := reflect.DeepEqual(result.View, AdminClassDeletePageView{}) && !strings.Contains(result.RedirectURL, "sid=")
		if (out.Code == 302) != valid || strings.Contains(out.Body.String(), "actual-class") || strings.Contains(out.Body.String(), "must-not-echo") {
			t.Fatal("redirect boundary accepted private view or credentials")
		}
	}
}

func TestAdminClassDeleteExplicit401403415AdapterTerminalsStayZero(t *testing.T) {
	for _, status := range []int{401, 403, 415} {
		s := &adminDeleteTestService{result: AdminClassDeletePageResult{Status: status}}
		r := adminDeleteTestEngine(t, s)
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest(http.MethodPost, adminClassDeletePath, nil))
		if out.Code != status || out.Body.Len() != 0 || s.calls != 1 {
			t.Fatal("explicit zero-view adapter terminal became page/unavailable")
		}
	}
}

func TestAdminClassDeleteMixedGatePrivateViewNeverCommitsCookie(t *testing.T) {
	gate := adminDeleteTestGate("4", AdminClassDeletePasswordRequired)
	s := &adminDeleteTestService{result: AdminClassDeletePageResult{Status: 200, Gate: &gate, View: adminDeleteTestView("4"), SetCookies: []string{"fixture=value; Path=/"}}}
	r := adminDeleteTestEngine(t, s)
	out := httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodPost, adminClassDeletePath, nil))
	if out.Code == 200 || len(out.Header().Values("Set-Cookie")) != 0 || strings.Contains(out.Body.String(), "actual-class") {
		t.Fatal("mixed gate/private view or cookies committed")
	}
}

func TestAdminClassDeleteRenderFailureAndInvalidCookieAreCommitAtomic(t *testing.T) {
	for _, invalidCookie := range []bool{false, true} {
		v := adminDeleteTestView("4")
		cookies := []string{"fixture=value; Path=/"}
		if invalidCookie {
			cookies = []string{"fixture=value\r\nX-Fixture: no"}
		} else {
			v.SelectedConfirmed = false
		}
		s := &adminDeleteTestService{result: AdminClassDeletePageResult{Status: 200, View: v, SetCookies: cookies}}
		r := adminDeleteTestEngine(t, s)
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, adminClassDeletePath, nil))
		if out.Code == 200 || len(out.Header().Values("Set-Cookie")) != 0 || strings.Contains(out.Body.String(), "actual-class") {
			t.Fatal("render/cookie failure committed partial response")
		}
	}
}

func TestAdminClassDeleteCustomLayoutKeepsCompleteProtectedSlotsAndStrictMarkers(t *testing.T) {
	legal := `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native" data-fixture-delete="custom">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`
	v := adminDeleteTestView("4")
	v.CustomLayout = &NativePageLayout{Template: legal}
	if body := adminDeleteTestHTML(t, v); !strings.Contains(body, `data-fixture-delete="custom"`) || strings.Count(body, `class="kl-native-main kl-native-page"`) != 1 || !strings.Contains(body, "actual-class") {
		t.Fatal("custom deletion layout lost actual body or protected main")
	}
	gate := adminDeleteTestGate("4", AdminClassDeletePasswordRequired)
	gate.CustomLayout = &NativePageLayout{Template: legal}
	var out bytes.Buffer
	if err := RenderAdminClassDeleteGate(&out, context.Background(), gate); err != nil || !strings.Contains(out.String(), `data-fixture-delete="custom"`) {
		t.Fatal("custom standalone gate ignored", err)
	}
	for _, invalid := range []string{"<% legacy %>", strings.Replace(legal, `class="kl-native"`, `class="missing"`, 1), strings.Replace(legal, `{{template "native-page-body" .Page}}`, `<div class="kl-native-main"></div>{{template "native-page-body" .Page}}`, 1)} {
		v.CustomLayout = &NativePageLayout{Template: invalid}
		out.Reset()
		if RenderAdminClassDeletePage(&out, context.Background(), v) == nil || out.Len() != 0 {
			t.Fatal("invalid custom layout fell back or emitted body")
		}
	}
}

func TestAdminClassDeleteCancelledAndNilRenderInputsWriteNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if RenderAdminClassDeletePage(&out, ctx, adminDeleteTestView("4")) == nil || RenderAdminClassDeleteGate(&out, ctx, adminDeleteTestGate("4", AdminClassDeletePasswordRequired)) == nil || out.Len() != 0 {
		t.Fatal("cancelled renderer wrote content")
	}
	if RenderAdminClassDeletePage(nil, context.Background(), adminDeleteTestView("4")) == nil || RenderAdminClassDeletePage(&out, nil, adminDeleteTestView("4")) == nil {
		t.Fatal("missing writer/context accepted")
	}
}

func TestAdminClassDeleteProviderPrerequisitesAndErrorsFailClosed(t *testing.T) {
	var typedNil *adminDeleteTestService
	if _, err := NewAdminClassDeleteFrontend(typedNil); err == nil {
		t.Fatal("typed-nil provider accepted")
	}
	if _, err := NewAdminClassDeleteFrontend(nil); err == nil {
		t.Fatal("nil provider accepted")
	}
	s := &adminDeleteTestService{err: errors.New("fixture provider failure")}
	r := adminDeleteTestEngine(t, s)
	out := httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, adminClassDeletePath, nil))
	if out.Code == 200 || s.calls != 1 || strings.Contains(out.Body.String(), "actual-class") {
		t.Fatal("provider error acquired normal deletion view")
	}
}
