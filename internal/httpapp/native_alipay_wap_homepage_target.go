package httpapp

import (
	"net/url"
	"strings"

	"kelin-go/internal/frontend"
)

// This recognizes a stored original link, not an ASPX request handler or an
// unconditional capability. The main registrar must still own the HTML family.
func NativeAlipayWAPHomepageModulePath(value string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || strings.ContainsAny(value, "\\\r\n\x00") {
		return "", false
	}
	switch strings.ToLower(strings.TrimPrefix(u.Path, "/")) {
	case "chinabank_wap/alipay_wap_web.aspx", "chinabank_wap/alipay_wap_web.html":
		return frontend.NativeAlipayWAPEntryPath, true
	}
	return "", false
}
