package auth

import "kelin-go/internal/legacy"

type WAPInputManagerActionSteps struct {
	WAPInputManagerSteps
	IsLogin             func(legacy.Text, legacy.Text) error
	Class               func() (*WAPClassModel, error)
	TypePath            func(*WAPClassModel) (legacy.Text, error)
	GetLang             func(legacy.Text) (legacy.Text, error)
	ShowTip             func(legacy.Text, legacy.Text) error
	NeedPasswordToAdmin func() error
}

// This is the original three-argument action, not the two-argument bool leaf.
// A returning denial tip continues to the original admin-password boundary.
func CheckWAPInputManagerAction(allow, admin, back legacy.Text, p WAPInputManagerActionSteps) error {
	if p.UserID == nil {
		return wapRequestValuePending("manager action userid")
	}
	id, err := p.UserID()
	if err != nil {
		return err
	}
	if p.IsLogin == nil {
		return wapRequestValuePending("manager action IsLogin")
	}
	if err := p.IsLogin(id, back); err != nil {
		return err
	}
	bar := legacy.TextFromString("|")
	admin = concatWAPGateText(bar, admin, bar)
	id, err = p.UserID()
	if err != nil {
		return err
	}
	if p.IndexOf == nil {
		return wapRequestValuePending("manager action classadmin.IndexOf")
	}
	index, err := p.IndexOf(admin, concatWAPGateText(bar, id, bar))
	if err != nil {
		return err
	}
	if index >= 0 {
		return nil
	}
	level := func() (legacy.Text, error) {
		if p.User == nil {
			return nil, wapRequestValuePending("manager action userVo")
		}
		user, err := p.User()
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(user) {
			return nil, legacy.ErrCLRNullString
		}
		if p.ManagerLevel == nil {
			return nil, wapRequestValuePending("manager action managerlvl")
		}
		return p.ManagerLevel(user)
	}
	accepted := func(values ...string) (bool, error) {
		for _, value := range values {
			current, err := level()
			if err != nil {
				return false, err
			}
			if textEqual(current, value) {
				return true, nil
			}
		}
		return false, nil
	}
	deny := func() error {
		if p.GetLang == nil {
			return wapRequestValuePending("manager action GetLang")
		}
		message, err := p.GetLang(legacy.TextFromString("\u60a8\u6ca1\u6709\u6743\u9650\uff01|\u60a8\u6c92\u6709\u6b0a\u9650\uff01|You do not have permission!"))
		if err != nil {
			return err
		}
		if p.ShowTip == nil {
			return wapRequestValuePending("manager action ShowTipInfo")
		}
		return p.ShowTip(message, back)
	}
	urlInBBS := func() (bool, error) {
		if p.RequestURL == nil {
			return false, wapRequestValuePending("manager action Request URL")
		}
		url, err := p.RequestURL()
		if err != nil {
			return false, err
		}
		if p.Lower == nil {
			return false, wapRequestValuePending("manager action URL.ToLower")
		}
		url, err = p.Lower(url)
		if err != nil {
			return false, err
		}
		if p.StartsWith == nil {
			return false, wapRequestValuePending("manager action URL.StartsWith")
		}
		return p.StartsWith(url, legacy.TextFromString("/bbs/"))
	}
	path := func() (legacy.Text, error) {
		if p.Class == nil {
			return nil, wapRequestValuePending("manager action classVo")
		}
		column, err := p.Class()
		if err != nil {
			return nil, err
		}
		if column == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.TypePath == nil {
			return nil, wapRequestValuePending("manager action classVo.typePath")
		}
		return p.TypePath(column)
	}
	var allows []string
	switch {
	case textEqual(allow, "00"):
		allows = []string{"00"}
	case textEqual(allow, "01"):
		allows = []string{"00", "01"}
	case textEqual(allow, "03"):
		allows = []string{"00", "01", "03"}
	case textEqual(allow, "04"):
		allows = []string{"00", "01", "03", "04"}
	}
	if allows != nil {
		allowed, err := accepted(allows...)
		if err != nil {
			return err
		}
		if !allowed {
			if err := deny(); err != nil {
				return err
			}
		} else if textEqual(allow, "04") {
			// Even 00/01/03 continue through two further live manager reads.
			current, err := level()
			if err != nil {
				return err
			}
			first := true
			if textEqual(current, "04") {
				inBBS, err := urlInBBS()
				if err != nil {
					return err
				}
				if inBBS {
					value, err := path()
					if err != nil {
						return err
					}
					if value != nil {
						value, err = path()
						if err != nil {
							return err
						}
						if p.Lower == nil {
							return wapRequestValuePending("manager action typePath.ToLower")
						}
						value, err = p.Lower(value)
						if err != nil {
							return err
						}
						first = textEqual(value, "bbs/index.aspx")
					}
				}
			}
			if !first {
				if err := deny(); err != nil {
					return err
				}
			} else {
				current, err := level()
				if err != nil {
					return err
				}
				if textEqual(current, "04") {
					allowed, err := urlInBBS()
					if err != nil {
						return err
					}
					if !allowed {
						if err := deny(); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	if p.NeedPasswordToAdmin == nil {
		return wapRequestValuePending("needPassWordToAdmin")
	}
	return p.NeedPasswordToAdmin()
}

func WAPInputManagerActionFromState(s *WAPLoadBodyState, p WAPInputManagerActionSteps) WAPInputManagerActionSteps {
	p.WAPInputManagerSteps = WAPInputManagerFromState(s, p.WAPInputManagerSteps)
	p.Class = func() (*WAPClassModel, error) {
		if s == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.Class, nil
	}
	p.TypePath = func(column *WAPClassModel) (legacy.Text, error) {
		if column == nil {
			return nil, legacy.ErrCLRNullString
		}
		return column.TypePath, nil
	}
	return p
}
