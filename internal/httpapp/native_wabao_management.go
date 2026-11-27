package httpapp

import (
	"context"
	"net/http"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The original bool role check alone never approves rebates/loss rankings.
// This adapter reaches the actual latest member password/daily-cookie gate.
type NativeWaBaoMemberManager struct{ Gate auth.NativeMemberPasswordGate }

var _ NativeWaBaoManagerSource = NativeWaBaoMemberManager{}

type NativeWaBaoManagerFailure struct {
	Outcome auth.NativeMemberPasswordGateOutcome
}

func (e *NativeWaBaoManagerFailure) Error() string {
	return "native waBao management admission: " + string(e.Outcome)
}

func (s NativeWaBaoMemberManager) AuthorizeWaBaoManager(_ context.Context, r *http.Request, p NativeWaBaoRequest) ([]string, error) {
	if r == nil || p.Denied {
		return nil, auth.ErrNativeWaBaoDependency
	}
	identity := p.PasswordIdentity
	if identity == nil || identity.UserID != p.Actor.UserID || p.Actor.UserID == 0 {
		return nil, &NativeWaBaoManagerFailure{Outcome: auth.NativeMemberPasswordLoginRequired}
	}
	if !p.Actor.Manager {
		return nil, &NativeWaBaoManagerFailure{Outcome: "ROLE_FORBIDDEN"}
	}
	submitted, err := legacy.NativeMemberRequestValue(p.Values, "needpassword", p.Filter)
	if err != nil {
		return nil, err
	}
	input := auth.NativeMemberPasswordGateInput{Identity: identity, Submitted: submitted}
	if cookie, err := r.Cookie("GET" + identity.UserIDText.String()); err == nil {
		input.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
	}
	decision, err := s.Gate.Evaluate(input)
	if err != nil {
		return nil, err
	}
	if decision.Outcome != auth.NativeMemberPasswordGranted && decision.Outcome != auth.NativeMemberPasswordBypassed {
		return nil, &NativeWaBaoManagerFailure{Outcome: decision.Outcome}
	}
	if write := decision.CookieWrite; write != nil {
		header := (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header()
		if err := nativeMemberLoginCookies([]string{header}); err != nil {
			return nil, err
		}
		return []string{header}, nil
	}
	return nil, nil
}
