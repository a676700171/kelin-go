package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func nativeMemberPasswordTestIdentity() *NativeMemberPasswordIdentity {
	return &NativeMemberPasswordIdentity{UserID: 23, UserIDText: legacy.TextFromString("23"), Password: legacy.TextFromString("MyPass"), ManagerLevel: legacy.TextFromString("02")}
}

func nativeMemberPasswordTestTime(day, hour int) time.Time {
	return time.Date(2026, 11, day, hour, 30, 45, 123000000, time.FixedZone("source-clock", 8*3600))
}

func nativeMemberPasswordTestGate(t *testing.T, clockValues ...time.Time) (NativeMemberPasswordGate, *int) {
	t.Helper()
	calls := 0
	g := NativeMemberPasswordGate{CheckCode: legacy.Text{}}
	g.Now = func() (time.Time, error) {
		if calls >= len(clockValues) {
			t.Fatal("unexpected additional clock sample")
		}
		value := clockValues[calls]
		calls++
		return value, nil
	}
	return g, &calls
}

func TestNativeMemberPasswordGateGoldenCryptoAndRawUserID(t *testing.T) {
	for _, tc := range []struct {
		user  string
		day   int
		token string
	}{
		{"23", 15, "72345FE8DDED8D07"},
		{"023", 15, "F99F1B670E7A8905"},
		{"23", 1, "6337B32DF066E4AE"},
		{"23", 16, "298AC99C041BF174"},
		{"1000", 15, "C6189181BE07C2A6"},
	} {
		t.Run(tc.user+"/"+tc.token, func(t *testing.T) {
			got, err := nativeMemberPasswordDayToken(legacy.TextFromString(tc.user), nativeMemberPasswordTestTime(tc.day, 10))
			if err != nil || got.String() != tc.token || len(got) != 16 {
				t.Fatalf("original triple MD5 vector changed: %q, %v", got.String(), err)
			}
		})
	}
	identity := nativeMemberPasswordTestIdentity()
	identity.UserIDText = legacy.TextFromString("023")
	now := nativeMemberPasswordTestTime(15, 10)
	g, calls := nativeMemberPasswordTestGate(t, now, now, now)
	got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: identity, Submitted: legacy.TextFromString("mypass")})
	if err != nil || got.Outcome != NativeMemberPasswordGranted || got.CookieWrite == nil || got.CookieWrite.Name != "GET023" || got.CookieWrite.Value.String() != "F99F1B670E7A8905" || *calls != 3 {
		t.Fatalf("original userid text reformatted: %+v, %v, calls=%d", got, err, *calls)
	}
}

func TestNativeMemberPasswordGateOrdinaryMemberAndOneHourCookie(t *testing.T) {
	first := nativeMemberPasswordTestTime(15, 10)
	expiryBase := first.Add(2 * time.Second)
	checked := first.Add(3 * time.Second)
	g, calls := nativeMemberPasswordTestGate(t, first, expiryBase, checked)
	got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: nativeMemberPasswordTestIdentity(), Submitted: legacy.TextFromString("MYPASS")})
	if err != nil || got.Outcome != NativeMemberPasswordGranted || got.CookieWrite == nil || got.CookieWrite.Name != "GET23" || got.CookieWrite.Value.String() != "72345FE8DDED8D07" || !got.CookieWrite.Expires.Equal(expiryBase.Add(time.Hour)) || *calls != 3 {
		t.Fatalf("ordinary 02 approval or source clock order changed: %+v, %v, calls=%d", got, err, *calls)
	}
}

func TestNativeMemberPasswordGatePasswordRules(t *testing.T) {
	for _, tc := range []struct {
		name, stored, submitted, role, code string
		want                                NativeMemberPasswordGateOutcome
	}{
		{"plain-case-fold", "MyPass", "mypass", "02", "", NativeMemberPasswordGranted},
		{"original-hash-upper", "BC4B2A76B9719D91", "hello", "02", "", NativeMemberPasswordGranted},
		{"original-hash-lower", "bc4b2a76b9719d91", "hello", "03", "", NativeMemberPasswordGranted},
		{"16-units-no-plain", "ABCDEFGHIJKLMNOP", "abcdefghijklmnop", "02", "", NativeMemberPasswordRejected},
		{"16-utf16-not-runes", "\U0001f600\U0001f600\U0001f600\U0001f600\U0001f600\U0001f600\U0001f600\U0001f600", "\U0001f600\U0001f600\U0001f600\U0001f600\U0001f600\U0001f600\U0001f600\U0001f600", "02", "", NativeMemberPasswordRejected},
		{"master-code-exact", "MyPass", "ROOT", "00", "ROOT", NativeMemberPasswordGranted},
		{"master-code-case-sensitive", "MyPass", "root", "00", "ROOT", NativeMemberPasswordRejected},
		{"master-no-account-fallback", "MyPass", "MyPass", "00", "ROOT", NativeMemberPasswordRejected},
		{"master-empty-code-account", "MyPass", "mypass", "00", "", NativeMemberPasswordGranted},
		{"ordinary-not-master", "MyPass", "ROOT", "02", "ROOT", NativeMemberPasswordRejected},
		{"ordinary-normal-with-code", "MyPass", "mypass", "02", "ROOT", NativeMemberPasswordGranted},
		{"01-not-master", "MyPass", "ROOT", "01", "ROOT", NativeMemberPasswordRejected},
		{"master-code-no-trim", "MyPass", " ROOT ", "00", "ROOT", NativeMemberPasswordRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			identity := nativeMemberPasswordTestIdentity()
			identity.Password, identity.ManagerLevel = legacy.TextFromString(tc.stored), legacy.TextFromString(tc.role)
			now := nativeMemberPasswordTestTime(15, 10)
			values := []time.Time{now}
			if tc.want == NativeMemberPasswordGranted {
				values = append(values, now, now)
			}
			g, calls := nativeMemberPasswordTestGate(t, values...)
			g.CheckCode = legacy.TextFromString(tc.code)
			got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: identity, Submitted: legacy.TextFromString(tc.submitted)})
			if err != nil || got.Outcome != tc.want || (got.CookieWrite != nil) != (tc.want == NativeMemberPasswordGranted) || *calls != len(values) {
				t.Fatalf("password policy changed: %+v, %v, calls=%d", got, err, *calls)
			}
		})
	}
}

func TestNativeMemberPasswordGateCookieFallbackIsExactAndNeverRenewed(t *testing.T) {
	for _, tc := range []struct {
		name, submitted, cookieName, cookieValue string
		cookiePresent                            bool
		want                                     NativeMemberPasswordGateOutcome
	}{
		{"empty-valid", "", "GET23", "72345FE8DDED8D07", true, NativeMemberPasswordGranted},
		{"bad-password-valid-cookie", "wrong", "GET23", "72345FE8DDED8D07", true, NativeMemberPasswordGranted},
		{"bad-password-absent", "wrong", "", "", false, NativeMemberPasswordRejected},
		{"empty-absent", "", "", "", false, NativeMemberPasswordRequired},
		{"other-user-name", "", "GET24", "72345FE8DDED8D07", true, NativeMemberPasswordRequired},
		{"other-user-value", "", "GET23", "C6189181BE07C2A6", true, NativeMemberPasswordRequired},
		{"name-is-case-sensitive", "", "get23", "72345FE8DDED8D07", true, NativeMemberPasswordRequired},
		{"value-is-case-sensitive", "", "GET23", "72345fe8dded8d07", true, NativeMemberPasswordRequired},
		{"empty-value", "", "GET23", "", true, NativeMemberPasswordRequired},
		{"yesterday-value", "", "GET23", "298AC99C041BF174", true, NativeMemberPasswordRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, calls := nativeMemberPasswordTestGate(t, nativeMemberPasswordTestTime(15, 10))
			input := NativeMemberPasswordGateInput{Identity: nativeMemberPasswordTestIdentity(), Submitted: legacy.TextFromString(tc.submitted)}
			if tc.cookiePresent {
				input.Cookie = &NativeMemberPasswordCookie{Name: tc.cookieName, Value: legacy.TextFromString(tc.cookieValue)}
			}
			got, err := g.Evaluate(input)
			if err != nil || got.Outcome != tc.want || got.CookieWrite != nil || *calls != 1 {
				t.Fatalf("Cookie fallback/renewal changed: %+v, %v, calls=%d", got, err, *calls)
			}
		})
	}

	// The source does not receive a request Cookie's expiry timestamp. A value
	// still submitted on the same day is checked, not assigned an invented age.
	g, _ := nativeMemberPasswordTestGate(t, nativeMemberPasswordTestTime(15, 20))
	got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: nativeMemberPasswordTestIdentity(), Submitted: legacy.Text{}, Cookie: &NativeMemberPasswordCookie{Name: "GET23", Value: legacy.TextFromString("72345FE8DDED8D07")}})
	if err != nil || got.Outcome != NativeMemberPasswordGranted || got.CookieWrite != nil {
		t.Fatal(got, err)
	}
}

func TestNativeMemberPasswordGateMasterFailureAlsoUsesExistingCookie(t *testing.T) {
	g, _ := nativeMemberPasswordTestGate(t, nativeMemberPasswordTestTime(15, 10))
	g.CheckCode = legacy.TextFromString("ROOT")
	identity := nativeMemberPasswordTestIdentity()
	identity.ManagerLevel = legacy.TextFromString("00")
	got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: identity, Submitted: legacy.TextFromString("root"), Cookie: &NativeMemberPasswordCookie{Name: "GET23", Value: legacy.TextFromString("72345FE8DDED8D07")}})
	if err != nil || got.Outcome != NativeMemberPasswordGranted || got.CookieWrite != nil {
		t.Fatalf("master failure removed original Cookie fallback: %+v, %v", got, err)
	}
}

func TestNativeMemberPasswordGateUsesDayOfMonthAndClockLocation(t *testing.T) {
	identity := nativeMemberPasswordTestIdentity()
	for _, now := range []time.Time{
		time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC),
		time.Date(2027, 1, 15, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 15, 0, 1, 0, 0, time.FixedZone("plus8", 8*3600)),
	} {
		g, _ := nativeMemberPasswordTestGate(t, now)
		got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: identity, Submitted: legacy.Text{}, Cookie: &NativeMemberPasswordCookie{Name: "GET23", Value: legacy.TextFromString("72345FE8DDED8D07")}})
		if err != nil || got.Outcome != NativeMemberPasswordGranted {
			t.Fatalf("source Day replaced with UTC/day-of-year/full-date: %+v, %v", got, err)
		}
	}
	// At local day 16, UTC is still day 15: the day-15 Cookie must fail.
	g, _ := nativeMemberPasswordTestGate(t, time.Date(2026, 11, 16, 0, 1, 0, 0, time.FixedZone("plus8", 8*3600)))
	got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: identity, Submitted: legacy.Text{}, Cookie: &NativeMemberPasswordCookie{Name: "GET23", Value: legacy.TextFromString("72345FE8DDED8D07")}})
	if err != nil || got.Outcome != NativeMemberPasswordRequired {
		t.Fatal(got, err)
	}
}

func TestNativeMemberPasswordGateMidnightPreservesClockOrder(t *testing.T) {
	first := time.Date(2026, 11, 15, 23, 59, 59, 0, time.FixedZone("plus8", 8*3600))
	later := first.Add(2 * time.Second)
	for _, disable := range []bool{false, true} {
		g, calls := nativeMemberPasswordTestGate(t, first, later, later)
		want := NativeMemberPasswordRejected
		if disable {
			g.PasswordPromptDisabled = legacy.TextFromString("1")
			want = NativeMemberPasswordBypassed
		}
		got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: nativeMemberPasswordTestIdentity(), Submitted: legacy.TextFromString("MyPass"), Cookie: &NativeMemberPasswordCookie{Name: "GET23", Value: legacy.TextFromString("298AC99C041BF174")}})
		if err != nil || got.Outcome != want || got.CookieWrite == nil || got.CookieWrite.Value.String() != "72345FE8DDED8D07" || !got.CookieWrite.Expires.Equal(later.Add(time.Hour)) || *calls != 3 {
			t.Fatalf("new token compared with only the issue day or old Cookie fallback added: %+v, %v", got, err)
		}
	}
}

func TestNativeMemberPasswordGatePromptDisableIsOnlyExactOne(t *testing.T) {
	for _, disable := range []legacy.Text{nil, legacy.Text{}, legacy.TextFromString("0"), legacy.TextFromString("01"), legacy.TextFromString("1 "), legacy.TextFromString(" 1"), legacy.TextFromString("\uff11"), legacy.TextFromString("1")} {
		for _, submitted := range []string{"", "wrong"} {
			t.Run(disable.String()+"/"+submitted, func(t *testing.T) {
				g, _ := nativeMemberPasswordTestGate(t, nativeMemberPasswordTestTime(15, 10))
				g.PasswordPromptDisabled = disable
				want := NativeMemberPasswordRequired
				if submitted != "" {
					want = NativeMemberPasswordRejected
				}
				if slices.Equal(disable, legacy.TextFromString("1")) {
					want = NativeMemberPasswordBypassed
				}
				got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: nativeMemberPasswordTestIdentity(), Submitted: legacy.TextFromString(submitted)})
				if err != nil || got.Outcome != want || got.CookieWrite != nil {
					t.Fatalf("disable flag fabricated approval/Cookie: %+v, %v", got, err)
				}
			})
		}
	}
	for _, submitted := range []string{"", "MyPass"} {
		now := nativeMemberPasswordTestTime(15, 10)
		values := []time.Time{now}
		if submitted != "" {
			values = append(values, now, now)
		}
		g, _ := nativeMemberPasswordTestGate(t, values...)
		g.PasswordPromptDisabled = legacy.TextFromString("1")
		got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: nativeMemberPasswordTestIdentity(), Submitted: legacy.TextFromString(submitted), Cookie: &NativeMemberPasswordCookie{Name: "GET23", Value: legacy.TextFromString("72345FE8DDED8D07")}})
		if err != nil || got.Outcome != NativeMemberPasswordGranted || (got.CookieWrite != nil) != (submitted != "") {
			t.Fatalf("real approval mislabeled as bypass: %+v, %v", got, err)
		}
	}
}

func TestNativeMemberPasswordGateLoginAndMissingDependencies(t *testing.T) {
	for _, identity := range []*NativeMemberPasswordIdentity{nil, {UserID: 0}, {UserID: -1}, {UserID: 23, UserIDText: legacy.TextFromString("0")}} {
		got, err := (NativeMemberPasswordGate{}).Evaluate(NativeMemberPasswordGateInput{Identity: identity})
		if err != nil || got.Outcome != NativeMemberPasswordLoginRequired || got.CookieWrite != nil {
			t.Fatal(got, err)
		}
	}
	for _, kind := range []string{"userid-text", "submitted", "check-code", "password", "role-for-master-choice", "clock", "disabled-still-needs-clock"} {
		t.Run(kind, func(t *testing.T) {
			identity := nativeMemberPasswordTestIdentity()
			input := NativeMemberPasswordGateInput{Identity: identity, Submitted: legacy.TextFromString("wrong")}
			g := NativeMemberPasswordGate{CheckCode: legacy.Text{}, Now: func() (time.Time, error) { return nativeMemberPasswordTestTime(15, 10), nil }}
			switch kind {
			case "userid-text":
				identity.UserIDText = nil
			case "submitted":
				input.Submitted = nil
			case "check-code":
				g.CheckCode = nil
			case "password":
				identity.Password = nil
			case "role-for-master-choice":
				g.CheckCode, identity.ManagerLevel = legacy.TextFromString("ROOT"), nil
			case "clock":
				g.Now = nil
			case "disabled-still-needs-clock":
				g.Now, g.PasswordPromptDisabled = nil, legacy.TextFromString("1")
			}
			got, err := g.Evaluate(input)
			if !errors.Is(err, ErrNativeMemberPasswordGateDependencies) || got.Outcome != "" || got.CookieWrite != nil {
				t.Fatalf("missing dependency fabricated decision: %+v, %v", got, err)
			}
			if strings.Contains(err.Error(), "MyPass") || strings.Contains(err.Error(), "ROOT") {
				t.Fatal("dependency error leaked password")
			}
		})
	}
	// Unreached credential/config dependencies are not invented on Cookie-only flow.
	identity := nativeMemberPasswordTestIdentity()
	identity.Password, identity.ManagerLevel = nil, nil
	g, _ := nativeMemberPasswordTestGate(t, nativeMemberPasswordTestTime(15, 10))
	g.CheckCode = nil
	got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: identity, Submitted: legacy.Text{}, Cookie: &NativeMemberPasswordCookie{Name: "GET23", Value: legacy.TextFromString("72345FE8DDED8D07")}})
	if err != nil || got.Outcome != NativeMemberPasswordGranted || got.CookieWrite != nil {
		t.Fatal(got, err)
	}
}

func TestNativeMemberPasswordGateClockFailuresNeverApprove(t *testing.T) {
	marker := errors.New("clock unavailable")
	for _, failAt := range []int{0, 1, 2} {
		t.Run(string(rune('0'+failAt)), func(t *testing.T) {
			calls := 0
			g := NativeMemberPasswordGate{CheckCode: legacy.Text{}, Now: func() (time.Time, error) {
				current := calls
				calls++
				if current == failAt {
					return time.Time{}, marker
				}
				return nativeMemberPasswordTestTime(15, 10), nil
			}}
			got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: nativeMemberPasswordTestIdentity(), Submitted: legacy.TextFromString("MyPass")})
			if !errors.Is(err, marker) || got.Outcome != "" || got.CookieWrite != nil || calls != failAt+1 {
				t.Fatalf("clock failure exposed approval/partial write plan: %+v, %v", got, err)
			}
		})
	}
	for _, now := range []time.Time{time.Date(0, 1, 1, 1, 0, 0, 0, time.UTC), time.Date(10000, 1, 1, 1, 0, 0, 0, time.UTC), time.Date(9999, 12, 31, 23, 30, 0, 0, time.UTC)} {
		g, _ := nativeMemberPasswordTestGate(t, now, now, now)
		got, err := g.Evaluate(NativeMemberPasswordGateInput{Identity: nativeMemberPasswordTestIdentity(), Submitted: legacy.TextFromString("MyPass")})
		if !errors.Is(err, ErrNativeMemberPasswordGateClock) || got.Outcome != "" || got.CookieWrite != nil {
			t.Fatal(got, err)
		}
	}
}

func TestNativeMemberPasswordGateDoesNotMutateInputs(t *testing.T) {
	identity := nativeMemberPasswordTestIdentity()
	userBefore, passwordBefore, roleBefore := slices.Clone(identity.UserIDText), slices.Clone(identity.Password), slices.Clone(identity.ManagerLevel)
	input := NativeMemberPasswordGateInput{Identity: identity, Submitted: legacy.TextFromString("MyPass"), Cookie: &NativeMemberPasswordCookie{Name: "GET23", Value: legacy.TextFromString("old")}}
	submittedBefore, cookieBefore := slices.Clone(input.Submitted), slices.Clone(input.Cookie.Value)
	now := nativeMemberPasswordTestTime(15, 10)
	g, _ := nativeMemberPasswordTestGate(t, now, now, now)
	got, err := g.Evaluate(input)
	if err != nil || got.Outcome != NativeMemberPasswordGranted || got.CookieWrite == nil {
		t.Fatal(got, err)
	}
	got.CookieWrite.Value[0] = 'X'
	if !slices.Equal(identity.UserIDText, userBefore) || !slices.Equal(identity.Password, passwordBefore) || !slices.Equal(identity.ManagerLevel, roleBefore) || !slices.Equal(input.Submitted, submittedBefore) || !slices.Equal(input.Cookie.Value, cookieBefore) {
		t.Fatal("pure gate modified caller identity/request/Cookie")
	}
}
