package repository

import (
	"context"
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

func bbsUpdateTestPlan(t *testing.T, model *auth.WAPBBSModel) bbsUpdatePlan {
	t.Helper()
	values, err := snapshotWAPBBSUpdate(model)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planWAPBBSUpdate(values)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestWAPBBSUpdateOriginal32ParametersAndOnlyIDPredicate(t *testing.T) {
	m := bbsAddTestModel(t)
	m.ID = 101
	m.ClassName = legacy.TextFromString("not a stored Update column")
	plan := bbsUpdateTestPlan(t, m)
	names := strings.Split("id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,ischeck,isVote,whylock,sendMoney,hasMoney,isdown,smalltype,viewtype,viewmoney,HangBiaoShi,freeMoney,freeLeftMoney,freeRule", ",")
	assignments := make([]string, 31)
	for i, name := range names[1:] {
		assignments[i] = "`" + name + "`=?"
	}
	wantQuery := "UPDATE `wap_bbs` SET " + strings.Join(assignments, ",") + " WHERE `id`=?"
	want := []any{int64(1), int64(2), "title'\x00\u4e2d", "author", "3", "content\u4e2d", int64(7), int64(8), "2026-11-02 12:01:00", int64(10), int64(11), int64(12), "2026-11-02 12:00:00.007", int64(14), int64(15), int64(16), int64(17), int64(18), int64(19), int64(20), "why", int64(22), int64(23), int64(24), int64(25), int64(27), int64(28), int64(26), int64(29), int64(30), "rule", int64(101)}
	if !reflect.DeepEqual(bbsUpdateNames, names) || strings.Count(plan.query, "?") != 32 || plan.query != wantQuery || !reflect.DeepEqual(plan.args, want) || strings.Contains(plan.query, "MakerID") || strings.Contains(plan.query, "classname") {
		t.Fatal(plan.query, plan.args)
	}
}

func TestWAPBBSUpdateNullProviderWidthsAndTypes(t *testing.T) {
	m := bbsAddTestModel(t)
	m.BookTitle, m.BookAuthor, m.BookPub, m.BookContent, m.WhyLock, m.FreeRule = nil, nil, nil, nil, nil, nil
	plan := bbsUpdateTestPlan(t, m)
	for _, i := range []int{2, 3, 4, 5, 20, 30} {
		if plan.args[i] != nil {
			t.Fatal("DbHelper null Value stopped becoming DBNull", i, plan.args[i])
		}
	}
	for _, change := range []func(*auth.WAPBBSModel){
		func(m *auth.WAPBBSModel) { m.BookTitle = legacy.TextFromString(strings.Repeat("x", 201)) },
		func(m *auth.WAPBBSModel) { m.BookAuthor = legacy.TextFromString(strings.Repeat("x", 51)) },
		func(m *auth.WAPBBSModel) { m.BookPub = legacy.TextFromString(strings.Repeat("x", 51)) },
		func(m *auth.WAPBBSModel) { m.BookContent = legacy.Text{0xd800} },
		func(m *auth.WAPBBSModel) { m.BookGood = math.MaxInt32 + 1 },
		func(m *auth.WAPBBSModel) { m.BookTop = math.MinInt32 - 1 },
		func(m *auth.WAPBBSModel) { m.ReShow = math.MaxInt32 + 1 },
		func(m *auth.WAPBBSModel) { m.IsVote = math.MaxInt32 + 1 },
		func(m *auth.WAPBBSModel) { m.SendMoney = math.MaxInt32 + 1 },
		func(m *auth.WAPBBSModel) { m.HasMoney = math.MaxInt32 + 1 },
		func(m *auth.WAPBBSModel) { m.HangBiaoShi = math.MaxInt32 + 1 },
		func(m *auth.WAPBBSModel) { m.IsLock = math.MaxInt16 + 1 },
		func(m *auth.WAPBBSModel) { m.IsCheck = math.MinInt16 - 1 },
		func(m *auth.WAPBBSModel) { m.IsDown = math.MaxInt16 + 1 },
		func(m *auth.WAPBBSModel) { m.ViewType = math.MaxInt16 + 1 },
		func(m *auth.WAPBBSModel) { m.BookDate = legacy.CLRDateTimeValue{} },
	} {
		m := bbsAddTestModel(t)
		change(m)
		values, _ := snapshotWAPBBSUpdate(m)
		if _, err := planWAPBBSUpdate(values); !errors.Is(err, ErrWAPBBSUpdateStoragePending) {
			t.Fatal("unsupported native Update domain became success", err)
		}
	}
	for _, i := range []int{0, 3, 9} {
		values, _ := snapshotWAPBBSUpdate(bbsAddTestModel(t))
		values[i] = struct{}{}
		if _, err := planWAPBBSUpdate(values); !errors.Is(err, ErrWAPBBSUpdateStoragePending) {
			t.Fatal("original parameter type lost", i, err)
		}
	}
	m = bbsAddTestModel(t)
	m.ID, m.UserID, m.BookClassID, m.BookRe, m.BookClick, m.SysID, m.Suport, m.Oppose, m.Topic, m.SmallType, m.ViewMoney, m.FreeMoney, m.FreeLeftMoney = math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64
	m.BookTitle = legacy.TextFromString(strings.Repeat("\U0001f600", 100))
	_ = bbsUpdateTestPlan(t, m)
}

func TestWAPBBSUpdateDateTimeAndStoredMinuteRounding(t *testing.T) {
	for _, tc := range []struct {
		nano int
		want string
	}{{997000000, "2026-11-02 12:00:00"}, {998000000, "2026-11-02 12:00:00"}, {999000000, "2026-11-02 12:01:00"}} {
		m := bbsAddTestModel(t)
		m.BookDate = bbsAddTestDate(t, 2026, 11, 2, 12, 0, 29, tc.nano)
		plan := bbsUpdateTestPlan(t, m)
		if plan.args[8] != tc.want || plan.args[12] != "2026-11-02 12:00:00.007" {
			t.Fatal(tc, plan.args[8], plan.args[12])
		}
	}
}

func expectBBSUpdateGuard(t *testing.T, mock sqlmock.Sqlmock, bytes int64) {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_bbs_xinuhan_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", bytes+1024))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_bbs`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_bbs", ddl))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`wap_bbs` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func TestWAPBBSUpdateSavedPoolVoidAndNoIdentity(t *testing.T) {
	for _, failure := range []error{nil, errors.New("controlled later Update error")} {
		connection, mock := userVisitWriteTestConnection(t)
		decoy, unused := userVisitReadTestConnection(t)
		connection.Users.DB = decoy.CommandDB
		connection.userVisitWriteFoundRows = false
		m := bbsAddTestModel(t)
		plan := bbsUpdateTestPlan(t, m)
		expectBBSUpdateGuard(t, mock, plan.packetBytes)
		args := make([]driver.Value, len(plan.args))
		for i, a := range plan.args {
			args[i] = a
		}
		exec := mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...)
		if failure == nil {
			exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("void Update must not read RowsAffected/LastInsertId")))
		} else {
			exec.WillReturnError(failure)
		}
		bll := &WAPBBSListBLL{dal: &wapBBSListDAL{connection: connection}, ctx: context.Background()}
		if err := bll.Update(m); !errors.Is(err, failure) {
			t.Fatal(err, failure)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		if err := unused.ExpectationsWereMet(); err != nil {
			t.Fatal("Update refreshed or fell back to a different BLL pool", err)
		}
	}
}

func TestWAPBBSUpdateModelSnapshotAndOpenPrecedence(t *testing.T) {
	for _, b := range []*WAPBBSListBLL{nil, {}} {
		if err := b.Update(bbsAddTestModel(t)); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	m := bbsAddTestModel(t)
	m.ID = 101
	values, _ := snapshotWAPBBSUpdate(m)
	m.ID, m.BookTitle = 999, legacy.TextFromString("later replacement")
	plan, err := planWAPBBSUpdate(values)
	if err != nil || plan.args[31] != int64(101) || plan.args[2] != "title'\x00\u4e2d" {
		t.Fatal("parameter assignments became late model reads", plan, err)
	}
	openFailure := errors.New("original Connection.Open failure")
	opens := 0
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, deadline := ctx.Deadline(); deadline {
			t.Fatal("CommandTimeout120 installed before Open")
		}
		return nil, openFailure
	})
	b := &WAPBBSListBLL{dal: &wapBBSListDAL{connection: &WAPBLLConnection{CommandDB: pool}}, ctx: context.Background()}
	if err := b.Update(nil); !errors.Is(err, legacy.ErrCLRNullString) || opens != 0 {
		t.Fatal("nil model field access no longer precedes Open", err, opens)
	}
	m.BookDate = bbsAddTestDate(t, 1600, time.January, 1, 0, 0, 0, 0)
	if err := b.Update(m); !errors.Is(err, openFailure) || opens != 1 {
		t.Fatal("provider conversion preempted original Open", err, opens)
	}
}
