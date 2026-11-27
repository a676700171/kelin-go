package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// Controlled Page_Load composition; this does not exercise native SQL or HTTP.
func TestWAPRegistrationSubmissionPageTailComposition(t *testing.T) {
	for _, name := range []string{"close", "waiting", "empty", "wrong-code", "short-source", "write-error", "write-pending", "success"} {
		t.Run(name, func(t *testing.T) {
			x := legacy.TextFromString
			q := newRegistrationPageProbe(t)
			q.sms.IsClose, q.s.CheckIPTime = 3, x("0")
			q.s.INFO, q.s.ERROR = x("before-info"), x("before-error")
			q.s.UserID, q.s.WML.UserID, q.s.WML.SID = x("0"), x("0"), q.s.SID
			q.values = map[string]legacy.Text{
				"action": x("goadd"), "lice": x("yes"), "tousername": x("AbC"),
				"tonickname": {0xd800, 0, 0xdc00}, "topassword": x(" raw password "),
				"tomobile": nil, "tosex": x("not-an-integer"), "toemail": x("not-an-email"),
				"codecheck": x("1234"), "codechecks": x("1234unused"), "regcode": x("unused"),
			}
			fields := []string{"action", "lice", "tousername", "tonickname", "topassword", "tomobile", "tosex", "toemail", "codecheck", "codechecks", "regcode"}
			want := []string{"new-domain", "domain", "new-sms", "sms", "format"}
			for _, field := range fields {
				want = append(want, "request:"+field)
			}
			want = append(want, "submit")
			info, errorText, tail, written := "before-info", "before-error", true, false
			writeFailure := errors.New("write failed after identity")
			pendingFailure := registrationPending("unqualified continuation")
			hit := func(event string) { q.events = append(q.events, event) }
			p := WAPRegistrationSubmissionSteps{
				CheckIPTime: func(interval int64) (bool, error) {
					if interval != 0 {
						t.Fatal("wrong interval")
					}
					hit("check-ip")
					return name == "waiting", nil
				},
				IsNotChinese: func(legacy.Text) (bool, error) { hit("username-format"); return true, nil },
				IndexOf:      func(legacy.Text, legacy.Text) (int, error) { hit("filter"); return -1, nil },
				UsernameExists: func(any, legacy.Text) (bool, error) {
					hit("username-exists")
					return false, nil
				},
				NicknameExists: func(any, legacy.Text, legacy.Text) (bool, error) {
					hit("nickname-exists")
					return false, nil
				},
				Write: func(s *WAPRegistrationState) error {
					if s != q.s {
						t.Fatal("submission created a different frame")
					}
					hit("write")
					s.UserID = x("987")
					if name == "write-error" {
						return writeFailure
					}
					if name == "write-pending" {
						return pendingFailure
					}
					return nil
				},
				ExceptionText: func(err error) (legacy.Text, error) {
					if !errors.Is(err, writeFailure) {
						t.Fatal("non-write exception entered catch", err)
					}
					hit("exception-text")
					return legacy.Text{0xd800, '<'}, nil
				},
				ErrorToString: func(raw legacy.Text) (legacy.Text, error) {
					if !reflect.DeepEqual(raw, legacy.Text{0xd800, '<'}) {
						t.Fatal("catch lost raw exception units")
					}
					hit("error-text")
					return x("formatted-error"), nil
				},
			}
			q.p.ProcessSubmission = func(s *WAPRegistrationState) error {
				hit("submit")
				return ProcessWAPRegistrationSubmission(s, p)
			}
			if name == "close" {
				q.s.SMSAllReg, info = x("global-sms"), "CLOSE"
			} else {
				want = append(want, "check-ip")
				switch name {
				case "waiting":
					info = "WAITING"
				case "empty":
					q.values["codecheck"], info = x(""), "NULL"
				case "wrong-code":
					q.values["codecheck"], info = x("1235"), "CHECKERR"
				case "short-source":
					q.values["codechecks"], tail = x("123"), false
				default:
					want = append(want, "username-format", "filter", "username-exists", "nickname-exists", "write")
					written = true
					if name == "write-error" {
						want = append(want, "exception-text", "error-text")
						errorText = "formatted-error"
					} else if name == "write-pending" {
						tail = false
					} else {
						info = "OK"
					}
				}
			}
			if tail {
				want = append(want, "recent")
			}
			frame, wml, css := q.s.WAPLoadBodyState, q.s.WML, q.s.CSS
			sid, r := slices.Clone(q.s.SID), slices.Clone(q.s.R)
			err := LoadWAPRegistrationPage(q.s, q.p)
			if tail && err != nil {
				t.Fatal(err)
			}
			if name == "write-pending" && !errors.Is(err, pendingFailure) {
				t.Fatal("pending error was hidden", err)
			}
			if name == "short-source" {
				var short *WAPBookViewContentError
				if !errors.As(err, &short) || short.Parameter != "length" {
					t.Fatal("pre-write exception was hidden", err)
				}
			}
			if !slices.Equal(q.events, want) || q.s.INFO.String() != info || q.s.ERROR.String() != errorText {
				t.Fatal("event/result mismatch", q.events, want, q.s.INFO, q.s.ERROR)
			}
			if (q.s.RecentUsers != nil) != tail || (q.s.CheckCodeInfo.String() == "5432") != tail {
				t.Fatal("wrong page-tail continuation")
			}
			userID := "0"
			if written {
				userID = "987"
			}
			if q.s.UserID.String() != userID || q.s.WML.UserID.String() != "0" || q.s.WAPLoadBodyState != frame || q.s.WML != wml || q.s.CSS != css || !slices.Equal(q.s.SID, sid) || !slices.Equal(q.s.WML.SID, sid) || !slices.Equal(q.s.R, r) {
				t.Fatal("partial identity was rolled back or base frame was rebuilt")
			}
			for field, got := range map[string]legacy.Text{"tousername": q.s.Username, "tonickname": q.s.Nickname, "topassword": q.s.Password, "tomobile": q.s.Mobile, "tosex": q.s.Sex, "toemail": q.s.Email} {
				if !reflect.DeepEqual(got, q.values[field]) {
					t.Fatal("request field normalized or parsed", field)
				}
			}
		})
	}
}
