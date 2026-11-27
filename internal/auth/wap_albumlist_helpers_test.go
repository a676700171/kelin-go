package auth

import (
	"errors"
	"math"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE-derived from reference WapTool.cs:1098-1117 and 5468-5500;
// these assertions are not a native CLR execution receipt.
func TestWAPAlbumListReferenceIsNumericSource(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name  string
		value legacy.Text
		want  bool
	}{
		{"null", nil, false},
		{"empty", legacy.Text{}, false},
		{"whitespace", x(" \t\r\n"), false},
		{"zero", x("0"), true},
		{"plus_zero", x("+0"), true},
		{"leading_zero", x("00020"), true},
		{"ascii_whitespace", x("\t +20\r\n"), true},
		{"maximum", x("9223372036854775807"), true},
		{"overflow", x("9223372036854775808"), false},
		{"minus_zero", x("-0"), false},
		{"minus_one", x("-1"), false},
		{"minus_after_trim", x("\t -20 \r"), false},
		{"minimum", x("-9223372036854775808"), false},
		{"non_ascii_space_positive", x("\u00a020"), false},
		{"non_ascii_space_negative", x("\u3000-0"), false},
		{"fullwidth_digits", x("\uff12\uff10"), false},
		{"decimal", x("1.0"), false},
		{"exponent", x("1e2"), false},
		{"separator", x("1,000"), false},
		{"underscore", x("1_0"), false},
		{"sign_only", x("+"), false},
		{"nul_suffix", x("20 \x00\x00"), true},
		{"nul_then_space", x("20\x00 "), false},
		{"lone_surrogate", legacy.Text{0xd800}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.value)
			got, err := WAPAlbumListReferenceIsNumeric(tc.value)
			if err != nil || got != tc.want {
				t.Fatalf("numeric=%v error=%v want=%v", got, err, tc.want)
			}
			if !slices.Equal(tc.value, before) || (tc.value == nil) != (before == nil) {
				t.Fatal("numeric input mutated")
			}
		})
	}
}

func albumListHelperSourceTOP(wml bool, next, previous string, url legacy.Text) legacy.Text {
	x := legacy.TextFromString
	out := legacy.Text{}
	if !wml {
		out = append(out, x(`<div class="btBox"><div class="bt2">`)...)
	}
	out = append(out, x(`<a href="`)...)
	out = append(out, url...)
	out = append(out, x(`&amp;page=`+next+`">`+"\u4e0b\u4e00\u9875"+`</a> <a href="`)...)
	out = append(out, url...)
	out = append(out, x(`&amp;page=`+previous+`">`+"\u4e0a\u4e00\u9875"+`</a> `)...)
	if wml {
		return append(out, x("<br/>")...)
	}
	return append(out, x("</div></div>")...)
}

func TestWAPAlbumListReferencePageLinkTOPSourceShapes(t *testing.T) {
	x := legacy.TextFromString
	for _, version := range []struct {
		name string
		text legacy.Text
		wml  bool
	}{
		{"null", nil, false},
		{"empty", legacy.Text{}, false},
		{"wml", x("1"), true},
		{"html", x("2"), false},
		{"html3", x("3"), false},
		{"untrimmed", x(" 1 "), false},
		{"leading_zero", x("01"), false},
		{"surrogate", legacy.Text{0xd800}, false},
	} {
		for _, tc := range []struct {
			name              string
			total, size, page int64
			next, previous    string
		}{
			{"first", 41, 10, 1, "2", "0"},
			{"last", 41, 10, 5, "6", "4"},
			{"above_last", 41, 10, 99, "6", "4"},
			{"below_first", 41, 10, math.MinInt64, "2", "0"},
			{"negative_parameters", -41, -10, 2, "3", "1"},
			{"unchecked_next", math.MaxInt64, 1, math.MaxInt64, "-9223372036854775808", "9223372036854775806"},
		} {
			t.Run(version.name+"/"+tc.name, func(t *testing.T) {
				url := append(x(`/album/albumlist.aspx?key='"&amp;x=`), 0xd800, 0, 0xdc00)
				before := slices.Clone(url)
				want := albumListHelperSourceTOP(version.wml, tc.next, tc.previous, url)
				got, err := WAPAlbumListReferencePageLinkTOP(version.text, legacy.Text{0xd800}, tc.total, tc.size, tc.page, url)
				if err != nil || got == nil || !slices.Equal(got, want) {
					t.Fatalf("TOP UTF16=%v error=%v want=%v", got, err, want)
				}
				if !slices.Equal(url, before) {
					t.Fatal("TOP URL mutated")
				}
			})
		}
	}
	for _, url := range []legacy.Text{nil, legacy.Text{}} {
		got, err := WAPAlbumListReferencePageLinkTOP(nil, nil, 11, 10, 1, url)
		want := albumListHelperSourceTOP(false, "2", "0", url)
		if err != nil || got == nil || !slices.Equal(got, want) {
			t.Fatal("null URL must concatenate as empty", got, err)
		}
	}
}

func TestWAPAlbumListReferencePageLinkTOPArithmeticAndSuppression(t *testing.T) {
	for _, tc := range []struct {
		name              string
		total, size, page int64
		kind              string
	}{
		{"zero_pages", 0, 10, 1, ""},
		{"partial_one_page", 1, 10, 1, ""},
		{"full_one_page", 10, 10, 99, ""},
		{"negative_count", -41, 10, 1, ""},
		{"negative_size", 41, -10, 1, ""},
		{"zero_over_zero", 0, 0, 1, "System.DivideByZeroException"},
		{"negative_over_zero", -1, 0, 1, "System.DivideByZeroException"},
		{"positive_over_zero", 1, 0, 1, "System.DivideByZeroException"},
		{"division_overflow", math.MinInt64, -1, 1, "System.OverflowException"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := WAPAlbumListReferencePageLinkTOP(nil, nil, tc.total, tc.size, tc.page, nil)
			if tc.kind == "" {
				if err != nil || got == nil || len(got) != 0 {
					t.Fatal("suppressed TOP must be non-null empty", got, err)
				}
				return
			}
			var arithmetic *WAPPaginationArithmeticError
			if got != nil || !errors.As(err, &arithmetic) || arithmetic.CLRType() != tc.kind {
				t.Fatal("arithmetic must fail before result suppression", got, err)
			}
		})
	}
}

func TestWAPAlbumListReferenceHelpersKeepFirstPackage(t *testing.T) {
	x := legacy.TextFromString
	oldNumeric, oldErr := legacy.CLRIsNumericZhCN(x("-0"))
	newNumeric, newErr := WAPAlbumListReferenceIsNumeric(x("-0"))
	if oldErr != nil || newErr != nil || !oldNumeric || newNumeric {
		t.Fatal("first/reference numeric policies were merged")
	}
	oldTOP, oldErr := WAPGetPageLinkShowTOP(x("2"), nil, 10, 10, 1, nil)
	newTOP, newErr := WAPAlbumListReferencePageLinkTOP(x("2"), nil, 10, 10, 1, nil)
	if oldErr != nil || newErr != nil || !slices.Equal(oldTOP, x(`<div class="showpage"></div>`)) || newTOP == nil || len(newTOP) != 0 {
		t.Fatal("first/reference one-page outputs were merged", oldTOP, newTOP, oldErr, newErr)
	}
}
