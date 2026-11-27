package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeClanNumericLatestRawSpellingAndMinusZero(t *testing.T) {
	for _, tc := range []struct{ in, want string }{{"", "2"}, {"-0", "2"}, {" -0 ", "2"}, {"-1", "2"}, {"9223372036854775808", "2"}, {"+1", "+1"}, {"01", "01"}, {" 1 ", " 1 "}, {"1.0", "2"}, {"abc", "2"}} {
		got, err := NativeClanNumeric(legacy.TextFromString(tc.in), "2")
		if err != nil || got.String() != tc.want {
			t.Fatal(tc, got.String(), err)
		}
	}
}

func TestNativeClanNumericCopiesOriginalUnits(t *testing.T) {
	in := legacy.TextFromString("001")
	got, err := NativeClanNumeric(in, "0")
	if err != nil {
		t.Fatal(err)
	}
	in[0] = '9'
	if got.String() != "001" {
		t.Fatal("mutable request changed normalized value", got)
	}
}

func TestNativeClanJoinOriginalFailureOrder(t *testing.T) {
	for _, tc := range []struct {
		remark                               string
		balance, cost, members, max, current int64
		want                                 string
	}{
		{" ", 0, 10, 4, 3, 1, "NUMBER"}, {"yes", 0, 10, 4, 3, 1, "NOMONEY"}, {"yes", 10, 10, 3, 3, 1, "MAXCLAN"}, {"yes", 10, 10, 2, 3, 1, "HASEXIT"}, {"yes", 10, 10, 2, 3, 0, ""}, {"yes", 0, 0, 0, 3, 0, ""},
	} {
		if got := NativeClanJoinInfo(legacy.TextFromString(tc.remark), tc.balance, tc.cost, tc.members, tc.max, tc.current); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestNativeClanCreateOriginalFailureOrder(t *testing.T) {
	if NativeClanCreateInfo(legacy.Text{}, false, 0, 100, 9, 2) != "NUMBER" {
		t.Fatal("blank/name check moved")
	}
	if NativeClanCreateInfo(legacy.TextFromString("clan"), true, 0, 100, 9, 2) != "NOMONEY" {
		t.Fatal("balance check moved")
	}
	if NativeClanCreateInfo(legacy.TextFromString("clan"), true, 100, 100, 2, 2) != "MAXCLAN" {
		t.Fatal("created count changed")
	}
	if NativeClanCreateInfo(legacy.TextFromString("clan"), true, 100, 100, 1, 2) != "" {
		t.Fatal("accepted create refused")
	}
}

func clanRuleTestIndex(a, b legacy.Text) (int, error) {
	return strings.Index(a.String(), b.String()), nil
}

func TestNativeClanManagerOriginalDelimiterNotSubstring(t *testing.T) {
	for _, tc := range []struct {
		user    int64
		role    string
		creator int64
		admins  string
		want    bool
	}{
		{12, "04", 99, "112|123", false}, {12, "04", 99, "112|12|123", true}, {12, "04", 12, "", true}, {12, "00", 99, "", true}, {12, "01", 99, "", true}, {12, "03", 99, "", false},
	} {
		got, err := NativeClanManager(&UserInfo{UserID: tc.user, ManagerLevel: tc.role}, tc.creator, legacy.TextFromString(tc.admins), clanRuleTestIndex)
		if err != nil || got != tc.want {
			t.Fatal(tc, got, err)
		}
	}
}

func TestNativeClanSiteManagerNoInvented03Grant(t *testing.T) {
	for _, role := range []string{"00", "01", "03", "04", ""} {
		got, err := NativeClanSiteManager(&UserInfo{UserID: 1000, ManagerLevel: role}, clanRuleTestIndex)
		if err != nil || got != (role == "00" || role == "01" || role == "") {
			t.Fatal(role, got, err)
		}
	}
}

func TestNativeClanManagerOriginalZeroAndMatchingFailure(t *testing.T) {
	got, err := NativeClanSiteManager(nil, clanRuleTestIndex)
	if err != nil || got {
		t.Fatal(got, err)
	}
	cause := errors.New("culture matching failed")
	_, err = NativeClanSiteManager(&UserInfo{UserID: 1000, ManagerLevel: "00"}, func(legacy.Text, legacy.Text) (int, error) { return 0, cause })
	if !errors.Is(err, cause) {
		t.Fatal("matching error suppressed", err)
	}
}

func TestNativeClanMemberTitleRetainsRepeatedOriginalElseIf(t *testing.T) {
	for _, tc := range []struct{ kind, want string }{{"0", "\u5bb6\u65cf\u6210\u5458"}, {"1", "\u6210\u5458\u6392\u884c"}, {"2", "\u5bb6\u65cf\u6210\u5458"}, {"01", "\u5bb6\u65cf\u6210\u5458"}, {"9", "\u5bb6\u65cf\u6210\u5458"}} {
		if got := NativeClanMemberTitle(tc.kind); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestNativeClanAdministratorIDsPrependTrimRejectNegativeKeepDuplicatesAndZero(t *testing.T) {
	got, err := NativeClanAdministratorIDs(legacy.TextFromString("1|| 2 |-1|not-id|+03|1|0"), 9)
	want := []int64{9, 0, 1, 3, 2, 1}
	if err != nil || len(got) != len(want) {
		t.Fatal(got, err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatal(got, want)
		}
	}
	got, err = NativeClanAdministratorIDs(legacy.Text{}, 0)
	if err != nil || len(got) != 1 || got[0] != 0 {
		t.Fatal(got, err)
	}
}
