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

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const groupBuyUpdate = "update [user] set RMB=RMB-5,sessiontimeout=101,endtime='2100/2/28 23:59:59'   where siteid=1000 and userid=23"
const groupBuyOrder = "insert into [chinabank_wap_order](siteid,userid,orderid,amount,cardno,cardpwd,frpid,code,codeinfo,banktype)values('1000',23,'20261104030506-23',-5,'','','','1','\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b',-2)"

func expectGroupBuyUserGuard(t *testing.T, mock sqlmock.Sqlmock, mode, clock string, invalid int64) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).AddRow(mode, "+08:00", 1, clock, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	if mode != "STRICT_TRANS_TABLES" && mode != "STRICT_ALL_TABLES,NO_BACKSLASH_ESCAPES" {
		return
	}
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", strings.TrimRight(string(raw), "\r\n")))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	expectPurchaseRMBGuard(mock, invalid)
}

func groupBuyPlan(t *testing.T, source string) userVisitWritePlan {
	t.Helper()
	p, err := planWAPToGroupBuyWrite(legacy.TextFromString(source))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func groupBuyArgs(plan userVisitWritePlan) []driver.Value {
	args := make([]driver.Value, len(plan.args))
	for i, value := range plan.args {
		args[i] = value
	}
	return args
}

func TestWAPToGroupBuyStorageCompoundUpdateAndDateDomain(t *testing.T) {
	p := groupBuyPlan(t, groupBuyUpdate)
	want := []any{"5", "5", "101", "2100-02-28 23:59:59", "1000", "23"}
	if p.table != "user" || p.insert || !reflect.DeepEqual(p.args, want) || !strings.HasSuffix(p.query, "WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))") || !strings.Contains(p.query, "`SessionTimeout`=CAST(? AS DECIMAL(38,0)),`endTime`=CAST(? AS DATETIME)") {
		t.Fatal("original three assignments/compound predicate lost", p)
	}
	if _, err := planWAPBookViewPurchaseWrite(legacy.TextFromString(groupBuyUpdate)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("membership silently widened forum purchase", err)
	}
	for _, date := range []string{"1753/1/1 0:00:00", "2079/6/7 0:00:00", "9999/12/31 23:59:59", "2000/2/29 12:01:02"} {
		groupBuyPlan(t, strings.Replace(groupBuyUpdate, "2100/2/28 23:59:59", date, 1))
	}
	for _, date := range []string{"0001/1/1 0:00:00", "1752/12/31 23:59:59", "1900/2/29 0:00:00", "2100/02/28 23:59:59", "2100/2/28 23:59:59.123"} {
		_, err := planWAPToGroupBuyWrite(legacy.TextFromString(strings.Replace(groupBuyUpdate, "2100/2/28 23:59:59", date, 1)))
		if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproven native date became an assignment", date, err)
		}
	}
	raw := strings.Replace(groupBuyUpdate, "RMB-5", "RMB-+0005", 1)
	raw = strings.Replace(raw, "siteid=1000", "siteid=+001000", 1)
	if got := groupBuyPlan(t, raw).args; got[0] != "+0005" || got[4] != "+001000" {
		t.Fatal("SQL numeric literal bytes lost", got)
	}
}

func TestWAPToGroupBuyStorageCommentAndUnsupportedSQL(t *testing.T) {
	for _, tail := range []string{"-5,sessiontimeout=101,endtime='unclosed", "-5\x00where userid=23"} {
		p := groupBuyPlan(t, "update [user] set RMB=RMB-"+tail)
		if p.query != "UPDATE `user` SET `RMB`=`RMB`" || len(p.args) != 0 || p.insert {
			t.Fatal("negative raw price did not comment out all assignments/predicates", p)
		}
	}
	for _, source := range []string{
		strings.Replace(groupBuyUpdate, "where siteid=1000 and userid=23", "where userid=23", 1),
		strings.Replace(groupBuyUpdate, " and userid=23", " or userid=23", 1),
		strings.Replace(groupBuyUpdate, "sessiontimeout", "managerlvl", 1),
		strings.Replace(groupBuyUpdate, "RMB-5", "RMB-1.5", 1),
		strings.Replace(groupBuyUpdate, "RMB-5", "RMB-9223372036854775808", 1),
		strings.Replace(groupBuyUpdate, " and userid=23", "", 1),
		groupBuyUpdate + ";delete from [user]", "update [user] set RMB=RMB--5\nwhere userid=23",
	} {
		if _, err := planWAPToGroupBuyWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproven SQL no longer pending", source, err)
		}
	}
}

func TestWAPToGroupBuyStorageOriginalOrderAndDefaults(t *testing.T) {
	p := groupBuyPlan(t, groupBuyOrder)
	want := []any{"1000", "23", "20261104030506-23", "-5", "", "", "", "1", "\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b", "-2"}
	if !p.insert || p.table != "chinabank_wap_order" || !reflect.DeepEqual(p.args, want) || !strings.Contains(p.query, visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")) || strings.Contains(p.query, "HangBiaoShi") {
		t.Fatal("original ten values/server clock/nullable default lost", p)
	}
	for _, source := range []string{
		strings.Replace(groupBuyOrder, ",-5,", ",--5,", 1),
		strings.Replace(groupBuyOrder, ",-5,", ",-922337203685478,", 1),
		strings.Replace(groupBuyOrder, "20261104030506-23", strings.Repeat("x", 51), 1),
	} {
		if _, err := planWAPToGroupBuyWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproved failed INSERT identity admitted", err)
		}
	}
}

func TestWAPToGroupBuyStorageSavedBLLIndependentCommandsAndCounts(t *testing.T) {
	a, mockA := userVisitWriteTestConnection(t)
	b, mockB := userVisitWriteTestConnection(t)
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		if name.String() == "A" {
			return a, nil
		}
		return b, nil
	}}
	bllA, err := runtime.NewUserBLL(legacy.TextFromString("A"))
	if err != nil {
		t.Fatal(err)
	}
	bllB, err := runtime.NewUserBLL(legacy.TextFromString("B"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved provider refreshed"); return nil, nil }
	u, o := groupBuyPlan(t, groupBuyUpdate), groupBuyPlan(t, groupBuyOrder)
	for _, count := range []int64{0, 1, 2, math.MaxInt32} {
		expectGroupBuyUserGuard(t, mockA, "STRICT_TRANS_TABLES", "2100-01-01 12:00:00", 0)
		mockA.ExpectExec(regexp.QuoteMeta(u.query)).WithArgs(groupBuyArgs(u)...).WillReturnResult(driver.RowsAffected(count))
		if got, err := bllA.UpdateSQLToGroupBuyCandidate(context.Background(), legacy.TextFromString(groupBuyUpdate)); err != nil || got != count {
			t.Fatal("saved UPDATE count/clock domain", got, err)
		}
		// Even a zero-row UPDATE does not skip the independently issued INSERT.
		expectWAPBookViewPurchaseOrderGuard(t, mockB, "2100-01-01 12:00:00")
		mockB.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1))
		mockB.ExpectExec(regexp.QuoteMeta(o.query)).WithArgs(groupBuyArgs(o)...).WillReturnResult(driver.RowsAffected(1))
		if got, err := bllB.UpdateSQLToGroupBuyCandidate(context.Background(), legacy.TextFromString(groupBuyOrder)); err != nil || got != 1 {
			t.Fatal("independent order receiver/result", got, err)
		}
	}
	if err := mockA.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := mockB.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPToGroupBuyStorageSecondFailureKeepsFirstCommand(t *testing.T) {
	c, mock := userVisitWriteTestConnection(t)
	b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
	u, o := groupBuyPlan(t, groupBuyUpdate), groupBuyPlan(t, groupBuyOrder)
	expectGroupBuyUserGuard(t, mock, "STRICT_ALL_TABLES,NO_BACKSLASH_ESCAPES", "2100-01-01 12:00:00", 0)
	mock.ExpectExec(regexp.QuoteMeta(u.query)).WithArgs(groupBuyArgs(u)...).WillReturnResult(driver.RowsAffected(1))
	if count, err := b.UpdateSQLToGroupBuyCandidate(context.Background(), legacy.TextFromString(groupBuyUpdate)); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	expectWAPBookViewPurchaseOrderGuard(t, mock, "2100-01-01 12:00:00")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1))
	cause := &mysql.MySQLError{Number: 1406, Message: "controlled failed order INSERT"}
	mock.ExpectExec(regexp.QuoteMeta(o.query)).WithArgs(groupBuyArgs(o)...).WillReturnError(cause)
	_, err := b.UpdateSQLToGroupBuyCandidate(context.Background(), legacy.TextFromString(groupBuyOrder))
	var pending *WAPBookViewPurchaseInsertIdentityPending
	if !errors.As(err, &pending) || pending.Table != "chinabank_wap_order" || !errors.Is(err, cause) {
		t.Fatal("unproved order allocator failure hidden", err)
	}
	// No BEGIN/COMMIT/ROLLBACK, compensation or identity query is expected.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPToGroupBuyStorageGuardsAndNativeFailures(t *testing.T) {
	for _, profile := range []string{"mode", "stored-money", "identity", "money-overflow", "native", "count-error", "count-overflow"} {
		t.Run(profile, func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			source := groupBuyUpdate
			var cause error = errors.New("native command failure")
			if profile == "identity" {
				source = groupBuyOrder
				expectWAPBookViewPurchaseOrderGuard(t, mock, "2100-01-01 12:00:00")
				mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(2, 1))
			} else {
				mode, invalid := "STRICT_TRANS_TABLES", int64(0)
				if profile == "mode" {
					mode = "NO_BACKSLASH_ESCAPES"
				}
				if profile == "stored-money" {
					invalid = 1
				}
				expectGroupBuyUserGuard(t, mock, mode, "2100-01-01 12:00:00", invalid)
				if profile != "mode" && profile != "stored-money" {
					p := groupBuyPlan(t, source)
					e := mock.ExpectExec(regexp.QuoteMeta(p.query)).WithArgs(groupBuyArgs(p)...)
					switch profile {
					case "money-overflow":
						cause = &mysql.MySQLError{Number: 1264, Message: "Out of range value for column 'RMB'"}
						e.WillReturnError(cause)
					case "count-error":
						e.WillReturnResult(sqlmock.NewErrorResult(cause))
					case "count-overflow":
						e.WillReturnResult(driver.RowsAffected(math.MaxInt32 + 1))
					default:
						e.WillReturnError(cause)
					}
				}
			}
			_, err := c.executeWAPToGroupBuyCandidate(context.Background(), legacy.TextFromString(source))
			if profile == "mode" || profile == "stored-money" || profile == "identity" || profile == "count-overflow" {
				if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal(err)
				}
			} else if !errors.Is(err, cause) {
				t.Fatal("native cause lost", err)
			}
			if profile == "money-overflow" {
				var overflow *WAPBookViewPurchaseRMBOverflow
				if !errors.As(err, &overflow) || overflow.SQLNumber() != 8115 {
					t.Fatal(err)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPToGroupBuyStorageOpenAndSavedNullBoundaries(t *testing.T) {
	for _, b := range []*WAPUserBLL{nil, {}, {dal: &wapUserDAL{}}} {
		_, err := b.UpdateSQLToGroupBuyCandidate(context.Background(), nil)
		if b != nil && b.dal != nil {
			if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal(err)
			}
		} else if !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	c, mock := userVisitWriteTestConnection(t)
	var empty *WAPUserVisitEmptyCommand
	if _, err := c.executeWAPToGroupBuyCandidate(context.Background(), nil); !errors.As(err, &empty) {
		t.Fatal(err)
	}
	c.userVisitWriteFoundRows = false
	if _, err := c.executeWAPToGroupBuyCandidate(context.Background(), legacy.TextFromString(groupBuyUpdate)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	userVisitReadDriverOnce.Do(func() { sql.Register("wap-user-visit-test-fail-open", userVisitReadFailOpenDriver{}) })
	db, err := sql.Open("wap-user-visit-test-fail-open", "controlled")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := (&WAPBLLConnection{CommandDB: db}).executeWAPToGroupBuyCandidate(context.Background(), nil); err == nil || errors.As(err, &empty) || errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("Open must precede SQL interpretation", err)
	}
}
