package httpapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// NOTRUN; source projections and inert validators, not mounted-route evidence.
func nativeUserInfoPresentationFixture(t *testing.T) (NativeMemberUserInfoPresenter, NativeMemberUserInfoPresentationInput) {
	t.Helper()
	pages, fixture, _, _ := nativePageTestSource(t)
	fixture.profile.LatestProfileFieldsRead = true
	fixture.profile.Expr = 1
	fixture.profile.Sex = 1
	fixture.profile.IsOnline = "1"
	fixture.envelope.site.LvlNumer = "0_Title_Level"
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "-2-0-0-0-0", Lang: "0"}
	in := NativeMemberUserInfoPresentationInput{Page: page, Site: &fixture.envelope.site, Viewer: &fixture.profile, Target: &fixture.profile, ViewerText: legacy.TextFromString("01001"), TargetText: legacy.TextFromString("1001"), BackURL: "/myfile.html?siteid=1000", Now: func() time.Time { return fixture.envelope.clock }}
	return NativeMemberUserInfoPresenter{Matching: pages.Matching, Routes: map[string]bool{}}, in
}
func nativeUserInfoHasPending(slots []NativeMemberUserInfoPendingSlot, key string) bool {
	for _, slot := range slots {
		if slot.Key == key && slot.Reason != "" {
			return true
		}
	}
	return false
}

func TestNativeMemberUserInfoProducerRetainsLiteralSelfNotNumericGuess(t *testing.T) {
	presenter, in := nativeUserInfoPresentationFixture(t)
	presenter.Routes["/yuehui/book_list.html"] = true
	presenter.Routes["/bbs/book_list.html"] = true
	out, err := presenter.Produce(context.Background(), in)
	if err != nil || out.SourceSelf || out.Data.Pronoun != "\u4ed6" || out.Data.BackgroundSettings != nil || out.ViewerUserIDText != "01001" || out.TargetUserIDText != "1001" || !strings.Contains(out.Data.Icons[0].Link.URL, "key=01001") {
		t.Fatal("01001 vs1001 was canonicalized into source self/control key", err, out.SourceSelf)
	}
	data, pending, err := presenter.PresentNativeMemberUserInfo(context.Background(), in)
	if err != nil || !pending || data != nil {
		t.Fatal("v1 manufactured READY despite unsupported source witness", err)
	}
	in.TargetText = legacy.TextFromString("01001")
	out, err = presenter.Produce(context.Background(), in)
	if err != nil || !out.SourceSelf || out.Data.Pronoun != "\u6211" || out.Data.UserID != "1001" || out.TargetUserIDText != "01001" || !strings.Contains(out.Data.Stats[0].Link.URL, "key=01001") || out.Data.BackgroundSettings == nil || out.Data.BackgroundSettings.URL != "" || out.Data.BackgroundSettings.PendingReason == "" {
		t.Fatal("literal self/raw control text/background was dropped or falsely activated", err)
	}
}

func TestNativeMemberUserInfoProducerCarriesLatestRichIdentityLevelAndRank(t *testing.T) {
	presenter, in := nativeUserInfoPresentationFixture(t)
	in.Target.IDName = "/images/vip.png#red_options"
	in.Site.LvlNumer = "0_[img]/images/rank.gif[/img]_[img]/images/level.gif[/img]"
	out, err := presenter.Produce(context.Background(), in)
	if err != nil || !strings.Contains(out.IdentityContent.HTML, `src="/images/vip.png"`) || strings.Contains(out.IdentityContent.HTML, "#red") || !strings.Contains(out.LevelContent.HTML, `src="/images/level.gif"`) || !strings.Contains(out.RankContent.HTML, `src="/images/rank.gif"`) {
		t.Fatal("latest rich identity/rank was flattened or old helper used", err, out.IdentityContent, out.LevelContent, out.RankContent)
	}
	data, pending, err := presenter.PresentNativeMemberUserInfo(context.Background(), in)
	if err != nil || !pending || data != nil {
		t.Fatal("v1 rich labels were falsely admitted", err)
	}
}

func TestNativeMemberUserInfoProducerPendingPreviewsKeepSourceContentAndPosition(t *testing.T) {
	presenter, in := nativeUserInfoPresentationFixture(t)
	text := legacy.TextFromString
	in.Summary.Microblogs = []auth.WAPReferenceUserInfoItem{{ID: 11, ClassID: 3, Title: text(strings.Repeat("x", 21))}}
	in.Summary.Albums = []auth.WAPReferenceUserInfoItem{{ID: 12, ClassID: 4, Image: text("actual.jpg")}}
	out, err := presenter.Produce(context.Background(), in)
	if err != nil || len(out.Data.Microblogs) != 1 || out.Data.Microblogs[0].Label != strings.Repeat("x", 20) || out.Data.Microblogs[0].URL != "" || len(out.Data.Photos) != 1 || out.Data.Photos[0].ImageURL != "/album/actual.jpg" || out.Data.Photos[0].Link.URL != "" || out.Data.GuestbookForm != nil {
		t.Fatal("pending previews/form fabricated URL or lost real source value", err, out.Data)
	}
	if !nativeUserInfoHasPending(out.PendingSlots, "microblog-11") || !nativeUserInfoHasPending(out.PendingSlots, "photo-12") || !nativeUserInfoHasPending(out.PendingSlots, "guestbook-form") {
		t.Fatal("typed pending slots missing", out.PendingSlots)
	}
	if len(in.Summary.Microblogs[0].Title) != 21 {
		t.Fatal("projection mutated input title")
	}
}

func TestNativeMemberUserInfoProducerManagedClassesTwoPerLineAndActualClanRoute(t *testing.T) {
	presenter, in := nativeUserInfoPresentationFixture(t)
	text := legacy.TextFromString
	presenter.Routes["/wapindex.html"] = true
	presenter.Routes["/clan/my.html"] = true
	in.Summary.ManagedClasses = [][2]legacy.Text{{text("1"), text("one")}, {text("2"), text("two")}, {text("3"), text("three")}}
	in.Clan = [][2]legacy.Text{{text("9"), text("clan")}}
	out, err := presenter.Produce(context.Background(), in)
	if err != nil || out.Data.Profile.ManagedClasses == nil {
		t.Fatal("managed rows missing", err)
	}
	managed := out.Data.Profile.ManagedClasses.HTML
	if strings.Count(managed, "<br/>") != 2 || !strings.HasSuffix(managed, "<br/>") || strings.Count(managed, `href="/wapindex.html?`) != 3 || strings.Index(managed, "two</a>") > strings.Index(managed, "<br/>") {
		t.Fatal("managed class target/2-per-line order differs", managed)
	}
	if !strings.Contains(out.Data.Profile.Clan.HTML, "/clan/my.html?") || !strings.Contains(out.Data.Profile.Clan.HTML, "action=clanInfo") || !strings.Contains(out.Data.Profile.Clan.HTML, "id=9") {
		t.Fatal("clan target was guessed", out.Data.Profile.Clan)
	}
}

func TestNativeMemberUserInfoProducerPreservesNilVersusEmptyListsAndStatusElse(t *testing.T) {
	presenter, in := nativeUserInfoPresentationFixture(t)
	in.Target.IsOnline = "other"
	out, err := presenter.Produce(context.Background(), in)
	if err != nil || out.Data.Activities != nil || out.Data.Microblogs != nil || out.Data.Photos != nil || out.Data.Guestbook != nil || !out.SuppressNilGuestbookPlaceholder || out.Data.Profile.ManagedClasses != nil || out.Data.StatusImageURL != frontend.MemberUserInfoAssetPath+"miss-off.png" {
		t.Fatal("nil placeholder/source status else differs", err)
	}
	in.Summary.Logs = []auth.WAPReferenceUserInfoItem{}
	in.Summary.Microblogs = []auth.WAPReferenceUserInfoItem{}
	in.Summary.Albums = []auth.WAPReferenceUserInfoItem{}
	in.Summary.Guestbook = []auth.WAPReferenceUserInfoItem{}
	out, err = presenter.Produce(context.Background(), in)
	if err != nil || out.Data.Activities == nil || out.Data.Microblogs == nil || out.Data.Photos == nil || out.Data.Guestbook == nil || out.SuppressNilGuestbookPlaceholder {
		t.Fatal("empty lists collapsed into null source branch", err)
	}
}

type nativeUserInfoGuestbookTrap struct{ calls int }

func (f *nativeUserInfoGuestbookTrap) NativeMemberUserInfoGuestbookForm(context.Context, NativeMemberUserInfoPresentationInput) (*frontend.MemberUserInfoGuestbookForm, error) {
	f.calls++
	return nil, errors.New("unadmitted guestbook form callback")
}
func TestNativeMemberUserInfoGuestbookCallbackCannotReplaceActualRegistrar(t *testing.T) {
	presenter, in := nativeUserInfoPresentationFixture(t)
	trap := &nativeUserInfoGuestbookTrap{}
	presenter.Guestbook = trap
	out, err := presenter.Produce(context.Background(), in)
	if err != nil || trap.calls != 0 || out.Data.GuestbookForm != nil || !nativeUserInfoHasPending(out.PendingSlots, "guestbook-form") || !out.SuppressNilGuestbookPlaceholder || out.Data.Guestbook != nil {
		t.Fatal("callback fabricated guestbook capability or nil-output evidence", err, out, trap.calls)
	}
	presenter.Routes["/bbs/userguessbook.html"] = true
	_, err = presenter.Produce(context.Background(), in)
	if err == nil || trap.calls != 1 {
		t.Fatal("admitted registrar skipped actual form owner failure", err, trap.calls)
	}
}

func TestNativeMemberUserInfoRichUnboundAnchorKeepsExactContentPosition(t *testing.T) {
	presenter, in := nativeUserInfoPresentationFixture(t)
	source := `before<a href="/rizhi/book_view.aspx?siteid=1000&amp;classid=3&amp;id=4"><b>inside</b></a>after`
	content, slots, err := presenter.rich(context.Background(), in, "activity", source)
	if err != nil || content.HTML != "before<b>inside</b>after" || !nativeUserInfoHasPending(slots, "activity") {
		t.Fatal("pending rich anchor moved/lost content or became active", err, content, slots)
	}
	presenter.Routes["/rizhi/book_view.html"] = true
	content, slots, err = presenter.rich(context.Background(), in, "activity", source)
	if err != nil || len(slots) != 0 || !strings.Contains(content.HTML, "/rizhi/book_view.html?") || strings.Contains(content.HTML, "native_userinfo_rich_link") || strings.Contains(content.HTML, ".aspx") {
		t.Fatal("admitted real native rich target failed restoration", err, content, slots)
	}
}
func TestNativeMemberUserInfoGuestbookPreviewUsesBoundNativeFromUserAnchor(t *testing.T) {
	p, in := nativeUserInfoPresentationFixture(t)
	source := `<a href="/bbs/userinfo.aspx?siteid=1000&amp;touserid=01001">Nick</a> <span class="right">11-18 01:02</span><br/>hello`
	p.Routes[frontend.MemberUserInfoPath] = true
	content, slots, err := p.guestbookContent(context.Background(), in, source)
	if err != nil || len(slots) != 0 || !strings.Contains(content.HTML, "/bbs/userinfo.html?") || strings.Contains(content.HTML, ".aspx") {
		t.Fatal("actual saved guestbook header did not use its registered native destination", err, slots, content)
	}
}

func TestNativeMemberUserInfoHonourUsesCanonicalModelIDAtSourceMoreLink(t *testing.T) {
	presenter, in := nativeUserInfoPresentationFixture(t)
	in.TargetText = legacy.TextFromString("01001")
	in.Target.MoneyName = "/images/a.gif|/images/b.gif|/images/c.gif"
	parts := strings.Split(in.Site.Version, "|")
	parts[47] = "1"
	in.Site.Version = strings.Join(parts, "|")
	presenter.Routes["/bbs/viewxunzhangall.html"] = true
	out, err := presenter.Produce(context.Background(), in)
	if err != nil || strings.Count(out.Data.Profile.Honour.HTML, "<img ") != 2 || !strings.Contains(out.Data.Profile.Honour.HTML, "touserid=1001") || strings.Contains(out.Data.Profile.Honour.HTML, "touserid=01001") {
		t.Fatal("limited medal/source model-id boundary differs", err, out.Data.Profile.Honour)
	}
}

func TestNativeMemberProfileSignatureOutputsOnlySanitizedTreeOnce(t *testing.T) {
	content, err := nativeProfileViewSignature(context.Background(), `[b]safe[/b]<a href="javascript:alert(1)" data-raw="x">click</a>`)
	if err != nil || content.HTML != "<b>safe</b>click" || strings.Count(content.HTML, "safe") != 1 || strings.Contains(content.HTML, "javascript") || strings.Contains(content.HTML, "data-raw") {
		t.Fatal("original raw tree survived beside sanitized clones", err, content)
	}
	if _, err := nativeProfileViewSignature(context.Background(), "[myvip]"); err == nil {
		t.Fatal("unsupported dynamic ToWML macro was silently admitted")
	}
}
