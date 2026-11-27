package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/DATA-DOG/go-sqlmock"
)

const registrationUsernameLockSQL20261108 = "SELECT userid,username FROM `user` FORCE INDEX (PRIMARY) ORDER BY userid FOR UPDATE"

// sqlmock checks SQL, transport, and transaction ownership only. It cannot
// prove SERIALIZABLE isolation, native gaps/deadlocks, or post-COMMIT uniqueness.
func registrationUsernameLockTx20261108(t *testing.T) (*sql.Tx, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectBegin()
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// The caller, not the scan helper, owns the transaction's end.
		mock.ExpectRollback()
		if err := tx.Rollback(); err != nil {
			t.Errorf("helper ended caller transaction: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return tx, mock
}

func registrationUsernameLockRows20261108(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(registrationUsernameLockSQL20261108).WithoutArgs().
		WillReturnRows(rows).RowsWillBeClosed()
}

func registrationUsernameLockWant20261108(t *testing.T, tx *sql.Tx, input string, want bool) {
	t.Helper()
	found, err := registrationLockedUsernameConflict(context.Background(), tx, input)
	if err != nil || found != want {
		t.Fatalf("locked comparison found=%v want=%v err=%v", found, want, err)
	}
}

func TestRegistrationUsernameLockOriginalVectors20261108(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "legacy", "testdata", "sql_semantics_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "C0FAE4DEEF97C42B312B6EBA9D10EBA263A3AAA8250F28DC4C0053590C08D548" {
		t.Fatal("original comparison evidence changed")
	}
	var oracle struct {
		Collation string `json:"collation"`
		Pairs     []struct {
			ID       string   `json:"id"`
			Left     []uint16 `json:"left_utf16"`
			Right    []uint16 `json:"right_utf16"`
			Expected *int     `json:"expected_compare"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &oracle); err != nil || oracle.Collation != "Chinese_PRC_CI_AS" || len(oracle.Pairs) != 54 {
		t.Fatal("original NVARCHAR observations incomplete", err)
	}
	seen := make(map[string]bool)
	for _, pair := range oracle.Pairs {
		if pair.ID == "" || seen[pair.ID] || pair.Expected == nil {
			t.Fatal("missing or duplicate comparison observation", pair.ID)
		}
		seen[pair.ID] = true
		left, right := string(utf16.Decode(pair.Left)), string(utf16.Decode(pair.Right))
		if len(pair.Left) > 50 || len(pair.Right) > 50 ||
			!slices.Equal(utf16.Encode([]rune(left)), pair.Left) || !slices.Equal(utf16.Encode([]rune(right)), pair.Right) {
			t.Fatal("fixture needs a different transport/width domain", pair.ID)
		}
		// The expected result comes from saved original NVARCHAR comparisons,
		// never from the current comparator. This tests the comparison surface;
		// not every raw fixture RHS is reachable from a non-N INSERT plan.
		t.Run(pair.ID, func(t *testing.T) {
			tx, mock := registrationUsernameLockTx20261108(t)
			registrationUsernameLockRows20261108(mock, sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(7), left))
			registrationUsernameLockWant20261108(t, tx, right, *pair.Expected == 0)
		})
	}
}

func TestRegistrationUsernameLockFixedSQLAndGlobalRows20261108(t *testing.T) {
	if registrationUsernameLockQuery != registrationUsernameLockSQL20261108 ||
		strings.Contains(registrationUsernameLockQuery, " WHERE ") || strings.Contains(registrationUsernameLockQuery, "LIMIT") {
		t.Fatal("global primary locking scan gained a site/name/nickname prefilter")
	}
	for _, tc := range []struct {
		name, input string
		rows        *sqlmock.Rows
		want        bool
	}{
		{"empty-table", "member", sqlmock.NewRows([]string{"userid", "username"}), false},
		{"NULL-is-not-empty", "", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(-1), nil), false},
		{"empty-is-value", "", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(-1), nil).AddRow(int64(0), ""), true},
		{"case-and-tail-space-global", "member", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(-10), nil).AddRow(int64(0), "other").AddRow(int64(9000), "MEMBER ").AddRow(int64(9001), nil), true},
		{"accent-sensitive", "e", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), "\u00e9"), false},
		{"no-login-site-prefix", "member", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), "1000member"), false},
		{"negative-zero-ID-valid", "member", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(-1<<63), "other").AddRow(int64(-1), nil).AddRow(int64(0), "member").AddRow(int64(1<<63-1), "later"), true},
		{"match-then-valid-rows", "member", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), "member").AddRow(int64(2), "different").AddRow(int64(3), nil), true},
		{"input-and-row-50-units", strings.Repeat("a", 50), sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), strings.Repeat("a", 50)), true},
		{"input-and-row-50-surrogate-units", strings.Repeat("\U0001f600", 25), sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), strings.Repeat("\U0001f600", 25)), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, mock := registrationUsernameLockTx20261108(t)
			registrationUsernameLockRows20261108(mock, tc.rows)
			registrationUsernameLockWant20261108(t, tx, tc.input, tc.want)
		})
	}
}

func TestRegistrationUsernameLockUsesPlannedNonNValue20261108(t *testing.T) {
	for _, tc := range []struct{ name, raw, stored string }{
		{"surrogate-CP936", "\U0001f600", "??"},
		{"unmapped-CP936", "\u2603", "?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Fixed expected storage follows the saved original non-N fallback
			// observations; the plan/helper does not generate the expectation.
			in := RegistrationInput{Username: tc.raw, Nickname: "n", Password: "p", Sex: "0", MaxPerPage: 100}
			plan, err := planRegistrationUserInsert(in)
			if err != nil || len(plan.args) != 12 || plan.args[1] != tc.stored {
				t.Fatalf("non-N storage changed: args=%#v err=%v", plan.args, err)
			}
			for _, input := range []struct {
				name, value string
				want        bool
			}{{"raw-earlier-NVARCHAR", tc.raw, false}, {"planned-storage", plan.args[1].(string), true}} {
				t.Run(input.name, func(t *testing.T) {
					tx, mock := registrationUsernameLockTx20261108(t)
					registrationUsernameLockRows20261108(mock, sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), tc.stored))
					registrationUsernameLockWant20261108(t, tx, input.value, input.want)
				})
			}
		})
	}
}

func TestRegistrationUsernameLockLateFailuresDiscardMatch20261108(t *testing.T) {
	failure := errors.New("locked scan stream failure")
	columns := []string{"userid", "username"}
	for _, tc := range []struct {
		name string
		rows *sqlmock.Rows
		want error
	}{
		{"row-error-before-match", sqlmock.NewRows(columns).AddRow(int64(1), "member").RowError(0, failure), failure},
		{"row-error-after-match", sqlmock.NewRows(columns).AddRow(int64(1), "member").AddRow(int64(2), "later").RowError(1, failure), failure},
		{"close-error-empty", sqlmock.NewRows(columns).CloseError(failure), failure},
		{"close-error-after-match", sqlmock.NewRows(columns).AddRow(int64(1), "member").CloseError(failure), failure},
		{"invalid-UTF8-before-match", sqlmock.NewRows(columns).AddRow(int64(1), string([]byte{0xff})).AddRow(int64(2), "member"), ErrRegistrationWritePending},
		{"invalid-UTF8-after-match", sqlmock.NewRows(columns).AddRow(int64(1), "member").AddRow(int64(2), string([]byte{0xff})), ErrRegistrationWritePending},
		{"width-before-match", sqlmock.NewRows(columns).AddRow(int64(1), strings.Repeat("a", 51)).AddRow(int64(2), "member"), ErrRegistrationWritePending},
		{"width-after-match", sqlmock.NewRows(columns).AddRow(int64(1), "member").AddRow(int64(2), strings.Repeat("a", 51)), ErrRegistrationWritePending},
		{"UTF16-width-after-match", sqlmock.NewRows(columns).AddRow(int64(1), "member").AddRow(int64(2), strings.Repeat("\U0001f600", 25)+"a"), ErrRegistrationWritePending},
		{"duplicate-ID", sqlmock.NewRows(columns).AddRow(int64(1), "other").AddRow(int64(1), "member"), ErrRegistrationWritePending},
		{"duplicate-ID-after-match", sqlmock.NewRows(columns).AddRow(int64(1), "member").AddRow(int64(1), nil), ErrRegistrationWritePending},
		{"descending-negative-IDs", sqlmock.NewRows(columns).AddRow(int64(0), "other").AddRow(int64(-1), "member"), ErrRegistrationWritePending},
		{"descending-ID-after-match", sqlmock.NewRows(columns).AddRow(int64(1), "member").AddRow(int64(0), nil), ErrRegistrationWritePending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, mock := registrationUsernameLockTx20261108(t)
			registrationUsernameLockRows20261108(mock, tc.rows)
			found, err := registrationLockedUsernameConflict(context.Background(), tx, "member")
			if found || !errors.Is(err, tc.want) {
				t.Fatalf("late failure returned successful match/no-match: found=%v err=%v want=%v", found, err, tc.want)
			}
		})
	}
	t.Run("query-error", func(t *testing.T) {
		tx, mock := registrationUsernameLockTx20261108(t)
		mock.ExpectQuery(registrationUsernameLockSQL20261108).WithoutArgs().WillReturnError(failure)
		found, err := registrationLockedUsernameConflict(context.Background(), tx, "member")
		if found || !errors.Is(err, failure) {
			t.Fatalf("query failure hidden: found=%v err=%v", found, err)
		}
	})
}

func TestRegistrationUsernameLockScanErrors20261108(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows *sqlmock.Rows
	}{
		{"NULL-ID", sqlmock.NewRows([]string{"userid", "username"}).AddRow(nil, "member")},
		{"invalid-ID", sqlmock.NewRows([]string{"userid", "username"}).AddRow("not-an-id", "member")},
		{"overflow-ID", sqlmock.NewRows([]string{"userid", "username"}).AddRow("9223372036854775808", "member")},
		{"extra-column", sqlmock.NewRows([]string{"userid", "username", "extra"}).AddRow(int64(1), "member", "extra")},
		{"missing-column", sqlmock.NewRows([]string{"userid"}).AddRow(int64(1))},
		{"scan-after-match", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), "member").AddRow("bad", "later")},
		{"NULL-ID-after-match", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), "member").AddRow(nil, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, mock := registrationUsernameLockTx20261108(t)
			registrationUsernameLockRows20261108(mock, tc.rows)
			found, err := registrationLockedUsernameConflict(context.Background(), tx, "member")
			if found || err == nil {
				t.Fatalf("scan failure hidden: found=%v err=%v", found, err)
			}
		})
	}
}

func TestRegistrationUsernameLockInvalidInputNoQuery20261108(t *testing.T) {
	for _, tc := range []struct{ name, input string }{
		{"invalid-UTF8", string([]byte{0xff})},
		{"51-units", strings.Repeat("a", 51)},
		{"51-units-trailing-space-not-planned", strings.Repeat("a", 50) + " "},
		{"51-UTF16-not-runes", strings.Repeat("\U0001f600", 25) + "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, _ := registrationUsernameLockTx20261108(t)
			found, err := registrationLockedUsernameConflict(context.Background(), tx, tc.input)
			if found || !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatalf("invalid input accepted: found=%v err=%v", found, err)
			}
		})
	}
	t.Run("nil-tx", func(t *testing.T) {
		found, err := registrationLockedUsernameConflict(context.Background(), nil, "member")
		if found || !errors.Is(err, ErrRegistrationWritePending) {
			t.Fatalf("missing caller transaction accepted: found=%v err=%v", found, err)
		}
	})
}

func TestRegistrationUsernameLockContextNoQuery20261108(t *testing.T) {
	for _, name := range []string{"canceled", "expired"} {
		t.Run(name, func(t *testing.T) {
			tx, _ := registrationUsernameLockTx20261108(t)
			ctx, cancel := context.WithCancel(context.Background())
			want := error(context.Canceled)
			if name == "expired" {
				cancel()
				ctx, cancel = context.WithDeadline(context.Background(), time.Unix(0, 0))
				want = context.DeadlineExceeded
			} else {
				cancel()
			}
			defer cancel()
			found, err := registrationLockedUsernameConflict(ctx, tx, "member")
			if found || !errors.Is(err, want) {
				t.Fatalf("context failure hidden: found=%v err=%v want=%v", found, err, want)
			}
		})
	}
}
