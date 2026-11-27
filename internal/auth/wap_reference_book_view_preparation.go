package auth

import "kelin-go/internal/legacy"

type WAPReferenceBookViewPreparation struct {
	Page                                      *WAPBookViewState
	AnonymousOpen, ShowAjax, ReplyBeforeLogin legacy.Text
	IsNeedSecret                              bool
}

// The extra constructor setting is read after the two retained Book_View
// settings and before id/models/base construction. No request is acquired here.
func NewWAPReferenceBookViewPreparation(config func(legacy.Text) (legacy.Text, error)) (*WAPReferenceBookViewPreparation, error) {
	t := legacy.TextFromString
	r := &WAPReferenceBookViewPreparation{ShowAjax: t("1"), ReplyBeforeLogin: t("0")}
	page, err := newWAPBookViewState(config, &wapBookViewConstructorHooks{Store: func(_ *WAPBookViewState, name string, _ any) error {
		if name != "KL_ShowPreNextTitle_bbs" {
			return nil
		}
		if config == nil {
			return wapBookViewPending("reference anonymous constructor setting")
		}
		value, err := config(t("KL_BBSRE_Anonymous_Open"))
		if err == nil {
			r.AnonymousOpen = value
		}
		return err
	}})
	r.Page = page
	return r, err
}

type WAPReferenceBookPreparationSteps struct {
	ArrayPart    func(legacy.Text, uint16, int) (legacy.Text, error)
	CheckManager func(legacy.Text, legacy.Text) (bool, error)
}

func (r *WAPReferenceBookViewPreparation) PrepareReplyFields(p WAPReferenceBookPreparationSteps) error {
	if r == nil || r.Page == nil || r.Page.WAPLoadBodyState == nil || r.Page.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	s := r.Page
	part := func(index int) (legacy.Text, error) {
		if s.Class == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.ArrayPart != nil {
			return p.ArrayPart(s.Class.SmallImg, '|', index)
		}
		return BasePageArrayPart(s.Class.SmallImg, '|', index), nil
	}
	t := legacy.TextFromString
	ajax, err := part(47)
	if err != nil {
		return err
	}
	r.ShowAjax = t("0")
	if textEqual(ajax, "1") {
		r.ShowAjax = t("1")
	}
	reb, err := part(12)
	if err != nil {
		return err
	}
	r.ReplyBeforeLogin = reb
	if !textEqual(r.AnonymousOpen, "1") {
		r.ReplyBeforeLogin = t("0")
	}
	if !textEqual(s.UserID, "0") {
		r.ReplyBeforeLogin = t("1")
	}
	return nil
}

func (r *WAPReferenceBookViewPreparation) PrepareSecret(p WAPReferenceBookPreparationSteps) error {
	if r == nil || r.Page == nil || r.Page.WAPLoadBodyState == nil || r.Page.SIDReadState == nil || r.Page.Class == nil {
		return legacy.ErrCLRNullString
	}
	// Null string is not equal to either literal in the source condition.
	if !textEqual(r.Page.Class.TopicID, "") && !textEqual(r.Page.Class.TopicID, "0") {
		if p.CheckManager == nil {
			return wapBookViewPending("reference secret permission")
		}
		allowed, err := p.CheckManager(legacy.TextFromString("|00|01|03|04|"), legacy.TextFromString(""))
		if err != nil {
			return err
		}
		if allowed {
			r.IsNeedSecret = true
		}
	}
	return nil
}

// Install only the new presentation preparation at its corresponding points in
// the retained business lifecycle. This is not a second Page_Load or charge.
func (r *WAPReferenceBookViewPreparation) BindPage(p WAPBookViewPageSteps, extra WAPReferenceBookPreparationSteps) WAPBookViewPageSteps {
	previousType, previousCharge := p.AfterType, p.BeforeCharge
	p.AfterType = func(s *WAPBookViewState) error {
		if r == nil || r.Page != s {
			return wapBookViewPending("reference preparation page identity")
		}
		if previousType != nil {
			if err := previousType(s); err != nil {
				return err
			}
		}
		if r.Page != s {
			return wapBookViewPending("reference preparation page identity")
		}
		return r.PrepareReplyFields(extra)
	}
	p.BeforeCharge = func(s *WAPBookViewState) error {
		if r == nil || r.Page != s {
			return wapBookViewPending("reference preparation page identity")
		}
		if previousCharge != nil {
			if err := previousCharge(s); err != nil {
				return err
			}
		}
		if r.Page != s {
			return wapBookViewPending("reference preparation page identity")
		}
		return r.PrepareSecret(extra)
	}
	return p
}
