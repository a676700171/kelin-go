package httpapp

import (
	"context"
	"net/http"

	"kelin-go/internal/render"
)

func (f LegacyFlow) ServeAdminSiteBaseTree(_ context.Context, r *http.Request) (Response, error) {
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if !visiteManagerAllowed(level, "01") {
		return page.redirect("/admin/sessiontimeout.html?type=01"), nil
	}
	siteID, _ := page.session.GetString("Cache:SiteId")
	sid, _ := page.session.GetString("Cache:SID")
	return page.htmlResponse(render.AdminSiteBaseTree(siteID, sid)), nil
}

func (f LegacyFlow) ServeAdminSessionTimeout(_ context.Context, r *http.Request) (Response, error) {
	if r.Method != http.MethodGet {
		return Response{Status: http.StatusMethodNotAllowed, Header: http.Header{"Allow": {http.MethodGet}}}, nil
	}
	return Response{Status: http.StatusOK, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-cache"}}, Body: []byte(render.AdminSessionTimeout())}, nil
}
