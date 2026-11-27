package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPMessageListDelPending = errors.New("original bbs/MessageList_del dependency is pending")

func wapMessageListDelPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPMessageListDelPending, name)
}

type WAPMessageListDelState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, Key, Types, ID, BackURL, INFO, Page legacy.Text
}

type wapMessageListDelConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPMessageListDelState, string, legacy.Text) error
	Base   func(*WAPMessageListDelState) (*WAPLoadBodyState, error)
}

func NewWAPMessageListDelState(config func(legacy.Text) (legacy.Text, error)) (*WAPMessageListDelState, error) {
	return newWAPMessageListDelState(&wapMessageListDelConstructorHooks{Config: config})
}

func newWAPMessageListDelState(h *wapMessageListDelConstructorHooks) (*WAPMessageListDelState, error) {
	s := &WAPMessageListDelState{}
	if h == nil || h.Config == nil {
		return s, wapMessageListDelPending("GetAppString(InstanceName)")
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
	}{{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"condition", &s.Condition}, {"ERROR", &s.ERROR}, {"key", &s.Key}, {"types", &s.Types}, {"id", &s.ID}, {"backurl", &s.BackURL}, {"INFO", &s.INFO}, {"page", &s.Page}} {
		*f.out = legacy.Text{}
		if h.Store != nil {
			if err := h.Store(s, f.name, *f.out); err != nil {
				return s, err
			}
		}
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPMessageListDelPageSteps struct {
	RequestValue, QueryGet, FormGet, URLDecode, URLtoWAP func(legacy.Text) (legacy.Text, error)
	IsNumeric                                            func(legacy.Text) (bool, error)
	ParseInt64                                           func(legacy.Text) (int64, error)
	Int64Text                                            func(int64) (legacy.Text, error)
	IsLogin                                              func(legacy.Text, legacy.Text) error
	UpdateSQL                                            func(any, legacy.Text) error
}

func LoadWAPMessageListDel(s *WAPMessageListDelState, base WAPHomepageSteps, page WAPMessageListDelPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPMessageListDelPage(s, page)
}

func LoadWAPMessageListDelPage(s *WAPMessageListDelState, p WAPMessageListDelPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return wapMessageListDelPending("GetRequestValue(action)")
	}
	v, err := p.RequestValue(legacy.TextFromString("action"))
	if err != nil {
		return err
	}
	s.Action = v
	if p.QueryGet == nil {
		return wapMessageListDelPending("Request.QueryString.Get")
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"backurl", &s.BackURL}, {"id", &s.ID}, {"page", &s.Page}, {"types", &s.Types}, {"backurl", &s.BackURL}} {
		v, err = p.QueryGet(legacy.TextFromString(f.name))
		if err != nil {
			return err
		}
		*f.out = v
	}
	if err := wapMessageBackURL(&s.BackURL, func() legacy.Text { return s.SiteID }, p.FormGet, p.URLDecode, p.URLtoWAP, wapMessageListDelPending); err != nil {
		return err
	}
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	ok, err := numeric(s.ID)
	if err != nil {
		return err
	}
	if !ok {
		s.ID = legacy.TextFromString("0")
	}
	if p.IsLogin == nil {
		return wapMessageListDelPending("IsLogin")
	}
	if err := p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	if textEqual(s.Action, "godel") {
		return DeleteWAPMessageList(s, p)
	}
	if textEqual(s.Action, "godelall") {
		return DeleteAllWAPMessageList(s, p)
	}
	return nil
}

func DeleteWAPMessageList(s *WAPMessageListDelState, p WAPMessageListDelPageSteps) error {
	return wapDeleteMessageList(s, p, false)
}

func DeleteAllWAPMessageList(s *WAPMessageListDelState, p WAPMessageListDelPageSteps) error {
	return wapDeleteMessageList(s, p, true)
}

func wapDeleteMessageList(s *WAPMessageListDelState, p WAPMessageListDelPageSteps, all bool) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	outbox := all && textEqual(s.Types, "2")
	owner := s.BLL
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	site, err := parse(s.SiteID)
	if err != nil {
		return err
	}
	user, err := parse(s.UserID)
	if err != nil {
		return err
	}
	var id int64
	if !all {
		id, err = parse(s.ID)
		if err != nil {
			return err
		}
	}
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	siteText, err := format(site)
	if err != nil {
		return err
	}
	userText, err := format(user)
	if err != nil {
		return err
	}
	sql := concatWAPGateText(legacy.TextFromString("delete  from wap_message where siteid="), siteText)
	if all {
		clause := " and isnew<2 and touserid="
		if outbox {
			clause = " and isnew=2 and touserid="
		}
		sql = concatWAPGateText(sql, legacy.TextFromString(clause), userText)
	} else {
		idText, err := format(id)
		if err != nil {
			return err
		}
		sql = concatWAPGateText(sql, legacy.TextFromString(" and touserid="), userText, legacy.TextFromString(" and id="), idText)
	}
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	if p.UpdateSQL == nil {
		return wapMessageListDelPending("MainBll.UpdateSQL(delete)")
	}
	if err := p.UpdateSQL(owner, sql); err != nil {
		return err
	}
	s.INFO = legacy.TextFromString("OK")
	return nil
}
