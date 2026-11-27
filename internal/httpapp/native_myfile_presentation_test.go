package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativePresentationIdentityStore struct {
	record auth.NativeMemberIdentityRecord
}

func (s nativePresentationIdentityStore) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*auth.NativeMemberIdentityRecord, error) {
	if site != s.record.SiteID || user != s.record.UserID {
		return nil, nil
	}
	r := s.record
	return &r, nil
}

type nativePresentationClassSource struct {
	value      bool
	err        error
	calls      int
	site, user int64
}

func (s *nativePresentationClassSource) IsNativeMyFileClassAdmin(_ context.Context, site, user int64) (bool, error) {
	s.calls++
	s.site, s.user = site, user
	return s.value, s.err
}

type nativePresentationTargetSource struct {
	requests []NativeMyFileTargetRequest
	active   map[string]string
	err      error
	invalid  bool
}

func (s *nativePresentationTargetSource) ResolveNativeMyFileTarget(_ context.Context, request NativeMyFileTargetRequest) (NativeMyFileResolvedTarget, error) {
	s.requests = append(s.requests, request)
	if s.err != nil {
		return NativeMyFileResolvedTarget{}, s.err
	}
	if s.invalid {
		return NativeMyFileResolvedTarget{URL: "/bbs/example.aspx?siteid=1000"}, nil
	}
	if path := s.active[request.Key]; path != "" {
		return NativeMyFileResolvedTarget{URL: path + "?" + request.Parameters.Encode()}, nil
	}
	return NativeMyFileResolvedTarget{PendingReason: "test-only route is not registered"}, nil
}

func nativePresentationFixture(t *testing.T, level string) (NativeMyFilePresentation, NativeMyFilePage, repository.NativeMyFileCounts, *nativePresentationClassSource) {
	t.Helper()
	password := "0000000000000000"
	digest := "ABCD1234EFGH5678"
	token, err := legacy.EncodeSIDPayload("1000_8_1001_unused_" + digest)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: nativePresentationIdentityStore{auth.NativeMemberIdentityRecord{
		SiteID: 1000, UserID: 1001, Password: legacy.TextFromString(password), ManagerLevel: legacy.TextFromString(level), SIDTimeOut: legacy.TextFromString(digest),
	}}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || identity.Member == nil {
		t.Fatalf("verified fixture identity: %v", err)
	}
	rmb, err := legacy.ParseDecimal("123.456")
	if err != nil {
		t.Fatal(err)
	}
	version := make([]string, 68)
	version[0], version[1], version[2] = "2", "0", "320"
	page := NativeMyFilePage{Context: frontend.PageContext{SiteID: "1000", ClassID: "7", SID: token + "-2-0-0-0-320", SiteName: "Real fixture", Lang: "0"},
		Site: &auth.SiteInfo{SiteID: 1000, UserID: 1000, Version: strings.Join(version, "|"), LvlNumer: "-1|100_starter|expert_1|2", SiteMoneyName: "coins"},
		User: &auth.UserInfo{SiteID: 1000, UserID: 1001, Username: "alice", Nickname: "Alice", Password: password, ManagerLevel: level,
			SIDTimeOut: digest, IDName: "VIP#red_option", SessionTimeout: 9, Money: 18, Expr: 50, RMB: rmb, Sex: 1, Remark: "real profile"},
		Identity: identity.Member, Access: NativeMemberLoginAllowed}
	counts := repository.NativeMyFileCounts{SiteID: 1000, UserID: 1001, UnreadMessages: 2, TotalMessages: 8, Friends: 3,
		PostCount: sql.NullInt64{Int64: 11, Valid: true}, ReplyCount: sql.NullInt64{Int64: 13, Valid: true}}
	classes := &nativePresentationClassSource{}
	producer := NativeMyFilePresentation{ClassAdmins: classes, HTTPStart: "/", Now: func() time.Time {
		return time.Date(2026, 11, 15, 12, 0, 0, 0, legacy.Shanghai())
	}}
	return producer, page, counts, classes
}

func TestNativeMyFilePresentationActualFieldsAndCompleteNavigation(t *testing.T) {
	producer, page, counts, classes := nativePresentationFixture(t, "02")
	before := cloneNativeMyFilePage(page)
	view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts)
	if err != nil {
		t.Fatal(err)
	}
	m := view.Member
	if m.UserID != "1001" || m.Username != "alice" || m.Nickname != "Alice" || m.Remark != "real profile" ||
		m.Money != "18" || m.RMB != "123.46" || m.Experience != "50" || m.Level != "1" || m.Title != "starter" ||
		m.MessageCount != "2" || m.PostCount != "11" || m.ReplyCount != "13" || m.MoneyName != "coins" || m.Identity != "VIP" ||
		m.AvatarURL != "/bbs/head/64.gif" || m.Permission != "\u666e\u901a" {
		t.Fatalf("actual profile mismatch: %#v", m)
	}
	if classes.calls != 1 || classes.site != 1000 || classes.user != 1001 || !reflect.DeepEqual(page, before) {
		t.Fatalf("source scope/immutability mismatch: %#v", classes)
	}
	groups := [][]frontend.MyFileLink{view.QuickLinks, view.MoneyLinks, view.RMBLinks, view.ActivityLinks, view.OtherLinks,
		{view.IdentityLink, view.MedalManageLink, view.LogoutLink}}
	var total int
	for _, group := range groups {
		for _, link := range group {
			total++
			if link.Key != "logout" && (link.URL != "" || link.PendingReason == "" || strings.Contains(link.Label, ".aspx")) {
				t.Fatalf("unregistered route not explicit pending: %#v", link)
			}
		}
	}
	if total != 31 || view.LogoutLink.URL != "/waplogout.html?siteid=1000" || view.OtherLinks[5].Label != "coins\u83b7\u53d6\u6d88\u8d39" {
		t.Fatalf("navigation count/logout/money label: %d %#v", total, view.LogoutLink)
	}
	if err := frontend.ValidateMyFileView(view); err != nil {
		t.Fatalf("typed frontend preflight: %v", err)
	}
}

func TestNativeMyFilePresentationRegisteredTargetsUseRealScope(t *testing.T) {
	producer, page, counts, _ := nativePresentationFixture(t, "02")
	targets := &nativePresentationTargetSource{active: map[string]string{"mail": "/bbs/messagelist.html", "posts": "/bbs/book_list.html"}}
	producer.Targets = targets
	view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts)
	if err != nil {
		t.Fatal(err)
	}
	if view.QuickLinks[0].URL == "" || view.QuickLinks[0].PendingReason != "" || view.ActivityLinks[0].URL == "" {
		t.Fatalf("registered routes not active: %#v %#v", view.QuickLinks, view.ActivityLinks)
	}
	for _, request := range targets.requests {
		if request.SiteID != 1000 || request.UserID != 1001 || request.ClassID != "7" || request.ManagerLevel != "02" || request.Parameters.Get("siteid") != "1000" {
			t.Fatalf("target identity scope lost: %#v", request)
		}
		switch request.Key {
		case "posts":
			if request.Parameters.Get("key") != "1001" || request.Parameters.Get("type") != "pub" || request.Parameters.Get("classid") != "0" {
				t.Fatalf("post query changed: %#v", request)
			}
		case "friends-feed":
			if request.Parameters.Get("myfriends") != "1" {
				t.Fatalf("latest feed query missing: %#v", request)
			}
		case "guestbook":
			if request.Parameters.Get("classid") != "7" || request.Parameters.Get("touserid") != "1001" {
				t.Fatalf("guestbook scope missing: %#v", request)
			}
		}
	}
	targets.invalid = true
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); err == nil {
		t.Fatal("ASPX target accepted")
	}
	want := errors.New("actual target provider failure")
	targets.invalid, targets.err = false, want
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); !errors.Is(err, want) {
		t.Fatalf("target failure lost: %v", err)
	}
}

func TestNativeMyFilePresentationClassPermissionsAndMenus(t *testing.T) {
	for _, tc := range []struct {
		level string
		class bool
		keys  []string
	}{
		{"00", false, []string{"admin-site", "admin-super", "admin-help"}},
		{"01", false, []string{"admin-site", "admin-help"}},
		{"03", false, []string{"admin-editor", "admin-help"}},
		{"04", false, nil}, {"02", false, nil},
		{"02", true, []string{"admin-class", "admin-help"}},
		{"03", true, []string{"admin-editor", "admin-class", "admin-help"}},
	} {
		producer, page, counts, classes := nativePresentationFixture(t, tc.level)
		classes.value = tc.class
		view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts)
		if err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, link := range view.AdminLinks {
			keys = append(keys, link.Key)
			if link.URL != "" || link.PendingReason == "" {
				t.Fatalf("unregistered admin path activated: %#v", link)
			}
		}
		if !reflect.DeepEqual(keys, tc.keys) {
			t.Fatalf("level=%s class=%v keys=%v want=%v", tc.level, tc.class, keys, tc.keys)
		}
		if tc.level == "02" && tc.class && view.Member.Permission != "\u680f\u76ee\u7ba1\u7406\u5458(\u7248\u4e3b)" {
			t.Fatalf("class-admin permission=%q", view.Member.Permission)
		}
	}
}

func TestNativeMyFilePresentationExpiryPlanNeverWrites(t *testing.T) {
	producer, page, counts, classes := nativePresentationFixture(t, "02")
	page.User.EndTime = producer.Now().Add(-48 * time.Hour)
	before := *page.User
	_, err := producer.PrepareNativeMyFileView(context.Background(), page, counts)
	var pending *NativeMyFilePresentationPendingError
	if !errors.As(err, &pending) || !errors.Is(err, ErrNativeMyFilePresentationPending) || pending.RequiredExpiryEffect == nil {
		t.Fatalf("expiry typed plan missing: %v", err)
	}
	effect := pending.RequiredExpiryEffect
	if effect.SiteID != 1000 || effect.UserID != 1001 || effect.ExpectedSessionTimeout != 9 || effect.ExpectedEndTime != before.EndTime ||
		effect.SessionTimeout != 0 || !effect.ClearEndTime || *page.User != before || classes.calls != 1 {
		t.Fatalf("expiry scope/order/immutability wrong: %#v", effect)
	}
	plan, err := producer.PrepareNativeMyFilePlan(context.Background(), page, counts)
	if err != nil || plan.IdentityExpiry == nil || !reflect.DeepEqual(plan.IdentityExpiry, effect) ||
		plan.View.Member.Identity != "" || plan.View.Member.IdentityImage == nil ||
		plan.View.Member.IdentityImage.URL != "/NetImages/vipx.gif" || plan.View.Member.IdentityImage.Alt != "\u5df2\u8fc7\u671f-2\u5929" ||
		!strings.Contains(plan.View.Member.IdentityExpiry, "\u5df2\u8fc7:-2\u5929") {
		t.Fatalf("ready expiry plan missing actual image/text: %#v %v", plan, err)
	}
	if err := frontend.ValidateMyFileView(plan.View); err != nil {
		t.Fatalf("expiry preflight: %v", err)
	}
	page.User.EndTime = producer.Now().Add(48 * time.Hour)
	view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts)
	if err != nil || !strings.Contains(view.Member.IdentityExpiry, "2026-11-17") || !strings.Contains(view.Member.IdentityExpiry, "2") {
		t.Fatalf("future real expiry=%q err=%v", view.Member.IdentityExpiry, err)
	}
	page.User.EndTime = time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	producer.Now = nil
	if view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); err != nil || !strings.Contains(view.Member.IdentityExpiry, "\u65e0\u671f\u9650") {
		t.Fatalf("MinValue should not read clock: %#v %v", view, err)
	}
}

func TestNativeMyFilePresentationTypedImageAndMissingRankBoundaries(t *testing.T) {
	producer, page, counts, _ := nativePresentationFixture(t, "02")
	page.User.IDName = "/NetImages/vip.gif#blue"
	if view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); err != nil || view.Member.Identity != "" ||
		view.Member.IdentityImage == nil || view.Member.IdentityImage.URL != "/NetImages/vip.gif" || view.Member.IdentityImage.Alt != "\u56fe" {
		t.Fatalf("image identity did not reach original slot: %#v %v", view, err)
	}
	page.User.IDName = "VIP"
	page.Site.LvlNumer = "-1_[img]/rank.png[/img]_1"
	if view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); err != nil || view.Member.Title != "" ||
		view.Member.TitleImage == nil || view.Member.TitleImage.URL != "/rank.png" || view.Member.TitleImage.Alt != "." {
		t.Fatalf("image rank did not reach original slot: %#v %v", view, err)
	}
	page.Site.LvlNumer = ""
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); !errors.Is(err, ErrNativeMyFilePresentationPending) {
		t.Fatalf("missing rank must not fabricate 0/title: %v", err)
	}
	page.Site.LvlNumer = "-1|100_starter|expert_1|2"
	page.User.Expr = 100
	view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts)
	if err != nil || view.Member.Level != "1" {
		t.Fatalf("strict score > threshold changed: %#v %v", view.Member, err)
	}
	version := strings.Split(page.Site.Version, "|")
	version[27] = "1"
	page.Site.Version = strings.Join(version, "|")
	page.User.Money, page.User.Expr = 101, 0
	view, err = producer.PrepareNativeMyFileView(context.Background(), page, counts)
	if err != nil || view.Member.Level != "2" {
		t.Fatalf("money-based real level changed: %#v %v", view.Member, err)
	}
}

func TestNativeMyFilePresentationMedalsActualPathsAndLimit(t *testing.T) {
	producer := NativeMyFilePresentation{HTTPStart: "/"}
	medals, more, err := producer.medalPresentation("gold.gif||XinZhang/a.png|/assets/b.png|https://assets.test/c.png", legacy.TextFromString("5"))
	if err != nil || more || len(medals) != 4 || medals[0].ImageURL != "/bbs/medal/gold.gif" || medals[1].ImageURL != "/XinZhang/a.png" ||
		medals[2].ImageURL != "/assets/b.png" || medals[3].ImageURL != "https://assets.test/c.png" {
		t.Fatalf("actual medals=%#v err=%v", medals, err)
	}
	for _, limit := range []string{"0", "bad", "-1"} {
		if got, more, err := producer.medalPresentation("a|b|c|d|e", legacy.TextFromString(limit)); err != nil || more || len(got) != 5 {
			t.Fatalf("default limit=%s got=%#v err=%v", limit, got, err)
		}
		if got, more, err := producer.medalPresentation("a|b|c|d|e|f|g", legacy.TextFromString(limit)); err != nil || !more || len(got) != 6 {
			t.Fatalf("source limit+1 more link missing: %#v %v %v", got, more, err)
		}
	}
	if got, more, err := producer.medalPresentation("a", legacy.TextFromString("00")); err != nil || !more || len(got) != 1 {
		t.Fatalf("text 00 is not default5: %#v %v %v", got, more, err)
	}
	if got, more, err := producer.medalPresentation("", legacy.TextFromString("2147483648")); err != nil || more || len(got) != 0 {
		t.Fatalf("empty medals must not reach Int32 parse: %#v %v", got, err)
	}
}

func TestNativeMyFilePresentationRejectsScopeAndMissingSources(t *testing.T) {
	producer, page, counts, classes := nativePresentationFixture(t, "02")
	bad := counts
	bad.PostCount.Valid = false
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, bad); err == nil {
		t.Fatal("NULL post count fabricated")
	}
	bad = counts
	bad.UserID++
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, bad); err == nil {
		t.Fatal("wrong counter identity accepted")
	}
	producer.ClassAdmins = nil
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); err == nil {
		t.Fatal("missing global class-admin source became false")
	}
	producer.ClassAdmins = classes
	want := errors.New("real class lookup failed")
	classes.err = want
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); !errors.Is(err, want) {
		t.Fatalf("class source error lost: %v", err)
	}
	classes.err = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := producer.PrepareNativeMyFileView(ctx, page, counts); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled read did not stop: %v", err)
	}
	page.Identity = nil
	page.User = nil
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); err == nil {
		t.Fatal("anonymous private presentation accepted")
	}
}

func TestNativeMyFilePermissionTextPreservesOwnerComparison(t *testing.T) {
	if got := nativeMyFilePermission("1000", "1000", "01", "0", false); got != "\u7ad9\u957f" {
		t.Fatalf("owner permission=%q", got)
	}
	if got := nativeMyFilePermission("01000", "1000", "01", "0", false); got != "\u526f\u7ad9\u957f" {
		t.Fatalf("permission must compare actual text: %q", got)
	}
	if got := nativeMyFilePermission("1000", strconv.FormatInt(1001, 10), "04", "2", false); got != "Super Moderator" {
		t.Fatalf("English permission=%q", got)
	}
	u, err := url.Parse("/waplogout.html?siteid=1000")
	if err != nil || u.Query().Get("siteid") != "1000" {
		t.Fatal("logout target scope malformed")
	}
}
