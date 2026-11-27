package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// NOTRUN: parent owns Go/gofmt/build/test and runtime acceptance.
func nativeBookViewAddFixture(t *testing.T) (NativeBookViewAddPolicy, NativeBookViewAddInput) {
	t.Helper()
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	digest, err := legacy.MD5Text(legacy.TextFromString("fixture-only"))
	if err != nil {
		t.Fatal(err)
	}
	p := NativeBookViewAddPolicy{Site: &SiteInfo{UserID: 1000, SiteID: 1000, Version: strings.Repeat("|", 67), MoneyRegular: "10", LvlRegular: "20", IsCheck: 1}, Class: &ClassInfo{ClassID: 12, UserID: 1000, TypePath: "bbs/index.aspx", SmallImg: strings.Repeat("|", 50)}, User: &UserInfo{UserID: 42, SiteID: 1000, ManagerLevel: "02", SessionTimeout: 7, Money: 100, RegTime: now.Add(-time.Hour), Password: digest.String(), IDName: "ordinary_50_25"}, Now: now, DailyLimit: "9"}
	return p, NativeBookViewAddInput{Title: "title", Content: "body", ViewType: "0", SendMoney: "2", Reshow: "100", ViewMoney: "9999", Password: legacy.TextFromString("fixture-only")}
}

func nativeBookViewAddSet(value string, index int, replacement string) string {
	parts := strings.Split(value, "|")
	parts[index] = replacement
	return strings.Join(parts, "|")
}

type nativeBookViewAddTestGuards struct {
	events  []string
	daily   bool
	locked  int64
	failure error
}

func (g *nativeBookViewAddTestGuards) DailyCount(_, _, _, _ legacy.Text) (bool, error) {
	g.events = append(g.events, "daily")
	return g.daily, g.failure
}
func (g *nativeBookViewAddTestGuards) LockUser(_, _, _ legacy.Text) (int64, error) {
	g.events = append(g.events, "lock")
	return g.locked, g.failure
}

func TestNativeBookViewAddExactSecretManagerDoesNotTreat04AsAdmin(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	p.User.ManagerLevel = "04"
	p.Class.TopicID = "answer"
	a, err := NativeBookViewAddAccessFor(p)
	if err != nil || !a.NeedSecret || a.Admin {
		t.Fatal(a, err)
	}
	input.Secret = "answer"
	out, err := PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
	if err != nil || out.Code != "" || out.Reshow != 0 {
		t.Fatal(out.Code, err)
	}
}

func TestNativeBookViewAddPasswordUsesOriginalMiddle16Digest(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	p.Site.Version = nativeBookViewAddSet(p.Site.Version, 31, "1")
	out, err := PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
	if err != nil || out.Code != "" {
		t.Fatal(out.Code, err)
	}
	input.Password = legacy.TextFromString("wrong")
	guards := &nativeBookViewAddTestGuards{daily: true, locked: -1}
	out, err = PrepareNativeBookViewAdd(p, input, "", guards)
	if err != nil || out.Code != "PWERROR" || len(guards.events) != 0 {
		t.Fatal(out.Code, guards.events, err)
	}
}

func TestNativeBookViewAddPasswordPrecedesSecretAndLength(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	p.Site.Version = nativeBookViewAddSet(p.Site.Version, 31, "1")
	p.User.ManagerLevel = "00"
	p.Class.TopicID = "answer"
	input.Title = ""
	input.Secret = "wrong"
	input.Password = legacy.TextFromString("wrong")
	out, err := PrepareNativeBookViewAdd(p, input, "", nil)
	if err != nil || out.Code != "PWERROR" {
		t.Fatal(out.Code, err)
	}
	input.Password = legacy.TextFromString("fixture-only")
	out, err = PrepareNativeBookViewAdd(p, input, "", nil)
	if err != nil || out.Code != "ERROR_Secret" {
		t.Fatal(out.Code, err)
	}
}

func TestNativeBookViewAddValidationOriginalOrder(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	for _, test := range []struct{ title, content, previous, code string }{{"x", "$(bad)", "", "NULL"}, {"title", "$(bad)", "title", "ERR_FORMAT"}, {"title", "body", "title", "REPEAT"}} {
		input.Title, input.Content = test.title, test.content
		g := &nativeBookViewAddTestGuards{daily: true, locked: -1}
		out, err := PrepareNativeBookViewAdd(p, input, test.previous, g)
		if err != nil || out.Code != test.code || len(g.events) != 0 {
			t.Fatal(out.Code, g.events, err)
		}
	}
}

func TestNativeBookViewAddDailyBountyLockFeeOrder(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	g := &nativeBookViewAddTestGuards{daily: false, locked: 0}
	out, err := PrepareNativeBookViewAdd(p, input, "", g)
	if err != nil || out.Code != "MAX" || strings.Join(g.events, ",") != "daily" {
		t.Fatal(out.Code, g.events, err)
	}
	g.daily = true
	g.events = nil
	input.SendMoney = "101"
	out, err = PrepareNativeBookViewAdd(p, input, "", g)
	if err != nil || out.Code != "SENDMONEY" || strings.Join(g.events, ",") != "daily" {
		t.Fatal(out.Code, g.events, err)
	}
	input.SendMoney = "0"
	g.events = nil
	out, err = PrepareNativeBookViewAdd(p, input, "", g)
	if err != nil || out.Code != "LOCK" || strings.Join(g.events, ",") != "daily,lock" {
		t.Fatal(out.Code, g.events, err)
	}
	g.locked = -1
	g.events = nil
	p.Class.SmallImg = nativeBookViewAddSet(p.Class.SmallImg, 34, "-101,0")
	out, err = PrepareNativeBookViewAdd(p, input, "", g)
	if err != nil || out.Code != "NOMONEY" {
		t.Fatal(out.Code, err)
	}
}

func TestNativeBookViewAddType6OnlyExactLexicalCap(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	p.Site.Version = nativeBookViewAddSet(p.Site.Version, 22, "5")
	input.SendMoney = "50"
	for _, test := range []struct {
		value string
		money int64
	}{{"6", 5}, {"06", 9999}, {"4", 9999}, {"7", 9999}} {
		input.ViewType = test.value
		out, err := PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
		if err != nil || out.Code != "" || out.SendMoney != 5 || out.ViewMoney != test.money {
			t.Fatal(out.Code, out.ViewMoney, err)
		}
	}
}

func TestNativeBookViewAddSpecialClosingMarkerAtZeroIsNotRestricted(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	p.Class.SmallImg = nativeBookViewAddSet(p.Class.SmallImg, 21, "9")
	input.Content = "[/reply]body"
	out, err := PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
	if err != nil || out.Code != "" {
		t.Fatal(out.Code, err)
	}
	input.Content = "x[/reply]body"
	out, err = PrepareNativeBookViewAdd(p, input, "", nil)
	if err != nil || out.Code != "SPECIAL" {
		t.Fatal(out.Code, err)
	}
}

func TestNativeBookViewAddRegistrationUsesAbsoluteBankersRounding(t *testing.T) {
	p, _ := nativeBookViewAddFixture(t)
	p.Site.Version = nativeBookViewAddSet(p.Site.Version, 14, "2")
	for _, test := range []struct {
		offset time.Duration
		denied bool
	}{{-89 * time.Second, true}, {-90 * time.Second, false}, {90 * time.Second, false}} {
		p.User.RegTime = p.Now.Add(test.offset)
		a, err := NativeBookViewAddAccessFor(p)
		if err != nil || (a.Code == "REGISTER_WAIT") != test.denied {
			t.Fatal(a.Code, err)
		}
	}
}

func TestNativeBookViewAddUTF16TrimAndTitleDecoration(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	input.Title = "\U0001f600"
	input.Content = "ok"
	input.SubType = "类别news"
	input.Face = "表情smile.gif"
	out, err := PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
	if err != nil || out.Code != "" {
		t.Fatal(out.Code, err)
	}
	if err := FinishNativeBookViewAdd(p, &out, 0); err != nil {
		t.Fatal(err)
	}
	if out.SessionTitle != "\U0001f600" || out.StoredTitle != "[img]face/smile.gif[/img][news]\U0001f600" {
		t.Fatal(out.SessionTitle, out.StoredTitle)
	}
	p.Class.SmallImg = nativeBookViewAddSet(p.Class.SmallImg, 30, "2")
	input.Title = "  ab  "
	out, err = PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
	if err != nil || out.Code != "" {
		t.Fatal(out.Code, err)
	}
}

func TestNativeBookViewAddRewardNegativeAndIntegerPercent(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	p.Class.SmallImg = nativeBookViewAddSet(p.Class.SmallImg, 34, "-2,4")
	out, err := PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
	if err != nil {
		t.Fatal(err)
	}
	if err := FinishNativeBookViewAdd(p, &out, 0); err != nil {
		t.Fatal(err)
	}
	if out.BaseMoney != -2 || out.MoneyPercent != -1 || out.MoneyDelta != -5 || out.BaseExpr != 4 || out.ExprPercent != 1 || out.ExprDelta != 5 {
		t.Fatal(out.BaseMoney, out.MoneyPercent, out.MoneyDelta, out.ExprDelta)
	}
}

func TestNativeBookViewAddAttachmentRewardUses35AndPercentUpperCaps(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	p.Class.SmallImg = nativeBookViewAddSet(p.Class.SmallImg, 35, "30,40")
	p.Site.Version = nativeBookViewAddSet(p.Site.Version, 61, "2")
	p.Site.Version = nativeBookViewAddSet(p.Site.Version, 62, "3")
	out, err := PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
	if err != nil {
		t.Fatal(err)
	}
	if err := FinishNativeBookViewAdd(p, &out, 1); err != nil {
		t.Fatal(err)
	}
	if out.BaseMoney != 30 || out.BaseExpr != 40 || out.MoneyPercent != 2 || out.ExprPercent != 3 {
		t.Fatal(out.BaseMoney, out.BaseExpr, out.MoneyPercent, out.ExprPercent)
	}
}

func TestNativeBookViewAddUnpairedTruncationStaysPending(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	input.Title = strings.Repeat("a", 199) + "\U0001f600"
	out, err := PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
	if err != nil {
		t.Fatal(err)
	}
	if err := FinishNativeBookViewAdd(p, &out, 0); !errors.Is(err, ErrNativeBookViewAddPending) {
		t.Fatal(err)
	}
}

func TestNativeBookViewAddOriginalHTMLFilterNotGenericSanitizer(t *testing.T) {
	got := NativeBookViewAddFilterHTML("<SCRIPT>alert(eval(frame))</SCRIPT>")
	if got != "<*s*c*r*i*p*t>*a*l*e*r**t(*e*v*a*l*(*f*r*a*m*e))</*s*c*r*i*p*t>" {
		t.Fatal(got)
	}
}

func TestNativeBookViewAddNoncanonicalZeroMaximumIsStillEnabled(t *testing.T) {
	p, input := nativeBookViewAddFixture(t)
	p.Class.SmallImg = nativeBookViewAddSet(p.Class.SmallImg, 30, "00")
	out, err := PrepareNativeBookViewAdd(p, input, "", nil)
	if err != nil || out.Code != "TITLEMAX" || !out.Access.TitleMaxEnabled {
		t.Fatal(out.Code, err)
	}
	p.Class.SmallImg = nativeBookViewAddSet(p.Class.SmallImg, 30, "0")
	out, err = PrepareNativeBookViewAdd(p, input, "", &nativeBookViewAddTestGuards{daily: true, locked: -1})
	if err != nil || out.Code != "" || out.Access.TitleMaxEnabled {
		t.Fatal(out.Code, err)
	}
}
