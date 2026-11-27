package httpapp

import (
	"errors"
	"net/url"
	"path"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/render"
)

// This is presentation availability, never authorization for a handler.
func (s *NativeAdminSite) nativeAdminShellAvailablePaths(level string) []string {
	wanted := map[string]bool{
		"/admin/index.html": true, "/admin/logout.html": true, "/admin/welcome.html": true,
	}
	switch level {
	case "00", "01":
		for _, route := range []string{"/admin/sitedefaults.html", "/admin/siteinfo.html", "/admin/sms_close.html", "/admin/domain.html", "/admin/usermanage.html", "/admin/forum.html", "/admin/sitebasetree.html", "/admin/settingstip.html"} {
			wanted[route] = true
		}
		if s.nativeCharReplaceBound() {
			wanted["/admin/charreplace/list.html"] = true
		}
	case "04":
		wanted["/admin/forum.html"] = true
	}
	var result []string
	for _, registered := range s.registeredPaths {
		if wanted[registered] {
			result = append(result, registered)
		}
	}
	return result
}

func (s *NativeAdminSite) nativeAdminShellMenu(page *adminPageContext, actor *auth.UserModel) ([]render.NativeAdminAssignedMenuGroup, bool, error) {
	menu, ok := page.session.GetAdminMenu()
	if !ok {
		return nil, false, errors.New("native admin menu snapshot is unavailable")
	}
	if menu == nil {
		return nil, false, nil
	}
	siteID, userID, ok := nativeAdminLoginIdentity(page.session)
	if !ok {
		return nil, false, errNativeAdminLoginProof
	}
	sid, _ := page.session.GetString("Cache:SID")
	groups, err := nativeAssignedAdminMenu(menu, siteID, userID, sid)
	if err != nil {
		return nil, true, err
	}
	available := make(map[string]bool)
	for _, route := range s.nativeAdminShellAvailablePaths(actor.ManagerLevel) {
		available[route] = true
	}
	for i := range groups {
		for j := range groups[i].Items {
			item := &groups[i].Items[j]
			u, err := url.Parse(item.URL)
			if err != nil || !available[u.Path] {
				item.URL, item.Pending = "", true
			}
			item.Image = nativeAdminShellLocalImage(item.Image)
		}
	}
	return groups, true, nil
}

func nativeAdminShellLocalImage(value string) string {
	if value == "" || strings.ContainsAny(value, "\\\r\n\x00") {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.Path == "" {
		return ""
	}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
		u.RawPath = ""
	}
	if path.Clean(u.Path) != u.Path || strings.HasPrefix(u.Path, "//") {
		return ""
	}
	return u.String()
}
