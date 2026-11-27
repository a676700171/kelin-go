package httpapp

import (
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeMessageContentUIReadsRealCommonScalarFields(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	in.CommonUser.BBSCount = 21
	in.CommonUser.BBSReCount = 22
	in.CommonUser.TJCount = 23
	in.CommonUser.ZoneCount = 24
	got, e := nativeMessageContentUI("[ui]0[/ui]|[ui]3[/ui]|[ui]13[/ui]|[ui]26[/ui]|[ui]27[/ui]|[ui]28[/ui]|[ui]30[/ui]|[ui]01[/ui]|[ui]x[/ui]", in)
	if e != nil || got != "1001|20|8|21|22|23|24||{ui\u683c\u5f0f\u9519\u8bef}" {
		t.Fatalf("%q %v", got, e)
	}
	in.CommonUser = nil
	got, e = nativeMessageContentUI("[ui]1[/ui][ui]3[/ui]", in)
	if e != nil || got != "\u6e38\u5ba2888" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageContentUIUsesOriginalNextMatchAndCurrentReplaceFirst(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	in.CommonUser.Nickname = "[ui]3[/ui]"
	got, e := nativeMessageContentUI("[ui]1[/ui][ui]13[/ui]", in)
	if e != nil || got != "8[ui]13[/ui]" {
		t.Fatalf("%q %v", got, e)
	}
	in.CommonUser.Nickname = "$2"
	got, e = nativeMessageContentUI("[ui]1[/ui]", in)
	if e != nil || got != "1" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageContentUIDateKeepsOriginal12HourAndMinValue(t *testing.T) {
	for _, item := range []struct {
		date time.Time
		want string
	}{{time.Date(2026, 11, 18, 13, 4, 5, 0, legacy.Shanghai()), "2026-11-18 01:04:05"}, {time.Date(2026, 11, 18, 0, 4, 5, 0, legacy.Shanghai()), "2026-11-18 12:04:05"}, {time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai()), ""}} {
		got, e := nativeMessageContentUIDate(item.date)
		if e != nil || got != item.want {
			t.Fatalf("%q %v", got, e)
		}
	}
}

func TestNativeMessageContentLevelUsesOriginalReverseStrictThresholdAndCatch(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	in.CommonUser.Expr = 10
	in.CommonSite = &auth.SiteInfo{SiteID: 1000, LvlNumer: "0|10_low|high_[img]/low.png[/img]|top"}
	got, e := nativeMessageContentUIValue("23", in)
	if e != nil || got != "<img src=\"/low.png\" alt=\".\"/>" {
		t.Fatalf("%q %v", got, e)
	}
	got, e = nativeMessageContentUIValue("24", in)
	if e != nil || got != "low" {
		t.Fatalf("%q %v", got, e)
	}
	in.CommonSite.LvlNumer = "0|not-number_low|high_low|high"
	got, e = nativeMessageContentUIValue("23", in)
	if e != nil || got != "" {
		t.Fatalf("%q %v", got, e)
	}
	parts := make([]string, 28)
	parts[27] = "1"
	in.CommonSite.Version = strings.Join(parts, "|")
	in.CommonSite.LvlNumer = "0|10_low|high_low|high"
	in.CommonUser.Money = 11
	got, e = nativeMessageContentUIValue("24", in)
	if e != nil || got != "high" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageContentUIMissingCapabilitiesAreNeverSuccessfulEmptyRows(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	for _, id := range []string{"18", "25", "32"} {
		if _, e := nativeMessageContentUIValue(id, in); !errors.Is(e, ErrNativeMemberMessageContentCapability) {
			t.Fatalf("%s: %v", id, e)
		}
	}
	if _, e := nativeMessageContentUI("[ui=1001]row {0}[/ui]", in); !errors.Is(e, ErrNativeMemberMessageContentCapability) {
		t.Fatal(e)
	}
	in.CommonUser.HeadImg = "HTTP://example.test/head.png"
	got, e := nativeMessageContentUIValue("31", in)
	if e != nil || got != in.CommonUser.HeadImg {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageContentMedalsPreserveActualEmptyAbsoluteAndLimitBranches(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	got, e := nativeMessageContentUIValue("14", in)
	if e != nil || got != "" {
		t.Fatalf("%q %v", got, e)
	}
	in.CommonSite = &auth.SiteInfo{SiteID: 1000}
	in.CommonUser.MoneyName = "|/one.gif||http://example.test/two.gif|"
	got, e = nativeMessageContentUIValue("14", in)
	if e != nil || got != `<img src="/one.gif" alt="."/><img src="http://example.test/two.gif" alt="."/>` {
		t.Fatalf("%q %v", got, e)
	}
	in.CommonUser.MoneyName = "relative.gif"
	if _, e := nativeMessageContentUIValue("14", in); !errors.Is(e, ErrNativeMemberMessageContentCapability) {
		t.Fatal(e)
	}
	parts := make([]string, 48)
	parts[47] = "2147483648"
	in.CommonSite.Version = strings.Join(parts, "|")
	in.CommonUser.MoneyName = "/one.gif"
	got, e = nativeMessageContentUI("[ui]14[/ui]|[ui]3[/ui]", in)
	if e != nil || got != "{ui\u683c\u5f0f\u9519\u8bef}|{ui\u683c\u5f0f\u9519\u8bef}" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageContentActualRootBindsRelativeHeadMedalAndOnlineImages(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	in.HTTPStart = legacy.TextFromString("/")
	in.CommonUser.HeadImg = "64.gif"
	in.CommonUser.MoneyName = "one.gif"
	in.CommonUser.LoginTimes = 86401
	in.CommonSite = &auth.SiteInfo{SiteID: 1000, LvlTimeImg: "1_one.gif"}
	for _, item := range []struct{ id, want string }{{"18", "<img src=\"/bbs/head/64.gif\" alt=\"\u5934\u50cf\"/>"}, {"31", "/bbs/head/64.gif"}, {"14", `<img src="/bbs/medal/one.gif" alt="."/>`}, {"29", `<img src="/bbs/medal/one.gif" alt="."/>`}} {
		got, e := nativeMessageContentUIValue(item.id, in)
		if e != nil || got != item.want {
			t.Fatalf("%s %q %v", item.id, got, e)
		}
	}
}
