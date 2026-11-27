package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func nativeUAAddFixture() NativeMemberUAAddInput {
	t := legacy.TextFromString
	return NativeMemberUAAddInput{Series: t("series"), OSystem: t("os"), Version: t("WAP2.0"), NameCN: t(" Brand "), NameEN: t("BRAND"), Mode: t(" Model "), ShowIndex: t("999"), Remark: t("ignored"), Screen: t("240X320Xignored")}
}
func TestNativeMemberUAAddExactManagerAndForcedFields(t *testing.T) {
	at := time.Date(2026, 11, 18, 10, 0, 0, 0, legacy.Shanghai())
	for _, manager := range []string{"00", "01", "000", ""} {
		model, invalid, err := PlanNativeMemberUAAdd(nativeUAAddFixture(), 1000, 1001, legacy.TextFromString(manager), at)
		if err != nil || invalid || model.NameCN.String() != " Brand " || model.Mode.String() != "Model" || model.WidthPX != 240 || model.HeightPX != 320 || model.ShowIndex != 0 || model.Remark == nil || len(model.Remark) != 0 || model.UserID != 1001 || model.SiteID != 1000 || !model.AddTime.Equal(at) {
			t.Fatalf("source Add plan differs: %v", err)
		}
		want := int64(1)
		if manager == "00" {
			want = 0
		}
		if model.IsCheck != want {
			t.Fatal("manager was normalized before exact equality")
		}
	}
}
func TestNativeMemberUAAddScreenParsesBeforeRequiredNames(t *testing.T) {
	input := nativeUAAddFixture()
	input.NameCN = legacy.Text{}
	input.Screen = legacy.TextFromString("240x320")
	_, invalid, err := PlanNativeMemberUAAdd(input, 1000, 0, legacy.Text{}, time.Now())
	if err == nil || invalid {
		t.Fatal("invalid screen was hidden by INFO=ERR")
	}
	input.Screen = legacy.TextFromString("0X0")
	model, invalid, err := PlanNativeMemberUAAdd(input, 1000, 0, legacy.Text{}, time.Now())
	if err != nil || !invalid || model.AddTime.Year() != 1 || model.SiteID != 0 {
		t.Fatalf("required-name early return differs: %v", err)
	}
}
func TestNativeMemberUAAddSourceInt64ScreenDomain(t *testing.T) {
	input := nativeUAAddFixture()
	input.Screen = legacy.TextFromString("-1X9223372036854775807")
	model, invalid, err := PlanNativeMemberUAAdd(input, 1000, 0, legacy.Text{}, time.Now())
	if err != nil || invalid || model.WidthPX != -1 || model.HeightPX != 9223372036854775807 || model.IsCheck != 1 {
		t.Fatalf("source Int64/guest Add was narrowed: %v", err)
	}
	input.Screen = legacy.TextFromString("9223372036854775808X0")
	if _, _, err = PlanNativeMemberUAAdd(input, 1000, 0, legacy.Text{}, time.Now()); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("Int64 overflow admitted")
	}
}
func TestNativeMemberUAAutoKeepsSourcePrefixesAndSpaces(t *testing.T) {
	for _, test := range []struct{ input, want string }{{"Nokia N73/1", " N73"}, {"MOT-V3/1", "-V3"}, {"LG-U800/1", "-U800"}, {"SAMSUNG SGH-D500/1", "-D500"}, {`SAMSUNG SGH-A\B/1`, `-A\B`}, {"Panasonic-X1*ignored/1", "-X1"}, {"SonyEricsson-K750i/1", "-K750I"}, {"Samsung no-model/1", ""}, {"ordinary browser", ""}} {
		got, err := NativeMemberUAAuto(legacy.TextFromString(test.input))
		if err != nil || got.String() != test.want {
			t.Fatalf("%s => %q: %v", test.input, got.String(), err)
		}
	}
}
func TestNativeMemberProfileLatestRankAndMedalOverloads(t *testing.T) {
	matching := WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, StartsWith: func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil }}
	rank, err := NativeMemberProfileRank(legacy.TextFromString("0_[img]/title.gif[/img]_[img]/level.gif[/img]"), 1, 0, legacy.Text{}, true, matching.IndexOf)
	if err != nil || rank.String() != `<img src="/title.gif" alt="."/>` {
		t.Fatal(rank, err)
	}
	money := legacy.TextFromString("/root.gif|http://example.test/p.gif|XinZhang/x.gif|relative.gif")
	medals, err := NativeMemberProfileMedals(money, legacy.TextFromString("/"), legacy.TextFromString("1000"), legacy.TextFromString("1001"), legacy.TextFromString("1"), true, matching)
	if err != nil || strings.Count(medals.String(), "<img") != 2 || !strings.Contains(medals.String(), "viewXunZhangALL.aspx") || strings.Contains(medals.String(), "bbs/medal//root.gif") {
		t.Fatal("limited/root-path medal source differs", medals.String(), err)
	}
	medals, err = NativeMemberProfileMedals(money, legacy.TextFromString("/"), nil, nil, nil, false, matching)
	if err != nil || strings.Count(medals.String(), "<img") != 4 || strings.Contains(medals.String(), "viewXunZhangALL") {
		t.Fatal("unlimited overload differs", medals.String(), err)
	}
}
