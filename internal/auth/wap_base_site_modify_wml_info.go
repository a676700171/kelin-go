package auth

import (
	"errors"
	"fmt"
	"time"

	"kelin-go/internal/legacy"
)

var ErrWAPBaseSiteModifyWMLInfoPending = errors.New("original Admin/BaseSiteModifyWMLInfo dependency is pending")

func wapBaseSiteModifyWMLInfoPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBaseSiteModifyWMLInfoPending, name)
}

type WAPBaseSiteModifyWMLInfoState struct {
	*WAPLoadBodyState
	InstanceName, Action, INFO, ERROR, SiteName, SiteSpace, SiteMoneyName legacy.Text
	MaxPerPageDefault, MaxPerPageContent, MaxFileSize, UpFileType         legacy.Text
	CharFilter, UAFilter, MailServer, MailServerPassWord, IPFilter        legacy.Text
	MySpace, EndTime, SiteType                                            legacy.Text
	ListVo                                                                *WAPSiteTypeList
}

type wapBaseSiteModifyWMLInfoConstructorHooks struct {
	Config  func(legacy.Text) (legacy.Text, error)
	Store   func(*WAPBaseSiteModifyWMLInfoState, string, legacy.Text) error
	NewList func(*WAPBaseSiteModifyWMLInfoState) (*WAPSiteTypeList, error)
	Base    func(*WAPBaseSiteModifyWMLInfoState) (*WAPLoadBodyState, error)
}

func NewWAPBaseSiteModifyWMLInfoState(config func(legacy.Text) (legacy.Text, error)) (*WAPBaseSiteModifyWMLInfoState, error) {
	return newWAPBaseSiteModifyWMLInfoState(&wapBaseSiteModifyWMLInfoConstructorHooks{Config: config})
}

func newWAPBaseSiteModifyWMLInfoState(h *wapBaseSiteModifyWMLInfoConstructorHooks) (*WAPBaseSiteModifyWMLInfoState, error) {
	s := &WAPBaseSiteModifyWMLInfoState{}
	if h == nil || h.Config == nil {
		return s, wapBaseSiteModifyWMLInfoPending("constructor GetAppString(InstanceName)")
	}
	v, err := h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = v
	if h.Store != nil {
		if err := h.Store(s, "a", v); err != nil {
			return s, err
		}
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"sitename", &s.SiteName}, {"sitespace", &s.SiteSpace}, {"sitemoneyname", &s.SiteMoneyName}, {"MaxPerPage_Default", &s.MaxPerPageDefault}, {"MaxPerPage_Content", &s.MaxPerPageContent}, {"MaxFileSize", &s.MaxFileSize}, {"UpFileType", &s.UpFileType}, {"charfilter", &s.CharFilter}, {"UAFilter", &s.UAFilter}, {"MailServer", &s.MailServer}, {"MailServerPassWord", &s.MailServerPassWord}, {"IPFilter", &s.IPFilter}, {"myspace", &s.MySpace}, {"endtime", &s.EndTime}, {"sitetype", &s.SiteType}} {
		*f.out = legacy.Text{}
		if h.Store != nil {
			if err := h.Store(s, f.name, *f.out); err != nil {
				return s, err
			}
		}
	}
	s.ListVo = &WAPSiteTypeList{Values: []*WAPSiteTypeModel{}}
	if h.NewList != nil {
		s.ListVo, err = h.NewList(s)
		if err != nil {
			return s, err
		}
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

// Values retain the inferred SqlParameter(name, string) contract, including
// numeric target columns and siteid. SQL conversion belongs to the DAL boundary.
type WAPBaseSiteModifyWMLInfoParameter struct {
	Name, Value legacy.Text
}

const WAPBaseSiteModifyWMLInfoUpdateSQL = "update [user] set sitename=@sitename,MaxPerPage_Default=@MaxPerPage_Default,MaxPerPage_Content=@MaxPerPage_Content,MaxFileSize=@MaxFileSize,UpFileType=@UpFileType,CharFilter=@CharFilter,UAFilter=@UAFilter,MailServer=@MailServer,MailServerPassWord=@MailServerPassWord,sitemoneyname=@sitemoneyname,sitetype=@sitetype where userid=@siteid "

type WAPBaseSiteModifyWMLInfoPageSteps struct {
	RequestValue        func(legacy.Text) (legacy.Text, error)
	UserText            func(any, string) (legacy.Text, error)
	UserNumber          func(any, string) (int64, error)
	UserDate            func(any, string) (legacy.CLRDateTimeValue, error)
	Int64Text           func(int64) (legacy.Text, error)
	DateText            func(legacy.CLRDateTimeValue) (legacy.Text, error)
	IndexOf             WAPCultureIndexOf
	GetLang             func(legacy.Text) (legacy.Text, error)
	IsCheckUserManager  func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	NewStringParameter  func(legacy.Text, legacy.Text) (*WAPBaseSiteModifyWMLInfoParameter, error)
	Config              func(legacy.Text) (legacy.Text, error)
	GetConnectionString func(legacy.Text) (any, error)
	ExecuteNonQuery     func(any, int32, legacy.Text, []*WAPBaseSiteModifyWMLInfoParameter) (int64, error)
	NewSiteTypeBLL      func(legacy.Text) (any, error)
	GetSiteTypes        func(any) (*WAPSiteTypeList, error)
	ExceptionText       func(error) (legacy.Text, error)
	ErrorToString       func(legacy.Text) (legacy.Text, error)
	IsPending           func(error) bool
}

func LoadWAPBaseSiteModifyWMLInfo(s *WAPBaseSiteModifyWMLInfoState, base WAPHomepageSteps, page WAPBaseSiteModifyWMLInfoPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBaseSiteModifyWMLInfoPage(s, page)
}

type wapBaseSiteInfoRun struct {
	p WAPBaseSiteModifyWMLInfoPageSteps
}

func (r wapBaseSiteInfoRun) need(ok bool, name string) {
	if !ok {
		wapBookActionMust(false, wapBaseSiteModifyWMLInfoPending(name))
	}
}

func (r wapBaseSiteInfoRun) text(model any, name string) legacy.Text {
	get := r.p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	return wapBookActionMust(get(model, name))
}

func (r wapBaseSiteInfoRun) number(model any, name string) legacy.Text {
	get := r.p.UserNumber
	if get == nil {
		get = WAPUserModelAccessors().UserNumber
	}
	v := wapBookActionMust(get(model, name))
	format := r.p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	return wapBookActionMust(format(v))
}

func (r wapBaseSiteInfoRun) date(model any) legacy.CLRDateTimeValue {
	if r.p.UserDate != nil {
		return wapBookActionMust(r.p.UserDate(model, "endTime"))
	}
	m, ok := model.(*WAPUserModel)
	if !ok || m == nil {
		if wapNullModelReference(model) {
			return wapBookActionMust(legacy.CLRDateTimeValue{}, legacy.ErrCLRNullString)
		}
		return wapBookActionMust(legacy.CLRDateTimeValue{}, wapBaseSiteModifyWMLInfoPending("user_Model date getter"))
	}
	v := wapBookActionMust(m.Get("endTime"))
	d, ok := v.(time.Time)
	r.need(ok, "user_Model endTime type")
	return wapBookActionMust(legacy.CLRBusinessDateTime(d, 0))
}

func (r wapBaseSiteInfoRun) lang(value string) legacy.Text {
	r.need(r.p.GetLang != nil, "GetLang")
	return wapBookActionMust(r.p.GetLang(legacy.TextFromString(value)))
}

func wapBaseSiteInfoReference(v legacy.Text) legacy.Text {
	if v == nil {
		return wapBookActionMust(legacy.Text(nil), legacy.ErrCLRNullString)
	}
	return v
}

func LoadWAPBaseSiteModifyWMLInfoPage(s *WAPBaseSiteModifyWMLInfoState, p WAPBaseSiteModifyWMLInfoPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapBaseSiteInfoRun{p}
	r.need(p.RequestValue != nil, "GetRequestValue(action)")
	s.Action = wapBookActionMust(p.RequestValue(legacy.TextFromString("action")))
	id := s.UserID
	level := r.text(s.User, "managerlvl")
	back := concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	r.need(p.IsCheckUserManager != nil, "IsCheckUserManager")
	wapBookActionMust(true, p.IsCheckUserManager(id, level, legacy.Text{}, back))
	if textEqual(s.Action, "gomod") {
		inner := submitWAPBaseSiteModifyWMLInfo(s, p)
		if inner != nil {
			if errors.Is(inner, ErrWAPBaseSiteModifyWMLInfoPending) || p.IsPending != nil && p.IsPending(inner) {
				return inner
			}
			r.need(p.ExceptionText != nil, "catch Exception.ToString")
			v := wapBookActionMust(p.ExceptionText(inner))
			r.need(p.ErrorToString != nil, "catch WapTool.ErrorToString")
			s.ERROR = wapBookActionMust(p.ErrorToString(v))
		}
	}

	// The post-submit display intentionally rereads the original live siteVo.
	s.SiteName = r.text(s.Site, "sitename")
	s.SiteSpace = r.number(s.Site, "sitespace")
	s.MySpace = r.number(s.Site, "myspace")
	if r.date(s.Site).Ticks != 0 {
		d := r.date(s.Site)
		format := p.DateText
		if format == nil {
			format = func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
				return legacy.FormatCLRMembershipDateZhCN(legacy.TextFromString("{0:yyyy-MM-dd}"), v)
			}
		}
		date := wapBookActionMust(format(d))
		days := r.number(s.Site, "isValid")
		s.EndTime = concatWAPGateText(date, legacy.TextFromString("("), days, r.lang("\u5929|\u5929|days"), legacy.TextFromString(")"))
	} else {
		s.EndTime = r.lang("\u65e0\u671f\u9650|\u65e0\u671f\u9650|forever")
	}
	s.SiteMoneyName = wapBaseSiteInfoReference(r.text(s.Site, "sitemoneyname"))
	s.MaxPerPageDefault = r.number(s.Site, "MaxPerPage_Default")
	s.MaxPerPageContent = r.number(s.Site, "MaxPerPage_Content")
	s.MaxFileSize = r.number(s.Site, "MaxFileSize")
	s.UpFileType = r.text(s.Site, "UpFileType")
	s.CharFilter = wapBaseSiteInfoReference(r.text(s.Site, "CharFilter"))
	s.MailServer = r.text(s.Site, "MailServer")
	s.MailServerPassWord = r.text(s.Site, "MailServerPassWord")
	s.SiteType = r.number(s.Site, "sitetype")
	s.UAFilter = r.text(s.Site, "UAFilter")
	wapBaseSiteInfoReference(s.UAFilter)
	r.need(p.IndexOf != nil, "UAFilter.IndexOf CurrentCulture")
	if wapBookActionMust(p.IndexOf(s.UAFilter, legacy.TextFromString("_"))) >= 0 {
		s.UAFilter = wapBaseSiteInfoSplit(r.text(s.Site, "UAFilter"), 0)
		s.IPFilter = wapBaseSiteInfoSplit(r.text(s.Site, "UAFilter"), 1)
	}
	r.need(p.NewSiteTypeBLL != nil, "new sitetype_BLL(saved a)")
	bll := wapBookActionMust(p.NewSiteTypeBLL(s.InstanceName))
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	r.need(p.GetSiteTypes != nil, "sitetype_BLL.GetListVoALL")
	s.ListVo = wapBookActionMust(p.GetSiteTypes(bll))
	return nil
}

func wapBaseSiteInfoSplit(v legacy.Text, index int32) legacy.Text {
	v = wapBaseSiteInfoReference(v)
	start, part := 0, int32(0)
	for i, unit := range v {
		if unit != '_' {
			continue
		}
		if part == index {
			return append(legacy.Text{}, v[start:i]...)
		}
		part++
		start = i + 1
	}
	if part == index {
		return append(legacy.Text{}, v[start:]...)
	}
	return wapBookActionMust(legacy.Text(nil), &WAPCountDataIndexError{Collection: "split", Index: index})
}

func submitWAPBaseSiteModifyWMLInfo(s *WAPBaseSiteModifyWMLInfoState, p WAPBaseSiteModifyWMLInfoPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	r := wapBaseSiteInfoRun{p}
	s.SiteName = wapBookActionMust(p.RequestValue(legacy.TextFromString("sitename")))
	if len(wapBaseSiteInfoReference(s.SiteName)) > 50 {
		s.SiteName = append(legacy.Text{}, s.SiteName[:50]...)
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"sitemoneyname", &s.SiteMoneyName}, {"MaxPerPage_Default", &s.MaxPerPageDefault}, {"MaxPerPage_Content", &s.MaxPerPageContent}, {"MaxFileSize", &s.MaxFileSize}, {"UpFileType", &s.UpFileType}, {"IPFilter", &s.IPFilter}, {"charfilter", &s.CharFilter}, {"UAFilter", &s.UAFilter}, {"MailServer", &s.MailServer}} {
		*f.out = wapBookActionMust(p.RequestValue(legacy.TextFromString(f.name)))
	}
	if len(wapBaseSiteInfoReference(s.MailServer)) > 4000 {
		s.MailServer = append(legacy.Text{}, s.MailServer[:4000]...)
	}
	s.MailServerPassWord = wapBookActionMust(p.RequestValue(legacy.TextFromString("MailServerPassWord")))
	s.SiteType = wapBookActionMust(p.RequestValue(legacy.TextFromString("sitetype")))
	s.UAFilter = concatWAPGateText(s.UAFilter, legacy.TextFromString("_"), s.IPFilter)
	for _, value := range []func() legacy.Text{func() legacy.Text { return s.SiteName }, func() legacy.Text { return s.SiteMoneyName }, func() legacy.Text { return s.MaxPerPageDefault }, func() legacy.Text { return s.MaxPerPageContent }, func() legacy.Text { return s.MaxFileSize }} {
		if len(wapBaseSiteInfoReference(value()).Trim()) == 0 {
			s.INFO = legacy.TextFromString("NULL")
			return nil
		}
	}
	parameters := make([]*WAPBaseSiteModifyWMLInfoParameter, 12)
	newParameter := p.NewStringParameter
	if newParameter == nil {
		newParameter = func(name, value legacy.Text) (*WAPBaseSiteModifyWMLInfoParameter, error) {
			return &WAPBaseSiteModifyWMLInfoParameter{Name: name, Value: value}, nil
		}
	}
	for i, f := range []struct {
		name  string
		value func() legacy.Text
	}{{"@sitename", func() legacy.Text { return s.SiteName }}, {"@MaxPerPage_Default", func() legacy.Text { return s.MaxPerPageDefault }}, {"@MaxPerPage_Content", func() legacy.Text { return s.MaxPerPageContent }}, {"@MaxFileSize", func() legacy.Text { return s.MaxFileSize }}, {"@UpFileType", func() legacy.Text { return s.UpFileType }}, {"@CharFilter", func() legacy.Text { return s.CharFilter }}, {"@UAFilter", func() legacy.Text { return s.UAFilter }}, {"@MailServer", func() legacy.Text { return s.MailServer }}, {"@MailServerPassWord", func() legacy.Text { return s.MailServerPassWord }}, {"@sitemoneyname", func() legacy.Text { return s.SiteMoneyName }}, {"@sitetype", func() legacy.Text { return s.SiteType }}, {"@siteid", func() legacy.Text { return s.SiteID }}} {
		parameters[i] = wapBookActionMust(newParameter(legacy.TextFromString(f.name), f.value()))
	}
	r.need(p.Config != nil, "fresh GetAppString(InstanceName)")
	instance := wapBookActionMust(p.Config(legacy.TextFromString("InstanceName")))
	r.need(p.GetConnectionString != nil, "fresh GetConnectionString")
	owner := wapBookActionMust(p.GetConnectionString(instance))
	r.need(p.ExecuteNonQuery != nil, "ExecuteNonQuery")
	wapBookActionMust(p.ExecuteNonQuery(owner, 1, legacy.TextFromString(WAPBaseSiteModifyWMLInfoUpdateSQL), parameters))
	s.INFO = legacy.TextFromString("OK")
	return nil
}
