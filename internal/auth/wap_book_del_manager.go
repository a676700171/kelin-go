package auth

import "kelin-go/internal/legacy"

// CheckWAPBookDelManager is the complete two-argument CheckManagerLvl leaf.
// The delete page supplies the live member level as allow, not always "04".
func CheckWAPBookDelManager(allow, admin legacy.Text, p WAPInputManagerSteps) (bool, error) {
	if p.UserID == nil {
		return false, wapBookDelPending("manager userid")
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
		return false, wapBookDelPending("manager classadmin.IndexOf")
	}
	bar := legacy.TextFromString("|")
	index, err := p.IndexOf(concatWAPGateText(bar, admin, bar), concatWAPGateText(bar, id, bar))
	if err != nil {
		return false, err
	}
	if index >= 0 {
		return true, nil
	}
	level := func() (legacy.Text, error) {
		if p.User == nil {
			return nil, wapBookDelPending("manager userVo")
		}
		user, err := p.User()
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(user) {
			return nil, legacy.ErrCLRNullString
		}
		if p.ManagerLevel == nil {
			return nil, wapBookDelPending("manager userVo.managerlvl")
		}
		return p.ManagerLevel(user)
	}
	var accepted []string
	switch {
	case textEqual(allow, "00"):
		accepted = []string{"00"}
	case textEqual(allow, "01"):
		accepted = []string{"00", "01"}
	case textEqual(allow, "03"):
		accepted = []string{"00", "01", "03"}
	case textEqual(allow, "04"):
		accepted = []string{"00", "01", "03"}
	default:
		return false, nil
	}
	for _, name := range accepted {
		current, err := level()
		if err != nil {
			return false, err
		}
		if textEqual(current, name) {
			return true, nil
		}
	}
	if !textEqual(allow, "04") {
		return false, nil
	}
	current, err := level()
	if err != nil {
		return false, err
	}
	if !textEqual(current, "04") {
		return false, nil
	}
	if p.RequestURL == nil {
		return false, wapBookDelPending("manager Request.ServerVariables[URL]")
	}
	url, err := p.RequestURL()
	if err != nil {
		return false, err
	}
	if url == nil {
		return false, legacy.ErrCLRNullString
	}
	if p.Lower == nil {
		return false, wapBookDelPending("manager URL.ToLower")
	}
	url, err = p.Lower(url)
	if err != nil {
		return false, err
	}
	if url == nil {
		return false, legacy.ErrCLRNullString
	}
	if p.StartsWith == nil {
		return false, wapBookDelPending("manager URL.StartsWith")
	}
	return p.StartsWith(url, legacy.TextFromString("/bbs/"))
}
