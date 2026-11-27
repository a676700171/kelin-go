package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func userInfoMoreHarness(t *testing.T) (*WAPReferenceUserInfoMoreState, WAPReferenceUserInfoMorePageSteps, *referenceUserInfoTestHarness) {
	t.Helper()
	h := referenceUserInfoTestHarnessNew(t)
	s, err := NewWAPReferenceUserInfoMoreState(func(legacy.Text) (legacy.Text, error) { return h.s.InstanceName, nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = h.s.WAPLoadBodyState
	p := WAPReferenceUserInfoMorePageSteps{WAPReferenceUserInfoPageSteps: h.p,
		Mobile: func(id, lang legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString("mobile-name"), h.record("Mobile", id, lang)
		},
	}
	return s, p, h
}

func TestWAPReferenceUserInfoMoreLifecycleScopeAndOrder(t *testing.T) {
	s, p, h := userInfoMoreHarness(t)
	h.form["touserid"] = legacy.TextFromString(" +00042 ")
	s.UserID = legacy.TextFromString("0042")
	if err := LoadWAPReferenceUserInfoMorePage(s, p); err != nil {
		t.Fatal(err)
	}
	if !s.CanViewSensitiveInfo || s.ToUserID.String() != "42" || s.Target != h.target || s.MyMobile.String() != "mobile-name" || s.IDType.String() != "target-role" {
		t.Fatal("wrong page state")
	}
	for _, name := range []string{"LoadSummary", "ClassAdmin", "SaveVisitZone", "TodayZoneCount", "FcountFlag", "UpdateZoneCount", "NewFriends", "GetFriend", "Visit", "ActionUserDo", "Query:touserid"} {
		if h.count(name) != 0 {
			t.Fatal("unrelated lifecycle call", name)
		}
	}
	want := []string{"Query:backurl", "ToHtm", "URLDecode", "URLtoWAP", "LowerInvariant", "StartsWith", "StartsWith", "StartsWith", "StartsWith", "IndexOf", "IndexOf", "Text:Version", "SiteDefault", "Form:touserid", "Manager", "NewUser", "GetUser", "Number:LockUser", "Text:managerlvl", "IDName", "Text:MailServerUserName", "Mobile"}
	got := []string{}
	for _, call := range h.calls {
		got = append(got, call.name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("order: %v", got)
	}
}

func TestWAPReferenceUserInfoMoreGuards(t *testing.T) {
	for _, raw := range []string{"", "0", "-1", "1e2", "1,000", "9223372036854775808", "x"} {
		t.Run("invalid-"+raw, func(t *testing.T) {
			s, p, h := userInfoMoreHarness(t)
			h.query["touserid"] = legacy.TextFromString(raw)
			if err := LoadWAPReferenceUserInfoMorePage(s, p); err != nil {
				t.Fatal(err)
			}
			if h.count("ShowTip") != 1 || h.count("Manager") != 0 || h.count("GetUser") != 0 || h.count("Query:backurl") != 1 {
				t.Fatal("guard/duplicate normalization", h.calls)
			}
		})
	}
	for _, tc := range []struct {
		name, viewer   string
		admin, visible bool
	}{{"guest", "0", false, false}, {"other", "17", false, false}, {"self", "0042", false, true}, {"admin", "0", true, true}, {"overflow", "9223372036854775808", false, false}} {
		t.Run(tc.name, func(t *testing.T) {
			s, p, h := userInfoMoreHarness(t)
			s.UserID = legacy.TextFromString(tc.viewer)
			h.admin = tc.admin
			if err := LoadWAPReferenceUserInfoMorePage(s, p); err != nil || s.CanViewSensitiveInfo != tc.visible {
				t.Fatal(err, s.CanViewSensitiveInfo)
			}
		})
	}
	for _, missing := range []bool{true, false} {
		s, p, h := userInfoMoreHarness(t)
		if missing {
			h.target = nil
		} else {
			h.target.(*WAPUserModel).LockUser = 1
		}
		if err := LoadWAPReferenceUserInfoMorePage(s, p); err != nil {
			t.Fatal(err)
		}
		if h.count("ShowTip") != 1 || h.count("IDName") != 0 || h.count("Mobile") != 0 {
			t.Fatal("target guard")
		}
		if missing {
			call := h.calls[h.first("GetLang")]
			if !strings.Contains(call.args[0].String(), "\u4e5f\u53ef\u80fd\u88ab\u7ba1\u7406\u5458\u5220\u9664") {
				t.Fatal("wrong missing-user text")
			}
		}
	}
}

func TestWAPReferenceUserInfoMoreFailureStopsAtEveryCallback(t *testing.T) {
	s, p, h := userInfoMoreHarness(t)
	if err := LoadWAPReferenceUserInfoMorePage(s, p); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= len(h.calls); i++ {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			x, q, k := userInfoMoreHarness(t)
			k.failAt = i
			if err := LoadWAPReferenceUserInfoMorePage(x, q); !errors.Is(err, k.failure) || len(k.calls) != i {
				t.Fatal(err, len(k.calls), i)
			}
		})
	}
}

func TestWAPReferenceUserInfoMoreMasksUTF16AndEncoding(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name        string
		input, want legacy.Text
		kind        string
	}{
		{"qq-empty", nil, x(""), "qq"}, {"qq-short", x("1234"), x("1***"), "qq"}, {"qq-long", x("12345"), x("12***45"), "qq"},
		{"mobile-short", x("1234567"), x("1***"), "mobile"}, {"mobile-long", x("12345678"), x("123***5678"), "mobile"},
		{"email", x("abc@x@y"), x("a***@x@y"), "email"}, {"email-at-start", x("@abc"), x("@***"), "email"}, {"email-at-end", x("abc@"), x("a***"), "email"},
		{"email-empty", nil, x(""), "email"}, {"surrogate", legacy.Text{0xd83d, 0xde00, '1', '2'}, legacy.Text{0xd83d, '*', '*', '*'}, "qq"},
		{"escaped", x("<2345"), x("<2***45"), "qq"},
	} {
		for _, visible := range []bool{false, true} {
			t.Run(tc.name+strconv.FormatBool(visible), func(t *testing.T) {
				s := &WAPReferenceUserInfoMoreState{CanViewSensitiveInfo: visible}
				calls := 0
				p := WAPReferenceUserInfoMorePageSteps{WAPReferenceUserInfoPageSteps: WAPReferenceUserInfoPageSteps{ToHtm: func(v legacy.Text) (legacy.Text, error) {
					calls++
					return concatWAPGateText(x("HTML("), v, x(")")), nil
				}}}
				fn := WAPReferenceUserInfoMoreQQText
				if tc.kind == "mobile" {
					fn = WAPReferenceUserInfoMoreMobileText
				}
				if tc.kind == "email" {
					fn = WAPReferenceUserInfoMoreEmailText
				}
				got, err := fn(s, tc.input, p)
				want := tc.want
				if visible {
					want = tc.input
				}
				expectedCalls := 1
				if visible || len(want) > 0 {
					want = concatWAPGateText(x("HTML("), want, x(")"))
				} else {
					expectedCalls = 0
				}
				if err != nil || !slices.Equal(got, want) || got == nil || calls != expectedCalls {
					t.Fatalf("%04X/%04X calls%d/%d err%v", got, want, calls, expectedCalls, err)
				}
			})
		}
	}
}

func TestWAPReferenceUserInfoMoreAgeMoneyAndNull(t *testing.T) {
	s, p, h := userInfoMoreHarness(t)
	s.Target = h.target
	for _, visible := range []bool{false, true} {
		s.CanViewSensitiveInfo = visible
		money, e1 := WAPReferenceUserInfoMoreMoneyText(s, p)
		age, e2 := WAPReferenceUserInfoMoreAgeText(s, p)
		wantMoney, wantAge := "\u5df2\u9690\u85cf", "\u5df2\u9690\u85cf"
		if visible {
			wantMoney, wantAge = "1234", "21"
		}
		if e1 != nil || e2 != nil || money.String() != wantMoney || age.String() != wantAge {
			t.Fatal(money, age, e1, e2)
		}
	}
	s.Target = (*WAPUserModel)(nil)
	got, err := WAPReferenceUserInfoMoreDisplayNickname(s, p)
	if err != nil || !reflect.DeepEqual(got, legacy.Text{}) {
		t.Fatal(got, err)
	}
	if _, err := WAPReferenceUserInfoMoreQQText(nil, nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPReferenceUserInfoMoreIDNameArgumentOrder(t *testing.T) {
	s, p, h := userInfoMoreHarness(t)
	read := p.UserText
	p.UserText = func(model any, name string) (legacy.Text, error) {
		if name == "managerlvl" {
			s.SiteID, s.ToUserID, s.Lang = legacy.TextFromString("changed-site"), legacy.TextFromString("changed-target"), legacy.TextFromString("changed-lang")
		}
		return read(model, name)
	}
	if err := LoadWAPReferenceUserInfoMorePage(s, p); err != nil {
		t.Fatal(err)
	}
	args := h.calls[h.first("IDName")].args
	if args[0].String() != "1000" || args[1].String() != "42" || args[3].String() != "changed-lang" {
		t.Fatal("IDName argument evaluation order changed", args)
	}
}

func TestWAPReferenceUserInfoMoreIDReferenceOverload(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		raw, want string
		calls     int
	}{
		{"", "Ordinary Members", 3}, {"#", "Ordinary Members", 3}, {"##", "", 3},
		{"/NetImages/vip4.gif#ff4500_100_100", "<img src=\"/NetImages/vip4.gif\" alt=\"PIC\"/>", 1},
		{"a.JPG#red", "<img src=\"a.JPG\" alt=\"PIC\"/>", 2},
		{"a.PNG#red", "<img src=\"a.PNG\" alt=\"PIC\"/>", 3},
		{".png#red", ".png", 3}, {"plain#red", "plain", 3},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			lowers, indices := 0, 0
			p := WAPMyIDSteps{
				Lower: func(v legacy.Text) (legacy.Text, error) { lowers++; return x(strings.ToLower(v.String())), nil },
				IndexOf: func(v, find legacy.Text) (int, error) {
					indices++
					return strings.Index(v.String(), find.String()), nil
				},
			}
			got, err := GetWAPReferenceUserInfoMoreID(x(tc.raw), x("2"), p)
			if err != nil || got.String() != tc.want || lowers != tc.calls || indices != tc.calls {
				t.Fatal(got, err, lowers, indices)
			}
		})
	}
	p := WAPMyIDSteps{Lower: legacy.CLRLowerInvariant, IndexOf: func(v, find legacy.Text) (int, error) { return strings.Index(v.String(), find.String()), nil }}
	old, err := GetWAPMyID(x("a.gif#red"), x("2"), p)
	if err != nil || old.String() != "<img src=\"a.gif#red\" alt=\"PIC\"/>" {
		t.Fatal("old account overload changed", old, err)
	}
	p.GetLang = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, nil }
	got, err := GetWAPReferenceUserInfoMoreID(nil, nil, p)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("null language result must concatenate/split to empty", got, err)
	}
}
