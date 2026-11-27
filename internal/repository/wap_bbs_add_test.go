package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func bbsAddTestDate(t *testing.T, year int, month time.Month, day, hour, minute, second, nano int) legacy.CLRDateTimeValue {
	t.Helper()
	v, err := legacy.CLRBusinessDateTime(time.Date(year, month, day, hour, minute, second, nano, legacy.Shanghai()), 2)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func bbsAddTestModel(t *testing.T) *auth.WAPBBSModel {
	t.Helper()
	text := legacy.TextFromString
	return &auth.WAPBBSModel{UserID: 1, BookClassID: 2, BookTitle: text("title'\x00\u4e2d"), BookAuthor: text("author"), BookPub: text("3"), BookContent: text("content\u4e2d"), BookRe: 7, BookClick: 8, BookDate: bbsAddTestDate(t, 2026, 11, 2, 12, 0, 29, 999000000), BookGood: 10, BookTop: 11, SysID: 12, ReDate: bbsAddTestDate(t, 2026, 11, 2, 12, 0, 0, 5000000), ReShow: 14, Suport: 15, Oppose: 16, Topic: 17, IsLock: 18, IsCheck: 19, IsVote: 20, WhyLock: text("why"), SendMoney: 22, HasMoney: 23, IsDown: 24, SmallType: 25, HangBiaoShi: 26, ViewType: 27, ViewMoney: 28, FreeMoney: 29, FreeLeftMoney: 30, FreeRule: text("rule")}
}

func TestWAPBBSAddOriginal31ParameterPlan(t *testing.T) {
	m := bbsAddTestModel(t)
	plan, err := planWAPBBSAdd(m)
	if err != nil {
		t.Fatal(err)
	}
	wantNames := strings.Split("userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,ischeck,isVote,whylock,sendMoney,hasMoney,isdown,smalltype,HangBiaoShi,viewtype,viewmoney,freeMoney,freeLeftMoney,freeRule", ",")
	if !reflect.DeepEqual(bbsAddNames, wantNames) || len(plan.args) != 31 || strings.Count(plan.query, "?") != 31 {
		t.Fatal("original DAL parameter count/order changed", plan.query)
	}
	columns := make([]string, 31)
	for i, name := range wantNames {
		columns[i] = "`" + name + "`"
	}
	wantQuery := "INSERT INTO `wap_bbs` (" + strings.Join(columns, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", 31), ",") + ")"
	want := []any{int64(1), int64(2), "title'\x00\u4e2d", "author", "3", "content\u4e2d", int64(7), int64(8), "2026-11-02 12:01:00", int64(10), int64(11), int64(12), "2026-11-02 12:00:00.007", int64(14), int64(15), int64(16), int64(17), int64(18), int64(19), int64(20), "why", int64(22), int64(23), int64(24), int64(25), int64(26), int64(27), int64(28), int64(29), int64(30), "rule"}
	if plan.query != wantQuery || !reflect.DeepEqual(plan.args, want) {
		t.Fatalf("plan=%s\nargs=%#v", plan.query, plan.args)
	}
	if strings.Contains(plan.query, "MakerID") || strings.Contains(plan.query, "`id`") {
		t.Fatal("original omitted columns were inserted")
	}
}

func TestWAPBBSAddUTF16LengthsNullsAndIntegerWidths(t *testing.T) {
	m := bbsAddTestModel(t)
	m.BookTitle, m.BookAuthor, m.BookPub, m.BookContent, m.WhyLock, m.FreeRule = nil, nil, nil, nil, nil, nil
	plan, err := planWAPBBSAdd(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{2, 3, 4, 5, 20, 30} {
		if plan.args[i] != nil {
			t.Fatal("NULL string became empty", i, plan.args[i])
		}
	}
	m = bbsAddTestModel(t)
	m.BookTitle = legacy.TextFromString(strings.Repeat("\U0001f600", 100))
	if _, err := planWAPBBSAdd(m); err != nil {
		t.Fatal("UTF16 boundary valid title rejected", err)
	}
	for _, c := range []struct {
		name   string
		change func(*auth.WAPBBSModel)
	}{
		{"title length", func(m *auth.WAPBBSModel) { m.BookTitle = legacy.TextFromString(strings.Repeat("x", 201)) }},
		{"author length", func(m *auth.WAPBBSModel) { m.BookAuthor = legacy.TextFromString(strings.Repeat("x", 51)) }},
		{"publisher length", func(m *auth.WAPBBSModel) { m.BookPub = legacy.TextFromString(strings.Repeat("x", 51)) }},
		{"content bound", func(m *auth.WAPBBSModel) {
			m.BookContent = legacy.TextFromString(strings.Repeat("x", replyContentUTF16Limit+1))
		}},
		{"unpaired surrogate", func(m *auth.WAPBBSModel) { m.BookTitle = legacy.Text{0xd800} }},
		{"book good int", func(m *auth.WAPBBSModel) { m.BookGood = math.MaxInt32 + 1 }},
		{"book top int", func(m *auth.WAPBBSModel) { m.BookTop = math.MinInt32 - 1 }},
		{"reshow int", func(m *auth.WAPBBSModel) { m.ReShow = math.MaxInt32 + 1 }},
		{"vote int", func(m *auth.WAPBBSModel) { m.IsVote = math.MaxInt32 + 1 }},
		{"send int", func(m *auth.WAPBBSModel) { m.SendMoney = math.MaxInt32 + 1 }},
		{"has int", func(m *auth.WAPBBSModel) { m.HasMoney = math.MaxInt32 + 1 }},
		{"marker int", func(m *auth.WAPBBSModel) { m.HangBiaoShi = math.MaxInt32 + 1 }},
		{"lock short", func(m *auth.WAPBBSModel) { m.IsLock = math.MaxInt16 + 1 }},
		{"check short", func(m *auth.WAPBBSModel) { m.IsCheck = math.MinInt16 - 1 }},
		{"down short", func(m *auth.WAPBBSModel) { m.IsDown = math.MaxInt16 + 1 }},
		{"view storage short", func(m *auth.WAPBBSModel) { m.ViewType = math.MaxInt16 + 1 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := bbsAddTestModel(t)
			c.change(m)
			if _, err := planWAPBBSAdd(m); !errors.Is(err, ErrWAPBBSAddStoragePending) {
				t.Fatal("unproved failed INSERT domain accepted", err)
			}
		})
	}
	m = bbsAddTestModel(t)
	m.BookRe, m.BookClick, m.SysID, m.Suport, m.Oppose, m.Topic, m.SmallType, m.ViewMoney, m.FreeMoney, m.FreeLeftMoney = math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64
	if _, err := planWAPBBSAdd(m); err != nil {
		t.Fatal("original BIGINT values narrowed", err)
	}
}

func TestWAPBBSAddDateProviderAndStoredColumnKinds(t *testing.T) {
	for _, c := range []struct {
		nano int
		want string
	}{{1000000, ".000"}, {2000000, ".003"}, {5000000, ".007"}, {9000000, ".010"}} {
		v := bbsAddTestDate(t, 2026, 11, 2, 12, 0, 0, c.nano)
		got, err := bbsAddDateTime(v, false)
		if err != nil || got != "2026-11-02 12:00:00"+c.want {
			t.Fatal("original DATETIME 300Hz changed", got, err)
		}
	}
	for _, c := range []struct {
		second, nano int
		want         string
	}{{29, 997000000, "2026-11-02 12:00:00"}, {29, 999000000, "2026-11-02 12:01:00"}, {59, 999000000, "2026-11-02 12:01:00"}} {
		got, err := bbsAddDateTime(bbsAddTestDate(t, 2026, 11, 2, 12, 0, c.second, c.nano), true)
		if err != nil || got != c.want {
			t.Fatal("original SMALLDATETIME minute rounding changed", got, err)
		}
	}
	for _, c := range []struct {
		name  string
		date  legacy.CLRDateTimeValue
		small bool
	}{
		{"datetime before1753", bbsAddTestDate(t, 1752, 12, 31, 0, 0, 0, 0), false},
		{"small before1900", bbsAddTestDate(t, 1899, 12, 31, 23, 59, 59, 0), true},
		{"small beyond2079", bbsAddTestDate(t, 2079, 6, 7, 0, 0, 0, 0), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := bbsAddDateTime(c.date, c.small); err == nil {
				t.Fatal("unproved original date error accepted")
			}
		})
	}
}

const bbsAddSessionGuardSQL = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.auto_increment_increment,@@session.auto_increment_offset,@@session.max_allowed_packet"

func expectBBSAddGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_bbs_xinuhan_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0")).WillReturnResult(driver.RowsAffected(0))
	mock.ExpectQuery(regexp.QuoteMeta(bbsAddSessionGuardSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "db", "role", "increment", "offset", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 1, 1, 67108864))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_bbs`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_bbs", string(raw)))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grants"}).AddRow("GRANT INSERT, TRIGGER ON `kelin`.`wap_bbs` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbs' AND TABLE_TYPE='BASE TABLE'")).WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(21))
}

func TestWAPBBSAddAdmissionUsesCapturedOwnerPlanAndNoTransaction(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	c.Users.DB = decoy.CommandDB
	b := &WAPBBSListBLL{ctx: context.Background(), dal: &wapBBSListDAL{connection: c}}
	m := bbsAddTestModel(t)
	plan, err := planWAPBBSAdd(m)
	if err != nil {
		t.Fatal(err)
	}
	expectBBSAddGuard(t, mock)
	args := make([]driver.Value, len(plan.args))
	for i, v := range plan.args {
		args[i] = v
	}
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(driver.RowsAffected(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(21))
	admissions := 0
	id, err := b.AddAdmitted(m, func(ctx context.Context, owner *WAPBLLConnection, held *sql.Conn, model *auth.WAPBBSModel) error {
		admissions++
		if owner != c || held == nil || model != m || ctx.Err() != nil {
			t.Fatal("admission owner/model replaced")
		}
		model.BookTitle = legacy.TextFromString("mutated after prepared plan")
		c.CommandDB = decoy.CommandDB
		return nil
	})
	if err != nil || id != 21 || admissions != 1 {
		t.Fatal(id, err, admissions)
	}
	// sqlmock has no Begin/Commit/Rollback expectation: any added transaction,
	// pool replacement, command replay or affected==1 rule fails this test.
}

func TestWAPBBSAddAdmissionSingleSharedPoolDoesNotLeaseTwice(t *testing.T) {
	c, mock := userVisitWriteTestConnection(t)
	c.CommandDB.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	b := &WAPBBSListBLL{ctx: ctx, dal: &wapBBSListDAL{connection: c}}
	main := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
	m := bbsAddTestModel(t)
	plan, err := planWAPBBSAdd(m)
	if err != nil {
		t.Fatal(err)
	}
	expectBBSAddGuard(t, mock)
	expectUserVisitWriteGuard(t, mock)
	args := make([]driver.Value, len(plan.args))
	for i, value := range plan.args {
		args[i] = value
	}
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(driver.RowsAffected(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(21))
	id, err := b.AddAdmitted(m, func(ctx context.Context, owner *WAPBLLConnection, held *sql.Conn, model *auth.WAPBBSModel) error {
		return main.CheckBookAddRewardProfileOn(ctx, owner, held)
	})
	if err != nil || id != 21 || ctx.Err() != nil {
		t.Fatal("shared pool admission waited for a second lease", id, err, ctx.Err())
	}
}

func TestWAPBBSAddMissingAdmissionAndReachedErrorsNeverReplay(t *testing.T) {
	for _, stage := range []string{"missing", "reject", "insert", "identity"} {
		t.Run(stage, func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			b := &WAPBBSListBLL{ctx: context.Background(), dal: &wapBBSListDAL{connection: c}}
			m := bbsAddTestModel(t)
			plan, err := planWAPBBSAdd(m)
			if err != nil {
				t.Fatal(err)
			}
			expectBBSAddGuard(t, mock)
			cause := errors.New("controlled admitted boundary")
			var admit WAPBBSAddAdmission
			if stage != "missing" {
				admit = func(context.Context, *WAPBLLConnection, *sql.Conn, *auth.WAPBBSModel) error {
					if stage == "reject" {
						return cause
					}
					return nil
				}
			}
			if stage == "insert" || stage == "identity" {
				exec := mock.ExpectExec(regexp.QuoteMeta(plan.query))
				if stage == "insert" {
					exec.WillReturnError(cause)
				} else {
					exec.WillReturnResult(driver.RowsAffected(1))
					mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnError(cause)
				}
			}
			id, err := b.AddAdmitted(m, admit)
			if id != 0 || stage == "missing" && !errors.Is(err, ErrWAPBBSAddStoragePending) || stage != "missing" && err != cause {
				t.Fatal("admission/write failure changed", id, err)
			}
		})
	}
	for _, b := range []*WAPBBSListBLL{nil, {}, {ctx: context.Background(), dal: &wapBBSListDAL{}}} {
		if _, err := b.AddAdmitted(bbsAddTestModel(t), nil); err == nil {
			t.Fatal("missing saved BLL/DAL/pool accepted")
		}
	}
}

func TestWAPBBSAddInvalidModelNeverReachesGuardAdmissionOrInsert(t *testing.T) {
	for _, nilModel := range []bool{true, false} {
		name := "invalid"
		if nilModel {
			name = "null"
		}
		t.Run(name, func(t *testing.T) {
			c, _ := userVisitReadTestConnection(t)
			b := &WAPBBSListBLL{ctx: context.Background(), dal: &wapBBSListDAL{connection: c}}
			m := bbsAddTestModel(t)
			if nilModel {
				m = nil
			} else {
				m.ViewType = math.MaxInt16 + 1
			}
			admissions := 0
			_, err := b.AddAdmitted(m, func(context.Context, *WAPBLLConnection, *sql.Conn, *auth.WAPBBSModel) error { admissions++; return nil })
			if err == nil || admissions != 0 {
				t.Fatal("unproved model crossed admission", err, admissions)
			}
		})
	}
}
