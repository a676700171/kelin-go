package frontend

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func memberCategoryFixtureLink(key, path string, params map[string]string) BookListLink {
	q := url.Values{"siteid": {"1000"}}
	for k, v := range params {
		q.Set(k, v)
	}
	return BookListLink{Key: key, Label: key, URL: path + "?" + q.Encode()}
}
func memberCategoryFixture(kind MemberFavoriteCategoryKind) MemberFavoriteCategoryView {
	back := "/bbs/myfav.html?siteid=1000&classid=0"
	v := MemberFavoriteCategoryView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "actual-session", SiteName: "Actual site", Lang: "0",
			Navigation: &NativeAccountNavigation{State: NativeAccountMember, LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000", LogoutURL: LogoutPath + "?siteid=1000", RegistrationPendingReason: "Unavailable"}},
		Kind: kind, Outcome: MemberFavoriteCategoryReady, Admission: &MemberSocialAdmission{OwnerUserID: "42", Granted: true},
		OriginalPage: "2", FavTypeID: "3", BackURL: back, Variant: "HTML",
		SourceReturn: memberCategoryFixtureLink("source", "/bbs/myfav.html", map[string]string{"classid": "0"}),
		Home:         memberCategoryFixtureLink("home", "/wapindex.html", map[string]string{"classid": "0"}),
	}
	if kind == MemberFavoriteCategoryAdmin {
		v.Form = &MemberFavoriteCategoryForm{SubjectName: "Actual new category", OrderNum: "8",
			HiddenFields: []NativeHiddenField{{Name: "action", Value: "goadd"}, {Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "backurl", Value: back}, {Name: "sid", Value: "actual-session"}, {Name: "csrf", Value: "actual-csrf"}}}
		v.Rows = []MemberFavoriteCategoryRow{{ID: "7", SubjectName: "Actual category <name>", OrderNum: "8",
			Modify: memberCategoryFixtureLink("modify", "/bbs/myfav_admin_mod.html", map[string]string{"action": "mod", "classid": "0", "id": "7", "backurl": back}),
			Delete: memberCategoryFixtureLink("delete", "/bbs/myfav_admin_del.html", map[string]string{"action": "del", "classid": "0", "id": "7", "backurl": back})}}
		clear := memberCategoryFixtureLink("clear", "/bbs/myfav_admin_del.html", map[string]string{"action": "delall", "classid": "0", "backurl": back})
		v.Clear = &clear
		v.Overview = memberCategoryFixtureLink("overview", "/bbs/myfav.html", map[string]string{"classid": "0"})
	} else if kind == MemberFavoriteCategoryModify {
		v.CategoryID = "7"
		v.Form = &MemberFavoriteCategoryForm{SubjectName: "Actual stored category", OrderNum: "8",
			HiddenFields: []NativeHiddenField{{Name: "action", Value: "gomod"}, {Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "id", Value: "7"}, {Name: "backurl", Value: back}, {Name: "sid", Value: "actual-session"}, {Name: "csrf", Value: "actual-csrf"}}}
		v.Overview = memberCategoryFixtureLink("overview", "/bbs/myfav_admin.html", map[string]string{"classid": "0"})
	} else {
		v.CategoryID = "7"
		v.Outcome = MemberFavoriteCategoryConfirm
		v.SourceReturn, v.Home = BookListLink{}, BookListLink{}
		v.Confirmation = &MemberSocialDeleteConfirmation{ActionURL: "/bbs/myfav_admin_del.html", Operation: "godel",
			HiddenFields: []NativeHiddenField{{Name: "action", Value: "godel"}, {Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "id", Value: "7"}, {Name: "page", Value: "2"}, {Name: "favtypeid", Value: "3"}, {Name: "backurl", Value: back}, {Name: "sid", Value: "actual-session"}, {Name: "csrf", Value: "actual-csrf"}}}
		v.Overview = memberCategoryFixtureLink("overview", "/bbs/myfav_admin.html", map[string]string{"classid": "0", "page": "2", "favtypeid": "3", "backurl": back})
	}
	return v
}
func memberCategoryRenderFixture(t *testing.T, v MemberFavoriteCategoryView) string {
	t.Helper()
	var b bytes.Buffer
	if err := RenderMemberFavoriteCategory(&b, v); err != nil {
		t.Fatal(err)
	}
	return b.String()
}
func TestMemberFavoriteCategoriesAllThreeOriginalPagesAndVariants(t *testing.T) {
	for _, kind := range []MemberFavoriteCategoryKind{MemberFavoriteCategoryAdmin, MemberFavoriteCategoryModify, MemberFavoriteCategoryDelete} {
		for _, variant := range []string{"HTML", "TEXT"} {
			v := memberCategoryFixture(kind)
			v.Variant = variant
			before := v
			body := memberCategoryRenderFixture(t, v)
			if !strings.Contains(body, "data-native-slot=\"body\"") || strings.Contains(body, ".aspx") || strings.Contains(body, "<wml") || !reflect.DeepEqual(v, before) {
				t.Fatal("original category body changed native route or backend facts")
			}
		}
	}
}
func TestMemberFavoriteCategoriesAddAndModifyExactOriginalControls(t *testing.T) {
	for _, kind := range []MemberFavoriteCategoryKind{MemberFavoriteCategoryAdmin, MemberFavoriteCategoryModify} {
		body := memberCategoryRenderFixture(t, memberCategoryFixture(kind))
		names := []string{"subjectname", "ordernum", "action", "siteid", "classid"}
		if kind == MemberFavoriteCategoryModify {
			names = append(names, "id")
		}
		names = append(names, "backurl", "sid", "csrf", "g")
		last := -1
		for _, name := range names {
			i := strings.Index(body, "name=\""+name+"\"")
			if i <= last {
				t.Fatal("category hidden fields/control order differs", name)
			}
			last = i
		}
		if !strings.Contains(body, "size=\"5\"") || !strings.Contains(body, "method=\"post\"") {
			t.Fatal("original category form sizing or native submit was removed")
		}
	}
}
func TestMemberFavoriteCategoriesAdminAddedKeepsFormAndRealList(t *testing.T) {
	v := memberCategoryFixture(MemberFavoriteCategoryAdmin)
	v.CategoryID, v.Outcome = "7", MemberFavoriteCategoryAdded
	v.Feedback = MemberSocialFeedback{Info: "ADDOK", Text: "Actual added"}
	v.Receipt = &MemberSocialReceipt{OwnerUserID: "42", Operation: "goadd", RecordID: "7", Committed: true, ReadBackVerified: true}
	body := memberCategoryRenderFixture(t, v)
	if !strings.Contains(body, "name=\"subjectname\"") || !strings.Contains(body, "data-category-row=\"7\"") || !strings.Contains(body, "Actual added") {
		t.Fatal("ADDOK incorrectly hid original category admin form/list")
	}
}
func TestMemberFavoriteCategoriesModifyMODOKHidesOnlyEditor(t *testing.T) {
	v := memberCategoryFixture(MemberFavoriteCategoryModify)
	v.Outcome, v.Form = MemberFavoriteCategoryModified, nil
	v.Feedback = MemberSocialFeedback{Info: "MODOK", Text: "Actual modified"}
	v.Receipt = &MemberSocialReceipt{OwnerUserID: "42", Operation: "gomod", RecordID: "7", Committed: true, ReadBackVerified: true}
	body := memberCategoryRenderFixture(t, v)
	if strings.Contains(body, "name=\"subjectname\"") || !strings.Contains(body, "Actual modified") || !strings.Contains(body, "/bbs/myfav_admin.html") {
		t.Fatal("original MODOK editor hide or parent return changed")
	}
	v.Form = memberCategoryFixture(MemberFavoriteCategoryModify).Form
	var b bytes.Buffer
	if err := RenderMemberFavoriteCategory(&b, v); err == nil || b.Len() != 0 {
		t.Fatal("MODOK contradictory form admitted")
	}
}
func TestMemberFavoriteCategoriesNullVersusEmptyAndOriginalRowOrder(t *testing.T) {
	v := memberCategoryFixture(MemberFavoriteCategoryAdmin)
	body := memberCategoryRenderFixture(t, v)
	if !strings.Contains(body, "8|Actual category &lt;name&gt;") || !strings.Contains(body, ">修</a>") || !strings.Contains(body, ">删</a>") || !strings.Contains(body, "清空我的分类") {
		t.Fatal("original category rows/operations were redesigned")
	}
	v.Rows, v.RowsNull = nil, true
	if !strings.Contains(memberCategoryRenderFixture(t, v), "没有建分类，请先添加") {
		t.Fatal("original null categories hint lost")
	}
	v.Rows, v.RowsNull = []MemberFavoriteCategoryRow{}, false
	if strings.Contains(memberCategoryRenderFixture(t, v), "没有建分类") {
		t.Fatal("empty category collection forged null hint")
	}
}
func TestMemberFavoriteCategoriesDeleteAndClearHaveActualPostConfirmation(t *testing.T) {
	for _, clear := range []bool{false, true} {
		v := memberCategoryFixture(MemberFavoriteCategoryDelete)
		if clear {
			v.CategoryID, v.Confirmation.Operation = "0", "godelall"
			v.Confirmation.HiddenFields[0].Value, v.Confirmation.HiddenFields[3].Value = "godelall", "0"
		}
		body := memberCategoryRenderFixture(t, v)
		if !strings.Contains(body, "确定要删除吗？是！") || !strings.Contains(body, "method=\"post\"") || !strings.Contains(body, "name=\"csrf\"") || !strings.Contains(body, "favtypeid=3") || strings.Contains(body, "data-link-key=\"home\"") {
			t.Fatal("original category delete context or actual CSRF changed")
		}
	}
}
func TestMemberFavoriteCategoriesSuccessRequiresExactCommitReadbackAndOperation(t *testing.T) {
	for _, kind := range []MemberFavoriteCategoryKind{MemberFavoriteCategoryAdmin, MemberFavoriteCategoryModify, MemberFavoriteCategoryDelete} {
		v := memberCategoryFixture(kind)
		v.CategoryID = "7"
		op := "goadd"
		v.Outcome, v.Feedback = MemberFavoriteCategoryAdded, MemberSocialFeedback{Info: "ADDOK", Text: "Actual result"}
		if kind == MemberFavoriteCategoryModify {
			op = "gomod"
			v.Outcome, v.Feedback.Info, v.Form = MemberFavoriteCategoryModified, "MODOK", nil
		}
		if kind == MemberFavoriteCategoryDelete {
			op = "godel"
			v.Outcome, v.Feedback.Info, v.Confirmation = MemberFavoriteCategoryDeleted, "OK", nil
		}
		var b bytes.Buffer
		if err := RenderMemberFavoriteCategory(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("category success invented storage receipt")
		}
		v.Receipt = &MemberSocialReceipt{OwnerUserID: "42", Operation: op, RecordID: "7", Committed: true, ReadBackVerified: true}
		memberCategoryRenderFixture(t, v)
		v.Receipt.ReadBackVerified = false
		b.Reset()
		if err := RenderMemberFavoriteCategory(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("category unverified readback admitted")
		}
		v.Receipt.ReadBackVerified, v.Receipt.Operation = true, "wrong-operation"
		if err := RenderMemberFavoriteCategory(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("category wrong operation admitted")
		}
	}
}
func TestMemberFavoriteCategoriesWrongOwnerTargetAndPrivateControlsFailAtomically(t *testing.T) {
	cases := []func(*MemberFavoriteCategoryView){
		func(v *MemberFavoriteCategoryView) { v.Admission = nil },
		func(v *MemberFavoriteCategoryView) { v.Navigation = nil },
		func(v *MemberFavoriteCategoryView) { v.Rows[0].Modify.URL += "&siteid=1001" },
		func(v *MemberFavoriteCategoryView) { v.Rows[0].ID = "99" },
		func(v *MemberFavoriteCategoryView) { v.Rows[0].Delete.URL = "javascript:private" },
		func(v *MemberFavoriteCategoryView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{Name: "subjectname", Value: "shadow"})
		},
		func(v *MemberFavoriteCategoryView) { v.Form.HiddenFields[len(v.Form.HiddenFields)-1].Value = "" },
		func(v *MemberFavoriteCategoryView) { v.RowsNull = true },
		func(v *MemberFavoriteCategoryView) { v.Clear = nil },
	}
	for _, mutate := range cases {
		v := memberCategoryFixture(MemberFavoriteCategoryAdmin)
		mutate(&v)
		var b bytes.Buffer
		if err := RenderMemberFavoriteCategory(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("invalid category view leaked partial content")
		}
	}
}
func TestMemberFavoriteCategoriesUnavailableNeverExposesCapturedOwnerFacts(t *testing.T) {
	v := memberCategoryFixture(MemberFavoriteCategoryAdmin)
	v.Outcome, v.Admission = MemberFavoriteCategoryPending, nil
	v.Feedback.Text, v.ErrorText = "Actual unavailable", "captured-owner-error"
	body := memberCategoryRenderFixture(t, v)
	for _, private := range []string{"Actual new category", "Actual category", "captured-owner-error", "actual-session", "name=\"csrf\""} {
		if strings.Contains(body, private) {
			t.Fatal("safe category output leaked captured owner data", private)
		}
	}
}

type memberCategoryStub struct {
	result         MemberFavoriteCategoryResult
	request        *http.Request
	kind           MemberFavoriteCategoryKind
	loads, submits int
	err            error
}

func (s *memberCategoryStub) LoadMemberFavoriteCategoryPage(_ context.Context, r *http.Request, k MemberFavoriteCategoryKind) (MemberFavoriteCategoryResult, error) {
	s.request, s.kind = r, k
	s.loads++
	if s.result.View.Kind == "" && s.result.RedirectURL == "" {
		s.result = MemberFavoriteCategoryResult{Status: http.StatusOK, View: memberCategoryFixture(k)}
	}
	return s.result, s.err
}
func (s *memberCategoryStub) SubmitMemberFavoriteCategoryPage(_ context.Context, r *http.Request, k MemberFavoriteCategoryKind) (MemberFavoriteCategoryResult, error) {
	s.request, s.kind = r, k
	s.submits++
	if s.result.View.Kind == "" && s.result.RedirectURL == "" {
		s.result = MemberFavoriteCategoryResult{Status: http.StatusOK, View: memberCategoryFixture(k)}
	}
	return s.result, s.err
}
func TestMemberFavoriteCategoriesSevenRoutesAreAtomicAndRequireRealService(t *testing.T) {
	if _, err := NewMemberFavoriteCategoryFrontend(nil); err == nil {
		t.Fatal("nil category service admitted")
	}
	var typed *memberCategoryStub
	if _, err := NewMemberFavoriteCategoryFrontend(typed); err == nil {
		t.Fatal("typed nil category service admitted")
	}
	f, _ := NewMemberFavoriteCategoryFrontend(&memberCategoryStub{})
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil || len(r.Routes()) != 7 {
		t.Fatal("category native route batch incomplete", err)
	}
	for _, conflict := range []string{"/bbs/myfav_admin_mod.html", "/bbs/*legacy"} {
		probe := gin.New()
		probe.GET(conflict, func(*gin.Context) {})
		before := len(probe.Routes())
		if err := f.RegisterNativeRoutes(probe); err == nil || len(probe.Routes()) != before {
			t.Fatal("category route conflict partially installed batch")
		}
	}
}
func TestMemberFavoriteCategoriesRequestsDispatchOnceUnchanged(t *testing.T) {
	cases := []struct {
		method, path string
		submit       bool
	}{
		{"GET", "/bbs/myfav_admin.html?action=goadd", false},
		{"POST", "/bbs/myfav_admin.html", true},
		{"GET", "/bbs/myfav_admin_mod.html?action=gomod", false},
		{"POST", "/bbs/myfav_admin_mod.html", true},
		{"GET", "/bbs/myfav_admin_del.html?action=del", false},
		{"GET", "/bbs/myfav_admin_del.html?action=delall", false},
		{"GET", "/bbs/myfav_admin_del.html?action=godel", true},
		{"GET", "/bbs/myfav_admin_del.html?action=godelall", true},
		{"POST", "/bbs/myfav_admin_del.html", true},
	}
	for _, tc := range cases {
		s := &memberCategoryStub{}
		f, _ := NewMemberFavoriteCategoryFrontend(s)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("subjectname=original&secret=not-reflected"))
		req.Header.Set("Cookie", "actual=bound")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		body, _ := io.ReadAll(req.Body)
		if w.Code != 200 || s.request != req || string(body) != "subjectname=original&secret=not-reflected" || req.Header.Get("Cookie") != "actual=bound" ||
			(tc.submit && (s.submits != 1 || s.loads != 0)) || (!tc.submit && (s.loads != 1 || s.submits != 0)) {
			t.Fatal("category request consumed/replaced/replayed or wrong service called", tc.path, w.Code)
		}
	}
}
func TestMemberFavoriteCategoriesCookieBodyRedirectAreAtomic(t *testing.T) {
	for _, bad := range []string{"cookie", "view", "status", "redirect-with-view"} {
		s := &memberCategoryStub{result: MemberFavoriteCategoryResult{Status: 200, View: memberCategoryFixture(MemberFavoriteCategoryAdmin), SetCookies: []string{"actual=1; Path=/; HttpOnly"}}}
		switch bad {
		case "cookie":
			s.result.SetCookies = []string{"bad\r\nHeader: private"}
		case "view":
			s.result.View.Rows[0].Delete.URL = "javascript:private"
		case "status":
			s.result.Status = 201
		case "redirect-with-view":
			s.result.Status, s.result.RedirectURL = 303, "/bbs/myfav_admin.html?siteid=1000"
		}
		f, _ := NewMemberFavoriteCategoryFrontend(s)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/bbs/myfav_admin.html", nil))
		if w.Code != 503 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "data-category-row") {
			t.Fatal("category failed preflight leaked cookie/body/Location")
		}
	}
	s := &memberCategoryStub{result: MemberFavoriteCategoryResult{Status: 303, RedirectURL: "/bbs/myfav_admin.html?siteid=1000"}}
	f, _ := NewMemberFavoriteCategoryFrontend(s)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/bbs/myfav_admin_mod.html", nil))
	if w.Code != 303 || w.Header().Get("Location") != s.result.RedirectURL {
		t.Fatal("actual zero-view native redirect was deleted")
	}
}
func TestMemberFavoriteCategoriesScopedCSSKeepsCompactOriginalFlow(t *testing.T) {
	b, err := memberFavoriteCategoryAssets.ReadFile("assets/member-favorite-categories.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	if !strings.Contains(css, "min-height: 32px") || !strings.Contains(css, "width: auto") || strings.Contains(css, "grid") || strings.Contains(css, "border-radius") || regexp.MustCompile(`(?i)(?:^|[;{}])\s*width\s*:\s*100%`).MatchString(css) {
		t.Fatal("category CSS redesigned or expanded original controls")
	}
}
func TestMemberFavoriteCategoriesNULLKeepsOriginalFormsAndActualEscapedErrors(t *testing.T) {
	for _, kind := range []MemberFavoriteCategoryKind{MemberFavoriteCategoryAdmin, MemberFavoriteCategoryModify} {
		v := memberCategoryFixture(kind)
		v.Outcome = MemberFavoriteCategoryInvalid
		v.Feedback = MemberSocialFeedback{Info: "NULL", Text: "不能为空！"}
		v.ErrorText = "Actual <error>"
		body := memberCategoryRenderFixture(t, v)
		if !strings.Contains(body, "name=\"subjectname\"") || !strings.Contains(body, "Actual &lt;error&gt;") || !strings.Contains(body, "不能为空！") {
			t.Fatal("original NULL form or escaped actual ERROR was removed")
		}
	}
}
func TestMemberFavoriteCategoriesActualClearReadbackAndOriginalLanguage(t *testing.T) {
	v := memberCategoryFixture(MemberFavoriteCategoryDelete)
	v.CategoryID, v.Outcome, v.Confirmation = "0", MemberFavoriteCategoryDeleted, nil
	v.Feedback = MemberSocialFeedback{Info: "OK", Text: "Actual categories cleared"}
	v.Receipt = &MemberSocialReceipt{OwnerUserID: "42", Operation: "godelall", RecordID: "0", Committed: true, ReadBackVerified: true}
	body := memberCategoryRenderFixture(t, v)
	if !strings.Contains(body, "Actual categories cleared") || strings.Contains(body, "name=\"csrf\"") {
		t.Fatal("actual clear success kept confirmation or lost result")
	}
	v.Receipt.RecordID = "7"
	var b bytes.Buffer
	if err := RenderMemberFavoriteCategory(&b, v); err == nil || b.Len() != 0 {
		t.Fatal("clear readback bound to wrong category")
	}
	for _, lang := range []string{"1", "2"} {
		c := memberCategoryFixture(MemberFavoriteCategoryDelete)
		c.Lang = lang
		text := memberCategoryRenderFixture(t, c)
		want := "確定要刪除嗎？是！"
		if lang == "2" {
			want = "Are you sure? YES"
		}
		if !strings.Contains(text, want) {
			t.Fatal("original category confirmation language changed")
		}
	}
}
