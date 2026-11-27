package legacy

import (
	"errors"
	"slices"
	"testing"
)

func TestCLRRuleCompositeFormatCapturedVocabulary(t *testing.T) {
	// The complete native toTimeInfo template fixture also exercises these
	// expressions inside the original Format call and catch boundary.
	for _, c := range []struct {
		format string
		value  int32
		want   string
	}{
		{"{{{0:D}}}", 1, "{D}"}, {"{0:D}}}", 1, "D}"},
		{"{0:X8}", -1, "FFFFFFFF"}, {"{0:D4}", -1, "-0001"},
		{"{0:N2}", -2147483648, "-2,147,483,648.00"},
		{"{0:C2}", -2147483648, "\u00a5-2,147,483,648.00"},
		{"{0:F2}", 11, "11.00"}, {"{0:E2}", 11, "1.10E+001"},
		{"{0:G3}", -2147483648, "-2.15E+09"}, {"{0:P1}", 11, "1,100.0%"},
		{"{0:0000.00}", 11, "0011.00"}, {"{0:#,##0.00}", -2147483648, "-2,147,483,648.00"},
		{"{0:0.0%}", 11, "1100.0%"}, {"{0:zero;neg;zero}", -1, "neg"},
		{"{0, 5}", 1, "    1"}, {"{0,-5}", 1, "1    "},
	} {
		t.Run(c.format, func(t *testing.T) {
			got, err := FormatCLRRuleCompositeZhCN(TextFromString(c.format), []any{c.value})
			if err != nil || !slices.Equal(got, TextFromString(c.want)) {
				t.Fatalf("got %v %v, want %v", got, err, TextFromString(c.want))
			}
		})
	}
}

func TestCLRRuleCompositeFormatBoundaryAndPending(t *testing.T) {
	for _, format := range []string{"{", "}", "{0:Q}", "{1}", "{0,+5}", "{0,10000000}", "{0:{bad}"} {
		if _, err := FormatCLRRuleCompositeZhCN(TextFromString(format), []any{int32(1)}); !errors.Is(err, ErrCLRFormat) {
			t.Fatalf("%q format error: %v", format, err)
		}
	}
	raw := Text{0xd800, '{', '}', 0xdc00}
	got, err := FormatCLRRuleCompositeZhCN(TextFromString("[{0:ignored}]"), []any{raw})
	if err != nil || !slices.Equal(got, append(append(Text{'['}, raw...), ']')) {
		t.Fatalf("String formatting reinterpreted UTF16: %v %v", got, err)
	}
	for _, format := range []Text{nil, TextFromString("ok")} {
		_, err := FormatCLRRuleCompositeZhCN(format, nil)
		var native *CLRRuleFormatError
		if !errors.As(err, &native) || native.CLRType() != "System.ArgumentNullException" {
			t.Fatalf("null argument: %v", err)
		}
	}
	if _, err := FormatCLRRuleCompositeZhCN(TextFromString("{0:0.00E+00}"), []any{int32(1)}); !errors.Is(err, ErrCLRRuleFormatPending) {
		t.Fatalf("Unimplemented custom exponent must not become an original format error: %v", err)
	}
}
