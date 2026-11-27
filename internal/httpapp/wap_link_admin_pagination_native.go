package httpapp

import (
	"html"
	"net/url"
	"strings"

	"kelin-go/internal/legacy"
)

type nativeLinkPageLink func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)

// The existing page builder supplies display-escaped URLs. Strip private
// fields before either pager renders anchors or hidden jump-page inputs.
func nativeLinkAdminPagination(path string, build nativeLinkPageLink) nativeLinkPageLink {
	return func(ver, lang legacy.Text, total, size, page int64, value legacy.Text) (legacy.Text, error) {
		if build == nil || (path != nativeWAPLinkAdminList00Path && path != nativeWAPLinkAdminListPath) {
			return nil, errWAPLinkAdminList00Denied
		}
		raw, err := url.Parse(html.UnescapeString(value.String()))
		if err != nil || raw.Scheme != "" || raw.Host != "" || raw.Fragment != "" || raw.Path != path {
			return nil, errWAPLinkAdminList00Denied
		}
		query, err := url.ParseQuery(raw.RawQuery)
		if err != nil {
			return nil, errWAPLinkAdminList00Denied
		}
		for key := range query {
			if strings.EqualFold(key, "csrf") || strings.EqualFold(key, "needpassword") ||
				(ver.String() != "1" && strings.EqualFold(key, "sid")) {
				query.Del(key)
			}
		}
		raw.RawQuery = query.Encode()
		return build(ver, lang, total, size, page, legacy.TextFromString(html.EscapeString(raw.String())))
	}
}
