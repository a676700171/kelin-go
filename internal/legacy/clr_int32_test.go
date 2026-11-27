package legacy

import (
	"errors"
	"slices"
	"testing"
)

func TestCLRInt32RawGrammarAndSignedBoundaries(t *testing.T) {
	for _, c := range []struct {
		text string
		want int32
	}{
		{"0", 0}, {"-0", 0}, {"+00042", 42}, {"2147483647", 2147483647},
		{"-2147483648", -2147483648}, {" \t\r\n+2147483647 \v\f\x00\x00", 2147483647},
		{"0000000000000000000000000000001", 1}, {"42\x00", 42},
	} {
		t.Run(c.text, func(t *testing.T) {
			input := TextFromString(c.text)
			before := slices.Clone(input)
			got, err := ParseCLRInt32(input)
			if err != nil || got != c.want || !slices.Equal(input, before) {
				t.Fatalf("got=%d err=%v want=%d input changed=%v", got, err, c.want, !slices.Equal(input, before))
			}
		})
	}
}

func TestCLRInt32PreservesFormatBeforeOverflow(t *testing.T) {
	for _, value := range []Text{
		{}, TextFromString(" "), TextFromString("+ 1"), TextFromString("2147483648x"),
		TextFromString("999999999999999999999999999x"), TextFromString("1\x00 "),
		TextFromString("1,000"), TextFromString("1.0"), TextFromString("1e2"),
		{'0', 0xA0}, {0xFF11}, {0xD800},
	} {
		got, err := ParseCLRInt32(value)
		if got != 0 || !errors.Is(err, ErrCLRFormat) {
			t.Fatalf("raw=%v got=%d err=%v", []uint16(value), got, err)
		}
	}
}

func TestCLRInt32RejectsOverflowWithoutWrapping(t *testing.T) {
	for _, value := range []string{
		"2147483648", "-2147483649", "+4294967296", "9223372036854775807",
		"-9223372036854775808", "9223372036854775808", "-9223372036854775809",
		"999999999999999999999999999999999999999999",
	} {
		got, err := ParseCLRInt32(TextFromString(value))
		if got != 0 || !errors.Is(err, ErrCLROverflow) {
			t.Fatalf("value=%s got=%d err=%v", value, got, err)
		}
	}
}

func TestCLRInt32DistinguishesNullFromEmpty(t *testing.T) {
	if got, err := ParseCLRInt32(nil); got != 0 || !errors.Is(err, ErrCLRInt32ArgumentNull) {
		t.Fatalf("null got=%d err=%v", got, err)
	}
	if got, err := ParseCLRInt32(Text{}); got != 0 || !errors.Is(err, ErrCLRFormat) || errors.Is(err, ErrCLRInt32ArgumentNull) {
		t.Fatalf("empty got=%d err=%v", got, err)
	}
}
