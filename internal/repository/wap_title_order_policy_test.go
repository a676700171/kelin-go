package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPTitleSourceOrderNewPolicyAndServerBinding(t *testing.T) {
	for _, p := range []TitleOrderPolicy{TitleExactEngineOrder, 2, 255} {
		if p.permitsEqualSourceKeys() {
			t.Fatal("zero or unknown policy admitted tied keys")
		}
	}
	if !TitleSourceKeyOrder.permitsEqualSourceKeys() {
		t.Fatal("explicit source-key contract rejected equal keys")
	}
	main, err := os.ReadFile(filepath.Join("..", "..", "cmd", "server", "main.go"))
	if err != nil || strings.Count(string(main), "TitleOrderPolicy: repository.TitleSourceKeyOrder") != 1 {
		t.Fatal("server must explicitly select the source-key contract", err)
	}
}

func TestWAPTitleSourceOrderNewInsideAndCutoffRetainRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := sqlmock.NewRowsWithColumnDefinition(
		sqlmock.NewColumn("id").OfType("BIGINT", int64(0)),
		sqlmock.NewColumn("__title_order_0").OfType("BIGINT", int64(0)))
	rows.AddRow(61, 9).AddRow(58, 3).AddRow(70, 3).AddRow(55, 3)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`book_re` AS `__title_order_0` FROM `wap_bbs` WHERE `userid`=? ORDER BY `book_re` DESC LIMIT ?")).WithArgs(int64(1000), int64(4)).WillReturnRows(rows)
	mock.ExpectRollback()
	c := WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second, TitleOrderPolicy: TitleSourceKeyOrder}}
	d, err := c.QueryTitle(context.Background(), legacy.TextFromString("select top 3 id from wap_bbs where userid=1000 order by book_re desc"))
	if err != nil || d == nil || len(d.Tables) != 1 || len(d.Tables[0]) != 3 {
		t.Fatal("source TOP count or inside/cutoff tie admission differs", err)
	}
	for i, want := range []string{"61", "58", "70"} {
		if len(d.Tables[0][i]) != 1 || d.Tables[0][i]["id"].String() != want {
			t.Fatal("rows reordered, extra witness returned, or hidden key leaked")
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPTitleSourceOrderNewTOPOneEqualAndNullKeys(t *testing.T) {
	for _, key := range []any{int64(3), nil} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)), sqlmock.NewColumn("__title_order_0").OfType("BIGINT", int64(0)))
		rows.AddRow(70, key).AddRow(58, key)
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`book_re` AS `__title_order_0` FROM `wap_bbs` WHERE `userid`=? ORDER BY `book_re` DESC LIMIT ?")).WithArgs(int64(1000), int64(2)).WillReturnRows(rows)
		mock.ExpectRollback()
		r := WAPTitleQueries{DB: db, Timeout: time.Second, OrderPolicy: TitleSourceKeyOrder}
		d, err := r.Query(context.Background(), legacy.TextFromString("select top 1 id from wap_bbs where userid=1000 order by book_re desc"))
		if err != nil || d == nil || len(d.Tables[0]) != 1 || d.Tables[0][0]["id"].String() != "70" {
			t.Fatal("TOP1 tie/null replaced the database winner", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
}

func TestWAPTitleSourceOrderNewUnorderedAndUnprovenTypesRejected(t *testing.T) {
	for _, typ := range []string{"", "VARCHAR", "FLOAT"} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		query := "select top 2 id from wap_bbs where userid=1000"
		statement := "SELECT `id` FROM `wap_bbs` WHERE `userid`=? LIMIT ?"
		rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)))
		if typ == "" {
			rows.AddRow(70).AddRow(58)
		} else {
			query += " order by book_re desc"
			statement = "SELECT `id`,`book_re` AS `__title_order_0` FROM `wap_bbs` WHERE `userid`=? ORDER BY `book_re` DESC LIMIT ?"
			rows = sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)), sqlmock.NewColumn("__title_order_0").OfType(typ, "3"))
			rows.AddRow(70, "3").AddRow(58, "3")
		}
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(statement)).WithArgs(int64(1000), int64(3)).WillReturnRows(rows)
		mock.ExpectRollback()
		r := WAPTitleQueries{DB: db, Timeout: time.Second, OrderPolicy: TitleSourceKeyOrder}
		d, err := r.Query(context.Background(), legacy.TextFromString(query))
		if d != nil || !errors.Is(err, auth.ErrWAPTitlePending) {
			t.Fatal("source-key policy broadened unproven sorting", typ, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
}

func TestWAPTitleSourceOrderNewStrictAndUnknownRemainPending(t *testing.T) {
	for _, p := range []TitleOrderPolicy{TitleExactEngineOrder, 255} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)), sqlmock.NewColumn("__title_order_0").OfType("BIGINT", int64(0)))
		rows.AddRow(70, 3).AddRow(58, 3)
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`book_re` AS `__title_order_0` FROM `wap_bbs` WHERE `userid`=? ORDER BY `book_re` DESC LIMIT ?")).WithArgs(int64(1000), int64(2)).WillReturnRows(rows)
		mock.ExpectRollback()
		r := WAPTitleQueries{DB: db, Timeout: time.Second, OrderPolicy: p}
		d, err := r.Query(context.Background(), legacy.TextFromString("select top 1 id from wap_bbs where userid=1000 order by book_re desc"))
		if d != nil || !errors.Is(err, errTitleOrderPending) {
			t.Fatal("strict/unknown policy was silently upgraded", p, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
}

func TestWAPTitleSourceOrderNewSQLErrorRetainsBoundary(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`book_re` AS `__title_order_0` FROM `wap_bbs` WHERE `userid`=? ORDER BY `book_re` DESC LIMIT ?")).WithArgs(int64(1000), int64(2)).WillReturnError(&mysql.MySQLError{Number: 1054})
	mock.ExpectRollback()
	r := WAPTitleQueries{DB: db, Timeout: time.Second, OrderPolicy: TitleSourceKeyOrder}
	d, err := r.Query(context.Background(), legacy.TextFromString("select top 1 id from wap_bbs where userid=1000 order by book_re desc"))
	var sqlError *TitleSQLError
	if d != nil || !errors.As(err, &sqlError) || sqlError.Number != 207 {
		t.Fatal("source-key policy swallowed the original SQL error", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
