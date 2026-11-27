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

func replyListTestParameters(t *testing.T, total, size, index int64, direction int32, site string) []*auth.WAPBBSReplyParameter {
	t.Helper()
	var parameters []*auth.WAPBBSReplyParameter
	text := legacy.TextFromString
	_, err := auth.WAPBBSReplyGetListVo(size, index, text("  devid='"+site+"' and bookid=101 and ischeck=0 and book_top=0 "), text("*"), text("id"), total, direction, auth.WAPBBSReplyListSteps{
		Connection: func() (any, error) { return nil, nil },
		ExecuteDataset: func(_ any, command int32, source legacy.Text, p []*auth.WAPBBSReplyParameter) (*auth.WAPCounterDataset, error) {
			if command != 1 || source.String() != auth.WAPBBSReplyListCommand {
				t.Fatal("pure reply command changed")
			}
			parameters = p
			return nil, nil
		},
	})
	if err != nil || len(parameters) != 10 {
		t.Fatal("pure original parameter construction failed", err)
	}
	return parameters
}

func replyListTestRow(id int64, site any) []driver.Value {
	return []driver.Value{id, site, int64(23), "nickname", int64(42), int64(101), "original content", "2026-01-01 12:00:00", int32(7), int16(0), int64(0), int32(99), int64(0), int64(0)}
}

func TestWAPBBSReplyListPlanOriginalWindowsAndBinding(t *testing.T) {
	for _, tc := range []struct {
		total, size, index int64
		first, last        int32
	}{
		{10, 10, 1, 10, 10}, {3, 10, 1, 10, 3}, {10, 3, 2, 6, 3}, {0, 10, 1, 10, 0}, {0, 0, 1, 0, 0},
	} {
		p := replyListTestParameters(t, tc.total, tc.size, tc.index, 1, "1000")
		plan, err := planWAPBBSReplyList(1, legacy.TextFromString(auth.WAPBBSReplyListCommand), p)
		if err != nil || plan.first != tc.first || plan.last != tc.last || !plan.descending || !strings.HasSuffix(plan.query, " ORDER BY `id` DESC,`HangBiaoShi` ASC") || strings.Contains(plan.query, "LIMIT") || strings.Contains(plan.query, "OFFSET") || strings.Contains(plan.query, "COUNT(") || !reflect.DeepEqual(plan.args, []any{"101", "0", "0"}) {
			t.Fatal("reply planner repaired caller total or changed original ordering/binding", plan, err)
		}
		if strings.Contains(plan.query, " AND 1=0") != (tc.first == 0 || tc.last == 0) {
			t.Fatal("TOP zero was not retained", plan.query)
		}
	}
	p := replyListTestParameters(t, 1<<40, 1, 1, 1, "1000")
	_, err := planWAPBBSReplyList(1, legacy.TextFromString(auth.WAPBBSReplyListCommand), p)
	var conversion *WAPBBSListParameterError
	if !errors.As(err, &conversion) || conversion.Parameter != "@TotalCount" || !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("boxed long parameter overflow order changed", err)
	}
}

func TestWAPBBSReplyListQueryLegacyEqualityPrecedesBothTOPs(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := replyListTestParameters(t, 2, 3, 1, 1, "1000")
	rows := sqlmock.NewRows(wapBBSReplyColumns)
	rows.AddRow(replyListTestRow(10, "other-site")...)
	rows.AddRow(replyListTestRow(9, nil)...)
	rows.AddRow(replyListTestRow(8, "1000 ")...)
	rows.AddRow(replyListTestRow(7, "1000")...)
	rows.AddRow(replyListTestRow(6, "１０００")...)
	rows.AddRow(replyListTestRow(5, "1000")...)
	mock.ExpectQuery("^SELECT .* FROM `wap_bbsre` WHERE").WithArgs("101", "0", "0").WillReturnRows(rows)
	c := &WAPBLLConnection{CommandDB: db}
	data, err := c.QueryWAPBBSReplyList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyListCommand), p)
	if err != nil {
		t.Fatal(err)
	}
	models, err := auth.MapWAPBBSReplyListDataset(data, auth.WAPBBSReplyDatasetOptions{Formatting: auth.WAPBBSReplyFormattingZhCN()})
	if err != nil || models == nil || len(models.Rows) != 2 || models.Rows[0].ID != 7 || models.Rows[1].ID != 6 || models.Rows[0].HangBiaoShi != 0 || models.Rows[0].MyGetMoney != 7 {
		t.Fatal("devid equality was applied after a TOP or HangBiaoShi was incorrectly mapped", models, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBBSReplyListQueryEmptyReturnsOriginalNullList(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(" AND 1=0 ORDER BY").WillReturnRows(sqlmock.NewRows(wapBBSReplyColumns))
	c := &WAPBLLConnection{CommandDB: db}
	p := replyListTestParameters(t, 0, 10, 1, 1, "1000")
	data, err := c.QueryWAPBBSReplyList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyListCommand), p)
	if err != nil {
		t.Fatal(err)
	}
	models, err := auth.MapWAPBBSReplyListDataset(data, auth.WAPBBSReplyDatasetOptions{Formatting: auth.WAPBBSReplyFormattingZhCN()})
	if err != nil || models != nil {
		t.Fatal("original empty dataset became an empty non-null List", models, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBBSReplyListQueryOpenAndDriverErrorsPrecedeMapping(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("original dataset driver failure")
	mock.ExpectQuery("^SELECT ").WillReturnError(stop)
	c := &WAPBLLConnection{CommandDB: db}
	p := replyListTestParameters(t, 10, 10, 1, 1, "1000")
	if _, err := c.QueryWAPBBSReplyList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyListCommand), p); err != stop {
		t.Fatal("query failure was swallowed or mapped into a permission result", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := c.QueryWAPBBSReplyList(context.Background(), 99, nil, nil); err == nil || errors.Is(err, ErrWAPBBSReplyStoragePending) {
		t.Fatal("planner rejected invalid input before original Open failure", err)
	}
}
