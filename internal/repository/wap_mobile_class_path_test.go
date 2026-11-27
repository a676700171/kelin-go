package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPMobileClassPathSavedDynamicProjection(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	decoy, unused := userVisitReadTestConnection(t)
	c.Users.DB = decoy.CommandDB
	b := &WAPClassBLL{connection: c, ctx: context.Background()}
	columns := []string{"classid", "classname", "typeid", "typename", "typepath", "rank", "total"}
	for _, path := range []legacy.Text{legacy.TextFromString("article/index.aspx"), legacy.TextFromString("ARTICLE/index.aspx  "), legacy.TextFromString("\uff41\uff52\uff54\uff49\uff43\uff4c\uff45/index.aspx")} {
		mock.ExpectQuery(regexp.QuoteMeta(wapClassPathQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(columns).
			AddRow("bad", nil, "bad", nil, "bbs/index.aspx", "-1", nil).
			AddRow("2", nil, "1", "article", "ARTICLE/index.aspx", "0", "5").
			AddRow("1", "next", "1", "article", "article/index.aspx ", "0", "6"))
		list, err := b.GetMobileFromPathList(1000, path)
		if err != nil || list == nil || len(list.Rows) != 2 || list.Rows[0].ClassID != 2 || list.Rows[1].ClassID != 1 || list.Rows[0].Name == nil || list.Rows[0].Name.String() != "" {
			t.Fatal("dynamic path, DBNull, or returned rank order", list, err)
		}
	}
	for _, path := range []legacy.Text{nil, legacy.Text{}, legacy.TextFromString("no-match/index.aspx")} {
		mock.ExpectQuery(regexp.QuoteMeta(wapClassPathQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(columns))
		if list, err := b.GetMobileFromPathList(1000, path); err != nil || list != nil {
			t.Fatal("no rows must assign null", list, err)
		}
	}
	if _, err := b.GetFromPathList(1000, legacy.TextFromString("article/index.aspx")); !errors.Is(err, ErrWAPClassPathPending) {
		t.Fatal("fixed forum planner widened", err)
	}
	for _, path := range []legacy.Text{legacy.TextFromString("a' OR 1=1--"), legacy.TextFromString("\u4e2d/index.aspx")} {
		if _, err := b.GetMobileFromPathList(1000, path); !errors.Is(err, ErrWAPClassPathPending) {
			t.Fatal("unverified raw SQL/collation domain", err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := unused.ExpectationsWereMet(); err != nil {
		t.Fatal("used mutable Users pool", err)
	}
}

func TestWAPMobileClassDatasetBeforeConversion(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	marker := errors.New("dataset failed after rows")
	rows := sqlmock.NewRows([]string{"classid", "classname", "typeid", "typename", "typepath", "rank", "total"}).
		AddRow("bad", "a", "1", "a", "article/index.aspx", "0", "1").
		AddRow("2", "b", "1", "b", "article/index.aspx", "1", "1").RowError(1, marker)
	mock.ExpectQuery(regexp.QuoteMeta(wapClassPathQuery)).WithArgs(int64(1000)).WillReturnRows(rows)
	_, err := (&WAPClassBLL{connection: c, ctx: context.Background()}).GetMobileFromPathList(1000, legacy.TextFromString("article/index.aspx"))
	if !errors.Is(err, marker) {
		t.Fatal("conversion outranked dataset failure", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
