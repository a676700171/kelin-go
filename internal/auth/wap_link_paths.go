package auth

import "kelin-go/internal/legacy"

// WAPLinkPagePaths supplies native page paths to the legacy-shaped page
// models without changing their default ASPX output. Desktop dispatcher paths
// keep their original relative resolution; other paths are joined to HTTPStart
// unless they are absolute application paths such as `/`.
type WAPLinkPagePaths struct {
	List               string
	Search             string
	View               string
	Add                string
	Return             string
	Home               string
	Go                 string
	Vote               string
	AdminDesktopList   string
	AdminDesktopList00 string
	AdminList          string
	AdminList00        string
	AdminModify        string
	AdminModifyImage   string
	AdminChange        string
	AdminDelete        string
	AdminDelete00      string
	AdminAdvertise     string
	ClassConfig        string
}

func (p WAPLinkPagePaths) ListPagePath() legacy.Text { return p.path(p.List, "link/book_list.aspx") }
func (p WAPLinkPagePaths) SearchPagePath() legacy.Text {
	return p.path(p.Search, "link/book_search.aspx")
}
func (p WAPLinkPagePaths) ViewPagePath() legacy.Text   { return p.path(p.View, "link/book_view.aspx") }
func (p WAPLinkPagePaths) AddPagePath() legacy.Text    { return p.path(p.Add, "link/admin_WAPadd.aspx") }
func (p WAPLinkPagePaths) ReturnPagePath() legacy.Text { return p.path(p.Return, "link/gourl.aspx") }
func (p WAPLinkPagePaths) HomePagePath() legacy.Text   { return p.path(p.Home, "wapindex.aspx") }
func (p WAPLinkPagePaths) GoPagePath() legacy.Text     { return p.path(p.Go, "link/g.aspx") }
func (p WAPLinkPagePaths) VotePagePath() legacy.Text   { return p.path(p.Vote, "link/vote.aspx") }
func (p WAPLinkPagePaths) AdminDesktopListPagePath() legacy.Text {
	return p.path(p.AdminDesktopList, "userlist.aspx")
}
func (p WAPLinkPagePaths) AdminDesktopList00PagePath() legacy.Text {
	return p.path(p.AdminDesktopList00, "admin_userlist.aspx")
}
func (p WAPLinkPagePaths) AdminListPagePath() legacy.Text {
	return p.path(p.AdminList, "link/admin_userlistWAP.aspx")
}
func (p WAPLinkPagePaths) AdminList00PagePath() legacy.Text {
	return p.path(p.AdminList00, "link/admin_userlistWAP00.aspx")
}
func (p WAPLinkPagePaths) AdminModifyPagePath() legacy.Text {
	return p.path(p.AdminModify, "link/admin_WAPmodify.aspx")
}
func (p WAPLinkPagePaths) AdminModifyImagePagePath() legacy.Text {
	return p.path(p.AdminModifyImage, "link/admin_WAPModifyadd.aspx")
}
func (p WAPLinkPagePaths) AdminChangePagePath() legacy.Text {
	return p.path(p.AdminChange, "link/admin_WAPchange.aspx")
}
func (p WAPLinkPagePaths) AdminDeletePagePath() legacy.Text {
	return p.path(p.AdminDelete, "link/admin_WAPdel.aspx")
}
func (p WAPLinkPagePaths) AdminDelete00PagePath() legacy.Text {
	return p.path(p.AdminDelete00, "link/admin_WAPdel00.aspx")
}
func (p WAPLinkPagePaths) AdminAdvertisePagePath() legacy.Text {
	return p.path(p.AdminAdvertise, "link/admin_WAPadvertise.aspx")
}
func (p WAPLinkPagePaths) ClassConfigPagePath() legacy.Text {
	return p.path(p.ClassConfig, "link/classconfigall.aspx")
}

func (p WAPLinkPagePaths) path(value, fallback string) legacy.Text {
	if value == "" {
		value = fallback
	}
	return legacy.TextFromString(value)
}

// URL joins an existing origin prefix with a path. An absolute application
// path intentionally bypasses the prefix, which supports the site root.
func (WAPLinkPagePaths) URL(prefix, path legacy.Text) legacy.Text {
	if len(path) > 0 && path[0] == '/' {
		return append(legacy.Text{}, path...)
	}
	out := make(legacy.Text, 0, len(prefix)+len(path))
	out = append(out, prefix...)
	out = append(out, path...)
	return out
}
