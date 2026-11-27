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

func TestWAPReferenceBookBindingLazySavedOwnersAndSingleQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	connection := &WAPBLLConnection{CommandDB: db}
	resolves, stores := 0, 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return connection, nil }}
	var loaded *auth.WAPReferenceBookModel
	p := r.BindReferenceBookViewBody(context.Background(), auth.WAPBookViewBodySteps{}, func(m *auth.WAPReferenceBookModel) error { stores++; loaded = m; return nil })
	if resolves != 0 || stores != 0 {
		t.Fatal("binding queried eagerly")
	}
	x := legacy.TextFromString
	book, err := p.NewBBS(x("saved"))
	if err != nil {
		t.Fatal(err)
	}
	reply, err := p.Navigation.ReplyList.NewReply(x("saved"))
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("query re-resolved owner"); return nil, nil }
	values := bbsViewModelMockValues()
	values = append(append([]driver.Value{}, values[:len(values)-1]...), "57", "img.jpg", "9", "1", "1")
	mock.ExpectQuery("^SELECT .*myGetMoney.* FROM").WithArgs(int64(568)).WillReturnRows(sqlmock.NewRows(append(strings.Split(wapReferenceBookColumns, ","), "__view_model_id_count")).AddRow(values...))
	m, err := p.GetModel(book, 568)
	if err != nil || loaded == nil || loaded.Model != m || loaded.Data.MyGetMoney != 57 || stores != 1 {
		t.Fatal(m, loaded, err, stores)
	}
	mock.ExpectQuery("^SELECT .* FROM `wap_bbsre_view` WHERE").WithArgs("101", "0", "0").WillReturnRows(sqlmock.NewRows(wapReferenceReplyColumns()).AddRow(append(replyListTestRow(7, "1000"), "1", "city", "2", "3", "pic.gif", "name", "1")...))
	list, err := p.Navigation.ReplyList.GetListVo(reply, 5, 1, x("  devid='1000' and bookid=101 and ischeck=0 and book_top=0 "), x("*"), x("id"), 1, 1)
	if err != nil || list == nil || len(list.Rows) != 1 || list.Rows[0].Reference.HeadImg.String() != "pic.gif" || resolves != 2 {
		t.Fatal(list, err, resolves)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceBookBindingPreservesOverridesAndPending(t *testing.T) {
	var r *WAPBLLRuntime
	stop := errors.New("explicit source")
	calls := 0
	p := r.BindReferenceBookViewBody(context.Background(), auth.WAPBookViewBodySteps{
		GetModel: func(any, int64) (*auth.WAPBBSModel, error) { calls++; return nil, stop },
		Navigation: auth.WAPBookViewNavigationSteps{ReplyList: auth.WAPBookViewReplyListSteps{GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*auth.WAPBBSReplyList, error) {
			calls++
			return nil, stop
		}}},
	}, func(*auth.WAPReferenceBookModel) error { t.Fatal("override unexpectedly stored reference"); return nil })
	if _, err := p.GetModel(nil, 0); err != stop {
		t.Fatal(err)
	}
	if _, err := p.Navigation.ReplyList.GetListVo(nil, 0, 0, nil, nil, nil, 0, 0); err != stop || calls != 2 {
		t.Fatal(err, calls)
	}
	p = r.BindReferenceBookViewBody(context.Background(), auth.WAPBookViewBodySteps{}, nil)
	if _, err := p.GetModel(&WAPBBSListBLL{}, 0); !errors.Is(err, auth.ErrWAPBookViewPending) || !p.IsPending(err) {
		t.Fatal("missing store did not stop before query", err)
	}
	if _, err := p.GetModel(nil, 0); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := p.GetModel(new(int), 0); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal(err)
	}
	if _, err := p.Navigation.ReplyList.GetListVo(nil, 0, 0, nil, nil, nil, 0, 0); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
