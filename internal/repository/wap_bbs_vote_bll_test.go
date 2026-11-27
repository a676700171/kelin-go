package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBBSVoteBLLBindingLazySavedProviderAndIndependentStatic(t *testing.T) {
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
		t.Fatal("vote constructor resolved again or lost saved instance", instance.String(), resolves)
		return nil, nil
	}}
	p := r.BindBookViewBody(context.Background(), auth.WAPBookViewBodySteps{}).Navigation.Tail
	if resolves != 0 || r.LastBBSVoteInstance().String() != "" {
		t.Fatal("binding eagerly constructed vote BLL")
	}
	owner, err := p.NewVote(text("first"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.NewVote(text("second")); err != nil {
		t.Fatal(err)
	}
	if r.LastBBSVoteInstance().String() != "second" || r.LastBBSReplyInstance().String() != "" || r.LastBBSListInstance().String() != "" || r.LastInstance().String() != "" {
		t.Fatal("vote constructor changed another BLL static")
	}
	for i := 0; i < 2; i++ {
		firstMock.ExpectQuery("^SELECT .* FROM `wap_bbs_vote` WHERE").WithArgs("1000", "101").WillReturnRows(sqlmock.NewRows(wapBBSVoteColumns).AddRow(voteListTestRow(8)...))
		list, err := p.GetVoteListVo(owner, 100, 1, text(" siteid=1000 and id=101"), text("*"), text("vid"), 100, 0)
		if err != nil || list == nil || len(list.Rows) != 1 || list.Rows[0].VID != 8 || resolves != 2 {
			t.Fatal("vote query lost constructor's saved provider", list, err, resolves)
		}
	}
	if err := firstMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := secondMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBBSVoteBLLBindingOverridesAndPendingClassification(t *testing.T) {
	var r *WAPBLLRuntime
	stop := errors.New("explicit vote continuation")
	calls, visits, next := 0, 0, 0
	p := r.BindBookViewBody(context.Background(), auth.WAPBookViewBodySteps{
		IsPending: func(err error) bool { return err == stop },
		Navigation: auth.WAPBookViewNavigationSteps{Tail: auth.WAPBookViewTailSteps{
			NewVote: func(legacy.Text) (any, error) { calls++; return nil, stop },
			GetVoteListVo: func(any, int32, int32, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*auth.WAPBBSVoteList, error) {
				calls++
				return nil, stop
			},
			Visit: func(legacy.Text) error { visits++; return nil },
			Next:  func(*auth.WAPBookViewState, any, any, any) error { next++; return stop },
		}},
	})
	if _, err := p.Navigation.Tail.NewVote(nil); err != stop {
		t.Fatal("vote constructor override changed", err)
	}
	if _, err := p.Navigation.Tail.GetVoteListVo(nil, 0, 0, nil, nil, nil, 0, 0); err != stop || calls != 2 {
		t.Fatal("vote query override changed", err, calls)
	}
	if err := p.Navigation.Tail.Visit(nil); err != nil || visits != 1 {
		t.Fatal("Visit override changed")
	}
	if err := p.Navigation.Tail.Next(nil, nil, nil, nil); err != stop || next != 1 {
		t.Fatal("ASPX continuation override changed")
	}
	if !p.IsPending(stop) || !p.IsPending(ErrWAPBBSVoteStoragePending) || !p.IsPending(auth.ErrWAPBBSVoteListPending) || p.IsPending(legacy.ErrCLRFormat) {
		t.Fatal("incomplete vote adapter became a swallowed original business error")
	}
	bound := r.BindBookViewTail(context.Background(), auth.WAPBookViewTailSteps{})
	if bound.Visit != nil || bound.Next != nil {
		t.Fatal("binding fabricated Visit or ASPX rendering")
	}
	if _, err := bound.NewVote(nil); !errors.Is(err, ErrWAPBBSVoteStoragePending) {
		t.Fatal("nil runtime became successful vote constructor", err)
	}
	if _, err := bound.GetVoteListVo(nil, 0, 0, nil, nil, nil, 0, 0); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null saved owner lost CLR failure", err)
	}
	if _, err := bound.GetVoteListVo(new(int), 0, 0, nil, nil, nil, 0, 0); !errors.Is(err, ErrWAPBBSVoteStoragePending) {
		t.Fatal("wrong saved owner became list", err)
	}
}

func TestWAPBBSVoteBLLConstructorFailureStoresOnlyOwnStatic(t *testing.T) {
	stop := errors.New("named provider failure")
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return nil, stop }}
	if b, err := r.NewBBSVoteBLL(context.Background(), legacy.TextFromString("failed-instance")); b != nil || err != stop || r.LastBBSVoteInstance().String() != "failed-instance" {
		t.Fatal("original BLL static store preceded failed DAL constructor incorrectly", b, err)
	}
	if r.LastBBSReplyInstance().String() != "" || r.LastBBSListInstance().String() != "" {
		t.Fatal("vote static alias changed")
	}
	r.Resolve = nil
	if b, err := r.NewBBSVoteBLL(context.Background(), nil); b != nil || !errors.Is(err, ErrWAPBBSVoteStoragePending) || r.LastBBSVoteInstance() != nil {
		t.Fatal("original null instance/static store changed", b, err)
	}
	var nilBLL *WAPBBSVoteBLL
	if _, err := nilBLL.GetListVo(0, 0, nil, nil, nil, 0, 0); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil BLL lost CLR failure", err)
	}
	if _, err := (&WAPBBSVoteBLL{}).GetListVo(0, 0, nil, nil, nil, 0, 0); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil saved DAL lost CLR failure", err)
	}
}

func TestWAPBBSVoteRuntimeTailMissingTableStopsBeforeVisitAndNonVoteStaysLazy(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	resolves, visits := 0, 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return &WAPBLLConnection{CommandDB: db}, nil }}
	old := &auth.WAPBBSVoteList{}
	s := &auth.WAPBookViewState{WAPLoadBodyState: &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: legacy.TextFromString("1000")}}, InstanceName: legacy.TextFromString("instance"), ID: legacy.TextFromString("101"), Book: auth.NewWAPBBSModel(), VoteList: old}
	body := r.BindBookViewBody(context.Background(), auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{Tail: auth.WAPBookViewTailSteps{Visit: func(legacy.Text) error { visits++; return nil }}}})
	if err := auth.LoadWAPBookViewTail(s, nil, nil, nil, body.Navigation.Tail); err != nil || visits != 1 || resolves != 0 || s.VoteList != old {
		t.Fatal("non-vote route queried or cleared prior list", err, visits, resolves)
	}
	s.Book.IsVote = 1
	native := &mysql.MySQLError{Number: 1146, Message: "Table 'kelin.wap_bbs_vote' doesn't exist"}
	mock.ExpectQuery("^SELECT .* FROM `wap_bbs_vote` WHERE").WithArgs("1000", "101").WillReturnError(native)
	err = auth.LoadWAPBookViewTail(s, nil, nil, nil, body.Navigation.Tail)
	if !body.IsPending(err) || !errors.Is(err, ErrWAPBBSVoteStoragePending) || !errors.Is(err, native) || visits != 1 || resolves != 1 || s.VoteList != old {
		t.Fatal("missing table became a completed/empty vote page", err, visits, resolves)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
