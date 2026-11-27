package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAddClassAutocommitRankAndMinuteDefault(t *testing.T) {
	for _, c := range []struct {
		rank   string
		update bool
		value  int64
		fail   bool
	}{
		{"", true, 159, false}, {" \t", true, 159, false}, {" +0007 ", true, 7, false}, {"-2", true, -2, false},
		{"1.5", false, 0, false}, {"abc", false, 0, false}, {"9223372036854775808", false, 0, false},
		{"7\x00", false, 0, true}, {"10", true, 10, true},
	} {
		t.Run(c.rank, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery(regexp.QuoteMeta("SELECT CURRENT_TIMESTAMP(6)")).WillReturnRows(sqlmock.NewRows([]string{"time"}).AddRow("2026-10-29 23:59:29.999000"))
			mock.ExpectExec(regexp.QuoteMeta(addClassInsert)).WithArgs(int64(0), int64(1000), "栏目", int64(4), "NetImages/no.gif", "1000|1001", int64(10), int64(0), "plain-password", "[br]", "10", "2", "02", "2026-10-30 00:00:00").WillReturnResult(sqlmock.NewResult(159, 1))
			if c.update {
				expected := mock.ExpectExec(regexp.QuoteMeta("UPDATE `class` SET `rank`=? WHERE classid=?")).WithArgs(c.value, int64(159))
				if c.fail {
					expected.WillReturnError(errors.New("rank write failed"))
				} else {
					expected.WillReturnResult(sqlmock.NewResult(0, 1))
				}
			}
			id, err := (Users{DB: db, Timeout: time.Second}).AddClass(context.Background(), AddClassInput{SiteID: 1000, Name: "栏目", TypeID: 4, AdminUsername: "1000|1001", IsModel: 10, Password: "plain-password", RowRemark: "[br]", NeedMoney: "10", SubMoney: "2", AllowUser: "02", Rank: c.rank})
			if id != 159 || (err != nil) != c.fail {
				t.Fatalf("insert/rank result %d, %v", id, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAddClassReferenceQueries(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Users{DB: db, Timeout: time.Second}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT typeid,typename FROM sys_wap_all_type WHERE systype='function' ORDER BY `rank` ASC")).WillReturnRows(sqlmock.NewRows([]string{"typeid", "typename"}).AddRow(2, "常用功能模块"))
	categories, err := r.ClassCategories(context.Background())
	if err != nil || len(categories) != 1 || categories[0].ID != 2 {
		t.Fatal(categories, err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT classname FROM `class` WHERE classid=?")).WithArgs(int64(15)).WillReturnRows(sqlmock.NewRows([]string{"classname"}).AddRow("跨站原父栏目"))
	name, err := r.ClassParentName(context.Background(), 15)
	if err != nil || name != "跨站原父栏目" {
		t.Fatal(name, err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT a.typeid,a.type,a.typename FROM systype a INNER JOIN `user` b ON a.createuserid=b.userid WHERE b.managerlvl='00' ORDER BY a.rank ASC")).WillReturnRows(sqlmock.NewRows([]string{"typeid", "type", "typename"}).AddRow(4, 2, "文章列表").AddRow(5, nil, nil))
	templates, err := r.ClassTemplates(context.Background())
	if err != nil || len(templates) != 2 || templates[1].Category.Valid || templates[1].Name.Valid {
		t.Fatal(templates, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
