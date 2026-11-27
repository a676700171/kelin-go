package legacy

import "testing"

func TestQueryStringTextSystemWeb(t *testing.T) {
	// Independently read from .NET Framework System.Web.HttpUtility on 2026-11-01.
	for _, c := range []struct{ input, want string }{
		{"", ""},
		{"A=1&a=2&B=3&A=4", "A=1&A=2&A=4&B=3"},
		{"x=%u4e2d%u6587+y&foo&foo=bar", "x=%u4e2d%u6587+y&foo&foo=bar"},
		{"&&=&&", "&&&&="},
		{"x=%2f%21%27%7e", "x=%2f!%27%7e"},
		{"x=1&&x=2&foo", "x=1&x=2&&foo"},
	} {
		got, err := ParseQueryStringText(c.input, "utf-8")
		if err != nil || got.String() != c.want {
			t.Fatalf("%q: got %q, %v; want %q", c.input, got.String(), err, c.want)
		}
	}
}
