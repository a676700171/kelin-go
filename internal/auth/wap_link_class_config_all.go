package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPLinkClassConfigAllState struct {
	*WAPLoadBodyState
	InstanceName, Action, Page, INFO, ERROR legacy.Text
	Ad                                      *WAPAdShowModel
	Top                                     [8]legacy.Text
}

type wapLinkClassConfigAllConstructorHooks struct {
	Store func(*WAPLinkClassConfigAllState, string, any) error
	Base  func(*WAPLinkClassConfigAllState) (*WAPLoadBodyState, error)
}

func NewWAPLinkClassConfigAllState(config func(legacy.Text) (legacy.Text, error)) (*WAPLinkClassConfigAllState, error) {
	return newWAPLinkClassConfigAllState(config, nil)
}

func newWAPLinkClassConfigAllState(config func(legacy.Text) (legacy.Text, error), h *wapLinkClassConfigAllConstructorHooks) (*WAPLinkClassConfigAllState, error) {
	s := &WAPLinkClassConfigAllState{}
	if config == nil {
		return s, fmt.Errorf("%w: ClassConfigAll GetAppString(InstanceName)", ErrWAPLinkPending)
	}
	value, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = value
	store := func(name string, value any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", value); err != nil {
		return s, err
	}
	s.Ad = nil
	if err := store("adVo", s.Ad); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"page", &s.Page}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}} {
		*field.out = legacy.TextFromString("")
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
	}
	for i := range s.Top {
		s.Top[i] = legacy.TextFromString("")
		if err := store("top"+strconv.Itoa(i), s.Top[i]); err != nil {
			return s, err
		}
	}
	if h != nil && h.Base != nil {
		base, err := h.Base(s)
		if err != nil {
			return s, err
		}
		s.WAPLoadBodyState = base
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, nil
}

type WAPLinkClassConfigAllPageSteps struct {
	RequestValue          func(legacy.Text) (legacy.Text, error)
	ClassText             func(*WAPClassModel, string) (legacy.Text, error)
	UserText              func(any, string) (legacy.Text, error)
	Query                 func() (legacy.Text, error)
	CheckManager          func(legacy.Text, legacy.Text, legacy.Text) error
	SiteDefault           func(legacy.Text, int32) (legacy.Text, error)
	IsNumeric             func(legacy.Text) (bool, error)
	MainBLL               func(*WAPLinkClassConfigAllState) (any, error)
	UpdateSQL             func(any, legacy.Text) (int64, error)
	ExceptionString       func(error) (legacy.Text, error)
	IsPending, IsTerminal func(error) bool
}

func LoadWAPLinkClassConfigAll(s *WAPLinkClassConfigAllState, base WAPHomepageSteps, p WAPLinkClassConfigAllPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkClassConfigAllPage(s, p)
}

func LoadWAPLinkClassConfigAllPage(s *WAPLinkClassConfigAllState, p WAPLinkClassConfigAllPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	read := func(name string) legacy.Text {
		wapLinkNeed(p.RequestValue != nil, "ClassConfigAll GetRequestValue("+name+")")
		return wapBookActionMust(p.RequestValue(x(name)))
	}
	class := func(name string) legacy.Text {
		model := s.Class
		if model == nil {
			wapBookActionMustError(legacy.ErrCLRNullString)
		}
		if p.ClassText != nil {
			return wapBookActionMust(p.ClassText(model, name))
		}
		if name == "adminusername" {
			return model.Admin
		}
		return model.SmallImg
	}
	s.Action = read("action")
	s.Page = read("page")
	admin := class("adminusername")
	wapLinkNeed(p.Query != nil, "ClassConfigAll GetUrlQueryString")
	back := wapBookActionMust(p.Query())
	wapLinkNeed(p.CheckManager != nil, "ClassConfigAll CheckManagerLvl03")
	wapBookActionMustError(p.CheckManager(x("03"), admin, back))
	get := p.SiteDefault
	if get == nil {
		get = func(value legacy.Text, index int32) (legacy.Text, error) {
			return legacy.WAPSiteDefault(value, index), nil
		}
	}
	// Each original call reloads classVo and smallimg; do not snapshot all slots.
	for i := range s.Top {
		value := class("smallimg")
		s.Top[i] = wapBookActionMust(get(value, int32(i)))
	}
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	for _, item := range []struct {
		index    int
		fallback string
	}{{0, "1"}, {1, "1"}, {2, "1"}, {3, "0"}, {5, "0"}} {
		if !wapBookActionMust(numeric(s.Top[item.index])) {
			s.Top[item.index] = x(item.fallback)
		}
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	inner := loadWAPLinkClassConfigAllMutation(s, p, read)
	if inner == nil || errors.Is(inner, ErrWAPLinkPending) || errors.Is(inner, ErrWAPClassTotalPending) || wapBookListUnfinished(inner, p.IsPending) || p.IsTerminal != nil && p.IsTerminal(inner) {
		return inner
	}
	if p.ExceptionString == nil {
		return fmt.Errorf("%w: ClassConfigAll uncaptured Exception.ToString: %w", ErrWAPLinkPending, inner)
	}
	s.ERROR = wapBookActionMust(p.ExceptionString(inner))
	return nil
}

func loadWAPLinkClassConfigAllMutation(s *WAPLinkClassConfigAllState, p WAPLinkClassConfigAllPageSteps, read func(string) legacy.Text) (err error) {
	defer wapBookActionRecover(&err)
	x, cat := legacy.TextFromString, concatWAPGateText
	for i := range s.Top {
		s.Top[i] = read("top" + strconv.Itoa(i))
	}
	text := cat(s.Top[0], x("|"), s.Top[1], x("|"), s.Top[2], x("|"), s.Top[3], x("|"), s.Top[4], x("|"), s.Top[5], x("|"), s.Top[6], x("|"), s.Top[7])
	all := textEqual(read("chkall"), "yes")
	if all {
		level := func() legacy.Text {
			user := s.User
			if wapNullModelReference(user) {
				wapBookActionMustError(legacy.ErrCLRNullString)
			}
			get := p.UserText
			if get == nil {
				get = WAPUserModelAccessors().UserText
			}
			return wapBookActionMust(get(user, "managerlvl"))
		}
		if !textEqual(level(), "00") && !textEqual(level(), "01") {
			s.INFO = x("OK")
			return nil
		}
	}
	owner := s.BLL
	if p.MainBLL != nil {
		owner = wapBookActionMust(p.MainBLL(s))
	}
	sql := cat(x("update [class] set smallimg='"), text, x("' where userid="), s.SiteID)
	if all {
		sql = cat(sql, x(" and typeid =(select top 1 typeid from [systype] where typepath='link/index.aspx')"))
	} else {
		sql = cat(sql, x(" and classid="), s.ClassID)
	}
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.UpdateSQL != nil, "ClassConfigAll MainBll.UpdateSQL")
	wapBookActionMust(p.UpdateSQL(owner, sql))
	s.INFO = x("OK")
	return nil
}
