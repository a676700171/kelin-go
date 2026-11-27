package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkAddTestModel() *auth.WAPLinkModel {
	x := legacy.TextFromString
	return &auth.WAPLinkModel{ID: 999, UserID: 1000, ClassID: 42, Title: x("title"), Author: x("author"), Pub: x("https://raw.test"), Content: x("content"),
		Re: 2, Click: 3, BookDate: legacy.CLRDateTimeValue{Ticks: replyCivilTicks(2026, 11, 12) + 450000000}, Good: 4, Top: 5, Hidden: 6, SmallType: 7, MakerID: 1001, HangBiaoShi: 8,
		LastTime: legacy.CLRDateTimeValue{Ticks: 1}}
}

func linkAddTestArgs() []driver.Value {
	return []driver.Value{int64(1000), int64(42), "title", "author", "https://raw.test", "content", int64(2), int64(3), "2026-11-12 00:01:00", int64(4), int64(5), int64(6), int64(7), int64(1001), int64(8)}
}

func linkAddTestPlan(t *testing.T) linkAddPlan {
	t.Helper()
	p, err := planWAPLinkAdd(linkAddTestModel())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func linkAddTestConnection(t *testing.T) (*sql.Conn, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(false))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return conn, mock
}

func TestWAPLinkAddStorageIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("original15-order-and-omitted-columns", func(t *testing.T) {
		m := linkAddTestModel()
		before := *m
		p, err := planWAPLinkAdd(m)
		want := make([]any, 15)
		for i, v := range linkAddTestArgs() {
			want[i] = v
		}
		if err != nil || !reflect.DeepEqual(p.args, want) || !reflect.DeepEqual(*m, before) || p.packetBytes != 4096+int64(len("titleauthorhttps://raw.testcontent"))*2+4*32 || strings.Count(linkAddInsertSQL, "?") != 15 {
			t.Fatal(p, err)
		}
		for _, omitted := range []string{"`id`", "`last_time`", "`redirectURL`", "`book_img`", "`book_file`"} {
			if strings.Contains(linkAddInsertSQL, omitted) {
				t.Fatal(omitted)
			}
		}
	})
	t.Run("nullable-parameters-not-empty-or-default", func(t *testing.T) {
		for _, null := range []bool{false, true} {
			m := linkAddTestModel()
			m.Title, m.Author, m.Pub, m.Content = legacy.Text{}, legacy.Text{}, legacy.Text{}, legacy.Text{}
			if null {
				m.Title, m.Author, m.Pub, m.Content = nil, nil, nil, nil
			}
			p, err := planWAPLinkAdd(m)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range p.args[2:6] {
				if null && v != nil || !null && v != "" {
					t.Fatal(null, p.args)
				}
			}
		}
	})
	t.Run("nvarchar-unicode-nul-quotes-and-utf16-limits", func(t *testing.T) {
		m := linkAddTestModel()
		m.Title = x("\U0001f600'\x00")
		m.Author = x("a'b")
		m.Pub = x("https://raw.test/a?b='\x00")
		m.Content = x("\u4e2d\U0001f600'\x00")
		p, err := planWAPLinkAdd(m)
		if err != nil || p.args[2] != m.Title.String() || p.args[3] != m.Author.String() || p.args[4] != m.Pub.String() || p.args[5] != m.Content.String() {
			t.Fatal(p, err)
		}
		for i, limit := range []int{255, 50, 1000, 2000} {
			m := linkAddTestModel()
			fields := []*legacy.Text{&m.Title, &m.Author, &m.Pub, &m.Content}
			*fields[i] = x(strings.Repeat("x", limit))
			if _, err := planWAPLinkAdd(m); err != nil {
				t.Fatal(i, err)
			}
			*fields[i] = x(strings.Repeat("x", limit+1))
			if _, err := planWAPLinkAdd(m); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(i, err)
			}
			*fields[i] = legacy.Text{0xd800}
			if _, err := planWAPLinkAdd(m); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(i, err)
			}
		}
	})
	t.Run("checked-int-smallint-not-unchecked-narrowing", func(t *testing.T) {
		for _, index := range []int{9, 10, 11, 14} {
			m := linkAddTestModel()
			fields := map[int]*int64{9: &m.Good, 10: &m.Top, 11: &m.Hidden, 14: &m.HangBiaoShi}
			min, max := int64(math.MinInt32), int64(math.MaxInt32)
			if index == 11 {
				min, max = math.MinInt16, math.MaxInt16
			}
			for _, v := range []int64{min, max, min - 1, max + 1} {
				*fields[index] = v
				_, err := planWAPLinkAdd(m)
				if v >= min && v <= max && err != nil || (v < min || v > max) && !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal(index, v, err)
				}
			}
		}
		m := linkAddTestModel()
		m.UserID, m.ClassID, m.Re, m.Click, m.SmallType, m.MakerID = math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64
		if _, err := planWAPLinkAdd(m); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("datetime300-before-small-minute-civil-rounding", func(t *testing.T) {
		base := replyCivilTicks(2026, 11, 12) + 12*36000000000 + 34*600000000
		for _, tc := range []struct {
			ticks int64
			want  string
		}{{base + 299980000, "2026-11-12 12:34:00"}, {base + 299990000, "2026-11-12 12:35:00"}, {replyCivilTicks(2026, 11, 12) + 863999990000, "2026-11-13 00:00:00"}} {
			m := linkAddTestModel()
			m.BookDate = legacy.CLRDateTimeValue{Ticks: tc.ticks, Kind: 2}
			p, err := planWAPLinkAdd(m)
			if err != nil || p.args[8] != tc.want {
				t.Fatal(tc, p, err)
			}
		}
		m := linkAddTestModel()
		m.BookDate.Ticks = 0
		m.Good = math.MaxInt32 + 1
		var dateErr *replyDateSqlTypeError
		if _, err := planWAPLinkAdd(m); !errors.As(err, &dateErr) {
			t.Fatal(err)
		}
		m.BookDate.Ticks = replyCivilTicks(1800, 1, 1)
		if _, err := planWAPLinkAdd(m); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(err)
		}
	})
	t.Run("insert-before-identity-same-lease-not-transaction", func(t *testing.T) {
		conn, mock := linkAddTestConnection(t)
		mock.ExpectExec(regexp.QuoteMeta(linkAddInsertSQL)).WithArgs(linkAddTestArgs()...).WillReturnResult(sqlmock.NewResult(123, 1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(int64(42)))
		id, err := executeWAPLinkAdd(context.Background(), conn, linkAddTestPlan(t))
		if err != nil || id != 42 {
			t.Fatal(id, err)
		}
	})
	t.Run("identity-overflow-after-insert-does-not-rollback", func(t *testing.T) {
		conn, mock := linkAddTestConnection(t)
		mock.ExpectExec(regexp.QuoteMeta(linkAddInsertSQL)).WithArgs(linkAddTestArgs()...).WillReturnResult(sqlmock.NewResult(math.MaxInt32+1, 1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(int64(math.MaxInt32 + 1)))
		id, err := executeWAPLinkAdd(context.Background(), conn, linkAddTestPlan(t))
		if id != 0 || !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal(id, err)
		}
	})
	t.Run("scalar-no-row-one-distinct-from-dbnull", func(t *testing.T) {
		for _, null := range []bool{false, true} {
			conn, mock := linkAddTestConnection(t)
			mock.ExpectExec(regexp.QuoteMeta(linkAddInsertSQL)).WithArgs(linkAddTestArgs()...).WillReturnResult(sqlmock.NewResult(1, 1))
			rows := sqlmock.NewRows([]string{"identity"})
			if null {
				rows.AddRow(nil)
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(rows)
			id, err := executeWAPLinkAdd(context.Background(), conn, linkAddTestPlan(t))
			if !null && (err != nil || id != 1) || null && (id != 0 || !errors.Is(err, auth.ErrWAPLinkPending)) {
				t.Fatal(null, id, err)
			}
		}
	})
	t.Run("execution-errors-stop-at-original-command", func(t *testing.T) {
		failure := errors.New("controlled native driver failure")
		for _, identity := range []bool{false, true} {
			conn, mock := linkAddTestConnection(t)
			e := mock.ExpectExec(regexp.QuoteMeta(linkAddInsertSQL)).WithArgs(linkAddTestArgs()...)
			if identity {
				e.WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnError(failure)
			} else {
				e.WillReturnError(failure)
			}
			id, err := executeWAPLinkAdd(context.Background(), conn, linkAddTestPlan(t))
			if id != 0 || err != failure {
				t.Fatal(identity, id, err)
			}
		}
		if _, err := planWAPLinkAdd(nil); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
		if _, err := executeWAPLinkAdd(context.Background(), nil, linkAddPlan{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
	})
}
