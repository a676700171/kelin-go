package repository

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeForumPublicPredicatesAreParameterized(t *testing.T) {
	for _, typ := range []string{"title", "author", "pub", "days"} {
		n := int64(1001)
		q := NativeForumPublicQuery{SiteID: 1000, ClassID: 7, Search: true, Type: typ, Key: "x%' OR 1=1 --", NumericKey: &n}
		where, args, err := nativeForumPredicate(q)
		if err != nil || strings.Contains(where, q.Key) || len(args) != 4 || !strings.Contains(where, "c.`childid`=?") {
			t.Fatalf("where=%q args=%v err=%v", where, args, err)
		}
	}
	where, args, err := nativeForumPredicate(NativeForumPublicQuery{SiteID: 1000, Search: true, Type: "title", Key: "%_!"})
	if err != nil || !slices.Equal(args, []any{int64(1000), "%!%!_!!%"}) || strings.Count(where, "?") != 2 {
		t.Fatalf("where=%q args=%v err=%v", where, args, err)
	}
}
func nativeForumRepoMock(t *testing.T) (NativeForumPublicRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return NativeForumPublicRepository{DB: db, CommandDB: db, Timeout: time.Second, Binding: NativeMemberCommonEffectsBinding{"server", "owned", "actor@host"}}, mock
}
func nativeForumRepoGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	nativeOnlineBinding(mock, "server")
	for _, test := range []struct{ table, file string }{{"wap_bbs", "mysql_wap_bbs_xinuhan_ddl.txt"}, {"class", "wap_index_edit_class_ddl.txt"}} {
		raw, err := os.ReadFile("testdata/" + test.file)
		if err != nil {
			t.Fatal(err)
		}
		ddl := strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		if test.table == "wap_bbs" && !wapBBSXiNuHanDDLProven(ddl) || test.table == "class" && !wapIndexEditClassDDLProven(ddl) {
			t.Fatal("unproven test witness", test.table)
		}
		mock.ExpectQuery("SHOW CREATE TABLE `" + test.table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(test.table, ddl))
	}
}
func TestNativeForumPublicEmptyIsConfirmedBySQL(t *testing.T) {
	r, mock := nativeForumRepoMock(t)
	nativeForumRepoGuard(t, mock)
	q := NativeForumPublicQuery{SiteID: 1000, Search: true, Type: "title", Key: "missing", Page: 1, Size: 10}
	where, args, err := nativeForumPredicate(q)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("SELECT COUNT(*) FROM `wap_bbs` b WHERE "+where).WithArgs(args[0], args[1]).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("SELECT "+nativeForumPostProjection+" FROM `wap_bbs` b WHERE "+where+" ORDER BY b.`id` DESC,b.`HangBiaoShi` ASC LIMIT ? OFFSET ?").WithArgs(args[0], args[1], int64(0), int64(0)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeForumPostColumns, ",")))
	out, err := r.Query(context.Background(), q)
	if err != nil || out.Total != 0 || out.Page != 0 || len(out.Posts) != 0 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}
func TestNativeForumPublicWrongActorStopsQueries(t *testing.T) {
	r, mock := nativeForumRepoMock(t)
	nativeOnlineBinding(mock, "wrong-server")
	_, err := r.Query(context.Background(), NativeForumPublicQuery{SiteID: 1000, Search: true, Page: 1, Size: 10})
	if err == nil {
		t.Fatal("wrong server accepted")
	}
}

func TestNativeForumPublicOrdinaryPinsAndNormalSQLStaySeparate(t *testing.T) {
	r, mock := nativeForumRepoMock(t)
	nativeForumRepoGuard(t, mock)
	q := NativeForumPublicQuery{SiteID: 1000, ClassID: 7, Page: 1, Size: 10}
	where, args, err := nativeForumPredicate(q)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("SELECT COUNT(*) FROM `wap_bbs` b WHERE "+where).WithArgs(args[0], args[1]).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	pinWhere := "b.`userid`=? AND COALESCE(b.`ischeck`,0)=0 AND ((b.`book_classid`=? AND b.`book_top`=1) OR b.`book_top`=2)"
	mock.ExpectQuery("SELECT "+nativeForumPostProjection+" FROM `wap_bbs` b WHERE "+pinWhere+" ORDER BY b.`book_top` DESC").WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeForumPostColumns, ",")).AddRow(9, 1000, 42, "global pin", "author", "1001", "2026-11-15 11:00:00", 2, 3, 2, 0, 0, 0, 0, 0, 0, 0))
	mock.ExpectQuery("SELECT "+nativeForumPostProjection+" FROM `wap_bbs` b WHERE "+where+" AND b.`book_top`=0 ORDER BY b.`redate` DESC,b.`HangBiaoShi` ASC LIMIT ? OFFSET ?").WithArgs(int64(1000), int64(7), int64(10), int64(0)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeForumPostColumns, ",")).AddRow(8, 1000, 7, "normal post", "author", "1001", "2026-11-15 12:00:00", 0, 1, 0, 0, 0, 0, 0, 0, 0, 0))
	out, err := r.Query(context.Background(), q)
	if err != nil || len(out.Pinned) != 1 || out.Pinned[0].ClassID != 42 || len(out.Posts) != 1 || out.Posts[0].ClassID != 7 || out.Total != 3 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

type nativeForumCurrentSchemaWitness struct {
	name, bbs, class, rejectedTable string
}

func nativeForumCurrentSchemaWitnesses(t *testing.T) []nativeForumCurrentSchemaWitness {
	t.Helper()
	oldBBS := nativeForumDetailWitness(t, "mysql_wap_bbs_xinuhan_ddl.txt")
	currentBBS := onlineBBSViewSchema(t)
	oldClass := nativeForumDetailWitness(t, "wap_index_edit_class_ddl.txt")
	currentClass := linkReturnCurrentClassFixture(t)
	if !onlineBBSViewDDLProven(currentBBS) || wapBBSXiNuHanDDLProven(currentBBS) || !linkReturnClassDDLProven(currentClass) || wapIndexEditClassDDLProven(currentClass) {
		t.Fatal("current read witnesses changed a shared legacy writer contract")
	}
	return []nativeForumCurrentSchemaWitness{
		{name: "old-bbs-old-class", bbs: oldBBS, class: oldClass},
		{name: "old-bbs-current-class", bbs: oldBBS, class: currentClass},
		{name: "current-bbs-old-class", bbs: currentBBS, class: oldClass},
		{name: "current-bbs-current-class", bbs: currentBBS, class: currentClass},
	}
}

func nativeForumCurrentSchemaRejectedWitnesses(t *testing.T) []nativeForumCurrentSchemaWitness {
	t.Helper()
	bbs, class := onlineBBSViewSchema(t), linkReturnCurrentClassFixture(t)
	var out []nativeForumCurrentSchemaWitness
	for _, change := range []struct{ name, table, old, next string }{
		{"bbs-type", "wap_bbs", "`book_click` bigint DEFAULT '0'", "`book_click` bigint unsigned DEFAULT '0'"},
		{"bbs-index", "wap_bbs", "UNIQUE KEY `PK_id` (`id`)", "KEY `PK_id` (`id`)"},
		{"class-type", "class", "`classid` bigint NOT NULL", "`classid` int NOT NULL"},
		{"class-index", "class", "PRIMARY KEY (`classid`)", "KEY `PK_classid` (`classid`)"},
	} {
		witness := nativeForumCurrentSchemaWitness{name: change.name, bbs: bbs, class: class, rejectedTable: change.table}
		original := bbs
		if change.table == "class" {
			original = class
		}
		changed := strings.Replace(original, change.old, change.next, 1)
		if changed == original {
			t.Fatal("schema mutation did not change its witness", change.name)
		}
		if change.table == "class" {
			witness.class = changed
		} else {
			witness.bbs = changed
		}
		out = append(out, witness)
	}
	return append(out,
		nativeForumCurrentSchemaWitness{name: "bbs-unknown", bbs: "CREATE TABLE `wap_bbs` (`id` bigint)", class: class, rejectedTable: "wap_bbs"},
		nativeForumCurrentSchemaWitness{name: "class-unknown", bbs: bbs, class: "CREATE TABLE `class` (`classid` bigint)", rejectedTable: "class"},
	)
}

func nativeForumCurrentSchemaReadGuard(mock sqlmock.Sqlmock, witness nativeForumCurrentSchemaWitness) {
	nativeOnlineBinding(mock, "server")
	mock.ExpectQuery("SHOW CREATE TABLE `wap_bbs`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_bbs", witness.bbs))
	if witness.rejectedTable != "wap_bbs" {
		mock.ExpectQuery("SHOW CREATE TABLE `class`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("class", witness.class))
	}
}

func TestNativeForumPublicCurrentSchemaWitnessesReachRealCountAndSelect(t *testing.T) {
	for _, witness := range nativeForumCurrentSchemaWitnesses(t) {
		t.Run(witness.name, func(t *testing.T) {
			r, mock := nativeForumRepoMock(t)
			nativeForumCurrentSchemaReadGuard(mock, witness)
			q := NativeForumPublicQuery{SiteID: 1000, Search: true, Page: 1, Size: 8}
			where, args, err := nativeForumPredicate(q)
			if err != nil {
				t.Fatal(err)
			}
			mock.ExpectQuery("SELECT COUNT(*) FROM `wap_bbs` b WHERE " + where).WithArgs(args[0]).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			mock.ExpectQuery("SELECT "+nativeForumPostProjection+" FROM `wap_bbs` b WHERE "+where+" ORDER BY b.`id` DESC,b.`HangBiaoShi` ASC LIMIT ? OFFSET ?").WithArgs(args[0], int64(8), int64(0)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeForumPostColumns, ",")).AddRow(12, 1000, 7, "actual title", "author", "1001", "2026-11-16 00:00:00", 1, 9, 0, 0, 0, 0, 0, 0, 0, 0))
			got, err := r.Query(context.Background(), q)
			if err != nil || got.Total != 1 || got.Page != 1 || got.Pages != 1 || got.Size != 8 || len(got.Posts) != 1 || got.Posts[0].ID != 12 || got.Posts[0].SiteID != 1000 || len(got.Pinned) != 0 {
				t.Fatalf("current schema read=%+v err=%v", got, err)
			}
		})
	}
}

func TestNativeForumPublicCurrentSchemaRefusesTypeIndexAndUnknownBeforeCount(t *testing.T) {
	for _, witness := range nativeForumCurrentSchemaRejectedWitnesses(t) {
		t.Run(witness.name, func(t *testing.T) {
			r, mock := nativeForumRepoMock(t)
			nativeForumCurrentSchemaReadGuard(mock, witness)
			got, err := r.Query(context.Background(), NativeForumPublicQuery{SiteID: 1000, Search: true, Page: 1, Size: 8})
			if !errors.Is(err, ErrNativeForumPublic) || err.Error() != ErrNativeForumPublic.Error() || got.Total != 0 || len(got.Posts) != 0 || len(got.Pinned) != 0 {
				t.Fatalf("unwitnessed schema reached COUNT/SELECT: %+v err=%v", got, err)
			}
		})
	}
}

func TestNativeForumPublicLatestPredicateAndCallerWindow(t *testing.T) {
	root := NativeForumPublicQuery{SiteID: 1000, ClassID: 0, Latest: true, Page: 2, Size: 10}
	where, args, err := nativeForumPredicate(root)
	if err != nil || where != "b.`ischeck`=0 AND b.`userid`=?" || !slices.Equal(args, []any{int64(1000)}) {
		t.Fatalf("root latest predicate = %q %v %v", where, args, err)
	}
	child := root
	child.ClassID = 7
	where, args, err = nativeForumPredicate(child)
	want := "b.`ischeck`=0 AND b.`userid`=? AND b.`book_classid` IN (SELECT c.`classid` FROM `class` c WHERE c.`childid`=? UNION SELECT ?)"
	if err != nil || where != want || !slices.Equal(args, []any{int64(1000), int64(7), int64(7)}) {
		t.Fatalf("child latest predicate = %q %v %v", where, args, err)
	}
	r, mock := nativeForumRepoMock(t)
	nativeForumRepoGuard(t, mock)
	total := int64(25)
	root.LatestTotal = &total
	query := "SELECT " + nativeForumPostProjection + " FROM `wap_bbs` b WHERE " + "b.`ischeck`=0 AND b.`userid`=?" + " ORDER BY b.`id` DESC,b.`HangBiaoShi` ASC LIMIT ? OFFSET ?"
	mock.ExpectQuery(query).WithArgs(int64(1000), int64(10), int64(10)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeForumPostColumns, ",")))
	got, err := r.Query(context.Background(), root)
	if err != nil || got.Total != total || got.Page != 2 || got.Pages != 3 || len(got.Posts) != 0 || len(got.Pinned) != 0 {
		t.Fatalf("latest query = %+v, %v", got, err)
	}
}
