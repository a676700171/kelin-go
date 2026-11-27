package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceTitleRandomPoolPipeline(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, available := range []int{19, 51, 100, 101} {
			t.Run(fmt.Sprintf("reference=%t/rows=%d", reference, available), func(t *testing.T) {
				db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				limit := 50
				if reference {
					limit = 100
				}
				rows := sqlmock.NewRowsWithColumnDefinition(
					sqlmock.NewColumn("userid").OfType("BIGINT", int64(0)),
					sqlmock.NewColumn("book_classid").OfType("BIGINT", int64(0)),
					sqlmock.NewColumn("id").OfType("BIGINT", int64(0)),
					sqlmock.NewColumn("book_title").OfType("VARCHAR", ""),
					sqlmock.NewColumn("__title_order_0").OfType("BIGINT", int64(0)),
				)
				for i := 0; i < min(available, limit+1); i++ {
					id := int64(200 - i)
					rows.AddRow(int64(1000), int64(873), id, fmt.Sprintf("title-%d", id), id)
				}
				mock.ExpectBegin()
				mock.ExpectQuery("SELECT `userid`,`book_classid`,`id`,`book_title`,`id` AS `__title_order_0` FROM `wap_bbs` WHERE `ischeck`=? AND `userid`=? AND `book_classid`=? ORDER BY `id` DESC LIMIT ?").
					WithArgs(int64(0), int64(1000), int64(873), int64(limit+1)).WillReturnRows(rows).RowsWillBeClosed()
				mock.ExpectRollback()
				used := 0
				query := WAPTitleQueries{DB: db, Timeout: time.Second, GUID: func() (legacy.SQLGUID, error) {
					used++
					// Reverse the candidate order so rows beyond the old 50-row cap win.
					var key legacy.SQLGUID
					key[10] = byte(201 - used)
					return key, nil
				}}
				x := legacy.TextFromString
				// These inputs are ASCII; culture behavior is covered by the existing
				// native GetTitle vectors, not approximated by this SQL pipeline test.
				index := func(v, needle legacy.Text) (int, error) { return strings.Index(v.String(), needle.String()), nil }
				steps := auth.WAPTitleSteps{
					IndexOf: index,
					IndexOfFrom: func(v, needle legacy.Text, start int) (int, error) {
						i := strings.Index(v.String()[start:], needle.String())
						if i >= 0 {
							i += start
						}
						return i, nil
					},
					Query: func(sql legacy.Text) (*auth.WAPTitleDataset, error) {
						want := fmt.Sprintf(" select top 1 * from (select top %d userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and  book_classid=873 order by id desc) t order by newid() ", limit)
						if sql.String() != want {
							t.Fatalf("generated SQL differs: %q", sql.String())
						}
						return query.Query(context.Background(), sql)
					},
					ShowImage: func(v, size, module legacy.Text) (legacy.Text, error) {
						return auth.ShowWAPTitleImage(v, size, module, index, legacy.CLRLowerZhCN)
					},
				}
				profile := (auth.WAPRenderSteps{Title: steps}).ForLayout()
				if reference {
					profile = profile.ForReferenceBBSTitles(func() (legacy.Text, error) { return x("1"), nil })
				}
				got, err := auth.GetWAPTitle(auth.WAPTitleInput{Definition: x("bbs=873_1_5_20_0"), Ver: x("3"), SiteID: x("1000"), HTTPStart: x("http://site.test/"), SID: x("token")}, profile.Title)
				selected := min(available, limit)
				id := 201 - selected
				href := fmt.Sprintf("http://site.test/bbs/book_view.aspx?siteid=1000&amp;classid=873&amp;id=%d&amp;sid=[sid]", id)
				if reference {
					href = fmt.Sprintf("http://site.test/bbs-%d.html", id)
				}
				want := fmt.Sprintf(` <a href="%s">title-%d</a>`, href, id)
				if err != nil || got.String() != want || used != selected {
					t.Fatal("candidate cap, SQL GUID ordering or rendering differs", got.String(), want, used, selected, err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
