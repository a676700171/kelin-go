package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPChargeMoneyNativePlanRawIntegerAndCommentBoundaries(t *testing.T) {
	for _, c := range []struct {
		price string
		query string
		args  []any
	}{
		{"8", "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"8", "1000", "7"}},
		{" +0008 ", "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"+0008", "1000", "7"}},
		{" -1", "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"-1", "1000", "7"}},
		{"8\x00", "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"8", "1000", "7"}},
		{"\x008", "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"8", "1000", "7"}},
		{"\x00-1", "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"-1", "1000", "7"}},
		{"-1", "UPDATE `user` SET `money`=`money`", nil},
		{"-\x001", "UPDATE `user` SET `money`=`money`", nil},
		{"-1\x00", "UPDATE `user` SET `money`=`money`", nil},
		{"-0", "UPDATE `user` SET `money`=`money`", nil},
		{"-1\r\n", "UPDATE `user` SET `money`=`money` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"1000", "7"}},
		{"-1\x00\r\n", "UPDATE `user` SET `money`=`money` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"1000", "7"}},
	} {
		t.Run(c.price, func(t *testing.T) {
			source := legacy.TextFromString("update [user] set money=money-" + c.price + " where siteid=1000 and userid=7")
			plan, err := planWAPVisitWrite(source)
			if err != nil || plan.table != "user" || plan.insert || !plan.chargeMoney || plan.query != c.query || !reflect.DeepEqual(plan.args, c.args) {
				t.Fatal("charge SQL was normalized into different arithmetic/WHERE", plan, err)
			}
		})
	}
}

func TestWAPChargeMoneyNativePlanUnprovedExpressionsRemainPending(t *testing.T) {
	for _, source := range []string{
		"update [user] set money=money-8 where userid=7",
		"update [user] set money=money-8",
		"update [user] set money=money-8 where siteid=1000 and userid=7;SELECT 1",
		"update [user] set money=money-'8' where siteid=1000 and userid=7",
		"update [user] set money=money-NULL where siteid=1000 and userid=7",
		"update [user] set money=money-1e2 where siteid=1000 and userid=7",
		"update [user] set money=money-1.5 where siteid=1000 and userid=7",
		"update [user] set money=money-9223372036854775808 where siteid=1000 and userid=7",
		"update [user] set money=money-8\x001 where siteid=1000 and userid=7",
		"update [user] set money=money-8\x00+1 where siteid=1000 and userid=7",
		"update [user] set money=money-8\x00-1 where siteid=1000 and userid=7",
		"update [user] set money=money-8 where siteid=1000 and userid=7\x00+1",
		"update [user] set money=money-8 /*other*/ where siteid=1000 and userid=7",
	} {
		if _, err := planWAPVisitWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("unproved SQL expression became invented SQL/CLR outcome", source, err)
		}
	}
}

// Controlled driver outcomes isolate the saved provider, guards and exception
// mapping. Actual row arithmetic/atomicity needs the separate MySQL gate.
func TestWAPChargeMoneyNativeSavedProviderCountAndOverflow(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	source := legacy.TextFromString("update [user] set money=money-8 where siteid=1000 and userid=7")
	plan, err := planWAPVisitWrite(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []int64{0, 1, 2, 2147483647} {
		expectUserVisitWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("8", "1000", "7").WillReturnResult(driver.RowsAffected(count))
		if got, err := bll.UpdateSQL(context.Background(), source); err != nil || got != count {
			t.Fatal("saved charge BLL collapsed matched count/Int32 widening", got, count, err)
		}
	}
	cause := &mysql.MySQLError{Number: 1264, Message: "Out of range value for column 'money' at row 1"}
	expectUserVisitWriteGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WillReturnError(cause)
	_, err = bll.UpdateSQL(context.Background(), source)
	var overflow *WAPChargeMoneyWriteOverflow
	if !errors.As(err, &overflow) || overflow.CLRType() != "System.Data.SqlClient.SqlException" || overflow.SQLNumber() != 8115 || !errors.Is(err, cause) {
		t.Fatal("native money overflow lost original error number/cause", err)
	}
}

func TestWAPChargeMoneyNativeGuardBeforeDML(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(
		sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).AddRow("NO_ENGINE_SUBSTITUTION", "+08:00", 1, "2026-10-31 12:00:00", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	if _, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString("update [user] set money=money--1 where siteid=1000 and userid=7")); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("comment-elided WHERE bypassed native strict/DDL/trigger guards", err)
	}
}
