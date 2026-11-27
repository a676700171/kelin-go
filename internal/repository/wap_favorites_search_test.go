package repository

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

const favoritesSearchScope = " WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"

// Real embedded matcher with controlled storage. These are not native SQL or
// HTTP tests. The surrounding wildcards use the original page's key shape.
func TestWAPFavoritesSearchCountUsesEmbeddedMatcher(t *testing.T) {
	db, mock := favoritesMock(t)
	d := &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}
	mock.ExpectQuery("SELECT `title` FROM `favdetail`"+favoritesSearchScope).WithArgs("1000", "42").
		WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow("abc").AddRow("zzabczz").AddRow("abd").AddRow(nil).AddRow("")).RowsWillBeClosed()
	value, err := d.count(legacy.TextFromString("siteid=1000 and userid=42 and title like '%a[b]c%'"))
	if err != nil || value != 2 {
		t.Fatalf("embedded count: %d %v", value, err)
	}
}

func favoritesSearchCandidates() *sqlmock.Rows {
	return sqlmock.NewRows(favoriteDetailColumns).
		AddRow(100, 1000, "bad numeric", 0, "xyz", "unused", "bad date", 1).
		AddRow(90, 1000, 42, 0, "abc", "http://a/90", "2026-11-09 12:34:00", 1).
		AddRow(80, 1000, "bad numeric", 0, nil, "unused", "bad date", nil).
		AddRow(70, 1000, "bad numeric", 0, "xyz", "unused", "bad date", 1).
		AddRow(60, 1000, 42, 0, "abc", "http://a/60", "2026-11-09 12:34:00", 2).
		AddRow(50, 1000, 42, 0, "abc", "http://a/50", "2026-11-09 12:34:00", 3)
}

func TestWAPFavoritesSearchListFiltersBeforeBothTOPsAndMapping(t *testing.T) {
	for _, row := range []struct {
		name string
		page int64
		ids  []int64
	}{
		{"first", 1, []int64{90, 60}}, {"second", 2, []int64{50}},
	} {
		t.Run(row.name, func(t *testing.T) {
			db, mock := favoritesMock(t)
			b := &WAPFavoriteDetailBLL{dal: &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}}
			q := favoriteQuery()
			q.PageSize, q.PageIndex, q.TotalCount = 2, row.page, 3
			q.Where = legacy.TextFromString("siteid=1000 and userid=42 and title like '%a[b]c%'")
			mock.ExpectQuery("SELECT "+favoriteDetailProjection+" FROM `favdetail`"+favoritesSearchScope+" ORDER BY `id` DESC,`HangBiaoShi` ASC").
				WithArgs("1000", "42").WillReturnRows(favoritesSearchCandidates()).RowsWillBeClosed()
			list, err := b.GetListVo(q)
			if err != nil {
				t.Fatal(err)
			}
			var ids []int64
			for _, value := range list {
				ids = append(ids, value.ID)
			}
			if !reflect.DeepEqual(ids, row.ids) {
				t.Fatalf("IDs %v want %v", ids, row.ids)
			}
		})
	}
}

func TestWAPFavoritesSearchCountAndListDoNotShareSnapshot(t *testing.T) {
	db, mock := favoritesMock(t)
	d := &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}
	where := legacy.TextFromString("siteid=1000 and userid=42 and title like '%a[b]c%'")
	mock.ExpectQuery("SELECT `title` FROM `favdetail`"+favoritesSearchScope).WithArgs("1000", "42").
		WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow("abc")).RowsWillBeClosed()
	total, err := d.count(where)
	if err != nil || total != 1 {
		t.Fatal(total, err)
	}
	q := favoriteQuery()
	q.Where, q.TotalCount, q.PageSize, q.PageIndex = where, int64(total), 2, 1
	mock.ExpectQuery("SELECT "+favoriteDetailProjection+" FROM `favdetail`"+favoritesSearchScope+" ORDER BY `id` DESC,`HangBiaoShi` ASC").
		WithArgs("1000", "42").WillReturnRows(favoritesSearchCandidates()).RowsWillBeClosed()
	// Old total=1 gives first=2,last=1. On the NEW list snapshot the second
	// match (id60) wins, not old count rows or an ordinary fresh-count page.
	list, err := (&WAPFavoriteDetailBLL{dal: d}).GetListVo(q)
	if err != nil || len(list) != 1 || list[0].ID != 60 {
		t.Fatal(list, err)
	}
}

func TestWAPFavoritesSearchEmptyTOPStillExecutesProjection(t *testing.T) {
	db, mock := favoritesMock(t)
	d := &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}
	q := favoriteQuery()
	q.Where = legacy.TextFromString("siteid=1000 and userid=42 and title like '%a[b]c%'")
	q.TotalCount, q.PageSize, q.PageIndex = 0, 10, 1
	mock.ExpectQuery("SELECT "+favoriteDetailProjection+" FROM `favdetail`"+favoritesSearchScope+" ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT 0").
		WithArgs("1000", "42").WillReturnRows(sqlmock.NewRows(favoriteDetailColumns)).RowsWillBeClosed()
	list, err := d.listRows(q)
	if err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}

func TestWAPFavoritesSearchTitleErrorsStayPending(t *testing.T) {
	for _, row := range []struct{ name, title string }{
		{"invalid_UTF8", string([]byte{0xff})}, {"exceeds_source_255", strings.Repeat("a", 256)},
	} {
		t.Run(row.name, func(t *testing.T) {
			db, mock := favoritesMock(t)
			d := &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}
			mock.ExpectQuery("SELECT `title` FROM `favdetail`").WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow(row.title)).RowsWillBeClosed()
			n, err := d.count(legacy.TextFromString("title like '%'"))
			if n != 0 || !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal(n, err)
			}
		})
	}
}

func TestWAPFavoritesSearchColumnWidthExecution(t *testing.T) {
	// New boundary execution, not a captured native SQL width oracle. The
	// expected ASCII substring is independently evident from the fixture.
	db, mock := favoritesMock(t)
	d := &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}
	mock.ExpectQuery("SELECT `title` FROM `favdetail`").WillReturnRows(sqlmock.NewRows([]string{"title"}).
		AddRow(strings.Repeat("x", 252) + "abc").AddRow(strings.Repeat("x", 255))).RowsWillBeClosed()
	n, err := d.count(legacy.TextFromString("title like '%abc%'"))
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestWAPFavoritesSearchNoPredicatePreservesOriginalSQL(t *testing.T) {
	db, mock := favoritesMock(t)
	d := &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}
	mock.ExpectQuery("SELECT COUNT(*) FROM `favdetail`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(6))
	if n, err := d.count(legacy.Text{}); err != nil || n != 6 {
		t.Fatal(n, err)
	}
	q := favoriteQuery()
	want, args, err := favoritesListSQL(q, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(want, "LIMIT ?) AS `_favorites_first`") || !reflect.DeepEqual(args, []any{"1000", "42", int32(20), int32(3)}) {
		t.Fatal(want, args)
	}
	mock.ExpectQuery(want).WithArgs("1000", "42", int32(20), int32(3)).WillReturnRows(sqlmock.NewRows(favoriteDetailColumns)).RowsWillBeClosed()
	if _, err := d.listRows(q); err != nil {
		t.Fatal(err)
	}
}

func TestWAPFavoritesSearchBLLKeepsSavedOwner(t *testing.T) {
	firstDB, firstMock := favoritesMock(t)
	secondDB, secondMock := favoritesMock(t)
	runtime := &WAPBLLRuntime{}
	resolves := 0
	runtime.Resolve = func(name legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if name.String() == "first" {
			return &WAPBLLConnection{CommandDB: firstDB}, nil
		}
		return &WAPBLLConnection{CommandDB: secondDB}, nil
	}
	first, err := runtime.NewFavoriteDetailBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := runtime.NewFavoriteDetailBLL(context.Background(), legacy.TextFromString("second"))
	if err != nil || runtime.LastFavoriteDetailInstance().String() != "second" {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("query re-resolved its saved DAL owner")
		return nil, nil
	}
	where := legacy.TextFromString("siteid=1000 and userid=42 and title like '%a[b]c%'")
	countSQL := "SELECT `title` FROM `favdetail`" + favoritesSearchScope
	listSQL := "SELECT " + favoriteDetailProjection + " FROM `favdetail`" + favoritesSearchScope + " ORDER BY `id` DESC,`HangBiaoShi` ASC"
	firstMock.ExpectQuery(countSQL).WithArgs("1000", "42").WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow("abc").AddRow("abc"))
	secondMock.ExpectQuery(countSQL).WithArgs("1000", "42").WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow("abc"))
	firstMock.ExpectQuery(listSQL).WithArgs("1000", "42").WillReturnRows(favoritesSearchCandidates())
	secondMock.ExpectQuery(listSQL).WithArgs("1000", "42").WillReturnRows(sqlmock.NewRows(favoriteDetailColumns).
		AddRow(7, 1000, 42, 0, "abc", "http://a/7", "2026-11-09 12:34:00", 1))
	if n, err := first.GetListCount(where); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if n, err := second.GetListCount(where); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	q := favoriteQuery()
	q.Where, q.PageSize, q.PageIndex, q.TotalCount = where, 2, 1, 2
	list, err := first.GetListVo(q)
	if err != nil || len(list) != 2 || list[0].ID != 90 || list[1].ID != 60 {
		t.Fatal(list, err)
	}
	q.TotalCount = 1
	list, err = second.GetListVo(q)
	if err != nil || len(list) != 1 || list[0].ID != 7 || resolves != 2 {
		t.Fatal(list, resolves, err)
	}
}

func TestWAPFavoritesSearchProcedureReceiverAtPublicList(t *testing.T) {
	db, mock := favoritesMock(t)
	runtime := NewWAPBLLRuntimeWithCommands(Users{DB: db}, db, nil)
	bll, err := runtime.NewFavoriteDetailBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	where := "siteid=1000 and userid=42 and title like '%abc%'"
	where += strings.Repeat(" ", 1001-len(where))
	q := favoriteQuery()
	q.Where, q.TotalCount, q.PageSize, q.PageIndex = legacy.TextFromString(where), 1, 10, 1
	mock.ExpectQuery("SELECT "+favoriteDetailProjection+" FROM `favdetail`"+favoritesSearchScope+" ORDER BY `id` DESC,`HangBiaoShi` ASC").
		WithArgs("1000", "42").WillReturnRows(sqlmock.NewRows(favoriteDetailColumns).
		AddRow(10, 1000, 42, 0, "xyz", "http://fixture.invalid/10", "2026-11-10 12:34:00", nil).
		AddRow(9, 1000, 42, 0, "abc", "http://fixture.invalid/9", "2026-11-10 12:34:00", nil)).RowsWillBeClosed()
	rows, err := bll.GetListVo(q)
	if err != nil || len(rows) != 1 || rows[0].ID != 9 || q.Where.String() != where {
		t.Fatal("public List must accept a valid truncated receiver without changing its input", rows, err)
	}
}
