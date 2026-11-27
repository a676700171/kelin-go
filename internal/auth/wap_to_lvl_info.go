package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPToLvlInfoPending = errors.New("original bbs/toLvlInfo dependency is pending")

type WAPToLvlInfoState struct {
	*WAPLoadBodyState
	INFO, ERROR, BackURL legacy.Text
	LvlMoney             int64
}

type wapToLvlInfoConstructorHooks struct {
	Store func(*WAPToLvlInfoState, string, any) error
	Base  func(*WAPToLvlInfoState) (*WAPLoadBodyState, error)
}

func NewWAPToLvlInfoState() *WAPToLvlInfoState {
	s, _ := newWAPToLvlInfoState(nil)
	return s
}

func newWAPToLvlInfoState(h *wapToLvlInfoConstructorHooks) (*WAPToLvlInfoState, error) {
	s := &WAPToLvlInfoState{}
	store := func(name string, value any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"backurl", &s.BackURL}} {
		*field.out = legacy.Text{}
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
	}
	s.LvlMoney = 0
	if err := store("lvlmoney", s.LvlMoney); err != nil {
		return s, err
	}
	if h != nil && h.Base != nil {
		var err error
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPToLvlInfoPageSteps struct {
	Query, Form         func(legacy.Text) (legacy.Text, error)
	URLDecode, URLToWAP func(legacy.Text) (legacy.Text, error)
	SiteText            func(any, string) (legacy.Text, error)
	Regular             func(legacy.Text, int32) (int64, error)
}

func LoadWAPToLvlInfo(s *WAPToLvlInfoState, base WAPHomepageSteps, p WAPToLvlInfoPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPToLvlInfoPage(s, p)
}

func LoadWAPToLvlInfoPage(s *WAPToLvlInfoState, p WAPToLvlInfoPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(present bool, stage string) {
		if !present {
			panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPToLvlInfoPending, stage)})
		}
	}
	read := func(call func(legacy.Text) (legacy.Text, error), value legacy.Text, stage string) legacy.Text {
		need(call != nil, stage)
		return wapBookActionMust(call(value))
	}
	x := legacy.TextFromString
	s.BackURL = read(p.Query, x("backurl"), "QueryString.Get")
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		s.BackURL = read(p.Form, x("backurl"), "Form.Get")
	}
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		s.BackURL = concatWAPGateText(x("myfile.aspx?siteid="), s.SiteID)
	}
	s.BackURL = read(p.URLDecode, s.BackURL, "UrlDecode")
	s.BackURL = read(p.URLToWAP, s.BackURL, "URLtoWAP")
	need(p.SiteText != nil, "siteVo.lvlRegular")
	value := wapBookActionMust(p.SiteText(s.Site, "lvlRegular"))
	need(p.Regular != nil, "getLvLRegular")
	s.LvlMoney = wapBookActionMust(p.Regular(value, 10))
	return nil
}
