package legacy

import "testing"

func TestHttpUtilityURLEncode(t *testing.T) {
	// Captured from .NET Framework System.Web.HttpUtility, not Go's encoder.
	var ascii Text
	for i := uint16(0); i < 128; i++ {
		ascii = append(ascii, i)
	}
	for _, c := range []struct {
		input Text
		want  string
	}{
		{ascii, "%00%01%02%03%04%05%06%07%08%09%0a%0b%0c%0d%0e%0f%10%11%12%13%14%15%16%17%18%19%1a%1b%1c%1d%1e%1f+!%22%23%24%25%26%27()*%2b%2c-.%2f0123456789%3a%3b%3c%3d%3e%3f%40ABCDEFGHIJKLMNOPQRSTUVWXYZ%5b%5c%5d%5e_%60abcdefghijklmnopqrstuvwxyz%7b%7c%7d%7e%7f"},
		{TextFromString("admin/addclasswap.aspx?siteid=1000&amp;classid=0"), "admin%2faddclasswap.aspx%3fsiteid%3d1000%26amp%3bclassid%3d0"},
		{TextFromString("中文😀"), "%e4%b8%ad%e6%96%87%f0%9f%98%80"},
		{TextFromString("a b+!'()*-._~"), "a+b%2b!%27()*-._%7e"},
		{TextFromString("1000|2_-1"), "1000%7c2_-1"},
		{Text{0xd800}, "%ef%bf%bd"},
		{nil, ""},
	} {
		if got := URLEncode(c.input); got != c.want {
			t.Fatalf("HttpUtility.UrlEncode(%q) = %q, want %q", c.input.String(), got, c.want)
		}
	}
}
