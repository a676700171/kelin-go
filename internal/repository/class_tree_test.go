package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestClassTreeNullsInnerJoinAndPaging(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Users{DB: db, Timeout: time.Second}
	columns := []string{"classid", "childid", "classname", "typename", "rank", "hits", "creatdate", "HangBiaoShi"}
	query := "SELECT " + classTreeColumns + classTreeJoin + " WHERE c.userid=? ORDER BY c.rank ASC"
	mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(columns).AddRow(159, nil, "栏目", "模板", nil, nil, nil, nil).AddRow(160, 0, "日期", "模板", 0, 0, []byte("2026-10-29 12:30:00.003"), nil))
	rows, err := r.ClassTreeRows(context.Background(), 1000)
	if err != nil || len(rows) != 2 || rows[0].Parent.Valid || rows[0].Rank.Valid || rows[0].Created.Valid {
		t.Fatal("original NULL became zero or query failed", err)
	}
	if !rows[1].Created.Valid || rows[1].Created.Time.Format("2006-01-02 15:04:05.000 -0700") != "2026-10-29 12:30:00.003 +0800" {
		t.Fatal("raw MySQL datetime was not decoded in Shanghai")
	}
	where := classTreeJoin + " WHERE c.userid=? AND c.childid=?"
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(c.classid)"+where)).WithArgs(int64(1000), int64(159)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(31))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT "+classTreeColumns+where+" ORDER BY c.rank ASC,c.HangBiaoShi ASC LIMIT ? OFFSET ?")).WithArgs(int64(1000), int64(159), 30, 30).WillReturnRows(sqlmock.NewRows(columns).AddRow(160, 159, "子栏目", "模板", 2, 0, nil, nil))
	rows, total, page, err := r.ClassChildren(context.Background(), 1000, 159, 999, 30)
	if err != nil || total != 31 || page != 2 || len(rows) != 1 {
		t.Fatal("class paging failed", err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(c.classid)"+where)).WithArgs(int64(1000), int64(0)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT "+classTreeColumns+where+" ORDER BY c.rank ASC,c.HangBiaoShi ASC LIMIT ? OFFSET ?")).WithArgs(int64(1000), int64(0), 0, 0).WillReturnRows(sqlmock.NewRows(columns))
	rows, total, page, err = r.ClassChildren(context.Background(), 1000, 0, 1, 30)
	if err != nil || total != 0 || page != 0 || len(rows) != 0 {
		t.Fatal("native empty pager state differs", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestClassDeletionUsesOriginalSingleRowAndSiteScope(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Users{DB: db, Timeout: time.Second}
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `class` WHERE classid=? AND userid=?")).WithArgs(int64(159), int64(1000)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := r.DeleteClass(context.Background(), 1000, 159); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
