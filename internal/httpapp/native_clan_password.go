package httpapp

import (
	"errors"
	"net/http"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeClanNeedsPassword(kind frontend.ClanPageKind) bool {
	switch kind {
	case frontend.ClanSetup, frontend.ClanDeleteMember, frontend.ClanDissolve, frontend.ClanQuit:
		return true
	default:
		return false
	}
}

type nativeClanPasswordDecision struct {
	Gate    auth.NativeMemberPasswordGateResult
	Cookies []string
}

func nativeClanPasswordIdentity(page nativeMemberResolvedPage) *auth.NativeMemberPasswordIdentity {
	if page.envelope.Identity.Member == nil {
		return nil
	}
	return page.envelope.Identity.Member.PasswordIdentity()
}

// Kept independent of the still-pending frontend terminal ABI. The existing
// sealed principal, not a public user model or submitted user ID, authorizes it.
func (s *NativeClanService) password(r *http.Request, page nativeMemberResolvedPage, values legacy.RequestValues, kind frontend.ClanPageKind) (out nativeClanPasswordDecision, err error) {
	if s == nil || r == nil || !nativeClanNeedsPassword(kind) {
		return out, repository.ErrNativeClan
	}
	identity := nativeClanPasswordIdentity(page)
	if identity == nil {
		out.Gate, err = s.Gate.Evaluate(auth.NativeMemberPasswordGateInput{Submitted: legacy.Text{}})
		return out, err
	}
	submitted, err := legacy.NativeMemberRequestValue(values, "needpassword", page.filter)
	if err != nil {
		return out, err
	}
	input := auth.NativeMemberPasswordGateInput{Identity: identity, Submitted: submitted}
	if identity != nil {
		if cookie, e := r.Cookie("GET" + identity.UserIDText.String()); e == nil {
			input.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
		} else if !errors.Is(e, http.ErrNoCookie) {
			return out, e
		}
	}
	out.Gate, err = s.Gate.Evaluate(input)
	if err != nil {
		return out, err
	}
	if write := out.Gate.CookieWrite; write != nil {
		cookie := (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header()
		if err = nativeMemberLoginCookies([]string{cookie}); err != nil {
			return nativeClanPasswordDecision{}, err
		}
		out.Cookies = []string{cookie}
	}
	return out, nil
}
