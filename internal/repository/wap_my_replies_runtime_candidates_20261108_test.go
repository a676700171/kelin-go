package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var myRepliesRuntimeColumns20261108 = []string{
	"id", "devid", "userid", "nickname", "classid", "bookid", "content", "redate",
	"myGetMoney", "book_top", "isCheck", "HangBiaoShi", "isdown", "reply",
}

func myRepliesRuntimeSQL20261108(descending, empty bool) string {
	fields := make([]string, len(myRepliesRuntimeColumns20261108))
	for i, name := range myRepliesRuntimeColumns20261108 {
		fields[i] = "`" + name + "` AS `" + name + "`"
	}
	query := "SELECT " + strings.Join(fields, ",") + " FROM `wap_bbsre` WHERE `userid`=CAST(? AS DECIMAL(38,0))"
	if empty {
		query += " AND 1=0"
	}
	if descending {
		return query + " ORDER BY `id` DESC,`HangBiaoShi` ASC"
	}
	return query + " ORDER BY `id` ASC,`HangBiaoShi` ASC"
}

func myRepliesRuntimeParameters20261108(t *testing.T, total, size, page int64, direction int32) []*auth.WAPBBSReplyParameter {
	t.Helper()
	parameters := replyListTestParameters(t, total, size, page, direction, "1000")
	parameters[9].Value = legacy.TextFromString("devid='1000' and userid=1000")
	return parameters
}

func myRepliesRuntimeRow20261108(id int64, site any) []driver.Value {
	row := replyListTestRow(id, site)
	row[2] = int64(1000)
	row[3] = fmt.Sprintf("nickname-%d", id)
	row[4] = int64(800) + id
	row[5] = int64(500) + id
	row[6] = fmt.Sprintf("<b>raw reply %d</b>", id)
	// MyReplies includes rows with every moderation/class/top/down state.
	row[9], row[10], row[12], row[13] = int16(1), int64(1), int64(1), id
	return row
}

func TestMyRepliesRuntimeCandidatePage20261108(t *testing.T) {
	for _, tc := range []struct {
		name      string
		direction int32
		want      []int64
	}{
		{"ascending", 0, []int64{3, 5}},
		{"descending", 1, []int64{5, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			sites := []any{nil, "\uff11\uff10\uff10\uff10", "1000", "1000", "1001", "\uff11\uff10\uff10\uff10", "1000", "1000 ", nil, "1001"}
			rows := sqlmock.NewRows(myRepliesRuntimeColumns20261108)
			for i := int64(1); i <= 9; i++ {
				id := i
				if tc.direction != 0 {
					id = 10 - i
				}
				rows.AddRow(myRepliesRuntimeRow20261108(id, sites[id])...)
			}
			mock.ExpectQuery(myRepliesRuntimeSQL20261108(tc.direction != 0, false)).WithArgs("1000").WillReturnRows(rows).RowsWillBeClosed()
			connection := &WAPBLLConnection{CommandDB: db}
			data, err := connection.QueryWAPMyRepliesList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyListCommand), myRepliesRuntimeParameters20261108(t, 6, 2, 2, tc.direction))
			if err != nil {
				t.Fatal(err)
			}
			models, err := auth.MapWAPBBSReplyListDataset(data, auth.WAPBBSReplyDatasetOptions{Formatting: auth.WAPBBSReplyFormattingZhCN()})
			if err != nil || models == nil || len(models.Rows) != 2 {
				t.Fatalf("MyReplies page did not retain original list mapping: %#v, %v", models, err)
			}
			for i, id := range tc.want {
				model := models.Rows[i]
				if model.ID != id || model.DevID.String() != sites[id] || model.UserID != 1000 || model.ClassID != 800+id || model.BookID != 500+id ||
					model.Nickname.String() != fmt.Sprintf("nickname-%d", id) || model.Content.String() != fmt.Sprintf("<b>raw reply %d</b>", id) ||
					model.MyGetMoney != 7 || model.BookTop != 1 || model.IsCheck != 1 || model.IsDown != 1 || model.Reply != id || model.HangBiaoShi != 0 ||
					model.ReDate.Ticks != 639028656000000000 || model.ReDate.Kind != 0 {
					t.Fatalf("filter-before-TOP/order/full original fields changed: %+v", model)
				}
				cells := data.Tables.Values[0].Rows.Values[i].Cells
				if len(cells) != 14 {
					t.Fatalf("full fourteen-column projection lost: %v", cells)
				}
				for _, name := range myRepliesRuntimeColumns20261108 {
					if _, found := cells[name]; !found {
						t.Fatalf("original ordinal projection missing %s", name)
					}
				}
				if boxed, ok := cells["HangBiaoShi"].(*auth.WAPCounterInt32); !ok || boxed.Value != 99 {
					t.Fatal("unassigned model HangBiaoShi must not discard the boxed source column")
				}
				if date, ok := cells["redate"].(*auth.WAPCounterDateTime); !ok || !reflect.DeepEqual(date.Value, model.ReDate) {
					t.Fatal("boxed date and mapped date differ")
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMyRepliesRuntimeEmptyPage20261108(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(myRepliesRuntimeSQL20261108(true, true)).WithArgs("1000").WillReturnRows(sqlmock.NewRows(myRepliesRuntimeColumns20261108)).RowsWillBeClosed()
	connection := &WAPBLLConnection{CommandDB: db}
	data, err := connection.QueryWAPMyRepliesList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyListCommand), myRepliesRuntimeParameters20261108(t, 0, 10, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	models, err := auth.MapWAPBBSReplyListDataset(data, auth.WAPBBSReplyDatasetOptions{Formatting: auth.WAPBBSReplyFormattingZhCN()})
	if err != nil || models != nil {
		t.Fatal("zero rows must map to original null List", models, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMyRepliesRuntimeReadErrors20261108(t *testing.T) {
	for _, stage := range []string{"driver", "rows"} {
		t.Run(stage, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			failure := errors.New("new MyReplies " + stage + " failure")
			expectation := mock.ExpectQuery(myRepliesRuntimeSQL20261108(false, false)).WithArgs("1000")
			if stage == "driver" {
				expectation.WillReturnError(failure)
			} else {
				expectation.WillReturnRows(sqlmock.NewRows(myRepliesRuntimeColumns20261108).
					AddRow(myRepliesRuntimeRow20261108(1, "1000")...).RowError(0, failure)).RowsWillBeClosed()
			}
			connection := &WAPBLLConnection{CommandDB: db}
			data, err := connection.QueryWAPMyRepliesList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyListCommand), myRepliesRuntimeParameters20261108(t, 1, 10, 1, 0))
			if !errors.Is(err, failure) || data != nil {
				t.Fatal("read failure was swallowed or returned a successful dataset", data, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
