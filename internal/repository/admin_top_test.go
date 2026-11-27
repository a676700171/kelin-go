package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestActiveSystemMessageTitlesPreservesDatabaseOrderAndDBNull(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT msg_title FROM sys_wap_message WHERE valid_date>=NOW()")).
		WillReturnRows(sqlmock.NewRows([]string{"msg_title"}).AddRow("公告一").AddRow(nil).AddRow("公告二"))
	titles, err := (Users{DB: db, Timeout: time.Second}).ActiveSystemMessageTitles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(titles) != 3 || titles[0] != "公告一" || titles[1] != "" || titles[2] != "公告二" {
		t.Fatalf("titles=%q", titles)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
