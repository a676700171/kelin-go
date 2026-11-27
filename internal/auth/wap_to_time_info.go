package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPToTimeInfoPending = errors.New("original bbs/toTimeInfo dependency is pending")

type WAPToTimeInfoState struct {
	*WAPLoadBodyState
	INFO, ERROR, BackURL legacy.Text
}

func NewWAPToTimeInfoState() *WAPToTimeInfoState {
	s := &WAPToTimeInfoState{INFO: legacy.Text{}, ERROR: legacy.Text{}, BackURL: legacy.Text{}}
	s.WAPLoadBodyState = newWAPBaseState()
	return s
}

type WAPToTimeInfoPageSteps struct {
	Query, Form         func(legacy.Text) (legacy.Text, error)
	URLDecode, URLToWAP func(legacy.Text) (legacy.Text, error)
}

func LoadWAPToTimeInfo(s *WAPToTimeInfoState, base WAPHomepageSteps, p WAPToTimeInfoPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPToTimeInfoPage(s, p)
}

func LoadWAPToTimeInfoPage(s *WAPToTimeInfoState, p WAPToTimeInfoPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	read := func(call func(legacy.Text) (legacy.Text, error), value legacy.Text, stage string) legacy.Text {
		if call == nil {
			panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPToTimeInfoPending, stage)})
		}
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
	return nil
}
