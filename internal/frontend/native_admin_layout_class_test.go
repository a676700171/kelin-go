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

// Synthetic ordinary tests, AUTHORED_NOTRUN. No assertion here proves a real
// authorization, model read, cache clear, class mutation or original converter.
func adminLayoutTestRich(s string) *HomepageContent {
	return &HomepageContent{Template: `<span>{{index .Values "text"}}</span>`, Values: map[string]string{"text": s}}
}

func adminLayoutTestLink(path string, q url.Values) AdminLayoutClassLink {
	return AdminLayoutClassLink{URL: path + "?" + q.Encode()}
}
func adminLayoutTestString(s string) *string { return &s }

func adminLayoutTestView(k AdminLayoutClassPageKind, ver string) AdminLayoutClassPageView {
	v := AdminLayoutClassPageView{PageContext: PageContext{SiteID: "1", ClassID: "2", SID: "opaque-fixture", SiteName: "fixture", Lang: "0"}, Kind: k, SiteID: "1", ClassID: "2", SID: "opaque-fixture", UserID: "3", Lang: "0", SourceVersion: ver, Random: "r7", AdmissionConfirmed: true, DisplayConfirmed: true, VersionSwitchConfirmed: k == AdminLayoutClassLayout || ver == "1"}
	if v.VersionSwitchConfirmed {
		v.VersionSwitch = adminLayoutTestRich("SWITCH")
	}
	q := func(class string, pairs ...string) url.Values { return adminLayoutClassQuery(v, class, pairs...) }
	l := func(path string, pairs ...string) AdminLayoutClassLink {
		return adminLayoutTestLink(path, q(v.ClassID, pairs...))
	}
	if k == AdminLayoutClassLayout {
		p := &AdminLayoutClassLayoutView{SelectedConfirmed: true, ChildrenConfirmed: true, CacheClearedConfirmed: true, WholeConversionConfirmed: true, Selected: AdminLayoutClassSelected{ClassID: "2", ParentID: "0", ClassName: "selected", Position: "right", SiteList: 1, SiteImage: adminLayoutTestString("UploadFiles/no.gif"), Introduce: adminLayoutTestString("<b>INTRO</b>"), SiteDownTip: adminLayoutTestString("<b>DOWN</b>")}}
		p.Management = adminLayoutTestLink("/admin/basesitemodifywml.html", url.Values{"siteid": {"1"}})
		p.CSS = l("/wapstyle/style_list01.html", "sid", v.SID)
		p.Browse = l("/wapindex.html")
		if ver == "1" {
			p.PositionLeft = l(adminLayoutClassPath(k), "action", "updpostion", "siteposition", "left")
			p.PositionCenter = l(adminLayoutClassPath(k), "action", "updpostion", "siteposition", "center")
			p.PositionRight = l(adminLayoutClassPath(k), "action", "updpostion", "siteposition", "right")
		}
		p.AddClass = l("/admin/addclasswap.html")
		p.Cache = l("/admin/applicationadmin.html", "action", "remove")
		p.GlobalTop = l("/admin/addtopwapall.html")
		p.Logo = l("/admin/addpicwap.html")
		p.ShowHide = l(adminLayoutClassPath(k), "action", "isclose", "values", "1")
		p.MyFile = l("/admin/myfile_towap.html")
		back := "/admin/wapindexeditwap.html?siteid=1&classid=2"
		p.Skin = adminLayoutTestLink("/wapstyle/skin.html", url.Values{"siteid": {"1"}, "backurl": {back}})
		p.Language = adminLayoutTestLink("/wapstyle/lang.html", url.Values{"siteid": {"1"}, "backurl": {back}})
		p.MobileAgent = adminLayoutTestLink("/wapstyle/mobileua.html", url.Values{"siteid": {"1"}, "backurl": {back}})
		p.Top = l("/admin/addtopwap.html")
		p.Bottom = l("/admin/adddownwap.html")
		p.GlobalBottom = l("/admin/adddownwapall.html")
		p.Parent = adminLayoutTestLink(adminLayoutClassPath(k), q("0"))
		p.Root = p.Parent
		for _, id := range []string{"5", "4"} {
			p.Children = append(p.Children, AdminLayoutClassChild{ClassID: id, ClassName: "child" + id, TypePath: "actual/path" + id, SiteRowRemark: adminLayoutTestString("[br]ROW" + id), Insert: adminLayoutTestLink("/admin/addrowinfowap.html", q(id)), Modify: adminLayoutTestLink("/admin/modifyclasswap.html", q(id)), Layout: adminLayoutTestLink(adminLayoutClassPath(k), q(id, "path", "actual/path"+id))})
		}
		v.Layout = p
		return v
	}
	p := AdminLayoutClassEditorCommon{ValuesConfirmed: true, CategoriesConfirmed: true, FormOperationConfirmed: true, Fields: AdminLayoutClassFields{ClassName: "actual-name", TypeID: "7", IsModel: "19", AdminUsername: "fixture-id|fixture-id2", Rank: "11", NeedMoney: "12", SubMoney: "13", AllowUser: "8|9", Password: "actual-fixture-text", IsHidden: "1"}, Categories: []AdminLayoutClassCategory{{"7", "module7"}, {"8", "module8"}, {"7", "repeat7"}}}
	p.MemberIdentity = adminLayoutTestLink("/bbs/smalltypelist.html", url.Values{"siteid": {"1"}, "backurl": {adminLayoutClassPath(k) + "?siteid=1&classid=2"}})
	if k == AdminLayoutClassAdd {
		p.Return = l(adminLayoutClassPath(AdminLayoutClassLayout))
		v.Add = &AdminLayoutClassAddView{AdminLayoutClassEditorCommon: p, ParentClassName: "actual-parent", SiteRowRemark: "[br]"}
	} else {
		p.Return = adminLayoutTestLink(adminLayoutClassPath(AdminLayoutClassLayout), q("0"))
		v.Modify = &AdminLayoutClassModifyView{AdminLayoutClassEditorCommon: p, SelectedClassID: "2", ParentID: "0", CompactIsHidden: "0", Delete: l("/admin/addclasswap_del.html")}
	}
	return v
}

type adminLayoutTestService struct {
	result                     AdminLayoutClassPageResult
	err, convertErr            error
	request                    *http.Request
	kind                       AdminLayoutClassPageKind
	resolveCount, convertCount int
	raw                        string
	nilConverted               bool
}

func (s *adminLayoutTestService) ResolveAdminLayoutClassPage(ctx context.Context, r *http.Request, k AdminLayoutClassPageKind) (AdminLayoutClassPageResult, error) {
	s.request = r
	s.kind = k
	s.resolveCount++
	return s.result, s.err
}
func (s *adminLayoutTestService) ConvertAdminLayoutBody(ctx context.Context, p PageContext, raw string) (*HomepageContent, error) {
	s.convertCount++
	s.raw = raw
	if s.convertErr != nil {
		return nil, s.convertErr
	}
	if s.nilConverted {
		return nil, nil
	}
	// Only a synthetic adapter; the integration owner must bind the real latest
	// whole ToWML migration, not install this fixture converter.
	for _, cls := range []string{"tip", "logo", "welcome"} {
		raw = strings.ReplaceAll(raw, "[div="+cls+"]", `<div class="`+cls+`">`)
	}
	raw = strings.ReplaceAll(raw, "[/div]", "</div>")
	raw = strings.ReplaceAll(raw, "[br]", "<br/>")
	return &HomepageContent{Template: raw}, nil
}

func adminLayoutTestHTML(t *testing.T, v AdminLayoutClassPageView) (string, *adminLayoutTestService) {
	t.Helper()
	var b bytes.Buffer
	s := &adminLayoutTestService{}
	if err := RenderAdminLayoutClassPage(&b, context.Background(), v, s); err != nil {
		t.Fatal(err)
	}
	return b.String(), s
}

func TestAdminLayoutClassExactOneAndCompleteNonOne(t *testing.T) {
	for _, k := range []AdminLayoutClassPageKind{AdminLayoutClassLayout, AdminLayoutClassAdd, AdminLayoutClassModify} {
		for _, ver := range []string{"1", "2", "3", "4", "01", "other"} {
			v := adminLayoutTestView(k, ver)
			body, s := adminLayoutTestHTML(t, v)
			if !strings.Contains(body, `data-native-page="admin-layout-class-`+string(k)+`"`) || strings.Contains(body, "SWITCH") != (k == AdminLayoutClassLayout || ver == "1") || s.convertCount != map[bool]int{true: 1, false: 0}[k == AdminLayoutClassLayout] {
				t.Fatal("original complete branch/conversion changed")
			}
		}
	}
}

func TestAdminLayoutClassAddOriginalControlOrderAndWire(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		body, _ := adminLayoutTestHTML(t, adminLayoutTestView(AdminLayoutClassAdd, ver))
		last := -1
		for _, name := range []string{"classname", "typeid", "ismodel", "adminusername", "rank", "needMoney", "subMoney", "allowUser", "password", "siterowremark", "ishidden"} {
			at := strings.Index(body, `name="`+name+`"`)
			if at <= last {
				t.Fatal("add control lost/reordered", name)
			}
			last = at
		}
		for _, want := range []string{`action="/admin/addclasswap.html"`, `name="action" value="gomod"`, `name="classid" value="2"`, `name="siteid" value="1"`, `name="sid" value="opaque-fixture"`, `accept-charset="utf-8"`, `actual-parent`} {
			if !strings.Contains(body, want) {
				t.Fatal("original add mapping missing", want)
			}
		}
		if ver == "1" && !strings.Contains(body, `data-original-variable="needMoneyr7"`) {
			t.Fatal("compact canonical mapping lost")
		}
		if strings.Contains(body, "disabled") || strings.Contains(body, "SOURCE_INCOMPLETE") {
			t.Fatal("complete original form cannot become placeholder")
		}
	}
}

func TestAdminLayoutClassModifyOriginalControlsAndNoRowRemark(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		body, _ := adminLayoutTestHTML(t, adminLayoutTestView(AdminLayoutClassModify, ver))
		if strings.Contains(body, `name="siterowremark"`) || !strings.Contains(body, `<b>2</b>`) || !strings.Contains(body, `value="actual-name"`) {
			t.Fatal("modify classVo projection/field set changed")
		}
		if ver != "1" && (!strings.Contains(body, `name="g"`) || strings.Contains(body, `accept-charset=`)) {
			t.Fatal("modify original non1 form changed")
		}
	}
}

func TestAdminLayoutClassCompactActualSelectionsDifferFromModifyModern(t *testing.T) {
	for _, k := range []AdminLayoutClassPageKind{AdminLayoutClassAdd, AdminLayoutClassModify} {
		v := adminLayoutTestView(k, "1")
		d := adminLayoutClassData(v, pageLayout{})
		if !d.Types[0].Selected || d.Types[2].Selected {
			t.Fatal("compact first actual matching category must select without dedup")
		}
		expected := k == AdminLayoutClassModify
		if d.HiddenOptions[0].Selected != expected || d.HiddenOptions[1].Selected == expected {
			t.Fatal("compact modify this.ishidden projection lost")
		}
		if k == AdminLayoutClassAdd && !d.RowOptions[1].Selected {
			t.Fatal("compact actual rowremark lost")
		}
	}
}

func TestAdminLayoutClassNonOneAddNeverAcquiresCurrentOptions(t *testing.T) {
	d := adminLayoutClassData(adminLayoutTestView(AdminLayoutClassAdd, "4"), pageLayout{})
	if len(d.Types) != 3 || len(d.HiddenOptions) != 2 || len(d.RowOptions) != 2 {
		t.Fatal("non1 add added current-value options")
	}
	for _, list := range [][]adminLayoutClassOption{d.Types, d.HiddenOptions, d.RowOptions} {
		for _, x := range list {
			if x.Selected {
				t.Fatal("non1 add original default list was changed")
			}
		}
	}
}

func TestAdminLayoutClassModifyNonOneKeepsDuplicateCurrentOptions(t *testing.T) {
	d := adminLayoutClassData(adminLayoutTestView(AdminLayoutClassModify, "4"), pageLayout{})
	if len(d.Types) != 4 || d.Types[0].Label != "7" || d.Types[1].Label != "7_module7" || d.Types[3].Value != "7" || len(d.HiddenOptions) != 3 || d.HiddenOptions[0].Label != "1" || d.HiddenOptions[2].Label != "1_\u662f" {
		t.Fatal("modify literal current and repeated options changed")
	}
}

func TestAdminLayoutClassPasswordRemainsActualTextAndEscaped(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassModify, "1")
	v.Modify.Fields.Password = `fixture"<unsafe>`
	body, _ := adminLayoutTestHTML(t, v)
	if !strings.Contains(body, `type="text" name="password"`) || !strings.Contains(body, `fixture&#34;&lt;unsafe&gt;`) || strings.Contains(body, `type="password"`) {
		t.Fatal("original text/password escaped projection changed")
	}
}

func TestAdminLayoutClassSuccessHidesOnlyFormAndKeepsDeleteReturnError(t *testing.T) {
	for _, k := range []AdminLayoutClassPageKind{AdminLayoutClassAdd, AdminLayoutClassModify} {
		for _, ver := range []string{"1", "4"} {
			v := adminLayoutTestView(k, ver)
			p := adminLayoutClassEditor(v)
			p.Info = "OK"
			p.SuccessConfirmed = true
			p.FormOperationConfirmed = false
			p.CategoriesConfirmed = false
			p.Categories = []AdminLayoutClassCategory{}
			p.MemberIdentity = AdminLayoutClassLink{}
			v.Error = adminLayoutTestRich("ERROR-MARK")
			body, _ := adminLayoutTestHTML(t, v)
			if strings.Contains(body, `name="classname"`) || strings.Contains(body, `method="post"`) || !strings.Contains(body, "ERROR-MARK") || !strings.Contains(body, p.Return.URL[:strings.Index(p.Return.URL, "?")]) {
				t.Fatal("success form/return/error branch changed")
			}
			if k == AdminLayoutClassModify && strings.Index(body, "addclasswap_del.html") > strings.Index(body, "ERROR-MARK") {
				t.Fatal("success deletion must precede ERROR")
			}
		}
	}
}

func TestAdminLayoutClassNullAndUnknownInfoPreserveForm(t *testing.T) {
	for _, info := range []string{"NULL", "unknown", ""} {
		v := adminLayoutTestView(AdminLayoutClassAdd, "4")
		v.Add.Info = info
		body, _ := adminLayoutTestHTML(t, v)
		if !strings.Contains(body, `name="classname"`) || strings.Contains(body, "*\u53f7\u9879\u4e0d\u80fd\u4e3a\u7a7a\uff01") != (info == "NULL") {
			t.Fatal("original INFO NULL/unknown branch changed")
		}
	}
}

func TestAdminLayoutClassWholeProducerOrderAndFirstChildCompactBreak(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		_, s := adminLayoutTestHTML(t, adminLayoutTestView(AdminLayoutClassLayout, ver))
		last := -1
		for _, marker := range []string{"basesitemodifywml.html", "style_list01.html", "addclasswap.html", "applicationadmin.html", "addtopwapall.html", "addpicwap.html", "action=isclose", "myfile_towap.html", "skin.html", "addtopwap.html", "INTRO", "ROW5", "child5", "ROW4", "child4", "adddownwap.html", "DOWN", "adddownwapall.html", "SWITCH"} {
			at := strings.Index(s.raw, marker)
			if at <= last {
				t.Fatal("complete latest producer order changed", marker)
			}
			last = at
		}
		if strings.Contains(s.raw, "<br/>[br]ROW5") != (ver == "1") || strings.Contains(s.raw, "<br/>[br]ROW4") {
			t.Fatal("latest first-child-only compact break changed")
		}
	}
}

func TestAdminLayoutClassNullChildrenGuidanceDiffersFromEmpty(t *testing.T) {
	for _, nilList := range []bool{true, false} {
		v := adminLayoutTestView(AdminLayoutClassLayout, "4")
		if nilList {
			v.Layout.Children = nil
		} else {
			v.Layout.Children = []AdminLayoutClassChild{}
		}
		_, s := adminLayoutTestHTML(t, v)
		if strings.Contains(s.raw, "1.\u5728\u624b\u673a\u4e0a") != nilList {
			t.Fatal("original null and nonnull empty collapsed")
		}
	}
}

func TestAdminLayoutClassLogoExactExclusionsAndNullableBranch(t *testing.T) {
	for _, name := range []string{"UploadFiles/no.gif", "NetImages/no.gif", "", "UploadFiles/custom.gif"} {
		v := adminLayoutTestView(AdminLayoutClassLayout, "4")
		v.Layout.Selected.SiteImage = adminLayoutTestString(name)
		excluded := name == "UploadFiles/no.gif" || name == "NetImages/no.gif"
		if !excluded {
			v.Layout.LogoURL = "/" + name
		}
		_, s := adminLayoutTestHTML(t, v)
		if strings.Contains(s.raw, `alt="LOGO"`) == excluded {
			t.Fatal("source exact logo conditional changed")
		}
	}
	v := adminLayoutTestView(AdminLayoutClassLayout, "4")
	v.Layout.Selected.SiteImage = nil
	v.Layout.LogoURL = "/"
	if ValidateAdminLayoutClassPageView(v) != nil {
		t.Fatal("source null image is not an exclusion")
	}
}

func TestAdminLayoutClassNativeDescriptorsNoAliasOrInventedQuery(t *testing.T) {
	for _, bad := range []string{"/admin/addclasswap.aspx?siteid=1&classid=2", "/admin/addclasswap.html?siteid=1&classid=2&extra=1", "/admin/addclasswap.html?siteid=1&classid=2&sid=opaque"} {
		v := adminLayoutTestView(AdminLayoutClassLayout, "4")
		v.Layout.AddClass.URL = bad
		if ValidateAdminLayoutClassPageView(v) == nil {
			t.Fatal("changed source descriptor accepted")
		}
	}
}

func TestAdminLayoutClassClonePreservesNullEmptyAndOwnsPointers(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassLayout, "1")
	c := CloneAdminLayoutClassPageView(v)
	*v.Layout.Selected.Introduce = "changed"
	*v.Layout.Children[0].SiteRowRemark = "changed"
	v.Layout.Children[0].ClassName = "changed"
	if *c.Layout.Selected.Introduce != "<b>INTRO</b>" || *c.Layout.Children[0].SiteRowRemark != "[br]ROW5" || c.Layout.Children[0].ClassName != "child5" {
		t.Fatal("view aliases provider-owned projections")
	}
	v.Layout.Children = []AdminLayoutClassChild{}
	if CloneAdminLayoutClassPageView(v).Layout.Children == nil {
		t.Fatal("nonnull empty lost")
	}
	v.Layout.Children = nil
	if CloneAdminLayoutClassPageView(v).Layout.Children != nil {
		t.Fatal("null lost")
	}
}

func TestAdminLayoutClassActualAdmissionSupplyReceiptRequired(t *testing.T) {
	for _, mutate := range []func(*AdminLayoutClassPageView){func(v *AdminLayoutClassPageView) { v.AdmissionConfirmed = false }, func(v *AdminLayoutClassPageView) { v.SiteID = "9" }, func(v *AdminLayoutClassPageView) { v.Layout.ChildrenConfirmed = false }, func(v *AdminLayoutClassPageView) { v.Layout.WholeConversionConfirmed = false }, func(v *AdminLayoutClassPageView) { v.Layout.CacheClearedConfirmed = false }, func(v *AdminLayoutClassPageView) { v.SourceVersion = "1\n" }, func(v *AdminLayoutClassPageView) { v.Add = adminLayoutTestView(AdminLayoutClassAdd, "1").Add }} {
		v := adminLayoutTestView(AdminLayoutClassLayout, "1")
		mutate(&v)
		if ValidateAdminLayoutClassPageView(v) == nil {
			t.Fatal("incomplete source context accepted")
		}
	}
	v := adminLayoutTestView(AdminLayoutClassAdd, "1")
	v.Add.Info = "OK"
	if ValidateAdminLayoutClassPageView(v) == nil {
		t.Fatal("self-attested success accepted")
	}
}

func TestAdminLayoutClassWholeConverterFailureWritesNothing(t *testing.T) {
	for _, s := range []*adminLayoutTestService{{convertErr: errors.New("fixture failure")}, {nilConverted: true}} {
		var out bytes.Buffer
		if RenderAdminLayoutClassPage(&out, context.Background(), adminLayoutTestView(AdminLayoutClassLayout, "1"), s) == nil || out.Len() != 0 || s.convertCount != 1 {
			t.Fatal("whole conversion failure leaked partial private page")
		}
	}
}

func TestAdminLayoutClassRegisterThreeGetThreePostWithRealPasswordAndConflictAtomic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &adminLayoutTestService{}
	f, err := NewAdminLayoutClassFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err = f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"GET /admin/wapindexeditwap.html": true, "POST /admin/wapindexeditwap.html": true, "GET /admin/addclasswap.html": true, "POST /admin/addclasswap.html": true, "GET /admin/modifyclasswap.html": true, "POST /admin/modifyclasswap.html": true}
	count := 0
	for _, route := range r.Routes() {
		if strings.HasPrefix(route.Path, "/admin/") {
			if !want[route.Method+" "+route.Path] {
				t.Fatal("extra alias/action owner registered")
			}
			count++
		}
	}
	if count != 6 {
		t.Fatal("original method table changed")
	}
	before := len(r.Routes())
	if f.RegisterNativeRoutes(r) == nil || len(r.Routes()) != before {
		t.Fatal("duplicate registration is not atomic")
	}
}

func TestAdminLayoutClassResolverReceivesUnconsumedOriginalRequestOnce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &adminLayoutTestService{result: AdminLayoutClassPageResult{Status: 403}}
	f, _ := NewAdminLayoutClassFrontend(s)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/addclasswap.html", strings.NewReader("action=gomod&classname=fixture"))
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, req)
	if s.resolveCount != 1 || s.request != req || s.kind != AdminLayoutClassAdd || s.convertCount != 0 {
		t.Fatal("request/service ownership changed")
	}
	body, err := io.ReadAll(req.Body)
	if err != nil || string(body) != "action=gomod&classname=fixture" {
		t.Fatal("frontend consumed original body")
	}
}

func TestAdminLayoutClassTerminalRedirectPrivateViewAndSIDGuards(t *testing.T) {
	for _, raw := range []string{"/admin/wapindexeditwap.html?siteid=1&classid=2&sid=opaque", "/admin/wapindexeditwap.aspx?siteid=1", "/admin/wapindexeditwap.html?classid=2"} {
		if adminLayoutClassRedirect(raw) == nil {
			t.Fatal("unsafe redirect accepted")
		}
	}
	if adminLayoutClassRedirect("/admin/wapindexeditwap.html?siteid=1&classid=2") != nil {
		t.Fatal("native action redirect rejected")
	}
	if !reflect.DeepEqual(AdminLayoutClassPageView{}, AdminLayoutClassPageResult{Status: 403}.View) {
		t.Fatal("terminal zero view shape changed")
	}
}

func TestAdminLayoutClassCancelledContextWritesNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	s := &adminLayoutTestService{}
	if RenderAdminLayoutClassPage(&out, ctx, adminLayoutTestView(AdminLayoutClassLayout, "1"), s) == nil || out.Len() != 0 || s.convertCount != 0 {
		t.Fatal("cancelled context emitted private content")
	}
}

func TestAdminLayoutClassModuleUnavailableEndsBeforeChromeAndForm(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, k := range []AdminLayoutClassPageKind{AdminLayoutClassAdd, AdminLayoutClassModify} {
		s := &adminLayoutTestService{result: AdminLayoutClassPageResult{Status: 200, ModuleUnavailable: &AdminLayoutClassModuleUnavailable{TypeID: "7", Confirmed: true}}}
		f, _ := NewAdminLayoutClassFrontend(s)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, adminLayoutClassPath(k), strings.NewReader("action=gomod")))
		if w.Code != 200 || w.Body.String() != "\u529f\u80fd\u6a21\u5757ID:7 \u53d6\u4e0d\u5230\u3002" || s.convertCount != 0 || s.resolveCount != 1 {
			t.Fatal("original rejected module termination changed")
		}
	}
}

func TestAdminLayoutClassSuccessRejectsFreshCategorySupply(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassAdd, "4")
	v.Add.Info = "OK"
	v.Add.SuccessConfirmed = true
	v.Add.FormOperationConfirmed = false
	v.Add.MemberIdentity = AdminLayoutClassLink{}
	if ValidateAdminLayoutClassPageView(v) == nil {
		t.Fatal("successful original branch acquired listVo query")
	}
	v.Add.CategoriesConfirmed = false
	v.Add.Categories = []AdminLayoutClassCategory{}
	if ValidateAdminLayoutClassPageView(v) != nil {
		t.Fatal("original successful no-query category state rejected")
	}
}

func TestAdminLayoutClassLayoutOriginalTraditionalWelcomeLabels(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassLayout, "4")
	v.Lang = "1"
	v.PageContext.Lang = "1"
	_, s := adminLayoutTestHTML(t, v)
	for _, text := range []string{"\u767b\u9304", "\u8a3b\u518a", "\u76ae\u819a", "\u8a9e\u8a00", "\u6a5f\u578b"} {
		if !strings.Contains(s.raw, text) {
			t.Fatal("original traditional welcome label changed")
		}
	}
}

func adminLayoutTestGate(k AdminLayoutClassPageKind, ver string, state AdminLayoutClassGateState) AdminLayoutClassGateView {
	p := AdminLayoutClassGateView{PageContext: PageContext{SiteID: "1", ClassID: "2", SID: "opaque-fixture", SiteName: "fixture", Lang: "0"}, SourceVersion: ver, State: state, Confirmed: true, Message: adminLayoutTestRich("ACTUAL-GATE-TIP"), Home: adminLayoutTestLink("/wapindex.html", url.Values{"siteid": {"1"}})}
	if state != AdminLayoutClassAccessDenied {
		p.Password = &MemberPasswordPrompt{FormActionURL: adminLayoutClassPath(k), HiddenFields: []NativeHiddenField{{Name: "siteid", Value: "1"}, {Name: "classid", Value: "2"}, {Name: "sid", Value: "opaque-fixture"}}, ClientIP: "127.0.0.1", ShowDisableHint: true}
	}
	return p
}

func TestAdminLayoutClassV2PasswordGateCompleteBranchesAndEmptyControl(t *testing.T) {
	for _, k := range []AdminLayoutClassPageKind{AdminLayoutClassLayout, AdminLayoutClassAdd, AdminLayoutClassModify} {
		for _, ver := range []string{"1", "2", "4", "01"} {
			for _, state := range []AdminLayoutClassGateState{AdminLayoutClassPasswordRequired, AdminLayoutClassPasswordRejected} {
				p := adminLayoutTestGate(k, ver, state)
				var out bytes.Buffer
				if err := RenderAdminLayoutClassGate(&out, context.Background(), k, p); err != nil {
					t.Fatal(err)
				}
				body := out.String()
				for _, want := range []string{"ACTUAL-GATE-TIP", `name="needpassword"`, `type="password"`, `method="post"`, `action="` + adminLayoutClassPath(k) + `"`, `name="sid" value="opaque-fixture"`, `/wapindex.html?siteid=1`} {
					if !strings.Contains(body, want) {
						t.Fatal("original gate control/context lost", want)
					}
				}
				if strings.Contains(body, `name="classname"`) || strings.Contains(body, "addclasswap_del.html") || strings.Contains(body, "INTRO") || strings.Contains(body, "SWITCH") {
					t.Fatal("password gate leaked ordinary page projection")
				}
				if strings.Contains(body, "127.0.0.1") != (ver != "1") || strings.Contains(body, "KL_WAPAdmin_NeedPassWord") != (ver != "1") || strings.Contains(body, `name="go"`) != (ver != "1") {
					t.Fatal("original compact/non1 gate IP/hint/form branch changed")
				}
			}
		}
	}
}

func TestAdminLayoutClassV2GateRequiresActualPromptAndNoCredentials(t *testing.T) {
	for _, mutate := range []func(*AdminLayoutClassGateView){func(p *AdminLayoutClassGateView) { p.Password = nil }, func(p *AdminLayoutClassGateView) { p.Confirmed = false }, func(p *AdminLayoutClassGateView) { p.Message = nil }, func(p *AdminLayoutClassGateView) {
		p.Password.HiddenFields = append(p.Password.HiddenFields, NativeHiddenField{Name: "needpassword", Value: "must-not-echo"})
	}, func(p *AdminLayoutClassGateView) {
		p.Password.HiddenFields = append(p.Password.HiddenFields, NativeHiddenField{Name: "n", Value: "must-not-echo"})
	}, func(p *AdminLayoutClassGateView) { p.Password.FormActionURL += "?needpassword=must-not-echo" }, func(p *AdminLayoutClassGateView) { p.State = "invented" }} {
		p := adminLayoutTestGate(AdminLayoutClassLayout, "1", AdminLayoutClassPasswordRequired)
		mutate(&p)
		var out bytes.Buffer
		if RenderAdminLayoutClassGate(&out, context.Background(), AdminLayoutClassLayout, p) == nil || out.Len() != 0 {
			t.Fatal("invalid/private password gate emitted body")
		}
	}
}

func TestAdminLayoutClassV2GateDeniedRetainsActualTipAndNoPassword(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		p := adminLayoutTestGate(AdminLayoutClassLayout, ver, AdminLayoutClassAccessDenied)
		p.Return = adminLayoutTestLink("/admin/basesitemodifywml.html", url.Values{"siteid": {"1"}})
		var out bytes.Buffer
		if err := RenderAdminLayoutClassGate(&out, context.Background(), AdminLayoutClassLayout, p); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "ACTUAL-GATE-TIP") || !strings.Contains(out.String(), "basesitemodifywml.html") || strings.Contains(out.String(), `name="needpassword"`) {
			t.Fatal("original ShowTipInfo denied branch changed")
		}
	}
}

func TestAdminLayoutClassV2GateMixedPrivateViewAndCookieCommitFailClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	p := adminLayoutTestGate(AdminLayoutClassLayout, "1", AdminLayoutClassPasswordRequired)
	s := &adminLayoutTestService{result: AdminLayoutClassPageResult{Status: 200, View: adminLayoutTestView(AdminLayoutClassLayout, "1"), Gate: &p, SetCookies: []string{"fixture=value; Path=/"}}}
	f, _ := NewAdminLayoutClassFrontend(s)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/admin/wapindexeditwap.html", strings.NewReader("needpassword=fixture")))
	if w.Code == 200 || len(w.Header().Values("Set-Cookie")) != 0 || strings.Contains(w.Body.String(), "INTRO") || s.convertCount != 0 {
		t.Fatal("mixed terminal view/cookies were committed")
	}
}

func TestAdminLayoutClassV2SamePagePasswordPostIsSingleOriginalResolver(t *testing.T) {
	gin.SetMode(gin.TestMode)
	p := adminLayoutTestGate(AdminLayoutClassLayout, "4", AdminLayoutClassPasswordRejected)
	s := &adminLayoutTestService{result: AdminLayoutClassPageResult{Status: 200, Gate: &p}}
	f, _ := NewAdminLayoutClassFrontend(s)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/wapindexeditwap.html", strings.NewReader("needpassword=fixture"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || s.resolveCount != 1 || s.request != req || s.kind != AdminLayoutClassLayout || s.convertCount != 0 {
		t.Fatal("real original 07 password POST ownership changed")
	}
	raw, err := io.ReadAll(req.Body)
	if err != nil || string(raw) != "needpassword=fixture" {
		t.Fatal("frontend consumed password request")
	}
}

func TestAdminLayoutClassV2RealFreshReadAlternativeDoesNotLowerModelGates(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassLayout, "4")
	v.Layout.CacheClearedConfirmed = false
	v.Layout.CacheFreshReadConfirmed = true
	if ValidateAdminLayoutClassPageView(v) != nil {
		t.Fatal("complete uncached native fresh SQL projection rejected")
	}
	v.Layout.ChildrenConfirmed = false
	if ValidateAdminLayoutClassPageView(v) == nil {
		t.Fatal("fresh flag bypassed actual children")
	}
	v.Layout.ChildrenConfirmed = true
	v.Layout.CacheFreshReadConfirmed = false
	if ValidateAdminLayoutClassPageView(v) == nil {
		t.Fatal("no cache-clear and no complete fresh read accepted")
	}
}

func TestAdminLayoutClassV2CustomSelectedLayoutIsNotIgnored(t *testing.T) {
	p := adminLayoutTestGate(AdminLayoutClassAdd, "4", AdminLayoutClassPasswordRequired)
	p.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native" data-fixture-custom="gate">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
	var out bytes.Buffer
	if err := RenderAdminLayoutClassGate(&out, context.Background(), AdminLayoutClassAdd, p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `data-fixture-custom="gate"`) {
		t.Fatal("actual selected ShowWEB_view ignored")
	}
	p.CustomLayout = &NativePageLayout{Template: "<% legacy %>"}
	out.Reset()
	if RenderAdminLayoutClassGate(&out, context.Background(), AdminLayoutClassAdd, p) == nil || out.Len() != 0 {
		t.Fatal("invalid nonnil custom layout silently fell back")
	}
}

func TestAdminLayoutClassShellMarkersDefaultAndNonOneGate(t *testing.T) {
	assertMarkers := func(body string) {
		t.Helper()
		if !strings.Contains(body, `data-kelin-unified="1"`) || !strings.Contains(body, `<body class="kl-native">`) {
			t.Fatal("shared native shell styling markers missing")
		}
	}
	for _, kind := range []AdminLayoutClassPageKind{AdminLayoutClassLayout, AdminLayoutClassAdd, AdminLayoutClassModify} {
		body, _ := adminLayoutTestHTML(t, adminLayoutTestView(kind, "4"))
		assertMarkers(body)
		for _, state := range []AdminLayoutClassGateState{AdminLayoutClassPasswordRequired, AdminLayoutClassPasswordRejected, AdminLayoutClassAccessDenied} {
			gate := adminLayoutTestGate(kind, "4", state)
			var out bytes.Buffer
			if err := RenderAdminLayoutClassGate(&out, context.Background(), kind, gate); err != nil {
				t.Fatal(err)
			}
			assertMarkers(out.String())
		}
	}
}
