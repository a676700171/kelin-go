package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type nativeRegistrationCheckFixture struct {
	calls                  []string
	invite, seconds, daily int64
	exists                 map[string]bool
	err                    error
}

func (f *nativeRegistrationCheckFixture) RegistrationCodeUserID(context.Context, string) (int64, error) {
	f.calls = append(f.calls, "invite")
	return f.invite, f.err
}
func (f *nativeRegistrationCheckFixture) UserActionSeconds(context.Context, int64, int64, string) (int64, error) {
	f.calls = append(f.calls, "ip")
	return f.seconds, f.err
}
func (f *nativeRegistrationCheckFixture) RegistrationNameExists(_ context.Context, name string) (bool, error) {
	f.calls = append(f.calls, "name:"+name)
	return f.exists["name:"+name], f.err
}
func (f *nativeRegistrationCheckFixture) RegistrationNicknameExists(context.Context, int64, string) (bool, error) {
	f.calls = append(f.calls, "nickname")
	return f.exists["nickname"], f.err
}
func (f *nativeRegistrationCheckFixture) RegistrationEmailExists(context.Context, int64, string) (bool, error) {
	f.calls = append(f.calls, "email")
	return f.exists["email"], f.err
}
func (f *nativeRegistrationCheckFixture) RegistrationDailyIPCount(context.Context, string) (int64, error) {
	f.calls = append(f.calls, "daily")
	return f.daily, f.err
}
func nativeRegistrationTestInput() NativeRegistrationInput {
	t := legacy.TextFromString
	return NativeRegistrationInput{Username: t("abcdefghijk"), Nickname: t("fixture"), Password: t("private"), Mobile: t("13"), Sex: t("0"), Email: t("a@b"), Code: t("1234"), CodeSource: t("12345"), Invitation: t("fixture"), Referral: t("")}
}
func nativeRegistrationTestAdmission(p NativeRegistrationPolicy, in NativeRegistrationInput, f *nativeRegistrationCheckFixture) (NativeRegistrationAdmission, error) {
	return AdmitNativeRegistration(context.Background(), p, in, 500, 0, "127.0.0.1", f, func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, func() (bool, error) { f.calls = append(f.calls, "captcha"); return true, nil })
}
func TestNativeRegistrationLatestValidationOrder(t *testing.T) {
	f := &nativeRegistrationCheckFixture{seconds: 10}
	out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{Mode: 5, IPInterval: 2, DailyIPMaximum: 4}, nativeRegistrationTestInput(), f)
	want := []string{"ip", "captcha", "name:abcdefghijk", "name:500abcdefghijk", "nickname", "email", "daily"}
	if err != nil || out.Outcome != "" || !reflect.DeepEqual(f.calls, want) {
		t.Fatal(out, err, f.calls)
	}
}
func TestNativeRegistrationAllManualModes(t *testing.T) {
	for _, mode := range []int64{0, 3, 4, 5} {
		t.Run(string(rune('0'+mode)), func(t *testing.T) {
			out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{Mode: mode}, nativeRegistrationTestInput(), &nativeRegistrationCheckFixture{})
			if err != nil || out.Outcome != "" {
				t.Fatal(out, err)
			}
		})
	}
}
func TestNativeRegistrationInviteLookupPrecedesOverrideAndModeGate(t *testing.T) {
	f := &nativeRegistrationCheckFixture{invite: 42}
	out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{Mode: 4, SMSOverride: "configured"}, nativeRegistrationTestInput(), f)
	if err != nil || out.Outcome != "CLOSED" || !reflect.DeepEqual(f.calls, []string{"invite"}) {
		t.Fatal(out, err, f.calls)
	}
}
func TestNativeRegistrationInvalidInvitePrecedesIPAndFields(t *testing.T) {
	f := &nativeRegistrationCheckFixture{invite: -1}
	out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{Mode: 4, IPInterval: 1}, NativeRegistrationInput{}, f)
	if err != nil || out.Outcome != "REGCODEERR" || !reflect.DeepEqual(f.calls, []string{"invite"}) {
		t.Fatal(out, err, f.calls)
	}
}
func TestNativeRegistrationIPIntervalStrictGreater(t *testing.T) {
	for _, seconds := range []int64{4, 5, 6} {
		out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{Mode: 0, IPInterval: 5}, nativeRegistrationTestInput(), &nativeRegistrationCheckFixture{seconds: seconds})
		if err != nil || (out.Outcome == "WAITING") != (seconds < 5) {
			t.Fatal(seconds, out, err)
		}
	}
}
func TestNativeRegistrationFiveBlankFieldsBeforeCaptcha(t *testing.T) {
	for _, name := range []string{"username", "nickname", "password", "email", "code"} {
		t.Run(name, func(t *testing.T) {
			in := nativeRegistrationTestInput()
			blank := legacy.TextFromString(" \t ")
			switch name {
			case "username":
				in.Username = blank
			case "nickname":
				in.Nickname = blank
			case "password":
				in.Password = blank
			case "email":
				in.Email = blank
			case "code":
				in.Code = blank
			}
			f := &nativeRegistrationCheckFixture{}
			out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{}, in, f)
			if err != nil || out.Outcome != "NULL" || len(f.calls) != 0 {
				t.Fatal(out, err, f.calls)
			}
		})
	}
}
func TestNativeRegistrationNumericGateBeforeCaptcha(t *testing.T) {
	in := nativeRegistrationTestInput()
	in.Code = legacy.TextFromString("not numeric")
	f := &nativeRegistrationCheckFixture{}
	out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{}, in, f)
	if err != nil || out.Outcome != "CHECKERR" || len(f.calls) != 0 {
		t.Fatal(out, err, f.calls)
	}
}
func TestNativeRegistrationElevenUnitAliasCanReject(t *testing.T) {
	f := &nativeRegistrationCheckFixture{exists: map[string]bool{"name:500abcdefghijk": true}}
	out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{}, nativeRegistrationTestInput(), f)
	if err != nil || out.Outcome != "HASEXISTUSERNAME" || f.calls[len(f.calls)-1] != "name:500abcdefghijk" {
		t.Fatal(out, err, f.calls)
	}
}
func TestNativeRegistrationNicknameSwitchSkipsOnlyNickname(t *testing.T) {
	f := &nativeRegistrationCheckFixture{exists: map[string]bool{"nickname": true}}
	out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{Mode: 5, AllowRepeatedNickname: true}, nativeRegistrationTestInput(), f)
	if err != nil || out.Outcome != "" || reflect.DeepEqual(f.calls, []string{"nickname"}) {
		t.Fatal(out, err, f.calls)
	}
	for _, call := range f.calls {
		if call == "nickname" {
			t.Fatal("nickname lookup was not skipped")
		}
	}
	if f.calls[len(f.calls)-1] != "email" {
		t.Fatal(f.calls)
	}
}
func TestNativeRegistrationModeFiveEmailDuplicatePrecedesAtSign(t *testing.T) {
	in := nativeRegistrationTestInput()
	in.Email = legacy.TextFromString("invalid")
	out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{Mode: 5}, in, &nativeRegistrationCheckFixture{exists: map[string]bool{"email": true}})
	if err != nil || out.Outcome != "HASEXISTEMAIL" {
		t.Fatal(out, err)
	}
	out, err = nativeRegistrationTestAdmission(NativeRegistrationPolicy{Mode: 0}, in, &nativeRegistrationCheckFixture{exists: map[string]bool{"email": true}})
	if err != nil || out.Outcome != "MAILERR" {
		t.Fatal(out, err)
	}
}
func TestNativeRegistrationDailyCapUsesStrictGreater(t *testing.T) {
	for _, count := range []int64{2, 3, 4} {
		out, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{DailyIPMaximum: 3}, nativeRegistrationTestInput(), &nativeRegistrationCheckFixture{daily: count})
		if err != nil || out.DailyLimit != (count > 3) {
			t.Fatal(count, out, err)
		}
	}
}
func TestNativeRegistrationCheckErrorStopsSequence(t *testing.T) {
	want := errors.New("fixture error")
	f := &nativeRegistrationCheckFixture{err: want}
	_, err := nativeRegistrationTestAdmission(NativeRegistrationPolicy{}, nativeRegistrationTestInput(), f)
	if !errors.Is(err, want) || f.calls[len(f.calls)-1] != "name:abcdefghijk" {
		t.Fatal(err, f.calls)
	}
}
func TestNativeRegistrationCaptchaArithmeticDispatchAndSignedResult(t *testing.T) {
	for mode, op := range map[int64]string{2: "+", 3: "-", 4: "*"} {
		in := nativeRegistrationTestInput()
		in.Code = legacy.TextFromString("-2")
		ok, err := NativeRegistrationCaptchaMatches(NativeRegistrationPolicy{ImageCaptcha: true, CaptchaMode: mode}, in, legacy.TextFromString("1234"), true, func(code legacy.Text, got string) (int64, error) {
			if got != op || code.String() != "1234" {
				t.Fatal(code, got)
			}
			return -2, nil
		})
		if err != nil || !ok {
			t.Fatal(mode, ok, err)
		}
	}
}
func TestNativeRegistrationCaptchaMissingOrUnboundArithmetic(t *testing.T) {
	in := nativeRegistrationTestInput()
	if ok, err := NativeRegistrationCaptchaMatches(NativeRegistrationPolicy{ImageCaptcha: true, CaptchaMode: 2}, in, nil, false, nil); ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := NativeRegistrationCaptchaMatches(NativeRegistrationPolicy{ImageCaptcha: true, CaptchaMode: 2}, in, legacy.TextFromString("1234"), true, nil); ok || !errors.Is(err, ErrNativeRegistrationPending) {
		t.Fatal(ok, err)
	}
	if ok, err := NativeRegistrationCaptchaMatches(NativeRegistrationPolicy{ImageCaptcha: true, CaptchaMode: 1}, in, nil, true, nil); ok || err != nil {
		t.Fatal("nil Session object treated as present", ok, err)
	}
}
func TestNativeRegistrationTextCaptchaKeepsOriginalPrefixAndShortError(t *testing.T) {
	in := nativeRegistrationTestInput()
	if ok, err := NativeRegistrationCaptchaMatches(NativeRegistrationPolicy{}, in, nil, false, nil); !ok || err != nil {
		t.Fatal(ok, err)
	}
	in.CodeSource = legacy.TextFromString("123")
	if ok, err := NativeRegistrationCaptchaMatches(NativeRegistrationPolicy{}, in, nil, false, nil); ok || !errors.Is(err, legacy.ErrLegacySubstring) {
		t.Fatal(ok, err)
	}
}
