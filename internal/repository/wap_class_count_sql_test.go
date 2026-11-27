package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPClassCountSQLAdapterIsNarrow(t *testing.T) {
	for _, c := range []struct {
		sql          string
		site, column int64
	}{
		{"update [class] set hits=hits+1 where userid=1000 and classid=7", 1000, 7},
		{"update [class] set hits=hits+1 where userid= +001000 and classid=-7", 1000, -7},
		{"UPDATE [class] SET hits=hits+1 WHERE userid=-9223372036854775808 AND classid=9223372036854775807", -9223372036854775808, 9223372036854775807},
	} {
		query, args, err := parseWAPClassCountSQL(legacy.TextFromString(c.sql))
		if err != nil || query != wapClassCountUpdate || !reflect.DeepEqual(args, []any{c.site, c.column}) {
			t.Fatal("ClassCount literal adapter differs", err, query, args)
		}
	}
	for _, source := range []string{
		"", "update [class] set hits=hits+1 where userid= and classid=7",
		"update [class] set hits=hits+1 where userid=9223372036854775808 and classid=7",
		"update [class] set hits=hits+1 where userid=1.0 and classid=7",
		"update [class] set hits=hits+1 where userid=1+1 and classid=7",
		"update [class] set hits=hits+2 where userid=1000 and classid=7",
		"update [class] set hits=hits+1 where userid=1000 and classid=7; delete from [class]",
		"update [class] set hits=hits+1 where userid=1000 and classid=7 or 1=1",
		"update [user] set hits=hits+1 where userid=1000 and classid=7",
	} {
		if _, _, err := parseWAPClassCountSQL(legacy.TextFromString(source)); !errors.Is(err, ErrWAPClassCountSQLPending) {
			t.Fatal("unsupported SQL became data or success", source, err)
		}
	}
}

func TestWAPClassCountSQLUsesSavedDALAndOpensBeforeParse(t *testing.T) {
	r, mock := testRepo(t)
	other, _ := testRepo(t)
	owner := r
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{Users: owner, Identity: name}, nil
	}}
	b, err := runtime.NewUserBLL(legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	owner = other
	if _, err := runtime.NewUserBLL(legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	source := legacy.TextFromString("update [class] set hits=hits+1 where userid=1000 and classid=7")
	for _, count := range []int64{0, 1} {
		mock.ExpectExec(wapClassCountUpdate).WithArgs(int64(1000), int64(7)).WillReturnResult(sqlmock.NewResult(0, count))
		if got, err := UpdateWAPClassCountSQL(context.Background(), b, source); err != nil || got != count {
			t.Fatal("saved DAL or ExecuteNonQuery result changed", got, err)
		}
	}
	stop := errors.New("database rejected bigint overflow")
	mock.ExpectExec(wapClassCountUpdate).WithArgs(int64(1000), int64(7)).WillReturnError(stop)
	if _, err := b.UpdateClassCountSQL(context.Background(), source); !errors.Is(err, stop) {
		t.Fatal("database error swallowed", err)
	}
	if _, err := UpdateWAPClassCountSQL(context.Background(), new(int), source); !errors.Is(err, auth.ErrWAPBootstrapPending) {
		t.Fatal("wrong BLL owner was accepted", err)
	}
	mock.ExpectClose()
	if err := r.DB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.UpdateClassCountSQL(context.Background(), legacy.TextFromString("bad SQL")); err == nil || errors.Is(err, ErrWAPClassCountSQLPending) {
		t.Fatal("SQL parsing preceded saved connection Open failure", err)
	}
}
