package auth

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

type NativeMemberPasswordGateOutcome string

const (
	NativeMemberPasswordLoginRequired NativeMemberPasswordGateOutcome = "LOGIN_REQUIRED"
	NativeMemberPasswordRequired      NativeMemberPasswordGateOutcome = "PASSWORD_REQUIRED"
	NativeMemberPasswordRejected      NativeMemberPasswordGateOutcome = "PASSWORD_REJECTED"
	NativeMemberPasswordGranted       NativeMemberPasswordGateOutcome = "GRANTED"
	NativeMemberPasswordBypassed      NativeMemberPasswordGateOutcome = "BYPASSED"
)

var (
	ErrNativeMemberPasswordGateDependencies = errors.New("native member password gate dependency is missing")
	ErrNativeMemberPasswordGateClock        = errors.New("native member password gate clock is outside DateTime range")
)

// The caller supplies the verified current member, never a form identity.
// UserIDText is the original userid text used for both Cookie name and digest.
// It is deliberately not replaced by formatting the numeric UserID again.
type NativeMemberPasswordIdentity struct {
	UserID                 int64
	UserIDText             legacy.Text
	Password, ManagerLevel legacy.Text
}

type NativeMemberPasswordCookie struct {
	Name  string
	Value legacy.Text
}

type NativeMemberPasswordGateInput struct {
	Identity  *NativeMemberPasswordIdentity
	Submitted legacy.Text
	Cookie    *NativeMemberPasswordCookie
}

// A write is planned only after a nonempty password submission matched.
// Cookie-only approval and the prompt-disable setting never renew a Cookie.
type NativeMemberPasswordCookieWrite struct {
	Name    string
	Value   legacy.Text
	Expires time.Time
}

type NativeMemberPasswordGateResult struct {
	Outcome     NativeMemberPasswordGateOutcome
	CookieWrite *NativeMemberPasswordCookieWrite
}

// This is a pure decision component. It does not write HTTP headers, Session,
// fcount approval flags, Visit rows or user data.
type NativeMemberPasswordGate struct {
	Now func() (time.Time, error)
	// CheckCode must be an explicit empty Text when no master code is configured.
	CheckCode legacy.Text
	// Only exact "1" suppresses a reached password prompt, as in ShowNeedPassword.
	PasswordPromptDisabled legacy.Text
}

func nativeMemberPasswordTextEqual(text legacy.Text, value string) bool {
	return text != nil && slices.Equal(text, legacy.TextFromString(value))
}

func nativeMemberPasswordGateMissing(stage string) error {
	return fmt.Errorf("%w: %s", ErrNativeMemberPasswordGateDependencies, stage)
}

func (g NativeMemberPasswordGate) clock() (time.Time, error) {
	if g.Now == nil {
		return time.Time{}, nativeMemberPasswordGateMissing("DateTime.Now")
	}
	now, err := g.Now()
	if err != nil {
		return time.Time{}, err
	}
	if now.Year() < 1 || now.Year() > 9999 {
		return time.Time{}, ErrNativeMemberPasswordGateClock
	}
	return now, nil
}

func nativeMemberPasswordDayToken(userID legacy.Text, now time.Time) (legacy.Text, error) {
	day, err := legacy.FormatCLRVisitInt32ZhCN(int32(now.Day()))
	if err != nil {
		return nil, err
	}
	value := append(slices.Clone(userID), day...)
	// PubConstant.md5 is uppercase hex Substring(8,16), at each of three rounds.
	for i := 0; i < 3; i++ {
		value, err = legacy.MD5Text(value)
		if err != nil {
			return nil, err
		}
	}
	return value, nil
}

func (g NativeMemberPasswordGate) passwordMatches(identity *NativeMemberPasswordIdentity, submitted legacy.Text) (bool, error) {
	if g.CheckCode == nil {
		return false, nativeMemberPasswordGateMissing("KL_CHECKCODE")
	}
	if !nativeMemberPasswordTextEqual(g.CheckCode, "") {
		if identity.ManagerLevel == nil {
			return false, nativeMemberPasswordGateMissing("current member managerlvl")
		}
		if nativeMemberPasswordTextEqual(identity.ManagerLevel, "00") {
			return slices.Equal(submitted, g.CheckCode), nil
		}
	}
	if identity.Password == nil {
		return false, nativeMemberPasswordGateMissing("current member password")
	}
	digest, err := legacy.MD5Text(submitted)
	if err != nil {
		return false, err
	}
	digest, err = legacy.CLRLowerZhCN(digest)
	if err != nil {
		return false, err
	}
	password, err := legacy.CLRLowerZhCN(identity.Password)
	if err != nil {
		return false, err
	}
	if slices.Equal(digest, password) {
		return true, nil
	}
	if len(identity.Password) == 16 {
		return false, nil
	}
	plain, err := legacy.CLRLowerZhCN(submitted)
	if err != nil {
		return false, err
	}
	return slices.Equal(plain, password), nil
}

// Evaluate preserves the original check-before-Cookie-fallback order. A bad
// nonempty password can still continue using an existing valid daily Cookie.
func (g NativeMemberPasswordGate) Evaluate(input NativeMemberPasswordGateInput) (NativeMemberPasswordGateResult, error) {
	identity := input.Identity
	if identity == nil || identity.UserID <= 0 || nativeMemberPasswordTextEqual(identity.UserIDText, "0") {
		return NativeMemberPasswordGateResult{Outcome: NativeMemberPasswordLoginRequired}, nil
	}
	if len(identity.UserIDText) == 0 {
		return NativeMemberPasswordGateResult{}, nativeMemberPasswordGateMissing("verified original userid text")
	}
	if input.Submitted == nil {
		return NativeMemberPasswordGateResult{}, nativeMemberPasswordGateMissing("needpassword request value")
	}
	name := "GET" + identity.UserIDText.String()
	value := legacy.Text{}
	result := NativeMemberPasswordGateResult{}
	if len(input.Submitted) != 0 {
		matched, err := g.passwordMatches(identity, input.Submitted)
		if err != nil {
			return NativeMemberPasswordGateResult{}, err
		}
		if matched {
			issuedAt, err := g.clock()
			if err != nil {
				return NativeMemberPasswordGateResult{}, err
			}
			value, err = nativeMemberPasswordDayToken(identity.UserIDText, issuedAt)
			if err != nil {
				return NativeMemberPasswordGateResult{}, err
			}
			// The original samples Now again for AddHours and again for comparison.
			expiryBase, err := g.clock()
			if err != nil {
				return NativeMemberPasswordGateResult{}, err
			}
			expires := expiryBase.Add(time.Hour)
			if expires.Year() > 9999 {
				return NativeMemberPasswordGateResult{}, ErrNativeMemberPasswordGateClock
			}
			result.CookieWrite = &NativeMemberPasswordCookieWrite{Name: name, Value: slices.Clone(value), Expires: expires}
		}
	}
	if len(value) == 0 && input.Cookie != nil && input.Cookie.Name == name {
		value = slices.Clone(input.Cookie.Value)
	}
	checkedAt, err := g.clock()
	if err != nil {
		return NativeMemberPasswordGateResult{}, err
	}
	expected, err := nativeMemberPasswordDayToken(identity.UserIDText, checkedAt)
	if err != nil {
		return NativeMemberPasswordGateResult{}, err
	}
	if slices.Equal(value, expected) {
		result.Outcome = NativeMemberPasswordGranted
	} else if nativeMemberPasswordTextEqual(g.PasswordPromptDisabled, "1") {
		result.Outcome = NativeMemberPasswordBypassed
	} else if len(input.Submitted) != 0 {
		result.Outcome = NativeMemberPasswordRejected
	} else {
		result.Outcome = NativeMemberPasswordRequired
	}
	return result, nil
}
