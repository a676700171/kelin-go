package auth

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

var ErrWAPLiveVisitPending = errors.New("original live VisiteCount dependency is pending")

type WAPVisitRequest struct {
	ServerVariables func() (*WAPVisitServerVariables, error)
}

type WAPVisitServerVariables struct {
	Get func(legacy.Text) (legacy.Text, error)
}

// Model/BLL values are opaque references, not reduced copies of page fields.
// Format callbacks execute at the original CLR call boundaries. BoxedConcat
// receives already evaluated operands (nil/Text/int32/int64/CLRDateTimeValue).
type WAPLiveVisitSteps struct {
	Now             func() (legacy.CLRDateTimeValue, error)
	Browser, OS     func(legacy.Text) (legacy.Text, error)
	Request         func() (*WAPVisitRequest, error)
	DayOfWeekText   func(int32, legacy.Text) (legacy.Text, error)
	ParseInt32      func(legacy.Text) (int32, error)
	DateFormat      func(legacy.Text, legacy.CLRDateTimeValue) (legacy.Text, error)
	Int32Text       func(int32) (legacy.Text, error)
	BoxedConcat     func([]any) (legacy.Text, error)
	Week            func(legacy.CLRDateTimeValue, int32, int32) (int32, error)
	IndexOf         WAPCultureIndexOf
	SiteText        func(any, string) (legacy.Text, error)
	IsOnline        func(any, legacy.Text, legacy.Text, legacy.Text) (bool, error)
	Elapsed         func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (int64, error)
	Regular         func(legacy.Text, int32) (int64, error)
	UpdateSQL       func(any, legacy.Text) (int64, error)
	Config          func(legacy.Text) (legacy.Text, error)
	NewCounter      func(legacy.Text) (any, error)
	NewCounterModel func() (any, error)
	LookupCounter   func(any, legacy.Text) (any, error)
	CounterText     func(any, string) (legacy.Text, error)
	CounterNumber   func(any, string) (int64, error)
	CounterDate     func(any, string) (legacy.CLRDateTimeValue, error)
	IsPending       func(error) bool
	ObservedCatch   func(error)
}

type wapLiveVisitFailure struct{ err error }
type wapLiveVisitRun struct {
	s *WAPLoadBodyState
	p WAPLiveVisitSteps
}

func wapLiveVisitPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPLiveVisitPending, name)
}

func wapLiveVisitEqual(a, b legacy.Text) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func (r *wapLiveVisitRun) check(err error) {
	if err != nil {
		panic(wapLiveVisitFailure{err})
	}
}

func (r *wapLiveVisitRun) require(ok bool, name string) {
	if !ok {
		r.check(wapLiveVisitPending(name))
	}
}

func (r *wapLiveVisitRun) page() *WAPLoadBodyState {
	if r.s == nil {
		r.check(legacy.ErrCLRNullString)
	}
	return r.s
}

func (r *wapLiveVisitRun) identityPage() *WAPLoadBodyState {
	page := r.page()
	r.require(page.SIDReadState != nil, "live SID identity frame")
	return page
}

func (r *wapLiveVisitRun) site(name string) legacy.Text {
	model := r.page().Site
	if wapNullModelReference(model) {
		r.check(legacy.ErrCLRNullString)
	}
	r.require(r.p.SiteText != nil, "siteVo."+name)
	value, err := r.p.SiteText(model, name)
	r.check(err)
	return value
}

func (r *wapLiveVisitRun) update(bll any, sql legacy.Text) {
	if wapNullModelReference(bll) {
		r.check(legacy.ErrCLRNullString)
	}
	r.require(r.p.UpdateSQL != nil, "MainBll.UpdateSQL")
	_, err := r.p.UpdateSQL(bll, sql)
	r.check(err)
}

func (r *wapLiveVisitRun) boxes(values ...any) legacy.Text {
	for _, value := range values {
		switch value.(type) {
		case nil, legacy.Text, int32, int64, legacy.CLRDateTimeValue:
		default:
			r.check(wapLiveVisitPending("unverified Concat box"))
		}
	}
	r.require(r.p.BoxedConcat != nil, "String.Concat(object operands)")
	result, err := r.p.BoxedConcat(values)
	r.check(err)
	return result
}

func (r *wapLiveVisitRun) intText(value int32) legacy.Text {
	r.require(r.p.Int32Text != nil, "Int32.ToString CurrentCulture")
	result, err := r.p.Int32Text(value)
	r.check(err)
	return result
}

func (r *wapLiveVisitRun) dateText(value legacy.CLRDateTimeValue) legacy.Text {
	r.require(r.p.DateFormat != nil, "String.Format yyy-MM-dd CurrentCulture")
	result, err := r.p.DateFormat(legacy.TextFromString("{0:yyy-MM-dd 00:00:00}"), value)
	r.check(err)
	return result
}

func (r *wapLiveVisitRun) counterText(model any, property string) legacy.Text {
	if wapNullModelReference(model) {
		r.check(legacy.ErrCLRNullString)
	}
	r.require(r.p.CounterText != nil, "counter."+property)
	result, err := r.p.CounterText(model, property)
	r.check(err)
	return result
}

func (r *wapLiveVisitRun) counterNumber(model any, property string) int64 {
	if wapNullModelReference(model) {
		r.check(legacy.ErrCLRNullString)
	}
	r.require(r.p.CounterNumber != nil, "counter."+property)
	result, err := r.p.CounterNumber(model, property)
	r.check(err)
	return result
}

// Civil ticks must not be normalized through a timezone (including DST gaps).
func wapVisitCivilDate(value legacy.CLRDateTimeValue) (time.Time, error) {
	if err := value.Validate(); err != nil {
		return time.Time{}, err
	}
	return time.Unix(value.Ticks/10000000-62135596800, value.Ticks%10000000*100).UTC(), nil
}

// RunWAPLiveVisit is the complete original 951-IL method's business catch.
// Missing migration work is not a CLR exception: it remains explicit pending.
// A classifier is only required when an actual dependency error is reached.
func RunWAPLiveVisit(s *WAPLoadBodyState, action legacy.Text, p WAPLiveVisitSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			failure, ok := caught.(wapLiveVisitFailure)
			if !ok {
				panic(caught)
			}
			if errors.Is(failure.err, ErrWAPLiveVisitPending) {
				err = failure.err
				return
			}
			if p.IsPending == nil {
				err = fmt.Errorf("%w: missing Exception classifier (caught %v)", ErrWAPLiveVisitPending, failure.err)
				return
			}
			if p.IsPending(failure.err) {
				err = failure.err
				return
			}
			if p.ObservedCatch != nil {
				p.ObservedCatch(failure.err)
			}
			err = nil
		}
	}()
	r := &wapLiveVisitRun{s: s, p: p}
	if action == nil {
		r.check(legacy.ErrCLRNullString)
	}
	action = action.Replace("'", "\u2019")
	r.require(p.Now != nil, "DateTime.Now")
	now, e := p.Now()
	r.check(e)
	date, e := wapVisitCivilDate(now)
	if e != nil {
		r.check(wapLiveVisitPending("Now invalid CLR DateTime"))
	}
	year, month, day, hour := int32(date.Year()), int32(date.Month()), int32(date.Day()), int32(date.Hour())
	r.require(p.DayOfWeekText != nil, "DayOfWeek.ToString(d)")
	weekday, e := p.DayOfWeekText(int32(date.Weekday()), legacy.TextFromString("d"))
	r.check(e)
	r.require(p.ParseInt32 != nil, "Int32.Parse weekday")
	dayNumber, e := p.ParseInt32(weekday)
	r.check(e)
	dayNumber++
	dateText := r.dateText(now)
	ua := r.page().UA
	r.require(p.Browser != nil, "Browser")
	browser, e := p.Browser(ua)
	r.check(e)
	ua = r.page().UA
	r.require(p.OS != nil, "Osystem")
	os, e := p.OS(ua)
	r.check(e)
	r.require(p.Request != nil, "Request")
	request, e := p.Request()
	r.check(e)
	if request == nil {
		r.check(legacy.ErrCLRNullString)
	}
	r.require(request.ServerVariables != nil, "Request.ServerVariables")
	variables, e := request.ServerVariables()
	r.check(e)
	if variables == nil {
		r.check(legacy.ErrCLRNullString)
	}
	r.require(variables.Get != nil, "ServerVariables.Item")
	referer, e := variables.Get(legacy.TextFromString("HTTP_REFERER"))
	r.check(e)
	if len(referer) > 250 {
		referer = referer[:250]
	}
	r.require(p.Week != nil, "GregorianCalendar.GetWeekOfYear")
	week, e := p.Week(now, 0, 1)
	r.check(e)
	page := r.identityPage()
	bll, site, user, ip := page.BLL, page.SiteID, page.UserID, page.IP
	if wapNullModelReference(bll) {
		r.check(legacy.ErrCLRNullString)
	}
	r.require(p.IsOnline != nil, "MainBll.isLogin")
	online, e := p.IsOnline(bll, site, user, ip)
	r.check(e)
	text := legacy.TextFromString
	concat := concatWAPGateText
	if online {
		page = r.identityPage()
		bll = page.BLL
		sql := concat(text("update fcount set userid="), page.UserID, text(",nickname='"), page.Nickname, text("',classid="), page.ClassID,
			text(",classname='"), action, text("',ftime=getdate() where fip='"), page.IP, text("' and fuserid="), page.SiteID, text(" and userid="), page.UserID)
		r.update(bll, sql)
		page = r.identityPage()
		bll, site, user, ip = page.BLL, page.SiteID, page.UserID, page.IP
		if wapNullModelReference(bll) {
			r.check(legacy.ErrCLRNullString)
		}
		r.require(p.Elapsed != nil, "MainBll.userActionTime")
		elapsed, e := p.Elapsed(bll, site, user, ip, text("n"))
		r.check(e)
		if elapsed > 0 && elapsed <= 30 {
			regular := r.site("lvlRegular")
			r.require(p.Regular != nil, "getLvLRegular")
			rate, e := p.Regular(regular, 10)
			r.check(e)
			page = r.identityPage()
			bll = page.BLL
			sql = r.boxes(text("update [user] set lastLogintime=getdate(),LoginTimes=LoginTimes+"), elapsed*60,
				text(",expR=expR+"), elapsed*rate, text(" where userid="), page.UserID)
			r.update(bll, sql)
		}
		for _, needle := range []string{"\u6d4f\u89c8", "\u8fdb\u5165", "\u7ad9\u5185\u4fe1\u606f"} {
			r.require(p.IndexOf != nil, "action.IndexOf CurrentCulture")
			index, e := p.IndexOf(action, text(needle))
			r.check(e)
			if index >= 0 {
				return nil
			}
		}
		page = r.identityPage()
		bll = page.BLL
		sql = concat(text("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values("), page.SiteID,
			text(","), page.UserID, text(",'"), page.Nickname, text("',1,'"), action, text("','"), page.IP, text("')"))
		r.update(bll, sql)
		return nil
	}
	page = r.page()
	bll = page.BLL
	owner := r.site("username")
	page = r.identityPage()
	sql := r.boxes(text("insert into fcount (fuser,fyear,fmonth,fday,fweek,fweeknum,fhour,fsystem,fwindows,furl,fip,userid,nickname,classname,fuserid,classid) values('"), owner,
		text("','"), year, text("','"), month, text("','"), day, text("','"), dayNumber, text("','"), week, text("','"), hour,
		text("','"), browser, text("','"), os, text("','"), referer, text("','"), page.IP, text("',"), page.UserID,
		text(",'"), page.Nickname, text("','"), action, text("',"), page.SiteID, text(","), page.ClassID, text(")"))
	r.update(bll, sql)
	page = r.identityPage()
	if !wapLiveVisitEqual(page.UserID, text("0")) {
		bll = page.BLL
		r.update(bll, concat(text("update [user] set LastLoginIP='"), page.IP, text("',logintimes=logintimes+100 , LastLoginTime=getdate() where userid="), page.UserID))
	}
	r.require(p.Config != nil, "GetAppString(InstanceName)")
	instance, e := p.Config(text("InstanceName"))
	r.check(e)
	r.require(p.NewCounter != nil, "new vcount_BLL")
	counterBLL, e := p.NewCounter(instance)
	r.check(e)
	r.require(p.NewCounterModel != nil, "new vcount_Model")
	_, e = p.NewCounterModel()
	r.check(e)
	owner = r.site("username")
	if wapNullModelReference(counterBLL) {
		r.check(legacy.ErrCLRNullString)
	}
	r.require(p.LookupCounter != nil, "vcount_BLL.GetModel2")
	model, e := p.LookupCounter(counterBLL, owner)
	r.check(e)
	if wapNullModelReference(model) {
		r.check(legacy.ErrCLRNullString)
	}
	r.require(p.CounterDate != nil, "counter.vdate")
	counterDate, e := p.CounterDate(model, "vdate")
	r.check(e)
	otherDateText := r.dateText(counterDate)
	var body legacy.Text
	if wapLiveVisitEqual(dateText, otherDateText) {
		body = text("update vcount set vtoday=vtoday+1,vtotal=vtotal+1")
	} else {
		today := r.counterNumber(model, "vtoday")
		body = r.boxes(text("update vcount set vtoday=1,vyestaday="), today, text(",vtotal=vtotal+1,vdate='"), dateText, text("'"))
	}
	monthText := r.intText(month)
	if wapLiveVisitEqual(monthText, r.counterText(model, "vmonth")) {
		body = concat(body, text(", vnowmonth=vnowmonth+1"))
	} else {
		nowMonth := r.counterNumber(model, "vnowmonth")
		body = concat(body, r.boxes(text(",vpremonth="), nowMonth, text(",vnowmonth=1,vmonth='"), month, text("'")))
	}
	yearText := r.intText(year)
	if wapLiveVisitEqual(yearText, r.counterText(model, "vyear")) {
		body = concat(body, text(",vnowyear=vnowyear+1"))
	} else {
		body = concat(body, r.boxes(text(",vnowyear=1,vyear='"), year, text("'")))
	}
	weekText := r.intText(week)
	if wapLiveVisitEqual(weekText, r.counterText(model, "vweeknum")) {
		body = concat(body, text(",vweek=vweek+1"))
	} else {
		body = concat(body, r.boxes(text(",vweek=1,vweeknum='"), week, text("'")))
	}
	if r.counterNumber(model, "vtotal") == 0 {
		body = concat(body, r.boxes(text(", vstarttime='"), now, text("'")))
	}
	ip = r.page().IP
	if !wapLiveVisitEqual(ip, r.counterText(model, "vip")) {
		body = concat(body, text(", vip='"), r.page().IP, text("',vtotal1=vtotal1+1"))
	}
	owner = r.site("username")
	body = concat(body, text(" where vuser='"), owner, text("'"))
	bll = r.page().BLL
	r.update(bll, body)
	return nil
}
