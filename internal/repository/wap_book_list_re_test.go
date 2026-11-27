package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookListReBindingIsLazyAndRequiresItsSavedOwner(t *testing.T) {
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return &WAPBLLConnection{}, nil
	}}
	prior := errors.New("outer pending")
	p := r.BindBookListRe(context.Background(), auth.WAPBookListReSteps{Common: auth.WAPBookListNewSteps{IsPending: func(err error) bool { return errors.Is(err, prior) }}})
	if resolves != 0 || p.Common.NewAd == nil || p.Common.AdModel == nil || !p.Common.IsPending(prior) || !p.Common.IsPending(ErrWAPBBSListStoragePending) {
		t.Fatal("binding eagerly resolved or dropped original ad/pending behavior")
	}
	owner, err := p.Common.NewBBS(legacy.TextFromString("saved-re"))
	if err != nil || resolves != 1 {
		t.Fatal(owner, resolves, err)
	}
	if _, ok := owner.(*WAPBBSReBLL); !ok {
		t.Fatal("re used the old mapper owner", owner)
	}
	if _, err := p.Common.Count(&WAPBBSListBLL{}, legacy.TextFromString("ischeck=0 and userid=1000")); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("wrong BLL owner accepted", err)
	}
	if _, err := p.GetList(&WAPBBSListBLL{}, 10, 1, nil, nil, nil, 0, 1); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("wrong BLL mapper accepted", err)
	}
}

func TestBookListReActionBoundToControlledSQL(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{CommandDB: db}, nil }}
	text := legacy.TextFromString
	base, err := auth.NewWAPBookListState(func() (legacy.Text, error) { return text("saved-re"), nil })
	if err != nil {
		t.Fatal(err)
	}
	base.ClassID, base.SiteID, base.HTTPStart, base.Ver = text("0"), text("1000"), text("/"), text("2")
	base.Site = &auth.WAPUserModel{MaxPerPageDefault: 2}
	s := &auth.WAPBookListReState{WAPBookListState: base}
	input := bbsReTestInput()
	plan, err := planWAPBBSRePage(input)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("SELECT COUNT(`id`) FROM `wap_bbs` WHERE `ischeck`=0 AND `userid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4)).RowsWillBeClosed()
	mock.ExpectQuery(plan.query).WithArgs("1000", int32(4)).WillReturnRows(bbsReTestRows(plan, 1, 879)).RowsWillBeClosed()
	p := r.BindBookListRe(context.Background(), auth.WAPBookListReSteps{})
	p.Common.Model.UserNumber = func(model any, name string) (int64, error) { return model.(*auth.WAPUserModel).MaxPerPageDefault, nil }
	p.Common.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "page" {
			return text("2"), nil
		}
		return text(""), nil
	}
	p.Common.CheckCurrentPage = auth.WAPCheckCurrentPage
	p.Rewrite = func() (legacy.Text, error) { return text("1"), nil }
	p.PageLink = func(input auth.WAPLayoutPaginationInput) (legacy.Text, error) {
		if input.Total != 4 || input.PageSize != 2 || input.CurrentPage != 2 || !input.Rewrite || input.HTMLURL.String() != "/bbslist-0-[lpage].html?action=re&amp;getTotal=4" {
			t.Fatal(input)
		}
		return text("controlled pagination"), nil
	}
	// Advertisement/Visit are explicit controlled dependencies, not skipped by
	// production. This test's actual SQL scope is count and re-list only.
	adOwner := &struct{}{}
	p.Common.NewAd = func(legacy.Text) (any, error) { return adOwner, nil }
	p.Common.AdModel = func(owner any, where legacy.Text) (*auth.WAPAdShowModel, error) {
		if owner != adOwner || where.String() != " and systype='bbs' and siteid=1000" {
			t.Fatal(owner, where)
		}
		return auth.NewWAPAdShowModel(), nil
	}
	p.Common.Query = func() (legacy.Text, error) { return text("bbslist-0-2.html?action=re"), nil }
	visited := false
	p.Common.Visit = func(legacy.Text) error { visited = true; return nil }
	if err := auth.ShowWAPBookListRe(s, p); err != nil || !visited || len(s.ReList) != 2 || s.ReList[0].ID != 3 || s.ReList[1].ID != 4 || s.ReList[0].BookPub.String() != "0" || s.LinkURL.String() != "controlled pagination" || len(s.ERROR) != 0 {
		t.Fatal("request/count/paging/mapper pipeline incomplete", s, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
