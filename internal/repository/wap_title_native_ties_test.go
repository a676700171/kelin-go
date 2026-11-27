package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestTitleLocalNativeTiesRetainDatabaseOrderAndLimit(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)), sqlmock.NewColumn("__title_order_0").OfType("BIGINT", int64(0)))
	rows.AddRow(61, 10).AddRow(58, 10).AddRow(70, 10)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`book_click` AS `__title_order_0` FROM `wap_book` WHERE `userid`=? ORDER BY `book_click` DESC LIMIT ?")).WithArgs(int64(1000), int64(3)).WillReturnRows(rows)
	mock.ExpectRollback()
	c := WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second, NativeTitleTieOrder: true}}
	data, err := c.QueryTitle(context.Background(), legacy.TextFromString("select top 2 id from wap_book where userid=1000 order by book_click desc"))
	if err != nil || len(data.Tables[0]) != 2 || data.Tables[0][0]["id"].String() != "61" || data.Tables[0][1]["id"].String() != "58" {
		t.Fatal(data, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
