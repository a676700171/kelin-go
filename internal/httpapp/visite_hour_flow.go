package httpapp

import (
	"context"
	"net/http"
	"strconv"

	"kelin-go/internal/render"
)

func (f LegacyFlow) ServeAdminVisiteHour(ctx context.Context, r *http.Request) (Response, error) {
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
	filters := map[string]string{}
	if page.values.RawValue("scope").String() != "all" {
		now := f.clock()
		filters["fyear"] = strconv.Itoa(now.Year())
		filters["fmonth"] = strconv.Itoa(int(now.Month()))
		filters["fday"] = strconv.Itoa(now.Day())
	}
	items, total, err := f.Users.VisitStats(ctx, username, "fday", "fhour", filters)
	if err != nil {
		return Response{}, err
	}
	if len(items) > 24 {
		items = items[:24]
	}
	view := render.VisiteHourPage{Items: items, Total: total, LoadPageTime: elapsedMillisecondsComponent(started, f.clock())}
	return page.htmlResponse(render.VisiteHour(view)), nil
}
