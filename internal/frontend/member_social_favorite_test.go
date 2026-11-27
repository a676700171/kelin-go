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

func memberSocialFixtureLink(key, path string, q map[string]string) BookListLink {
	values := url.Values{"siteid": {"1000"}}
	for k, v := range q {
		values.Set(k, v)
	}
	return BookListLink{Key: key, Label: key, URL: path + "?" + values.Encode()}
}
func memberSocialFixtureBase() MemberSocialBaseView {
	back := MyFilePath + "?siteid=1000"
	return MemberSocialBaseView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "actual-member", Lang: "0", SiteName: "Actual site",
			Navigation: &NativeAccountNavigation{State: NativeAccountMember, LoginURL: LoginPath + "?siteid=1000", MyFileURL: back, LogoutURL: LogoutPath + "?siteid=1000", RegistrationPendingReason: "Unavailable"}},
		Outcome: MemberSocialReady, Admission: &MemberSocialAdmission{OwnerUserID: "42", Granted: true}, OriginalPage: "2", BackURL: back, Variant: "HTML",
		SourceReturn: memberSocialFixtureLink("source", MyFilePath, nil), Home: memberSocialFixtureLink("home", "/wapindex.html", map[string]string{"classid": "0"}),
	}
}
func memberSocialFixtureHidden(base MemberSocialBaseView, action, typeName, typeID string, order []string, csrf bool) []NativeHiddenField {
	values := map[string]string{"action": action, "siteid": base.SiteID, "classid": base.ClassID, "sid": base.SID, "id": base.RecordID, "page": base.OriginalPage, "backurl": base.BackURL, typeName: typeID}
	out := []NativeHiddenField{}
	for _, k := range order {
		out = append(out, NativeHiddenField{Name: k, Value: values[k]})
	}
	if csrf {
		out = append(out, NativeHiddenField{Name: "csrf", Value: "actual-session-csrf"})
	}
	return out
}
func memberSocialFixture(kind MemberSocialKind) MemberSocialView {
	base := memberSocialFixtureBase()
	view := MemberSocialView{MemberSocialBaseView: base, Kind: kind, FriendType: "0"}
	if kind == MemberSocialList {
		view.Search = &MemberSocialSearch{Key: "88", HiddenFields: memberSocialFixtureHidden(base, "class", "friendtype", "0", []string{"action", "siteid", "classid", "backurl", "friendtype", "sid"}, false)}
		del := memberSocialFixtureLink("delete", "/bbs/friendlist_del.html", map[string]string{"id": "77", "friendtype": "0", "page": "2", "action": "del"})
		remark := memberSocialFixtureLink("remark", "/bbs/friendlist_mod.html", map[string]string{"id": "77", "friendtype": "0", "page": "2"})
		clear := memberSocialFixtureLink("clear", "/bbs/friendlist_del.html", map[string]string{"action": "delall", "friendtype": "0"})
		view.Clear = &clear
		view.Rows = []MemberSocialRow{{ID: "77", IndexText: "9", TargetUserID: "88", Nickname: "Actual friend", Remark: "Actual remark", Date: "actual date",
			Profile: memberSocialFixtureLink("profile", "/bbs/userinfo.html", map[string]string{"touserid": "88"}),
			Message: memberSocialFixtureLink("message", "/bbs/messagelist_add.html", map[string]string{"touserid": "88", "types": "0"}), Delete: &del, RemarkLink: &remark}}
	} else {
		view.RecordID = "77"
		base = view.MemberSocialBaseView
		view.SourceReturn = memberSocialFixtureLink("source", "/bbs/friendlist.html", map[string]string{"friendtype": "0", "page": "2", "backurl": base.BackURL})
		if kind == MemberSocialRemark {
			view.RemarkForm = &MemberSocialRemarkForm{Remark: "Original <remark>", HiddenFields: memberSocialFixtureHidden(base, "gomod", "friendtype", "0", []string{"action", "classid", "siteid", "id", "page", "backurl", "friendtype", "sid"}, true)}
		} else {
			view.Outcome = MemberSocialConfirm
			view.Confirmation = &MemberSocialDeleteConfirmation{ActionURL: "/bbs/friendlist_del.html", Operation: "godel", HiddenFields: memberSocialFixtureHidden(base, "godel", "friendtype", "0", []string{"action", "siteid", "classid", "id", "page", "friendtype", "backurl", "sid"}, true)}
		}
	}
	return view
}
func memberFavoriteFixture(kind MemberFavoriteKind) MemberFavoriteView {
	base := memberSocialFixtureBase()
	view := MemberFavoriteView{MemberSocialBaseView: base, Kind: kind, FavTypeID: "3", Title: "Actual category"}
	item := MemberFavoriteItem{ID: "7", IndexText: "8", Title: "Actual bookmark <title>", URL: "/bbs/view.html?siteid=1000&id=5", Date: "actual date"}
	options := []MemberFavoriteOption{{Value: "0", Label: "0_系统分类所有"}, {Value: "3", Label: "3_Actual category"}}
	switch kind {
	case MemberFavoriteOverview:
		view.FavTypeID = "0"
		view.RecentItems = []MemberFavoriteItem{item}
		view.DefaultCategory = memberSocialFixtureLink("default", "/bbs/favlist.html", map[string]string{"favtypeid": "0"})
		view.Categories = []MemberFavoriteCategory{{ID: "3", Title: "Actual category", Link: memberSocialFixtureLink("category", "/bbs/favlist.html", map[string]string{"favtypeid": "3"})}}
		view.Add = memberSocialFixtureLink("add", "/bbs/favlist_add.html", nil)
		view.AddCategory = BookListLink{Key: "add-category", Label: "添加分类", PendingReason: "Actual category manager unavailable"}
	case MemberFavoriteList:
		view.ListForm = &MemberSocialSearch{HiddenFields: memberSocialFixtureHidden(base, "class", "favtypeid", "3", []string{"action", "siteid", "classid", "backurl", "favtypeid", "sid"}, false)}
		move := memberSocialFixtureLink("move", "/bbs/favlist_change.html", map[string]string{"id": "7", "favtypeid": "3", "page": "2"})
		del := memberSocialFixtureLink("delete", "/bbs/favlist_del.html", map[string]string{"id": "7", "favtypeid": "3", "page": "2", "action": "del"})
		item.Move, item.Delete = &move, &del
		view.Items = []MemberFavoriteItem{item}
		view.Add = memberSocialFixtureLink("add", "/bbs/favlist_add.html", map[string]string{"favtypeid": "3"})
		clear := memberSocialFixtureLink("clear", "/bbs/favlist_del.html", map[string]string{"favtypeid": "3", "action": "delall"})
		view.Clear = &clear
		view.Overview = memberSocialFixtureLink("overview", "/bbs/myfav.html", nil)
	case MemberFavoriteAdd:
		view.AddForm = &MemberFavoriteAddForm{Title: "Actual new bookmark", URL: "https://example.test/saved", Options: options, HiddenFields: memberSocialFixtureHidden(base, "goadd", "favtypeid", "3", []string{"action", "siteid", "classid", "backurl", "sid"}, true)}
		view.Overview = memberSocialFixtureLink("list", "/bbs/favlist.html", map[string]string{"favtypeid": "3"})
	case MemberFavoriteMove:
		view.RecordID = "7"
		view.ToFavTypeID = "4"
		base = view.MemberSocialBaseView
		view.MoveForm = &MemberFavoriteMoveForm{Options: options, HiddenFields: memberSocialFixtureHidden(base, "gomod", "favtypeid", "3", []string{"action", "id", "classid", "siteid", "page", "favtypeid", "sid"}, true)}
		view.SourceReturn = memberSocialFixtureLink("original-list", "/bbs/favlist.html", map[string]string{"favtypeid": "3", "page": "2"})
		view.Overview = memberSocialFixtureLink("new-list", "/bbs/favlist.html", map[string]string{"favtypeid": "4", "page": "1"})
	case MemberFavoriteDelete:
		view.RecordID = "7"
		base = view.MemberSocialBaseView
		view.Outcome = MemberSocialConfirm
		view.SourceReturn = memberSocialFixtureLink("source", "/bbs/favlist.html", map[string]string{"favtypeid": "3", "page": "2"})
		view.Confirmation = &MemberSocialDeleteConfirmation{ActionURL: "/bbs/favlist_del.html", Operation: "godel", HiddenFields: memberSocialFixtureHidden(base, "godel", "favtypeid", "3", []string{"action", "siteid", "classid", "id", "page", "favtypeid", "backurl", "sid"}, true)}
	}
	return view
}
func memberSocialRenderFixture(t *testing.T, view MemberSocialView) string {
	t.Helper()
	var b bytes.Buffer
	if err := RenderMemberSocial(&b, view); err != nil {
		t.Fatal(err)
	}
	return b.String()
}
func memberFavoriteRenderFixture(t *testing.T, view MemberFavoriteView) string {
	t.Helper()
	var b bytes.Buffer
	if err := RenderMemberFavorite(&b, view); err != nil {
		t.Fatal(err)
	}
	return b.String()
}
func TestMemberSocialAllOriginalKindsAndDynamicVariants(t *testing.T) {
	for _, kind := range []MemberSocialKind{MemberSocialList, MemberSocialRemark, MemberSocialDelete} {
		for _, variant := range []string{"HTML", "TEXT"} {
			view := memberSocialFixture(kind)
			view.Variant = variant
			before := view
			body := memberSocialRenderFixture(t, view)
			path, _ := MemberSocialPath(kind)
			if !strings.Contains(body, "data-native-slot=\"body\"") || !strings.Contains(body, path) || strings.Contains(body, ".aspx") || strings.Contains(body, "<wml") || !reflect.DeepEqual(view, before) {
				t.Fatal("social original dynamic body lost native page or mutated facts")
			}
		}
	}
}
func TestMemberSocialReversePursuitOriginalControlsDifferByVariant(t *testing.T) {
	view := memberSocialFixture(MemberSocialList)
	view.FriendType = "4"
	view.Search.HiddenFields[4].Value = "4"
	view.Rows[0].Delete, view.Rows[0].RemarkLink, view.Rows[0].Remark = nil, nil, ""
	view.Clear = nil
	body := memberSocialRenderFixture(t, view)
	if strings.Contains(body, "friendlist_del.html") || strings.Contains(body, "friendlist_mod.html") {
		t.Fatal("HTML reverse pursuit invented owner controls")
	}
	view.Variant = "TEXT"
	clear := memberSocialFixtureLink("clear", "/bbs/friendlist_del.html", map[string]string{"action": "delall", "friendtype": "4"})
	view.Clear = &clear
	body = memberSocialRenderFixture(t, view)
	if !strings.Contains(body, "friendlist_del.html") {
		t.Fatal("TEXT original clear capability was deleted")
	}
}
func TestMemberSocialNullAndEmptyListsRemainDistinct(t *testing.T) {
	v := memberSocialFixture(MemberSocialList)
	v.Rows = nil
	v.RowsNull = true
	null := memberSocialRenderFixture(t, v)
	v.Rows = []MemberSocialRow{}
	v.RowsNull = false
	empty := memberSocialRenderFixture(t, v)
	if !strings.Contains(null, "没有我的好友") || strings.Contains(empty, "没有我的好友") {
		t.Fatal("null-list hint was derived from row count")
	}
}
func TestMemberSocialRemarkFieldAndHiddenOrderAreOriginal(t *testing.T) {
	body := memberSocialRenderFixture(t, memberSocialFixture(MemberSocialRemark))
	names := []string{"remark", "action", "classid", "siteid", "id", "page", "backurl", "friendtype", "sid", "csrf", "bt"}
	last := -1
	for _, n := range names {
		i := strings.Index(body, "name=\""+n+"\"")
		if i <= last {
			t.Fatal("original remark/control order changed", n)
		}
		last = i
	}
	if !strings.Contains(body, "Original &lt;remark&gt;") {
		t.Fatal("ordinary stored remark was not escaped")
	}
}
func TestMemberFavoriteAllOriginalPagesAndVariants(t *testing.T) {
	for _, kind := range []MemberFavoriteKind{MemberFavoriteOverview, MemberFavoriteList, MemberFavoriteAdd, MemberFavoriteMove, MemberFavoriteDelete} {
		for _, variant := range []string{"HTML", "TEXT"} {
			view := memberFavoriteFixture(kind)
			view.Variant = variant
			body := memberFavoriteRenderFixture(t, view)
			if strings.Contains(body, ".aspx") || strings.Contains(body, "<wml") || !strings.Contains(body, "data-native-slot=\"body\"") {
				t.Fatal("favorite page is not native dynamic HTML")
			}
		}
	}
}
func TestMemberFavoriteMyFavOverviewIsNotFavList(t *testing.T) {
	overview := memberFavoriteRenderFixture(t, memberFavoriteFixture(MemberFavoriteOverview))
	list := memberFavoriteRenderFixture(t, memberFavoriteFixture(MemberFavoriteList))
	for _, s := range []string{"最新收藏", "我的分类", "添加分类"} {
		if !strings.Contains(overview, s) {
			t.Fatal("myfav overview lost original section", s)
		}
	}
	if strings.Contains(overview, "name=\"key\"") || !strings.Contains(list, "name=\"key\"") || strings.Contains(list, "最新收藏") {
		t.Fatal("myfav and favlist were collapsed")
	}
}
func TestMemberFavoriteNullRecentCategoriesAndEmptyAreNotFabricated(t *testing.T) {
	v := memberFavoriteFixture(MemberFavoriteOverview)
	v.RecentItems, v.Categories = nil, nil
	v.RowsNull, v.CategoriesNull = true, true
	body := memberFavoriteRenderFixture(t, v)
	if !strings.Contains(body, "没有记录") || !strings.Contains(body, "没有建分类，请先建立") {
		t.Fatal("original null hints disappeared")
	}
	v.RowsNull, v.CategoriesNull = false, false
	v.RecentItems = []MemberFavoriteItem{}
	v.Categories = []MemberFavoriteCategory{}
	body = memberFavoriteRenderFixture(t, v)
	if strings.Contains(body, "没有记录") || strings.Contains(body, "没有建分类") {
		t.Fatal("renderer invented null hints for empty collections")
	}
}
func TestMemberFavoriteAddAndMoveFieldsRemainExact(t *testing.T) {
	add := memberFavoriteRenderFixture(t, memberFavoriteFixture(MemberFavoriteAdd))
	move := memberFavoriteRenderFixture(t, memberFavoriteFixture(MemberFavoriteMove))
	for _, n := range []string{"favtypeid", "title", "url", "action", "siteid", "classid", "backurl", "sid", "csrf", "g"} {
		if !strings.Contains(add, "name=\""+n+"\"") {
			t.Fatal("add field missing", n)
		}
	}
	for _, n := range []string{"tofavtypeid", "action", "id", "classid", "siteid", "page", "favtypeid", "sid", "csrf", "bt"} {
		if !strings.Contains(move, "name=\""+n+"\"") {
			t.Fatal("move field missing", n)
		}
	}
}
func TestMemberFavoriteMoveSuccessKeepsFormAndBothRealReturnLists(t *testing.T) {
	v := memberFavoriteFixture(MemberFavoriteMove)
	v.Outcome = MemberSocialSucceeded
	v.Feedback = MemberSocialFeedback{Info: "OK", Text: "Actual transfer success"}
	v.Receipt = &MemberSocialReceipt{OwnerUserID: "42", Operation: "gomod", RecordID: "7", FromTypeID: "3", ToTypeID: "4", Committed: true, ReadBackVerified: true}
	body := memberFavoriteRenderFixture(t, v)
	if !strings.Contains(body, "name=\"tofavtypeid\"") || !strings.Contains(body, "new-list") || !strings.Contains(body, "original-list") {
		t.Fatal("original OK transfer form or returns were hidden")
	}
	v.Receipt.ToTypeID = "5"
	var b bytes.Buffer
	if err := RenderMemberFavorite(&b, v); err == nil || b.Len() != 0 {
		t.Fatal("wrong destination receipt leaked success")
	}
}
func TestMemberSocialAndFavoriteSuccessNeverInventCommitOrReadback(t *testing.T) {
	s := memberSocialFixture(MemberSocialRemark)
	s.Outcome = MemberSocialSucceeded
	s.RemarkForm = nil
	s.Feedback = MemberSocialFeedback{Info: "OK", Text: "Actual success"}
	f := memberFavoriteFixture(MemberFavoriteAdd)
	f.RecordID = "7"
	f.Outcome = MemberSocialAdded
	f.AddForm = nil
	f.Feedback = MemberSocialFeedback{Info: "ADDOK", Text: "Actual added"}
	for _, good := range []bool{false, true} {
		if good {
			s.Receipt = &MemberSocialReceipt{OwnerUserID: "42", Operation: "gomod", RecordID: "77", Committed: true, ReadBackVerified: true}
			f.Receipt = &MemberSocialReceipt{OwnerUserID: "42", Operation: "goadd", RecordID: "7", FromTypeID: "3", Committed: true, ReadBackVerified: true}
		}
		var a, b bytes.Buffer
		se := RenderMemberSocial(&a, s)
		fe := RenderMemberFavorite(&b, f)
		if good && (se != nil || fe != nil) || !good && (se == nil || fe == nil || a.Len() != 0 || b.Len() != 0) {
			t.Fatal("write receipt admission changed")
		}
		if good && strings.Contains(b.String(), "name=\"title\"") {
			t.Fatal("ADDOK exposed the original hidden add form")
		}
	}
}
func TestMemberSocialConfirmationsRetainVisibleActionAndRealCSRF(t *testing.T) {
	s := memberSocialRenderFixture(t, memberSocialFixture(MemberSocialDelete))
	f := memberFavoriteRenderFixture(t, memberFavoriteFixture(MemberFavoriteDelete))
	for _, body := range []string{s, f} {
		if !strings.Contains(body, "确定要删除吗？是！") || !strings.Contains(body, "method=\"post\"") || !strings.Contains(body, "name=\"csrf\"") || !strings.Contains(body, "value=\"godel\"") {
			t.Fatal("native confirmation lost original action or actual CSRF")
		}
	}
}
func TestMemberSocialBadOwnerContextControlsAndLinksFailAtomically(t *testing.T) {
	cases := []func(*MemberSocialView){
		func(v *MemberSocialView) { v.Admission = nil }, func(v *MemberSocialView) { v.Navigation = nil },
		func(v *MemberSocialView) { v.FriendType = "3" }, func(v *MemberSocialView) { v.Rows[0].Profile.URL += "&siteid=1001" },
		func(v *MemberSocialView) { v.Rows[0].TargetUserID = "99" }, func(v *MemberSocialView) { v.Rows[0].Delete = nil },
		func(v *MemberSocialView) {
			v.Search.HiddenFields = append(v.Search.HiddenFields, NativeHiddenField{Name: "password", Value: "private"})
		},
		func(v *MemberSocialView) { v.RowsNull = true },
	}
	for _, mutate := range cases {
		v := memberSocialFixture(MemberSocialList)
		mutate(&v)
		var b bytes.Buffer
		if err := RenderMemberSocial(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("invalid social view leaked partial content")
		}
	}
	v := memberSocialFixture(MemberSocialRemark)
	v.RemarkForm.HiddenFields[len(v.RemarkForm.HiddenFields)-1].Value = ""
	var b bytes.Buffer
	if err := RenderMemberSocial(&b, v); err == nil || b.Len() != 0 {
		t.Fatal("missing actual CSRF admitted a form")
	}
}
func TestMemberFavoriteSafeBookmarksAndHiddenControlsAreAtomic(t *testing.T) {
	for _, target := range []string{"javascript:alert(1)", "data:text/html,private", "https://user:password@example.test/a", "//example.test/a", "/bbs/view.aspx?siteid=1000"} {
		v := memberFavoriteFixture(MemberFavoriteList)
		v.Items[0].URL = target
		var b bytes.Buffer
		if err := RenderMemberFavorite(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("unsafe bookmark leaked output", target)
		}
	}
	v := memberFavoriteFixture(MemberFavoriteList)
	v.Items[0].URL = "https://example.test/saved?a=1&b=2"
	if !strings.Contains(memberFavoriteRenderFixture(t, v), "https://example.test/saved?a=1&amp;b=2") {
		t.Fatal("original external bookmark capability was deleted")
	}
	v = memberFavoriteFixture(MemberFavoriteAdd)
	v.AddForm.HiddenFields = append(v.AddForm.HiddenFields, NativeHiddenField{Name: "title", Value: "shadow"})
	var b bytes.Buffer
	if err := RenderMemberFavorite(&b, v); err == nil || b.Len() != 0 {
		t.Fatal("hidden control shadow admitted")
	}
}

type memberSocialFavoriteStub struct {
	social         MemberSocialResult
	favorite       MemberFavoriteResult
	loads, submits int
	request        *http.Request
	socialKind     MemberSocialKind
	favoriteKind   MemberFavoriteKind
	err            error
}

func (s *memberSocialFavoriteStub) LoadMemberSocialPage(_ context.Context, r *http.Request, k MemberSocialKind) (MemberSocialResult, error) {
	s.loads++
	s.request, s.socialKind = r, k
	if s.social.View.Kind == "" {
		s.social = MemberSocialResult{Status: 200, View: memberSocialFixture(k)}
	}
	return s.social, s.err
}
func (s *memberSocialFavoriteStub) SubmitMemberSocialPage(_ context.Context, r *http.Request, k MemberSocialKind) (MemberSocialResult, error) {
	s.submits++
	s.request, s.socialKind = r, k
	if s.social.View.Kind == "" {
		s.social = MemberSocialResult{Status: 200, View: memberSocialFixture(k)}
	}
	return s.social, s.err
}
func (s *memberSocialFavoriteStub) LoadMemberFavoritePage(_ context.Context, r *http.Request, k MemberFavoriteKind) (MemberFavoriteResult, error) {
	s.loads++
	s.request, s.favoriteKind = r, k
	if s.favorite.View.Kind == "" {
		s.favorite = MemberFavoriteResult{Status: 200, View: memberFavoriteFixture(k)}
	}
	return s.favorite, s.err
}
func (s *memberSocialFavoriteStub) SubmitMemberFavoritePage(_ context.Context, r *http.Request, k MemberFavoriteKind) (MemberFavoriteResult, error) {
	s.submits++
	s.request, s.favoriteKind = r, k
	if s.favorite.View.Kind == "" {
		s.favorite = MemberFavoriteResult{Status: 200, View: memberFavoriteFixture(k)}
	}
	return s.favorite, s.err
}
func TestMemberSocialFavoriteSeventeenNativeRoutesRequireRealServicesAndAreAtomic(t *testing.T) {
	stub := &memberSocialFavoriteStub{}
	if _, err := NewMemberSocialFavoriteFrontend(nil, stub); err == nil {
		t.Fatal("missing social provider admitted")
	}
	var typed *memberSocialFavoriteStub
	if _, err := NewMemberSocialFavoriteFrontend(stub, typed); err == nil {
		t.Fatal("typed nil favorite provider admitted")
	}
	f, _ := NewMemberSocialFavoriteFrontend(stub, stub)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 17 {
		t.Fatal("native batch is incomplete")
	}
	for _, route := range r.Routes() {
		if strings.Contains(route.Path, ".aspx") {
			t.Fatal("legacy route registered")
		}
	}
	for _, path := range []string{"/bbs/favlist_add.html", "/bbs/*legacy"} {
		probe := gin.New()
		probe.GET(path, func(*gin.Context) {})
		before := len(probe.Routes())
		if err := f.RegisterNativeRoutes(probe); err == nil || len(probe.Routes()) != before {
			t.Fatal("conflict partially registered family")
		}
	}
}
func TestMemberSocialFavoriteRequestsDispatchOnceUnchangedIncludingOriginalWriteGET(t *testing.T) {
	cases := []struct {
		method, path string
		submit       bool
	}{
		{"GET", "/bbs/friendlist.html?action=class", false}, {"POST", "/bbs/friendlist.html", true}, {"GET", "/bbs/friendlist.html?action=addfriend", true},
		{"GET", "/bbs/friendlist_mod.html?action=gomod", false}, {"GET", "/bbs/friendlist_del.html?action=del", false}, {"GET", "/bbs/friendlist_del.html?action=godelall", true},
		{"GET", "/bbs/myfav.html", false}, {"POST", "/bbs/favlist.html", true}, {"GET", "/bbs/favlist_del.html?action=godel", true}, {"GET", "/bbs/favlist_add.html?action=goadd", false},
	}
	for _, c := range cases {
		s := &memberSocialFavoriteStub{}
		f, _ := NewMemberSocialFavoriteFrontend(s, s)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(c.method, c.path, strings.NewReader("original=body&secret=not-reflected"))
		req.Header.Set("Cookie", "actual=bound")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		body, _ := io.ReadAll(req.Body)
		if w.Code != 200 || s.request != req || string(body) != "original=body&secret=not-reflected" || s.request.Header.Get("Cookie") != "actual=bound" || c.submit && (s.submits != 1 || s.loads != 0) || !c.submit && (s.loads != 1 || s.submits != 0) {
			t.Fatal("request was replaced/consumed/replayed or wrong service invoked", c.path, w.Code)
		}
	}
}
func TestMemberSocialFavoriteCookieBodyAndRedirectPreflightAreAtomic(t *testing.T) {
	for _, bad := range []string{"cookie", "view", "status", "redirect-with-view"} {
		s := &memberSocialFavoriteStub{social: MemberSocialResult{Status: 200, View: memberSocialFixture(MemberSocialList), SetCookies: []string{"probe=1; Path=/; HttpOnly"}}}
		switch bad {
		case "cookie":
			s.social.SetCookies = []string{"bad\r\nHeader: value"}
		case "view":
			s.social.View.Rows[0].Profile.URL = "javascript:private"
		case "status":
			s.social.Status = 201
		case "redirect-with-view":
			s.social.Status = 303
			s.social.RedirectURL = MyFilePath + "?siteid=1000"
		}
		f, _ := NewMemberSocialFavoriteFrontend(s, s)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/bbs/friendlist.html", nil))
		if w.Code != 503 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "data-social-row") {
			t.Fatal("failed preflight leaked cookie/body/Location")
		}
	}
}
func TestMemberSocialFavoriteUnavailableNeverExposesStaleRecords(t *testing.T) {
	s := memberSocialFixture(MemberSocialList)
	s.Outcome = MemberSocialDenied
	s.Admission = nil
	s.Feedback = MemberSocialFeedback{Text: "Actual denial"}
	f := memberFavoriteFixture(MemberFavoriteOverview)
	f.Outcome = MemberSocialPending
	f.Admission = nil
	f.Feedback = MemberSocialFeedback{Text: "Actual unavailable"}
	if strings.Contains(memberSocialRenderFixture(t, s), "Actual friend") || strings.Contains(memberFavoriteRenderFixture(t, f), "Actual bookmark") {
		t.Fatal("safe outcome leaked captured owner data")
	}
}
func TestMemberSocialFavoriteScopedCSSIsCompactWithoutCardOrGridRedesign(t *testing.T) {
	css, err := memberSocialFavoriteAssets.ReadFile("assets/member-social-favorites.css")
	if err != nil {
		t.Fatal(err)
	}
	text := string(css)
	if !strings.Contains(text, "min-height: 32px") || !strings.Contains(text, "width: auto") || strings.Contains(text, "grid") || strings.Contains(text, "border-radius") || regexp.MustCompile(`(?i)(?:^|[;{}])\s*width\s*:\s*100%`).MatchString(text) {
		t.Fatal("family CSS is not compact original flow")
	}
}
