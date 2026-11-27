package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func albumBookRow() referenceUserInfoRow {
	r := referenceUserInfoRow{}
	for _, name := range strings.Split(strings.ReplaceAll(strings.ToLower(albumBookColumns), "`", ""), ",") {
		r[name] = sql.NullString{}
	}
	return r
}

func TestWAPAlbumBookViewStorageModel18AndReply8(t *testing.T) {
	r := albumBookRow()
	b, err := mapAlbumBook(r)
	if err != nil || b.ID != 0 || b.Date.Ticks != 0 || b.Title == nil || len(b.Title) != 0 {
		t.Fatal(b, err)
	}
	r["book_date"] = sql.NullString{String: "2024-11-14 17:45:01", Valid: true}
	r["id"] = sql.NullString{String: "3", Valid: true}
	r["makerid"] = sql.NullString{String: "42", Valid: true}
	b, err = mapAlbumBook(r)
	if err != nil || b.ID != 3 || b.MakerID != 42 || b.Date.Ticks == 0 {
		t.Fatal(b, err)
	}
	r["book_ext"] = sql.NullString{String: "\xff", Valid: true}
	r["book_re"] = sql.NullString{String: "bad", Valid: true}
	if _, err = mapAlbumBook(r); err == nil || errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("earlier text access must precede later number", err)
	}
	delete(r, "book_ext")
	if _, err = mapAlbumBook(r); err == nil {
		t.Fatal("missing column accepted")
	}
	r = referenceUserInfoRow{}
	for _, n := range []string{"id", "devid", "userid", "nickname", "classid", "bookid", "content", "redate"} {
		r[n] = sql.NullString{String: "1", Valid: true}
	}
	r["redate"] = sql.NullString{String: "2024-11-14 17:45:01", Valid: true}
	if reply, err := mapAlbumReply(r); err != nil || reply.ID != 1 || reply.Date.Ticks == 0 {
		t.Fatal(reply, err)
	}
	for _, name := range []string{"id", "userid", "classid", "bookid", "redate"} {
		saved := r[name]
		r[name] = sql.NullString{}
		if _, err := mapAlbumReply(r); err == nil {
			t.Fatal(name)
		}
		r[name] = saved
	}
}

func TestWAPAlbumBookViewStorageSavedBookAndClick(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	pool := &WAPBLLConnection{CommandDB: db}
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(i legacy.Text) (*WAPBLLConnection, error) { resolves++; return pool, nil }}
	b, err := r.NewAlbumBookViewBLL(legacy.TextFromString("saved"), false, true)
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("must retain provider"); return nil, nil }
	x := legacy.TextFromString
	ctx := context.Background()
	m.ExpectExec(regexp.QuoteMeta("UPDATE `wap_album` SET `book_click`=`book_click`+1 WHERE `userid`=? AND `id`=?")).WithArgs(int64(1000), int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := b.Click(ctx, x("1000"), x("3"), x("0")); err != nil {
		t.Fatal(err)
	}
	columns := strings.Split(strings.ReplaceAll(albumBookColumns, "`", ""), ",")
	values := make([]driver.Value, len(columns))
	values[0] = int64(3)
	m.ExpectQuery(regexp.QuoteMeta("SELECT " + albumBookColumns + " FROM `wap_album` WHERE `id`=? LIMIT 1")).WithArgs(int64(3)).WillReturnRows(sqlmock.NewRows(columns).AddRow(values...)).RowsWillBeClosed()
	if model, err := b.Book(ctx, 3); err != nil || model.ID != 3 || model.Image == nil {
		t.Fatal(model, err)
	}
	if err := b.Click(ctx, x("bad"), x("3"), x("0")); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal(err)
	}
	if resolves != 1 {
		t.Fatal(resolves)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAlbumBookViewStorageNavigationSeparateOrder(t *testing.T) {
	for _, reference := range []bool{false, true} {
		db, m, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		b := &WAPAlbumBookViewBLL{connection: &WAPBLLConnection{CommandDB: db}, reference: reference}
		for i, op := range []string{"<", ">"} {
			sort := "DESC"
			if i == 1 {
				sort = "ASC"
			}
			q := "SELECT `id`,`userid`,`book_classid`,`book_title` FROM `wap_album` WHERE `ishidden`=0 AND `ischeck`=0 AND `userid`=? AND `book_classid`=? AND `id`" + op + "? ORDER BY `id` " + sort + " LIMIT 1"
			m.ExpectQuery(regexp.QuoteMeta(q)).WithArgs(int64(1000), int64(886), int64(3)).WillReturnRows(sqlmock.NewRows([]string{"id", "userid", "book_classid", "book_title"}).AddRow(2+i*2, "ignored malformed", "also ignored", "[photo]")).RowsWillBeClosed()
		}
		x := legacy.TextFromString
		rewrite := 0
		out, err := b.PreNext(context.Background(), x("album-[id].html?lpage=1"), x("1000"), x("886"), x("3"), x("desc"), func() (legacy.Text, error) { rewrite++; return x("1"), nil })
		if err != nil || !strings.Contains(out.String(), "\uff3bphoto\uff3d") || !strings.HasPrefix(out.String(), "[div=nexttitle]") {
			t.Fatal(out, err)
		}
		if reference {
			if rewrite != 2 || !strings.Contains(out.String(), "album-2.html") || !strings.Contains(out.String(), "id=\"nextpre\"") {
				t.Fatal(out, rewrite)
			}
		} else if rewrite != 0 || !strings.Contains(out.String(), "&amp;id=2") || !strings.Contains(out.String(), "&gt;&gt;") {
			t.Fatal(out, rewrite)
		}
		if err := m.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPAlbumBookViewStorageRepliesFilterBeforeWindow(t *testing.T) {
	x := legacy.TextFromString
	q := auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 1, PageIndex: 2, TotalCount: 2, Fields: x("*"), OrderField: x("id"), OrderType: 1, Where: x(" devid='1000' and ischeck=0 and bookid=3")}
	p, err := planAlbumReplies(q)
	if err != nil || p.first != 2 || p.last != 1 || strings.Contains(p.query, "LIMIT") || strings.Contains(p.query, "devid`") {
		t.Fatal(p, err)
	}
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	b := &WAPAlbumBookViewBLL{connection: &WAPBLLConnection{CommandDB: db}, replies: true, reference: true}
	args := make([]driver.Value, len(p.args))
	for i := range args {
		args[i] = p.args[i]
	}
	rows := sqlmock.NewRows([]string{"id", "devid", "userid", "nickname", "classid", "bookid", "content", "redate", "ischeck", "HangBiaoShi"})
	rows.AddRow(9, "9999", "bad", "excluded", 886, 3, "ignored", "bad", 0, 0).AddRow(8, "1000 ", 42, "first", 886, 3, "discarded", "bad", 0, 0).AddRow(7, "1000", 42, "second", 886, 3, "kept", "2024-11-14 17:45:01", "not mapped", "not mapped")
	m.ExpectQuery(regexp.QuoteMeta(p.query)).WithArgs(args...).WillReturnRows(rows).RowsWillBeClosed()
	got, err := b.Replies(context.Background(), q)
	if err != nil || len(got) != 1 || got[0].ID != 7 || got[0].Content.String() != "kept" {
		t.Fatal(got, err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	q.Where = x("devid='1000' OR 1=1")
	if _, err := planAlbumReplies(q); !errors.Is(err, auth.ErrWAPAlbumBookViewPending) {
		t.Fatal(err)
	}
}

func TestWAPAlbumBookViewStorageHeadProfiles(t *testing.T) {
	x := legacy.TextFromString
	p, err := planAlbumHead(x("update [user] set headimg='album/a''b\u4e2d\U0001f600' where userid=42"))
	if err != nil || strings.Contains(p.query, "siteid") || !reflect.DeepEqual(p.args, []any{"album/a'b\u4e2d??"}) {
		t.Fatal(p, err)
	}
	for _, q := range []string{"update [user] set headimg='x' where siteid=1000 and userid=42", "update [user] set headimg='x' where userid=42;delete from user", "update [user] set headimg='x' where userid=42 OR 1=1"} {
		if _, err := planAlbumHead(x(q)); !errors.Is(err, auth.ErrWAPAlbumBookViewPending) {
			t.Fatal(q, err)
		}
	}
	for _, reference := range []bool{false, true} {
		c, m := userVisitWriteTestConnection(t)
		expectUserPersonalGuard(t, m)
		if reference {
			m.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `headimg`=? WHERE `userid`=?")).WithArgs("album/\U0001f600.jpeg", int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
			err = c.SetAlbumHead(context.Background(), x("album/\U0001f600.jpeg"), 42)
		} else {
			m.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `headimg`=? WHERE `userid`=42")).WithArgs("album/first.jpeg").WillReturnResult(sqlmock.NewResult(0, 1))
			err = (&WAPUserBLL{dal: &wapUserDAL{connection: c}}).UpdateSQLAlbumHead(context.Background(), x("update [user] set headimg='album/first.jpeg' where userid=42"))
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := m.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPAlbumBookViewStorageScopedAds(t *testing.T) {
	x := legacy.TextFromString
	source := x(wapAdShowOriginalPrefix + " and systype='album' and siteid=1000")
	if _, _, err := planWAPAdShowQuery(source); !errors.Is(err, ErrWAPAdShowStoragePending) {
		t.Fatal("expanded BBS", err)
	}
	if _, _, err := planWAPAdShowQueryFor(source, "album", false); err != nil {
		t.Fatal(err)
	}
	for _, reference := range []bool{false, true} {
		db, m, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		b := &WAPAdShowBLL{ctx: context.Background(), dal: &wapAdShowDAL{connection: &WAPBLLConnection{CommandDB: db}}}
		command := source
		if reference {
			command = append(append(legacy.Text{}, source...), x(" order by id desc")...)
		}
		query, args, err := planWAPAdShowQueryFor(command, "album", reference)
		if err != nil {
			t.Fatal(err)
		}
		rows := sqlmock.NewRows(strings.Split(wapAdShowColumns, ",")).AddRow(100, 1000, "bbs", "ignored", "", "", "", 0).AddRow(9, 1000, "ALBUM ", "new", "down", "top3", "down3", 0)
		if reference {
			rows.AddRow(8, 1000, "album", "old", "", "", "", 0)
		}
		m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(args[0].(driver.Value)).WillReturnRows(rows).RowsWillBeClosed()
		model, err := b.GetAlbumModelBySQL(x(" and systype='album' and siteid=1000"), reference)
		if err != nil || model == nil {
			t.Fatal(model, err)
		}
		if err := m.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPAlbumBookViewStorageRestoredHeadDDLAndWrites(t *testing.T) {
	raw, err := os.ReadFile("testdata/registration_native_user_show_create_20261108.sql")
	if err != nil {
		t.Fatal(err)
	}
	ddl := string(raw)
	if userVisitWriteDDLProven(ddl) || !albumHeadDDLProven(ddl) {
		t.Fatal("restored 70-column profile must be scoped to Album")
	}
	for _, broken := range []string{
		strings.Replace(ddl, "`headimg` varchar(100)", "`headimg` varchar(101)", 1),
		strings.Replace(ddl, "`actionState`", "`unexpected`", 1),
		strings.Replace(ddl, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
	} {
		if albumHeadDDLProven(broken) {
			t.Fatal("accepted changed original schema")
		}
	}
	for _, reference := range []bool{false, true} {
		c, m := userVisitWriteTestConnection(t)
		m.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536))
		m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", ddl))
		m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
		m.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
		if reference {
			m.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `headimg`=? WHERE `userid`=?")).WithArgs("album/\U0001f600.jpeg", int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
			err = c.SetAlbumHead(context.Background(), legacy.TextFromString("album/\U0001f600.jpeg"), 42)
		} else {
			m.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `headimg`=? WHERE `userid`=42")).WithArgs("album/first.jpeg").WillReturnResult(sqlmock.NewResult(0, 1))
			err = (&WAPUserBLL{dal: &wapUserDAL{connection: c}}).UpdateSQLAlbumHead(context.Background(), legacy.TextFromString("update [user] set headimg='album/first.jpeg' where userid=42"))
		}
		if err != nil {
			t.Fatal(err)
		}
		if err = m.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
