package httpapp

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f LegacyFlow) ServeAdminVisiteSystemIndex(ctx context.Context, r *http.Request) (Response, error) {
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
	if !visiteManagerAllowed(managerLevel, "00") {
		location := "http://" + r.Host + "/admin/sessiontimeout.aspx"
		if managerLevel != "" {
			location += "?type=01"
		}
		return page.redirect(location), nil
	}
	summary, err := f.Users.VisiteSystemSummary(ctx)
	if err != nil {
		return Response{}, err
	}
	if summary == nil {
		return Response{}, ErrCompatibilityPending
	}
	username, _ := page.session.GetString("Cache:UserName")
	online, err := f.Users.VisiteOnlineCountByUsername(ctx, username)
	if err != nil {
		return Response{}, err
	}
	view := visiteSystemSummaryView(summary, online, f.clock())
	view.LoadPageTime = elapsedMilliseconds(started, f.clock())
	return page.htmlResponse(render.VisiteSystemIndex(view)), nil
}

func visiteSystemSummaryView(summary *repository.VisiteSystemSummary, online int64, now time.Time) render.VisiteSystemIndexPage {
	days := int64(now.Sub(summary.VRegTime).Hours() / 24)
	if days == 0 {
		days = 1
	}
	hour := int64(now.Sub(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())).Hours())
	guess := float64((summary.VTotal/hour+summary.VYesterday)/2) + 0.5
	if summary.VYesterday < summary.VTotal {
		guess = float64(summary.VTotal/hour) + 0.5
	}
	return render.VisiteSystemIndexPage{
		VTotal: strconv.FormatInt(summary.VTotal, 10), VTotal1: strconv.FormatInt(summary.VTotal1, 10),
		VNowYear: strconv.FormatInt(summary.VNowYear, 10), VNowMonth: strconv.FormatInt(summary.VNowMonth, 10),
		VPreMonth: strconv.FormatInt(summary.VPreMonth, 10), VWeek: strconv.FormatInt(summary.VWeek, 10),
		VToday: strconv.FormatInt(summary.VToday, 10), VYesterday: strconv.FormatInt(summary.VYesterday, 10),
		AverageCount: strconv.FormatInt(summary.VTotal/days, 10), Online: strconv.FormatInt(online, 10),
		StartCount: "0", VTotal2: strconv.FormatInt(summary.VTotal, 10), VStartTime: longDate(summary.VRegTime),
		DateCount: strconv.FormatInt(days, 10), GuessToday: strconv.FormatFloat(guess, 'f', -1, 64),
	}
}

func longDate(value time.Time) string {
	return strconv.Itoa(value.Year()) + "/" + strconv.Itoa(int(value.Month())) + "/" + strconv.Itoa(value.Day()) + " " +
		strconv.Itoa(value.Hour()) + ":" + twoDigits(value.Minute()) + ":" + twoDigits(value.Second())
}

func twoDigits(value int) string {
	if value < 10 {
		return "0" + strconv.Itoa(value)
	}
	return strconv.Itoa(value)
}
