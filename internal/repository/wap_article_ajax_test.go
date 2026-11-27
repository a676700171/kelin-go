package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func articleAjaxMockGuard(m sqlmock.Sqlmock, write bool) {
	m.ExpectQuery(regexp.QuoteMeta(articleAjaxSession)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE"))
	m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_book`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_book", articleAjaxDDL))
	if !write {
		return
	}
	m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grant"}).AddRow("GRANT SELECT ON *.* TO `actor`@`host`").AddRow("GRANT SELECT, UPDATE, TRIGGER ON `owned`.`wap_book` TO `actor`@`host`"))
	m.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(0))
	m.ExpectQuery("SELECT \\(SELECT COUNT\\(\\*\\) FROM information_schema.TRIGGERS").WithArgs("owned", "wap_book", "owned", "wap_book", "owned", "wap_book").WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(0))
}

func TestWAPArticleAjaxSavedPoolFullModelAndIncrement(t *testing.T) {
	x := legacy.TextFromString
	db, m, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if instance.String() != "saved" {
			t.Fatal(instance)
		}
		return &WAPBLLConnection{CommandDB: db}, nil
	}}
	b, e := r.NewArticleAjaxBLL(x("saved"))
	if e != nil {
		t.Fatal(e)
	}
	articleAjaxMockGuard(m, false)
	columns := strings.Split("id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,sysid,ischeck,xi,nu,han,book_file,book_fileINFO,makerid,book_img,keywords,descriptions", ",")
	values := []driver.Value{int64(7), int64(1000), int64(8), "T", nil, nil, "C", int64(2), int64(3), nil, int64(0), int64(0), int64(9), int64(0), int64(0), nil, nil, int64(42), nil, nil, nil}
	m.ExpectQuery(regexp.QuoteMeta(articleAjaxSelect)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows(columns).AddRow(values...))
	book, e := b.GetModel(context.Background(), 7)
	if e != nil || book.Xi != 9 || book.MakerID.String() != "42" || book.Title.String() != "T" || resolves != 1 || db.Stats().InUse != 0 {
		t.Fatal(book, e, resolves)
	}
	articleAjaxMockGuard(m, true)
	m.ExpectExec(regexp.QuoteMeta(articleAjaxUpdate)).WithArgs(int64(1000), int64(7)).WillReturnResult(sqlmock.NewResult(0, 0))
	if e := b.IncrementGood(context.Background(), x("1000"), x("+0007")); e != nil || db.Stats().InUse != 0 {
		t.Fatal(e)
	}
	if e := m.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}

func TestWAPArticleAjaxGuardRejectsUnwitnessedDDL(t *testing.T) {
	if !articleAjaxDDLProven(strings.Replace(articleAjaxDDL, ") ENGINE=InnoDB", ") ENGINE=InnoDB AUTO_INCREMENT=100", 1)) || articleAjaxDDLProven(strings.Replace(articleAjaxDDL, "`xi` bigint NOT NULL", "`xi` bigint unsigned NOT NULL", 1)) {
		t.Fatal("article full DDL guard changed")
	}
	db, m, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	b := &WAPArticleAjaxBLL{connection: &WAPBLLConnection{CommandDB: db}}
	m.ExpectQuery(regexp.QuoteMeta(articleAjaxSession)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE"))
	m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_book`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_book", strings.Replace(articleAjaxDDL, "`xi` bigint NOT NULL", "`xi` bigint unsigned NOT NULL", 1)))
	if e := b.IncrementGood(context.Background(), legacy.TextFromString("1000"), legacy.TextFromString("7")); !errors.Is(e, auth.ErrWAPArticleAjaxPending) {
		t.Fatal(e)
	}
	if e := m.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}
