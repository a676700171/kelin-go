package repository

import (
	"context"
	"database/sql/driver"
	"reflect"
	"testing"
)

func TestWAPReferencePageModelLayoutRankQueryUsesSameFullMapper(t *testing.T) {
	b, _, mock := referencePageModelTestBLL(t)
	rows := func() []map[string]driver.Value {
		return []map[string]driver.Value{{"id": int64(17), "rank": int64(-3)}, {"id": int64(8), "rank": int64(2)}}
	}
	mock.ExpectQuery(referencePageModelsSQL).WithArgs(int64(1000)).WillReturnRows(referencePageModelTestRows(rows()...)).RowsWillBeClosed()
	want, err := b.GetListVo(context.Background(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(referencePageModelsSQL + " ORDER BY `rank` ASC").WithArgs(int64(1000)).WillReturnRows(referencePageModelTestRows(rows()...)).RowsWillBeClosed()
	got, err := b.GetLayoutListVo(context.Background(), 1000)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, want, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
