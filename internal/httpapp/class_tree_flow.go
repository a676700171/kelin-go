package httpapp

import (
	"context"
	"net/http"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// Read/navigation is wired before activating the WebForms command lifecycle.
// Unimplemented postbacks never fabricate success or mutate original data.
func (f LegacyFlow) ServeAdminClassTree(ctx context.Context, r *http.Request) (Response, error) {
	if f.Users.DB == nil || f.Sessions == nil {
		return Response{}, ErrCompatibilityPending
	}
	started := f.clock()
	page, err := f.openAdminPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if !visiteManagerAllowed(level, "01") {
		location := "http://" + r.Host + "/admin/sessiontimeout.aspx"
		if level != "" {
			location += "?type=01"
		}
		return page.redirect(location), nil
	}
	command, err := page.values.GetRequestValue("CommandType", legacy.InputFilter{}, false)
	if err != nil {
		return Response{}, err
	}
	if r.Method != http.MethodGet || command.String() != "" {
		return Response{}, ErrCompatibilityPending
	}
	site, _ := page.session.GetString("Cache:SiteId")
	siteID, err := legacy.ParseInt64(site)
	if err != nil {
		return Response{}, err
	}
	parent, err := page.values.GetRequestValue("classid", legacy.InputFilter{}, false)
	if err != nil {
		return Response{}, err
	}
	parentText := parent.String()
	if parentText == "" {
		parentText = "0"
	}
	parentID, err := legacy.ParseInt64(parentText)
	if err != nil {
		return Response{}, err
	}
	// The supplied AspNetPager DLL has no UrlPaging property: its navigation
	// is a WebForms postback, not a newly introduced GET page query.
	current := 1
	items, total, current, err := f.Users.ClassChildren(ctx, siteID, parentID, current, 30)
	if err != nil {
		return Response{}, err
	}
	tree, err := f.Users.ClassTreeRows(ctx, siteID)
	if err != nil {
		return Response{}, err
	}
	if !page.session.SetString("reflashJump", "class") {
		return Response{}, ErrCompatibilityPending
	}
	view := render.AdminClassTreePage{SiteID: site, ParentID: parentText, Tree: tree, Items: items, Total: total, Page: current, PageSize: 30, LoadPageTime: elapsedMilliseconds(started, f.clock())}
	return page.htmlResponse(render.AdminClassTreeEnhanced(view)), nil
}
