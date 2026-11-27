package auth

import "testing"

func TestNativeWaBaoNumericKeepsOriginalLeadingMinusAndInt64Parse(t *testing.T) {
	for _, value := range []string{"0", "25", "10", "+25", " \t25\r\n", "9223372036854775807"} {
		if !WaBaoNumeric(value) {
			t.Fatalf("original integer rejected: %q", value)
		}
	}
	for _, value := range []string{"", " ", "-0", "-25", " \t-0\r\n", "25.5", "1e1", "9223372036854775808"} {
		if WaBaoNumeric(value) {
			t.Fatalf("original IsNumeric rejection lost: %q", value)
		}
	}
}
