package repository

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeMemberProfileLatestNumericMinusAndIntegerCatch(t *testing.T) {
	for _, test := range []struct {
		value string
		want  bool
	}{
		{"", false}, {" ", false}, {"1.5", false}, {"9223372036854775808", false},
		{"-1", false}, {"-0", false}, {"  -0  ", false}, {"\u00a0-1", false},
		{"0", true}, {"+0", true}, {"+1", true}, {" 1 ", true}, {"9223372036854775807", true},
	} {
		t.Run(test.value, func(t *testing.T) {
			if got := NativeMemberProfileIsNumeric(legacy.TextFromString(test.value)); got != test.want {
				t.Fatalf("latest IsNumeric(%q) = %v, want %v", test.value, got, test.want)
			}
		})
	}
	if NativeMemberProfileIsNumeric(nil) || NativeMemberProfileIsNumeric(legacy.Text{0xD800}) {
		t.Fatal("null or malformed UTF16 became numeric")
	}
}
