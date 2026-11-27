package auth

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookViewChargeFrameworkDecimalFixed2(t *testing.T) {
	// Windows PowerShell 5 / CLR 4.0.30319.42000, zh-CN, Decimal.ToString("f2").
	// Framework uses midpoint-away rounding and suppresses rounded negative zero.
	cases := [][2]string{
		{"0", "0.00"}, {"1.005", "1.01"}, {"1.015", "1.02"},
		{"-1.005", "-1.01"}, {"-0.005", "-0.01"}, {"-0.004", "0.00"},
		{"0.0049", "0.00"}, {"0.0050", "0.01"},
		{"79228162514264337593543950335", "79228162514264337593543950335.00"},
		{"-79228162514264337593543950335", "-79228162514264337593543950335.00"},
		{"0.0000000000000000000000000001", "0.00"},
		{"123456789012345678901234567.89", "123456789012345678901234567.89"},
	}
	r := &wapBookViewChargeRun{}
	for _, c := range cases {
		value, err := legacy.ParseDecimal(c[0])
		if err != nil {
			t.Fatal(err)
		}
		if got := r.fixed2(value).String(); got != c[1] {
			t.Errorf("%s: got %s, want Framework %s", c[0], got, c[1])
		}
	}
}

func TestWAPBookViewChargeRawTextEquality(t *testing.T) {
	if wapBookViewChargeEqual(nil, legacy.Text{}) || !wapBookViewChargeEqual(nil, nil) {
		t.Fatal("CLR null and empty string equality changed")
	}
	if wapBookViewChargeEqual(legacy.Text{0xd800}, legacy.Text{0xd801}) ||
		!wapBookViewChargeEqual(legacy.Text{0xd800}, legacy.Text{0xd800}) {
		t.Fatal("lone UTF-16 surrogates were decoded before equality")
	}
}
