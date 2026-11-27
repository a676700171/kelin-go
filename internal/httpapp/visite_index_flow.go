package httpapp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

var visiteNumericFields = []struct {
	name, message string
}{
	{"tb_vnowyear", "请检查今年访问量是否数值！"},
	{"tb_vnowmonth", "请检查今月访问量是否数值！"},
	{"tb_vpremonth", "请检查上月访问量是否数值！"},
	{"tb_vweek", "请检查今访问量是否数值！"},
	{"tb_vtoday", "请检查今日访问量是否数值！"},
	{"tb_vyestaday", "请检查昨日访问量是否数值！"},
	{"tb_vtotal", "请检查总访问量是否数值！"},
	{"tb_startcount", "请检查用本系统前是否数值！"},
}

func (f LegacyFlow) ServeAdminVisiteIndex(ctx context.Context, r *http.Request) (Response, error) {
	if f.Sessions == nil || f.Now == nil || (r.Method != http.MethodGet && r.Method != http.MethodPost) {
		return Response{}, ErrCompatibilityPending
	}
	started := f.clock()
	page, err := f.openAdminPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	if r.Method == http.MethodGet {
		if location := visiteIndexActionRedirect(r); location != "" {
			return page.redirect(location), nil
		}
	}
	if f.Users.DB == nil {
		return Response{}, ErrCompatibilityPending
	}
	managerLevel, _ := page.session.GetString("Cache:ManagerLvl")
	if managerLevel != "00" && managerLevel != "01" {
		location := "http://" + r.Host + "/admin/sessiontimeout.aspx"
		if managerLevel != "" {
			location += "?type=01"
		}
		return page.redirect(location), nil
	}
	username, _ := page.session.GetString("Cache:UserName")
	siteText, _ := page.session.GetString("Cache:SiteId")
	siteID, err := legacy.ParseInt64(siteText)
	if err != nil {
		return Response{}, err
	}
	if r.Method == http.MethodPost {
		return f.saveVisiteIndex(ctx, page, username, managerLevel, started)
	}
	model, err := f.Users.VisiteCountByUsername(ctx, username)
	if err != nil {
		return Response{}, err
	}
	view := render.VisiteIndexPage{StatisticsDisabled: managerLevel != "00"}
	if model != nil {
		online, onlineErr := f.Users.VisiteOnlineCount(ctx, siteID)
		if onlineErr != nil {
			return Response{}, onlineErr
		}
		view = visiteIndexModelView(model, online, started, managerLevel)
	}
	view.LoadPageTime = elapsedMilliseconds(started, f.clock())
	return page.htmlResponse(render.VisiteIndex(view)), nil
}

func (f LegacyFlow) saveVisiteIndex(ctx context.Context, page *adminPageContext, username, managerLevel string, started time.Time) (Response, error) {
	view := visiteIndexPostView(page, managerLevel)
	parsed := make(map[string]int64, len(visiteNumericFields))
	for _, field := range visiteNumericFields {
		value := page.values.Form.Get(field.name).String()
		number, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32)
		if err != nil {
			view.StartupMessage = field.message
			view.LoadPageTime = elapsedMilliseconds(started, f.clock())
			return page.htmlResponse(render.VisiteIndex(view)), nil
		}
		parsed[field.name] = number
	}
	model, err := f.Users.VisiteCountByUsername(ctx, username)
	if err != nil {
		return Response{}, err
	}
	if model == nil {
		view.LoadPageTime = elapsedMilliseconds(started, f.clock())
		return page.htmlResponse(render.VisiteIndex(view)), nil
	}
	if managerLevel == "00" {
		model.VNowYear = parsed["tb_vnowyear"]
		model.VNowMonth = parsed["tb_vnowmonth"]
		model.VPreMonth = parsed["tb_vpremonth"]
		model.VWeek = parsed["tb_vweek"]
		model.VToday = parsed["tb_vtoday"]
		model.VYesterday = parsed["tb_vyestaday"]
		model.VTotal = parsed["tb_vtotal"]
		model.StartCount = parsed["tb_startcount"]
		model.VRegTime, err = parseLegacyAdminDate(page.values.Form.Get("vstarttime").String())
		if err != nil {
			view.StartupMessage = err.Error()
			view.LoadPageTime = elapsedMilliseconds(started, f.clock())
			return page.htmlResponse(render.VisiteIndex(view)), nil
		}
	}
	filter := legacy.InputFilter{}
	fields := []struct {
		name string
		dest *string
	}{
		{"tb_homeurl", &model.VURL}, {"tb_sitename", &model.VTitle}, {"tb_homeemail", &model.VEmail},
		{"tb_homebanzhu", &model.VBanzhu}, {"tb_homecontent", &model.VContent},
	}
	for _, field := range fields {
		value, filterErr := filter.Admin(page.values.Form.Get(field.name))
		if filterErr != nil {
			return Response{}, filterErr
		}
		*field.dest = value.String()
	}
	if err = f.Users.UpdateVisiteCount(ctx, model); err != nil {
		return Response{}, err
	}
	view.StartupMessage = "保存成功！"
	view.LoadPageTime = elapsedMilliseconds(started, f.clock())
	return page.htmlResponse(render.VisiteIndex(view)), nil
}

func visiteIndexActionRedirect(r *http.Request) string {
	query := r.URL.Query()
	action, classID := query.Get("action"), query.Get("classid")
	if action == "webAdmin" || action == "webAdmin00" {
		return "userlist.aspx"
	}
	if classID == "" {
		return ""
	}
	base := "http://" + r.Host + "/visiteCount/"
	suffix := "?siteid=" + query.Get("siteid") + "&classid=" + classID + "&sid=" + query.Get("sid")
	switch action {
	case "wapAdmin":
		return base + "admin_userlistWAP.aspx" + suffix
	case "wapAdmin00":
		return base + "admin_userlistWAP00.aspx" + suffix
	default:
		return base + "book_list.aspx?action=class&siteid=" + query.Get("siteid") + "&classid=" + classID + "&sid=" + query.Get("sid")
	}
}

func visiteIndexModelView(m *repository.VisiteCount, online int64, now time.Time, managerLevel string) render.VisiteIndexPage {
	days := int64(now.Sub(m.VRegTime).Hours() / 24)
	if days == 0 {
		days = 1
	}
	hour := int64(now.Hour())
	if hour < 1 {
		hour = 1
	}
	guess := float64(m.VToday/hour) + 0.5
	if m.VYesterday >= m.VToday {
		guess = float64((m.VTotal/hour+m.VYesterday)/2) + 0.5
	}
	return render.VisiteIndexPage{
		VTotal: strconv.FormatInt(m.VTotal, 10), VNowYear: strconv.FormatInt(m.VNowYear, 10),
		VNowMonth: strconv.FormatInt(m.VNowMonth, 10), VPreMonth: strconv.FormatInt(m.VPreMonth, 10),
		VWeek: strconv.FormatInt(m.VWeek, 10), VToday: strconv.FormatInt(m.VToday, 10),
		VYesterday: strconv.FormatInt(m.VYesterday, 10), StartCount: strconv.FormatInt(m.StartCount, 10),
		SiteName: m.VTitle, HomeURL: m.VURL, HomeBanzhu: m.VBanzhu, HomeEmail: m.VEmail,
		HomeContent: m.VContent, VStartTime: shortDate(m.VRegTime), Online: strconv.FormatInt(online, 10),
		VTotal2: strconv.FormatInt(m.VTotal, 10), VTotal1: strconv.FormatInt(m.VTotal1, 10),
		DateCount: strconv.FormatInt(days, 10), AverageCount: strconv.FormatInt(m.VTotal/days, 10),
		GuessToday: strconv.FormatFloat(guess, 'f', -1, 64), StatisticsDisabled: managerLevel != "00",
	}
}

func visiteIndexPostView(page *adminPageContext, managerLevel string) render.VisiteIndexPage {
	get := func(name string) string { return page.values.Form.Get(name).String() }
	return render.VisiteIndexPage{
		VTotal: get("tb_vtotal"), VNowYear: get("tb_vnowyear"), VNowMonth: get("tb_vnowmonth"),
		VPreMonth: get("tb_vpremonth"), VWeek: get("tb_vweek"), VToday: get("tb_vtoday"),
		VYesterday: get("tb_vyestaday"), StartCount: get("tb_startcount"), SiteName: get("tb_sitename"),
		HomeURL: get("tb_homeurl"), HomeBanzhu: get("tb_homebanzhu"), HomeEmail: get("tb_homeemail"),
		HomeContent: get("tb_homecontent"), VStartTime: get("vstarttime"), Online: "Label",
		VTotal2: "Label", VTotal1: "Label", DateCount: "Label", AverageCount: "Label", GuessToday: "Label",
		StatisticsDisabled: managerLevel != "00",
	}
}

func parseLegacyAdminDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{"2006/1/2", "2006/01/02", "2006-1-2", "2006-01-02", "2006/1/2 15:04:05", "2006-01-02 15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, value, legacy.Shanghai()); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, &legacyDateError{value: value}
}

type legacyDateError struct{ value string }

func (e *legacyDateError) Error() string { return "String was not recognized as a valid DateTime." }

func shortDate(value time.Time) string {
	if value.IsZero() {
		return "1/1/0001"
	}
	return strconv.Itoa(value.Year()) + "/" + strconv.Itoa(int(value.Month())) + "/" + strconv.Itoa(value.Day())
}

func elapsedMilliseconds(start, end time.Time) string {
	return strconv.FormatFloat(float64(end.Sub(start))/float64(time.Millisecond), 'f', -1, 64)
}

func (p *adminPageContext) redirect(location string) Response {
	header := http.Header{"Location": {location}}
	p.addSessionCookie(header)
	return Response{Status: http.StatusFound, Header: header}
}
