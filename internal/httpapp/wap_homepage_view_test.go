package httpapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapRolePassTestConnection struct {
	query func(context.Context, int32, legacy.Text) (*auth.WAPCountDataset, error)
	card  func(context.Context, int32, legacy.Text) (*auth.WAPCardIDDataset, error)
}

func (c *wapRolePassTestConnection) QueryCardIDNames(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCardIDDataset, error) {
	return c.card(ctx, command, source)
}

func (c *wapRolePassTestConnection) QueryRolePass(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
	return c.query(ctx, command, source)
}
func (*wapRolePassTestConnection) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	return nil, errors.New("RolePass must not query CodeWEB")
}

func TestWAPHomepageViewUsesLiveStateAndSavedConnection(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	s.Site, s.User = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	s.Site.(*auth.WAPUserModel).SiteRight = 1
	s.User.(*auth.WAPUserModel).ManagerLevel = text("02")
	s.Class = &auth.WAPClassModel{AllowUser: text(""), NeedMoney: text(""), Password: text("")}
	s.UserID, s.ClassID, s.SiteID, s.Lang = text("7"), text("99"), text("1000"), text("2")
	calls := 0
	owner := &wapRolePassTestConnection{query: func(_ context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
		calls++
		want := "SELECT top 1 a.* FROM sys_role_class a WHERE a.role_id IN  (SELECT b.role_id from sys_user_role b WHERE b.user_id = 8) and a.classid=100"
		if command != 1 || source.String() != want {
			t.Fatal("stale IDs/new site filter in original query", source.String())
		}
		return auth.NewWAPCountDataset([]*auth.WAPCountRow{{Cells: map[string]any{"unobserved": make(chan int)}}}), nil
	}}
	if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
		t.Fatal(err)
	}
	if err := f.WAPCache.SetInstanceName(text("later-owner-must-not-resolve")); err != nil {
		t.Fatal(err)
	}
	f.WAPCache.Connection = func(legacy.Text) (auth.WAPToolConnection, error) {
		t.Fatal("re-resolved mutable owner")
		return nil, nil
	}
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	p = f.bindHomepageMembership(p, s)
	p = f.bindHomepageView(context.Background(), p, s)
	s.UserID, s.ClassID = text("8"), text("100")
	if err := p.Completion.Tail.CheckView(); err != nil || calls != 1 {
		t.Fatal("real role leaf did not reach original all-empty early return", err, calls)
	}
	s.User.(*auth.WAPUserModel).ManagerLevel = text("00")
	if err := p.Completion.Tail.CheckView(); err != nil || calls != 1 {
		t.Fatal("non-02 role gate queried", err, calls)
	}
	s.User.(*auth.WAPUserModel).ManagerLevel = text("02")
	s.ClassID = text("0")
	f.WAPCache = nil
	if err := p.Completion.Tail.CheckView(); err != nil || calls != 1 {
		t.Fatal("root shortcut opened connection", err, calls)
	}
}

func TestWAPHomepageViewRoleDenialTerminationAndPending(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	s.Site, s.User = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	s.Site.(*auth.WAPUserModel).SiteRight = 1
	s.User.(*auth.WAPUserModel).ManagerLevel = text("02")
	s.Class = &auth.WAPClassModel{AllowUser: text(""), NeedMoney: text(""), Password: text("")}
	s.UserID, s.ClassID, s.SiteID, s.Lang = text("7"), text("99"), text("1000"), text("2")
	if err := f.WAPCache.SetConnectionHandle(&wapRolePassTestConnection{query: func(context.Context, int32, legacy.Text) (*auth.WAPCountDataset, error) {
		return auth.NewWAPCountDataset(nil), nil
	}}); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("original ShowTip Response.End")
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	tips := 0
	p.Body.ShowTip = func(message, back legacy.Text) error {
		tips++
		if message.String() != "Sorry, you do not have permission to view!" || back.String() != "wapindex.aspx?siteid=1000&amp;classid=0" {
			t.Fatal("role denial output changed", message, back)
		}
		return stop
	}
	p = f.bindHomepageMembership(p, s)
	p = f.bindHomepageView(context.Background(), p, s)
	if err := p.Completion.Tail.CheckView(); !errors.Is(err, stop) || tips != 1 {
		t.Fatal("returning/terminating tip conflated", err, tips)
	}
	s.Site.(*auth.WAPUserModel).SiteRight = 0
	s.Class.AllowUser, s.Class.Admin = text("7"), text("")
	s.Class.Password = text("x")
	if err := p.Completion.Tail.CheckView(); !errors.Is(err, auth.ErrWAPCheckUserViewPending) || !strings.Contains(err.Error(), "VisiteCount") {
		t.Fatal("unlimited membership must still reach unimplemented password flow", err)
	}
	caller := errors.New("caller CheckView")
	p.Completion.Tail.CheckView = func() error { return caller }
	p = f.bindHomepageView(context.Background(), p, s)
	if err := p.Completion.Tail.CheckView(); !errors.Is(err, caller) {
		t.Fatal("existing callback replaced", err)
	}
}

func TestWAPHomepageExpiryUsesIndependentLiveClockReads(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	s.Site, s.User = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	s.UserID, s.SiteID, s.Lang = text("7"), text("1000"), text("2")
	s.SID, s.HTTPStart = text("sid-live"), text("/")
	user := s.User.(*auth.WAPUserModel)
	user.UserID, user.SiteID, user.ManagerLevel = 7, 1000, text("02")
	user.EndTime = time.Date(2026, 1, 2, 0, 0, 0, 0, legacy.Shanghai())
	s.Class = &auth.WAPClassModel{AllowUser: text("7"), NeedMoney: text(""), Password: text(""), Admin: text("")}
	stop := errors.New("expiry Response.End")
	reads, tips := 0, 0
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	p.Body.Clock = func() (time.Time, error) {
		reads++
		if reads == 1 {
			return user.EndTime, nil
		}
		return user.EndTime.AddDate(0, 0, reads), nil
	}
	f.Now = func() time.Time { t.Fatal("request clock replaced with flow clock"); return time.Time{} }
	p.Body.ShowTip = func(message, back legacy.Text) error {
		tips++
		want := "Sorry, \u4f60\u8eab\u4efd\u5df2\u8fc7\u671f\uff1a-4\u5929\uff0c\u8bf7<a href=\"/bbs/toGroupInfo.aspx?siteid=1000&amp;sid=sid-live\">\u70b9\u51fb\u6b64\u5145\u503c</a>!"
		if message.String() != want || back.String() != "wapindex.aspx?siteid=1000&amp;classid=0" {
			t.Fatal("original expiry output differs", message.String(), back.String())
		}
		return stop
	}
	p = f.bindHomepageMembership(p, s)
	p = f.bindHomepageView(context.Background(), p, s)
	if err := p.Completion.Tail.CheckView(); !errors.Is(err, stop) || reads != 4 || tips != 1 {
		t.Fatal("expiry reads were cached or termination lost", err, reads, tips)
	}
}

func TestWAPHomepageMembershipFormattingAndMyID(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	end, err := legacy.CLRBusinessDateTime(time.Date(2026, 1, 2, 0, 0, 0, 0, legacy.Shanghai()), 0)
	if err != nil {
		t.Fatal(err)
	}
	clock := func() (time.Time, error) { return time.Date(2026, 1, 3, 12, 0, 0, 0, legacy.Shanghai()), nil }
	p := f.wapMembershipSteps(clock)
	got, err := auth.ShowWAPIDEndTimeText(1000, 7, end, text("2"), p)
	if err != nil || got.String() != "\u6709\u6548\u671f\u81f3:2026-01-02 \u5df2\u8fc7:-2\u5929" {
		t.Fatal("negative half-day/unused lang differs", got.String(), err)
	}
	p.Now = func() (legacy.CLRDateTimeValue, error) {
		t.Fatal("unlimited text sampled Now")
		return legacy.CLRDateTimeValue{}, nil
	}
	got, err = auth.ShowWAPIDEndTimeText(1000, 1000, end, nil, p)
	if err != nil || got.String() != "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650" {
		t.Fatal("unlimited shortcut differs", got.String(), err)
	}
	f.WAPMembershipFormat.FixedText = func(float64, legacy.Text) (legacy.Text, error) { return text("+9"), nil }
	days, err := auth.ShowWAPIDEndTime(1000, 7, end, f.wapMembershipSteps(clock))
	if err != nil || days != 9 {
		t.Fatal("explicit formatting callback replaced", days, err)
	}
	id, err := auth.GetWAPMyID(text("/NetImages/vip.gif"), text("2"), auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf})
	if err != nil || id.String() != "<img src=\"/NetImages/vip.gif\" alt=\"PIC\"/>" {
		t.Fatal("identity image differs", id.String(), err)
	}
}

func TestWAPHomepageIdentityDenialUsesRealLeavesAndLiveLanguage(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	s.Site, s.User = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	s.SiteID, s.UserID, s.Lang, s.HTTPStart, s.SID = text("1000"), text("7"), text("2"), text("/"), text("live-sid")
	u := s.User.(*auth.WAPUserModel)
	u.UserID, u.SiteID, u.ManagerLevel, u.IDName = 7, 1000, text("02"), text("")
	u.EndTime = time.Date(2026, 1, 2, 0, 0, 0, 0, legacy.Shanghai())
	s.Class = &auth.WAPClassModel{AllowUser: text("100|101"), NeedMoney: text(""), Password: text(""), Admin: text("")}
	reads := 0
	owner := &wapRolePassTestConnection{card: func(_ context.Context, command int32, source legacy.Text) (*auth.WAPCardIDDataset, error) {
		reads++
		if command != 1 || source.String() != "select * from [wap2_smallType] where siteid = 1000 and systype='card' and id in (100,101,0)" {
			t.Fatal("original Card query changed", source.String())
		}
		return auth.NewWAPCardIDDataset([]*auth.WAPCardIDRow{{Cells: map[string]any{"subclassName": &auth.WAPCountString{Value: text("\u94f6\u5361\u4f1a\u5458")}}}, {Cells: map[string]any{"subclassName": &auth.WAPCountString{Value: text("/NetImages/vip.gif")}}}}), nil
	}}
	if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
		t.Fatal(err)
	}
	if err := f.WAPCache.SetInstanceName(text("unresolved-later-owner")); err != nil {
		t.Fatal(err)
	}
	f.WAPCache.Connection = func(legacy.Text) (auth.WAPToolConnection, error) { t.Fatal("re-resolved saved owner"); return nil, nil }
	stop := errors.New("identity denial Response.End")
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	p.Body.Clock = func() (time.Time, error) { return u.EndTime.AddDate(0, 0, 2), nil }
	p.Body.ShowTip = func(message, back legacy.Text) error {
		want := "\u62b1\u6b49\uff0c\u4f60\u6c92\u6709\u6b0a\u9650\u6d4f\u89bd\uff01<br/>\u5141\u8bb8\u8eab\u4efd\u4e3a\uff1a\u94f6\u5361\u4f1a\u5458 ; <img src=\"/NetImages/vip.gif\" alt=\"\u5716\"/> ; <br/>\u6211\u5f53\u524d\u8eab\u4efd\u4e3a\uff1a\u666e\u901a\u6703\u54e1<br/><a href=\"/bbs/toGroupInfo.aspx?siteid=1000&amp;sid=live-sid\">\u6709\u6548\u671f\u81f3:2026-01-02 \u5df2\u8fc7:-2\u5929</a>\u3002"
		if message.String() != want || back.String() != "wapindex.aspx?siteid=1000&amp;classid=0" {
			t.Fatal("original denial composition differs", message.String(), back.String())
		}
		return stop
	}
	p = f.bindHomepageMembership(p, s)
	p = f.bindHomepageView(context.Background(), p, s)
	s.Lang = text("1")
	if err := p.Completion.Tail.CheckView(); !errors.Is(err, stop) || reads != 1 {
		t.Fatal("real identity denial chain not reached", err, reads)
	}
}

func TestWAPRolePassRuntimeShortcutsDoNotInitialize(t *testing.T) {
	text := legacy.TextFromString
	for _, runtime := range []*auth.WAPCacheRuntime{nil, {Config: func(legacy.Text) (legacy.Text, error) { t.Fatal("shortcut initialized static cache"); return nil, nil }}} {
		for _, tc := range []struct {
			user, class legacy.Text
			want        bool
		}{{nil, text(""), true}, {nil, text("0"), true}, {text(""), nil, false}, {text("0"), nil, false}} {
			got, err := runtime.IsUserRightPASS(context.Background(), tc.user, tc.class)
			if err != nil || got != tc.want {
				t.Fatal("original short circuit changed", got, err)
			}
		}
	}
}

func TestWAPRolePassRuntimeDatasetBoundaries(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	stop := errors.New("original query failure")
	for _, tc := range []struct {
		data        *auth.WAPCountDataset
		queryErr    error
		want        bool
		null, index bool
	}{
		{data: nil},
		{data: auth.NewWAPCountDataset(nil)},
		{data: auth.NewWAPCountDataset([]*auth.WAPCountRow{{Cells: map[string]any{"cannotFormat": make(chan int)}}}), want: true},
		{data: &auth.WAPCountDataset{Tables: &auth.WAPCountTables{}}, index: true},
		{data: &auth.WAPCountDataset{}, null: true},
		{queryErr: stop},
	} {
		owner := &wapRolePassTestConnection{query: func(context.Context, int32, legacy.Text) (*auth.WAPCountDataset, error) { return tc.data, tc.queryErr }}
		if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
			t.Fatal(err)
		}
		got, err := f.WAPCache.IsUserRightPASS(context.Background(), text("7"), text("99"))
		if tc.index {
			var e *auth.WAPCountDataIndexError
			if !errors.As(err, &e) || e.CLRType() != "System.IndexOutOfRangeException" {
				t.Fatal("missing table became false", err)
			}
		} else if tc.null {
			if !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal("null collection replaced", err)
			}
		} else if !errors.Is(err, tc.queryErr) || got != tc.want {
			t.Fatal("dataset/query boundary changed", got, err)
		}
	}
}
