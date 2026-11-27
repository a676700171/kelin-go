package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

// This ledger models callback outcomes, not native commit/identity semantics.
// It does not qualify any production binding or authorize a registration route.
type registrationSequenceLedger20261108 struct {
	attempted            []string
	committed            []string
	plans                map[string]registrationWritePlan
	rewardArgs           []int64
	inviteArgs           []any
	admittedInput        RegistrationInput
	admittedSite         auth.SiteInfo
	failStep             string
	failure              error
	userID               int64
	userError            error
	userCommittedOnError bool
	after                func(string)
	mutateAdmission      func(RegistrationInput)
}

func registrationSequenceFixture20261108() (RegistrationInput, *auth.SiteInfo) {
	referrer := int64(42)
	return RegistrationInput{
			SiteID: 7, Username: "member", Nickname: "newbie", Password: "secret",
			Sex: "0", Mobile: "13", Email: "member@example.test", IP: "127.0.0.1",
			Remark: "remark", InitialMoney: 8, MaxPerPage: 100,
			ReferrerID: &referrer, InviteMode: true, RegCode: "CODE0001",
		}, &auth.SiteInfo{
			Nickname: "owner", SiteName: "site", MailServer: "welcome body",
			SiteMoneyName: "coins", MoneyRegular: "0|0|0|0|12", LvlRegular: "0|0|0|0|3",
		}
}

func newRegistrationSequenceLedger20261108() *registrationSequenceLedger20261108 {
	return &registrationSequenceLedger20261108{
		plans: make(map[string]registrationWritePlan), userID: 501,
		failure: errors.New("sequence injected failure"),
	}
}

func (l *registrationSequenceLedger20261108) attempt(name string, commit bool) error {
	l.attempted = append(l.attempted, name)
	if l.after != nil {
		l.after(name)
	}
	if name == l.failStep {
		return l.failure
	}
	if commit {
		l.committed = append(l.committed, name)
	}
	return nil
}

func (l *registrationSequenceLedger20261108) steps() registrationWriteSteps {
	return registrationWriteSteps{
		Admit: func(_ context.Context, in RegistrationInput, site auth.SiteInfo) error {
			l.admittedInput, l.admittedSite = in, site
			if l.mutateAdmission != nil {
				l.mutateAdmission(in)
			}
			return l.attempt("admit", false)
		},
		InsertUser: func(_ context.Context, plan registrationWritePlan) (int64, error) {
			l.plans["user"] = plan
			if err := l.attempt("user", false); err != nil {
				return l.userID, err
			}
			if l.userError != nil {
				if l.userCommittedOnError {
					l.committed = append(l.committed, "user")
				}
				return l.userID, l.userError
			}
			l.committed = append(l.committed, "user")
			return l.userID, nil
		},
		Insert: func(_ context.Context, plan registrationWritePlan) error {
			name := "friend"
			if plan.table == "wap_message" {
				name = "referral"
				if strings.HasSuffix(plan.args[3].(string), " \u6b22\u8fce\u60a8\uff01") {
					name = "welcome"
				}
			}
			l.plans[name] = plan
			return l.attempt(name, true)
		},
		Reward: func(_ context.Context, referrer, money, experience int64) error {
			l.rewardArgs = []int64{referrer, money, experience}
			return l.attempt("reward", true)
		},
		Invite: func(_ context.Context, site, user int64, code string) error {
			l.inviteArgs = []any{site, user, code}
			return l.attempt("invite", true)
		},
	}
}

func registrationSequenceWantLedger20261108(t *testing.T, l *registrationSequenceLedger20261108, attempted, committed []string) {
	t.Helper()
	// Join distinguishes order and duplicate calls while treating nil and empty equally.
	if strings.Join(l.attempted, ",") != strings.Join(attempted, ",") ||
		strings.Join(l.committed, ",") != strings.Join(committed, ",") {
		t.Fatalf("ledger attempted=%v committed=%v; want attempted=%v committed=%v", l.attempted, l.committed, attempted, committed)
	}
}

func registrationSequenceWantPlan20261108(t *testing.T, l *registrationSequenceLedger20261108, name, table string, args []any) {
	t.Helper()
	plan, ok := l.plans[name]
	if !ok || plan.table != table || !reflect.DeepEqual(plan.args, args) {
		t.Fatalf("%s plan table=%q args=%#v; want table=%q args=%#v", name, plan.table, plan.args, table, args)
	}
}

func registrationSequenceWantOriginalPlans20261108(t *testing.T, l *registrationSequenceLedger20261108) {
	t.Helper()
	registrationSequenceWantPlan20261108(t, l, "user", "user", []any{
		int64(7), "member", "newbie", "ECD0E0F08EAB7690", "02", int64(0),
		"13", "member@example.test", int64(8), "127.0.0.1", int64(100), "remark",
	})
	user := l.plans["user"]
	if strings.Count(user.query, "?") != 12 || !strings.Contains(user.query,
		"(siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark,RegTime,LastLoginTime)") {
		t.Fatalf("original twelve user parameters/order changed: %s", user.query)
	}
	if _, ok := l.plans["welcome"]; ok {
		registrationSequenceWantPlan20261108(t, l, "welcome", "wap_message", []any{
			int64(7), int64(7), "owner", "site \u6b22\u8fce\u60a8\uff01", "welcome body", int64(501),
		})
	}
	if _, ok := l.plans["friend"]; ok {
		registrationSequenceWantPlan20261108(t, l, "friend", "wap_friends", []any{
			int64(7), int64(42), int64(501), "", "newbie",
		})
	}
	if _, ok := l.plans["referral"]; ok {
		registrationSequenceWantPlan20261108(t, l, "referral", "wap_message", []any{
			int64(7), int64(7), "owner",
			"\u65b0\u4f1a\u5458 newbie \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f9712\u4e2acoins\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a3",
			"\u63a8\u8350\u6210\u529f", int64(42),
		})
	}
}

func TestRegistrationWriteSequencePaths20261108(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		welcome, referral, invite bool
		writes                    []string
	}{
		{"none", false, false, false, []string{"user"}},
		{"invite-only", false, false, true, []string{"user", "invite"}},
		{"welcome-only", true, false, false, []string{"user", "welcome"}},
		{"referral-only", false, true, false, []string{"user", "reward", "friend", "referral"}},
		{"full-invite", true, true, true, []string{"user", "welcome", "reward", "friend", "referral", "invite"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, site := registrationSequenceFixture20261108()
			if !tc.welcome {
				site.MailServer = "\u00a0 \t\r\n"
			}
			if !tc.referral {
				in.ReferrerID = nil
			}
			in.InviteMode = tc.invite
			ledger := newRegistrationSequenceLedger20261108()
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
			if err != nil || id != 501 {
				t.Fatalf("id=%d err=%v", id, err)
			}
			registrationSequenceWantLedger20261108(t, ledger, append([]string{"admit"}, tc.writes...), tc.writes)
			registrationSequenceWantOriginalPlans20261108(t, ledger)
			if tc.referral && !reflect.DeepEqual(ledger.rewardArgs, []int64{42, 12, 3}) {
				t.Fatalf("reward args=%v", ledger.rewardArgs)
			}
			if tc.invite && !reflect.DeepEqual(ledger.inviteArgs, []any{int64(7), int64(501), "CODE0001"}) {
				t.Fatalf("invite args=%v", ledger.inviteArgs)
			}
		})
	}
}

func TestRegistrationWriteSequenceEveryFailurePrefix20261108(t *testing.T) {
	order := []string{"admit", "user", "welcome", "reward", "friend", "referral", "invite"}
	for index, name := range order {
		t.Run(name, func(t *testing.T) {
			in, site := registrationSequenceFixture20261108()
			ledger := newRegistrationSequenceLedger20261108()
			ledger.failStep = name
			if name == "user" {
				ledger.userID = 0
			}
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
			wantID := int64(0)
			if index > 1 {
				wantID = 501
			}
			if !errors.Is(err, ledger.failure) || id != wantID {
				t.Fatalf("id=%d err=%v; want id=%d original failure", id, err, wantID)
			}
			var committed []string
			if index > 1 {
				committed = order[1:index]
			}
			registrationSequenceWantLedger20261108(t, ledger, order[:index+1], committed)
		})
	}
}

func TestRegistrationWriteSequenceIdentityNoRetry20261108(t *testing.T) {
	identityFailure := errors.New("identity outcome unavailable")
	for _, tc := range []struct {
		name      string
		id        int64
		err       error
		committed bool
		wantID    int64
	}{
		{"insert-failed", 0, identityFailure, false, 0},
		{"identity-read-failed-after-commit", 0, identityFailure, true, 0},
		{"known-id-with-error", 501, identityFailure, true, 501},
		{"negative-id-with-error", -1, identityFailure, true, -1},
		{"unknown-zero-id", 0, nil, true, 0},
		{"unsupported-negative-id", -1, nil, true, 0},
		{"valid-max-id", math.MaxInt64, nil, true, math.MaxInt64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, site := registrationSequenceFixture20261108()
			if tc.err == nil && tc.id > 0 {
				in.ReferrerID, in.InviteMode, site.MailServer = nil, false, ""
			}
			ledger := newRegistrationSequenceLedger20261108()
			ledger.userID, ledger.userError, ledger.userCommittedOnError = tc.id, tc.err, tc.committed
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
			if id != tc.wantID {
				t.Fatalf("id=%d want=%d err=%v", id, tc.wantID, err)
			}
			if (tc.err != nil && !errors.Is(err, tc.err)) ||
				(tc.err == nil && tc.id <= 0 && !errors.Is(err, ErrRegistrationWritePending)) ||
				(tc.err == nil && tc.id > 0 && err != nil) {
				t.Fatalf("identity error changed: %v", err)
			}
			var committed []string
			if tc.committed {
				committed = []string{"user"}
			}
			registrationSequenceWantLedger20261108(t, ledger, []string{"admit", "user"}, committed)
		})
	}
}

func TestRegistrationWriteSequenceMissingBindingsZeroWrites20261108(t *testing.T) {
	for _, name := range []string{"site", "admit", "user", "welcome-insert", "referral-insert", "reward", "invite"} {
		t.Run(name, func(t *testing.T) {
			in, site := registrationSequenceFixture20261108()
			ledger := newRegistrationSequenceLedger20261108()
			steps := ledger.steps()
			switch name {
			case "site":
				site = nil
			case "admit":
				steps.Admit = nil
			case "user":
				steps.InsertUser = nil
			case "welcome-insert":
				in.ReferrerID, in.InviteMode, steps.Insert = nil, false, nil
			case "referral-insert":
				site.MailServer, in.InviteMode, steps.Insert = "", false, nil
			case "reward":
				steps.Reward = nil
			case "invite":
				steps.Invite = nil
			}
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, steps)
			if id != 0 || !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatalf("id=%d err=%v", id, err)
			}
			registrationSequenceWantLedger20261108(t, ledger, nil, nil)
		})
	}
	t.Run("unselected-callbacks-not-required", func(t *testing.T) {
		in, site := registrationSequenceFixture20261108()
		in.InviteMode, site.MailServer, site.MoneyRegular = false, "", "0|0|0|0|0"
		site.LvlRegular = "0|0|0|0|37"
		ledger := newRegistrationSequenceLedger20261108()
		steps := ledger.steps()
		steps.Insert, steps.Reward, steps.Invite = nil, nil, nil
		id, err := executeRegistrationWriteSequence(context.Background(), in, site, steps)
		if id != 501 || err != nil {
			t.Fatalf("zero money/nonzero experience required unused callbacks: id=%d err=%v", id, err)
		}
		registrationSequenceWantLedger20261108(t, ledger, []string{"admit", "user"}, []string{"user"})
	})
}

func TestRegistrationWriteSequenceRegularParsingAndGate20261108(t *testing.T) {
	// These are sequence/source cases for the existing CLR helper; they do not
	// create new original SQL integer-assignment observations.
	for _, tc := range []struct {
		name, money, experience string
		wantMoney, wantExp      int64
	}{
		{"zero-money-nonzero-exp", "0|0|0|0|0", "0|0|0|0|37", 0, 37},
		{"missing-slot-no-slot0-fallback", "99|88|77|66", "0|0|0|0|3", 0, 3},
		{"only-slot0-no-fallback", "99", "77", 0, 0},
		{"invalid-money-independent-catch", "0|0|0|0|bad", "0|0|0|0|3", 0, 3},
		{"invalid-exp-independent-catch", "0|0|0|0|12", "0|0|0|0|bad", 12, 0},
		{"missing-exp-slot", "0|0|0|0|12", "99", 12, 0},
		{"negative-money", "0|0|0|0|-12", "0|0|0|0|-3", -12, -3},
		{"int64-max", "0|0|0|0|9223372036854775807", "0|0|0|0|-9223372036854775808", math.MaxInt64, math.MinInt64},
		{"int64-min", "0|0|0|0|-9223372036854775808", "0|0|0|0|9223372036854775807", math.MinInt64, math.MaxInt64},
		{"positive-overflow-catch", "0|0|0|0|9223372036854775808", "0|0|0|0|3", 0, 3},
		{"negative-overflow-catch", "0|0|0|0|-9223372036854775809", "0|0|0|0|3", 0, 3},
		{"original-all-NUL-suffix", "0|0|0|0|+12\x00\x00", "0|0|0|0|-3 \t\x00", 12, -3},
		{"NUL-before-space-invalid", "0|0|0|0|12\x00 ", "0|0|0|0|3", 0, 3},
		{"sign-space-invalid-CLR", "0|0|0|0|+ 12", "0|0|0|0|3", 0, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, site := registrationSequenceFixture20261108()
			in.InviteMode, site.MailServer = false, ""
			site.MoneyRegular, site.LvlRegular = tc.money, tc.experience
			ledger := newRegistrationSequenceLedger20261108()
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
			if id != 501 || err != nil {
				t.Fatalf("id=%d err=%v", id, err)
			}
			writes := []string{"user"}
			if tc.wantMoney != 0 {
				writes = append(writes, "reward", "friend", "referral")
				if !reflect.DeepEqual(ledger.rewardArgs, []int64{42, tc.wantMoney, tc.wantExp}) {
					t.Fatalf("reward args=%v want money=%d exp=%d", ledger.rewardArgs, tc.wantMoney, tc.wantExp)
				}
				wantTitle := "\u65b0\u4f1a\u5458 newbie \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f97" +
					registrationSequenceDecimal20261108(tc.wantMoney) + "\u4e2acoins\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a" + registrationSequenceDecimal20261108(tc.wantExp)
				registrationSequenceWantPlan20261108(t, ledger, "referral", "wap_message", []any{
					int64(7), int64(7), "owner", wantTitle, "\u63a8\u8350\u6210\u529f", int64(42),
				})
			} else if ledger.rewardArgs != nil || ledger.plans["friend"].table != "" || ledger.plans["referral"].table != "" {
				t.Fatal("zero money executed reward, friend, or referral message")
			}
			registrationSequenceWantLedger20261108(t, ledger, append([]string{"admit"}, writes...), writes)
		})
	}
}

// Keep expected boundary decimals independent of the sequence's FormatInt call.
func registrationSequenceDecimal20261108(value int64) string {
	switch value {
	case 0:
		return "0"
	case 3:
		return "3"
	case -3:
		return "-3"
	case 12:
		return "12"
	case -12:
		return "-12"
	case math.MaxInt64:
		return "9223372036854775807"
	case math.MinInt64:
		return "-9223372036854775808"
	default:
		panic("unlisted sequence expected decimal")
	}
}

func TestRegistrationWriteSequenceSnapshot20261108(t *testing.T) {
	for _, mutateAt := range []string{"admit", "user", "welcome", "reward", "friend", "referral"} {
		t.Run(mutateAt, func(t *testing.T) {
			in, site := registrationSequenceFixture20261108()
			ledger := newRegistrationSequenceLedger20261108()
			ledger.after = func(step string) {
				if step == mutateAt {
					*site = auth.SiteInfo{Nickname: "changed'quote", SiteName: "changed", MailServer: "", SiteMoneyName: "changed", MoneyRegular: "0", LvlRegular: "0"}
					*in.ReferrerID = 900
					in.SiteID, in.Nickname, in.RegCode, in.InviteMode = 999, "changed", "changed", false
				}
			}
			// Even mutation through the admission's copied input pointer must not
			// move the separately captured referrer used by later callbacks.
			ledger.mutateAdmission = func(admitted RegistrationInput) { *admitted.ReferrerID = 800 }
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
			if id != 501 || err != nil {
				t.Fatalf("snapshot id=%d err=%v", id, err)
			}
			writes := []string{"user", "welcome", "reward", "friend", "referral", "invite"}
			registrationSequenceWantLedger20261108(t, ledger, append([]string{"admit"}, writes...), writes)
			registrationSequenceWantOriginalPlans20261108(t, ledger)
			if !reflect.DeepEqual(ledger.rewardArgs, []int64{42, 12, 3}) || !reflect.DeepEqual(ledger.inviteArgs, []any{int64(7), int64(501), "CODE0001"}) {
				t.Fatalf("snapshot drift reward=%v invite=%#v", ledger.rewardArgs, ledger.inviteArgs)
			}
		})
	}
}

func TestRegistrationWriteSequenceLateLiteralFailures20261108(t *testing.T) {
	// Admission models only whole-path environmental capability here. It must
	// not pre-plan later literals and erase the original committed prefix.
	for _, tc := range []struct {
		name      string
		mutate    func(*auth.SiteInfo)
		attempted []string
		committed []string
	}{
		{"welcome-title", func(site *auth.SiteInfo) { site.SiteName = "bare'quote" }, []string{"admit", "user"}, []string{"user"}},
		{"welcome-content", func(site *auth.SiteInfo) { site.MailServer = "bare'quote" }, []string{"admit", "user"}, []string{"user"}},
		{"referral-title-after-reward-friend", func(site *auth.SiteInfo) { site.MailServer, site.SiteMoneyName = "", "bare'quote" }, []string{"admit", "user", "reward", "friend"}, []string{"user", "reward", "friend"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, site := registrationSequenceFixture20261108()
			tc.mutate(site)
			ledger := newRegistrationSequenceLedger20261108()
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
			if id != 501 || !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatalf("later literal id=%d err=%v", id, err)
			}
			registrationSequenceWantLedger20261108(t, ledger, tc.attempted, tc.committed)
		})
	}
}

func TestRegistrationWriteSequenceEarlyFailuresZeroWrites20261108(t *testing.T) {
	for _, name := range []string{"canceled", "user-literal", "user-width", "user-sex", "page-range"} {
		t.Run(name, func(t *testing.T) {
			in, site := registrationSequenceFixture20261108()
			ctx := context.Background()
			switch name {
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "user-literal":
				in.Username = "bare'quote"
			case "user-width":
				in.Nickname = strings.Repeat("x", 17)
			case "user-sex":
				in.Sex = "32768"
			case "page-range":
				in.MaxPerPage = int64(math.MaxInt32) + 1
			}
			ledger := newRegistrationSequenceLedger20261108()
			id, err := executeRegistrationWriteSequence(ctx, in, site, ledger.steps())
			wantErr := ErrRegistrationWritePending
			if name == "canceled" {
				wantErr = context.Canceled
			}
			if id != 0 || !errors.Is(err, wantErr) {
				t.Fatalf("id=%d err=%v want=%v", id, err, wantErr)
			}
			registrationSequenceWantLedger20261108(t, ledger, nil, nil)
		})
	}
}
