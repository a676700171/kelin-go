package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/legacy"
)

func expectWAPBBSXiNuHanGuard(t *testing.T, mock sqlmock.Sqlmock, trigger bool) {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_bbs_xinuhan_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_TRANS_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	mock.ExpectQuery("SHOW CREATE TABLE `wap_bbs`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_bbs", string(raw)))
	grant := "GRANT SELECT, UPDATE ON `kelin`.`wap_bbs` TO `fixture`@`localhost`"
	if trigger {
		grant = "GRANT SELECT, UPDATE, TRIGGER ON `kelin`.`wap_bbs` TO `fixture`@`localhost`"
	}
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant)).RowsWillBeClosed()
	if trigger {
		mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	}
}

func TestWAPBBSXiNuHanSavedProviderAndAffectedZeroSuccess(t *testing.T) {
	// Mock tests prove adapter ownership/ordering, not native CLIENT_FOUND_ROWS.
	first, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, later, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	calls := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		calls++
		if calls == 1 {
			return &WAPBLLConnection{CommandDB: first, userVisitWriteFoundRows: true}, nil
		}
		return &WAPBLLConnection{CommandDB: second, userVisitWriteFoundRows: true}, nil
	}}
	b, err := r.NewBBSListBLL(context.Background(), legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewBBSListBLL(context.Background(), legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	for _, input := range []struct {
		typ, query string
	}{
		{"0", "UPDATE `wap_bbs` SET `book_click`=`book_click` + 1  WHERE `userid`=? AND `id`=?"},
		{"1", "UPDATE `wap_bbs` SET `suport`=`suport` + 1  WHERE `userid`=? AND `id`=?"},
		{"2", "UPDATE `wap_bbs` SET `oppose`=`oppose` + 1  WHERE `userid`=? AND `id`=?"},
		{"+1", "UPDATE `wap_bbs` SET `book_re`=`book_re` + 1  WHERE `userid`=? AND `id`=?"},
		{"-1", "UPDATE `wap_bbs` SET `book_re`=`book_re` - 1  WHERE `userid`=? AND `id`=?"},
	} {
		expectWAPBBSXiNuHanGuard(t, mock, true)
		mock.ExpectExec(input.query).WithArgs(int64(1000), int64(101)).WillReturnResult(sqlmock.NewResult(0, 0))
		if err := b.UpdateXiNuHan(legacy.TextFromString(" +01000 "), legacy.TextFromString("00101"), legacy.TextFromString(input.typ)); err != nil {
			t.Fatal("original void method must accept affected zero", input.typ, err)
		}
	}
	if calls != 2 || b.dal.instance.String() != "saved" || r.LastBBSListInstance().String() != "later" {
		t.Fatal("XiNuHan replaced its retained BLL/DAL/provider")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := later.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBBSXiNuHanConversionSyntaxAndReadinessOrder(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	b := &WAPBBSListBLL{ctx: context.Background(), dal: &wapBBSListDAL{connection: &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}}}
	for _, input := range []struct {
		site, id, typ string
		kind          string
	}{
		{"bad", "101", "0", "System.FormatException"},
		{"bad", "101", "3", "System.FormatException"},
		{"9223372036854775808", "bad", "0", "System.OverflowException"},
	} {
		err := b.UpdateXiNuHan(legacy.TextFromString(input.site), legacy.TextFromString(input.id), legacy.TextFromString(input.typ))
		if typ, inner, number := wapBBSXiNuHanException(err); typ != input.kind || inner != typ || number != nil {
			t.Fatal("parameter conversion was hidden by SQL syntax/readiness", err)
		}
	}
	mock.ExpectExec("UPDATE `wap_bbs` SET  WHERE `userid`=? AND `id`=?").WithArgs(nil, int64(101)).WillReturnError(&mysql.MySQLError{Number: 1064})
	if _, _, number := wapBBSXiNuHanException(b.UpdateXiNuHan(nil, legacy.TextFromString("101"), nil)); number == nil || *number != 156 {
		t.Fatal("unknown type/null site must retain original SQL156")
	}
	expectWAPBBSXiNuHanGuard(t, mock, false)
	if err := b.UpdateXiNuHan(legacy.TextFromString("1000"), legacy.TextFromString("101"), legacy.TextFromString("0")); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("missing effective trigger visibility falsely admitted a write", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBBSXiNuHanOpenPrecedesParameterConversion(t *testing.T) {
	db, err := sql.Open("mysql", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	b := &WAPBBSListBLL{ctx: context.Background(), dal: &wapBBSListDAL{connection: &WAPBLLConnection{CommandDB: db}}}
	if err := b.UpdateXiNuHan(legacy.TextFromString("bad"), legacy.TextFromString("bad"), legacy.TextFromString("3")); err == nil || err.Error() != "sql: database is closed" {
		t.Fatal("saved Open must precede conversion and invalid-type SQL", err)
	}
	var absent *WAPBBSListBLL
	if err := absent.UpdateXiNuHan(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil original BLL receiver changed", err)
	}
}
