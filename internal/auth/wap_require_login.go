package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPRequireLoginPending = errors.New("original IsLogin page dependency is pending")

type WAPRequireLoginSteps struct {
	Response  func() (*WAPPageResponse, error)
	URLEncode func(legacy.Text) (legacy.Text, error)
}

// This is the original page IsLogin redirect, not credential authentication.
func RequireWAPLogin(s *WAPLoadBodyState, user, back legacy.Text, p WAPRequireLoginSteps) error {
	if !textEqual(user, "0") {
		return nil
	}
	if back == nil {
		return legacy.ErrCLRNullString
	}
	back = back.Replace("&amp;", "&")
	if p.Response == nil {
		return fmt.Errorf("%w: Response", ErrWAPRequireLoginPending)
	}
	response, err := p.Response()
	if err != nil {
		return err
	}
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	text := legacy.TextFromString
	prefix := concatWAPGateText(s.HTTPStart, text("waplogin.aspx?siteid="), s.SiteID,
		text("&classid="), s.ClassID, text("&backurl="))
	if p.URLEncode == nil {
		return fmt.Errorf("%w: HttpUtility.UrlEncode", ErrWAPRequireLoginPending)
	}
	encoded, err := p.URLEncode(back)
	if err != nil {
		return err
	}
	target := concatWAPGateText(prefix, encoded, text("&sid="), s.SID)
	if response == nil {
		return legacy.ErrCLRNullString
	}
	if response.Redirect == nil {
		return fmt.Errorf("%w: Response.Redirect", ErrWAPRequireLoginPending)
	}
	return response.Redirect(target)
}
