package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPLinkClassPathIncrement(t *testing.T) {
	x := legacy.TextFromString
	columns := []string{"classid", "classname", "typeid", "typename", "typepath", "rank", "total"}
	t.Run("fixed-link-literal-saved-owner-and-ci-path", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		decoy, _ := userVisitReadTestConnection(t)
		c.Users.DB = decoy.CommandDB
		r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
			if instance.String() == "saved-link" {
				return c, nil
			}
			return decoy, nil
		}}
		b, err := r.NewClassBLL(context.Background(), x("saved-link"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = r.NewClassBLL(context.Background(), x("later")); err != nil {
			t.Fatal(err)
		}
		mock.ExpectQuery(regexp.QuoteMeta(wapClassPathQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(columns).
			AddRow("bad", nil, "bad", nil, nil, "bad", nil).
			AddRow("bad", nil, "bad", nil, "article/index.aspx", "bad", nil).
			AddRow("42", nil, "7", "links", "LINK/INDEX.ASPX  ", "-1", "2").
			AddRow("41", "second", "7", "links", "link/index.aspx", "-1", "1").
			AddRow("bad", nil, "bad", nil, "link /index.aspx", "bad", nil))
		list, err := b.GetFromPathList(1000, x("link/index.aspx"))
		if err != nil || list == nil || len(list.Rows) != 2 || list.Rows[0].ClassID != 42 || list.Rows[1].ClassID != 41 {
			t.Fatal(list, err)
		}
		m := list.Rows[0]
		if m.Name == nil || m.Name.String() != "" || m.TypePath.String() != "LINK/INDEX.ASPX  " || m.Rank != -1 || m.Total != 2 || m.SmallImg != nil || m.ParentID != 0 || m.Created.Year() != 1 || r.LastClassInstance().String() != "later" {
			t.Fatal(m)
		}
	})
	t.Run("fixed-link-empty-list-stays-null", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		mock.ExpectQuery(regexp.QuoteMeta(wapClassPathQuery)).WithArgs(int64(2000)).WillReturnRows(sqlmock.NewRows(columns))
		list, err := (&WAPClassBLL{connection: c, ctx: context.Background()}).GetFromPathList(2000, x("link/index.aspx"))
		if err != nil || list != nil {
			t.Fatal(list, err)
		}
	})
	t.Run("link-extension-does-not-admit-arbitrary-caller-path", func(t *testing.T) {
		c, _ := userVisitReadTestConnection(t)
		b := &WAPClassBLL{connection: c, ctx: context.Background()}
		for _, path := range []legacy.Text{nil, x("LINK/index.aspx"), x("link/index.aspx "), x("link/book_list.aspx"), x("article/index.aspx")} {
			if _, err := b.GetFromPathList(1000, path); !errors.Is(err, ErrWAPClassPathPending) {
				t.Fatal(path, err)
			}
		}
	})
}
