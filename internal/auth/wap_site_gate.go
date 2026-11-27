package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPSiteGateCookie struct{ SetValue func(legacy.Text) error }
type WAPSiteGateCookies struct {
	Get func(legacy.Text) (*WAPSiteGateCookie, error)
}
type WAPSiteGateResponse = WAPPageResponse

type WAPSiteGateState = WAPLoadBodyState

type WAPSiteGateSteps struct {
	RequestValue func(legacy.Text) (legacy.Text, error)
	CheckSite    func(site any, ipUA, userID legacy.Text) (legacy.Text, error)
	Response     func() (*WAPSiteGateResponse, error)
	// nil means the original call returned. Nonlocal HTTP termination must be
	// an error; ignoring it would continue into the original account gate.
	ShowTip    func(message, url legacy.Text) error
	StartsWith WAPCultureStartsWith
}

var (
	ErrWAPSiteGatePending = errors.New("PageWap site/redirect dependency is pending")
	ErrWAPSiteGateRange   = errors.New("original site redirect array index out of range")
)

func wapSiteGatePending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPSiteGatePending, name)
}

// ApplyWAPSiteGate starts after response preparation's first sid assignment,
// preserving states90..92 until the original state152 account-gate entry.
// It does not run original licensing or c/m network-update routines.
func ApplyWAPSiteGate(s *WAPSiteGateState, hostPrefix legacy.Text, p WAPSiteGateSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	text := legacy.TextFromString
	if p.RequestValue == nil {
		return wapSiteGatePending("request c")
	}
	c, err := p.RequestValue(text("c"))
	if err != nil {
		return err
	}
	response := func() (*WAPSiteGateResponse, error) {
		if p.Response == nil {
			return nil, wapSiteGatePending("response")
		}
		return p.Response()
	}
	if !textEqual(c, "o") {
		if p.CheckSite == nil {
			return wapSiteGatePending("site check")
		}
		site := s.Site
		if wapNullModelReference(site) {
			site = nil
		}
		message, err := p.CheckSite(site, concatWAPGateText(s.IP, text("|"), s.UA), s.UserID)
		if err != nil {
			return err
		}
		if !textEqual(message, "") {
			r, err := response()
			if err != nil {
				return err
			}
			if r == nil {
				return legacy.ErrCLRNullString
			}
			if r.Cookies == nil {
				return wapSiteGatePending("response cookies")
			}
			cookies, err := r.Cookies()
			if err != nil {
				return err
			}
			name := concatWAPGateText(text("sid"), hostPrefix)
			if cookies == nil {
				return legacy.ErrCLRNullString
			}
			if cookies.Get == nil {
				return wapSiteGatePending("cookie indexer")
			}
			cookie, err := cookies.Get(name)
			if err != nil {
				return err
			}
			if cookie == nil {
				return legacy.ErrCLRNullString
			}
			if cookie.SetValue == nil {
				return wapSiteGatePending("cookie Value setter")
			}
			if err := cookie.SetValue(legacy.Text{}); err != nil {
				return err
			}
			message = concatWAPGateText(message, text("<br/>----------<br/>\u6216\u5c1d\u8bd5<a href=\""), s.HTTPStart,
				text("wapindex.aspx?siteid="), s.SiteID, text("&amp;sid="), s.SID2, text("\">\u5237\u65b0\u7f51\u7ad9</a>"))
			if p.ShowTip == nil {
				return wapSiteGatePending("site tip")
			}
			if err := p.ShowTip(message, legacy.Text{}); err != nil {
				return err
			}
		}
	}
	if !textEqual(*wapPageStaticField(s, "KL_Open_Redirect"), "1") {
		return nil
	}
	index := 20
	if !textEqual(s.Ver, "3") {
		if !textEqual(s.Ver, "4") {
			return nil
		}
		index = 21
	}
	value := func() (legacy.Text, error) {
		if s.VersionValues == nil {
			return nil, legacy.ErrCLRNullString
		}
		if index >= len(s.VersionValues) {
			return nil, ErrWAPSiteGateRange
		}
		return s.VersionValues[index], nil
	}
	target, err := value()
	if err != nil {
		return err
	}
	if target == nil {
		return legacy.ErrCLRNullString
	}
	if p.StartsWith == nil {
		return wapSiteGatePending("CLR StartsWith")
	}
	absolute, err := p.StartsWith(target, text("http"))
	if err != nil || !absolute {
		return err
	}
	// CLR acquires Response before reading e[index] again and calling Replace.
	r, err := response()
	if err != nil {
		return err
	}
	target, err = value()
	if err != nil {
		return err
	}
	if target == nil {
		return legacy.ErrCLRNullString
	}
	target = target.Replace("&amp;", "&")
	if r == nil {
		return legacy.ErrCLRNullString
	}
	if r.Redirect == nil {
		return wapSiteGatePending("redirect")
	}
	return r.Redirect(target)
}
