package httpapp

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"kelin-go/internal/render"
)

func (f LegacyFlow) ServeAdminVisiteDetail(ctx context.Context, r *http.Request) (Response, error) {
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
	alls := page.values.RawValue("alls").String() == "yes"
	required := "01"
	if alls {
		required = "00"
	}
	if !visiteManagerAllowed(managerLevel, required) {
		location := "http://" + r.Host + "/admin/sessiontimeout.aspx"
		if managerLevel != "" {
			location += "?type=01"
		}
		return page.redirect(location), nil
	}
	currentPage := 1
	if value := page.values.RawValue("page").String(); value != "" {
		if parsed, parseErr := strconv.Atoi(value); parseErr == nil && parsed > 0 {
			currentPage = parsed
		}
	}
	var username *string
	if !alls {
		value, _ := page.session.GetString("Cache:UserName")
		username = &value
	}
	items, total, err := f.Users.VisitDetails(ctx, username, currentPage, 30)
	if err != nil {
		return Response{}, err
	}
	minutes := f.DelOnlineTime
	if minutes == 0 {
		minutes = 245
	}
	view := render.VisiteDetailPage{Items: items, Total: total, Page: currentPage, PageSize: 30,
		OnlineMinutes: strconv.FormatInt(minutes, 10), All: alls,
		LoadPageTime: elapsedMillisecondsComponent(started, f.clock())}
	return page.htmlResponse(render.VisiteDetail(view)), nil
}

func visiteManagerAllowed(level, required string) bool {
	if required == "00" {
		return level == "00"
	}
	return level == "00" || level == "01"
}

func elapsedMillisecondsComponent(start, end time.Time) string {
	return strconv.FormatInt(int64((end.Sub(start)/time.Millisecond)%1000), 10)
}
