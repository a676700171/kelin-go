package auth

import (
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

type WAPLoginUserSteps struct {
	NewRandom     func() (WAPChromeRandom, error)
	SetSID        func(savedLogin any, site, user int64, digest legacy.Text) error
	NewUA         func(instance legacy.Text) (any, error)
	FindUA        func(savedUA any, id int64) (*MobileUA, error)
	Host          func() (legacy.Text, error)
	CookieExpires func(name legacy.Text, value time.Time) error
	CookieValue   func(name, value legacy.Text) error
	SessionSID1   func(legacy.Text) error
	Now           func() (time.Time, error)
}

// This mutates the derived login identity only. PageWap's hidden User and the
// request's original Visit identity deliberately remain unchanged.
func LoadWAPLoginUser(s *WAPLoginState, p WAPLoginUserSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	a := s.LoginUser
	if a == nil {
		s.INFO = t("NOTEXIST")
		return nil
	}
	stored, err := legacy.CLRLowerZhCN(t(a.Password))
	if err != nil {
		return err
	}
	submitted, err := legacy.CLRLowerZhCN(s.LoginPass)
	if err != nil {
		return err
	}
	if !slices.Equal(stored, submitted) {
		digest, err := legacy.MD5Text(s.LoginPass)
		if err != nil {
			return err
		}
		digest, err = legacy.CLRLowerZhCN(digest)
		if err != nil {
			return err
		}
		if !slices.Equal(stored, digest) {
			s.INFO = t("PASSERR")
		}
	}
	if a.LockUser == 1 {
		s.INFO = t("USERLOCK")
	}
	if !textEqual(s.INFO, "") {
		return nil
	}
	if p.NewRandom == nil {
		return wapLoginPagePending("checkUser new Random")
	}
	random, err := p.NewRandom()
	if err != nil {
		return err
	}
	if random == nil {
		return legacy.ErrCLRNullString
	}
	nonce, err := random.NextRange(5000, 99999)
	if err != nil {
		return err
	}
	password := t(a.Password)
	length := 4
	if len(password) >= 5 {
		length = 6
	}
	if len(password) < length {
		return legacy.ErrLegacySubstring
	}
	s.SessID, err = legacy.MD5Text(append(t(strconv.FormatInt(a.UserID, 10)), password[:length]...))
	if err != nil {
		return err
	}
	token, err := legacy.EncodeSIDPayload(s.SiteID.String() + "_" + strconv.Itoa(nonce) + "_" + strconv.FormatInt(a.UserID, 10) + "_0_" + s.SessID.String())
	if err != nil {
		return err
	}
	site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
	if err != nil {
		return err
	}
	if p.SetSID == nil {
		return wapLoginPagePending("checkUser saved bll.SetUserSID")
	}
	if err := p.SetSID(s.LoginBLL, site, a.UserID, s.SessID); err != nil {
		return err
	}
	numeric, err := legacy.CLRIsNumericZhCN(t(a.MailServerUserName))
	if err != nil {
		return err
	}
	if numeric {
		if p.NewUA == nil || p.FindUA == nil {
			return wapLoginPagePending("checkUser independent UA BLL")
		}
		owner, err := p.NewUA(s.LoginInstanceName)
		if err != nil {
			return err
		}
		id, err := legacy.ParseCLRInt64ZhCN(t(a.MailServerUserName))
		if err != nil {
			return err
		}
		ua, err := p.FindUA(owner, id)
		if err != nil {
			return err
		}
		if ua != nil {
			s.MyUA, s.Width = t(a.MailServerUserName), t(strconv.FormatInt(ua.WidthPX, 10))
		}
	}
	s.INFO = t("OK")
	if p.Host == nil {
		return wapLoginPagePending("checkUser Request.HTTP_HOST")
	}
	host, err := p.Host()
	if err != nil {
		return err
	}
	if host == nil {
		return legacy.ErrCLRNullString
	}
	s.SID2 = concatWAPGateText(t("-"), s.Ver, t("-"), s.CS, t("-"), s.Lang, t("-"), s.MyUA, t("-"), s.Width)
	s.SID = append(t(token), s.SID2...)
	if p.CookieValue == nil {
		return wapLoginPagePending("checkUser Response.Cookie.Value")
	}
	if !textEqual(s.SaveSID, "1") {
		name := t("sid")
		for _, unit := range host {
			if unit == '.' {
				break
			}
			name = append(name, unit)
		}
		if p.Now == nil || p.CookieExpires == nil {
			return wapLoginPagePending("checkUser Cookie.Expires")
		}
		now, err := p.Now()
		if err != nil {
			return err
		}
		expires, err := legacy.AddLegacyYear(now)
		if err != nil {
			return err
		}
		if err := p.CookieExpires(name, expires); err != nil {
			return err
		}
		if err := p.CookieValue(name, s.SID); err != nil {
			return err
		}
	} else {
		if err := p.CookieValue(append(t("sid"), s.SiteID...), t("")); err != nil {
			return err
		}
		if p.SessionSID1 == nil {
			return wapLoginPagePending("checkUser Session.sid1")
		}
		if err := p.SessionSID1(t(token)); err != nil {
			return err
		}
		s.SID = s.SID2
	}
	if s.WML == nil {
		return legacy.ErrCLRNullString
	}
	s.WML.SID = s.SID
	s.INFO = t("OK")
	return nil
}
