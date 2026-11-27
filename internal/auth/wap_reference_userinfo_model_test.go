package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceUserInfoModelGetterIsolation(t *testing.T) {
	if _, err := ReadWAPReferenceUserInfoNickname(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	m := NewWAPReferenceUserInfoUser()
	if got, err := WAPReferenceUserInfoUserText(m, "nickname"); got != nil || err != nil {
		t.Fatal("null getter", err)
	}
	m.Nickname = legacy.TextFromString("&/[x]\u3000")
	got, err := WAPReferenceUserInfoUserText(m, "nickname")
	if err != nil || got.String() != "\uff06\uff5c\uff3bx\uff3d\u7a7a\u683c" || !slices.Equal(got, m.Nickname) {
		t.Fatal("getter mutation", err)
	}
	again, err := WAPReferenceUserInfoUserText(m, "nickname")
	if err != nil || !slices.Equal(again, got) {
		t.Fatal("idempotence", err)
	}
	old := NewWAPUserModel()
	old.Nickname = legacy.TextFromString("&/[x]\u3000")
	got, err = WAPReferenceUserInfoUserText(old, "nickname")
	if err != nil || got.String() != "\uff06/[x]\u3000" {
		t.Fatal("old receiver profile changed", err)
	}
	m.BBSCount, m.BBSReplyCount, m.TJCount, m.UserID = 12, 34, 5, 1001
	for name, want := range map[string]int64{"bbsCount": 12, "bbsReCount": 34, "TJCount": 5, "userid": 1001} {
		if got, err := WAPReferenceUserInfoUserNumber(m, name); err != nil || got != want {
			t.Fatal(name, got, err)
		}
	}
	for _, invalid := range []*WAPReferenceUserInfoUser{nil, {}} {
		if _, err := WAPReferenceUserInfoUserText(invalid, "nickname"); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if _, err := WAPReferenceUserInfoUserNumber(invalid, "bbsCount"); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}

func TestWAPReferenceUserInfoMoneyActionsLiteralSelf(t *testing.T) {
	for _, tc := range []struct {
		viewer                   string
		admin, transfer, details bool
	}{
		{"1001", false, true, false}, {"01001", false, false, false}, {"0", false, false, false}, {"2", true, false, true}, {"1001", true, true, true},
	} {
		s := &WAPReferenceUserInfoState{WAPLoadBodyState: newWAPBaseState(), ToUserID: legacy.TextFromString("1001"), IsAdmin: tc.admin}
		s.UserID, s.SiteID, s.ClassID, s.SID, s.HTTPStart = legacy.TextFromString(tc.viewer), legacy.TextFromString("1000"), legacy.TextFromString("0"), legacy.TextFromString("s"), legacy.TextFromString("/")
		got, err := WAPReferenceUserInfoMoneyActions(s)
		if err != nil || strings.Contains(got.String(), "bbs/tomoney.aspx") != tc.transfer || strings.Contains(got.String(), "bbs/banklist.aspx") != tc.details {
			t.Fatal(tc, got.String(), err)
		}
		if tc.transfer && !strings.Contains(got.String(), "backurl=bbs%2fuserinfo.aspx%3fsiteid%3d1000%26amp%3btouserid%3d1001") {
			t.Fatal("source UrlEncode/backurl", got.String())
		}
	}
}
