package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPMessageListViewPending = errors.New("original bbs/MessageList_view dependency is pending")

func wapMessageListViewPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPMessageListViewPending, name)
}

type WAPMessageListViewState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, Key, Types, ID, BackURL, INFO, Page legacy.Text
	Book                                                                                 *WAPMessageRecord
	List                                                                                 *WAPMessageList
}

type wapMessageListViewConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPMessageListViewState, string, any) error
	Base   func(*WAPMessageListViewState) (*WAPLoadBodyState, error)
}

func NewWAPMessageListViewState(config func(legacy.Text) (legacy.Text, error)) (*WAPMessageListViewState, error) {
	return newWAPMessageListViewState(&wapMessageListViewConstructorHooks{Config: config})
}

func newWAPMessageListViewState(h *wapMessageListViewConstructorHooks) (*WAPMessageListViewState, error) {
	s := &WAPMessageListViewState{}
	if h == nil || h.Config == nil {
		return s, wapMessageListViewPending("constructor GetAppString(InstanceName)")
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
	}{{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"condition", &s.Condition}, {"ERROR", &s.ERROR}, {"key", &s.Key}, {"types", &s.Types}, {"id", &s.ID}, {"backurl", &s.BackURL}, {"INFO", &s.INFO}, {"page", &s.Page}} {
		*f.out = legacy.Text{}
		if err := store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	s.Book = NewWAPMessageRecord()
	if err := store("bookVo", s.Book); err != nil {
		return s, err
	}
	s.List = nil
	if err := store("listVo", s.List); err != nil {
		return s, err
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPMessageListViewPageSteps struct {
	RequestValue, QueryGet, FormGet, URLDecode, URLtoWAP func(legacy.Text) (legacy.Text, error)
	IsLogin                                              func(legacy.Text, legacy.Text) error
	IsNumeric                                            func(legacy.Text) (bool, error)
	ParseInt64                                           func(legacy.Text) (int64, error)
	Int64Text                                            func(int64) (legacy.Text, error)
	NewMessageBLL                                        func(legacy.Text) (any, error)
	GetModel                                             func(any, int64) (*WAPMessageRecord, error)
	Model                                                WAPMessageModelSteps
	GetLang                                              func(legacy.Text) (legacy.Text, error)
	ShowTip                                              func(legacy.Text, legacy.Text) error
	UpdateSQL                                            func(any, legacy.Text) error
	GetList                                              func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int64) (*WAPMessageList, error)
}

func LoadWAPMessageListView(s *WAPMessageListViewState, base WAPHomepageSteps, page WAPMessageListViewPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPMessageListViewPage(s, page)
}

func LoadWAPMessageListViewPage(s *WAPMessageListViewState, p WAPMessageListViewPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return wapMessageListViewPending("GetRequestValue(action)")
	}
	v, err := p.RequestValue(legacy.TextFromString("action"))
	if err != nil {
		return err
	}
	s.Action = v
	if p.QueryGet == nil {
		return wapMessageListViewPending("Request.QueryString.Get")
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
	if err := wapMessageBackURL(&s.BackURL, func() legacy.Text { return s.SiteID }, p.FormGet, p.URLDecode, p.URLtoWAP, wapMessageListViewPending); err != nil {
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
		return wapMessageListViewPending("IsLogin")
	}
	if err := p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	if p.NewMessageBLL == nil {
		return wapMessageListViewPending("wap_message_BLL constructor")
	}
	bll, err := p.NewMessageBLL(s.InstanceName)
	if err != nil {
		return err
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	id, err := parse(s.ID)
	if err != nil {
		return err
	}
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.GetModel == nil {
		return wapMessageListViewPending("GetModel")
	}
	book, err := p.GetModel(bll, id)
	if err != nil {
		return err
	}
	s.Book = book
	getNumber := p.Model.Number
	if getNumber == nil {
		getNumber = WAPMessageRecordAccessors().Number
	}
	number := func(m *WAPMessageRecord, name string) (int64, error) {
		if m == nil {
			return 0, legacy.ErrCLRNullString
		}
		return getNumber(m, name)
	}
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	sender, err := number(s.Book, "userid")
	if err != nil {
		return err
	}
	text, err := format(sender)
	if err != nil {
		return err
	}
	allowed := wapPersonalEditEqual(text, s.UserID)
	if !allowed {
		recipient, err := number(s.Book, "touserid")
		if err != nil {
			return err
		}
		text, err = format(recipient)
		if err != nil {
			return err
		}
		allowed = wapPersonalEditEqual(text, s.UserID)
	}
	if !allowed {
		if p.GetLang == nil {
			return wapMessageListViewPending("GetLang(permission)")
		}
		text, err = p.GetLang(legacy.TextFromString("\u4f60\u6ca1\u6709\u6743\u9650\uff01|\u4f60\u6c92\u6709\u6b0a\u9650|You do not have permission"))
		if err != nil {
			return err
		}
		if p.ShowTip == nil {
			return wapMessageListViewPending("ShowTipInfo(permission)")
		}
		if err := p.ShowTip(text, legacy.Text{}); err != nil {
			return err
		}
	}
	isnew, err := number(s.Book, "isnew")
	if err != nil {
		return err
	}
	if isnew == 1 {
		// The main receiver is loaded before Parse(id); the update is id-only.
		owner := s.BLL
		id, err = parse(s.ID)
		if err != nil {
			return err
		}
		text, err = format(id)
		if err != nil {
			return err
		}
		sql := concatWAPGateText(legacy.TextFromString("update wap_message set isnew=0 where id="), text)
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		if p.UpdateSQL == nil {
			return wapMessageListViewPending("MainBll.UpdateSQL(read)")
		}
		if err := p.UpdateSQL(owner, sql); err != nil {
			return err
		}
	}
	prefix := concatWAPGateText(legacy.TextFromString(" siteid="), s.SiteID, legacy.TextFromString(" and  touserid="), s.UserID, legacy.TextFromString(" and userid="))
	sender, err = number(s.Book, "userid")
	if err != nil {
		return err
	}
	text, err = format(sender)
	if err != nil {
		return err
	}
	s.Condition = concatWAPGateText(prefix, text, legacy.TextFromString(" and isnew<2 and  id<>"), s.ID)
	where := s.Condition
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.GetList == nil {
		return wapMessageListViewPending("GetListVo(recent)")
	}
	list, err := p.GetList(bll, 3, 1, where, legacy.TextFromString("*"), legacy.TextFromString("id"), 3, 1)
	if err == nil {
		s.List = list
	}
	return err
}
