package auth

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeDisplayText(value string) legacy.Text { return legacy.TextFromString(value) }

// These fixtures verify business branches, not general culture equivalence.
func nativeDisplayPolicy(values map[string]string, calls *[]string) NativeMemberDisplayPolicy {
	return NativeMemberDisplayPolicy{
		Config: func(key string) (legacy.Text, error) {
			if calls != nil {
				*calls = append(*calls, key)
			}
			return nativeDisplayText(values[key]), nil
		},
		IndexOf: func(haystack, needle legacy.Text) (int, error) {
			return strings.Index(haystack.String(), needle.String()), nil
		},
	}
}

func TestNativeMemberVersionAutoLatestTiers(t *testing.T) {
	keys := []string{"KL_GoVersion0", "KL_GoVersion1", "KL_GoVersion4", "KL_GoVersion3", "KL_GoVersion2"}
	versions := []string{"2", "2", "4", "3", "2"}
	for hit, key := range keys {
		t.Run(key, func(t *testing.T) {
			var calls []string
			values := map[string]string{key: " | mobile | "}
			got, err := GetNativeMemberVersionAuto(nativeDisplayText("MOBILE UA"), nativeDisplayPolicy(values, &calls))
			if err != nil || got.String() != versions[hit] || !reflect.DeepEqual(calls, keys[:hit+1]) {
				t.Fatalf("version=%q err=%v calls=%v", got.String(), err, calls)
			}
		})
	}
	var calls []string
	got, err := GetNativeMemberVersionAuto(nativeDisplayText("desktop"), nativeDisplayPolicy(nil, &calls))
	if err != nil || got.String() != "2" || !reflect.DeepEqual(calls, keys) {
		t.Fatalf("fallback=%q err=%v calls=%v", got.String(), err, calls)
	}
}

func TestNativeMemberVersionAutoPrecedenceAndTokenRules(t *testing.T) {
	for _, tc := range []struct {
		name, first, fourth, ua, want string
	}{
		{"first-before-fourth", "phone", "phone", "PHONE", "2"},
		{"trim-token", " | \t phone \r | ", "", "PHONE", "2"},
		{"UA-not-trimmed-away", "   ", "phone", " PHONE ", "4"},
		{"token-substring", "hon", "phone", "PHONE", "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := GetNativeMemberVersionAuto(nativeDisplayText(tc.ua), nativeDisplayPolicy(map[string]string{
				"KL_GoVersion0": tc.first, "KL_GoVersion4": tc.fourth,
			}, nil))
			if err != nil || got.String() != tc.want {
				t.Fatalf("got=%q err=%v want=%q", got.String(), err, tc.want)
			}
		})
	}
}

func TestNativeMemberVersionAutoReachedDependencies(t *testing.T) {
	for _, ua := range []legacy.Text{nil, legacy.Text{}} {
		got, err := GetNativeMemberVersionAuto(ua, NativeMemberDisplayPolicy{})
		if err != nil || got.String() != "2" {
			t.Fatalf("empty UA=%q err=%v", got.String(), err)
		}
	}
	ua := nativeDisplayText("phone")
	if _, err := GetNativeMemberVersionAuto(ua, NativeMemberDisplayPolicy{}); !errors.Is(err, ErrNativeMemberDisplayDependencies) {
		t.Fatalf("missing config err=%v", err)
	}
	blank := NativeMemberDisplayPolicy{Config: func(string) (legacy.Text, error) { return nativeDisplayText(" | \t | "), nil }}
	if got, err := GetNativeMemberVersionAuto(ua, blank); err != nil || got.String() != "2" {
		t.Fatalf("blank tiers need no matcher: %q err=%v", got.String(), err)
	}
	blank.Config = func(string) (legacy.Text, error) { return nativeDisplayText("phone"), nil }
	if _, err := GetNativeMemberVersionAuto(ua, blank); !errors.Is(err, ErrNativeMemberDisplayDependencies) {
		t.Fatalf("reached matcher err=%v", err)
	}
	want := errors.New("configuration read failed")
	blank.Config = func(string) (legacy.Text, error) { return nil, want }
	if _, err := GetNativeMemberVersionAuto(ua, blank); !errors.Is(err, want) {
		t.Fatalf("config error lost: %v", err)
	}
	blank.Config = func(string) (legacy.Text, error) { return nil, nil }
	if _, err := GetNativeMemberVersionAuto(ua, blank); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatalf("nil config err=%v", err)
	}
	blank.Config = func(string) (legacy.Text, error) { return nativeDisplayText("phone"), nil }
	blank.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, want }
	if _, err := GetNativeMemberVersionAuto(ua, blank); !errors.Is(err, want) {
		t.Fatalf("matcher error lost: %v", err)
	}
}

func TestNativeMemberDisplaySiteDefaultsAndVersionUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name, version, ver, lang, width, wantVer, wantLang, wantWidth, wantMoney string
	}{
		{"site-default", "3|1|240", "", "", "", "3", "1", "240", "\u7a4d\u5206"},
		{"incoming-wins", "3|1|240", "4", "2", "320", "4", "2", "320", "Integral"},
		{"site-ver1-upgrade", "1|0|240", "", "", "", "2", "0", "240", "\u79ef\u5206"},
		{"incoming-ver1-upgrade", "4|0|240", "1", "", "", "2", "0", "240", "\u79ef\u5206"},
		{"empty-site-fields", "", "", "", "", "2", "0", "0", "\u79ef\u5206"},
		{"incoming-zero-auto", "4|0|240", "0", "", "", "2", "0", "240", "\u79ef\u5206"},
		{"invalid-width", "3|0|bad", "", "", "", "3", "0", "0", "\u79ef\u5206"},
		{"negative-width", "3|0|-20", "", "", "", "3", "0", "0", "\u79ef\u5206"},
		{"negative-zero-width", "3|0|-0", "", "", "", "3", "0", "0", "\u79ef\u5206"},
		{"overflow-width", "3|0|9223372036854775808", "", "", "", "3", "0", "0", "\u79ef\u5206"},
		{"preserve-width-text", "3|0| 00240 ", "", "", "", "3", "0", " 00240 ", "\u79ef\u5206"},
		{"lang-not-normalized", "3|bad|240", "", "", "", "3", "bad", "240", "Integral"},
		{"nonliteral-version", " 1 |0|240", "", "", "", " 1 ", "0", "240", "\u79ef\u5206"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := &SiteInfo{Version: tc.version}
			before := *site
			got, err := ResolveNativeMemberDisplay(NativeMemberDisplayInput{
				Site: site, Ver: nativeDisplayText(tc.ver), Lang: nativeDisplayText(tc.lang), Width: nativeDisplayText(tc.width),
			}, NativeMemberDisplayPolicy{})
			if err != nil || got.Ver.String() != tc.wantVer || got.Lang.String() != tc.wantLang ||
				got.Width.String() != tc.wantWidth || got.MoneyName.String() != tc.wantMoney || *site != before {
				t.Fatalf("display=%#v err=%v site-mutated=%v", got, err, *site != before)
			}
		})
	}
}

func TestNativeMemberDisplayAutoUAAndNoSite(t *testing.T) {
	input := NativeMemberDisplayInput{Site: &SiteInfo{Version: "0|2|320"}, UA: nativeDisplayText("phone")}
	got, err := ResolveNativeMemberDisplay(input, nativeDisplayPolicy(map[string]string{"KL_GoVersion4": "phone"}, nil))
	if err != nil || got.Ver.String() != "4" || got.Lang.String() != "2" || got.Width.String() != "320" {
		t.Fatalf("site auto=%#v err=%v", got, err)
	}
	input.Site = nil
	input.Ver, input.Lang, input.Width = nativeDisplayText("1"), nativeDisplayText("bad"), nativeDisplayText("bad")
	got, err = ResolveNativeMemberDisplay(input, NativeMemberDisplayPolicy{})
	if err != nil || got.Ver.String() != "2" || got.Lang.String() != "bad" || got.Width.String() != "bad" || got.MoneyName != nil {
		t.Fatalf("site-only defaults leaked=%#v err=%v", got, err)
	}
	input.Ver = nativeDisplayText("0")
	if _, err := ResolveNativeMemberDisplay(input, NativeMemberDisplayPolicy{}); !errors.Is(err, ErrNativeMemberDisplayDependencies) {
		t.Fatalf("display auto failure err=%v", err)
	}
}

func TestNativeMemberDisplayDoesNotAliasInput(t *testing.T) {
	input := NativeMemberDisplayInput{Ver: nativeDisplayText("4"), Lang: nativeDisplayText("2"), Width: nativeDisplayText("240")}
	ver, lang, width := slices.Clone(input.Ver), slices.Clone(input.Lang), slices.Clone(input.Width)
	got, err := ResolveNativeMemberDisplay(input, NativeMemberDisplayPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	got.Ver[0], got.Lang[0], got.Width[0] = 'x', 'x', 'x'
	if !slices.Equal(input.Ver, ver) || !slices.Equal(input.Lang, lang) || !slices.Equal(input.Width, width) {
		t.Fatal("output aliases incoming display fields")
	}
}

func TestNativeMemberMoneyNameDefaultsAndConfiguredName(t *testing.T) {
	for _, tc := range []struct{ lang, want string }{
		{"0", "\u79ef\u5206"}, {"1", "\u7a4d\u5206"}, {"2", "Integral"},
		{"", "Integral"}, {"bad", "Integral"}, {"3", "Integral"}, {"-1", "Integral"},
		{" 1 ", "\u7a4d\u5206"}, {"+0", "\u79ef\u5206"}, {"-0", "\u79ef\u5206"},
		{"9223372036854775808", "Integral"},
	} {
		for _, missing := range []legacy.Text{nil, legacy.Text{}} {
			if got := NativeMemberMoneyName(missing, nativeDisplayText(tc.lang)); got.String() != tc.want {
				t.Fatalf("lang=%q got=%q want=%q", tc.lang, got.String(), tc.want)
			}
		}
	}
	name := nativeDisplayText(" ")
	got := NativeMemberMoneyName(name, nil)
	if got.String() != " " {
		t.Fatalf("configured whitespace changed: %q", got.String())
	}
	got[0] = 'x'
	if name.String() != " " {
		t.Fatal("money name output aliases input")
	}
}

func TestNativeMemberIPToNumberLatestTransform(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int64
	}{
		{"", 0}, {"192.0.2.1", 100200300400}, {"12", 120}, {"123", 123}, {"1234", 123},
		{"1.12.123.1234", 100120123123}, {".", 0}, {"abc", 0}, {"-1", 0}, {"-0", 0},
		{"+1", 10}, {"1.abc", 0}, {"999.999.999.999.999.999.999", 0},
		{"192.0.2.5", 0}, {"1..2", 100000200},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := NativeMemberIPToNumber(nativeDisplayText(tc.input))
			if err != nil || got != tc.want {
				t.Fatalf("got=%d err=%v want=%d", got, err, tc.want)
			}
		})
	}
	if got, err := NativeMemberIPToNumber(nil); err != nil || got != 0 {
		t.Fatalf("nil IP=%d err=%v", got, err)
	}
}

func TestNativeMemberIPToNumberFeedsActualRangeRule(t *testing.T) {
	for _, tc := range []struct {
		ip, ranges string
		want       bool
	}{
		{"abc", "abc-abc", true}, {"-1", "0-0", true},
		{"999.999.999.999.999.999.999", "0-0", true},
		{"192.0.2.1", "192.0.2.1-192.0.2.1", true}, {"192.0.2.1", "0-0", false},
	} {
		access := WAPMobileAccess{IPNumber: NativeMemberIPToNumber,
			Config: func(key string) (legacy.Text, error) {
				if key != "KL_Allow_IP" {
					t.Fatalf("unexpected key %q", key)
				}
				return nativeDisplayText(tc.ranges), nil
			},
		}
		got, err := access.AllowIP(nativeDisplayText(tc.ip))
		if err != nil || got != tc.want {
			t.Fatalf("ip=%q ranges=%q got=%v err=%v", tc.ip, tc.ranges, got, err)
		}
	}
}
