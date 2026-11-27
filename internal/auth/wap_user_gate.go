package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

// These are mutable field views for the isolated PageWap interval, not a
// replacement for full DAL hydration or a successfully authenticated Principal.
type WAPUserGateData struct {
	UserID, SessionTimeout, LockUser   int64
	Nickname, ManagerLevel, SIDTimeOut legacy.Text
}

type WAPUserGateSite struct{ Mobile, Email legacy.Text }

type WAPUserGateState struct {
	*SIDReadState
	User                         *WAPUserGateData
	Site                         *WAPUserGateSite
	SID2, Nickname, HTTPStart, R legacy.Text
}

type WAPUserGateNext uint8

const (
	WAPUserGateStopped WAPUserGateNext = iota
	WAPUserGateMemberUA
	WAPUserGateGuestNext
)

type WAPUserGate struct {
	LookupUser func(userID, siteID legacy.Text) (*WAPUserGateData, error)
	GetLang    func(legacy.Text) (legacy.Text, error)
	// CookieValue must implement response Cookies[name].Value assignment,
	// including indexer failure, without discarding other cookie attributes.
	CookieValue func(name, value legacy.Text) error
	// An HTTP adapter must signal Response.End/nonlocal termination as an error.
	// nil means ShowTipInfo returned, NOT that a failed identity is authorized.
	ShowTip func(message, url legacy.Text) error
}

var ErrWAPUserGateNull = errors.New("legacy user gate model was null")

// Apply restores states 152/49/65/175/179/13/47/219/33 only. Its return value
// describes the original next block; neither nil error nor MemberUA authorizes
// login. Site checks and redirects precede this interval, UA/rendering follow it.
func (p WAPUserGate) Apply(s *WAPUserGateState, hostPrefix legacy.Text) (WAPUserGateNext, error) {
	if s == nil || s.SIDReadState == nil || p.LookupUser == nil || p.GetLang == nil || p.CookieValue == nil || p.ShowTip == nil {
		return WAPUserGateStopped, errors.New("WAP user gate dependencies are missing")
	}
	if textEqual(s.UserID, "0") {
		guest, err := p.GetLang(legacy.TextFromString("\u6e38\u5ba2|\u904a\u5ba2|Anonymous"))
		if err != nil {
			return WAPUserGateStopped, err
		}
		s.Nickname = concatWAPGateText(guest, s.R)
		if s.User == nil {
			return WAPUserGateStopped, ErrWAPUserGateNull
		}
		s.User.UserID = 0
		s.User.Nickname = s.Nickname
		s.User.ManagerLevel = legacy.TextFromString("02")
		s.User.SessionTimeout = 0
		return WAPUserGateGuestNext, nil
	}
	user, err := p.LookupUser(s.UserID, s.SiteID)
	if err != nil {
		return WAPUserGateStopped, err
	}
	s.User = user
	var message legacy.Text
	if user == nil {
		if err := p.CookieValue(concatWAPGateText(legacy.TextFromString("sid"), hostPrefix), legacy.Text{}); err != nil {
			return WAPUserGateStopped, err
		}
		message = concatWAPGateText(legacy.TextFromString("\u4f1a\u5458ID:"), s.UserID, legacy.TextFromString("\u4e0d\u5b58\u5728\uff0c\u8bf7<a href=\""),
			s.HTTPStart, legacy.TextFromString("waplogin.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID2,
			legacy.TextFromString("\">\u91cd\u65b0\u767b\u5f55</a>\u6216<a href=\""), s.HTTPStart, legacy.TextFromString("wapindex.aspx?siteid="),
			s.SiteID, legacy.TextFromString("&amp;sid="), s.SID2, legacy.TextFromString("\">\u8fd4\u56de\u9996\u9875</a>\uff01"))
	} else if user.LockUser == 1 {
		if s.Site == nil {
			return WAPUserGateStopped, ErrWAPUserGateNull
		}
		message = concatWAPGateText(legacy.TextFromString("\u6b64\u4f1a\u5458\u5df2\u88ab\u9501\u5b9a\uff0c\u8bf7\u8054\u7cfb\u672c\u7ad9\u7ad9\u957f\uff01<b>TEL:"),
			s.Site.Mobile, legacy.TextFromString(" Email:"), s.Site.Email, legacy.TextFromString("</b>"))
	} else {
		expected, err := legacy.CLRLowerZhCN(user.SIDTimeOut)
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
		if err := p.CookieValue(concatWAPGateText(legacy.TextFromString("sid"), hostPrefix), legacy.Text{}); err != nil {
			return WAPUserGateStopped, err
		}
		message = concatWAPGateText(legacy.TextFromString("\u8eab\u4efd\u5931\u6548\u4e86\uff0c\u8bf7\u91cd\u65b0\u767b\u5f55\u7f51\u7ad9\uff01<a href=\""),
			s.HTTPStart, legacy.TextFromString("waplogin.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID2,
			legacy.TextFromString("\">\u70b9\u51fb\u6b64\u767b\u5f55</a>"))
	}
	if err := p.ShowTip(message, legacy.Text{}); err != nil {
		return WAPUserGateStopped, err
	}
	return WAPUserGateMemberUA, nil
}

func concatWAPGateText(parts ...legacy.Text) legacy.Text {
	result := legacy.Text{}
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}
