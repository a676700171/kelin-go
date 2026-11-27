package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPClassPathSavedOwnerProjectionAndNull(t *testing.T) {
	connection, mock := userVisitReadTestConnection(t)
	decoy, unused := userVisitReadTestConnection(t)
	connection.Users.DB = decoy.CommandDB
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if instance.String() == "first" {
			return connection, nil
		}
		return decoy, nil
	}}
	b, err := r.NewClassBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = r.NewClassBLL(context.Background(), legacy.TextFromString("later"))
	if r.LastClassInstance().String() != "later" || r.LastBBSListInstance().String() != "" || r.LastInstance().String() != "" {
		t.Fatal("constructor static ownership changed")
	}
	cols := []string{"classid", "classname", "typeid", "typename", "typepath", "rank", "total"}
	mock.ExpectQuery(regexp.QuoteMeta(wapClassPathQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(cols))
	list, err := b.GetFromPathList(1000, legacy.TextFromString("bbs/index.aspx"))
	if err != nil || list != nil {
		t.Fatal("empty list must remain null", list, err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(wapClassPathQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(cols).
		AddRow("bad", nil, "bad", nil, "article/index.aspx", "-1", nil).
		AddRow("bad", nil, "bad", nil, nil, "-1", nil).
		AddRow("12", nil, "4", "forum", "BBS/index.aspx", "0", "9").
		AddRow("11", "second", "4", "forum", "bbs/index.aspx ", "0", "1"))
	list, err = b.GetFromPathList(1000, legacy.TextFromString("bbs/index.aspx"))
	if err != nil || list == nil || len(list.Rows) != 2 || list.Rows[0].ClassID != 12 || list.Rows[1].ClassID != 11 {
		t.Fatal("live SQL order/projection changed", list, err)
	}
	m := list.Rows[0]
	if m.Name == nil || m.Name.String() != "" || m.TypeID != 4 || m.Rank != 0 || m.Total != 9 || m.Admin != nil || m.ParentID != 0 || m.Created.Year() != 1 {
		t.Fatal("DBNull or untouched constructor fields changed", m)
	}
	if _, err := b.GetFromPathList(1000, legacy.TextFromString("other")); !errors.Is(err, ErrWAPClassPathPending) {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := unused.ExpectationsWereMet(); err != nil {
		t.Fatal("saved class BLL changed its pool", err)
	}
}

func TestWAPClassPathDatasetBeforeSequentialConversion(t *testing.T) {
	row := [7]sql.NullString{}
	for i, text := range []string{"1", "name", "4", "forum", "bbs/index.aspx", "0", "2"} {
		row[i] = sql.NullString{String: text, Valid: true}
	}
	for _, index := range []int{0, 2, 5, 6} {
		bad := row
		bad[index] = sql.NullString{}
		_, err := decodeWAPClassPathRow(bad)
		var column *ClassInfoColumnError
		if !errors.As(err, &column) {
			t.Fatal(index, err)
		}
	}
	c, mock := userVisitReadTestConnection(t)
	failure := errors.New("dataset tail error")
	rows := sqlmock.NewRows([]string{"classid", "classname", "typeid", "typename", "typepath", "rank", "total"}).
		AddRow("bad", "x", "4", "forum", "bbs/index.aspx", "0", "1").
		AddRow("2", "y", "4", "forum", "bbs/index.aspx", "1", "1").RowError(1, failure)
	mock.ExpectQuery(regexp.QuoteMeta(wapClassPathQuery)).WithArgs(int64(1000)).WillReturnRows(rows)
	_, err := (&WAPClassBLL{connection: c, ctx: context.Background()}).GetFromPathList(1000, legacy.TextFromString("bbs/index.aspx"))
	if !errors.Is(err, failure) {
		t.Fatal("setter conversion outranked ExecuteDataset", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if _, err := (*WAPClassBLL)(nil).GetFromPathList(1, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPClassPathOriginalComparisonDomain(t *testing.T) {
	for _, value := range []string{"bbs/index.aspx", "BBS/INDEX.ASPX", "bbs/index.aspx  ", "\uff42\uff42\uff53/index.aspx"} {
		key, err := wapClassPathComparisonKey(value)
		if err != nil || key != "bbs/index.aspx" {
			t.Fatal(value, key, err)
		}
	}
	for _, value := range []string{"bbs /index.aspx", "bbs/ index.aspx", "bbs/index.as px", "article/index.aspx"} {
		key, err := wapClassPathComparisonKey(value)
		if err != nil || key == "bbs/index.aspx" {
			t.Fatal("significant text changed", value, key, err)
		}
	}
	for _, value := range []string{"bbs\uff0findex.aspx", "\u4e2d/index.aspx", string([]byte{0xff})} {
		if _, err := wapClassPathComparisonKey(value); !errors.Is(err, ErrWAPClassPathPending) {
			t.Fatal("unproven comparison accepted", value, err)
		}
	}
}
