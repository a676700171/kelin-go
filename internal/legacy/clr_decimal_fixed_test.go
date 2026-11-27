package legacy

import "testing"

func TestWAPMyFileDecimalFixed2Framework(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"1.005", "1.01"}, {"-1.005", "-1.01"}, {"0.004", "0.00"}, {"-0.004", "0.00"},
		{"12.345", "12.35"}, {"79228162514264337593543950335", "79228162514264337593543950335.00"}, {"0", "0.00"},
	} {
		v, err := ParseDecimal(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		out, err := FormatCLRDecimalFixed2ZhCN(v)
		if err != nil || out.String() != tc.want {
			t.Fatal(tc, out, err)
		}
	}
}
