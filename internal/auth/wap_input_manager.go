package auth

import "kelin-go/internal/legacy"

type WAPInputManagerSteps struct {
	UserID       func() (legacy.Text, error)
	User         func() (any, error)
	ManagerLevel func(any) (legacy.Text, error)
	RequestURL   func() (legacy.Text, error)
	IndexOf      WAPCultureIndexOf
	Lower        func(legacy.Text) (legacy.Text, error)
	StartsWith   WAPCultureStartsWith
}

// Original CheckManagerLvl's two-argument leaf for the reached allow04 domain.
// Guest and explicit class-admin returns occur before member/Request access.
// Unsupported allow levels remain pending, not a new authorization policy.
func CheckWAPInputManager(allow, admin legacy.Text, p WAPInputManagerSteps) (bool, error) {
	if p.UserID == nil {
		return false, wapRequestValuePending("manager userid")
	}
	id, err := p.UserID()
	if err != nil {
		return false, err
	}
	if textEqual(id, "0") {
		return false, nil
	}
	id, err = p.UserID()
	if err != nil {
		return false, err
	}
	if p.IndexOf == nil {
		return false, wapRequestValuePending("classadmin.IndexOf")
	}
	bar := legacy.TextFromString("|")
	index, err := p.IndexOf(concatWAPGateText(bar, admin, bar), concatWAPGateText(bar, id, bar))
	if err != nil {
		return false, err
	}
	if index >= 0 {
		return true, nil
	}
	if !textEqual(allow, "04") {
		return false, wapRequestValuePending("manager allow level outside input04 domain")
	}
	level := func() (legacy.Text, error) {
		if p.User == nil {
			return nil, wapRequestValuePending("manager userVo")
		}
		user, err := p.User()
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(user) {
			return nil, legacy.ErrCLRNullString
		}
		if p.ManagerLevel == nil {
			return nil, wapRequestValuePending("userVo.managerlvl")
		}
		return p.ManagerLevel(user)
	}
	for _, accepted := range []string{"00", "01", "03"} {
		current, err := level()
		if err != nil {
			return false, err
		}
		if textEqual(current, accepted) {
			return true, nil
		}
	}
	current, err := level()
	if err != nil {
		return false, err
	}
	if !textEqual(current, "04") {
		return false, nil
	}
	if p.RequestURL == nil {
		return false, wapRequestValuePending("manager Request.ServerVariables[URL]")
	}
	url, err := p.RequestURL()
	if err != nil {
		return false, err
	}
	if url == nil {
		return false, legacy.ErrCLRNullString
	}
	if p.Lower == nil {
		return false, wapRequestValuePending("manager URL.ToLower")
	}
	url, err = p.Lower(url)
	if err != nil {
		return false, err
	}
	if url == nil {
		return false, legacy.ErrCLRNullString
	}
	if p.StartsWith == nil {
		return false, wapRequestValuePending("manager URL.StartsWith(/bbs/)")
	}
	return p.StartsWith(url, legacy.TextFromString("/bbs/"))
}

func WAPInputManagerFromState(s *WAPLoadBodyState, p WAPInputManagerSteps) WAPInputManagerSteps {
	p.UserID = func() (legacy.Text, error) {
		if s == nil || s.SIDReadState == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.UserID, nil
	}
	p.User = func() (any, error) {
		if s == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.User, nil
	}
	get := WAPUserModelAccessors().UserText
	p.ManagerLevel = func(user any) (legacy.Text, error) { return get(user, "managerlvl") }
	return p
}
