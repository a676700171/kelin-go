package repository

import (
	"context"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestTitleCountOriginalTotalAndClass(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		module, class, table string
		args                 []any
	}{
		{"bbs", "0", "wap_bbs", []any{int64(1000)}},
		{"bbs", "874", "wap_bbs", []any{int64(1000), int64(874)}},
		{"article", "00", "wap_book", []any{int64(1000), int64(0)}},
	} {
		q, args, err := titleCountPlan(text(tc.module), text(tc.class), text("1000"))
		want := "SELECT COUNT(id) FROM `" + tc.table + "` WHERE userid=?"
		if tc.class != "0" {
			want += " AND book_classid=?"
		}
		if err != nil || q != want || !reflect.DeepEqual(args, tc.args) {
			t.Fatal(q, args, err)
		}
	}
	for _, tc := range [][3]string{{"bbs;DROP", "0", "1000"}, {"bbs", "0 OR 1=1", "1000"}, {"bbs", "0", "1 UNION SELECT"}, {"bbs", "9223372036854775808", "1000"}} {
		if _, _, err := titleCountPlan(text(tc[0]), text(tc[1]), text(tc[2])); err == nil {
			t.Fatal("accepted", tc)
		}
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(id) FROM `wap_bbs` WHERE userid=? AND book_classid=?")).WithArgs(int64(1000), int64(874)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(127))
	c := WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	got, err := c.QueryTitleCount(context.Background(), text("bbs"), text("874"), text("1000"))
	if err != nil || got.String() != "127" {
		t.Fatal(got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
