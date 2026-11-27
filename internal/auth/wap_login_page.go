package auth

import (
	"fmt"
	"math"

	"kelin-go/internal/legacy"
)

type WAPLoginPageSteps struct {
	Values            func() (legacy.RequestValues, error)
	RequestValue      func(legacy.Text) (legacy.Text, error)
	DeploymentVersion func() (legacy.Text, error)
	IsNumeric         func(legacy.Text) (bool, error)
	ParseInt32        func(legacy.Text) (int32, error)
	ParseInt64        func(legacy.Text) (int64, error)
	FcountFlag        func(site, user, ip legacy.Text) (legacy.Text, error)
	CountFlag         func(legacy.Text) (int32, error)
	UpdateSQL         func(savedMain any, source legacy.Text) (int64, error)
	NewUserBLL        func(legacy.Text) (any, error)
	FindByID          func(savedLogin any, site, id int64) (*Account, error)
	FindByName        func(savedLogin any, site int64, name legacy.Text) (*Account, error)
	CheckUser         func(*WAPLoginState) error
	Visit             func(legacy.Text) error
}

func wapLoginPagePending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPLoginPending, name)
}

func LoadWAPLogin(s *WAPLoginState, base WAPHomepageSteps, p WAPLoginPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLoginPage(s, p)
}

func wapLoginParseInt32(value legacy.Text) (int32, error) {
	number, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil {
		return 0, err
	}
	if number < math.MinInt32 || number > math.MaxInt32 {
		return 0, wapLoginPagePending("Int32.Parse overflow response domain")
	}
	return int32(number), nil
}

// The normal stored flag is ASCII. Wider cultural IndexOf equivalences need
// an explicit CheckStrCount adapter, not an ordinal replacement.
func wapLoginCountFlag(flag legacy.Text) (int32, error) {
	if flag == nil {
		return 0, legacy.ErrCLRNullString
	}
	var count int32
	for _, unit := range flag {
		if unit >= 128 {
			return 0, wapLoginPagePending("CheckStrCount non-ASCII flag")
		}
		if unit == '~' {
			if count == math.MaxInt32 {
				return 0, wapLoginPagePending("CheckStrCount overflow domain")
			}
			count++
		}
	}
	return count, nil
}

// Page_Load has no catch. Keep its partial stores and independent saved
// owners when a reached request, parse, constructor, SQL or helper fails.
func LoadWAPLoginPage(s *WAPLoginState, p WAPLoginPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	text := legacy.TextFromString
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	parse32 := p.ParseInt32
	if parse32 == nil {
		parse32 = wapLoginParseInt32
	}
	parse64 := p.ParseInt64
	if parse64 == nil {
		parse64 = legacy.ParseCLRInt64ZhCN
	}
	isNumeric, err := numeric(s.LoginTime)
	if err != nil {
		return err
	}
	if !isNumeric {
		s.LoginTime = text("0")
	}
	if p.Values == nil {
		return wapLoginPagePending("Request.QueryString/Form backurl")
	}
	values, err := p.Values()
	if err != nil {
		return err
	}
	backURL, err := PrepareWAPBackURL(values, s.SiteID)
	if err != nil {
		return err
	}
	s.BackURL = backURL
	deployment := p.DeploymentVersion
	if deployment == nil {
		deployment = func() (legacy.Text, error) {
			if !s.SelfAuthorization.Active {
				return text("0"), nil
			}
			return text(s.SelfAuthorization.Claims.Version), nil
		}
	}
	version, err := deployment()
	if err != nil {
		return err
	}
	if textEqual(version, "2") {
		s.PD = true
	} else {
		version, err = deployment()
		if err != nil {
			return err
		}
		if textEqual(version, "3") {
			s.PD = true
		}
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"logname", &s.LoginName}, {"logpass", &s.LoginPass}, {"action", &s.Action}, {"savesid", &s.SaveSID}} {
		if p.RequestValue == nil {
			return wapLoginPagePending("GetRequestValue(" + field.name + ")")
		}
		value, err := p.RequestValue(text(field.name))
		if err != nil {
			return err
		}
		*field.out = value
	}
	if s.LoginName == nil {
		return legacy.ErrCLRNullString
	}
	s.LoginName = legacy.CleanWAPCredential(s.LoginName)
	if s.LoginPass == nil {
		return legacy.ErrCLRNullString
	}
	s.LoginPass = legacy.CleanWAPCredential(s.LoginPass)
	if !textEqual(s.Action, "login") {
		return nil
	}
	if p.FcountFlag == nil {
		return wapLoginPagePending("getFcountSubMoneyFlag")
	}
	flag, err := p.FcountFlag(s.SiteID, s.UserID, s.IP)
	if err != nil {
		return err
	}
	limit, err := parse32(s.LoginTime)
	if err != nil {
		return err
	}
	if limit > 0 {
		countFlag := p.CountFlag
		if countFlag == nil {
			countFlag = wapLoginCountFlag
		}
		count, err := countFlag(flag)
		if err != nil {
			return err
		}
		limit, err = parse32(s.LoginTime)
		if err != nil {
			return err
		}
		if count >= limit {
			s.INFO = text("MAXLOGIN")
		} else {
			main := s.BLL
			source := concatWAPGateText(text("update [fcount] set SubMoneyFlag='"), flag, text("~,' where fip='"), s.IP,
				text("' and fuserid="), s.SiteID, text(" and userid="), s.UserID)
			if wapNullModelReference(main) {
				return legacy.ErrCLRNullString
			}
			if p.UpdateSQL == nil {
				return wapLoginPagePending("MainBll.UpdateSQL")
			}
			if _, err := p.UpdateSQL(main, source); err != nil {
				return err
			}
		}
	}
	if p.NewUserBLL == nil {
		return wapLoginPagePending("new user_BLL")
	}
	loginBLL, err := p.NewUserBLL(s.LoginInstanceName)
	if err != nil {
		return err
	}
	s.LoginBLL = loginBLL
	if textEqual(s.LoginName, "") {
		s.INFO = text("IDNULL")
	}
	if textEqual(s.LoginPass, "") {
		s.INFO = text("PASSNULL")
	}
	if textEqual(s.INFO, "") {
		isNumeric, err := numeric(s.LoginName)
		if err != nil {
			return err
		}
		if isNumeric {
			login := s.LoginBLL
			site, err := parse64(s.SiteID)
			if err != nil {
				return err
			}
			id, err := parse64(s.LoginName)
			if err != nil {
				return err
			}
			if wapNullModelReference(login) {
				return legacy.ErrCLRNullString
			}
			if p.FindByID == nil {
				return wapLoginPagePending("user_BLL.GetPassFormID")
			}
			user, err := p.FindByID(login, site, id)
			if err != nil {
				return err
			}
			s.LoginUser = user
		}
		if s.LoginUser == nil {
			login := s.LoginBLL
			site, err := parse64(s.SiteID)
			if err != nil {
				return err
			}
			if wapNullModelReference(login) {
				return legacy.ErrCLRNullString
			}
			if p.FindByName == nil {
				return wapLoginPagePending("user_BLL.GetPassFormUsername")
			}
			user, err := p.FindByName(login, site, s.LoginName)
			if err != nil {
				return err
			}
			s.LoginUser = user
		}
		if p.CheckUser == nil {
			return wapLoginPagePending("checkUser")
		}
		if err := p.CheckUser(s); err != nil {
			return err
		}
	}
	if p.Visit == nil {
		return wapLoginPagePending("VisiteCount")
	}
	return p.Visit(text("\u8fdb\u5165\u7f51\u7ad9\u3002"))
}
