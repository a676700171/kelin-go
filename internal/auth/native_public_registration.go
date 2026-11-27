package auth

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrNativeRegistrationPending = errors.New("native public registration dependency pending")

type NativeRegistrationPolicy struct {
	Mode                                                            int64
	SMSOverride, SMSOverrideID, Order, Remark, Filter               string
	OrderID, MinimumLength, CaptchaMode, IPInterval, DailyIPMaximum int64
	ImageCaptcha, AllowRepeatedNickname                             bool
}

type NativeRegistrationInput struct {
	Username, Nickname, Password, Mobile, Sex, Email legacy.Text
	Code, CodeSource, Invitation, Referral           legacy.Text
}

func PrepareNativeRegistration(values legacy.RequestValues, filter legacy.NativeMemberInputFilter) (in NativeRegistrationInput, err error) {
	for _, field := range []struct {
		key string
		dst *legacy.Text
	}{
		{"tousername", &in.Username}, {"tonickname", &in.Nickname}, {"topassword", &in.Password},
		{"tomobile", &in.Mobile}, {"tosex", &in.Sex}, {"toemail", &in.Email},
		{"codecheck", &in.Code}, {"codechecks", &in.CodeSource}, {"regcode", &in.Invitation}, {"tj", &in.Referral},
	} {
		*field.dst, err = legacy.NativeMemberRequestValue(values, field.key, filter)
		if err != nil {
			return in, err
		}
	}
	return in, nil
}

type NativeRegistrationChecks interface {
	RegistrationCodeUserID(context.Context, string) (int64, error)
	UserActionSeconds(context.Context, int64, int64, string) (int64, error)
	RegistrationNameExists(context.Context, string) (bool, error)
	RegistrationNicknameExists(context.Context, int64, string) (bool, error)
	RegistrationEmailExists(context.Context, int64, string) (bool, error)
	RegistrationDailyIPCount(context.Context, string) (int64, error)
}

type NativeRegistrationAdmission struct {
	Outcome          string
	InvitationUserID int64
	DailyLimit       bool
}

// Captcha is checked at the original position, after invitation/interval/blank
// and numeric gates. The callback must use this request's existing Session.
func AdmitNativeRegistration(ctx context.Context, p NativeRegistrationPolicy, in NativeRegistrationInput, siteID, incomingUserID int64, ip string, checks NativeRegistrationChecks, indexOf func(legacy.Text, legacy.Text) (int, error), captcha func() (bool, error)) (out NativeRegistrationAdmission, err error) {
	if checks == nil || indexOf == nil || captcha == nil || siteID <= 0 {
		return out, ErrNativeRegistrationPending
	}
	if p.Mode == 4 {
		out.InvitationUserID, err = checks.RegistrationCodeUserID(ctx, in.Invitation.String())
		if err != nil {
			return out, err
		}
	}
	if p.SMSOverride != "" || p.Mode != 0 && p.Mode != 3 && p.Mode != 4 && p.Mode != 5 {
		out.Outcome = "CLOSED"
		return out, nil
	}
	if p.Mode == 4 && out.InvitationUserID != 0 {
		out.Outcome = "REGCODEERR"
		return out, nil
	}
	if p.IPInterval != 0 {
		seconds, e := checks.UserActionSeconds(ctx, siteID, incomingUserID, ip)
		if e != nil {
			return out, e
		}
		if p.IPInterval > seconds {
			out.Outcome = "WAITING"
			return out, nil
		}
	}
	for _, field := range []legacy.Text{in.Username, in.Nickname, in.Password, in.Email, in.Code} {
		if len(field.Trim()) == 0 {
			out.Outcome = "NULL"
			return out, nil
		}
	}
	numeric, err := legacy.CLRIsNumericZhCN(in.Code.Replace("-", ""))
	if err != nil {
		return out, err
	}
	if !numeric {
		out.Outcome = "CHECKERR"
		return out, nil
	}
	matched, err := captcha()
	if err != nil {
		return out, err
	}
	if !matched {
		out.Outcome = "CHECKERR"
		return out, nil
	}
	if p.MinimumLength > 0 && int64(len(in.Username)) < p.MinimumLength {
		out.Outcome = "MAXLEN"
		return out, nil
	}
	valid, err := legacy.CLRIsNotChineseZhCN(in.Username)
	if err != nil {
		return out, err
	}
	if !valid {
		out.Outcome = "NOTENORNUM"
		return out, nil
	}
	index, err := indexOf(legacy.TextFromString("|"+p.Filter+"|"), legacy.TextFromString("|"+in.Username.String()+"|"))
	if err != nil {
		return out, err
	}
	if index >= 0 {
		out.Outcome = "HASEXISTUSERNAME"
		return out, nil
	}
	exists, err := checks.RegistrationNameExists(ctx, in.Username.String())
	if err != nil {
		return out, err
	}
	if exists {
		out.Outcome = "HASEXISTUSERNAME"
		return out, nil
	}
	if len(in.Username) == 11 {
		exists, err = checks.RegistrationNameExists(ctx, strconv.FormatInt(siteID, 10)+in.Username.String())
		if err != nil {
			return out, err
		}
		if exists {
			out.Outcome = "HASEXISTUSERNAME"
			return out, nil
		}
	}
	if !p.AllowRepeatedNickname {
		exists, err = checks.RegistrationNicknameExists(ctx, siteID, in.Nickname.String())
		if err != nil {
			return out, err
		}
		if exists {
			out.Outcome = "HASEXISTNICKNAME"
			return out, nil
		}
	}
	if p.Mode == 5 {
		exists, err = checks.RegistrationEmailExists(ctx, siteID, in.Email.String())
		if err != nil {
			return out, err
		}
		if exists {
			out.Outcome = "HASEXISTEMAIL"
			return out, nil
		}
	}
	if !strings.Contains(in.Email.String(), "@") {
		out.Outcome = "MAILERR"
		return out, nil
	}
	if p.DailyIPMaximum != 0 {
		count, e := checks.RegistrationDailyIPCount(ctx, ip)
		if e != nil {
			return out, e
		}
		if count > p.DailyIPMaximum {
			out.Outcome, out.DailyLimit = "DENIED", true
			return out, nil
		}
	}
	return out, nil
}

// The separately inspected latest helper remains an explicit parent-owned Go
// binding, not an inferred implementation from the controller's labels.
func NativeRegistrationCaptchaMatches(p NativeRegistrationPolicy, in NativeRegistrationInput, sessionCode legacy.Text, sessionPresent bool, arithmetic func(legacy.Text, string) (int64, error)) (bool, error) {
	if !p.ImageCaptcha {
		if len(in.CodeSource) < 4 {
			return false, legacy.ErrLegacySubstring
		}
		return stringEqualUnits(in.Code, in.CodeSource[:4]), nil
	}
	if !sessionPresent || sessionCode == nil {
		return false, nil
	}
	if p.CaptchaMode == 0 {
		return stringEqualUnits(in.Code, sessionCode), nil
	}
	operator := map[int64]string{2: "+", 3: "-", 4: "*"}[p.CaptchaMode]
	if operator == "" {
		return true, nil
	}
	if arithmetic == nil {
		return false, ErrNativeRegistrationPending
	}
	want, err := arithmetic(sessionCode, operator)
	if err != nil {
		return false, err
	}
	got, err := legacy.ParseCLRInt64ZhCN(in.Code)
	return got == want && err == nil, err
}

func stringEqualUnits(a, b legacy.Text) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
