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
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func wapUsernameRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"password", "lockuser", "userid", "username", "MailServerUserName"})
}

func wapUsernameLookup(t *testing.T, repo Users, bll bool, username legacy.Text) (*auth.Account, error) {
	t.Helper()
	if !bll {
		return repo.FindWAPByName(context.Background(), 1000, username.String())
	}
	runtime := NewWAPBLLRuntime(repo, nil)
	owner, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("username lookup resolved the saved owner again")
		return nil, nil
	}
	return owner.FindWAPByName(context.Background(), 1000, username)
}

func TestWAPUsernameOriginalSQLComparisonVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "legacy", "testdata", "sql_semantics_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Collation string `json:"collation"`
		Pairs     []struct {
			ID      string   `json:"id"`
			Stored  []uint16 `json:"left_utf16"`
			Input   []uint16 `json:"right_utf16"`
			Compare int      `json:"expected_varchar_compare"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &oracle); err != nil || oracle.Collation != "Chinese_PRC_CI_AS" || len(oracle.Pairs) != 54 {
		t.Fatal("original SQL equality observations incomplete", err)
	}
	for _, route := range []string{"Users", "SavedBLL"} {
		for _, pair := range oracle.Pairs {
			t.Run(route+"/"+pair.ID, func(t *testing.T) {
				repo, mock := testRepo(t)
				mock.ExpectQuery(wapByNameCandidates).WithArgs(int64(1000)).WillReturnRows(
					wapUsernameRows().AddRow("unchanged-hash", 0, 9, string(utf16.Decode(pair.Stored)), nil)).RowsWillBeClosed()
				account, err := wapUsernameLookup(t, repo, route == "SavedBLL", legacy.Text(pair.Input))
				if err != nil || (account != nil) != (pair.Compare == 0) {
					t.Fatalf("SQL VarChar equality differs: got match=%v want=%v error=%v", account != nil, pair.Compare == 0, err)
				}
				if account != nil && (account.UserID != 9 || account.SiteID != 0 || account.Password != "unchanged-hash") {
					t.Fatal("original account fields changed")
				}
			})
		}
	}
}

func TestWAPUsernameCandidateOrderAndMapping(t *testing.T) {
	for _, route := range []string{"Users", "SavedBLL"} {
		t.Run(route, func(t *testing.T) {
			repo, mock := testRepo(t)
			mock.ExpectQuery(wapByNameCandidates).WithArgs(int64(1000)).WillReturnRows(wapUsernameRows().
				AddRow("ignored", nil, 40, nil, nil).
				AddRow("ignored", "bad", 30, "unrelated", nil).
				AddRow("first", 7, 20, "1000MEMBER ", nil).
				AddRow("later", "bad", 10, "member", "ignored").
				AddRow("later", "bad", 9, strings.Repeat("x", 51), "ignored")).RowsWillBeClosed()
			account, err := wapUsernameLookup(t, repo, route == "SavedBLL", legacy.TextFromString("member"))
			if err != nil || account == nil || account.UserID != 20 || account.LockUser != 7 || account.Username != "1000MEMBER " || account.Password != "first" {
				t.Fatal("first matching candidate or original unnormalized fields changed", err)
			}
		})
	}
}

func TestWAPUsernameSavedBLLNullAndRawParameters(t *testing.T) {
	for _, fixture := range []struct {
		name   string
		input  legacy.Text
		stored string
	}{
		{"null_uses_only_site_prefix", nil, "1000"},
		{"empty_matches_empty", legacy.Text{}, ""},
		{"lone_surrogate_CP936", legacy.Text{0xD800}, "?"},
		{"paired_surrogate_CP936", legacy.Text{0xD83D, 0xDE00}, "??"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			repo, mock := testRepo(t)
			rows := wapUsernameRows().AddRow("ignored", "bad", 20, nil, nil)
			if fixture.input == nil {
				rows.AddRow("ignored", "bad", 19, "", nil)
			}
			rows.AddRow("first", 0, 9, fixture.stored, nil)
			mock.ExpectQuery(wapByNameCandidates).WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
			account, err := wapUsernameLookup(t, repo, true, fixture.input)
			if err != nil || account == nil || account.UserID != 9 {
				t.Fatal("NULL/empty/raw UTF16 parameter boundary changed", err)
			}
		})
	}
}

func TestWAPUsernameCandidateFailuresDoNotBecomeNotFound(t *testing.T) {
	failure := errors.New("test result stream failure")
	for _, fixture := range []struct {
		name string
		rows *sqlmock.Rows
		want error
	}{
		{"invalid_UTF8", wapUsernameRows().AddRow("hash", 0, 9, string([]byte{0xFF}), nil), ErrWAPUsernameComparisonPending},
		{"column_over_50_units", wapUsernameRows().AddRow("hash", 0, 9, strings.Repeat("a", 51), nil), ErrWAPUsernameComparisonPending},
		{"stream_before_match", wapUsernameRows().AddRow("hash", 0, 9, "member", nil).RowError(0, failure), failure},
		{"stream_after_match", wapUsernameRows().AddRow("hash", 0, 9, "member", nil).AddRow("ignored", 0, 8, "other", nil).RowError(1, failure), failure},
		{"query_before_mapping", wapUsernameRows().AddRow("hash", "bad", 9, "member", nil).AddRow("ignored", 0, 8, "other", nil).RowError(1, failure), failure},
		{"selected_parse_no_fallback", wapUsernameRows().AddRow("hash", "bad", 9, "member", nil).AddRow("later", 0, 8, "member", nil), legacy.ErrCLRFormat},
		{"close_failure", wapUsernameRows().CloseError(failure), failure},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			repo, mock := testRepo(t)
			mock.ExpectQuery(wapByNameCandidates).WithArgs(int64(1000)).WillReturnRows(fixture.rows).RowsWillBeClosed()
			account, err := wapUsernameLookup(t, repo, true, legacy.TextFromString("member"))
			if account != nil || !errors.Is(err, fixture.want) {
				t.Fatalf("failure became success/not-found: account=%v err=%v", account != nil, err)
			}
		})
	}
	t.Run("query_failure", func(t *testing.T) {
		repo, mock := testRepo(t)
		mock.ExpectQuery(wapByNameCandidates).WithArgs(int64(1000)).WillReturnError(failure)
		account, err := wapUsernameLookup(t, repo, true, legacy.TextFromString("member"))
		if account != nil || !errors.Is(err, failure) {
			t.Fatal("query failure was hidden", err)
		}
	})
}

func TestWAPUsernameResourceLengthAndCancellation(t *testing.T) {
	bundle, err := wapUsernameResource()
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{strings.Repeat("a", 50), strings.Repeat("a", 50) + " ", strings.Repeat("a", 51)} {
		names, err := wapUsernameParameters(1000, legacy.TextFromString(input))
		if err != nil {
			t.Fatal(err)
		}
		matched, err := wapUsernameMatches(context.Background(), bundle, sql.NullString{Valid: true, String: strings.Repeat("a", 50)}, names)
		if err != nil || matched != (input != strings.Repeat("a", 51)) {
			t.Fatal("column/literal UTF16 extents or original padding changed", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := wapUsernameMatches(ctx, bundle, sql.NullString{}, [2]legacy.Text{}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled comparison proceeded", err)
	}
}

func TestWAPUsernameLookupContextCancellation(t *testing.T) {
	for _, bll := range []bool{false, true} {
		for _, expired := range []bool{false, true} {
			name := "Users/cancelled"
			if bll {
				name = "SavedBLL/cancelled"
			}
			if expired {
				name = strings.Replace(name, "cancelled", "expired", 1)
			}
			t.Run(name, func(t *testing.T) {
				repo, _ := testRepo(t)
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				want := error(context.Canceled)
				if expired {
					ctx, cancel = context.WithDeadline(context.Background(), time.Unix(0, 0))
					defer cancel()
					want = context.DeadlineExceeded
				}
				var account *auth.Account
				var err error
				if bll {
					owner, e := NewWAPBLLRuntime(repo, nil).NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
					if e != nil {
						t.Fatal(e)
					}
					account, err = owner.FindWAPByName(ctx, 1000, legacy.TextFromString("member"))
				} else {
					account, err = repo.FindWAPByName(ctx, 1000, "member")
				}
				if account != nil || !errors.Is(err, want) {
					t.Fatal("cancelled/expired lookup continued or became not-found", err)
				}
			})
		}
	}
}
