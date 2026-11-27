package repository

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestUnchangedVisitDoesNotInsertDuplicateOrOverwriteFlags(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Users{DB: db, Timeout: time.Second}
	now := time.Date(2026, 10, 29, 16, 0, 0, 0, legacy.Shanghai())
	mock.ExpectQuery(regexp.QuoteMeta("SELECT 1 FROM fcount WHERE fip=? AND fuserid=? AND userid=? LIMIT 1")).WithArgs("127.0.0.1", int64(1000), int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"1"}).AddRow(1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE fcount SET userid=?,nickname=?,classid=0,classname=?,ftime=? WHERE fip=? AND fuserid=? AND userid=?")).WithArgs(int64(1000), "admin", "进入后台管理!", now, "127.0.0.1", int64(1000), int64(1000)).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip) VALUES (?,?,?,1,?,?)")).WithArgs(int64(1000), int64(1000), "admin", "进入后台管理!", "127.0.0.1").WillReturnResult(sqlmock.NewResult(1, 1))
	if err := r.RecordMobileAdminVisit(context.Background(), &auth.SiteInfo{Username: "wap"}, 1000, 1000, "admin", "127.0.0.1", "", strings.Repeat("A", 100), now); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNewVisitUsesOriginalCalendarWeek(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Users{DB: db, Timeout: time.Second}
	now := time.Date(2021, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	mock.ExpectQuery(regexp.QuoteMeta("SELECT 1 FROM fcount WHERE fip=? AND fuserid=? AND userid=? LIMIT 1")).WithArgs("127.0.0.1", int64(1000), int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"1"}))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO fcount(fuser,fyear,fmonth,fday,fweek,fweeknum,fhour,fsystem,fwindows,furl,fip,userid,nickname,classname,fuserid,classid) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0)")).WithArgs("wap", "2021", "1", "1", "6", "1", "0", "Mobile Visit", "", "", "127.0.0.1", int64(1000), "admin", "进入后台管理!", int64(1000)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip) VALUES (?,?,?,1,?,?)")).WithArgs(int64(1000), int64(1000), "admin", "进入后台管理!", "127.0.0.1").WillReturnResult(sqlmock.NewResult(1, 1))
	if err := r.RecordMobileAdminVisit(context.Background(), &auth.SiteInfo{Username: "wap"}, 1000, 1000, "admin", "127.0.0.1", "", "", now); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
