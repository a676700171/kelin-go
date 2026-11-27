package httpapp

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func friendAddTestState() *auth.WAPReferenceFriendListState {
	x := legacy.TextFromString
	s := auth.NewWAPReferenceFriendListState(x("saved"), x("10"))
	s.SiteID, s.ClassID, s.UserID = x("1000"), x("9"), x("42")
	s.HTTPStart, s.Ver, s.Lang, s.BackURL = x("http://wap.site.test/"), x("4"), x("en"), x("myfile.aspx?siteid=1000")
	s.FriendType, s.ToUserID, s.Nickname = x("0"), x("11"), x("viewer")
	return s
}

// Keep the real request adapter; only the list read callbacks are controlled.
func friendAddTestList(t *testing.T, f LegacyFlow, s *auth.WAPReferenceFriendListState, h *WAPHomepageHTTP, calls *[]string) auth.WAPReferenceFriendListPageSteps {
	t.Helper()
	p := f.bindReferenceFriendListPage(context.Background(), s, h, auth.WAPHomepageSteps{})
	owner := &struct{ name string }{"list"}
	p.SiteNumber = func(any, string) (int64, error) { return 20, nil }
	p.NewFriends = func(instance legacy.Text) (any, error) {
		*calls = append(*calls, "friends")
		if instance.String() != "saved" {
			t.Fatal("list instance", instance)
		}
		return owner, nil
	}
	p.Count = func(got any, _ legacy.Text, incoming bool) (int64, error) {
		*calls = append(*calls, "count")
		if got != owner || incoming {
			t.Fatal("wrong list count owner/direction")
		}
		return 0, nil
	}
	p.List = func(got any, q auth.WAPReferenceUserInfoListQuery, incoming bool) ([]*auth.WAPReferenceFriendListItem, error) {
		*calls = append(*calls, "list")
		// CheckCurrpage(0, 20, 1) clamps to the zero page count first.
		if got != owner || incoming || q.Total != 0 || q.Size != 20 || q.Page != 0 {
			t.Fatal("wrong list query", q)
		}
		return nil, nil
	}
	return p
}

func friendAddTestFrame(s *auth.WAPReferenceFriendListState) *wapReferenceUserInfoFrame {
	return &wapReferenceUserInfoFrame{page: &auth.WAPReferenceUserInfoState{WAPLoadBodyState: s.WAPLoadBodyState}}
}

func TestWAPReferenceFriendAddBinderDefersConnectionAndValidation(t *testing.T) {
	resolves := 0
	sentinel := errors.New("deferred resolver")
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, sentinel
	}}}
	s := friendAddTestState()
	h, _ := friendWriteTestHTTP("GET", "/bbs/FriendList.aspx", "", "")
	p := f.bindReferenceFriendAddPage(context.Background(), s, h, auth.WAPHomepageSteps{}, nil, friendAddTestFrame(s), auth.WAPReferenceFriendListPageSteps{})
	if resolves != 0 || p.NewUser == nil || p.GetUser == nil || p.TodayCount == nil || p.IsLockUser == nil || p.InsertFriend == nil || p.InsertMessage == nil || p.ActionUserDo == nil || p.Now == nil || p.DateTimeText == nil || p.GetLang == nil {
		t.Fatal("eager or incomplete add binder", resolves)
	}
	if _, err := p.GetUser(nil, legacy.TextFromString("11"), s.SiteID); !errors.Is(err, auth.ErrWAPReferenceFriendListPending) || resolves != 0 {
		t.Fatal("invalid BLL owner", err, resolves)
	}
	s.SiteID = legacy.TextFromString("invalid-site")
	if _, err := p.TodayCount(); err == nil || resolves != 0 {
		t.Fatal("IDs not checked before connection", err, resolves)
	}
	s.SiteID = legacy.TextFromString("1000")
	if _, err := p.NewUser(s.InstanceName); err != sentinel || resolves != 1 {
		t.Fatal("connection was not deferred to execution", err, resolves)
	}
}

func TestWAPReferenceFriendAddActualRequestEarlyBranchesOnlyReadList(t *testing.T) {
	for _, tc := range []struct{ name, method, query, form, info, failure, target, kind string }{
		{"GET confirmation", "GET", "touserid=0011&friendtype=0", "", "CONFIRM", "", "11", "0"},
		{"form target and type", "POST", "touserid=12&friendtype=0", "touserid=0011&friendtype=2", "", "Invalid action request.", "11", "2"},
		{"empty form fallback", "POST", "touserid=11&friendtype=1", "touserid=&friendtype=", "", "Invalid action request.", "11", "1"},
		{"invalid target", "POST", "touserid=11&friendtype=0", "touserid=+", "NOTUSER", "", "", "0"},
		{"invalid type", "POST", "touserid=11&friendtype=0", "friendtype=bad", "INVALID", "", "11", "0"},
		{"deleted type", "POST", "touserid=11&friendtype=5", "", "INVALID", "", "11", "0"},
		{"wrong token", "POST", "touserid=11&friendtype=0&actiontoken=wrong", "", "", "Invalid action request.", "11", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resolves := 0
			f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("unexpected write connection")
			}}}
			store := bookListLifecycleSession(t, nil)
			session, _, err := store.Open(nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.LockRequest()()
			s := friendAddTestState()
			h, _ := friendWriteTestHTTP(tc.method, "/bbs/FriendList.aspx", tc.query, tc.form)
			var calls []string
			request := friendAddTestList(t, f, s, h, &calls)
			p := f.bindReferenceFriendAddPage(context.Background(), s, h, auth.WAPHomepageSteps{}, session, friendAddTestFrame(s), request)
			if err := auth.AddWAPReferenceFriend(s, p); err != nil {
				t.Fatal(err)
			}
			if resolves != 0 || !slices.Equal(calls, []string{"friends", "count", "list"}) || s.INFO.String() != tc.info || s.ERROR.String() != tc.failure || s.ToUserID.String() != tc.target || s.FriendType.String() != tc.kind {
				t.Fatal(resolves, calls, s.INFO, s.ERROR, s.ToUserID, s.FriendType)
			}
		})
	}
}

func TestWAPReferenceFriendAddRendererTokenSessionScopeAndRotation(t *testing.T) {
	x := legacy.TextFromString
	store := bookListLifecycleSession(t, nil)
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	f, s := LegacyFlow{Sessions: store}, friendAddTestState()
	h, _ := friendWriteTestHTTP("GET", "/bbs/FriendList.aspx", "", "")
	getter := f.bindReferenceFriendListRender(context.Background(), s, h, auth.WAPHomepageSteps{}, session).GetAddFriendActionToken
	token, err := getter()
	if err != nil || len(token) != 32 {
		t.Fatal(token, err)
	}
	namespace, object := x("bbs_friend_add"), auth.WAPReferenceFriendAddObject(s)
	id := session.ID()
	reopened, emit, err := store.Open(&id)
	if err != nil || emit {
		t.Fatal("same session not reused", err, emit)
	}
	stored, found := reopened.GetText(auth.WAPReferenceActionTokenKey(namespace, object).String())
	if !found || !slices.Equal(token, stored) {
		t.Fatal("renderer token was not saved")
	}
	methods := bindReferenceFriendWriteMethods(friendWriteTestTokenRequest(token.String(), "wrong-query"), reopened, auth.WAPReferenceFriendListPageSteps{})
	if valid, err := methods.ValidToken(namespace, object); err != nil || !valid {
		t.Fatal(valid, err)
	}
	for _, wrong := range []string{"12:0:1000:9", "11:1:1000:9", "11:0:1001:9", "11:0:1000:8"} {
		if valid, err := methods.ValidToken(namespace, x(wrong)); err != nil || valid {
			t.Fatal("wrong add object admitted", wrong, valid, err)
		}
	}
	for _, wrong := range []string{"bbs_friend_delete", "bbs_friend_modify"} {
		if valid, err := methods.ValidToken(x(wrong), object); err != nil || valid {
			t.Fatal("wrong namespace admitted", wrong, valid, err)
		}
	}
	// UserID/page/backurl are deliberately absent from the original add object.
	s.UserID, s.CurrentPage, s.BackURL = x("43"), 2, x("different.aspx")
	if !slices.Equal(auth.WAPReferenceFriendAddObject(s), object) {
		t.Fatal("add object broadened beyond source")
	}
	otherID := "bbbbbbbbbbbbbbbbbbbbbbbb"
	other, _, err := store.Open(&otherID)
	if err != nil {
		t.Fatal(err)
	}
	otherMethods := bindReferenceFriendWriteMethods(friendWriteTestTokenRequest(token.String(), ""), other, auth.WAPReferenceFriendListPageSteps{})
	if valid, err := otherMethods.ValidToken(namespace, object); err != nil || valid {
		t.Fatal("another session admitted token", valid, err)
	}
	if err := methods.ResetToken(namespace, object); err != nil {
		t.Fatal(err)
	}
	if valid, err := methods.ValidToken(namespace, object); err != nil || valid {
		t.Fatal("replayed add token admitted", valid, err)
	}
	fresh, err := getter()
	if err != nil || len(fresh) != 32 || slices.Equal(token, fresh) {
		t.Fatal("add token not rotated", fresh, err)
	}
	freshMethods := bindReferenceFriendWriteMethods(friendWriteTestTokenRequest(fresh.String(), ""), reopened, auth.WAPReferenceFriendListPageSteps{})
	if valid, err := freshMethods.ValidToken(namespace, object); err != nil || !valid {
		t.Fatal("fresh add token rejected", valid, err)
	}
}

func TestWAPReferenceFriendAddControlledSuccessResetsBeforeActionAndRejectsReplay(t *testing.T) {
	x := legacy.TextFromString
	store := bookListLifecycleSession(t, nil)
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	f, s := LegacyFlow{Sessions: store}, friendAddTestState()
	s.FriendType = x("1")
	getHTTP, _ := friendWriteTestHTTP("GET", "/bbs/FriendList.aspx", "", "")
	getter := f.bindReferenceFriendListRender(context.Background(), s, getHTTP, auth.WAPHomepageSteps{}, session).GetAddFriendActionToken
	token, err := getter()
	if err != nil {
		t.Fatal(err)
	}
	h, _ := friendWriteTestHTTP("POST", "/bbs/FriendList.aspx", "touserid=11&friendtype=1", url.Values{"actiontoken": {token.String()}}.Encode())
	var calls []string
	request := friendAddTestList(t, f, s, h, &calls)
	p := f.bindReferenceFriendAddPage(context.Background(), s, h, auth.WAPHomepageSteps{}, session, friendAddTestFrame(s), request)
	owner, user := &struct{ name string }{"user-bll"}, &struct{ name string }{"target"}
	// Database writes/reward are callbacks, not native database HTTP acceptance.
	p.NewUser = func(instance legacy.Text) (any, error) {
		calls = append(calls, "new-user")
		if instance.String() != "saved" {
			t.Fatal(instance)
		}
		return owner, nil
	}
	p.GetUser = func(got any, target, site legacy.Text) (any, error) {
		calls = append(calls, "get-user")
		if got != owner || target.String() != "11" || site.String() != "1000" {
			t.Fatal(got, target, site)
		}
		return user, nil
	}
	p.TodayCount = func() (int64, error) { calls = append(calls, "today"); return 0, nil }
	p.IsLockUser = func(site, viewer, class legacy.Text) (int64, error) {
		calls = append(calls, "lock")
		if site.String() != "1000" || viewer.String() != "42" || class.String() != "0" {
			t.Fatal(site, viewer, class)
		}
		return -1, nil
	}
	p.UserText = func(got any, field string) (legacy.Text, error) {
		calls = append(calls, "nickname")
		if got != user || field != "nickname" {
			t.Fatal(got, field)
		}
		return x("target nickname"), nil
	}
	p.InsertFriend = func(target int64, nickname legacy.Text) (bool, error) {
		calls = append(calls, "insert")
		if target != 11 || nickname.String() != "target nickname" {
			t.Fatal(target, nickname)
		}
		return true, nil
	}
	p.InsertMessage = func(int64, legacy.Text, legacy.Text) error { t.Fatal("blacklist must not notify"); return nil }
	reset := p.ResetToken
	p.ResetToken = func(action, object legacy.Text) error { calls = append(calls, "reset"); return reset(action, object) }
	p.ActionUserDo = func(action int32) error {
		calls = append(calls, "action")
		if action != 6 || s.INFO.String() != "OK" {
			t.Fatal(action, s.INFO)
		}
		if valid, err := p.ValidToken(x("bbs_friend_add"), auth.WAPReferenceFriendAddObject(s)); err != nil || valid {
			t.Fatal("action ran before token reset", valid, err)
		}
		return nil
	}
	if err := auth.AddWAPReferenceFriend(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"new-user", "get-user", "friends", "today", "lock", "nickname", "insert", "reset", "action", "friends", "count", "list"}
	if !slices.Equal(calls, want) || s.INFO.String() != "OK" || len(s.ERROR) != 0 {
		t.Fatal(calls, s.INFO, s.ERROR)
	}
	calls = nil
	s.INFO, s.ERROR = x(""), x("")
	if err := auth.AddWAPReferenceFriend(s, p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"friends", "count", "list"}) || s.ERROR.String() != "Invalid action request." {
		t.Fatal("replay reached write/reward", calls, s.ERROR)
	}
}

func TestWAPReferenceFriendAddIsWiredIntoListLoaderWithoutEagerDB(t *testing.T) {
	resolves, loads := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager add/list DB")
	}}}
	h, _ := friendWriteTestHTTP("GET", "/bbs/FriendList.aspx", "action=addfriend&touserid=11&friendtype=0", "")
	err := f.loadReferenceFriendListHTTP(h, friendAddTestState(), &wapReferenceFriendListHTTPHooks{
		Load: func(_ *auth.WAPReferenceFriendListState, _ auth.WAPHomepageSteps, p auth.WAPReferenceFriendListPageSteps) error {
			loads++
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.Add == nil || resolves != 0 {
				t.Fatal("add closure absent/eager", resolves)
			}
			return h.End()
		},
		Render: func(*auth.WAPReferenceFriendListState, render.WAPReferenceFriendListRenderSteps) (bool, error) {
			t.Fatal("End reached renderer")
			return false, nil
		},
	})
	if err != nil || loads != 1 || resolves != 0 || !h.ended {
		t.Fatal(err, loads, resolves, h.ended)
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}
