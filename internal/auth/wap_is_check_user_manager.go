package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPIsCheckUserManagerPending = errors.New("original IsCheckUserManager dependency is pending")

type WAPCheckUserManagerSteps struct {
	IsLogin             func(legacy.Text, legacy.Text) error
	IndexOf             WAPCultureIndexOf
	GetLang             func(legacy.Text) (legacy.Text, error)
	ShowTip             func(legacy.Text, legacy.Text) error
	NeedPasswordToAdmin func() error
}

// Unlike the bool IsUserManager leaf, the original action always reaches the
// password boundary after an allowed class-admin/00/01 decision.
func IsWAPCheckUserManager(id, level, admin, back legacy.Text, p WAPCheckUserManagerSteps) error {
	pending := func(name string) error { return fmt.Errorf("%w: %s", ErrWAPIsCheckUserManagerPending, name) }
	if p.IsLogin == nil {
		return pending("IsLogin")
	}
	if err := p.IsLogin(id, back); err != nil {
		return err
	}
	if p.IndexOf == nil {
		return pending("classadmin.IndexOf")
	}
	bar := legacy.TextFromString("|")
	index, err := p.IndexOf(concatWAPGateText(bar, admin, bar), concatWAPGateText(bar, id, bar))
	if err != nil {
		return err
	}
	allowed := index >= 0 || textEqual(level, "00") || textEqual(level, "01")
	if !allowed {
		if p.GetLang == nil {
			return pending("GetLang")
		}
		message, err := p.GetLang(legacy.TextFromString("\u60a8\u6ca1\u6709\u6743\u9650\uff01|\u60a8\u6c92\u6709\u6b0a\u9650\uff01|You do not have permission!"))
		if err != nil {
			return err
		}
		if p.ShowTip == nil {
			return pending("ShowTipInfo")
		}
		if err := p.ShowTip(message, back); err != nil {
			return err
		}
	}
	if p.NeedPasswordToAdmin == nil {
		return pending("needPassWordToAdmin")
	}
	return p.NeedPasswordToAdmin()
}
