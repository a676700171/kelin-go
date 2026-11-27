package auth

import (
	"errors"
	"math"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func replyNextSlots(values map[int]string) string {
	parts := make([]string, 70)
	for i, v := range values {
		parts[i] = v
	}
	return strings.Join(parts, "|")
}
func replyNextIndex(source, value legacy.Text) (int, error) {
	return strings.Index(source.String(), value.String()), nil
}

func TestReplyNextPolicyLatestSlotsAndSecretRoles(t *testing.T) {
	site := SiteInfo{Version: replyNextSlots(map[int]string{15: "5", 31: "1"})}
	class := ClassInfo{SmallImg: replyNextSlots(map[int]string{3: "1", 9: "1", 12: "1", 26: "2", 32: "100", 36: "-3,4", 43: "2"}), TopicID: "secret", Admin: "8"}
	p, err := NativeForumReplyPolicyFrom(site, class, "8", "02")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Closed || !p.Anonymous || !p.NeedPassword || !p.FirstNoticeDisabled || p.Minimum != 2 || p.Maximum != 100 || p.ChargeText != "-3" || p.Order != "2" || p.NeedSecret {
		t.Fatal(p)
	}
	p, err = NativeForumReplyPolicyFrom(site, class, "8", "04")
	if err != nil || !p.NeedSecret {
		t.Fatal(p, err)
	}
	p, err = NativeForumReplyPolicyFrom(site, class, "0", "00")
	if err != nil || p.NeedSecret {
		t.Fatal(p, err)
	}
}
func TestReplyNextAjaxButtonTextIsDistinctFromListEqualsOne(t *testing.T) {
	for _, test := range []struct{ raw, want string }{{"2", "2"}, {"+0", "+0"}, {"01", "01"}, {"", "0"}, {"junk", "0"}} {
		column := ClassInfo{SmallImg: replyNextSlots(map[int]string{47: test.raw})}
		policy, err := NativeForumReplyPolicyFrom(SiteInfo{}, column, "8", "02")
		if err != nil || policy.ShowAjaxText != test.want {
			t.Fatal(policy, err)
		}
	}
}
func TestReplyNextPolicyMalformedSlotsKeepOriginalFallbacks(t *testing.T) {
	p, err := NativeForumReplyPolicyFrom(SiteInfo{Version: ""}, ClassInfo{SmallImg: replyNextSlots(map[int]string{26: "bad", 32: "bad", 43: "bad"})}, "0", "02")
	if err != nil || p.Minimum != 0 || p.Maximum != 0 || p.Order != "0" {
		t.Fatal(p, err)
	}
}
func TestReplyNextContentUsesTrimOnlyForLength(t *testing.T) {
	p := NativeForumReplyPolicy{Minimum: 2, Maximum: 3}
	text := legacy.TextFromString("  ab  ")
	code, err := NativeForumReplyContentDecision(p, text, legacy.TextFromString("ab"), replyNextIndex)
	if err != nil || code != "" {
		t.Fatal(code, err)
	}
	code, err = NativeForumReplyContentDecision(p, text, text, replyNextIndex)
	if err != nil || code != "REPEAT" {
		t.Fatal(code, err)
	}
}
func TestReplyNextContentCountsUTF16AndOrdersChecks(t *testing.T) {
	p := NativeForumReplyPolicy{Minimum: 2, Maximum: 2}
	code, err := NativeForumReplyContentDecision(p, legacy.TextFromString("\U0001f642"), nil, replyNextIndex)
	if err != nil || code != "" {
		t.Fatal(code, err)
	}
	code, err = NativeForumReplyContentDecision(p, legacy.TextFromString("abc$("), nil, replyNextIndex)
	if err != nil || code != "TITLEMAX" {
		t.Fatal(code, err)
	}
	p.Maximum = 0
	code, err = NativeForumReplyContentDecision(p, legacy.TextFromString("a$("), legacy.TextFromString("a$("), replyNextIndex)
	if err != nil || code != "ERR_FORMAT" {
		t.Fatal(code, err)
	}
}
func TestReplyNextContentCultureFailureIsNotApproval(t *testing.T) {
	want := errors.New("culture unavailable")
	_, err := NativeForumReplyContentDecision(NativeForumReplyPolicy{}, legacy.TextFromString("x"), nil, func(legacy.Text, legacy.Text) (int, error) { return 0, want })
	if !errors.Is(err, want) {
		t.Fatal(err)
	}
}
func TestReplyNextGiftDoesNotMergeHasTodayCalls(t *testing.T) {
	calls := 0
	gift, err := NativeForumReplyGiftBeforeInsert(3, 10, 10, 5, "1_4", func() (bool, error) { calls++; return calls == 2, nil })
	if err != nil || calls != 2 || gift.Total != 3 || gift.ReplyGift != 0 {
		t.Fatal(gift, calls, err)
	}
}
func TestReplyNextGiftSingleUsesRemainingAndNoFloor(t *testing.T) {
	got, err := NativeForumReplyGiftBeforeInsert(0, 10, 2, 9, "999_5", func() (bool, error) { return false, nil })
	if err != nil || got.Total != 2 || got.ReplyGift != 2 {
		t.Fatal(got, err)
	}
}
func TestReplyNextGiftMultipleMatchesAccumulateLastGift(t *testing.T) {
	got, err := NativeForumReplyGiftBeforeInsert(0, 1, 0, 4, "5|5|9_3|7|99", func() (bool, error) { t.Fatal("multi floor queried today"); return false, nil })
	if err != nil || got.Total != 10 || got.ReplyGift != 7 {
		t.Fatal(got, err)
	}
}
func TestReplyNextGiftMalformedParallelArrayReturnsError(t *testing.T) {
	_, err := NativeForumReplyGiftBeforeInsert(0, 1, 0, 4, "9|5_3", func() (bool, error) { return false, nil })
	if err == nil {
		t.Fatal("missing matching amount accepted")
	}
}
func TestReplyNextRewardsOriginalOverridesAndCaps(t *testing.T) {
	site := SiteInfo{MoneyRegular: "0|2", LvlRegular: "0|3", Version: replyNextSlots(map[int]string{61: "2", 62: "1"})}
	class := ClassInfo{SmallImg: replyNextSlots(map[int]string{36: "-5,7"})}
	got, err := NativeForumReplyRewardAfterNotices(site, class, "vip_100_100", 10)
	if err != nil || got.BaseMoney != -5 || got.BaseExperience != 7 || got.TotalMoney != 5 || got.MoneyPercent != 2 || got.ExperiencePercent != 1 || got.MoneyDelta != 7 || got.ExperienceDelta != 8 {
		t.Fatal(got, err)
	}
}
func TestReplyNextRewardsKeepNegativePercentAndUncheckedMultiply(t *testing.T) {
	site := SiteInfo{MoneyRegular: "0|5", LvlRegular: "0|2"}
	class := ClassInfo{}
	got, err := NativeForumReplyRewardAfterNotices(site, class, "x_-100_-100", 0)
	if err != nil || got.MoneyPercent != -5 || got.MoneyDelta != 0 || got.ExperienceDelta != 0 {
		t.Fatal(got, err)
	}
	site.MoneyRegular = "0|" + "9223372036854775807"
	got, err = NativeForumReplyRewardAfterNotices(site, class, "x_2_0", 0)
	if err != nil || got.TotalMoney != math.MaxInt64 || got.MoneyPercent != 0 {
		t.Fatal(got, err)
	}
}
func TestReplyNextFacesPartialExpansionAndNoStandaloneFace(t *testing.T) {
	got := NativeForumReplyExpandFaces("/a /b ", "a_x.gif|y.gif")
	if got != "[img]/bbs/face/x.gif[/img]/b " {
		t.Fatal(got)
	}
	if NativeForumReplyExpandFaces("plain", "malformed") != "plain" {
		t.Fatal("malformed faces changed content")
	}
}
func TestReplyNextQuoteKeepsOriginalSuffixAndNativeSite(t *testing.T) {
	got := NativeForumReplyQuote("<i>old</i>tail", "nick", 7, 8, 3)
	want := `<div class="huifu">@<a href="/bbs/userinfo.html?siteid=7&amp;touserid=8">nick</a>\uff1atail<span class="right">#3</span></div>`
	want = strings.ReplaceAll(want, `\uff1a`, "\uff1a")
	if got != want {
		t.Fatal(got)
	}
}
func TestReplyNextShowHTMLUsesOriginalMatchEnumeration(t *testing.T) {
	calls := 0
	got, err := NativeForumReplyProtectShowHTML("[showhtml]a[x][/showhtml]-[showhtml]b[br]\u2019[/showhtml]", func() error { calls++; return nil })
	if err != nil || calls != 1 || got != "[showhtml]b[br]'[/showhtml]-[showhtml]b[br]\u2019[/showhtml][next]" {
		t.Fatal(got, calls, err)
	}
}
func TestReplyNextShowHTMLBirthOnlyWhenReached(t *testing.T) {
	got, err := NativeForumReplyProtectShowHTML("[/showhtml]x", nil)
	if err != nil || got != "[/showhtml]x" {
		t.Fatal(got, err)
	}
	_, err = NativeForumReplyProtectShowHTML("x[/showhtml]", nil)
	if !errors.Is(err, ErrNativeForumReply) {
		t.Fatal(err)
	}
}
func TestReplyNextRegexReplacementKeepsDotNetDollarSemantics(t *testing.T) {
	got := NativeForumReplyRegexReplace(NativeForumReplyMentionPattern, "x@a y@b", `$$:$1:$&:${1}:$10`, -1)
	if got != `x$:a:@a:a:$10 y$:b:@b:b:$10` {
		t.Fatal(got)
	}
}
func TestReplyNextMentionGlobalReplacementRematchesIntroducedAt(t *testing.T) {
	first := NativeForumReplyRegexReplace(NativeForumReplyMentionPattern, "@a @b", "@[url=/bbs/userinfo.html?siteid=7&touserid=1]first[/url]", -1)
	second := NativeForumReplyRegexReplace(NativeForumReplyMentionPattern, first, "@[url=/bbs/userinfo.html?siteid=7&touserid=2]second[/url]", -1)
	if second != first {
		t.Fatal("new @ followed by [ is not a mention", second)
	}
}
