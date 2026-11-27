package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func replyUpdateTestPlan(t *testing.T, m *auth.WAPBBSReplyModel) bbsUpdatePlan {
	t.Helper()
	values, err := snapshotWAPBBSReplyUpdate(m)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planWAPBBSReplyUpdate(values)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestWAPBBSReplyUpdateOriginal11SlotsAndIDOnly(t *testing.T) {
	m := replyTypedModel()
	m.ID, m.BookTop, m.IsCheck, m.IsDown, m.Reply = 201, 1, 77, 88, 99
	plan := replyUpdateTestPlan(t, m)
	names := strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi", ",")
	sets := make([]string, 10)
	for i, name := range names[1:] {
		sets[i] = "`" + name + "`=?"
	}
	want := []any{"1000", int64(42), "nick", int64(7), int64(101), "reply", "2024-02-29 12:35:00", int64(3), int64(1), int64(2), int64(201)}
	if !reflect.DeepEqual(replyUpdateNames, names) || plan.query != "UPDATE `wap_bbsre` SET "+strings.Join(sets, ",")+" WHERE `id`=?" || strings.Count(plan.query, "?") != 11 || !reflect.DeepEqual(plan.args, want) || strings.Contains(plan.query, "isCheck") || strings.Contains(plan.query, "isdown") || strings.Contains(plan.query, "`reply`") {
		t.Fatal("full model eleven-slot projection or id predicate changed", plan)
	}
}

func TestWAPBBSReplyUpdateNullWidthsIntegerAndDateDomains(t *testing.T) {
	m := replyTypedModel()
	m.DevID, m.Nickname, m.Content = nil, nil, nil
	p := replyUpdateTestPlan(t, m)
	for _, i := range []int{0, 2, 5} {
		if p.args[i] != nil {
			t.Fatal("null original parameter must become DBNull", i, p.args[i])
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*auth.WAPBBSReplyModel)
	}{
		{"devid-width", func(m *auth.WAPBBSReplyModel) { m.DevID = legacy.TextFromString(strings.Repeat("x", 256)) }},
		{"nick-width", func(m *auth.WAPBBSReplyModel) { m.Nickname = legacy.TextFromString(strings.Repeat("x", 101)) }},
		{"content-width", func(m *auth.WAPBBSReplyModel) {
			m.Content = legacy.TextFromString(strings.Repeat("x", replyContentUTF16Limit+1))
		}},
		{"unpaired-high", func(m *auth.WAPBBSReplyModel) { m.Content = legacy.Text{0xd800} }},
		{"unpaired-low", func(m *auth.WAPBBSReplyModel) { m.Nickname = legacy.Text{0xdc00} }},
		{"money-overflow", func(m *auth.WAPBBSReplyModel) { m.MyGetMoney = math.MaxInt32 + 1 }},
		{"hang-underflow", func(m *auth.WAPBBSReplyModel) { m.HangBiaoShi = math.MinInt32 - 1 }},
		{"top-overflow", func(m *auth.WAPBBSReplyModel) { m.BookTop = math.MaxInt16 + 1 }},
		{"top-underflow", func(m *auth.WAPBBSReplyModel) { m.BookTop = math.MinInt16 - 1 }},
		{"zero-date", func(m *auth.WAPBBSReplyModel) { m.ReDate = legacy.CLRDateTimeValue{} }},
		{"date-native-range", func(m *auth.WAPBBSReplyModel) { m.ReDate = bbsAddTestDate(t, 2100, time.January, 1, 0, 0, 0, 0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := replyTypedModel()
			tc.change(m)
			values, _ := snapshotWAPBBSReplyUpdate(m)
			if _, err := planWAPBBSReplyUpdate(values); !errors.Is(err, ErrWAPBBSReplyUpdatePending) {
				t.Fatal("unproved provider/native domain became success", err)
			}
		})
	}
	for _, i := range []int{0, 1, 7, 10} {
		values, _ := snapshotWAPBBSReplyUpdate(replyTypedModel())
		values[i] = struct{}{}
		if _, err := planWAPBBSReplyUpdate(values); !errors.Is(err, ErrWAPBBSReplyUpdatePending) {
			t.Fatal("slot provider type lost", i, err)
		}
	}
	if _, err := planWAPBBSReplyUpdate(nil); !errors.Is(err, ErrWAPBBSReplyUpdatePending) {
		t.Fatal("eleven-slot arity lost", err)
	}
	m = replyTypedModel()
	m.ID, m.UserID, m.ClassID, m.BookID = math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64
	m.DevID, m.Nickname = legacy.TextFromString(strings.Repeat("x", 255)), legacy.TextFromString(strings.Repeat("\U0001f600", 50))
	m.Content = legacy.Text{}
	m.MyGetMoney, m.HangBiaoShi, m.BookTop = math.MinInt32, math.MaxInt32, math.MinInt16
	_ = replyUpdateTestPlan(t, m)
}

func TestWAPBBSReplyUpdateDateMinuteRounding(t *testing.T) {
	for _, tc := range []struct {
		nano int
		want string
	}{{997000000, "2026-11-02 12:00:00"}, {998000000, "2026-11-02 12:00:00"}, {999000000, "2026-11-02 12:01:00"}} {
		m := replyTypedModel()
		m.ReDate = bbsAddTestDate(t, 2026, time.November, 2, 12, 0, 29, tc.nano)
		if got := replyUpdateTestPlan(t, m).args[6]; got != tc.want {
			t.Fatal("original DATETIME provider then SMALLDATETIME rounding changed", tc, got)
		}
	}
}

func expectReplyUpdateGuard(mock sqlmock.Sqlmock, packet int64) {
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", packet+1024))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_bbsre`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_bbsre", replyAddMappedDDL))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`wap_bbsre` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbsre'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func TestWAPBBSReplyUpdateSavedPoolVoidAndErrors(t *testing.T) {
	for _, stop := range []error{nil, errors.New("controlled original later Update error")} {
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
		m := replyTypedModel()
		plan := replyUpdateTestPlan(t, m)
		expectReplyUpdateGuard(mock, plan.packetBytes)
		args := make([]driver.Value, len(plan.args))
		for i, value := range plan.args {
			args[i] = value
		}
		exec := mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...)
		if stop == nil {
			exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("void Update must not read affected rows/identity")))
		} else {
			exec.WillReturnError(stop)
		}
		if err := b.Update(m); !errors.Is(err, stop) || resolves != 2 {
			t.Fatal("void/error/saved pool changed", err, resolves)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		if err := unused.ExpectationsWereMet(); err != nil {
			t.Fatal("Update refreshed reply static or used Users.DB", err)
		}
	}
}

func TestWAPBBSReplyUpdateSnapshotBeforeOpenConversionAfterAndTimeout(t *testing.T) {
	m := replyTypedModel()
	m.ID = 201
	want := replyUpdateTestPlan(t, m)
	opens, queries, execs := 0, 0, 0
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, found := ctx.Deadline(); found {
			t.Fatal("Update installed CommandTimeout before Open")
		}
		m.ID, m.Content = 999, legacy.TextFromString("later replacement")
		return &replyCommandProbeConn{t: t, query: func(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
			queries++
			assertReplyCommandTimeout(t, ctx)
			switch q {
			case bbsUpdateSessionSQL:
				return &replyCommandProbeRows{columns: strings.Split("mode,zone,auto,client,connection,results,catalog,roles,packet", ","), values: [][]driver.Value{{"STRICT_ALL_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", want.packetBytes + 1024}}}, nil
			case "SHOW CREATE TABLE `wap_bbsre`":
				return &replyCommandProbeRows{columns: []string{"Table", "Create Table"}, values: [][]driver.Value{{"wap_bbsre", replyAddMappedDDL}}}, nil
			case "SHOW GRANTS":
				return &replyCommandProbeRows{columns: []string{"Grants"}, values: [][]driver.Value{{"GRANT TRIGGER ON `kelin`.`wap_bbsre` TO `fixture`@`localhost`"}}}, nil
			case "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbsre'":
				return &replyCommandProbeRows{columns: []string{"COUNT(*)"}, values: [][]driver.Value{{int64(0)}}}, nil
			}
			t.Fatal("unexpected Update query/allocator", q)
			return nil, nil
		}, exec: func(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
			execs++
			assertReplyCommandTimeout(t, ctx)
			actual := make([]any, len(args))
			for i, value := range args {
				actual[i] = value.Value
			}
			if q != want.query || !reflect.DeepEqual(actual, want.args) {
				t.Fatal("model fields were read after Open", q, actual, want.args)
			}
			return sqlmock.NewErrorResult(errors.New("do not inspect result")), nil
		}}, nil
	})
	b := &WAPBBSReplyBLL{dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{CommandDB: pool}}, ctx: context.Background()}
	if err := b.Update(nil); !errors.Is(err, legacy.ErrCLRNullString) || opens != 0 {
		t.Fatal("nil model no longer fails before Open", err, opens)
	}
	if err := b.Update(m); err != nil || opens != 1 || queries != 4 || execs != 1 {
		t.Fatal(err, opens, queries, execs)
	}
	stop := errors.New("original Connection.Open failure")
	failPool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		if _, found := ctx.Deadline(); found {
			t.Fatal("provider timeout preceded failed Open")
		}
		return nil, stop
	})
	b.dal.connection.CommandDB = failPool
	m.Content, m.ReDate = legacy.Text{0xd800}, legacy.CLRDateTimeValue{}
	if err := b.Update(m); err != stop {
		t.Fatal("provider conversion preempted original failed Open", err)
	}
	for _, b := range []*WAPBBSReplyBLL{nil, {}} {
		if err := b.Update(replyTypedModel()); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	for _, c := range []*WAPBLLConnection{nil, {}, {Users: Users{DB: pool}}} {
		b := &WAPBBSReplyBLL{dal: &wapBBSReplyDAL{connection: c}, ctx: context.Background()}
		if err := b.Update(replyTypedModel()); !errors.Is(err, ErrWAPBBSReplyUpdatePending) || opens != 1 {
			t.Fatal("missing saved Update pool fell back", err, opens)
		}
	}
}
