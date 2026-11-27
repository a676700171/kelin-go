package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

// Independent query literals pin business predicates and parameter order.
const nativeMyFileTestUserSQL = "SELECT `userid`,`siteid`,`bbsCount`,`bbsReCount` FROM `user` WHERE `siteid`=? AND `userid`=?"
const nativeMyFileTestMessageSQL = "SELECT COUNT(`id`) AS `unread`,(SELECT COUNT(`id`) FROM `wap_message` WHERE `siteid`=? AND `touserid`=? AND `isnew`<>2) AS `total` FROM `wap_message` WHERE `siteid`=? AND `touserid`=? AND `isnew`=1"
const nativeMyFileTestFriendSQL = "SELECT COUNT(`id`) AS `friends` FROM `wap_friends` WHERE `userid`=? AND `friendtype`=0"

func nativeMyFileTestRepository(t *testing.T) (NativeMyFileCountsRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		if inUse := db.Stats().InUse; inUse != 0 {
			t.Errorf("native connection lease still in use: %d", inUse)
		}
		_ = db.Close()
	})
	return NativeMyFileCountsRepository{DB: db}, mock
}

func nativeMyFileTestUserRows(post, reply any) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"userid", "siteid", "bbsCount", "bbsReCount"}).AddRow(23, 1000, post, reply)
}

func nativeMyFileTestExpectUser(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(nativeMyFileTestUserSQL).WithArgs(int64(1000), int64(23)).
		WillReturnRows(nativeMyFileTestUserRows(41, 59)).RowsWillBeClosed()
}

func nativeMyFileTestExpectMessages(mock sqlmock.Sqlmock, unread, total any) {
	mock.ExpectQuery(nativeMyFileTestMessageSQL).WithArgs(int64(1000), int64(23), int64(1000), int64(23)).
		WillReturnRows(sqlmock.NewRows([]string{"unread", "total"}).AddRow(unread, total)).RowsWillBeClosed()
}

func TestNativeMyFileCountsReadsNewReferenceSemantics(t *testing.T) {
	r, mock := nativeMyFileTestRepository(t)
	nativeMyFileTestExpectUser(mock)
	nativeMyFileTestExpectMessages(mock, 7, 13)
	mock.ExpectQuery(nativeMyFileTestFriendSQL).WithArgs(int64(23)).
		WillReturnRows(sqlmock.NewRows([]string{"friends"}).AddRow(9)).RowsWillBeClosed()
	got, err := r.Load(context.Background(), 1000, 23)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.SiteID != 1000 || got.UserID != 23 || got.UnreadMessages != 7 || got.TotalMessages != 13 || got.Friends != 9 ||
		got.PostCount != (sql.NullInt64{Int64: 41, Valid: true}) || got.ReplyCount != (sql.NullInt64{Int64: 59, Valid: true}) {
		t.Fatalf("unexpected typed statistics: %+v", got)
	}
	if strings.Contains(nativeMyFileFriendCountSQL, "siteid") || !strings.Contains(nativeMyFileMessageCountsSQL, "`isnew`<>2") {
		t.Fatal("new reference predicates changed")
	}
}

func TestNativeMyFileCountsPreservesRealCacheAndNull(t *testing.T) {
	for _, tc := range []struct {
		name        string
		post, reply any
		wantPost    sql.NullInt64
		wantReply   sql.NullInt64
	}{
		{"both-null", nil, nil, sql.NullInt64{}, sql.NullInt64{}},
		{"real-zero", 0, 0, sql.NullInt64{Int64: 0, Valid: true}, sql.NullInt64{Int64: 0, Valid: true}},
		{"one-null", nil, 17, sql.NullInt64{}, sql.NullInt64{Int64: 17, Valid: true}},
		{"signed-cache-not-count", -5, math.MinInt32, sql.NullInt64{Int64: -5, Valid: true}, sql.NullInt64{Int64: math.MinInt32, Valid: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, mock := nativeMyFileTestRepository(t)
			mock.ExpectQuery(nativeMyFileTestUserSQL).WithArgs(int64(1000), int64(23)).
				WillReturnRows(nativeMyFileTestUserRows(tc.post, tc.reply)).RowsWillBeClosed()
			nativeMyFileTestExpectMessages(mock, 0, 0)
			mock.ExpectQuery(nativeMyFileTestFriendSQL).WithArgs(int64(23)).
				WillReturnRows(sqlmock.NewRows([]string{"friends"}).AddRow(0)).RowsWillBeClosed()
			got, err := r.Load(context.Background(), 1000, 23)
			if err != nil || got == nil || got.PostCount != tc.wantPost || got.ReplyCount != tc.wantReply {
				t.Fatalf("cache validity/value changed: %+v, %v", got, err)
			}
		})
	}
}

func TestNativeMyFileCountsUserScopeAndCacheFailures(t *testing.T) {
	marker := errors.New("user cache dependency failure")
	for _, kind := range []string{"missing", "duplicate", "wrong-user", "wrong-site", "null-user", "null-site", "projection", "missing-column", "bad-post", "bad-reply", "overflow-cache", "query", "row", "close"} {
		t.Run(kind, func(t *testing.T) {
			r, mock := nativeMyFileTestRepository(t)
			q := mock.ExpectQuery(nativeMyFileTestUserSQL).WithArgs(int64(1000), int64(23))
			rows := nativeMyFileTestUserRows(41, 59)
			wantCause := false
			switch kind {
			case "missing":
				rows = sqlmock.NewRows([]string{"userid", "siteid", "bbsCount", "bbsReCount"})
			case "duplicate":
				rows.AddRow(23, 1000, 42, 60)
			case "wrong-user":
				rows = sqlmock.NewRows([]string{"userid", "siteid", "bbsCount", "bbsReCount"}).AddRow(24, 1000, 41, 59)
			case "wrong-site":
				rows = sqlmock.NewRows([]string{"userid", "siteid", "bbsCount", "bbsReCount"}).AddRow(23, 1001, 41, 59)
			case "null-user":
				rows = sqlmock.NewRows([]string{"userid", "siteid", "bbsCount", "bbsReCount"}).AddRow(nil, 1000, 41, 59)
			case "null-site":
				rows = sqlmock.NewRows([]string{"userid", "siteid", "bbsCount", "bbsReCount"}).AddRow(23, nil, 41, 59)
			case "projection":
				rows = sqlmock.NewRows([]string{"siteid", "userid", "bbsCount", "bbsReCount"}).AddRow(1000, 23, 41, 59)
			case "missing-column":
				rows = sqlmock.NewRows([]string{"userid", "siteid", "bbsCount"}).AddRow(23, 1000, 41)
			case "bad-post":
				rows = nativeMyFileTestUserRows("not-a-count", 59)
			case "bad-reply":
				rows = nativeMyFileTestUserRows(41, "1.5")
			case "overflow-cache":
				rows = nativeMyFileTestUserRows("9223372036854775808", 59)
			case "query":
				q.WillReturnError(marker)
				wantCause = true
			case "row":
				rows.RowError(0, marker)
				wantCause = true
			case "close":
				rows.CloseError(marker)
				wantCause = true
			}
			if kind != "query" {
				q.WillReturnRows(rows).RowsWillBeClosed()
			}
			got, err := r.Load(context.Background(), 1000, 23)
			if got != nil || !errors.Is(err, ErrNativeMyFileCountsUnavailable) || (wantCause && !errors.Is(err, marker)) {
				t.Fatalf("cache failure exposed partial/fake result: %+v, %v", got, err)
			}
		})
	}
}

func TestNativeMyFileCountsCountInt32Boundaries(t *testing.T) {
	for _, tc := range []struct {
		name        string
		input       sql.NullInt64
		want        int32
		unavailable bool
	}{
		{"zero", sql.NullInt64{Int64: 0, Valid: true}, 0, false},
		{"maximum", sql.NullInt64{Int64: math.MaxInt32, Valid: true}, math.MaxInt32, false},
		{"null", sql.NullInt64{}, 0, true},
		{"negative", sql.NullInt64{Int64: -1, Valid: true}, 0, true},
		{"overflow", sql.NullInt64{Int64: math.MaxInt32 + 1, Valid: true}, 0, true},
		{"int64-maximum", sql.NullInt64{Int64: math.MaxInt64, Valid: true}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := nativeMyFileCountInt32(tc.input)
			if got != tc.want || (err != nil) != tc.unavailable {
				t.Fatalf("COUNT domain changed: %d, %v", got, err)
			}
		})
	}
}

func TestNativeMyFileCountsAllCountColumnsRejectInvalidValues(t *testing.T) {
	for _, column := range []string{"unread", "total", "friends"} {
		for _, tc := range []struct {
			name  string
			value any
		}{
			{"null", nil}, {"negative", -1}, {"overflow", int64(math.MaxInt32) + 1}, {"bad-numeric", "2.5"},
		} {
			t.Run(column+"/"+tc.name, func(t *testing.T) {
				r, mock := nativeMyFileTestRepository(t)
				nativeMyFileTestExpectUser(mock)
				unread, total := any(0), any(0)
				if column == "unread" {
					unread = tc.value
				} else if column == "total" {
					total = tc.value
				}
				nativeMyFileTestExpectMessages(mock, unread, total)
				if column == "friends" {
					mock.ExpectQuery(nativeMyFileTestFriendSQL).WithArgs(int64(23)).
						WillReturnRows(sqlmock.NewRows([]string{"friends"}).AddRow(tc.value)).RowsWillBeClosed()
				}
				got, err := r.Load(context.Background(), 1000, 23)
				if got != nil || !errors.Is(err, ErrNativeMyFileCountsUnavailable) {
					t.Fatalf("invalid %s became data: %+v, %v", column, got, err)
				}
			})
		}
	}
}

func TestNativeMyFileCountsAggregateFailures(t *testing.T) {
	marker := errors.New("aggregate provider failure")
	for _, stage := range []string{"messages", "friends"} {
		for _, kind := range []string{"missing", "duplicate", "projection", "query", "row", "tail", "close"} {
			t.Run(stage+"/"+kind, func(t *testing.T) {
				r, mock := nativeMyFileTestRepository(t)
				nativeMyFileTestExpectUser(mock)
				query := nativeMyFileTestMessageSQL
				rows := sqlmock.NewRows([]string{"unread", "total"})
				args := []any{int64(1000), int64(23), int64(1000), int64(23)}
				if stage == "friends" {
					nativeMyFileTestExpectMessages(mock, 3, 8)
					query, rows, args = nativeMyFileTestFriendSQL, sqlmock.NewRows([]string{"friends"}), []any{int64(23)}
				}
				q := mock.ExpectQuery(query)
				if stage == "friends" {
					q.WithArgs(args[0])
				} else {
					q.WithArgs(args[0], args[1], args[2], args[3])
				}
				addRow := func() {
					if stage == "friends" {
						rows.AddRow(4)
					} else {
						rows.AddRow(3, 8)
					}
				}
				if kind != "missing" {
					addRow()
				}
				wantCause := false
				switch kind {
				case "duplicate":
					addRow()
				case "projection":
					rows = sqlmock.NewRows([]string{"unexpected"}).AddRow(3)
				case "query":
					q.WillReturnError(marker)
					wantCause = true
				case "row":
					rows.RowError(0, marker)
					wantCause = true
				case "tail":
					addRow()
					rows.RowError(1, marker)
					wantCause = true
				case "close":
					rows.CloseError(marker)
					wantCause = true
				}
				if kind != "query" {
					q.WillReturnRows(rows).RowsWillBeClosed()
				}
				got, err := r.Load(context.Background(), 1000, 23)
				if got != nil || !errors.Is(err, ErrNativeMyFileCountsUnavailable) || (wantCause && !errors.Is(err, marker)) {
					t.Fatalf("aggregate failure exposed partial data: %+v, %v", got, err)
				}
			})
		}
	}
}

func TestNativeMyFileCountsAllCountsAcceptMaximum(t *testing.T) {
	r, mock := nativeMyFileTestRepository(t)
	nativeMyFileTestExpectUser(mock)
	nativeMyFileTestExpectMessages(mock, math.MaxInt32, math.MaxInt32)
	mock.ExpectQuery(nativeMyFileTestFriendSQL).WithArgs(int64(23)).
		WillReturnRows(sqlmock.NewRows([]string{"friends"}).AddRow(math.MaxInt32)).RowsWillBeClosed()
	got, err := r.Load(context.Background(), 1000, 23)
	if err != nil || got == nil || got.UnreadMessages != math.MaxInt32 || got.TotalMessages != math.MaxInt32 || got.Friends != math.MaxInt32 {
		t.Fatalf("valid maximum changed: %+v, %v", got, err)
	}
}

func TestNativeMyFileCountsCancellation(t *testing.T) {
	r, _ := nativeMyFileTestRepository(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := r.Load(ctx, 1000, 23)
	if got != nil || !errors.Is(err, ErrNativeMyFileCountsUnavailable) || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel ignored: %+v, %v", got, err)
	}
}

func TestNativeMyFileCountsConfiguredTimeout(t *testing.T) {
	r, mock := nativeMyFileTestRepository(t)
	r.Timeout = 5 * time.Millisecond
	mock.ExpectQuery(nativeMyFileTestUserSQL).WithArgs(int64(1000), int64(23)).
		WillDelayFor(50 * time.Millisecond).WillReturnRows(nativeMyFileTestUserRows(41, 59))
	got, err := r.Load(context.Background(), 1000, 23)
	if got != nil || !errors.Is(err, ErrNativeMyFileCountsUnavailable) || !errors.Is(err, sqlmock.ErrCancelled) {
		t.Fatalf("configured timeout ignored: %+v, %v", got, err)
	}
}

func TestNativeMyFileCountsProviderPreconditions(t *testing.T) {
	if got, err := (NativeMyFileCountsRepository{}).Load(context.Background(), 1000, 23); got != nil || !errors.Is(err, ErrNativeMyFileCountsUnavailable) {
		t.Fatal(got, err)
	}
	r, _ := nativeMyFileTestRepository(t)
	r.Timeout = -time.Second
	if got, err := r.Load(context.Background(), 1000, 23); got != nil || !errors.Is(err, ErrNativeMyFileCountsUnavailable) {
		t.Fatal(got, err)
	}
}
