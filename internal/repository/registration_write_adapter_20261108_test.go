package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

// These sqlmock capabilities test the private bridge, not whole-path admission,
// physical COMMIT outcomes, native concurrency qualification, or route binding.
func registrationAdapterPlans20261108(t *testing.T) (RegistrationInput, *auth.SiteInfo, map[string]registrationWritePlan) {
	t.Helper()
	in, site := registrationSequenceFixture20261108()
	ledger := newRegistrationSequenceLedger20261108()
	if id, err := executeRegistrationWriteSequence(context.Background(), in, site, ledger.steps()); id != 501 || err != nil {
		t.Fatalf("pure plan fixture failed: id=%d err=%v", id, err)
	}
	registrationSequenceWantOriginalPlans20261108(t, ledger)
	return in, site, ledger.plans
}

func TestRegistrationWriteAdapterShapeAndPreflight20261108(t *testing.T) {
	conn, _, trace := registrationUserCommandFixture20261108(t)
	in, site, plans := registrationAdapterPlans20261108(t)
	for _, name := range []string{"welcome", "friend"} {
		plan := plans[name]
		if !registrationContinuationInsertPlanShape(plan) {
			t.Fatalf("valid continuation shape rejected: %s", name)
		}
		check := func(label string, mutate func(*registrationWritePlan)) {
			t.Helper()
			changed := plan
			changed.args = append([]any(nil), plan.args...)
			mutate(&changed)
			if registrationContinuationInsertPlanShape(changed) || !errors.Is(executeRegistrationContinuationInsert(context.Background(), conn, changed), ErrRegistrationWritePending) {
				t.Fatalf("invalid continuation advanced: %s/%s", name, label)
			}
		}
		check("table", func(p *registrationWritePlan) { p.table = "user" })
		check("query", func(p *registrationWritePlan) { p.query += ";" })
		check("short-args", func(p *registrationWritePlan) { p.args = p.args[:len(p.args)-1] })
		check("extra-args", func(p *registrationWritePlan) { p.args = append(p.args, int64(0)) })
		integers, texts, bounded := []int{0, 1, 5}, []int{2, 3, 4}, 2
		if name == "friend" {
			integers, texts, bounded = []int{0, 1, 2}, []int{3, 4}, 4
			check("nonempty-friend-username", func(p *registrationWritePlan) { p.args[3] = "unexpected" })
		}
		for _, index := range integers {
			check("integer-type", func(p *registrationWritePlan) { p.args[index] = int(7) })
		}
		for _, index := range texts {
			check("text-type", func(p *registrationWritePlan) { p.args[index] = []byte("x") })
			check("invalid-UTF8", func(p *registrationWritePlan) { p.args[index] = string([]byte{0xff}) })
		}
		check("width", func(p *registrationWritePlan) { p.args[bounded] = strings.Repeat("x", 51) })
		check("UTF16-width", func(p *registrationWritePlan) { p.args[bounded] = strings.Repeat("\U0001f600", 26) })
	}
	admissions := 0
	admit := func(context.Context, *sql.Conn, RegistrationInput, auth.SiteInfo) error { admissions++; return nil }
	reward := func(context.Context, *sql.Conn, int64, int64, int64) error { t.Fatal("early reward"); return nil }
	invite := func(context.Context, *sql.Conn, int64, int64, string) error { t.Fatal("early invite"); return nil }
	for _, name := range []string{"nil-connection", "nil-admit", "nil-site", "missing-reward", "missing-invite", "canceled"} {
		passedConn, passedSite, ctx := conn, site, context.Background()
		callbacks := registrationSQLContinuations{Admit: admit, Reward: reward, Invite: invite}
		want := ErrRegistrationWritePending
		switch name {
		case "nil-connection":
			passedConn = nil
		case "nil-admit":
			callbacks.Admit = nil
		case "nil-site":
			passedSite = nil
		case "missing-reward":
			callbacks.Reward = nil
		case "missing-invite":
			callbacks.Invite = nil
		case "canceled":
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
			want = context.Canceled
		}
		if id, err := executeRegistrationSQLSequence(ctx, passedConn, in, passedSite, callbacks); id != 0 || !errors.Is(err, want) || admissions != 0 {
			t.Fatalf("preflight advanced %s: id=%d err=%v admissions=%d", name, id, err, admissions)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(executeRegistrationContinuationInsert(ctx, conn, plans["welcome"]), context.Canceled) || !errors.Is(executeRegistrationContinuationInsert(context.Background(), nil, plans["friend"]), ErrRegistrationWritePending) {
		t.Fatal("continuation connection/context preflight advanced")
	}
	registrationUserCommandWantTrace20261108(t, trace, nil)
}

func registrationAdapterExpectContinuation20261108(t *testing.T, mock sqlmock.Sqlmock, plan registrationWritePlan, failure error) []string {
	t.Helper()
	profile := registrationProfileFixture20261108(t, plan.table)
	profile.session[7] = "fixture"
	profile.grant = "GRANT INSERT, TRIGGER ON `fixture`.`" + plan.table + "` TO 'actor'@'localhost'"
	registrationProfileExpectGuard20261108(t, mock, plan.table, profile, 7)
	args := make([]driver.Value, len(plan.args))
	for i, value := range plan.args {
		args[i] = value
	}
	expect := mock.ExpectExec(plan.query).WithArgs(args...)
	if failure == nil {
		expect.WillReturnResult(sqlmock.NewResult(0, 1))
	} else {
		expect.WillReturnError(failure)
	}
	var events []string
	for _, query := range append(registrationProfileGuardQueries20261108(plan.table), plan.query) {
		// The inherited trace requires Tx on every SQL call. Here this prefix
		// positively records later autocommit execution, not an adapter error.
		events = append(events, "outside-tx:"+registrationUserCommandSQLStep20261108(query))
	}
	return events
}

func registrationAdapterScenario20261108(t *testing.T, name, laterFailure string, identityError, commitError error) {
	t.Helper()
	conn, mock, trace := registrationUserCommandFixture20261108(t)
	in, site, plans := registrationAdapterPlans20261108(t)
	ctx := context.Background()
	failure := errors.New("adapter continuation failure: " + laterFailure)
	callbacks := registrationSQLContinuations{
		// This is an injected test capability, never production admission.
		Admit: func(passed context.Context, held *sql.Conn, copied RegistrationInput, config auth.SiteInfo) error {
			if passed != ctx || held != conn || !reflect.DeepEqual(copied, in) || !reflect.DeepEqual(config, *site) {
				t.Fatal("admission lost held connection/context/input snapshot")
			}
			trace.add("admit", false)
			return nil
		},
		Reward: func(passed context.Context, held *sql.Conn, referrer, money, experience int64) error {
			if passed != ctx || held != conn || !reflect.DeepEqual([]int64{referrer, money, experience}, []int64{42, 12, 3}) {
				t.Fatal("reward connection/context/arguments differ")
			}
			trace.add("reward", false)
			if laterFailure == "reward" {
				return failure
			}
			return nil
		},
		Invite: func(passed context.Context, held *sql.Conn, siteID, userID int64, code string) error {
			if passed != ctx || held != conn || siteID != 7 || userID != 501 || code != "CODE0001" {
				t.Fatal("invite connection/context/arguments differ")
			}
			trace.add("invite", false)
			if laterFailure == "invite" {
				return failure
			}
			return nil
		},
	}
	mock.ExpectBegin()
	registrationUserCommandExpectLock20261108(mock, sqlmock.NewRows([]string{"userid", "username"}))
	profile := registrationUserCommandExpectProfile20261108(t, mock, "", nil)
	registrationUserCommandExpectInsert20261108(mock, plans["user"]).WillReturnResult(registrationUserCommandResult20261108{id: 501, err: identityError})
	commit := mock.ExpectCommit()
	if commitError != nil {
		commit.WillReturnError(commitError)
	}
	want := append([]string{"admit", "begin", "lock"}, profile...)
	want = append(want, "insert", "identity", "commit")
	if identityError == nil && commitError == nil {
		for _, step := range []string{"welcome", "reward", "friend", "referral", "invite"} {
			if step == "reward" || step == "invite" {
				want = append(want, step)
			} else {
				var injected error
				if step == laterFailure {
					injected = failure
				}
				want = append(want, registrationAdapterExpectContinuation20261108(t, mock, plans[step], injected)...)
			}
			if step == laterFailure {
				break
			}
		}
	}
	id, err := executeRegistrationSQLSequence(ctx, conn, in, site, callbacks)
	if id != 501 {
		t.Fatalf("%s lost known first-command identity: id=%d err=%v", name, id, err)
	}
	switch {
	case commitError != nil:
		if !errors.Is(err, errRegistrationUserCommitUnknown) || !errors.Is(err, commitError) {
			t.Fatalf("%s lost unknown COMMIT evidence: %v", name, err)
		}
	case identityError != nil:
		if !errors.Is(err, identityError) || errors.Is(err, errRegistrationUserCommitUnknown) {
			t.Fatalf("%s changed successful COMMIT/identity-extraction failure: %v", name, err)
		}
	case laterFailure != "":
		if !errors.Is(err, failure) {
			t.Fatalf("%s lost committed-prefix continuation error: %v", name, err)
		}
	default:
		if err != nil {
			t.Fatalf("confirmed bridge failed: %v", err)
		}
	}
	// Exact lifecycle includes one first-user Tx, no retry/compensation, and
	// every later query/exec only after its successful COMMIT on the same Conn.
	registrationUserCommandWantTrace20261108(t, trace, want)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("%s SQL order/arguments differ: %v", name, err)
	}
}

func TestRegistrationWriteAdapterConfirmedSequence20261108(t *testing.T) {
	registrationAdapterScenario20261108(t, "confirmed", "", nil, nil)
}

func TestRegistrationWriteAdapterFailurePrefixes20261108(t *testing.T) {
	// Error classes are simulated; this does not prove actual wire fault timing.
	registrationAdapterScenario20261108(t, "commit-eof", "", nil, io.EOF)
	registrationAdapterScenario20261108(t, "commit-read-timeout", "", nil, os.ErrDeadlineExceeded)
	registrationAdapterScenario20261108(t, "identity-error", "", errors.New("LastInsertId failed"), nil)
	for _, step := range []string{"welcome", "reward", "friend", "referral", "invite"} {
		registrationAdapterScenario20261108(t, step, step, nil, nil)
	}
}
