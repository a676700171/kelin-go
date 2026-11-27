package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPLogoutPending = errors.New("original WapLogout dependency is pending")

func wapLogoutPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPLogoutPending, name) }

type WAPLogoutStaticValues struct {
	InstanceName legacy.Text
	Connection   any
}

func InitWAPLogoutStatics(s *WAPLogoutStaticValues, config func(legacy.Text) (legacy.Text, error), connection func(legacy.Text) (any, error)) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	if config == nil {
		return wapLogoutPending("static GetAppString(InstanceName)")
	}
	instance, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	s.InstanceName = instance
	if connection == nil {
		return wapLogoutPending("static GetConnectionString")
	}
	s.Connection, err = connection(s.InstanceName)
	return err
}

type WAPLogoutState struct {
	*WAPLoadBodyState
	IsGO legacy.Text
}

type wapLogoutConstructorHooks struct {
	Store func(*WAPLogoutState, string, legacy.Text) error
	Base  func(*WAPLogoutState) (*WAPLoadBodyState, error)
}

func NewWAPLogoutState() (*WAPLogoutState, error) { return newWAPLogoutState(nil) }
func newWAPLogoutState(h *wapLogoutConstructorHooks) (*WAPLogoutState, error) {
	s := &WAPLogoutState{IsGO: legacy.Text{}}
	if h != nil && h.Store != nil {
		if err := h.Store(s, "isGO", s.IsGO); err != nil {
			return s, err
		}
	}
	if h != nil && h.Base != nil {
		var err error
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPLogoutPageSteps struct {
	Static          *WAPLogoutStaticValues
	IsLogin         func(legacy.Text, legacy.Text) error
	RequestValue    func(legacy.Text) (legacy.Text, error)
	ExecuteNonQuery func(any, int32, legacy.Text) error
	HTTPHost        func() (legacy.Text, error)
	SetCookieValue  func(legacy.Text, legacy.Text) error
	SetSessionText  func(legacy.Text, legacy.Text) error
	Redirect        func(legacy.Text) error
}

func LoadWAPLogout(s *WAPLogoutState, base WAPHomepageSteps, page WAPLogoutPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLogoutPage(s, page)
}

func LoadWAPLogoutPage(s *WAPLogoutState, p WAPLogoutPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(ok bool, name string) {
		if !ok {
			panic(wapBookActionFailure{wapLogoutPending(name)})
		}
	}
	t := legacy.TextFromString
	need(p.IsLogin != nil, "IsLogin")
	wapBookActionMust(true, p.IsLogin(s.UserID, concatWAPGateText(t("waplogout.aspx?siteid="), s.SiteID)))
	need(p.RequestValue != nil, "GetRequestValue(isGO)")
	s.IsGO = wapBookActionMust(p.RequestValue(t("isGO")))
	if !textEqual(s.IsGO, "OK") {
		return nil
	}
	need(p.Static != nil, "static fields")
	need(p.ExecuteNonQuery != nil, "ExecuteNonQuery")
	connection := p.Static.Connection
	sql := concatWAPGateText(t("delete from [fcount] where userid="), s.UserID)
	wapBookActionMust(true, p.ExecuteNonQuery(connection, 1, sql))
	connection = p.Static.Connection
	sql = concatWAPGateText(t("update [user] set SidTimeOut=null where userid="), s.UserID)
	wapBookActionMust(true, p.ExecuteNonQuery(connection, 1, sql))
	need(p.HTTPHost != nil, "Request.ServerVariables[HTTP_HOST]")
	host := wapBookActionMust(p.HTTPHost())
	if host == nil {
		return legacy.ErrCLRNullString
	}
	first := host
	for i, unit := range host {
		if unit == '.' {
			first = host[:i]
			break
		}
	}
	name := concatWAPGateText(t("sid"), first)
	need(p.SetCookieValue != nil, "Response.Cookies[name].Value")
	wapBookActionMust(true, p.SetCookieValue(name, t("")))
	need(p.SetSessionText != nil, "Session[sid1]")
	wapBookActionMust(true, p.SetSessionText(t("sid1"), t("")))
	need(p.Redirect != nil, "Response.Redirect")
	return p.Redirect(concatWAPGateText(s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&sid="), s.SID2))
}
