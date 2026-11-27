package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPCodeWEBMySQLStatementAndDataset(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	text := legacy.TextFromString
	w := &auth.WAPWMLContext{SiteID: text(" +01000\t")}
	original := "select htmlcontent from [wap3_ModelFunc] where id = +0001\t and siteid= +01000\t"
	translated := "select htmlcontent from `wap3_ModelFunc` where id = +0001\t and siteid= +01000\t"
	for _, row := range []*sqlmock.Rows{sqlmock.NewRows([]string{"htmlcontent"}).AddRow("<$2>&first").AddRow("ignored"), sqlmock.NewRows([]string{"htmlcontent"}).AddRow(nil), sqlmock.NewRows([]string{"htmlcontent"})} {
		mock.ExpectQuery(translated).WillReturnRows(row)
		data, err := c.QueryCodeWEB(context.Background(), text(original))
		if err != nil || data == nil || len(data.Tables) != 1 {
			t.Fatal("dataset adapter failed", data, err)
		}
		got, err := auth.GetWAPCodeWEB(text(" +0001\t"), w, func(sql legacy.Text) (*auth.WAPTitleDataset, error) {
			if sql.String() != original {
				t.Fatal("SQL parameterized, normalized or parsed as CLR integer", sql)
			}
			return data, nil
		})
		if err != nil || got == nil {
			t.Fatal("DBNull/no row must become non-null empty string", got, err)
		}
	}
	mock.ExpectQuery(translated).WillReturnError(&mysql.MySQLError{Number: 1146})
	if _, err := c.QueryCodeWEB(context.Background(), text(original)); !errors.Is(err, auth.ErrWAPToWMLPending) {
		t.Fatal("missing original table became business success", err)
	}
	fill := errors.New("bounded second-row read failure")
	mock.ExpectQuery(translated).WillReturnRows(sqlmock.NewRows([]string{"htmlcontent"}).AddRow("first is not a successful result yet").AddRow("second").RowError(1, fill))
	if data, err := c.QueryCodeWEB(context.Background(), text(original)); data != nil || !errors.Is(err, fill) {
		t.Fatal("partial Fill failure leaked the first row as success", data, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPCodeWEBOpenFailurePrecedesSQLTranslation(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	c := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	_, openError := db.Conn(context.Background())
	_, err = c.QueryCodeWEB(context.Background(), legacy.TextFromString("select htmlcontent from [wap3_ModelFunc] where id = and siteid="))
	if openError == nil || err == nil || openError.Error() != err.Error() {
		t.Fatal("malformed SQL was evaluated before opening the original connection", openError, err)
	}
}
