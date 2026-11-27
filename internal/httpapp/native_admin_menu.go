package httpapp

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/render"
)

type nativeStoredMenuGroup struct {
	Name  string                  `json:"name"`
	Items []*nativeStoredMenuItem `json:"smalllistVo"`
}

type nativeStoredMenuItem struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Image string `json:"img"`
}

// Stored JSON is configuration data, never HTML or permission authority.
func nativeAssignedAdminMenu(menu *auth.NativeAdminMenu, siteID, userID int64, sid string) ([]render.NativeAdminAssignedMenuGroup, error) {
	if menu == nil || menu.ID <= 0 || menu.SiteID != siteID || !strings.Contains(menu.UserIDs, ","+strconv.FormatInt(userID, 10)+",") {
		return nil, errors.New("native menu identity is inconsistent")
	}
	var stored []*nativeStoredMenuGroup
	if err := json.Unmarshal([]byte(menu.Content), &stored); err != nil || stored == nil {
		return nil, errors.New("native menu JSON is invalid")
	}
	groups := make([]render.NativeAdminAssignedMenuGroup, 0, len(stored))
	for _, group := range stored {
		if group == nil || group.Items == nil {
			return nil, errors.New("native menu group is invalid")
		}
		result := render.NativeAdminAssignedMenuGroup{Label: group.Name}
		for _, item := range group.Items {
			if item == nil {
				return nil, errors.New("native menu item is invalid")
			}
			target := nativeAssignedAdminMenuURL(item.URL, sid)
			result.Items = append(result.Items, render.NativeAdminAssignedMenuItem{Label: item.Name, URL: target, Image: item.Image, Pending: target == ""})
		}
		groups = append(groups, result)
	}
	return groups, nil
}

// Only explicit migrated destinations are activated. This is not an ASPX
// route alias or a general extension rewrite; unknown items remain disabled.
var nativeAssignedAdminDestinations = map[string]string{
	"/admin/sitebasetree.html":     "/admin/sitebasetree.html",
	"/admin/siteinfo.html":         "/admin/siteinfo.html",
	"/admin/sitedefaults.html":     "/admin/sitedefaults.html",
	"/admin/usermanage.html":       "/admin/usermanage.html",
	"/admin/usermodify.html":       "/admin/usermodify.html",
	"/admin/admin_wapregsite.html": "/admin/admin_wapregsite.html",
	"/admin/forum.html":            "/admin/forum.html",
	"/admin/modifyadminsite.html":  "/admin/modifyadminsite.html",
	"/admin/domain.html":           "/admin/domain.html",
	"/admin/sms_close.html":        "/admin/sms_close.html",
	"/admin/logout.html":           "/admin/logout.html",
	"/visitecount/counttree.html":  "/visitecount/counttree.html",
	"/admin/sitebasetree.aspx":     "/admin/sitebasetree.html",
	"/admin/usermanage.aspx":       "/admin/usermanage.html",
	"/admin/usermodify.aspx":       "/admin/usermodify.html",
	"/admin/admin_wapregsite.aspx": "/admin/admin_wapregsite.html",
	"/admin/modifyadminsite.aspx":  "/admin/modifyadminsite.html",
	"/admin/sitesetdefault.aspx":   "/admin/sitedefaults.html",
	"/admin/logout.aspx":           "/admin/logout.html",
	"/visitecount/counttree.aspx":  "/visitecount/counttree.html",
	"/bbs/modifysms_close.aspx":    "/admin/sms_close.html",
}

func nativeAssignedAdminMenuURL(value, sid string) string {
	value = strings.ReplaceAll(value, "[sid]", url.QueryEscape(sid))
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" ||
		strings.ContainsAny(u.Path, "\\\r\n\x00") || strings.HasPrefix(u.Path, "//") {
		return ""
	}
	path := strings.ToLower(u.Path)
	if !strings.HasPrefix(path, "/") {
		path = "/admin/" + path
	}
	if strings.HasPrefix(path, "/hjw/") {
		path = "/admin/" + strings.TrimPrefix(path, "/hjw/")
	}
	target := nativeAssignedAdminDestinations[path]
	if target == "" {
		return ""
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return ""
	}
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}
	return target
}
