package auth

import "kelin-go/internal/legacy"

type WAPLinkIndexState struct {
	SiteID, ClassID, SID, Action, HTTPStart legacy.Text
	LinkPaths                               WAPLinkPagePaths
}
type WAPLinkIndexSteps struct {
	QueryGet       func(legacy.Text) (legacy.Text, error)
	ServerVariable func(legacy.Text) (legacy.Text, error)
	Redirect       func(legacy.Text) error
}

// This is the plain Page dispatcher, not PageWap or a list-page shortcut.
func LoadWAPLinkIndex(s *WAPLinkIndexState, p WAPLinkIndexSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	for _, v := range []struct {
		name   string
		target *legacy.Text
	}{
		{"siteid", &s.SiteID}, {"classid", &s.ClassID}, {"sid", &s.SID}, {"action", &s.Action},
	} {
		wapLinkNeed(p.QueryGet != nil, "index QueryString.Get("+v.name+")")
		*v.target = wapBookActionMust(p.QueryGet(x(v.name)))
	}
	// The host read also precedes both relative administrator branches.
	wapLinkNeed(p.ServerVariable != nil, "index HTTP_HOST")
	s.HTTPStart = cat(x("http://"), wapBookActionMust(p.ServerVariable(x("HTTP_HOST"))), x("/"))
	var target legacy.Text
	switch {
	case textEqual(s.Action, "webAdmin"):
		target = cat(s.LinkPaths.AdminDesktopListPagePath(), x("?classid="), s.ClassID)
	case textEqual(s.Action, "webAdmin00"):
		target = cat(s.LinkPaths.AdminDesktopList00PagePath(), x("?classid="), s.ClassID)
	case textEqual(s.Action, "wapAdmin"):
		target = cat(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminListPagePath()), x("?siteid="), s.SiteID, x("&classid="), s.ClassID, x("&sid="), s.SID)
	case textEqual(s.Action, "wapAdmin00"):
		target = cat(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminList00PagePath()), x("?siteid="), s.SiteID, x("&classid="), s.ClassID, x("&sid="), s.SID)
	default:
		target = cat(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("?go=first&action=class&siteid="), s.SiteID, x("&classid="), s.ClassID, x("&sid="), s.SID)
	}
	wapLinkNeed(p.Redirect != nil, "index Response.Redirect")
	return p.Redirect(target)
}
