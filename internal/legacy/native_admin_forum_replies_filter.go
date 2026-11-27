package legacy

import "strings"

// Latest ZIP BasePage.ToHtm is not the old InputFilter.Admin (which doubles
// dollars) or PageWap.ToHtm (which uses right quotation marks and site filters).
func NativeAdminForumRepliesToHtm(value Text, klIn string) (Text, error) {
	if len(value) == 0 {
		return Text{}, nil
	}
	value = append(Text{}, value...)
	for _, pair := range [][2]string{{"&", "&amp;"}, {"\"", "\u201c"}, {"'", "\u2018"}, {"<", "&lt;"}, {">", "&gt;"}, {"\r\n", "[br]"}} {
		value = value.Replace(pair[0], pair[1])
	}
	if klIn == "" {
		return value, nil
	}
	return applyPatterns(value, strings.Split(klIn, "|"), false)
}
