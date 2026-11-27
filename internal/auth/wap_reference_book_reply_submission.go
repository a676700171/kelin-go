package auth

import "kelin-go/internal/legacy"

type WAPReferenceBookReplySubmissionSteps struct {
	Method    func() (legacy.Text, error)
	Token     WAPReferenceActionTokenSteps
	Request   WAPReferenceActionTokenRequestSteps
	ShowClass func(*WAPBookReplyState) error
	Business  WAPBookReplyAddSteps
}

// This adds the reference form protocol to the retained reply business. It
// does not import the newer package's rewards, anonymous writes or accounts.
func LoadWAPReferenceBookReplySubmission(s *WAPBookReplyState, p WAPReferenceBookReplySubmissionSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	object := concatWAPGateText(s.ID, x(":"), s.SiteID, x(":"), s.ClassID)
	if p.Method == nil {
		return wapBookReplyPending("reference Request.HttpMethod")
	}
	method, err := p.Method()
	if err != nil {
		return err
	}
	post := len(method) == 4
	for i, unit := range method {
		if !post {
			break
		}
		if unit > 127 {
			return wapBookReplyPending("reference non-ASCII method OrdinalIgnoreCase")
		}
		if unit >= 'a' && unit <= 'z' {
			unit -= 'a' - 'A'
		}
		post = unit == uint16("POST"[i])
	}
	valid := false
	if post {
		valid, err = IsValidWAPReferenceActionToken(x("bbs_reply_add"), object, p.Token, p.Request)
		if err != nil {
			return err
		}
	}
	if !valid {
		s.ERROR = x("Invalid action request.")
		if p.ShowClass == nil {
			return wapBookReplyPending("reference invalid token showclass")
		}
		return p.ShowClass(s)
	}
	prior := p.Business.AfterBusiness
	p.Business.AfterBusiness = func(current *WAPBookReplyState) error {
		if prior != nil {
			if err := prior(current); err != nil {
				return err
			}
		}
		return ResetWAPReferenceActionToken(x("bbs_reply_add"), object, p.Token)
	}
	return LoadWAPBookReplyAdd(s, p.Business)
}
