package repository

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func bbsHasReplySource(site, user, book string) legacy.Text {
	return legacy.TextFromString(wapBBSHasReplyPrefix + site + "'" + wapBBSHasReplyUser + user + wapBBSHasReplyBook + book)
}

func bbsHasReplyRows() *sqlmock.Rows {
	return sqlmock.NewRowsWithColumnDefinition(
		sqlmock.NewColumn("id").OfType("BIGINT", int64(0)).Nullable(false),
		sqlmock.NewColumn("devid").OfType("VARCHAR", "").Nullable(true),
	)
}

func TestWAPBBSHasReplyOriginalSQLShapeAndLiteral(t *testing.T) {
	for _, tc := range []struct {
		site, raw, literal, key string
	}{
		{"1000", "1000", "1000", "1000"},
		{"", "", "", ""},
		{" 0000 ", " 0000 ", " 0000 ", " 0000"},
		{"Site-A  ", "Site-A  ", "Site-A  ", "site-a"},
		{"a''b", "a'b", "a'b", "a'b"},
		{"\uff11\uff10\uff10\uff10", "\uff11\uff10\uff10\uff10", "\uff11\uff10\uff10\uff10", "1000"},
		{"\U0001f600", "\U0001f600", "??", "??"},
		{strings.Repeat("X", 101), strings.Repeat("X", 101), strings.Repeat("X", 101), strings.Repeat("x", 101)},
	} {
		t.Run(tc.site, func(t *testing.T) {
			source := bbsHasReplySource(tc.site, "-9223372036854775808", "9223372036854775807")
			before := slices.Clone(source)
			plan, err := planWAPBBSHasReply(source)
			if err != nil || !slices.Equal(source, before) || !slices.Equal(plan.siteRaw, legacy.TextFromString(tc.raw)) || !slices.Equal(plan.siteLiteral, legacy.TextFromString(tc.literal)) || plan.siteKey != tc.key || plan.user != math.MinInt64 || plan.book != math.MaxInt64 {
				t.Fatal("original SQL/literal changed", plan, err)
			}
			if plan.siteRaw == nil || plan.siteLiteral == nil {
				t.Fatal("empty SQL string became null")
			}
		})
	}
}

func TestWAPBBSHasReplyUnsupportedSQLRemainsPending(t *testing.T) {
	for _, source := range []legacy.Text{
		nil, legacy.Text{}, legacy.TextFromString("SELECT 1"),
		bbsHasReplySource("1000", "00", "1"), bbsHasReplySource("1000", "+0", "1"),
		bbsHasReplySource("1000", "-0", "1"), bbsHasReplySource("1000", " 1 ", "1"),
		bbsHasReplySource("1000", "1", "9223372036854775808"),
		bbsHasReplySource("1000", "1", "1 OR 1=1"),
		bbsHasReplySource("x' OR 1=1 --", "1", "1"),
		bbsHasReplySource("\u7ad9\u70b9", "1", "1"), bbsHasReplySource("a\x00b", "1", "1"),
		legacy.TextFromString(wapBBSHasReplyPrefix + "unterminated"),
		legacy.TextFromString(wapBBSHasReplyPrefix + "x' and userid=1"),
	} {
		before := slices.Clone(source)
		if _, err := planWAPBBSHasReply(source); !errors.Is(err, auth.ErrWAPBBSAccessPending) || !slices.Equal(source, before) {
			t.Fatal("unsupported SQL became false or changed input", err)
		}
	}
}

func TestWAPBBSHasReplySavedCommandDataset(t *testing.T) {
	queryDB, queryMock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer queryDB.Close()
	commandDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer commandDB.Close()
	connection := &WAPBLLConnection{Users: Users{DB: queryDB, Timeout: time.Nanosecond}, CommandDB: commandDB}
	for _, tc := range []struct {
		name, site string
		rows       *sqlmock.Rows
		wantID     *int64
		pending    bool
	}{
		{"empty", "1000", bbsHasReplyRows(), nil, false},
		{"null-devid", "", bbsHasReplyRows().AddRow(int64(1), nil), nil, false},
		{"case-width-space", "Site-1000", bbsHasReplyRows().AddRow(int64(2), "\uff33\uff29\uff34\uff25-\uff11\uff10\uff10\uff10  "), bbsHasReplyID(2), false},
		{"leading-space-distinct", "1000", bbsHasReplyRows().AddRow(int64(3), " 1000"), nil, false},
		{"not-numeric-site", "0000", bbsHasReplyRows().AddRow(int64(4), "0"), nil, false},
		{"empty-is-not-null", "", bbsHasReplyRows().AddRow(int64(5), "  "), bbsHasReplyID(5), false},
		{"multiple-matches-not-tie", "1000", bbsHasReplyRows().AddRow(int64(6), "1000").AddRow(int64(7), "1000 "), bbsHasReplyID(6), false},
		{"nonmatching-first", "1000", bbsHasReplyRows().AddRow(int64(8), "other").AddRow(int64(9), "1000"), bbsHasReplyID(9), false},
		{"unknown-no-false", "1000", bbsHasReplyRows().AddRow(int64(10), "\u7ad9\u70b9"), nil, true},
		{"known-match-proves-existence", "1000", bbsHasReplyRows().AddRow(int64(11), "\u7ad9\u70b9").AddRow(int64(12), "1000"), bbsHasReplyID(12), false},
		{"int64-id", "1000", bbsHasReplyRows().AddRow(int64(math.MaxInt64), "1000"), bbsHasReplyID(math.MaxInt64), false},
		{"null-id-not-original-storage", "1000", bbsHasReplyRows().AddRow(nil, "1000"), nil, true},
		{"overflow-id", "1000", bbsHasReplyRows().AddRow("9223372036854775808", "1000"), nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock.ExpectQuery(wapBBSHasReplyCandidatesSQL).WithArgs(int64(-23), int64(101)).WillReturnRows(tc.rows).WillDelayFor(2 * time.Millisecond)
			source := bbsHasReplySource(tc.site, "-23", "101")
			before := slices.Clone(source)
			data, err := connection.QueryWAPBBSHasReply(context.Background(), 1, source)
			if !slices.Equal(source, before) {
				t.Fatal("query changed original SQL")
			}
			if tc.pending {
				if !errors.Is(err, auth.ErrWAPBBSAccessPending) || data != nil {
					t.Fatal("unresolved storage became a permission", data, err)
				}
				return
			}
			if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || data.Tables.Values[0].Rows == nil {
				t.Fatal("real first-table dataset missing", data, err)
			}
			rows := data.Tables.Values[0].Rows.Values
			if tc.wantID == nil {
				if len(rows) != 0 {
					t.Fatal("nonmatching candidate became a reply", data)
				}
			} else {
				if len(rows) != 1 || len(rows[0].Cells) != 1 {
					t.Fatal("TOP 1 id projection changed", data)
				}
				id, ok := rows[0].Cells["id"].(*auth.WAPCountInt64)
				if !ok || id.Value != *tc.wantID {
					t.Fatal("actual boxed Int64 id changed", rows[0].Cells)
				}
			}
		})
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := queryMock.ExpectationsWereMet(); err != nil {
		t.Fatal("HasReply used Users instead of saved CommandDB", err)
	}
}

func bbsHasReplyID(value int64) *int64 { return &value }

func TestWAPBBSHasReplySavedOwnerAndOriginalZeroShortCircuit(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	owner := &WAPBLLConnection{CommandDB: db}
	connections := 0
	steps := auth.WAPBBSAccessSteps{
		Connection: func() (any, error) { connections++; return owner, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text) (*auth.WAPBBSReplyDataset, error) {
			if saved != owner {
				t.Fatal("query did not retain original owner")
			}
			return saved.(*WAPBLLConnection).QueryWAPBBSHasReply(context.Background(), command, source)
		},
	}
	for _, zero := range []string{"00", " 0 ", "+0", "-0"} {
		mock.ExpectQuery(wapBBSHasReplyCandidatesSQL).WithArgs(int64(0), int64(101)).WillReturnRows(bbsHasReplyRows().AddRow(int64(13), "1000"))
		result, err := auth.IsWAPBBSHasReply(legacy.TextFromString("1000"), legacy.TextFromString(zero), legacy.TextFromString("101"), steps)
		if err != nil || !result {
			t.Fatal("parsed zero incorrectly skipped original query", zero, result, err)
		}
	}
	if result, err := auth.IsWAPBBSHasReply(legacy.TextFromString("1000"), legacy.TextFromString("0"), nil, steps); err != nil || result || connections != 4 {
		t.Fatal("literal zero reached connection or parse", result, connections, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBBSHasReplyErrorsAndOpenPrecedence(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := &WAPBLLConnection{CommandDB: db}
	source := bbsHasReplySource("1000", "23", "101")
	stop := errors.New("query failed")
	mock.ExpectQuery(wapBBSHasReplyCandidatesSQL).WithArgs(int64(23), int64(101)).WillReturnError(stop)
	if data, err := c.QueryWAPBBSHasReply(context.Background(), 1, source); data != nil || !errors.Is(err, stop) {
		t.Fatal("query failure swallowed", data, err)
	}
	rowStop := errors.New("result read failed")
	mock.ExpectQuery(wapBBSHasReplyCandidatesSQL).WithArgs(int64(23), int64(101)).WillReturnRows(bbsHasReplyRows().AddRow(int64(1), "1000").RowError(0, rowStop))
	if data, err := c.QueryWAPBBSHasReply(context.Background(), 1, source); data != nil || !errors.Is(err, rowStop) {
		t.Fatal("result read failure became a reply", data, err)
	}
	for i, rows := range []*sqlmock.Rows{
		sqlmock.NewRows([]string{"renamed", "devid"}),
		sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("INT", int32(0)).Nullable(false), sqlmock.NewColumn("devid").OfType("VARCHAR", "").Nullable(true)),
		sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)).Nullable(true), sqlmock.NewColumn("devid").OfType("VARCHAR", "").Nullable(true)),
	} {
		mock.ExpectQuery(wapBBSHasReplyCandidatesSQL).WithArgs(int64(23), int64(101)).WillReturnRows(rows)
		if data, err := c.QueryWAPBBSHasReply(context.Background(), 1, source); data != nil || !errors.Is(err, auth.ErrWAPBBSAccessPending) {
			t.Fatal("unknown metadata adapted", strconv.Itoa(i), data, err)
		}
	}
	if data, err := c.QueryWAPBBSHasReply(context.Background(), 4, source); data != nil || !errors.Is(err, auth.ErrWAPBBSAccessPending) {
		t.Fatal("stored procedure accepted", data, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	mock.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if data, err := c.QueryWAPBBSHasReply(context.Background(), 4, nil); data != nil || err == nil || err.Error() != "sql: database is closed" {
		t.Fatal("shape or command validation ran before Open", data, err)
	}
	if data, err := (*WAPBLLConnection)(nil).QueryWAPBBSHasReply(context.Background(), 1, source); data != nil || !errors.Is(err, auth.ErrWAPBBSAccessPending) {
		t.Fatal("missing owner did not remain pending", data, err)
	}
}
