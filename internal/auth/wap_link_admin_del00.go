package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPLinkAdminDel00State struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, Page, INFO, ToSiteID legacy.Text
}

type wapLinkAdminDel00ConstructorHooks struct {
	Store func(*WAPLinkAdminDel00State, string, any) error
	Base  func(*WAPLinkAdminDel00State) (*WAPLoadBodyState, error)
}

func NewWAPLinkAdminDel00State(config func(legacy.Text) (legacy.Text, error)) (*WAPLinkAdminDel00State, error) {
	return newWAPLinkAdminDel00State(config, nil)
}

func newWAPLinkAdminDel00State(config func(legacy.Text) (legacy.Text, error), h *wapLinkAdminDel00ConstructorHooks) (*WAPLinkAdminDel00State, error) {
	s := &WAPLinkAdminDel00State{}
	if config == nil {
		return s, fmt.Errorf("%w: Delete00 GetAppString(InstanceName)", ErrWAPLinkPending)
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
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"page", &s.Page}, {"INFO", &s.INFO}, {"tositeid", &s.ToSiteID}} {
		*field.out = legacy.TextFromString("")
		if err := store(field.name, *field.out); err != nil {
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

type WAPLinkAdminDel00PageSteps struct {
	RequestValue          func(legacy.Text) (legacy.Text, error)
	UserText              func(any, string) (legacy.Text, error)
	Query                 func() (legacy.Text, error)
	SuperAdmin            func(legacy.Text, legacy.Text, legacy.Text) error
	MainBLL               func(*WAPLinkAdminDel00State) (any, error)
	ParseInt64            func(legacy.Text) (int64, error)
	Int64Text             func(int64) (legacy.Text, error)
	UpdateSQL             func(any, legacy.Text) (int64, error)
	ExceptionString       func(error) (legacy.Text, error)
	IsPending, IsTerminal func(error) bool
}

func LoadWAPLinkAdminDel00(s *WAPLinkAdminDel00State, base WAPHomepageSteps, p WAPLinkAdminDel00PageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkAdminDel00Page(s, p)
}

func LoadWAPLinkAdminDel00Page(s *WAPLinkAdminDel00State, p WAPLinkAdminDel00PageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	userid, user := s.UserID, s.User
	if wapNullModelReference(user) {
		return legacy.ErrCLRNullString
	}
	getter := p.UserText
	if getter == nil {
		getter = WAPUserModelAccessors().UserText
	}
	lvl := wapBookActionMust(getter(user, "managerlvl"))
	wapLinkNeed(p.Query != nil, "Delete00 GetUrlQueryString")
	back := wapBookActionMust(p.Query())
	wapLinkNeed(p.SuperAdmin != nil, "Delete00 IsCheckSuperAdmin")
	wapBookActionMustError(p.SuperAdmin(userid, lvl, back))
	read := func(key string) legacy.Text {
		wapLinkNeed(p.RequestValue != nil, "Delete00 GetRequestValue("+key+")")
		return wapBookActionMust(p.RequestValue(x(key)))
	}
	// Delete00 checks permission before any of its four derived request reads.
	s.Action = read("action")
	s.ID = read("id")
	s.Page = read("page")
	s.ToSiteID = read("tositeid")
	if !textEqual(s.Action, "godel") {
		return nil
	}
	inner := loadWAPLinkAdminDel00Mutation(s, p)
	if inner == nil || errors.Is(inner, ErrWAPLinkPending) || errors.Is(inner, ErrWAPClassTotalPending) || wapBookListUnfinished(inner, p.IsPending) || p.IsTerminal != nil && p.IsTerminal(inner) {
		return inner
	}
	if p.ExceptionString == nil {
		return fmt.Errorf("%w: Delete00 uncaptured Exception.ToString: %w", ErrWAPLinkPending, inner)
	}
	s.INFO = wapBookActionMust(p.ExceptionString(inner))
	return nil
}

func loadWAPLinkAdminDel00Mutation(s *WAPLinkAdminDel00State, p WAPLinkAdminDel00PageSteps) (err error) {
	defer wapBookActionRecover(&err)
	owner := s.BLL
	if p.MainBLL != nil {
		owner = wapBookActionMust(p.MainBLL(s))
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	id := wapBookActionMust(parse(s.ID))
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	number := wapBookActionMust(format(id))
	sql := concatWAPGateText(legacy.TextFromString("delete from wap_link where id="), number)
	// callvirt checks the saved receiver only after the SQL RHS has completed.
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.UpdateSQL != nil, "Delete00 MainBll.UpdateSQL")
	wapBookActionMust(p.UpdateSQL(owner, sql))
	s.INFO = legacy.TextFromString("OK")
	return nil
}
