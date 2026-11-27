package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

// All adjacent stages share this live frame, not copied page/model views.
// Opaque model/BLL references retain full DAL identity; none is a Principal.
type WAPLoadBodyState struct {
	*SIDReadState
	LinkPaths              WAPLinkPagePaths
	PageStatics            *WAPPageStaticValues
	CSS                    *WAPCSSBuffer
	Site, User, BLL        any
	Class                  *WAPClassModel
	SID2, SID, Nickname, R legacy.Text
	ClassID, HostPrefix    legacy.Text
	HTTPStart, IP, UA      legacy.Text
	VersionValues          []legacy.Text
	OpenRedirect           legacy.Text
	Random                 WAPChromeRandom
	WML                    *WAPWMLContext
	GlobalTop, GlobalDown  legacy.Text
	NonVIPTop, NonVIPDown  legacy.Text
	InOpen                 legacy.Text
	DeleteOnlineInterval   legacy.Text
	SelfAuthorization      WAPSelfAuthorizationState
	Children               *WAPClassList
	Body                   *legacy.Text
	Output                 legacy.Text
}

type WAPPageResponse struct {
	Set      func(WAPResponseProperty) error
	Cookies  func() (*WAPSiteGateCookies, error)
	Redirect func(legacy.Text) error
	Write    func(legacy.Text) error
	End      func() error
}

type WAPBodyUserSteps struct {
	LookupUser func(bll any, userID, siteID legacy.Text) (any, error)
	UserText   func(model any, property string) (legacy.Text, error)
	UserNumber func(model any, property string) (int64, error)
	SetText    func(model any, property string, value legacy.Text) error
	SetNumber  func(model any, property string, value int64) error
	GetLang    func(legacy.Text) (legacy.Text, error)
}

type WAPLoadBodySteps struct {
	deferReferenceCSS bool
	LookupCSS         func(site, cs legacy.Text) (*WAPCSSBuffer, error)
	Clock             func() (time.Time, error)
	RequestValue      func(legacy.Text) (legacy.Text, error)
	CheckSite         func(site any, ipUA, userID legacy.Text) (legacy.Text, error)
	Response          func() (*WAPPageResponse, error)
	ShowTip           func(message, url legacy.Text) error
	StartsWith        WAPCultureStartsWith
	User              WAPBodyUserSteps
	GuestPresentation func(*WAPLoadBodyState, WAPBodyUserSteps) error
}

var ErrWAPLoadBodyPending = errors.New("PageWap response/account body dependency is pending")

func wapLoadBodyPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPLoadBodyPending, name)
}

// An adapter returning (*UserInfo)(nil) as any is still a CLR null model
// reference. Do not accidentally send it down the non-null member branch.
func wapNullModelReference(model any) bool {
	if model == nil {
		return true
	}
	value := reflect.ValueOf(model)
	return value.Kind() == reflect.Pointer && value.IsNil()
}

func wapBodyCookieClear(response func() (*WAPPageResponse, error), hostPrefix legacy.Text) error {
	if response == nil {
		return wapLoadBodyPending("response")
	}
	r, err := response()
	if err != nil {
		return err
	}
	if r == nil {
		return legacy.ErrCLRNullString
	}
	if r.Cookies == nil {
		return wapLoadBodyPending("response Cookies")
	}
	cookies, err := r.Cookies()
	if err != nil {
		return err
	}
	name := concatWAPGateText(legacy.TextFromString("sid"), hostPrefix)
	if cookies == nil {
		return legacy.ErrCLRNullString
	}
	if cookies.Get == nil {
		return wapLoadBodyPending("response cookie indexer")
	}
	cookie, err := cookies.Get(name)
	if err != nil {
		return err
	}
	if cookie == nil {
		return legacy.ErrCLRNullString
	}
	if cookie.SetValue == nil {
		return wapLoadBodyPending("response cookie Value")
	}
	return cookie.SetValue(legacy.Text{})
}

// This original state152 interval operates on full objects shared with adjacent
// stages. Getters/setters are not collapsed into copied user/site field views.
func applyWAPBodyUserGate(s *WAPLoadBodyState, hostPrefix legacy.Text, p WAPLoadBodySteps) (WAPUserGateNext, error) {
	text := legacy.TextFromString
	u := p.User
	getText := func(model any, name string) (legacy.Text, error) {
		if wapNullModelReference(model) {
			return nil, legacy.ErrCLRNullString
		}
		if u.UserText == nil {
			return nil, wapLoadBodyPending("get " + name)
		}
		return u.UserText(model, name)
	}
	setText := func(model any, name string, value legacy.Text) error {
		if wapNullModelReference(model) {
			return legacy.ErrCLRNullString
		}
		if u.SetText == nil {
			return wapLoadBodyPending("set " + name)
		}
		return u.SetText(model, name, value)
	}
	setNumber := func(model any, name string, value int64) error {
		if wapNullModelReference(model) {
			return legacy.ErrCLRNullString
		}
		if u.SetNumber == nil {
			return wapLoadBodyPending("set " + name)
		}
		return u.SetNumber(model, name, value)
	}
	if textEqual(s.UserID, "0") {
		if u.GetLang == nil {
			return WAPUserGateStopped, wapLoadBodyPending("GetLang")
		}
		guest, err := u.GetLang(text("\u6e38\u5ba2|\u904a\u5ba2|Anonymous"))
		if err != nil {
			return WAPUserGateStopped, err
		}
		s.Nickname = concatWAPGateText(guest, s.R)
		if err := setNumber(s.User, "userid", 0); err != nil {
			return WAPUserGateStopped, err
		}
		if err := setText(s.User, "nickname", s.Nickname); err != nil {
			return WAPUserGateStopped, err
		}
		if err := setText(s.User, "managerlvl", text("02")); err != nil {
			return WAPUserGateStopped, err
		}
		if err := setNumber(s.User, "SessionTimeout", 0); err != nil {
			return WAPUserGateStopped, err
		}
		if p.GuestPresentation != nil {
			if err := p.GuestPresentation(s, u); err != nil {
				return WAPUserGateStopped, err
			}
		}
		return WAPUserGateGuestNext, nil
	}
	if wapNullModelReference(s.BLL) {
		return WAPUserGateStopped, legacy.ErrCLRNullString
	}
	if u.LookupUser == nil {
		return WAPUserGateStopped, wapLoadBodyPending("getUserInfo")
	}
	user, err := u.LookupUser(s.BLL, s.UserID, s.SiteID)
	if err != nil {
		return WAPUserGateStopped, err
	}
	if wapNullModelReference(user) {
		user = nil
	}
	s.User = user
	var message legacy.Text
	if wapNullModelReference(user) {
		if err := wapBodyCookieClear(p.Response, hostPrefix); err != nil {
			return WAPUserGateStopped, err
		}
		message = concatWAPGateText(text("\u4f1a\u5458ID:"), s.UserID, text("\u4e0d\u5b58\u5728\uff0c\u8bf7<a href=\""), s.HTTPStart,
			text("waplogin.aspx?siteid="), s.SiteID, text("&amp;sid="), s.SID2, text("\">\u91cd\u65b0\u767b\u5f55</a>\u6216<a href=\""), s.HTTPStart,
			text("wapindex.aspx?siteid="), s.SiteID, text("&amp;sid="), s.SID2, text("\">\u8fd4\u56de\u9996\u9875</a>\uff01"))
	} else {
		if u.UserNumber == nil {
			return WAPUserGateStopped, wapLoadBodyPending("get LockUser")
		}
		locked, err := u.UserNumber(s.User, "LockUser")
		if err != nil {
			return WAPUserGateStopped, err
		}
		if locked == 1 {
			mobile, err := getText(s.Site, "mobile")
			if err != nil {
				return WAPUserGateStopped, err
			}
			email, err := getText(s.Site, "email")
			if err != nil {
				return WAPUserGateStopped, err
			}
			message = concatWAPGateText(text("\u6b64\u4f1a\u5458\u5df2\u88ab\u9501\u5b9a\uff0c\u8bf7\u8054\u7cfb\u672c\u7ad9\u7ad9\u957f\uff01<b>TEL:"), mobile, text(" Email:"), email, text("</b>"))
		} else {
			stored, err := getText(s.User, "SidTimeOut")
			if err != nil {
				return WAPUserGateStopped, err
			}
			expected, err := legacy.CLRLowerZhCN(stored)
			if err != nil {
				return WAPUserGateStopped, err
			}
			actual, err := legacy.CLRLowerZhCN(s.SessionID)
			if err != nil {
				return WAPUserGateStopped, err
			}
			if slices.Equal(expected, actual) {
				return WAPUserGateMemberUA, nil
			}
			s.SID1 = legacy.Text{}
			if err := wapBodyCookieClear(p.Response, hostPrefix); err != nil {
				return WAPUserGateStopped, err
			}
			message = concatWAPGateText(text("\u8eab\u4efd\u5931\u6548\u4e86\uff0c\u8bf7\u91cd\u65b0\u767b\u5f55\u7f51\u7ad9\uff01<a href=\""), s.HTTPStart,
				text("waplogin.aspx?siteid="), s.SiteID, text("&amp;sid="), s.SID2, text("\">\u70b9\u51fb\u6b64\u767b\u5f55</a>"))
		}
	}
	if p.ShowTip == nil {
		return WAPUserGateStopped, wapLoadBodyPending("member tip")
	}
	if err := p.ShowTip(message, legacy.Text{}); err != nil {
		return WAPUserGateStopped, err
	}
	return WAPUserGateMemberUA, nil
}

// Continuous original state39-to-state201 interval, NOT a whole page loader.
// Earlier Source/Prelude/Read/Defaults and later class/license/tail stages are
// mandatory before an HTTP page response may be emitted.
func LoadWAPBody(s *WAPLoadBodyState, hostPrefix legacy.Text, p WAPLoadBodySteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	acquire := p.Response
	response := func() (*WAPPageResponse, error) {
		if acquire == nil {
			return nil, wapLoadBodyPending("response")
		}
		return acquire()
	}
	p.Response = response
	prepare := WAPResponsePrepare{LookupCSS: p.LookupCSS, Clock: p.Clock, Acquire: response, deferReferenceCSS: p.deferReferenceCSS}
	if err := prepare.Prepare(s); err != nil {
		return err
	}
	if err := ApplyWAPSiteGate(s, hostPrefix, WAPSiteGateSteps{RequestValue: p.RequestValue, CheckSite: p.CheckSite,
		Response: p.Response, ShowTip: p.ShowTip, StartsWith: p.StartsWith}); err != nil {
		return err
	}
	next, err := applyWAPBodyUserGate(s, hostPrefix, p)
	if err != nil {
		return err
	}
	return ApplyWAPUASID(s, next, WAPUASIDSteps{UserText: p.User.UserText})
}
