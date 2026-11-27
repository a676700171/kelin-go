package httpapp

import (
	"context"
	"net/http"

	"kelin-go/internal/render"
)

func (f LegacyFlow) ServeAdminVisiteSystem(ctx context.Context, r *http.Request) (Response, error) {
	if f.Users.DB == nil || f.Sessions == nil || f.Now == nil || (r.Method != http.MethodGet && r.Method != http.MethodPost) {
		return Response{}, ErrCompatibilityPending
	}
	started := f.clock()
	page, err := f.openAdminPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	managerLevel, _ := page.session.GetString("Cache:ManagerLvl")
	if !visiteManagerAllowed(managerLevel, "01") {
		location := "http://" + r.Host + "/admin/sessiontimeout.aspx"
		if managerLevel != "" {
			location += "?type=01"
		}
		return page.redirect(location), nil
	}
	username, _ := page.session.GetString("Cache:UserName")
	dimension := "fwindows"
	if page.values.RawValue("view").String() == "browser" {
		dimension = "fsystem"
	}
	items, total, err := f.Users.VisitSystemStats(ctx, username, dimension)
	if err != nil {
		return Response{}, err
	}
	view := render.VisiteSystemPage{Items: items, Total: total, LoadPageTime: elapsedMillisecondsComponent(started, f.clock())}
	return page.htmlResponse(render.VisiteSystem(view)), nil
}
