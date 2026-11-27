package repository

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeForumTitleExactClassAndLatestRandomPools(t *testing.T) {
	for _, tc := range []struct {
		name, sort  string
		class, pool int64
	}{
		{"software", "20", 874, 20},
		{"troll", "5", 873, 100},
		{"all", "5", 0, 100},
		{"literal05", "05", 874, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query, args, err := nativeForumTitleSQL(NativeForumTitleQuery{SiteID: 1000, ClassID: tc.class, Count: 10, Sort: tc.sort})
			want := "SELECT userid,book_classid,id,book_title FROM (SELECT userid,book_classid,id,book_title FROM `wap_bbs` WHERE `ischeck`=0 AND `userid`=?"
			wantArgs := []any{int64(1000)}
			if tc.class != 0 {
				want += " AND `book_classid`=?"
				wantArgs = append(wantArgs, tc.class)
			}
			want += " ORDER BY `id` DESC LIMIT ?) AS `title_pool` ORDER BY RAND() LIMIT ?"
			wantArgs = append(wantArgs, tc.pool, int64(10))
			if err != nil || query != want || !slices.Equal(args, wantArgs) || strings.Contains(query, "childid") {
				t.Fatalf("query=%q args=%v err=%v", query, args, err)
			}
		})
	}
}

func TestNativeForumTitleAllOriginalSortBranches(t *testing.T) {
	for _, tc := range []struct{ sort, suffix string }{
		{"1", " ORDER BY `id` DESC LIMIT ?"},
		{"2", " ORDER BY `book_click` DESC LIMIT ?"},
		{"3", " AND `book_good`=1 ORDER BY `id` DESC LIMIT ?"},
		{"4", " AND `book_top` IN (1,2) ORDER BY `id` DESC LIMIT ?"},
		{"6", " ORDER BY `book_re` DESC LIMIT ?"},
		{"7", " ORDER BY `redate` DESC LIMIT ?"},
		{"8", " AND `book_recommend`=1 ORDER BY `id` DESC LIMIT ?"},
		{"9", " ORDER BY `rank` ASC LIMIT ?"},
	} {
		t.Run(tc.sort, func(t *testing.T) {
			query, args, err := nativeForumTitleSQL(NativeForumTitleQuery{SiteID: 1000, ClassID: 874, Count: 25, Sort: tc.sort})
			if err != nil || !strings.HasSuffix(query, tc.suffix) || !slices.Equal(args, []any{int64(1000), int64(874), int64(25)}) {
				t.Fatalf("query=%q args=%v err=%v", query, args, err)
			}
		})
	}
}

func TestNativeForumTitleBoundReaderReturnsActualRowsAndEmpty(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(map[bool]string{false: "actual", true: "empty"}[empty], func(t *testing.T) {
			r, mock := nativeForumRepoMock(t)
			nativeForumRepoGuard(t, mock)
			q := NativeForumTitleQuery{SiteID: 1000, ClassID: 874, Count: 10, Sort: "20"}
			query, _, _ := nativeForumTitleSQL(q)
			rows := sqlmock.NewRows(strings.Split(nativeForumTitleColumns, ","))
			if !empty {
				rows.AddRow(1000, 874, 9, "actual stored title").AddRow(1000, 874, 12, "another title")
			}
			mock.ExpectQuery(query).WithArgs(int64(1000), int64(874), int64(20), int64(10)).WillReturnRows(rows).RowsWillBeClosed()
			out, err := r.Titles(context.Background(), q)
			if err != nil || out == nil || empty && len(out) != 0 || !empty && (len(out) != 2 || out[0].ID != 9 || out[1].ID != 12 || out[0].Title != "actual stored title") {
				t.Fatalf("out=%+v err=%v", out, err)
			}
		})
	}
}

func TestNativeForumTitleRejectsForeignDuplicateOverflowAndWrongBinding(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows [][]any
	}{
		{"foreign-site", [][]any{{999, 874, 1, "title"}}},
		{"foreign-class", [][]any{{1000, 873, 1, "title"}}},
		{"duplicate", [][]any{{1000, 874, 1, "title"}, {1000, 874, 1, "title"}}},
		{"too-many", [][]any{{1000, 874, 1, "title"}, {1000, 874, 2, "title"}, {1000, 874, 3, "title"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, mock := nativeForumRepoMock(t)
			nativeForumRepoGuard(t, mock)
			q := NativeForumTitleQuery{SiteID: 1000, ClassID: 874, Count: 2, Sort: "20"}
			query, _, _ := nativeForumTitleSQL(q)
			rows := sqlmock.NewRows(strings.Split(nativeForumTitleColumns, ","))
			for _, row := range tc.rows {
				rows.AddRow(row[0], row[1], row[2], row[3])
			}
			mock.ExpectQuery(query).WithArgs(int64(1000), int64(874), int64(20), int64(2)).WillReturnRows(rows).RowsWillBeClosed()
			if out, err := r.Titles(context.Background(), q); err == nil || out != nil {
				t.Fatalf("unconfirmed output=%+v err=%v", out, err)
			}
		})
	}
	for _, q := range []NativeForumTitleQuery{{SiteID: 0, Count: 10}, {SiteID: 1000, ClassID: -1, Count: 10}, {SiteID: 1000, Count: -1}, {SiteID: 1000, Count: 100}} {
		if _, _, err := nativeForumTitleSQL(q); err == nil {
			t.Fatal("invalid query accepted", q)
		}
	}
	r, mock := nativeForumRepoMock(t)
	nativeOnlineBinding(mock, "wrong-server")
	if out, err := r.Titles(context.Background(), NativeForumTitleQuery{SiteID: 1000, ClassID: 874, Count: 10}); err == nil || out != nil {
		t.Fatalf("wrong binding output=%+v err=%v", out, err)
	}
}
