package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Embedded unused methods are intentionally not fake successes. These tests
// are source declarations only: NOTRUN, and no fixture is production-wired.
type nativeRelationsServiceTestStore struct {
	NativeMemberRelationsStore
	trace       []string
	count, lock int64
	friendTotal int64
	friendRows  []*auth.WAPReferenceFriendListItem
	exists      bool
	fail        string
	category    *auth.WAPFavoriteSubject
	favorite    *auth.WAPFavoriteDetail
}

func (f *nativeRelationsServiceTestStore) FriendActionSnapshot(_ context.Context, o *auth.NativeMemberRelationOwner) (repository.NativeForumDetailActionState, error) {
	f.trace = append(f.trace, "snapshot")
	s, u, e := o.IDs()
	return repository.NativeForumDetailActionState{SiteID: s, UserID: u, ActionTime: time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai()), ActionState: "0"}, e
}
func (f *nativeRelationsServiceTestStore) FriendToday(context.Context, *auth.NativeMemberRelationOwner) (int64, error) {
	f.trace = append(f.trace, "today")
	return f.count, nil
}
func (f *nativeRelationsServiceTestStore) FriendLocked(context.Context, *auth.NativeMemberRelationOwner) (int64, error) {
	f.trace = append(f.trace, "lock")
	return f.lock, nil
}
func (f *nativeRelationsServiceTestStore) FriendExists(context.Context, *auth.NativeMemberRelationOwner, int64, int64) (bool, error) {
	f.trace = append(f.trace, "exists")
	return f.exists, nil
}
func (f *nativeRelationsServiceTestStore) AddFriend(context.Context, *auth.NativeMemberRelationOwner, int64, int64, legacy.Text) (repository.NativeMemberRelationReceipt, error) {
	f.trace = append(f.trace, "insert")
	r := repository.NativeMemberRelationReceipt{Operation: "addfriend", RecordID: 42, Attempted: true, Committed: true, ReadBackVerified: true}
	if f.fail == "insert" {
		r.ReadBackVerified = false
		return r, errors.New("controlled insert readback failure")
	}
	return r, nil
}
func (f *nativeRelationsServiceTestStore) NotifyFriend(context.Context, *auth.NativeMemberRelationOwner, int64, legacy.Text, legacy.Text, legacy.Text) error {
	f.trace = append(f.trace, "notify")
	if f.fail == "notify" {
		return errors.New("controlled notification failure")
	}
	return nil
}
func (f *nativeRelationsServiceTestStore) FriendAction6(_ context.Context, _ *auth.NativeMemberRelationOwner, _ *auth.SiteInfo, s repository.NativeForumDetailActionState, _ legacy.Text, _ legacy.Text, _ func() time.Time) (legacy.Text, error) {
	f.trace = append(f.trace, "action6")
	if s.UserID != 1001 {
		return nil, errors.New("snapshot scope")
	}
	if f.fail == "action" {
		return nil, errors.New("controlled action failure")
	}
	return nil, nil
}
func (f *nativeRelationsServiceTestStore) FriendCount(context.Context, *auth.NativeMemberRelationOwner, legacy.Text, bool) (int64, error) {
	f.trace = append(f.trace, "count")
	return f.friendTotal, nil
}
func (f *nativeRelationsServiceTestStore) FriendList(context.Context, *auth.NativeMemberRelationOwner, auth.WAPReferenceUserInfoListQuery, bool) ([]*auth.WAPReferenceFriendListItem, error) {
	f.trace = append(f.trace, "list")
	return f.friendRows, nil
}

func TestNativeRelationsSocialProfileTargetsRequireActualRouteCapability(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "pending", true: "connected"}[enabled], func(t *testing.T) {
			service, store, fixture := nativeRelationsServiceFixture(t)
			service.ProfileRouteEnabled = enabled
			date, err := legacy.CLRBusinessDateTime(fixture.envelope.clock, 2)
			if err != nil {
				t.Fatal(err)
			}
			store.friendTotal = 1
			store.friendRows = []*auth.WAPReferenceFriendListItem{{ID: 42, SiteID: 1000, UserID: 1001, FriendUserID: 1002, FriendUsername: legacy.Text{}, FriendNickname: legacy.TextFromString("target"), AddTime: date}}
			r, _ := nativePageRequest(t, "/bbs/friendlist.html", true, "&action=class&friendtype=0")
			result, err := service.LoadMemberSocialPage(context.Background(), r, frontend.MemberSocialList)
			if err != nil || len(result.View.Rows) != 1 {
				t.Fatalf("result=%+v err=%v cause=%v", result, err, errors.Unwrap(err))
			}
			profile := result.View.Rows[0].Profile
			if !enabled && (profile.URL != "" || profile.PendingReason == "") || enabled && (profile.URL == "" || profile.PendingReason != "") {
				t.Fatalf("profile capability mismatch: %+v", profile)
			}
			if enabled {
				u, err := url.Parse(profile.URL)
				if err != nil || u.Path != "/bbs/userinfo.html" || u.Query().Get("touserid") != "1002" || u.Query().Get("sid") != result.View.SID {
					t.Fatalf("profile context changed: %s", profile.URL)
				}
			}
		})
	}
}
func (f *nativeRelationsServiceTestStore) Categories(context.Context, *auth.NativeMemberRelationOwner) ([]*auth.WAPFavoriteSubject, error) {
	if f.category == nil {
		return nil, nil
	}
	copy := *f.category
	return []*auth.WAPFavoriteSubject{&copy}, nil
}
func (f *nativeRelationsServiceTestStore) Category(_ context.Context, o *auth.NativeMemberRelationOwner, id int64) (*auth.WAPFavoriteSubject, error) {
	if f.category == nil || f.category.ID != id {
		return nil, nil
	}
	copy := *f.category
	if !o.Owns(copy.SiteID, copy.UserID) {
		return nil, auth.ErrNativeMemberRelations
	}
	return &copy, nil
}
func (f *nativeRelationsServiceTestStore) Favorite(context.Context, *auth.NativeMemberRelationOwner, int64) (*auth.WAPFavoriteDetail, error) {
	return f.favorite, nil
}
func (f *nativeRelationsServiceTestStore) AddCategory(_ context.Context, _ *auth.NativeMemberRelationOwner, m *auth.WAPFavoriteSubject) (repository.NativeMemberRelationReceipt, error) {
	f.trace = append(f.trace, "category-add")
	copy := *m
	copy.ID = 71
	f.category = &copy
	return repository.NativeMemberRelationReceipt{Operation: "goadd", RecordID: 71, Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f *nativeRelationsServiceTestStore) ModifyCategory(_ context.Context, _ *auth.NativeMemberRelationOwner, m *auth.WAPFavoriteSubject) (repository.NativeMemberRelationReceipt, error) {
	f.trace = append(f.trace, "category-mod")
	copy := *m
	f.category = &copy
	return repository.NativeMemberRelationReceipt{Operation: "gomod", RecordID: m.ID, Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f *nativeRelationsServiceTestStore) DeleteCategories(_ context.Context, _ *auth.NativeMemberRelationOwner, id int64, all bool) (repository.NativeMemberRelationReceipt, error) {
	f.trace = append(f.trace, "category-delete")
	f.category = nil
	op := "godel"
	if all {
		op = "godelall"
	}
	return repository.NativeMemberRelationReceipt{Operation: op, RecordID: id, Attempted: true, Committed: true, ReadBackVerified: true}, nil
}

type nativeRelationsServiceTestProfiles struct {
	base   *nativePageFixture
	target auth.UserInfo
	trace  *[]string
}

func (f nativeRelationsServiceTestProfiles) GetUserInfo(ctx context.Context, user, site int64, at time.Time) (*auth.UserInfo, error) {
	if user == 1002 {
		*f.trace = append(*f.trace, "lookup")
		copy := f.target
		return &copy, nil
	}
	return f.base.GetUserInfo(ctx, user, site, at)
}
func nativeRelationsServiceFixture(t *testing.T) (NativeMemberRelationsService, *nativeRelationsServiceTestStore, *nativePageFixture) {
	t.Helper()
	pages, fixture, sessions, _ := nativePageTestSource(t)
	fixture.envelope.site.MaxPerPageDefault = 20
	pages.Settings = nativePageTestSettings(t, map[string]string{"KL_DelOnlineTime": "0", "KL_ADDFriendCount": "10"})
	store := &nativeRelationsServiceTestStore{lock: -1, count: 10}
	pages.Profiles = nativeRelationsServiceTestProfiles{base: fixture, target: auth.UserInfo{SiteID: 1000, UserID: 1002, Nickname: "target"}, trace: &store.trace}
	return NativeMemberRelationsService{Pages: pages, Sessions: sessions, Storage: store, Now: func() time.Time { return fixture.envelope.clock }, SourceFriendAddGET: true, CategoryRoutesEnabled: true}, store, fixture
}
func nativeRelationsFormRequest(t *testing.T, path string, fields []frontend.NativeHiddenField, values url.Values) *http.Request {
	t.Helper()
	if values == nil {
		values = url.Values{}
	}
	for _, field := range fields {
		values.Set(field.Name, field.Value)
	}
	r := httptest.NewRequest(http.MethodPost, "http://example.test"+path, strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.RemoteAddr = "198.51.100.7:3210"
	r.AddCookie(&http.Cookie{Name: "sidexample", Value: nativeEnvelopeToken(t, "1000")})
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
	return r
}

func TestNativeRelationsGETOriginalFriendChainUsesAdmittedOwner(t *testing.T) {
	service, store, _ := nativeRelationsServiceFixture(t)
	r, _ := nativePageRequest(t, "/bbs/friendlist.html", true, "&action=addfriend&friendtype=0&touserid=1002&userid=9999")
	result, err := service.SubmitMemberSocialPage(context.Background(), r, frontend.MemberSocialList)
	want := []string{"snapshot", "lookup", "today", "lock", "exists", "insert", "notify", "action6", "count", "list"}
	if err != nil || result.View.Outcome != frontend.MemberSocialSucceeded || result.View.Receipt == nil || result.View.Receipt.OwnerUserID != "1001" || !reflect.DeepEqual(store.trace, want) {
		t.Fatalf("%+v %v %v", result, err, store.trace)
	}
}
func TestNativeRelationsGETAnonymousAndLoadNeverWrite(t *testing.T) {
	service, store, _ := nativeRelationsServiceFixture(t)
	r, _ := nativePageRequest(t, "/bbs/friendlist.html", false, "&action=addfriend&friendtype=0&touserid=1002&userid=1001")
	result, err := service.SubmitMemberSocialPage(context.Background(), r, frontend.MemberSocialList)
	if err != nil || result.RedirectURL == "" || len(store.trace) != 0 || result.View.Admission != nil {
		t.Fatalf("%+v %v %v", result, err, store.trace)
	}
	r, _ = nativePageRequest(t, "/bbs/friendlist.html", true, "&action=addfriend&friendtype=0&touserid=1002")
	_, err = service.LoadMemberSocialPage(context.Background(), r, frontend.MemberSocialList)
	if err != nil || !reflect.DeepEqual(store.trace, []string{"count", "list"}) {
		t.Fatalf("%v %v", err, store.trace)
	}
}
func TestNativeRelationsGETCrossSiteTargetAndDisabledFlag(t *testing.T) {
	service, store, fixture := nativeRelationsServiceFixture(t)
	service.Pages.Profiles = nativeRelationsServiceTestProfiles{base: fixture, target: auth.UserInfo{SiteID: 9999, UserID: 1002}, trace: &store.trace}
	r, _ := nativePageRequest(t, "/bbs/friendlist.html", true, "&action=addfriend&friendtype=0&touserid=1002")
	result, err := service.SubmitMemberSocialPage(context.Background(), r, frontend.MemberSocialList)
	if err == nil || result.View.Receipt != nil || !reflect.DeepEqual(store.trace, []string{"snapshot", "lookup"}) {
		t.Fatalf("%+v %v %v", result, err, store.trace)
	}
	service, store, _ = nativeRelationsServiceFixture(t)
	service.SourceFriendAddGET = false
	r, _ = nativePageRequest(t, "/bbs/friendlist.html", true, "&action=addfriend&friendtype=0&touserid=1002")
	result, err = service.SubmitMemberSocialPage(context.Background(), r, frontend.MemberSocialList)
	if err != nil || result.Status != 503 || len(store.trace) != 0 || result.View.Outcome != frontend.MemberSocialPending {
		t.Fatalf("%+v %v", result, err)
	}
}
func TestNativeRelationsGETPartialCommitReturnsHonestNoRetryError(t *testing.T) {
	for _, fail := range []string{"insert", "notify", "action"} {
		t.Run(fail, func(t *testing.T) {
			service, store, _ := nativeRelationsServiceFixture(t)
			store.fail = fail
			r, _ := nativePageRequest(t, "/bbs/friendlist.html", true, "&action=addfriend&friendtype=0&touserid=1002")
			result, err := service.SubmitMemberSocialPage(context.Background(), r, frontend.MemberSocialList)
			var failure *NativeMemberRelationsError
			if !errors.As(err, &failure) || !failure.RetryForbidden || len(failure.Receipts) != 1 || !failure.Receipts[0].Committed || result.View.Receipt != nil || result.View.Admission != nil {
				t.Fatalf("%+v %v", result, err)
			}
		})
	}
}
func TestNativeRelationsGETSelfLockDuplicateLimitAndBlack(t *testing.T) {
	for _, tc := range []struct {
		name, target, kind, info string
		count, lock              int64
		exists                   bool
	}{
		{"source-literal-self", "01001", "0", "MY", 10, -1, false}, {"locked", "1002", "0", "LOCK", 10, 0, false},
		{"duplicate", "1002", "0", "HASEXIST", 10, -1, true}, {"over-limit", "1002", "0", "MAX", 11, -1, false},
		{"equal-limit", "1002", "0", "OK", 10, -1, false}, {"black-no-notify", "1002", "1", "OK", 10, -1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, store, _ := nativeRelationsServiceFixture(t)
			store.count, store.lock, store.exists = tc.count, tc.lock, tc.exists
			r, _ := nativePageRequest(t, "/bbs/friendlist.html", true, "&action=addfriend&friendtype="+tc.kind+"&touserid="+tc.target)
			result, err := service.SubmitMemberSocialPage(context.Background(), r, frontend.MemberSocialList)
			if err != nil || result.View.Feedback.Info != tc.info {
				t.Fatalf("%+v %v", result, err)
			}
			if tc.kind == "1" {
				for _, event := range store.trace {
					if event == "notify" {
						t.Fatal("black notification invented")
					}
				}
			}
		})
	}
}
func TestNativeRelationsCategoryRealAddModifyDeleteAndSingleUseCSRF(t *testing.T) {
	service, store, _ := nativeRelationsServiceFixture(t)
	ctx := context.Background()
	r, _ := nativePageRequest(t, "/bbs/myfav_admin.html", true, "")
	ready, err := service.LoadMemberFavoriteCategoryPage(ctx, r, frontend.MemberFavoriteCategoryAdmin)
	if err != nil {
		t.Fatal(err)
	}
	post := nativeRelationsFormRequest(t, "/bbs/myfav_admin.html", ready.View.Form.HiddenFields, url.Values{"subjectname": {"category"}, "ordernum": {"bad"}})
	added, err := service.SubmitMemberFavoriteCategoryPage(ctx, post, frontend.MemberFavoriteCategoryAdmin)
	if err != nil || added.View.Outcome != frontend.MemberFavoriteCategoryAdded || added.View.Form == nil || len(added.View.Rows) != 1 || store.category.OrderNum != 0 {
		t.Fatalf("%+v %v", added, err)
	}
	replay := nativeRelationsFormRequest(t, "/bbs/myfav_admin.html", ready.View.Form.HiddenFields, url.Values{"subjectname": {"duplicate"}})
	invalid, err := service.SubmitMemberFavoriteCategoryPage(ctx, replay, frontend.MemberFavoriteCategoryAdmin)
	if err != nil || invalid.View.Outcome != frontend.MemberFavoriteCategoryInvalid || len(store.trace) != 1 {
		t.Fatalf("%+v %v %v", invalid, err, store.trace)
	}
	r, _ = nativePageRequest(t, "/bbs/myfav_admin_mod.html", true, "&id=71&action=mod")
	edit, err := service.LoadMemberFavoriteCategoryPage(ctx, r, frontend.MemberFavoriteCategoryModify)
	if err != nil {
		t.Fatal(err)
	}
	post = nativeRelationsFormRequest(t, "/bbs/myfav_admin_mod.html", edit.View.Form.HiddenFields, url.Values{"subjectname": {"renamed"}, "ordernum": {"7"}})
	modified, err := service.SubmitMemberFavoriteCategoryPage(ctx, post, frontend.MemberFavoriteCategoryModify)
	if err != nil || modified.View.Outcome != frontend.MemberFavoriteCategoryModified || modified.View.Form != nil || store.category.OrderNum != 7 {
		t.Fatalf("%+v %v", modified, err)
	}
	r, _ = nativePageRequest(t, "/bbs/myfav_admin_del.html", true, "&id=71&action=del")
	confirm, err := service.LoadMemberFavoriteCategoryPage(ctx, r, frontend.MemberFavoriteCategoryDelete)
	if err != nil {
		t.Fatal(err)
	}
	post = nativeRelationsFormRequest(t, "/bbs/myfav_admin_del.html", confirm.View.Confirmation.HiddenFields, nil)
	deleted, err := service.SubmitMemberFavoriteCategoryPage(ctx, post, frontend.MemberFavoriteCategoryDelete)
	if err != nil || deleted.View.Outcome != frontend.MemberFavoriteCategoryDeleted || deleted.View.Confirmation != nil || store.category != nil {
		t.Fatalf("%+v %v", deleted, err)
	}
}
func TestNativeRelationsCategoryGETCannotMutateAndWrongOwnerDenied(t *testing.T) {
	service, store, _ := nativeRelationsServiceFixture(t)
	r, _ := nativePageRequest(t, "/bbs/myfav_admin.html", true, "&action=goadd&subjectname=injected")
	result, err := service.LoadMemberFavoriteCategoryPage(context.Background(), r, frontend.MemberFavoriteCategoryAdmin)
	if err != nil || result.View.Outcome != frontend.MemberFavoriteCategoryInvalid || len(store.trace) != 0 {
		t.Fatalf("%+v %v", result, err)
	}
	store.category = &auth.WAPFavoriteSubject{ID: 71, SiteID: 9999, UserID: 1001}
	r, _ = nativePageRequest(t, "/bbs/myfav_admin_mod.html", true, "&id=71")
	result, err = service.LoadMemberFavoriteCategoryPage(context.Background(), r, frontend.MemberFavoriteCategoryModify)
	if err == nil || result.View.Admission != nil || len(store.trace) != 0 {
		t.Fatalf("%+v %v", result, err)
	}
}
func TestNativeRelationsTokenContextUsesFullDigestAndFailureRotation(t *testing.T) {
	service, _, _ := nativeRelationsServiceFixture(t)
	r, _ := nativePageRequest(t, "/bbs/myfav_admin.html", true, "")
	f, unlock, redirect, err := service.open(context.Background(), r, "/bbs/myfav_admin.html")
	defer unlock()
	if err != nil || redirect != "" {
		t.Fatal(err, redirect)
	}
	a := f.tokenKey(strings.Repeat("a", 300), "goadd", "", "")
	b := f.tokenKey(strings.Repeat("a", 300)+"b", "goadd", "", "")
	if len(a) != 64 || a == b {
		t.Fatal("key truncation collision")
	}
	token, err := f.token("/bbs/myfav_admin.html", "goadd", "", "")
	if err != nil {
		t.Fatal(err)
	}
	f.post = true
	f.values, err = legacy.ParseRequestValues("", []byte(url.Values{"csrf": {token}}.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := f.consume("/bbs/myfav_admin.html", "goadd", "", "")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	ok, err = f.consume("/bbs/myfav_admin.html", "goadd", "", "")
	if err != nil || ok {
		t.Fatal("reserved token reused", ok, err)
	}
}
func TestNativeRelationsFavoriteMoveRejectsForeignOwnerBeforeMutation(t *testing.T) {
	service, store, _ := nativeRelationsServiceFixture(t)
	store.favorite = &auth.WAPFavoriteDetail{ID: 82, SiteID: 9999, UserID: 1001}
	r, _ := nativePageRequest(t, "/bbs/favlist_change.html", true, "&id=82&favtypeid=0")
	result, err := service.LoadMemberFavoritePage(context.Background(), r, frontend.MemberFavoriteMove)
	if err == nil || result.View.Admission != nil || result.View.Receipt != nil || len(store.trace) != 0 {
		t.Fatalf("%+v %v", result, err)
	}
}
