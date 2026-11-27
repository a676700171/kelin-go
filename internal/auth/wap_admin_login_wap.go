package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPLoginWapPending = errors.New("original Admin/LoginWap dependency is pending")

func wapLoginWapPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPLoginWapPending, name)
}

type WAPLoginWapState struct {
	*WAPLoadBodyState
	StrTitle2, StrHTML, StrHTML1, StrHTML2, CName, Msg, BackURL legacy.Text
}

type wapLoginWapConstructorHooks struct {
	Store func(*WAPLoginWapState, string, legacy.Text) error
	Base  func(*WAPLoginWapState) (*WAPLoadBodyState, error)
}

func NewWAPLoginWapState() (*WAPLoginWapState, error) {
	return newWAPLoginWapState(nil)
}

func newWAPLoginWapState(h *wapLoginWapConstructorHooks) (*WAPLoginWapState, error) {
	s := &WAPLoginWapState{}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"strTitle2", &s.StrTitle2}, {"strHtml", &s.StrHTML}, {"strHtml1", &s.StrHTML1}, {"strHtml2", &s.StrHTML2}, {"cname", &s.CName}, {"msg", &s.Msg}, {"backurl", &s.BackURL}} {
		*field.out = legacy.Text{}
		if h != nil && h.Store != nil {
			if err := h.Store(s, field.name, *field.out); err != nil {
				return s, err
			}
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

type WAPLoginWapPageSteps struct {
	QueryGet  func(legacy.Text) (legacy.Text, error)
	FormGet   func(legacy.Text) (legacy.Text, error)
	URLDecode func(legacy.Text) (legacy.Text, error)
	URLtoWAP  func(legacy.Text) (legacy.Text, error)
}

func LoadWAPLoginWap(s *WAPLoginWapState, base WAPHomepageSteps, page WAPLoginWapPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLoginWapPage(s, page)
}

// LoginWap reads the raw collections, not GetRequestValue. Both a missing and
// an explicit empty Form value select MyFile, unlike WapLogin's own default.
func LoadWAPLoginWapPage(s *WAPLoginWapState, p WAPLoginWapPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	key := legacy.TextFromString("backurl")
	if p.QueryGet == nil {
		return wapLoginWapPending("Request.QueryString.Get(backurl)")
	}
	value, err := p.QueryGet(key)
	if err != nil {
		return err
	}
	s.BackURL = value
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		if p.FormGet == nil {
			return wapLoginWapPending("Request.Form.Get(backurl)")
		}
		value, err = p.FormGet(key)
		if err != nil {
			return err
		}
		s.BackURL = value
	}
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		s.BackURL = concatWAPGateText(legacy.TextFromString("myfile.aspx?siteid="), s.SiteID)
	}
	if p.URLDecode == nil {
		return wapLoginWapPending("HttpUtility.UrlDecode(string)")
	}
	value, err = p.URLDecode(s.BackURL)
	if err != nil {
		return err
	}
	s.BackURL = value
	if p.URLtoWAP == nil {
		return wapLoginWapPending("WapTool.URLtoWAP")
	}
	value, err = p.URLtoWAP(s.BackURL)
	if err != nil {
		return err
	}
	s.BackURL = value
	return nil
}
