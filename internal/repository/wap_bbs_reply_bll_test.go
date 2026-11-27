package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBBSReplyBLLBindingIsLazyAndRetainsSavedProvider(t *testing.T) {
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
	first, second := &WAPBLLConnection{CommandDB: firstDB}, &WAPBLLConnection{CommandDB: secondDB}
	text := legacy.TextFromString
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if resolves == 1 && instance.String() == "first" {
			return first, nil
		}
		if resolves == 2 && instance.String() == "second" {
			return second, nil
		}
		t.Fatal("reply constructor resolved again or lost instance", instance.String(), resolves)
		return nil, nil
	}}
	p := r.BindBookViewBody(context.Background(), auth.WAPBookViewBodySteps{}).Navigation.ReplyList
	if resolves != 0 || r.LastBBSReplyInstance().String() != "" {
		t.Fatal("binding eagerly constructed reply BLL")
	}
	owner, err := p.NewReply(text("first"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.NewReply(text("second")); err != nil {
		t.Fatal(err)
	}
	if r.LastBBSReplyInstance().String() != "second" || r.LastBBSListInstance().String() != "" {
		t.Fatal("reply constructor changed another BLL static")
	}
	for i := 0; i < 2; i++ {
		firstMock.ExpectQuery("^SELECT .* FROM `wap_bbsre` WHERE").WithArgs("101", "0", "0").WillReturnRows(sqlmock.NewRows(wapBBSReplyColumns).AddRow(replyListTestRow(8, "1000")...))
		list, err := p.GetListVo(owner, 10, 1, text("  devid='1000' and bookid=101 and ischeck=0 and book_top=0 "), text("*"), text("id"), 10, 1)
		if err != nil || list == nil || len(list.Rows) != 1 || list.Rows[0].ID != 8 || resolves != 2 {
			t.Fatal("reply query lost its constructor's provider", list, err, resolves)
		}
	}
	if err := firstMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := secondMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBBSReplyBLLBindingPreservesOverridesAndPendingClassification(t *testing.T) {
	var r *WAPBLLRuntime
	stop := errors.New("explicit reply continuation")
	calls := 0
	p := r.BindBookViewBody(context.Background(), auth.WAPBookViewBodySteps{
		IsPending: func(err error) bool { return err == stop },
		Navigation: auth.WAPBookViewNavigationSteps{ReplyList: auth.WAPBookViewReplyListSteps{
			NewReply: func(legacy.Text) (any, error) { calls++; return nil, stop },
			GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*auth.WAPBBSReplyList, error) {
				calls++
				return nil, stop
			},
		}},
	})
	if _, err := p.Navigation.ReplyList.NewReply(nil); err != stop {
		t.Fatal("constructor override changed", err)
	}
	if _, err := p.Navigation.ReplyList.GetListVo(nil, 0, 0, nil, nil, nil, 0, 0); err != stop || calls != 2 {
		t.Fatal("query override changed", err, calls)
	}
	if !p.IsPending(stop) || !p.IsPending(ErrWAPBBSReplyStoragePending) || !p.IsPending(auth.ErrWAPBBSReplyListPending) || p.IsPending(legacy.ErrCLRFormat) {
		t.Fatal("new incomplete adapter became an original swallowed business failure")
	}
	bound := r.BindBookViewReplyList(context.Background(), auth.WAPBookViewReplyListSteps{})
	if _, err := bound.NewReply(nil); !errors.Is(err, ErrWAPBBSReplyStoragePending) {
		t.Fatal("missing runtime became a successful constructor", err)
	}
	if _, err := bound.GetListVo(nil, 0, 0, nil, nil, nil, 0, 0); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null saved owner lost CLR failure", err)
	}
	if _, err := bound.GetListVo(new(int), 0, 0, nil, nil, nil, 0, 0); !errors.Is(err, ErrWAPBBSReplyStoragePending) {
		t.Fatal("wrong saved owner became a list", err)
	}
}
