package auth

import "kelin-go/internal/legacy"

type WAPSmallTypeDelState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, Key legacy.Text
	FavTypeID, ID, BackURL, INFO, Page                   legacy.Text
}

type wapSmallTypeDelConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPSmallTypeDelState, string, legacy.Text) error
	Base   func(*WAPSmallTypeDelState) (*WAPLoadBodyState, error)
}

func NewWAPSmallTypeDelState(config func(legacy.Text) (legacy.Text, error)) (*WAPSmallTypeDelState, error) {
	return newWAPSmallTypeDelState(&wapSmallTypeDelConstructorHooks{Config: config})
}

func newWAPSmallTypeDelState(h *wapSmallTypeDelConstructorHooks) (*WAPSmallTypeDelState, error) {
	s := &WAPSmallTypeDelState{}
	if h == nil || h.Config == nil {
		return s, smallTypeListPending("Del constructor InstanceName")
	}
	var err error
	s.InstanceName, err = h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	if h.Store != nil {
		if err = h.Store(s, "a", s.InstanceName); err != nil {
			return s, err
		}
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{
		{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"condition", &s.Condition},
		{"ERROR", &s.ERROR}, {"key", &s.Key}, {"favtypeid", &s.FavTypeID}, {"id", &s.ID},
		{"backurl", &s.BackURL}, {"INFO", &s.INFO}, {"page", &s.Page},
	} {
		*f.out = legacy.Text{}
		if h.Store != nil {
			if err = h.Store(s, f.name, *f.out); err != nil {
				return s, err
			}
		}
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, err
}

type WAPSmallTypeDelPageSteps struct {
	WAPSmallTypeListPageSteps
	Int64Text func(int64) (legacy.Text, error)
	UpdateSQL func(any, legacy.Text) error
}

func LoadWAPSmallTypeDel(s *WAPSmallTypeDelState, base WAPHomepageSteps, p WAPSmallTypeDelPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPSmallTypeDelPage(s, p)
}

func LoadWAPSmallTypeDelPage(s *WAPSmallTypeDelState, p WAPSmallTypeDelPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(ok bool, stage string) {
		if !ok {
			wapBookActionMust(false, smallTypeListPending("Del "+stage))
		}
	}
	need(p.RequestValue != nil, "GetRequestValue(action)")
	s.Action = wapBookActionMust(p.RequestValue(legacy.TextFromString("action")))
	need(p.QueryGet != nil, "QueryString.Get")
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"backurl", &s.BackURL}, {"id", &s.ID}, {"page", &s.Page}, {"favtypeid", &s.FavTypeID}, {"backurl", &s.BackURL}} {
		*f.out = wapBookActionMust(p.QueryGet(legacy.TextFromString(f.name)))
	}
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		need(p.FormGet != nil, "Form.Get(backurl)")
		s.BackURL = wapBookActionMust(p.FormGet(legacy.TextFromString("backurl")))
	}
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		s.BackURL = concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	}
	need(p.URLDecode != nil, "UrlDecode(backurl)")
	s.BackURL = wapBookActionMust(p.URLDecode(s.BackURL))
	need(p.URLtoWAP != nil, "URLtoWAP(backurl)")
	s.BackURL = wapBookActionMust(p.URLtoWAP(s.BackURL))
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if !wapBookActionMust(numeric(s.ID)) {
		s.ID = legacy.TextFromString("0")
	}
	userText := p.UserText
	if userText == nil {
		userText = WAPUserModelAccessors().UserText
	}
	id := s.UserID
	level := wapBookActionMust(userText(s.User, "managerlvl"))
	need(p.IsCheckUserManager != nil, "IsCheckUserManager")
	back := concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	wapBookActionMust(true, p.IsCheckUserManager(id, level, legacy.Text{}, back))
	if textEqual(s.Action, "godel") {
		return DeleteWAPSmallTypeList(s, p)
	}
	if textEqual(s.Action, "godelall") {
		return DeleteAllWAPSmallTypeList(s, p)
	}
	return nil
}

func DeleteWAPSmallTypeList(s *WAPSmallTypeDelState, p WAPSmallTypeDelPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	owner := s.BLL
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	site := wapBookActionMust(format(wapBookActionMust(parse(s.SiteID))))
	sql := concatWAPGateText(legacy.TextFromString("delete  from wap2_smallType where siteid="), site, legacy.TextFromString(" and systype='card' and id="))
	id := wapBookActionMust(format(wapBookActionMust(parse(s.ID))))
	sql = concatWAPGateText(sql, id)
	// CLR checks the already-loaded MainBll receiver after argument evaluation.
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	if p.UpdateSQL == nil {
		return smallTypeListPending("Del saved MainBll.UpdateSQL")
	}
	wapBookActionMust(true, p.UpdateSQL(owner, sql))
	s.INFO = legacy.TextFromString("OK")
	return nil
}

func DeleteAllWAPSmallTypeList(s *WAPSmallTypeDelState, _ WAPSmallTypeDelPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	// The original godelall method is only this assignment, not a bulk DELETE.
	s.INFO = legacy.TextFromString("OK")
	return nil
}
