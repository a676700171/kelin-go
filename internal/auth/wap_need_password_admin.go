package auth

import (
	"kelin-go/internal/legacy"
	"slices"
)

type WAPNeedPasswordToAdminSteps struct {
	Visit                         func(legacy.Text) error
	Request                       func(legacy.Text) (legacy.Text, error)
	Flag                          func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	SiteID, UserID, IP, CheckCode func() (legacy.Text, error)
	User, MainBLL                 func() (any, error)
	ManagerLevel, Password        func(any) (legacy.Text, error)
	MD5, Lower                    func(legacy.Text) (legacy.Text, error)
	UpdateSQL                     func(any, legacy.Text) (int64, error)
	IndexOf                       WAPCultureIndexOf
	URLQuery                      func() (legacy.Text, error)
	ShowNeedPassword              func(legacy.Text, legacy.Text) error
}

// Original whole method: a returned password page does not imply approval,
// and a nonempty submission is checked even when ADMPASS was already present.
func NeedWAPPasswordToAdmin(p WAPNeedPasswordToAdminSteps) error {
	read := func(fn func() (legacy.Text, error), name string) (legacy.Text, error) {
		if fn == nil {
			return nil, wapRequestValuePending(name)
		}
		return fn()
	}
	if p.Visit == nil {
		return wapRequestValuePending("admin password VisiteCount")
	}
	if err := p.Visit(legacy.TextFromString("\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!")); err != nil {
		return err
	}
	if p.Request == nil {
		return wapRequestValuePending("admin password request")
	}
	submitted, err := p.Request(legacy.TextFromString("needpassword"))
	if err != nil {
		return err
	}
	site, err := read(p.SiteID, "admin password siteid")
	if err != nil {
		return err
	}
	id, err := read(p.UserID, "admin password userid")
	if err != nil {
		return err
	}
	ip, err := read(p.IP, "admin password IP")
	if err != nil {
		return err
	}
	if p.Flag == nil {
		return wapRequestValuePending("admin password getFcountSubMoneyFlag")
	}
	flag, err := p.Flag(site, id, ip)
	if err != nil {
		return err
	}
	modelText := func(fn func(any) (legacy.Text, error), name string) (legacy.Text, error) {
		if p.User == nil {
			return nil, wapRequestValuePending("admin password userVo")
		}
		user, err := p.User()
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(user) {
			return nil, legacy.ErrCLRNullString
		}
		if fn == nil {
			return nil, wapRequestValuePending(name)
		}
		return fn(user)
	}
	lower := func(value legacy.Text) (legacy.Text, error) {
		if p.Lower == nil {
			return nil, wapRequestValuePending("admin password ToLower")
		}
		return p.Lower(value)
	}
	mark := func() error {
		if p.MainBLL == nil {
			return wapRequestValuePending("admin password MainBll")
		}
		bll, err := p.MainBLL()
		if err != nil {
			return err
		}
		ip, err := read(p.IP, "admin password IP")
		if err != nil {
			return err
		}
		site, err := read(p.SiteID, "admin password siteid")
		if err != nil {
			return err
		}
		id, err := read(p.UserID, "admin password userid")
		if err != nil {
			return err
		}
		sql := concatWAPGateText(legacy.TextFromString("update [fcount] set SubMoneyFlag='"), flag, legacy.TextFromString("ADMPASS,' where fip='"), ip, legacy.TextFromString("' and fuserid="), site, legacy.TextFromString(" and userid="), id)
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		if p.UpdateSQL == nil {
			return wapRequestValuePending("admin password UpdateSQL")
		}
		if _, err = p.UpdateSQL(bll, sql); err != nil {
			return err
		}
		flag = concatWAPGateText(flag, legacy.TextFromString("ADMPASS,"))
		return nil
	}
	if !textEqual(submitted, "") {
		code, err := read(p.CheckCode, "admin password KL_CHECKCODE")
		if err != nil {
			return err
		}
		master := false
		if !textEqual(code, "") {
			role, err := modelText(p.ManagerLevel, "admin password managerlvl")
			if err != nil {
				return err
			}
			master = textEqual(role, "00")
		}
		if master {
			code, err = read(p.CheckCode, "admin password KL_CHECKCODE")
			if err != nil {
				return err
			}
			if (submitted == nil) == (code == nil) && slices.Equal(submitted, code) {
				if err := mark(); err != nil {
					return err
				}
			}
		} else {
			if p.MD5 == nil {
				return wapRequestValuePending("admin password PubConstant.md5")
			}
			digest, err := p.MD5(submitted)
			if err != nil {
				return err
			}
			digest, err = lower(digest)
			if err != nil {
				return err
			}
			password, err := modelText(p.Password, "admin password password")
			if err != nil {
				return err
			}
			password, err = lower(password)
			if err != nil {
				return err
			}
			matched := (digest == nil) == (password == nil) && slices.Equal(digest, password)
			if !matched {
				password, err = modelText(p.Password, "admin password password.Length")
				if err != nil {
					return err
				}
				if password == nil {
					return legacy.ErrCLRNullString
				}
				if len(password) != 16 {
					plain, err := lower(submitted)
					if err != nil {
						return err
					}
					password, err = modelText(p.Password, "admin password password")
					if err != nil {
						return err
					}
					password, err = lower(password)
					if err != nil {
						return err
					}
					matched = (plain == nil) == (password == nil) && slices.Equal(plain, password)
				}
			}
			if matched {
				if err := mark(); err != nil {
					return err
				}
			}
		}
	}
	if p.IndexOf == nil {
		return wapRequestValuePending("admin password flag.IndexOf")
	}
	index, err := p.IndexOf(flag, legacy.TextFromString("ADMPASS,"))
	if err != nil || index >= 0 {
		return err
	}
	if p.URLQuery == nil {
		return wapRequestValuePending("admin password GetUrlQueryString")
	}
	back, err := p.URLQuery()
	if err != nil {
		return err
	}
	if p.ShowNeedPassword == nil {
		return wapRequestValuePending("admin password ShowNeedPassword")
	}
	message := "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a<br/>"
	if !textEqual(submitted, "") {
		message = "<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>"
	}
	return p.ShowNeedPassword(legacy.TextFromString(message), back)
}

func WAPNeedPasswordToAdminFromState(s *WAPLoadBodyState, p WAPNeedPasswordToAdminSteps) WAPNeedPasswordToAdminSteps {
	p.SiteID = func() (legacy.Text, error) {
		if s == nil || s.SIDReadState == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.SiteID, nil
	}
	p.UserID = func() (legacy.Text, error) {
		if s == nil || s.SIDReadState == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.UserID, nil
	}
	p.IP = func() (legacy.Text, error) {
		if s == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.IP, nil
	}
	p.User = func() (any, error) {
		if s == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.User, nil
	}
	p.MainBLL = func() (any, error) {
		if s == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.BLL, nil
	}
	get := WAPUserModelAccessors().UserText
	p.ManagerLevel = func(user any) (legacy.Text, error) { return get(user, "managerlvl") }
	p.Password = func(user any) (legacy.Text, error) { return get(user, "password") }
	return p
}
