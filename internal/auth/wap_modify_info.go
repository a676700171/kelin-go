package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPModifyInfoPending = errors.New("original bbs/ModifyInfo dependency is pending")

func wapModifyInfoPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPModifyInfoPending, name) }

type WAPModifyInfoState struct {
	*WAPLoadBodyState
	InstanceName, INFO, ERROR, AiHao, QQ legacy.Text
}

type wapModifyInfoConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPModifyInfoState, string, legacy.Text) error
	Base   func(*WAPModifyInfoState) (*WAPLoadBodyState, error)
}

func NewWAPModifyInfoState(config func(legacy.Text) (legacy.Text, error)) (*WAPModifyInfoState, error) {
	return newWAPModifyInfoState(&wapModifyInfoConstructorHooks{Config: config})
}

func newWAPModifyInfoState(h *wapModifyInfoConstructorHooks) (*WAPModifyInfoState, error) {
	s := &WAPModifyInfoState{}
	if h == nil || h.Config == nil {
		return s, wapModifyInfoPending("constructor GetAppString(InstanceName)")
	}
	value, err := h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = value
	if h.Store != nil {
		if err := h.Store(s, "a", value); err != nil {
			return s, err
		}
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"aihao", &s.AiHao}, {"qq", &s.QQ}} {
		*field.out = legacy.Text{}
		if h.Store != nil {
			if err := h.Store(s, field.name, *field.out); err != nil {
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

type WAPModifyInfoPageSteps struct {
	RequestValue        func(legacy.Text) (legacy.Text, error)
	IsLogin             func(legacy.Text, legacy.Text) error
	NeedPasswordToAdmin func() error
	UserText            func(any, string) (legacy.Text, error)
	SetText             func(any, string, legacy.Text) error
	SetNumber           func(any, string, int64) error
	ParseInt64          func(legacy.Text) (int64, error)
	UpdateUserWAP       func(any, any) error
	ExceptionText       func(error) (legacy.Text, error)
	ErrorToString       func(legacy.Text) (legacy.Text, error)
	IsPending           func(error) bool
}

func LoadWAPModifyInfo(s *WAPModifyInfoState, base WAPHomepageSteps, page WAPModifyInfoPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifyInfoPage(s, page)
}

func wapPersonalEditSplit(value legacy.Text, index int) legacy.Text {
	part := 0
	start := 0
	for i, c := range value {
		if c != '_' {
			continue
		}
		if part == index {
			return append(legacy.Text{}, value[start:i]...)
		}
		part++
		start = i + 1
	}
	return append(legacy.Text{}, value[start:]...)
}

func LoadWAPModifyInfoPage(s *WAPModifyInfoState, p WAPModifyInfoPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.IsLogin == nil {
		return wapModifyInfoPending("IsLogin")
	}
	if err := p.IsLogin(s.UserID, concatWAPGateText(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)); err != nil {
		return err
	}
	if p.NeedPasswordToAdmin == nil {
		return wapModifyInfoPending("needPassWordToAdmin")
	}
	if err := p.NeedPasswordToAdmin(); err != nil {
		return err
	}
	if p.RequestValue == nil {
		return wapModifyInfoPending("GetRequestValue(action)")
	}
	action, err := p.RequestValue(legacy.TextFromString("action"))
	if err != nil {
		return err
	}
	get := p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	value, err := get(s.User, "aihao")
	if err != nil {
		return err
	}
	s.AiHao = wapPersonalEditSplit(concatWAPGateText(value, legacy.TextFromString("___")), 0)
	value, err = get(s.User, "aihao")
	if err != nil {
		return err
	}
	s.QQ = wapPersonalEditSplit(concatWAPGateText(value, legacy.TextFromString("___")), 1)
	if !textEqual(action, "gomod") {
		return nil
	}
	err = submitWAPModifyInfo(s, p, get)
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrWAPModifyInfoPending) || (p.IsPending != nil && p.IsPending(err)) {
		return err
	}
	if p.ExceptionText == nil {
		return wapModifyInfoPending("catch Exception.ToString")
	}
	value, err = p.ExceptionText(err)
	if err != nil {
		return err
	}
	if p.ErrorToString == nil {
		return wapModifyInfoPending("catch WapTool.ErrorToString")
	}
	value, err = p.ErrorToString(value)
	if err != nil {
		return err
	}
	s.ERROR = value
	return nil
}

func submitWAPModifyInfo(s *WAPModifyInfoState, p WAPModifyInfoPageSteps, get func(any, string) (legacy.Text, error)) error {
	setText, setNumber := p.SetText, p.SetNumber
	access := WAPUserModelAccessors()
	if setText == nil {
		setText = access.SetText
	}
	if setNumber == nil {
		setNumber = access.SetNumber
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = func(v legacy.Text) (int64, error) {
			if v == nil {
				return 0, legacy.ErrCLRNullString
			}
			return legacy.ParseInt64(v.String())
		}
	}
	for _, name := range []string{"sex", "age"} {
		model := s.User
		value, err := p.RequestValue(legacy.TextFromString(name))
		if err != nil {
			return err
		}
		number, err := parse(value)
		if err != nil {
			return err
		}
		if err := setNumber(model, name, number); err != nil {
			return err
		}
	}
	for _, name := range []string{"mobile", "email", "remark", "shenggao", "tizhong", "xingzuo", "fenfuo", "zhiye", "city"} {
		model := s.User
		value, err := p.RequestValue(legacy.TextFromString(name))
		if err != nil {
			return err
		}
		if err := setText(model, name, value); err != nil {
			return err
		}
	}
	value, err := p.RequestValue(legacy.TextFromString("aihao"))
	if err != nil {
		return err
	}
	s.AiHao = value
	value, err = p.RequestValue(legacy.TextFromString("qq"))
	if err != nil {
		return err
	}
	s.QQ = value
	if err := setText(s.User, "aihao", concatWAPGateText(s.AiHao, legacy.TextFromString("_"), s.QQ)); err != nil {
		return err
	}
	remark, err := get(s.User, "remark")
	if err != nil {
		return err
	}
	if remark == nil {
		return legacy.ErrCLRNullString
	}
	if len(remark) > 200 {
		model := s.User
		remark, err = get(s.User, "remark")
		if err != nil {
			return err
		}
		if remark == nil {
			return legacy.ErrCLRNullString
		}
		if len(remark) < 200 {
			return wapModifyInfoPending("changed remark Substring length")
		}
		if err := setText(model, "remark", append(legacy.Text{}, remark[:200]...)); err != nil {
			return err
		}
	}
	bll, user := s.BLL, s.User
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.UpdateUserWAP == nil {
		return wapModifyInfoPending("MainBll.UpdateUser_WAP")
	}
	if err := p.UpdateUserWAP(bll, user); err != nil {
		return err
	}
	s.INFO = legacy.TextFromString("OK")
	return nil
}
