package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPAlbumBookListClassPathStaysScoped(t *testing.T) {
	c, m := userVisitReadTestConnection(t)
	b := &WAPClassBLL{connection: c, ctx: context.Background()}
	cols := []string{"classid", "classname", "typeid", "typename", "typepath", "rank", "total"}
	m.ExpectQuery(regexp.QuoteMeta(wapClassPathQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(cols).
		AddRow("bad", nil, "bad", nil, "bbs/index.aspx", "bad", nil).
		AddRow("886", "album", "6", "photo", "ALBUM/index.aspx ", "1", "2").
		AddRow("887", "child", "6", "photo", "album/index.aspx", "2", "0"))
	list, err := b.GetFromPathList(1000, legacy.TextFromString("album/index.aspx"))
	if err != nil || list == nil || len(list.Rows) != 2 || list.Rows[0].ClassID != 886 || list.Rows[1].ClassID != 887 {
		t.Fatal(list, err)
	}
	for _, path := range []string{"article/index.aspx", "ALBUM/index.aspx", "album/index.aspx' OR 1=1--"} {
		if _, err := b.GetFromPathList(1000, legacy.TextFromString(path)); !errors.Is(err, ErrWAPClassPathPending) {
			t.Fatal(path, err)
		}
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
