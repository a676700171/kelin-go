package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func replyGetModelTestRow() []driver.Value {
	return []driver.Value{int64(201), "other-site", int64(23), "nick", int64(42), int64(101), "raw\"<&>[br][sid]", "2026-11-02 12:00:00", int32(7), int16(1), int32(99), int64(8), int64(19)}
}

func TestWAPBBSReplyGetModelOriginal13ColumnsIDOnlyAndEmpty(t *testing.T) {
	wantColumns := strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi,isdown,reply", ",")
	wantQuery := "SELECT `id`,`devid`,`userid`,`nickname`,`classid`,`bookid`,`content`,`redate`,`myGetMoney`,`book_top`,`HangBiaoShi`,`isdown`,`reply` FROM `wap_bbsre` WHERE `id`=? LIMIT 1"
	if !reflect.DeepEqual(replyModelColumns, wantColumns) || replyModelQuery != wantQuery || strings.Count(replyModelQuery, "?") != 1 || strings.Contains(replyModelQuery, "ischeck") {
		t.Fatal("original projection/id-only predicate changed")
	}
	for _, empty := range []bool{false, true} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		rows := sqlmock.NewRows(wantColumns)
		if !empty {
			rows.AddRow(replyGetModelTestRow()...)
		}
		mock.ExpectQuery(regexp.QuoteMeta(wantQuery)).WithArgs(int64(-201)).WillReturnRows(rows).RowsWillBeClosed()
		b := &WAPBBSReplyBLL{dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{CommandDB: db}}, ctx: context.Background()}
		m, err := b.GetModel(-201)
		if err != nil || (m == nil) != empty {
			t.Fatal("id input was repaired or empty became a model", m, err)
		}
		if !empty && (m.ID != 201 || m.DevID.String() != "other-site" || m.UserID != 23 || m.Nickname.String() != "nick" || m.ClassID != 42 || m.BookID != 101 || m.Content.String() != "raw\"<&>[br][sid]" || m.MyGetMoney != 7 || m.BookTop != 1 || m.HangBiaoShi != 99 || m.IsDown != 8 || m.Reply != 19 || m.IsCheck != 0 || m.ReDate.Ticks == 0) {
			t.Fatal("GetModel repaired ownership/filtered content or used list projection", m)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPBBSReplyGetModelDBNullAndProviderDomains(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  []driver.Value
		bad  bool
	}{
		{"DBNull", make([]driver.Value, 13), false},
		{"malformed-number", func() []driver.Value { v := replyGetModelTestRow(); v[0] = "0201"; return v }(), true},
		{"Int32-overflow", func() []driver.Value { v := replyGetModelTestRow(); v[10] = int64(math.MaxInt32) + 1; return v }(), true},
		{"Int16-overflow", func() []driver.Value { v := replyGetModelTestRow(); v[9] = int64(math.MinInt16) - 1; return v }(), true},
		{"nonminute-date", func() []driver.Value { v := replyGetModelTestRow(); v[7] = "2026-11-02 12:00:01"; return v }(), true},
		{"invalid-utf8", func() []driver.Value { v := replyGetModelTestRow(); v[6] = []byte{0xff}; return v }(), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery(regexp.QuoteMeta(replyModelQuery)).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(replyModelColumns).AddRow(tc.row...)).RowsWillBeClosed()
			b := &WAPBBSReplyBLL{dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{CommandDB: db}}, ctx: context.Background()}
			m, err := b.GetModel(1)
			if tc.bad {
				if m != nil || !errors.Is(err, ErrWAPBBSReplyStoragePending) {
					t.Fatal("unproved provider mapping became success", m, err)
				}
			} else if err != nil || m == nil || m.ID != 0 || m.HangBiaoShi != 0 || m.DevID == nil || len(m.DevID) != 0 || m.Content == nil || len(m.Content) != 0 || m.ReDate.Ticks != 0 {
				t.Fatal("DBNull text/optional numeric constructor semantics changed", m, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPBBSReplyGetModelSavedPoolAndDatasetFailurePrecedence(t *testing.T) {
	owner, mock := userVisitWriteTestConnection(t)
	decoy, unused := userVisitReadTestConnection(t)
	owner.Users.DB = decoy.CommandDB
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if resolves == 1 {
			return owner, nil
		}
		return decoy, nil
	}}
	b, err := r.NewBBSReplyBLL(context.Background(), legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewBBSReplyBLL(context.Background(), legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("dataset completes before model conversion")
	bad := replyGetModelTestRow()
	bad[0] = "not an integer"
	rows := sqlmock.NewRows(replyModelColumns).AddRow(bad...).AddRow(replyGetModelTestRow()...).RowError(1, stop)
	mock.ExpectQuery(regexp.QuoteMeta(replyModelQuery)).WithArgs(int64(201)).WillReturnRows(rows).RowsWillBeClosed()
	if m, err := b.GetModel(201); m != nil || err != stop || resolves != 2 {
		t.Fatal("mapping preempted dataset error or BLL refreshed owner", m, err, resolves)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := unused.ExpectationsWereMet(); err != nil {
		t.Fatal("saved reply pool fell back to Users.DB", err)
	}
}

type replyCommandProbeConn struct {
	t     *testing.T
	query func(context.Context, string, []driver.NamedValue) (driver.Rows, error)
	exec  func(context.Context, string, []driver.NamedValue) (driver.Result, error)
}

func (p *replyCommandProbeConn) Prepare(string) (driver.Stmt, error) {
	p.t.Fatal("reply test forbids Prepare")
	return nil, nil
}
func (p *replyCommandProbeConn) Begin() (driver.Tx, error) {
	p.t.Fatal("reply test forbids added transaction")
	return nil, nil
}
func (*replyCommandProbeConn) Close() error { return nil }
func (p *replyCommandProbeConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if p.query == nil {
		p.t.Fatal("unexpected reply metadata/query", q)
	}
	return p.query(ctx, q, args)
}
func (p *replyCommandProbeConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if p.exec == nil {
		p.t.Fatal("unexpected reply write", q)
	}
	return p.exec(ctx, q, args)
}

type replyCommandProbeRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func (r *replyCommandProbeRows) Columns() []string { return r.columns }
func (*replyCommandProbeRows) Close() error        { return nil }
func (r *replyCommandProbeRows) Next(dest []driver.Value) error {
	if r.index == len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.index])
	r.index++
	return nil
}

func assertReplyCommandTimeout(t *testing.T, ctx context.Context) {
	t.Helper()
	deadline, found := ctx.Deadline()
	left := time.Until(deadline)
	if !found || left < 118*time.Second || left > 120*time.Second {
		t.Fatal("original CommandTimeout120 missing or installed at wrong boundary", found, left)
	}
}

func TestWAPBBSReplyGetModelOpenThen120SecondsAndMissingOwner(t *testing.T) {
	opens, queries := 0, 0
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, found := ctx.Deadline(); found {
			t.Fatal("GetModel CommandTimeout preceded Connection.Open")
		}
		return &replyCommandProbeConn{t: t, query: func(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
			queries++
			assertReplyCommandTimeout(t, ctx)
			if q != replyModelQuery || len(args) != 1 || args[0].Value != int64(math.MaxInt64) {
				t.Fatal("raw id parameter/query changed", q, args)
			}
			return &replyCommandProbeRows{columns: replyModelColumns}, nil
		}}, nil
	})
	b := &WAPBBSReplyBLL{dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{CommandDB: pool}}, ctx: context.Background()}
	if m, err := b.GetModel(math.MaxInt64); err != nil || m != nil || opens != 1 || queries != 1 {
		t.Fatal(m, err, opens, queries)
	}
	for _, b := range []*WAPBBSReplyBLL{nil, {}} {
		if _, err := b.GetModel(1); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	for _, c := range []*WAPBLLConnection{nil, {}, {Users: Users{DB: pool}}} {
		b := &WAPBBSReplyBLL{dal: &wapBBSReplyDAL{connection: c}, ctx: context.Background()}
		if _, err := b.GetModel(1); !errors.Is(err, ErrWAPBBSReplyModelPending) || opens != 1 {
			t.Fatal("missing saved CommandDB fell back", err, opens)
		}
	}
}
