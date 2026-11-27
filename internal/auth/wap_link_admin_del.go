package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPLinkAdminDelState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, Page, INFO legacy.Text
}

func NewWAPLinkAdminDelState(instance legacy.Text) *WAPLinkAdminDelState {
	x := legacy.TextFromString
	return &WAPLinkAdminDelState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), ID: x(""), Page: x(""), INFO: x("")}
}

type WAPLinkAdminDelSteps struct {
	RequestValue          func(legacy.Text) (legacy.Text, error)
	Query                 func() (legacy.Text, error)
	CheckManager          func(legacy.Text, legacy.Text, legacy.Text) error
	NewLink               func(legacy.Text) (any, error)
	Delete                func(any, int64, int64) error
	ExceptionString       func(error) (legacy.Text, error)
	IsPending, IsTerminal func(error) bool
}

func LoadWAPLinkAdminDel(s *WAPLinkAdminDelState, base WAPHomepageSteps, p WAPLinkAdminDelSteps) error {
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkAdminDelPage(s, p)
}

func LoadWAPLinkAdminDelPage(s *WAPLinkAdminDelState, p WAPLinkAdminDelSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	read := func(key string) legacy.Text {
		wapLinkNeed(p.RequestValue != nil, "Delete GetRequestValue("+key+")")
		return wapBookActionMust(p.RequestValue(x(key)))
	}
	s.Action = read("action")
	s.ID = read("id")
	s.Page = read("page")
	// Query evaluation and the full three-argument action are outside the catch.
	if s.Class == nil {
		return legacy.ErrCLRNullString
	}
	admin := s.Class.Admin
	wapLinkNeed(p.Query != nil, "Delete GetUrlQueryString")
	back := wapBookActionMust(p.Query())
	wapLinkNeed(p.CheckManager != nil, "Delete CheckManagerLvl03")
	if err := p.CheckManager(x("03"), admin, back); err != nil {
		return err
	}
	if !textEqual(s.Action, "godel") {
		return nil
	}
	inner := loadWAPLinkAdminDelMutation(s, p)
	if inner == nil || errors.Is(inner, ErrWAPLinkPending) || wapBookListUnfinished(inner, p.IsPending) || p.IsTerminal != nil && p.IsTerminal(inner) {
		return inner
	}
	if p.ExceptionString == nil {
		return fmt.Errorf("%w: Delete Exception.ToString", ErrWAPLinkPending)
	}
	s.INFO = wapBookActionMust(p.ExceptionString(inner))
	return nil
}

func loadWAPLinkAdminDelMutation(s *WAPLinkAdminDelState, p WAPLinkAdminDelSteps) (err error) {
	defer wapBookActionRecover(&err)
	// Constructor precedes both Parse calls; the SQL parameter order is DAL-owned.
	wp := p.NewLink
	wapLinkNeed(wp != nil, "Delete new link BLL")
	owner := wapBookActionMust(wp(s.InstanceName))
	site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.Delete != nil, "link.Delete(siteid,id)")
	if err := p.Delete(owner, site, id); err != nil {
		return err
	}
	s.INFO = legacy.TextFromString("OK")
	return nil
}
