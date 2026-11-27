package auth

import "kelin-go/internal/legacy"

// PrepareWAPBackURL follows WapLogin.Page_Load, not GetRequestValue: query
// wins, then form, and a missing form value is not the explicit empty string.
func PrepareWAPBackURL(values legacy.RequestValues, siteID legacy.Text) (legacy.Text, error) {
	value := values.Query.Get("backurl")
	if len(value) == 0 {
		value = values.Form.Get("backurl")
	}
	if value != nil && len(value) == 0 {
		value = legacy.TextFromString("wapindex.aspx?siteid=" + siteID.String())
	}
	// Request parsing already decoded once using ContentEncoding. The original
	// HttpUtility.UrlDecode(string) decodes again, always with UTF-8 here.
	decoded, err := legacy.URLDecode([]byte(value.String()), "utf-8")
	if err != nil {
		return nil, err
	}
	// Preserve URLtoWAP's placeholder collision and replacement order.
	return decoded.Replace("&amp;", "\uff3e").Replace("&", "\uff3e").Replace("\uff3e", "&amp;"), nil
}
