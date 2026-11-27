package httpapp

import (
	"context"
	"net/http"
	"strconv"

	"kelin-go/internal/render"
)

func (f LegacyFlow) ServeAdminVisiteDay(ctx context.Context, r *http.Request) (Response, error) {
	if f.Users.DB == nil || f.Sessions == nil || f.Now == nil || (r.Method != http.MethodGet && r.Method != http.MethodPost) {
		return Response{}, ErrCompatibilityPending
	}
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
	filters := map[string]string{}
	if page.values.RawValue("scope").String() != "all" {
		filters["fmonth"] = strconv.Itoa(int(f.clock().Month()))
	}
	items, total, err := f.Users.VisitStats(ctx, username, "fday", "fday", filters)
	if err != nil {
		return Response{}, err
	}
	return page.htmlResponse(render.VisiteDay(render.VisiteDayPage{Items: items, Total: total})), nil
}
