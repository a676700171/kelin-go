package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeAdminLoginLogSetsRequiredRuntimeTimestamp(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	query := "INSERT INTO wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip,oper_time) VALUES (?,?,?,2,'登录WEB后台成功!',?,CURRENT_TIMESTAMP(3))"
	mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(int64(7), int64(72), "owner", "127.0.0.1").WillReturnResult(sqlmock.NewResult(1, 1))
	if err := (Users{DB: db, Timeout: 5 * time.Second}).RecordAdminLogin(context.Background(), 7, 72, "owner", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
