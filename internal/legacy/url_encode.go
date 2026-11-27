package legacy

import "strings"

// URLEncode follows HttpUtility.UrlEncode's UTF-8 bytes, safe characters,
// spaces and lowercase percent escapes (not net/url.QueryEscape).
func URLEncode(value Text) string {
	const hex = "0123456789abcdef"
	var b strings.Builder
	for _, c := range []byte(value.String()) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', strings.ContainsRune("!()*-._", rune(c)):
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}
