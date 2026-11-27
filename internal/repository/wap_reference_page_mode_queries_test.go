package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferencePageModeSQLQueriesAndSavedAncestorChain(t *testing.T) {
	x := legacy.TextFromString
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	connection := &WAPBLLConnection{CommandDB: db}
	query := "^" + regexp.QuoteMeta(referenceAncestorQuery) + "$"
	mock.ExpectQuery(query).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"childid"}).AddRow(3)).RowsWillBeClosed()
	mock.ExpectQuery(query).WithArgs(int64(1000), int64(3)).WillReturnRows(sqlmock.NewRows([]string{"childid"}).AddRow(0)).RowsWillBeClosed()
	reads := 0
	p := auth.WAPReferenceAncestorSteps{
		Formatting: auth.WAPBBSListFormattingZhCN(),
		Connection: func() (any, error) { reads++; return connection, nil },
		ExecuteDataset: func(owner any, command int32, sql legacy.Text, parameters []*auth.WAPReferenceAncestorParameter) (*auth.WAPCounterDataset, error) {
			if owner != connection {
				t.Fatal("saved owner replaced")
			}
			return connection.QueryWAPReferenceAncestors(context.Background(), command, sql, parameters)
		},
	}
	got, err := auth.GetWAPReferenceClassAncestors(x("1000"), 5, x("42"), x("7"), p)
	if err != nil || got.String() != "3;0;" || reads != 2 {
		t.Fatal(got, err, reads)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferencePageModeSQLRejectsChangedShapeBeforeQuery(t *testing.T) {
	x := legacy.TextFromString
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	connection := &WAPBLLConnection{CommandDB: db}
	good := x("select top 1 childid from [class] where userid=@siteid and classid=@classid")
	for _, bad := range []struct {
		command    int32
		sql        legacy.Text
		parameters []*auth.WAPReferenceAncestorParameter
	}{
		{1, x("SELECT * FROM class"), nil}, {2, good, nil},
		{1, good, []*auth.WAPReferenceAncestorParameter{{Name: x("@siteid"), Type: 0}, nil}},
		{1, good, []*auth.WAPReferenceAncestorParameter{{Name: x("@siteid"), Type: 22}, {Name: x("@classid"), Type: 0}}},
	} {
		if _, err := connection.QueryWAPReferenceAncestors(context.Background(), bad.command, bad.sql, bad.parameters); !errors.Is(err, auth.ErrWAPReferencePageModePending) {
			t.Fatal(err)
		}
	}
	b := &WAPReferencePageModelBLL{connection: connection}
	if _, err := b.GetLayoutListFromSource(context.Background(), x("siteid=1000 or 1=1 and ishidden=1 and issystem= 0 order by rank asc")); !errors.Is(err, auth.ErrWAPReferencePageModePending) {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferencePageModeSQLOrderedFullModelSourceBinding(t *testing.T) {
	x := legacy.TextFromString
	b, _, mock := referencePageModelTestBLL(t)
	mock.ExpectQuery(referencePageModelsSQL + " ORDER BY `rank` ASC").WithArgs(int64(1000)).WillReturnRows(referencePageModelTestRows()).RowsWillBeClosed()
	if _, err := b.GetLayoutListFromSource(context.Background(), x("siteid=1000 and ishidden=1 and issystem= 0 order by rank asc")); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
