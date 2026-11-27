package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestBookViewPreNextRuntimeRetainsSavedProvider(t *testing.T) {
	firstDB, firstMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer firstDB.Close()
	secondDB, secondMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer secondDB.Close()
	first := &WAPBLLConnection{CommandDB: firstDB}
	second := &WAPBLLConnection{CommandDB: secondDB}
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if resolves == 1 {
			return first, nil
		}
		return second, nil
	}}
	ctx := context.Background()
	b, err := r.NewBBSListBLL(ctx, legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewBBSListBLL(ctx, legacy.TextFromString("second")); err != nil {
		t.Fatal(err)
	}
	columns := []string{"id", "userid", "book_classid", "book_title"}
	firstMock.ExpectQuery("^SELECT ").WillReturnRows(sqlmock.NewRows(columns).AddRow(98, 1000, 42, "old-provider-title"))
	firstMock.ExpectQuery("^SELECT ").WillReturnRows(sqlmock.NewRows(columns))
	txt := legacy.TextFromString
	result, err := r.bookViewPreNext(b, txt("2"), txt("zh-cn"), txt("/fixture?siteid=1000"), txt("1000"), txt("42"), txt("101"), txt("desc"))
	if err != nil || result == nil || !strings.Contains(result.String(), "old-provider-title") || resolves != 2 {
		t.Fatal("navigation lost original saved BLL/provider", result, err, resolves)
	}
	if err := firstMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := secondMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBookViewPreNextRuntimeCLRParsePrecedesConnection(t *testing.T) {
	b := &WAPBBSListBLL{dal: &wapBBSListDAL{}, ctx: context.Background()}
	txt := legacy.TextFromString
	_, err := b.GetPreNextTitle(txt("2"), nil, txt("/fixture"), txt("bad"), txt("42"), txt("101"), txt("desc"))
	if !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("missing saved provider hid earlier native Parse", err)
	}
	_, err = b.GetPreNextTitle(txt("2"), nil, txt("/fixture"), txt("1000"), txt("42"), nil, txt("desc"))
	if !errors.Is(err, legacy.ErrCLRInt64ArgumentNull) {
		t.Fatal("null ID was trimmed/defaulted before native Parse", err)
	}
	var missing *WAPBBSListBLL
	_, err = missing.GetPreNextTitle(txt("2"), nil, nil, txt("bad"), nil, nil, nil)
	if !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("missing BLL did not fail before DAL method", err)
	}
}
