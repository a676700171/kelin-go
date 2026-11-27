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

func nativeMessageExtendUnitInput() NativeMemberMessageContentInput {
	now := time.Date(2026, 11, 18, 13, 0, 0, 0, legacy.Shanghai())
	user := &auth.UserInfo{SiteID: 1000, UserID: 1001, LatestProfileFieldsRead: true, Nickname: "actual common nick", IDName: "ordinary#ff0000_other", Money: 8, Age: 20, MaxPerPageContent: 19, EndTime: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}
	return NativeMemberMessageContentInput{Scope: auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, CommonUser: user, CommonNickname: legacy.TextFromString("common fallback"), SiteID: "1000", ClassID: "42", ParentID: "7", UserID: "1001", Ver: "2", Lang: "0", SID: "token-2-0-0-0-240", SID1: "token", SID2: "-2-0-0-0-240", CSS: "0", MyUA: legacy.TextFromString("0"), Width: legacy.TextFromString("240"), IP: "127.0.0.1", Path: "/bbs/messagelist_view.html?id=1", Now: func() (time.Time, error) { return now, nil }}
}

func TestNativeMessageContentDecimalF2RetainsCLR96BitAndAwayRounding(t *testing.T) {
	for _, item := range []struct{ raw, want string }{{"1.005", "1.01"}, {"1.0049", "1.00"}, {"-1.005", "-1.01"}, {"-0.0049", "0.00"}, {"99.999", "100.00"}, {"79228162514264337593543950335", "79228162514264337593543950335.00"}, {"0", "0.00"}} {
		value, e := legacy.ParseDecimal(item.raw)
		if e != nil {
			t.Fatal(e)
		}
		if got := nativeMessageContentDecimalF2(value); got != item.want {
			t.Fatalf("%s: %s != %s", item.raw, got, item.want)
		}
	}
}

func TestNativeMessageContentIdentityUsesInitialCommonAndSequentialInsertion(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	in.SID = "[money]-[ver]-[ip]"
	got, e := nativeMessageContentIdentity(context.Background(), "[nickname]|[MaxPerPage_Content]|[userid]|[sid]", in)
	if e != nil || got != "<font color=\"#ff0000\">actual common nick</font>|19|1001|8-2-127.0.0.1" {
		t.Fatalf("%q %v", got, e)
	}
	in.CommonUser.UserID = 1002
	if _, e := nativeMessageContentIdentity(context.Background(), "plain", in); !errors.Is(e, auth.ErrNativeMemberMessage) {
		t.Fatal(e)
	}
}

func TestNativeMessageContentNicknameBadgeUsesOriginalExpiryAndVersionBranches(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	in.CommonUser.IDName = "/badge.png#ff0000_other"
	now, _ := in.Now()
	in.CommonUser.EndTime = now.Add(-12 * time.Hour)
	got, e := nativeMessageContentColorNickname(in.CommonUser, in)
	want := "<img src=\"/NetImages/vipx.gif\" alt=\"\u5df2\u8fc7\u671f-1\u5929\"/> <font color=\"#ff0000\">actual common nick</font>"
	if e != nil || got != want {
		t.Fatalf("%q %v", got, e)
	}
	in.CommonUser.EndTime = now.Add(12 * time.Hour)
	in.Ver = "1"
	got, e = nativeMessageContentColorNickname(in.CommonUser, in)
	if e != nil || got != "<img src=\"/badge.png\" alt=\"\u56fe\"/> actual common nick" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageContentSiteAndClassTokensPreserveOriginalTitleIndex(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	in.CommonSite = &auth.SiteInfo{SiteID: 1000, SiteName: "one_two|three four,five", SiteImg: "/site.png", Version: "0|0"}
	in.CommonClass = &auth.ClassInfo{UserID: 1000, ClassID: 42, ParentID: 7, Name: "actual class", Introduce: "top", DownTip: "down", RowRemark: "insert", SiteImg: "/class.png", Admin: "1001", Hits: 3, Created: time.Date(2026, 11, 18, 13, 4, 5, 0, legacy.Shanghai())}
	got, e := nativeMessageContentIdentity(context.Background(), "[title]|[sitename2]|[classname]|[classclick]|[classtime3]|[parentid]", in)
	if e != nil || got != "[title]|one|actual class|3|11-18 13:04|7" {
		t.Fatalf("%q %v", got, e)
	}
	got, e = nativeMessageContentIdentity(context.Background(), "x[title]", in)
	if e != nil || got != "x0" {
		t.Fatalf("%q %v", got, e)
	}
	in.CommonClass.Introduce = ""
	if _, e := nativeMessageContentIdentity(context.Background(), "[classtop]", in); !errors.Is(e, ErrNativeMemberMessageContentCapability) {
		t.Fatal(e)
	}
}

func TestNativeMessageContentSiteDefaultUsesExactlyOriginalPipePadding(t *testing.T) {
	if nativeMessageContentSiteDefault("", 27) != "" || nativeMessageContentSiteDefault("", 58) != "0" {
		t.Fatal("source padding/catch was normalized")
	}
	parts := make([]string, 59)
	parts[58] = "suffix"
	if nativeMessageContentSiteDefault(strings.Join(parts, "|"), 58) != "suffix" {
		t.Fatal("real suffix lost")
	}
}

func TestNativeMessageContentHelloRetainsShortCircuitClockReads(t *testing.T) {
	reads := 0
	now := time.Date(2026, 11, 18, 13, 0, 0, 0, legacy.Shanghai())
	got, e := nativeMessageContentHello(func() (time.Time, error) { reads++; return now, nil })
	if e != nil || got != "\u4e2d\u5348\u597d\uff01" || reads != 6 {
		t.Fatalf("%q %d %v", got, reads, e)
	}
}

func TestNativeMessageContentUAOriginalZeroInvalidAndRawNumericBranches(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	for _, ua := range []string{"0", "invalid", ""} {
		in.MyUA = legacy.TextFromString(ua)
		got, e := nativeMessageContentUA(context.Background(), "[ua]|[ua1]", in)
		if e != nil || got != "\u672a\u9009|\u672a\u9009" {
			t.Fatalf("%q %q %v", ua, got, e)
		}
	}
	for _, ua := range []string{"00", "1"} {
		in.MyUA = legacy.TextFromString(ua)
		if _, e := nativeMessageContentUA(context.Background(), "[ua]", in); !errors.Is(e, ErrNativeMemberMessageContentCapability) {
			t.Fatalf("%q: %v", ua, e)
		}
	}
}

func TestNativeMessageContentUARecordKeepsActualFieldsSpacesAndSIDOnlyReplacement(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	row := &auth.NativeMemberMessageUARecord{NameCN: legacy.TextFromString("cn"), NameEN: legacy.TextFromString("en"), Mode: legacy.TextFromString("mode"), Remark: legacy.TextFromString("remark [sid] $0")}
	got, e := nativeMessageContentUARecord(row, false, in)
	if e != nil || got != "mode remark token-2-0-0-0-240 $0" {
		t.Fatalf("%q %v", got, e)
	}
	in.Lang = "2"
	got, e = nativeMessageContentUARecord(row, true, in)
	if e != nil || got != "en mode remark token-2-0-0-0-240 $0" {
		t.Fatalf("%q %v", got, e)
	}
	got, e = nativeMessageContentUARecord(nil, true, in)
	if e != nil || got != "\u672a\u9009" {
		t.Fatalf("%q %v", got, e)
	}
	in.Lang = "bad"
	if _, e := nativeMessageContentUARecord(row, true, in); !errors.Is(e, legacy.ErrCLRFormat) {
		t.Fatal(e)
	}
}

func TestNativeMessageContentNilCommonModelsKeepActualGetExtendBranches(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	in.CommonUser = nil
	in.CommonClass = nil
	in.CommonSite = nil
	in.CommonNickname = nil
	in.UserID = "0"
	in.HTTPStart = legacy.TextFromString("/")
	got, e := nativeMessageContentIdentity(context.Background(), "[classname]|[classtop]|[sitename]|[nickname]|[MaxPerPage_Content]|[money]|[rmb]|[myvip]|x[keywords]|[domain]|[times]yyyy[/times]", in)
	if e != nil || got != "[classname]|[classtop]|[sitename]||60001|0|0|\u3000|x||" {
		t.Fatalf("%q %v", got, e)
	}
}
