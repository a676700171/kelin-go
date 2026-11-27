package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBookListRankSQL20261111(t *testing.T) {
	x := legacy.TextFromString
	for _, field := range []string{"bbsCount", "bbsreCount", "money", "expr", "zoneCount", "TJCount"} {
		t.Run(field, func(t *testing.T) {
			q, args, err := bookRankPlan(10, 2, x(" siteid=1000"), x("*"), x(field), 11, 1)
			forward := "`" + strings.ToLower(field) + "` DESC,`hangbiaoshi` ASC"
			reverse := "`" + strings.ToLower(field) + "` ASC,`hangbiaoshi` DESC"
			if err != nil || !reflect.DeepEqual(args, []any{int64(1000), int32(20), int32(1)}) || strings.Contains(q, "userid") || strings.Count(q, forward) != 2 || strings.Count(q, reverse) != 1 || strings.Count(q, "LIMIT ?") != 2 {
				t.Fatal(q, args, err)
			}
		})
	}
	if _, _, err := bookRankPlan(10, 1, x(" siteid=1000"), x("*"), x("id"), 11, 1); !errors.Is(err, auth.ErrWAPBookListRankPending) {
		t.Fatal(err)
	}
	if _, _, err := bookRankPlan(10, 1, x(" siteid=1000"), x("*"), x("money"), 1<<31, 1); err == nil {
		t.Fatal("Int32 coercion lost")
	}
}

func TestWAPBookListRankSavedDAL20261111(t *testing.T) {
	b, _, mock := referenceReplyUsersBLL(t)
	x := legacy.TextFromString
	mock.ExpectQuery("SELECT COUNT(`userid`) FROM `user` WHERE `siteid`=?").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow("25")).RowsWillBeClosed()
	n, err := b.GetBookListRankCount(context.Background(), x(" siteid=1000"))
	if err != nil || n != 25 {
		t.Fatal(n, err)
	}
	q, args, err := bookRankPlan(10, 1, x(" siteid=1000"), x("*"), x("expr"), 25, 1)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(q).WithArgs(args[0], args[1], args[2]).WillReturnRows(referenceReplyUserRows(nil, map[string]driver.Value{"userid": "1000", "lastlogintime": "not-a-date", "endtime": "not-a-date", "money": "17", "expR": "19"})).RowsWillBeClosed()
	got, err := b.GetBookListRank(context.Background(), 10, 1, x(" siteid=1000"), x("*"), x("expr"), 25, 1)
	if err != nil || len(got) != 1 || got[0].UserID != 1000 || got[0].Money != 17 || got[0].Expr != 19 || got[0].LastLoginTime.Year() != 1 {
		t.Fatal(got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
