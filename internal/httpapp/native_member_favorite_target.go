package httpapp

import (
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

// Bookmark destinations are not social return controls. Keep their native
// page and query instead of applying the friend/favorite-management allowlist.
func nativeFavoriteTargetURL(source string, base frontend.MemberSocialBaseView) (string, error) {
	u, err := url.Parse(strings.ReplaceAll(strings.TrimSpace(source), "&amp;", "&"))
	if err != nil || u.Path == "" || u.IsAbs() || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" || u.ForceQuery {
		return "", auth.ErrNativeMemberRelations
	}
	path := strings.ToLower(u.Path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if path == "/bbs/book_view.aspx" || path == "/bbs/book_view.html" {
		path = frontend.BookViewPath
	} else if strings.HasSuffix(path, ".aspx") {
		path = strings.TrimSuffix(path, ".aspx") + ".html"
	}
	u.Path = path
	if _, err := frontend.NativePageURL(u.String()); err != nil {
		return "", auth.ErrNativeMemberRelations
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", auth.ErrNativeMemberRelations
	}
	for name, values := range q {
		if name != strings.ToLower(name) || len(values) != 1 || strings.ContainsAny(values[0], "\x00\t\r\n") {
			return "", auth.ErrNativeMemberRelations
		}
		switch name {
		case "siteid":
			if values[0] != "" && values[0] != base.SiteID {
				return "", auth.ErrNativeMemberRelations
			}
		case "sid":
			if values[0] != "" && values[0] != base.SID {
				return "", auth.ErrNativeMemberRelations
			}
		case "password", "needpassword", "logpass", "csrf", "secret", "content", "n", "backurl":
			return "", auth.ErrNativeMemberRelations
		}
	}
	q.Set("siteid", base.SiteID)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
