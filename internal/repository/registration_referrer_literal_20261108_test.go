package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"

	"github.com/DATA-DOG/go-sqlmock"
)

// These are SOURCE/callback tests, not native SQL token, commit, or identity
// observations. TJ is unquoted Unicode SQL text, not a CP936 quoted assignment.
func registrationReferrerRaw20261108(raw string) *string { return &raw }

func registrationReferrerFixture20261108() (RegistrationInput, *auth.SiteInfo) {
	typed := int64(77)
	return RegistrationInput{
			SiteID: 7, Username: "member", Nickname: "newbie", Password: "secret",
			Sex: "0", Mobile: "13", Email: "member@example.test", IP: "127.0.0.1",
			Remark: "remark", InitialMoney: 8, MaxPerPage: 100, ReferrerID: &typed,
			ReferrerLiteral: registrationReferrerRaw20261108("42"), InviteMode: true, RegCode: "CODE0001",
		}, &auth.SiteInfo{
			Nickname: "owner", SiteName: "site", MailServer: "welcome body", SiteMoneyName: "coins",
			MoneyRegular: "0|0|0|0|12", LvlRegular: "0|0|0|0|3",
		}
}

type registrationReferrerLedger20261108 struct {
	attempted, committed []string
	plans                map[string]registrationWritePlan
	reward               []int64
	invite               []any
	admitted             RegistrationInput
	after                func(string, *registrationReferrerLedger20261108)
	fail                 string
	failure              error
}

func registrationReferrerLedgerNew20261108() *registrationReferrerLedger20261108 {
	return &registrationReferrerLedger20261108{plans: make(map[string]registrationWritePlan), failure: errors.New("referrer sequence injected failure")}
}

func (l *registrationReferrerLedger20261108) event(name string) error {
	l.attempted = append(l.attempted, name)
	if l.after != nil {
		l.after(name, l)
	}
	if l.fail == name {
		return l.failure
	}
	if name != "admit" {
		l.committed = append(l.committed, name)
	}
	return nil
}

func (l *registrationReferrerLedger20261108) steps() registrationWriteSteps {
	return registrationWriteSteps{
		Admit: func(_ context.Context, in RegistrationInput, _ auth.SiteInfo) error {
			l.admitted = in
			return l.event("admit")
		},
		InsertUser: func(_ context.Context, plan registrationWritePlan) (int64, error) {
			l.plans["user"] = plan
			if err := l.event("user"); err != nil {
				return 0, err
			}
			return 501, nil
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
			return l.event(name)
		},
		Reward: func(_ context.Context, id, money, exp int64) error {
			l.reward = []int64{id, money, exp}
			return l.event("reward")
		},
		Invite: func(_ context.Context, siteID, userID int64, code string) error {
			l.invite = []any{siteID, userID, code}
			return l.event("invite")
		},
	}
}

func registrationReferrerWantLedger20261108(t *testing.T, ledger *registrationReferrerLedger20261108, attempted, committed []string) {
	t.Helper()
	if strings.Join(ledger.attempted, ",") != strings.Join(attempted, ",") || strings.Join(ledger.committed, ",") != strings.Join(committed, ",") {
		t.Fatalf("attempted=%v committed=%v; want attempted=%v committed=%v", ledger.attempted, ledger.committed, attempted, committed)
	}
}

func registrationReferrerWantID20261108(t *testing.T, ledger *registrationReferrerLedger20261108, id int64) {
	t.Helper()
	if !reflect.DeepEqual(ledger.reward, []int64{id, 12, 3}) {
		t.Fatalf("referrer reward changed: got=%v wantID=%d", ledger.reward, id)
	}
	friend, message := ledger.plans["friend"], ledger.plans["referral"]
	if !reflect.DeepEqual(friend.args, []any{int64(7), id, int64(501), "", "newbie"}) ||
		!reflect.DeepEqual(message.args, []any{
			int64(7), int64(7), "owner",
			"\u65b0\u4f1a\u5458 newbie \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f9712\u4e2acoins\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a3",
			"\u63a8\u8350\u6210\u529f", id,
		}) {
		t.Fatalf("referrer follow-up changed: friend=%#v message=%#v", friend.args, message.args)
	}
}

func TestRegistrationReferrerUnquotedTokenSubset20261108(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		id        int64
	}{
		{"zero", "0", 0}, {"plus-zero", "+0", 0}, {"minus-zero", "-0", 0},
		{"negative", "-42", -42}, {"plus", "+42", 42}, {"leading-zero", "00042", 42},
		{"ASCII-outer-space", "  +0042  ", 42},
		{"min-Int64", "-9223372036854775808", math.MinInt64},
		{"max-Int64", "9223372036854775807", math.MaxInt64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err := registrationReferrerIntegerLiteral(tc.raw)
			if err != nil || id != tc.id {
				t.Fatalf("SOURCE token subset id=%d want=%d err=%v", id, tc.id, err)
			}
		})
	}
	for _, tc := range []struct{ name, raw string }{
		{"empty", ""}, {"space", " "}, {"sign-only", "+"}, {"sign-space", "- "},
		{"space-after-sign", "+ 42"}, {"overflow", "9223372036854775808"},
		{"underflow", "-9223372036854775809"}, {"decimal", "42.0"},
		{"Unicode-digit", "\uff14\uff12"}, {"Unicode-space", "\u00a042"},
		{"SQL-text", "42 OR 1=1"}, {"quoted-string", "'42'"}, {"invalid-UTF8", string([]byte{0xff})},
		{"CLR-NUL-suffix", "42\x00"}, {"CLR-space-NUL-suffix", "42 \x00\x00"},
		{"CLR-leading-tab", "\t42"}, {"CLR-trailing-tab", "42\t"},
		{"CLR-CRLF", "\r\n42\r\n"}, {"CLR-form-feed", "42\f"}, {"CLR-vertical-tab", "\v42"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err := registrationReferrerIntegerLiteral(tc.raw)
			if id != 0 || !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatalf("unqualified raw token accepted: id=%d err=%v", id, err)
			}
		})
	}
}

func TestRegistrationReferrerRawOverrideAndTypedNilCompatibility20261108(t *testing.T) {
	for _, tc := range []struct {
		name  string
		raw   *string
		typed *int64
		want  bool
		id    int64
	}{
		{"raw-nil-typed-nil", nil, nil, false, 0},
		{"raw-nil-typed-positive", nil, func() *int64 { v := int64(77); return &v }(), true, 77},
		{"raw-nil-typed-zero", nil, func() *int64 { v := int64(0); return &v }(), true, 0},
		{"raw-nil-typed-negative", nil, func() *int64 { v := int64(-1); return &v }(), true, -1},
		{"raw-valid-overrides-typed", registrationReferrerRaw20261108("42"), func() *int64 { v := int64(77); return &v }(), true, 42},
		{"raw-valid-no-typed", registrationReferrerRaw20261108("42"), nil, true, 42},
		{"raw-zero", registrationReferrerRaw20261108("0"), nil, true, 0},
		{"raw-negative", registrationReferrerRaw20261108("-1"), nil, true, -1},
		{"raw-max", registrationReferrerRaw20261108("9223372036854775807"), nil, true, math.MaxInt64},
		{"raw-min", registrationReferrerRaw20261108("-9223372036854775808"), nil, true, math.MinInt64},
		{"invalid-overrides-typed", registrationReferrerRaw20261108("bad"), func() *int64 { v := int64(77); return &v }(), false, 0},
		{"empty-overrides-typed", registrationReferrerRaw20261108(""), func() *int64 { v := int64(77); return &v }(), false, 0},
		{"overflow-overrides-typed", registrationReferrerRaw20261108("9223372036854775808"), func() *int64 { v := int64(77); return &v }(), false, 0},
		{"CLR-sign-space-not-numeric", registrationReferrerRaw20261108("+ 42"), nil, false, 0},
		{"CLR-Unicode-space-not-numeric", registrationReferrerRaw20261108("\u00a042"), nil, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, site := registrationReferrerFixture20261108()
			in.ReferrerLiteral, in.ReferrerID, in.InviteMode, site.MailServer = tc.raw, tc.typed, false, ""
			ledger := registrationReferrerLedgerNew20261108()
			steps := ledger.steps()
			if !tc.want {
				steps.Insert, steps.Reward = nil, nil
			}
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, steps)
			if id != 501 || err != nil {
				t.Fatalf("override/compatibility id=%d err=%v", id, err)
			}
			writes := []string{"user"}
			if tc.want {
				writes = append(writes, "reward", "friend", "referral")
				registrationReferrerWantID20261108(t, ledger, tc.id)
			} else if ledger.reward != nil || ledger.plans["friend"].table != "" || ledger.plans["referral"].table != "" {
				t.Fatal("nonnumeric override fell back to typed referrer")
			}
			registrationReferrerWantLedger20261108(t, ledger, append([]string{"admit"}, writes...), writes)
		})
	}
}

func TestRegistrationReferrerSQLTokenFailureAtOriginalStage20261108(t *testing.T) {
	for _, raw := range []string{"42\x00", "42 \x00", "\t42", "42\t", "\r\n42"} {
		for _, welcome := range []bool{false, true} {
			t.Run(fmtReferrerCase20261108(raw, welcome), func(t *testing.T) {
				in, site := registrationReferrerFixture20261108()
				in.ReferrerLiteral = registrationReferrerRaw20261108(raw)
				if !welcome {
					site.MailServer = ""
				}
				ledger := registrationReferrerLedgerNew20261108()
				id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
				if id != 501 || !errors.Is(err, ErrRegistrationWritePending) || !strings.Contains(err.Error(), "referrer SQL token") {
					t.Fatalf("late unquoted token id=%d err=%v", id, err)
				}
				writes := []string{"user"}
				if welcome {
					writes = append(writes, "welcome")
				}
				registrationReferrerWantLedger20261108(t, ledger, append([]string{"admit"}, writes...), writes)
				if ledger.reward != nil || ledger.invite != nil {
					t.Fatal("invalid late token ran referral or invitation")
				}
			})
		}
	}
}

func fmtReferrerCase20261108(raw string, welcome bool) string {
	name := strings.NewReplacer("\x00", "NUL", "\t", "TAB", "\r", "CR", "\n", "LF", " ", "SPACE").Replace(raw)
	if welcome {
		return name + "/welcome"
	}
	return name + "/no-welcome"
}

func TestRegistrationReferrerZeroMoneyDoesNotParseSQLToken20261108(t *testing.T) {
	for _, raw := range []string{"42\x00", "\t42", "42\r\n"} {
		t.Run(fmtReferrerCase20261108(raw, true), func(t *testing.T) {
			in, site := registrationReferrerFixture20261108()
			in.ReferrerLiteral = registrationReferrerRaw20261108(raw)
			site.MoneyRegular, site.LvlRegular = "0|0|0|0|0", "0|0|0|0|37"
			ledger := registrationReferrerLedgerNew20261108()
			steps := ledger.steps()
			steps.Reward = nil
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, steps)
			if id != 501 || err != nil {
				t.Fatalf("zero money parsed unused TJ token: id=%d err=%v", id, err)
			}
			registrationReferrerWantLedger20261108(t, ledger, []string{"admit", "user", "welcome", "invite"}, []string{"user", "welcome", "invite"})
			if ledger.reward != nil || ledger.plans["friend"].table != "" || ledger.plans["referral"].table != "" {
				t.Fatal("experience-only reward ran referral chain")
			}
		})
	}
}

func TestRegistrationReferrerWelcomeFailurePriority20261108(t *testing.T) {
	for _, literalFailure := range []bool{false, true} {
		t.Run(map[bool]string{false: "callback-failure", true: "literal-plan-failure"}[literalFailure], func(t *testing.T) {
			in, site := registrationReferrerFixture20261108()
			in.ReferrerLiteral = registrationReferrerRaw20261108("42\x00")
			ledger := registrationReferrerLedgerNew20261108()
			ledger.fail = "welcome"
			if literalFailure {
				site.SiteName = "bare'quote"
			}
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
			if id != 501 || err == nil || strings.Contains(err.Error(), "referrer SQL token") {
				t.Fatalf("TJ error preempted welcome error: id=%d err=%v", id, err)
			}
			attempted := []string{"admit", "user", "welcome"}
			if literalFailure {
				attempted = attempted[:2]
				if !errors.Is(err, ErrRegistrationWritePending) {
					t.Fatal("welcome literal failure changed", err)
				}
			} else if !errors.Is(err, ledger.failure) {
				t.Fatal("welcome callback error changed", err)
			}
			registrationReferrerWantLedger20261108(t, ledger, attempted, []string{"user"})
		})
	}
}

func TestRegistrationReferrerRawFailurePrefixes20261108(t *testing.T) {
	order := []string{"admit", "user", "welcome", "reward", "friend", "referral", "invite"}
	for index, step := range order {
		t.Run(step, func(t *testing.T) {
			in, site := registrationReferrerFixture20261108()
			ledger := registrationReferrerLedgerNew20261108()
			ledger.fail = step
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
			wantID := int64(0)
			var committed []string
			if index > 1 {
				wantID, committed = 501, order[1:index]
			}
			if id != wantID || !errors.Is(err, ledger.failure) {
				t.Fatalf("raw TJ failure prefix id=%d want=%d err=%v", id, wantID, err)
			}
			registrationReferrerWantLedger20261108(t, ledger, order[:index+1], committed)
			if index >= 3 && ledger.reward[0] != 42 {
				t.Fatal("raw TJ callback used typed referrer", ledger.reward)
			}
		})
	}
}

func TestRegistrationReferrerCallerAndAdmittedSnapshots20261108(t *testing.T) {
	for _, target := range []string{"caller", "admitted", "both"} {
		for _, at := range []string{"admit", "user", "welcome", "reward", "friend", "referral", "invite"} {
			t.Run(target+"/"+at, func(t *testing.T) {
				in, site := registrationReferrerFixture20261108()
				ledger := registrationReferrerLedgerNew20261108()
				ledger.after = func(step string, l *registrationReferrerLedger20261108) {
					if step != at {
						return
					}
					if target != "admitted" {
						*in.ReferrerLiteral, *in.ReferrerID = "bad\x00", 900
					}
					if target != "caller" {
						*l.admitted.ReferrerLiteral = "900\x00"
						*l.admitted.ReferrerID = 901
					}
					*site = auth.SiteInfo{Nickname: "changed'quote", MoneyRegular: "0", LvlRegular: "0"}
					in.SiteID, in.RegCode = 999, "changed"
				}
				id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
				if id != 501 || err != nil {
					t.Fatalf("raw snapshot drifted: id=%d err=%v", id, err)
				}
				writes := []string{"user", "welcome", "reward", "friend", "referral", "invite"}
				registrationReferrerWantLedger20261108(t, ledger, append([]string{"admit"}, writes...), writes)
				registrationReferrerWantID20261108(t, ledger, 42)
				if !reflect.DeepEqual(ledger.invite, []any{int64(7), int64(501), "CODE0001"}) {
					t.Fatal("raw callback changed invitation snapshot", ledger.invite)
				}
			})
		}
	}
	t.Run("invalid-token-not-repaired-by-admission", func(t *testing.T) {
		in, site := registrationReferrerFixture20261108()
		in.ReferrerLiteral = registrationReferrerRaw20261108("42\x00")
		ledger := registrationReferrerLedgerNew20261108()
		ledger.after = func(step string, l *registrationReferrerLedger20261108) {
			if step == "admit" {
				*in.ReferrerLiteral, *l.admitted.ReferrerLiteral = "42", "42"
			}
		}
		id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
		if id != 501 || !errors.Is(err, ErrRegistrationWritePending) {
			t.Fatalf("admission changed frozen pending token: id=%d err=%v", id, err)
		}
		registrationReferrerWantLedger20261108(t, ledger, []string{"admit", "user", "welcome"}, []string{"user", "welcome"})
	})
	t.Run("nonnumeric-gate-not-repaired-by-admission", func(t *testing.T) {
		in, site := registrationReferrerFixture20261108()
		in.ReferrerLiteral = registrationReferrerRaw20261108("bad")
		ledger := registrationReferrerLedgerNew20261108()
		ledger.after = func(step string, l *registrationReferrerLedger20261108) {
			if step == "admit" {
				*in.ReferrerLiteral, *l.admitted.ReferrerLiteral = "42", "42"
			}
		}
		steps := ledger.steps()
		steps.Reward = nil
		id, err := executeRegistrationWriteSequence(context.Background(), in, site, steps)
		if id != 501 || err != nil {
			t.Fatalf("admission changed frozen CLR gate: id=%d err=%v", id, err)
		}
		registrationReferrerWantLedger20261108(t, ledger, []string{"admit", "user", "welcome", "invite"}, []string{"user", "welcome", "invite"})
	})
}

func TestRegistrationReferrerInvalidUTF8ZeroCallbacks20261108(t *testing.T) {
	for _, money := range []string{"0|0|0|0|0", "0|0|0|0|12"} {
		t.Run(money, func(t *testing.T) {
			in, site := registrationReferrerFixture20261108()
			in.ReferrerLiteral, site.MoneyRegular = registrationReferrerRaw20261108(string([]byte{0xff})), money
			ledger := registrationReferrerLedgerNew20261108()
			id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps())
			if id != 0 || !errors.Is(err, ErrRegistrationWritePending) || !strings.Contains(err.Error(), "referrer UTF8") {
				t.Fatalf("invalid raw UTF8 reached callbacks: id=%d err=%v", id, err)
			}
			registrationReferrerWantLedger20261108(t, ledger, nil, nil)
		})
	}
}

func TestRegistrationReferrerOldAdapterRejectsRawWithoutSQL20261108(t *testing.T) {
	for _, raw := range []string{"42", "", "0", "-1", "bad", "42\x00", string([]byte{0xff})} {
		t.Run(fmtReferrerCase20261108(raw, false), func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			in, site := registrationReferrerFixture20261108()
			in.ReferrerLiteral = registrationReferrerRaw20261108(raw)
			id, err := (Users{DB: db, Timeout: time.Second}).RegisterManual(context.Background(), in, site)
			if id != 0 || !errors.Is(err, ErrRegistrationWritePending) || !strings.Contains(err.Error(), "raw referrer") {
				t.Fatalf("old adapter accepted raw TJ: id=%d err=%v", id, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("nil-raw-keeps-old-typed-adapter", func(t *testing.T) {
		db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		in, site := registrationReferrerFixture20261108()
		in.ReferrerLiteral, in.ReferrerID, in.InviteMode, site.MailServer = nil, nil, false, ""
		mock.ExpectExec("INSERT INTO `user` (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)").
			WithArgs(int64(7), "member", "newbie", "ECD0E0F08EAB7690", "02", "0", "13", "member@example.test", int64(8), "127.0.0.1", int64(100), "remark").WillReturnResult(sqlmock.NewResult(501, 1))
		id, err := (Users{DB: db, Timeout: time.Second}).RegisterManual(context.Background(), in, site)
		if id != 501 || err != nil {
			t.Fatalf("nil raw changed old adapter: id=%d err=%v", id, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
