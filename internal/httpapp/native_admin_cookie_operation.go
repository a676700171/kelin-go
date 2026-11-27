package httpapp

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeAdminOperationAuthorizer interface {
	Authorize(context.Context, *auth.NativeAdminOperationIdentity, string, legacy.Text) (auth.NativeAdminOperationResult, error)
}

// Role/scope admission remains separate from the latest member password gate.
// This authorizer never visits or reads/writes an ADMPASS database flag.
type nativeAdminCookieOperation struct {
	Gate    auth.NativeMemberPasswordGate
	Request *http.Request
	IndexOf func(legacy.Text, legacy.Text) (int, error)
}

func (s nativeAdminCookieOperation) Authorize(_ context.Context, identity *auth.NativeAdminOperationIdentity, _ string, submitted legacy.Text) (auth.NativeAdminOperationResult, error) {
	if identity == nil || identity.SiteID <= 0 || identity.UserID <= 0 {
		return auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationLoginRequired}, nil
	}
	if identity.LockUser == 1 || identity.ScopeDenied {
		return auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationForbidden}, nil
	}
	if s.Request == nil || s.IndexOf == nil {
		return auth.NativeAdminOperationResult{}, auth.ErrNativeAdminOperationDependencies
	}
	userText := strconv.FormatInt(identity.UserID, 10)
	admins := append(legacy.TextFromString("|"), identity.ClassAdmins...)
	admins = append(admins, '|')
	index, err := s.IndexOf(admins, legacy.TextFromString("|"+userText+"|"))
	if err != nil {
		return auth.NativeAdminOperationResult{}, err
	}
	if index < 0 && !slices.Equal(identity.ManagerLevel, legacy.TextFromString("00")) && !slices.Equal(identity.ManagerLevel, legacy.TextFromString("01")) {
		return auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationForbidden}, nil
	}
	input := auth.NativeMemberPasswordGateInput{
		Identity:  &auth.NativeMemberPasswordIdentity{UserID: identity.UserID, UserIDText: legacy.TextFromString(userText), Password: identity.Password, ManagerLevel: identity.ManagerLevel},
		Submitted: submitted,
	}
	if cookie, err := s.Request.Cookie("GET" + userText); err == nil {
		input.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
	}
	decision, err := s.Gate.Evaluate(input)
	if err != nil {
		return auth.NativeAdminOperationResult{}, err
	}
	result := auth.NativeAdminOperationResult{}
	switch decision.Outcome {
	case auth.NativeMemberPasswordLoginRequired:
		result.Outcome = auth.NativeAdminOperationLoginRequired
	case auth.NativeMemberPasswordRequired:
		result.Outcome = auth.NativeAdminOperationPasswordRequired
	case auth.NativeMemberPasswordRejected:
		result.Outcome = auth.NativeAdminOperationPasswordRejected
	case auth.NativeMemberPasswordGranted, auth.NativeMemberPasswordBypassed:
		result.Outcome, result.SiteID, result.UserID = auth.NativeAdminOperationGranted, identity.SiteID, identity.UserID
	default:
		return auth.NativeAdminOperationResult{}, auth.ErrNativeAdminOperationUnconfirmed
	}
	if write := decision.CookieWrite; write != nil {
		cookie := (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header()
		if err := nativeMemberLoginCookies([]string{cookie}); err != nil {
			return auth.NativeAdminOperationResult{}, err
		}
		result.SetCookies = []string{cookie}
	}
	return result, nil
}
