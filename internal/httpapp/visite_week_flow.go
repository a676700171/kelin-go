package httpapp

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"kelin-go/internal/render"
)

func (f LegacyFlow) ServeAdminVisiteWeek(ctx context.Context, r *http.Request) (Response, error) {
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
		filters["fweeknum"] = strconv.Itoa(legacyChinaWeek(now))
	}
	items, total, err := f.Users.VisitStats(ctx, username, "fweek", "fweek", filters)
	if err != nil {
		return Response{}, err
	}
	view := render.VisiteWeekPage{Items: items, Total: total, LoadPageTime: elapsedMillisecondsComponent(started, f.clock())}
	return page.htmlResponse(render.VisiteWeek(view)), nil
}

func legacyChinaWeek(value time.Time) int {
	jan1 := time.Date(value.Year(), 1, 1, 0, 0, 0, 0, value.Location())
	mondayOffset := (int(jan1.Weekday()) + 6) % 7
	return (value.YearDay()+mondayOffset-1)/7 + 1
}
