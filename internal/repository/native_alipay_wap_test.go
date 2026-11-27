package repository

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeAlipayWAPOriginalOrderRead(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// The apostrophe remains a bind value and cannot become an SQL predicate.
	id := "fixture' OR '1'='1"
	mock.ExpectQuery(regexp.QuoteMeta(nativeAlipayWAPOrderSelect + " FOR UPDATE")).WithArgs(id).WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "userid", "bankType", "orderID", "Amount", "leftmoney", "opera_nickname", "ip", "FrpID", "Code", "cardNO"}).AddRow(1, 1000, 23, 1, id, "1.2300", "3.1415", nil, nil, "ShopAlipay_web", "0", nil))
	row, err := nativeAlipayWAPReadOrder(context.Background(), conn, id, true)
	if err != nil || row == nil || row.Amount != "1.2300" || row.LeftMoney != "3.1415" || row.UserID != 23 || row.BankType != 1 || row.TradeNo != "" {
		t.Fatal("original order projection changed", row, err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAlipayWAPDuplicateOrderFailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	rows := sqlmock.NewRows([]string{"id", "siteid", "userid", "bankType", "orderID", "Amount", "leftmoney", "opera_nickname", "ip", "FrpID", "Code", "cardNO"})
	rows.AddRow(1, 1000, 23, 1, "fixture", "1.00", "0", "fixture", "127.0.0.1", "ShopAlipay_web", "0", "").AddRow(2, 1000, 23, 1, "fixture", "1.00", "0", "fixture", "127.0.0.1", "ShopAlipay_web", "0", "")
	mock.ExpectQuery(regexp.QuoteMeta(nativeAlipayWAPOrderSelect)).WithArgs("fixture").WillReturnRows(rows)
	if row, err := nativeAlipayWAPReadOrder(context.Background(), conn, "fixture", false); err == nil || row != nil {
		t.Fatal("ambiguous existing order admitted")
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAlipayWAPOlderSchemaCannotDropWEBFields(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mock.ExpectQuery("SHOW CREATE TABLE").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("chinabank_wap_order", wapBookViewPurchaseOrderMappedDDL))
	columns := sqlmock.NewRows([]string{"COLUMN_NAME"})
	for _, name := range []string{"id", "siteid", "userid", "orderID", "Amount", "cardNO", "cardPwd", "FrpID", "Code", "CodeInfo", "bankType"} {
		columns.AddRow(name)
	}
	mock.ExpectQuery("SELECT COLUMN_NAME FROM information_schema.COLUMNS").WillReturnRows(columns)
	err = (NativeAlipayWAPRepository{}).guard(context.Background(), conn, "INSERT")
	if err == nil || !strings.Contains(err.Error(), "leftmoney missing") {
		t.Fatal("older purchase schema faked WEB compatibility", err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
