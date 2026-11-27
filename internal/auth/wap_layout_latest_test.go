package auth

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLatestLayoutRemovesOnlyRetiredNavigation(t *testing.T) {
	for _, test := range []struct{ name, source, want string }{
		{"live-footer", `X<a href="/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=-4-0-0-0-320">` + "\u7701\u6d41\u7248" + `</a>Y`, "XY"},
		{"case-entities", `<A HREF='/WapIndex.aspx?SID=-1-0-0-0-320'><b>&#87;AP1.0</b></A>Z`, "Z"},
		{"latest", `<a href="/wapindex.aspx?sid=-5-0-0-0-320">` + "\u7701\u6d41\u7248" + `</a>`, "same"},
		{"post-title", `<a href="/bbs/book_view.aspx?id=4&sid=-1-0-0-0-320">` + "\u666e\u901a\u7248" + `</a>`, "same"},
		{"resource", `<a href="/wapindex.aspx?sid=-1-0-0-0-320">software download</a>`, "same"},
		{"javascript", `<script>let x='<a href="/wapindex.aspx?sid=-1-0-0-0-320">WAP1.0</a>';</script>`, "same"},
		{"comment", `<!--<a href="/wapindex.aspx?sid=-1-0-0-0-320">WAP1.0</a>-->`, "same"},
		{"no-close", `<a href="/wapindex.aspx?sid=-1-0-0-0-320">WAP1.0`, "same"},
		{"query-duplicate", `<a href="/wapindex.aspx?sid=-1-0-0-0-320&sid=-5-0-0-0-320">WAP1.0</a>`, "same"},
		{"query-duplicate-case", `<a href="/wapindex.aspx?SID=-1-0-0-0-320&sid=-5-0-0-0-320">WAP1.0</a>`, "same"},
		{"invalid-query", `<a href="/wapindex.aspx?sid=-1-0-0-0-320&amp;SID=%ZZ">WAP1.0</a>`, "same"},
		{"duplicate-href", `<a href="/wapindex.aspx?sid=-1-0-0-0-320" href="/wapindex.aspx?sid=-5-0-0-0-320">WAP1.0</a>`, "same"},
		{"no-version", `<a href="/wapindex.aspx?siteid=1000">WAP1.0</a>`, "same"},
		{"two", `<i></i><a href="/wapindex.aspx?sid=-1-0-0-0-320">WAP1.0</a><hr/><a href="/wapindex.aspx?sid=-2-0-0-0-320">WAP2.0</a>`, `<i></i><hr/>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			want := test.want
			if want == "same" {
				want = test.source
			}
			if got := KeepLatestWAPLayoutLinks(legacy.TextFromString(test.source)); got.String() != want {
				t.Fatal(got.String(), want)
			}
		})
	}
	text := append(legacy.Text{0xd800, 0, 0xdc00}, legacy.TextFromString(`<a href="/wapindex.aspx?sid=-4-0-0-0-320">`+"\u7701\u6d41\u7248"+`</a>`)...)
	text = append(text, 0xdc01)
	if got := KeepLatestWAPLayoutLinks(text); !slices.Equal(got, legacy.Text{0xd800, 0, 0xdc00, 0xdc01}) {
		t.Fatal("retained UTF16 changed", got)
	}
	if KeepLatestWAPLayoutLinks(nil) != nil {
		t.Fatal("nil changed")
	}
}

func TestWAPLatestLayoutDefaultsKeepIdentityAndOldProfile(t *testing.T) {
	for _, version := range []string{"", "0", "1", "2", "3", "4", "5"} {
		for _, latest := range []bool{false, true} {
			t.Run(version+map[bool]string{false: "/old", true: "/latest"}[latest], func(t *testing.T) {
				s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: legacy.TextFromString("0"), Ver: legacy.TextFromString(version),
					SID1: legacy.TextFromString("unchanged-auth-token"), UserID: legacy.TextFromString("42"), Lang: legacy.TextFromString("2"), CS: legacy.TextFromString("266"), MyUA: legacy.TextFromString("iPhone6"), Width: legacy.TextFromString("320"), TJ: legacy.TextFromString("")}}
				before := *s.SIDReadState
				auto := 0
				if err := LoadWAPDefaults(s, WAPLoadDefaultsSteps{LatestLayoutOnly: latest, AutoVersion: func(legacy.Text) (legacy.Text, error) { auto++; return legacy.TextFromString("2"), nil }}); err != nil {
					t.Fatal(err)
				}
				want := version
				if latest {
					want = "5"
				} else if version == "" || version == "0" {
					want = "2"
				}
				if s.Ver.String() != want || (latest && auto != 0) {
					t.Fatal("display version policy differs", s.Ver, auto)
				}
				before.Ver = s.Ver
				if !reflect.DeepEqual(before, *s.SIDReadState) {
					t.Fatal("display policy changed authentication or user settings")
				}
				if err := ApplyWAPUASID(s, WAPUserGateGuestNext, WAPUASIDSteps{}); err != nil || s.SID1.String() != "unchanged-auth-token" || s.SID2.String() != "-"+want+"-266-2-iPhone6-320" {
					t.Fatal("existing SID assembly changed", err, s.SID2)
				}
			})
		}
	}
	stop := errors.New("site lookup failed")
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: legacy.TextFromString("1000"), Ver: legacy.TextFromString("1")}, BLL: &struct{}{}}
	if err := LoadWAPDefaults(s, WAPLoadDefaultsSteps{LatestLayoutOnly: true, LookupSite: func(any, legacy.Text) (any, error) { return nil, stop }}); !errors.Is(err, stop) || s.Ver.String() != "1" {
		t.Fatal("latest policy bypassed a failed original prerequisite", err)
	}
}

func TestWAPLatestLayoutVSRetainsLanguageAndManagerChecks(t *testing.T) {
	for _, show := range []string{"0", "1", "2", "3", "4", ""} {
		for _, manager := range []bool{false, true} {
			t.Run(show+map[bool]string{false: "/member", true: "/manager"}[manager], func(t *testing.T) {
				txt := legacy.TextFromString
				w := &WAPWMLContext{ShowLink: txt(show), Ver: txt("5"), Lang: txt("0"), ManagerLevel: txt("02"), URL: txt("wapindex.aspx?siteid=1000"), HTTPStart: txt("/"), SID: txt("token-5-0-0-iPhone6-320"), SID1: txt("token"), CS: txt("0"), MyUA: txt("iPhone6"), Width: txt("320"), SiteID: txt("1000")}
				checks := 0
				out, err := GetWAPVS(w, WAPVSSteps{LatestLayoutOnly: true, IndexOf: func(legacy.Text, legacy.Text) (int, error) {
					checks++
					if manager {
						return 1, nil
					}
					return -1, nil
				}})
				if err != nil || checks != 1 || strings.Contains(out.String(), "skin.aspx") || strings.Contains(out.String(), "lang.aspx") || strings.Contains(out.String(), "token-1-") || strings.Contains(out.String(), "token-2-") || strings.Contains(out.String(), "token-3-") {
					t.Fatal("retired choices remain or manager check changed", out, checks, err)
				}
				if strings.Contains(out.String(), "admin/loginwap.aspx") != manager {
					t.Fatal("manager link permission changed", out)
				}
				if strings.Contains(out.String(), "lang.html") != (show == "1" || show == "3" || show == "") {
					t.Fatal("language selection changed", out)
				}
			})
		}
	}
}
