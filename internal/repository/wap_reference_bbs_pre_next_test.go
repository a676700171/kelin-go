package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPReferencePreNextRetainsSavedProviderAndExactQueries(t *testing.T) {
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
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if resolves == 1 {
			return &WAPBLLConnection{CommandDB: firstDB}, nil
		}
		return &WAPBLLConnection{CommandDB: secondDB}, nil
	}}
	x := legacy.TextFromString
	b, err := r.NewBBSListBLL(context.Background(), x("first"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewBBSListBLL(context.Background(), x("second")); err != nil {
		t.Fatal(err)
	}
	columns := []string{"id", "userid", "book_classid", "book_title"}
	base := "SELECT `id`,`userid`,`book_classid`,`book_title` FROM `wap_bbs` WHERE `ischeck`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0)) AND `id`"
	firstMock.ExpectQuery("^"+regexp.QuoteMeta(base+"<CAST(? AS DECIMAL(38,0)) ORDER BY `book_top` ASC,`redate` DESC LIMIT 1")+"$").WithArgs("0", "1000", "42", "101").WillReturnRows(sqlmock.NewRows(columns).AddRow(98, 1000, 42, "[img]face/a.gif"))
	firstMock.ExpectQuery("^"+regexp.QuoteMeta(base+">CAST(? AS DECIMAL(38,0)) ORDER BY `book_top` ASC,`redate` ASC LIMIT 1")+"$").WithArgs("0", "1000", "42", "101").WillReturnRows(sqlmock.NewRows(columns))
	rewrites := 0
	got, err := b.GetReferencePreNextTitle(x("2"), nil, x("/bbs-[id].html?lpage=1"), x("1000"), x("42"), x("101"), x("desc"), func() (legacy.Text, error) {
		rewrites++
		return x("1"), nil
	})
	want := "<div class=\"nexttitle\"><a href=\"/bbs-98.html?lpage=1\"><span id=\"nextgo\">&nbsp;</span> [img]/bbs/face/a.gif</a><br/></div>"
	if err != nil || got.String() != want || resolves != 2 || rewrites != 1 {
		t.Fatal(got, err, resolves, rewrites)
	}
	if err := firstMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := secondMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferencePreNextParsePrecedesMissingProvider(t *testing.T) {
	x := legacy.TextFromString
	b := &WAPBBSListBLL{dal: &wapBBSListDAL{}, ctx: context.Background()}
	_, err := b.GetReferencePreNextTitle(x("2"), nil, nil, x("bad"), x("42"), x("101"), nil, nil)
	if !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal(err)
	}
	var missing *WAPBBSListBLL
	_, err = missing.GetReferencePreNextTitle(x("2"), nil, nil, x("bad"), nil, nil, nil, nil)
	if !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
