package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestVisiteCountByUsernameAndOnlineCount(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	columns := []string{"startcount", "vid", "vtoday", "vyestaday", "vtotal", "vstarttime", "vdate", "vtotal1", "vip", "vmonth", "vnowmonth", "vpremonth", "vyear", "vnowyear", "vweek", "vweeknum", "vuser", "vpass", "vemail", "vtitle", "vurl", "vcontent", "vbanzhu", "vregtime", "HangBiaoShi"}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT " + visiteCountColumns + " FROM vcount WHERE vuser=? LIMIT 1")).
		WithArgs("wap").WillReturnRows(sqlmock.NewRows(columns).AddRow(
		"1", "207", "2", "3", "748", "2009-12-27 22:16:00", "2012-10-14 00:00:00", "81",
		"192.0.2.11", "10", "2", "13", "2012", "17", "2", "42", "wap", "kelink.com",
		"mail@example.test", "我的网站", "http://kelink.com", "简介", "超级管理员", "2011-05-01 00:00:00", nil))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(fid) FROM fcount WHERE fuserid=?")).WithArgs(int64(1000)).
		WillReturnRows(sqlmock.NewRows([]string{"COUNT(fid)"}).AddRow(3))
	repo := Users{DB: db, Timeout: time.Second}
	model, err := repo.VisiteCountByUsername(context.Background(), "wap")
	if err != nil {
		t.Fatal(err)
	}
	if model == nil || model.VID != 207 || model.VTotal != 748 || model.VTitle != "我的网站" ||
		!model.VRegTime.Equal(time.Date(2011, 5, 1, 0, 0, 0, 0, legacy.Shanghai())) || model.HangBiaoShi != 0 {
		t.Fatalf("model=%+v", model)
	}
	online, err := repo.VisiteOnlineCount(context.Background(), 1000)
	if err != nil || online != 3 {
		t.Fatalf("online=%d err=%v", online, err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
