package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/DATA-DOG/go-sqlmock"
)

type registrationNameRoute20261108 struct {
	name, query string
	nickname    bool
}

func registrationNameRoutes20261108(t *testing.T) []registrationNameRoute20261108 {
	t.Helper()
	// Load the immutable resource before the public wrappers' query deadline.
	if _, err := registrationNameResource(); err != nil {
		t.Fatal(err)
	}
	return []registrationNameRoute20261108{
		{"username", registrationUsernameCandidates, false},
		{"nickname", registrationNicknameCandidates, true},
	}
}

func (route registrationNameRoute20261108) expect(mock sqlmock.Sqlmock) *sqlmock.ExpectedQuery {
	query := mock.ExpectQuery(route.query)
	if route.nickname {
		return query.WithArgs(int64(1000))
	}
	return query.WithArgs()
}

func (route registrationNameRoute20261108) lookup(ctx context.Context, repo Users, input string) (bool, error) {
	if route.nickname {
		return repo.RegistrationNicknameExists(ctx, 1000, input)
	}
	return repo.RegistrationNameExists(ctx, input)
}

func TestRegistrationNameNVarcharOracle20261108(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "legacy", "testdata", "sql_semantics_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Collation string `json:"collation"`
		Pairs     []struct {
			ID              string   `json:"id"`
			LeftUTF16       []uint16 `json:"left_utf16"`
			RightUTF16      []uint16 `json:"right_utf16"`
			NVarcharCompare *int     `json:"expected_compare"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &oracle); err != nil || oracle.Collation != "Chinese_PRC_CI_AS" || len(oracle.Pairs) != 54 {
		t.Fatal("original NVARCHAR observations incomplete", err)
	}
	seen := make(map[string]bool)
	for _, pair := range oracle.Pairs {
		if pair.ID == "" || seen[pair.ID] || pair.NVarcharCompare == nil {
			t.Fatal("missing or duplicate original NVARCHAR observation", pair.ID)
		}
		seen[pair.ID] = true
	}
	for _, route := range registrationNameRoutes20261108(t) {
		for _, pair := range oracle.Pairs {
			t.Run(route.name+"/"+pair.ID, func(t *testing.T) {
				repo, mock := testRepo(t)
				route.expect(mock).WillReturnRows(sqlmock.NewRows([]string{"name"}).
					AddRow(string(utf16.Decode(pair.LeftUTF16)))).RowsWillBeClosed()
				found, err := route.lookup(context.Background(), repo, string(utf16.Decode(pair.RightUTF16)))
				if err != nil || found != (*pair.NVarcharCompare == 0) {
					t.Fatalf("NVARCHAR equality: match=%v want=%v err=%v", found, *pair.NVarcharCompare == 0, err)
				}
			})
		}
	}
}

func TestRegistrationNameScopeAndCandidates20261108(t *testing.T) {
	if registrationUsernameCandidates != "SELECT username FROM `user`" || registrationNicknameCandidates != "SELECT nickname FROM `user` WHERE siteid=?" {
		t.Fatal("registration candidate scope changed or gained a collation prefilter")
	}
	for _, route := range registrationNameRoutes20261108(t) {
		for _, tc := range []struct {
			name, input string
			values      []any
			found       bool
		}{
			{"empty_result", "member", nil, false},
			{"null_is_unknown", "", []any{nil}, false},
			{"empty_is_value", "", []any{nil, ""}, true},
			{"later_match", "member", []any{nil, "other", "MEMBER "}, true},
			{"no_login_site_prefix", "member", []any{"1000member"}, false},
			{"no_supplementary_CP936_fallback", "\U0001f600", []any{"??", "?"}, false},
			{"supplementary_preserved", "\U0001f600", []any{"??", "\U0001f600"}, true},
			{"literal_not_SQL", "x' OR 1=1", []any{"other", "x' OR 1=1"}, true},
			{"stop_comparing_after_match", "member", []any{"member", string([]byte{0xff}), strings.Repeat("x", 51)}, true},
		} {
			t.Run(route.name+"/"+tc.name, func(t *testing.T) {
				repo, mock := testRepo(t)
				rows := sqlmock.NewRows([]string{"name"})
				for _, value := range tc.values {
					rows.AddRow(value)
				}
				route.expect(mock).WillReturnRows(rows).RowsWillBeClosed()
				found, err := route.lookup(context.Background(), repo, tc.input)
				if err != nil || found != tc.found {
					t.Fatal("candidate or binding semantics changed", found, err)
				}
			})
		}
	}
}

func TestRegistrationNameFailureAndResourceBoundaries20261108(t *testing.T) {
	failure := errors.New("registration test stream failure")
	for _, route := range registrationNameRoutes20261108(t) {
		for _, tc := range []struct {
			name, input string
			rows        *sqlmock.Rows
			want        error
		}{
			{"invalid_stored_UTF8", "member", sqlmock.NewRows([]string{"name"}).AddRow(string([]byte{0xff})), ErrRegistrationNameComparisonPending},
			{"invalid_before_match", "member", sqlmock.NewRows([]string{"name"}).AddRow(string([]byte{0xff})).AddRow("member"), ErrRegistrationNameComparisonPending},
			{"left_51_units", "a", sqlmock.NewRows([]string{"name"}).AddRow(strings.Repeat("a", 51)), ErrRegistrationNameComparisonPending},
			{"left_51_UTF16_not_runes", "a", sqlmock.NewRows([]string{"name"}).AddRow(strings.Repeat("\U0001f600", 25) + "a"), ErrRegistrationNameComparisonPending},
			{"right_allocation_budget", strings.Repeat("a", (1<<19)+1), sqlmock.NewRows([]string{"name"}).AddRow("a"), ErrRegistrationNameComparisonPending},
			{"stream_before_match", "member", sqlmock.NewRows([]string{"name"}).AddRow("member").RowError(0, failure), failure},
			{"stream_after_match", "member", sqlmock.NewRows([]string{"name"}).AddRow("member").AddRow("other").RowError(1, failure), failure},
			{"close_failure", "member", sqlmock.NewRows([]string{"name"}).CloseError(failure), failure},
		} {
			t.Run(route.name+"/"+tc.name, func(t *testing.T) {
				repo, mock := testRepo(t)
				route.expect(mock).WillReturnRows(tc.rows).RowsWillBeClosed()
				found, err := route.lookup(context.Background(), repo, tc.input)
				if found || !errors.Is(err, tc.want) {
					t.Fatalf("failure became successful false/true: found=%v err=%v", found, err)
				}
			})
		}
		t.Run(route.name+"/query_failure", func(t *testing.T) {
			repo, mock := testRepo(t)
			route.expect(mock).WillReturnError(failure)
			found, err := route.lookup(context.Background(), repo, "member")
			if found || !errors.Is(err, failure) {
				t.Fatal("query failure hidden", found, err)
			}
		})
		t.Run(route.name+"/scan_failure", func(t *testing.T) {
			repo, mock := testRepo(t)
			route.expect(mock).WillReturnRows(sqlmock.NewRows([]string{"name", "extra"}).AddRow("member", "bad")).RowsWillBeClosed()
			found, err := route.lookup(context.Background(), repo, "member")
			if found || err == nil || !strings.Contains(err.Error(), "destination arguments") {
				t.Fatal("scan failure hidden", found, err)
			}
		})
		for _, tc := range []struct{ name, input string }{
			{"at_50", strings.Repeat("a", 50)},
			{"padded_51", strings.Repeat("a", 50) + " "},
			{"different_51", strings.Repeat("a", 51)},
		} {
			t.Run(route.name+"/right_extent_"+tc.name, func(t *testing.T) {
				repo, mock := testRepo(t)
				route.expect(mock).WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(strings.Repeat("a", 50))).RowsWillBeClosed()
				found, err := route.lookup(context.Background(), repo, tc.input)
				if err != nil || found != (tc.name != "different_51") {
					t.Fatal("long right operand truncated or SQL padding changed", found, err)
				}
			})
		}
	}
}

type registrationCancelQuery20261108 struct {
	db     *sql.DB
	cancel context.CancelFunc
}

func (q registrationCancelQuery20261108) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	rows, err := q.db.QueryContext(ctx, query, args...)
	q.cancel()
	return rows, err
}

func TestRegistrationNameCancellationAndInvalidInput20261108(t *testing.T) {
	for _, route := range registrationNameRoutes20261108(t) {
		for _, expired := range []bool{false, true} {
			t.Run(route.name+map[bool]string{false: "/cancelled", true: "/expired"}[expired], func(t *testing.T) {
				repo, _ := testRepo(t)
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				want := error(context.Canceled)
				if expired {
					ctx, cancel = context.WithDeadline(context.Background(), time.Unix(0, 0))
					defer cancel()
					want = context.DeadlineExceeded
				}
				found, err := route.lookup(ctx, repo, "member")
				if found || !errors.Is(err, want) {
					t.Fatal("cancelled query became successful false", found, err)
				}
			})
		}
		t.Run(route.name+"/invalid_input_no_query", func(t *testing.T) {
			repo, _ := testRepo(t)
			found, err := route.lookup(context.Background(), repo, string([]byte{0xff}))
			if found || !errors.Is(err, ErrRegistrationNameComparisonPending) {
				t.Fatal(found, err)
			}
		})
	}
	t.Run("cancel_after_query", func(t *testing.T) {
		repo, mock := testRepo(t)
		mock.ExpectQuery(registrationUsernameCandidates).WithArgs().WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("member")).RowsWillBeClosed()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		found, err := queryRegistrationNameExists(ctx, registrationCancelQuery20261108{repo.DB, cancel}, registrationUsernameCandidates, "member")
		if found || !errors.Is(err, context.Canceled) {
			t.Fatal("post-query cancellation hidden", found, err)
		}
	})
	t.Run("unsupported_query_no_query", func(t *testing.T) {
		repo, _ := testRepo(t)
		found, err := queryRegistrationNameExists(context.Background(), repo.DB, "SELECT nickname FROM `user` LIMIT 1", "member")
		if found || !errors.Is(err, ErrRegistrationNameComparisonPending) {
			t.Fatal(found, err)
		}
	})
}
