package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceAjaxClassRows(total driver.Value) *sqlmock.Rows {
	columns := strings.Split(strings.ReplaceAll(strings.ReplaceAll(classInfoColumns, "a.", ""), "`", ""), ",")
	values := make([]driver.Value, len(columns))
	for i := range values {
		values[i] = ""
	}
	values[0], values[2], values[3], values[4] = "873", "1000", "[Board]", "1"
	values[16], values[24], values[28] = "2026-11-08 12:30:00", "smile_a.gif", total
	return sqlmock.NewRows(columns).AddRow(values...)
}

func TestWAPReferenceAjaxClassSavedCommandAndCompleteMapping(t *testing.T) {
	users, _ := testRepo(t)
	commands, mock := testRepo(t)
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{Users: users, CommandDB: commands.DB}, nil
	}}
	b, err := r.NewClassBLL(context.Background(), legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("resolver repeated"); return nil, nil }
	mock.ExpectQuery(referenceAjaxClassByID).WithArgs(int64(1000), int64(873)).WillReturnRows(referenceAjaxClassRows("19")).RowsWillBeClosed()
	model, err := b.GetReferenceModel(1000, 873)
	if err != nil || model == nil || model.Name.String() != "\uff3bBoard\uff3d" || model.BBSFace.String() != "smile_a.gif" || model.Total != 19 || model.Created.Year() != 2026 {
		t.Fatal(model, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceAjaxClassMappingErrorsAndNoRows(t *testing.T) {
	for _, which := range []string{"late-field", "query", "empty"} {
		commands, mock := testRepo(t)
		b := &WAPClassBLL{connection: &WAPBLLConnection{CommandDB: commands.DB}, ctx: context.Background()}
		expect := mock.ExpectQuery(referenceAjaxClassByID).WithArgs(int64(1000), int64(873))
		stop := errors.New("query")
		switch which {
		case "late-field":
			expect.WillReturnRows(referenceAjaxClassRows(nil))
		case "query":
			expect.WillReturnError(stop)
		case "empty":
			expect.WillReturnRows(sqlmock.NewRows([]string{"classid"}))
		}
		model, err := b.GetReferenceModel(1000, 873)
		if model != nil || (which == "empty" && err != nil) || (which != "empty" && err == nil) {
			t.Fatal(which, model, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPReferenceAjaxBindingKeepsExplicitLeaves(t *testing.T) {
	called := false
	p := (*WAPBLLRuntime)(nil).BindReferenceAjax(context.Background(), auth.WAPReferenceAjaxSteps{BookModel: func(any, int64) (*auth.WAPBBSModel, error) { called = true; return nil, nil }})
	if called || p.NewBBS == nil || p.NewClass == nil || p.ClassModel == nil || p.UpdateXiNuHan == nil {
		t.Fatal("eager or incomplete binding")
	}
	if _, err := p.BookModel(nil, 0); err != nil || !called {
		t.Fatal(err, called)
	}
}
