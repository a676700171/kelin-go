package frontend

import (
	"errors"
	"net/url"
	"strings"
)

var ErrNonNativeURL = errors.New("frontend URL must be a local dynamic HTML page")

// NativePageURL validates navigation, not arbitrary database text or assets.
func NativePageURL(value string) (string, error) {
	if strings.ContainsAny(value, "\\\r\n\t") || strings.HasPrefix(value, "//") {
		return "", ErrNonNativeURL
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" ||
		!strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return "", ErrNonNativeURL
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." || strings.ContainsAny(part, "\\\r\n\t") {
			return "", ErrNonNativeURL
		}
	}
	if u.Path != "/" && !strings.HasSuffix(strings.ToLower(u.Path), ".html") {
		return "", ErrNonNativeURL
	}
	return u.String(), nil
}

func pageURL(path string, page PageContext, class bool) string {
	values := url.Values{"siteid": {page.SiteID}, "sid": {page.SID}}
	if class {
		values.Set("classid", page.ClassID)
	}
	return path + "?" + values.Encode()
}

func stylesheetURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "" && u.Host == "" && u.User == nil && u.Opaque == "" &&
		strings.HasPrefix(u.Path, "/") && !strings.HasPrefix(u.Path, "//") &&
		strings.HasSuffix(strings.ToLower(u.Path), ".css") && !strings.ContainsAny(value, "\\\r\n\t")
}
