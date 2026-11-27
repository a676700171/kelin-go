package auth

import (
	"errors"
	"fmt"
	"math"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPMessageListPending = errors.New("original bbs/MessageList dependency is pending")

func wapMessageListPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPMessageListPending, name)
}

type WAPMessageListState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, Key, Types, BackURL, LinkTOP legacy.Text
	List                                                                          *WAPMessageList
	KK, Index, Total, PageSize, CurrentPage                                       int64
}

type wapMessageListConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPMessageListState, string, any) error
	Base   func(*WAPMessageListState) (*WAPLoadBodyState, error)
}

func NewWAPMessageListState(config func(legacy.Text) (legacy.Text, error)) (*WAPMessageListState, error) {
	return newWAPMessageListState(&wapMessageListConstructorHooks{Config: config})
}

func newWAPMessageListState(h *wapMessageListConstructorHooks) (*WAPMessageListState, error) {
	s := &WAPMessageListState{}
	if h == nil || h.Config == nil {
		return s, wapMessageListPending("constructor GetAppString(InstanceName)")
	}
	v, err := h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	store := func(name string, value any) error {
		if h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	s.InstanceName = v
	if err := store("a", v); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"condition", &s.Condition}, {"ERROR", &s.ERROR}, {"key", &s.Key}, {"types", &s.Types}, {"backurl", &s.BackURL}, {"linkTOP", &s.LinkTOP}} {
		*f.out = legacy.Text{}
		if err := store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	s.List = nil
	if err := store("listVo", s.List); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *int64
		v    int64
	}{{"kk", &s.KK, 1}, {"index", &s.Index, 0}, {"total", &s.Total, 0}, {"pageSize", &s.PageSize, 10}, {"CurrentPage", &s.CurrentPage, 1}} {
		*f.out = f.v
		if err := store(f.name, f.v); err != nil {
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

type WAPMessageListPageSteps struct {
	RequestValue, QueryGet, FormGet, URLDecode, URLtoWAP, Trim, URLEncode func(legacy.Text) (legacy.Text, error)
	IsLogin                                                               func(legacy.Text, legacy.Text) error
	SiteNumber                                                            func(any, string) (int64, error)
	ConvertInt32                                                          func(int64) (int32, error)
	ParseInt64                                                            func(legacy.Text) (int64, error)
	NewMessageBLL                                                         func(legacy.Text) (any, error)
	Count                                                                 func(any, legacy.Text) (int32, error)
	CheckCurrentPage                                                      func(int64, int64, int64) (int64, error)
	LinkTOP, Link                                                         func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	GetList                                                               func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int64) (*WAPMessageList, error)
	ExceptionText                                                         func(error) (legacy.Text, error)
	IsPending                                                             func(error) bool
}

func LoadWAPMessageList(s *WAPMessageListState, base WAPHomepageSteps, page WAPMessageListPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPMessageListPage(s, page)
}

func LoadWAPMessageListPage(s *WAPMessageListState, p WAPMessageListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return wapMessageListPending("GetRequestValue(action)")
	}
	action, err := p.RequestValue(legacy.TextFromString("action"))
	if err != nil {
		return err
	}
	s.Action = action
	if p.QueryGet == nil {
		return wapMessageListPending("Request.QueryString.Get(backurl)")
	}
	v, err := p.QueryGet(legacy.TextFromString("backurl"))
	if err != nil {
		return err
	}
	s.BackURL = v
	if err := wapMessageBackURL(&s.BackURL, func() legacy.Text { return s.SiteID }, p.FormGet, p.URLDecode, p.URLtoWAP, wapMessageListPending); err != nil {
		return err
	}
	if p.IsLogin == nil {
		return wapMessageListPending("IsLogin")
	}
	if err := p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	if textEqual(s.Action, "godel") {
		return nil
	}
	return ShowWAPMessageList(s, p)
}

// Query selection happens in each page; only the shared form/default/decode tail
// is reused, retaining callbacks' live writes to the page fields.
func wapMessageBackURL(out *legacy.Text, site func() legacy.Text, form, decode, toWAP func(legacy.Text) (legacy.Text, error), pending func(string) error) error {
	if *out == nil || textEqual(*out, "") {
		if form == nil {
			return pending("Request.Form.Get(backurl)")
		}
		v, err := form(legacy.TextFromString("backurl"))
		if err != nil {
			return err
		}
		*out = v
	}
	if *out == nil || textEqual(*out, "") {
		*out = concatWAPGateText(legacy.TextFromString("myfile.aspx?siteid="), site())
	}
	if decode == nil {
		return pending("HttpUtility.UrlDecode(string)")
	}
	v, err := decode(*out)
	if err != nil {
		return err
	}
	*out = v
	if toWAP == nil {
		return pending("WapTool.URLtoWAP")
	}
	v, err = toWAP(*out)
	if err == nil {
		*out = v
	}
	return err
}

func wapMessageConvertInt32(value int64) (int32, error) {
	if value < math.MinInt32 || value > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(value), nil
}

func ShowWAPMessageList(s *WAPMessageListState, p WAPMessageListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return wapMessageListPending("GetRequestValue(key)")
	}
	v, err := p.RequestValue(legacy.TextFromString("key"))
	if err != nil {
		return err
	}
	s.Key = v
	v, err = p.RequestValue(legacy.TextFromString("types"))
	if err != nil {
		return err
	}
	s.Types = v
	if textEqual(s.Types, "") {
		s.Types = legacy.TextFromString("0")
	}
	s.Condition = concatWAPGateText(legacy.TextFromString(" siteid= "), s.SiteID, legacy.TextFromString(" and touserid="), s.UserID)
	if textEqual(s.Types, "2") {
		s.Condition = concatWAPGateText(s.Condition, legacy.TextFromString(" and isnew=2 "))
	} else {
		s.Condition = concatWAPGateText(s.Condition, legacy.TextFromString(" and isnew < 2 "))
	}
	trim := p.Trim
	if trim == nil {
		trim = wapPersonalEditTrim
	}
	v, err = trim(s.Key)
	if err != nil {
		return err
	}
	if !textEqual(v, "") {
		s.Condition = concatWAPGateText(s.Condition, legacy.TextFromString(" and  title like '%"), s.Key, legacy.TextFromString("%' "))
	}
	err = wapMessageListQuery(s, p)
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrWAPMessageListPending) || errors.Is(err, ErrWAPLoadBodyPending) || errors.Is(err, ErrWAPRequestValuePending) || p.IsPending != nil && p.IsPending(err) {
		return err
	}
	if p.ExceptionText == nil {
		return fmt.Errorf("%w: uncaptured MessageList exception: %w", ErrWAPMessageListPending, err)
	}
	v, failure := p.ExceptionText(err)
	if failure != nil {
		return failure
	}
	s.ERROR = v
	return nil
}

func wapMessageListQuery(s *WAPMessageListState, p WAPMessageListPageSteps) error {
	get := p.SiteNumber
	if get == nil {
		get = WAPUserModelAccessors().UserNumber
	}
	site := s.Site
	if wapNullModelReference(site) {
		return legacy.ErrCLRNullString
	}
	size, err := get(site, "MaxPerPage_Default")
	if err != nil {
		return err
	}
	convert := p.ConvertInt32
	if convert == nil {
		convert = wapMessageConvertInt32
	}
	n, err := convert(size)
	if err != nil {
		return err
	}
	s.PageSize = int64(n)
	if p.NewMessageBLL == nil {
		return wapMessageListPending("wap_message_BLL constructor")
	}
	bll, err := p.NewMessageBLL(s.InstanceName)
	if err != nil {
		return err
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	v, err := p.RequestValue(legacy.TextFromString("getTotal"))
	if err != nil {
		return err
	}
	if !textEqual(v, "") {
		v, err = p.RequestValue(legacy.TextFromString("getTotal"))
		if err != nil {
			return err
		}
		total, err := parse(v)
		if err != nil {
			return err
		}
		s.Total = total
	} else {
		where := s.Condition
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		if p.Count == nil {
			return wapMessageListPending("GetListCount")
		}
		total, err := p.Count(bll, where)
		if err != nil {
			return err
		}
		s.Total = int64(total)
	}
	v, err = p.RequestValue(legacy.TextFromString("page"))
	if err != nil {
		return err
	}
	if !textEqual(v, "") {
		v, err = p.RequestValue(legacy.TextFromString("page"))
		if err != nil {
			return err
		}
		page, err := parse(v)
		if err != nil {
			return err
		}
		s.CurrentPage = page
	}
	if p.CheckCurrentPage == nil {
		return wapMessageListPending("CheckCurrpage")
	}
	page, err := p.CheckCurrentPage(s.Total, s.PageSize, s.CurrentPage)
	if err != nil {
		return err
	}
	s.CurrentPage = page
	s.Index = s.PageSize * (s.CurrentPage - 1)
	encode := p.URLEncode
	if encode == nil {
		encode = func(v legacy.Text) (legacy.Text, error) { return legacy.TextFromString(legacy.URLEncode(v)), nil }
	}
	prefix := concatWAPGateText(s.HTTPStart, legacy.TextFromString("bbs/messagelist.aspx?action=class&amp;siteid="), s.SiteID, legacy.TextFromString("&amp;classid="), s.ClassID, legacy.TextFromString("&amp;types="), s.Types, legacy.TextFromString("&amp;key="))
	key, err := encode(s.Key)
	if err != nil {
		return err
	}
	prefix = concatWAPGateText(prefix, key, legacy.TextFromString("&amp;backurl="))
	back, err := encode(s.BackURL)
	if err != nil {
		return err
	}
	s.LinkURL = concatWAPGateText(prefix, back, legacy.TextFromString("&amp;getTotal="), legacy.TextFromString(strconv.FormatInt(s.Total, 10)), legacy.TextFromString("&amp;sid="), s.SID)
	if p.LinkTOP == nil {
		return wapMessageListPending("GetPageLinkShowTOP")
	}
	v, err = p.LinkTOP(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL)
	if err != nil {
		return err
	}
	s.LinkTOP = v
	// Convert is inside GetPageLink's argument list, after ver and lang reads.
	ver, lang := s.Ver, s.Lang
	n, err = convert(s.Total)
	if err != nil {
		return err
	}
	if p.Link == nil {
		return wapMessageListPending("GetPageLink")
	}
	v, err = p.Link(ver, lang, int64(n), s.PageSize, s.CurrentPage, s.LinkURL)
	if err != nil {
		return err
	}
	s.LinkURL = v
	size, page, where, total := s.PageSize, s.CurrentPage, s.Condition, s.Total
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.GetList == nil {
		return wapMessageListPending("GetListVo")
	}
	list, err := p.GetList(bll, size, page, where, legacy.TextFromString("*"), legacy.TextFromString("id"), total, 1)
	if err == nil {
		s.List = list
	}
	return err
}
