package frontend

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

// A nested return URL is a typed list query, not an opaque navigation string.
// Only its search key is data: all other targets still use the normal checker.
func bookViewReturnURL(value, siteID string) bool {
	native, err := NativePageURL(value)
	if err != nil {
		return false
	}
	u, err := url.Parse(native)
	if err != nil || u.Path != BookListPath || u.Fragment != "" {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || query.Get("siteid") == "" || query.Get("siteid") != siteID {
		return false
	}
	allowed := map[string]bool{"siteid": true, "classid": true, "page": true, "getTotal": true, "action": true, "type": true, "key": true, "stype": true, "stypelink": true}
	for key, values := range query {
		if !allowed[key] || len(values) != 1 || !utf8.ValidString(values[0]) || strings.ContainsAny(values[0], "\x00\r\n\t") {
			return false
		}
	}
	if action := query.Get("action"); action != "" && action != "class" && action != "search" && action != "new" {
		return false
	}
	return !layoutURLHasLegacyTarget(native)
}
