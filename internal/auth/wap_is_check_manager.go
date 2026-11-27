package auth

import "kelin-go/internal/legacy"

// IsWAPCheckManagerLevel is PageWap.IsCheckManagerLvl(string,string), not
// CheckManagerLvl's allow04 branch or IsUserManager's nonterminal guest rule.
// The existing live input-manager adapter supplies these same model reads.
func IsWAPCheckManagerLevel(allowed, classAdmin legacy.Text, p WAPInputManagerSteps) (bool, error) {
	if p.UserID == nil {
		return false, wapRequestValuePending("IsCheckManagerLvl userid")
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
		return false, wapRequestValuePending("IsCheckManagerLvl classadmin.IndexOf")
	}
	bar := legacy.TextFromString("|")
	position, err := p.IndexOf(concatWAPGateText(bar, classAdmin, bar), concatWAPGateText(bar, id, bar))
	if err != nil {
		return false, err
	}
	if position >= 0 {
		return true, nil
	}
	if p.User == nil {
		return false, wapRequestValuePending("IsCheckManagerLvl userVo")
	}
	user, err := p.User()
	if err != nil {
		return false, err
	}
	if wapNullModelReference(user) {
		return false, legacy.ErrCLRNullString
	}
	if p.ManagerLevel == nil {
		return false, wapRequestValuePending("IsCheckManagerLvl userVo.managerlvl")
	}
	level, err := p.ManagerLevel(user)
	if err != nil {
		return false, err
	}
	position, err = p.IndexOf(concatWAPGateText(bar, allowed, bar), concatWAPGateText(bar, level, bar))
	if err != nil {
		return false, err
	}
	return position >= 0, nil
}
