package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceUserInfoCells(t *testing.T) [48]sql.NullString {
	t.Helper()
	f, _ := userInfoFixtures(t)
	var cells [48]sql.NullString
	for i, c := range f[0].Row {
		if c.Value == nil {
			continue
		}
		value := *c.Value
		if c.Type == "datetime" {
			value = strings.ReplaceAll(value, "T", " ")
		}
		cells[i] = sql.NullString{String: value, Valid: true}
	}
	for i, value := range []string{"12", "34", "2026-11-09 12:34:56.123", "0", "5"} {
		cells[43+i] = sql.NullString{String: value, Valid: true}
	}
	return cells
}

func referenceUserInfoSQLRows(cells [48]sql.NullString) *sqlmock.Rows {
	names, values := make([]string, 48), make([]driver.Value, 48)
	for i, c := range cells {
		names[i] = fmt.Sprintf("column%d", i)
		if c.Valid {
			values[i] = c.String
		}
	}
	return sqlmock.NewRows(names).AddRow(values...)
}

func TestWAPReferenceUserInfoRestoredView(t *testing.T) {
	raw, err := os.ReadFile("../../reference/online-database-20261108-original-objects/UserVO_View.sql")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ToLower(string(raw))
	s = s[strings.Index(s, "select "):]
	s = strings.NewReplacer("dbo.[user].", "u.", "dbo.[fcount].", "f.", "dbo.wap2_smalltype.", "s.", "dbo.[user]", "user u", "dbo.wap2_smalltype", "wap2_smalltype s", "[fcount]", "fcount").Replace(s)
	s = normalizeUASQL(s)
	s = strings.Replace(s, "datediff(dd,u.mybanktime,getdate())", "datediff(?,u.mybanktime)", 1)
	s = strings.Replace(s, "isnull(s.subclassname,'')", "ifnull(s.subclassname,'')", 1)
	s = strings.Replace(s, "select top 1 userid from fcount where f.userid=u.userid", "select 1 from fcount f where f.userid=u.userid", 1)
	if s != normalizeUASQL(referenceUserInfoView) {
		t.Fatalf("restored view changed beyond dialect/aliases/clock:\n%s\n%s", s, normalizeUASQL(referenceUserInfoView))
	}
	if !strings.HasSuffix(referenceUserInfoByID, "WHERE siteid=? AND userid=? LIMIT 1") || strings.Contains(referenceUserInfoByID, "ORDER BY") {
		t.Fatal("changed original unordered site-scoped TOP 1")
	}
}

func TestWAPReferenceUserInfoHydrationAndOldProfileIsolation(t *testing.T) {
	cells := referenceUserInfoCells(t)
	cells[4] = sql.NullString{String: "&/[nick]\u3000'<>\U0001f600", Valid: true}
	cells[27] = sql.NullString{String: "[remark]", Valid: true}
	cells[15] = sql.NullString{String: "[city]", Valid: true}
	model, err := decodeReferenceUserInfo(cells, 1001, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if model.Nickname.String() != "\uff06\uff5c\uff3bnick\uff3d\u7a7a\u683c\u2019\u300a\u300b\U0001f600" || model.Remark.String() != "\uff3bremark\uff3d" || model.City.String() != "city" {
		t.Fatal("reference getter/mapper replacements differ")
	}
	if model.BBSCount != 12 || model.BBSReplyCount != 34 || model.TJCount != 5 || model.ActionState.String() != "0" || model.ActionTime.Nanosecond() != 0 || model.ActionTime.Second() != 56 {
		t.Fatal("reference appended fields/date hydration differs")
	}
	var oldCells [43]sql.NullString
	copy(oldCells[:], cells[:43])
	old, err := decodeUserInfo(oldCells, 1001, 1000)
	if err != nil || old.Nickname.String() != "\uff06/nick\u3000'<>\U0001f600" || old.Remark.String() != "[remark]" {
		t.Fatal("reference profile leaked into first-package account hydration", err)
	}
	cells[39] = sql.NullString{}
	cells[43], cells[44], cells[45], cells[46], cells[47] = sql.NullString{}, sql.NullString{}, sql.NullString{}, sql.NullString{}, sql.NullString{}
	model, err = decodeReferenceUserInfo(cells, 1001, 1000)
	if err != nil || model.ZoneCount != 0 || model.BBSCount != 0 || model.ActionState.String() != "0" || model.ActionTime.Year() != 1 {
		t.Fatal("reference nullable default differs", err)
	}
	oldCells[39] = sql.NullString{}
	if _, err := decodeUserInfo(oldCells, 1001, 1000); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("old required ZoneCount was made optional", err)
	}
}

func TestWAPReferenceUserInfoAppendedFieldFailureOrder(t *testing.T) {
	for _, tc := range []struct {
		index int
		name  string
	}{{43, "bbsCount"}, {44, "bbsReCount"}, {45, "actionTime"}, {47, "TJCount"}} {
		t.Run(tc.name, func(t *testing.T) {
			cells := referenceUserInfoCells(t)
			for _, i := range []int{43, 44, 45, 47} {
				if i >= tc.index {
					cells[i] = sql.NullString{String: "bad", Valid: true}
				}
			}
			got, err := decodeReferenceUserInfo(cells, 1001, 1000)
			var column *UserInfoColumnError
			if got != nil || !errors.As(err, &column) || column.Column != tc.name {
				t.Fatal("conversion order or partial model escaped", err)
			}
		})
	}
}

func TestWAPReferenceUserInfoSavedBLLAndParameters(t *testing.T) {
	repo, mock := testRepo(t)
	clocks := 0
	runtime := NewWAPBLLRuntime(repo, func() time.Time { clocks++; return time.Date(2026, 11, 9, 12, 0, 0, 0, legacy.Shanghai()) })
	b, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(referenceUserInfoByID).WithArgs("2026-11-09", int64(1000), int64(1001)).WillReturnRows(referenceUserInfoSQLRows(referenceUserInfoCells(t)))
	got, err := b.GetReferenceUserInfo(context.Background(), legacy.TextFromString(" +001001 "), legacy.TextFromString("1000"))
	if err != nil || got.UserID != 1001 || got.SiteID != 1000 || clocks != 1 {
		t.Fatal("saved BLL query", err)
	}
	_, err = b.GetReferenceUserInfo(context.Background(), legacy.TextFromString("bad"), legacy.TextFromString("9223372036854775808"))
	var parameter *WAPBLLParameterError
	if !errors.As(err, &parameter) || parameter.Parameter != "@siteid" || clocks != 1 {
		t.Fatal("parameter/clock order", err)
	}
	mock.ExpectQuery(referenceUserInfoByID).WithArgs("2026-11-09", int64(1000), int64(9)).WillReturnRows(sqlmock.NewRows([]string{"userid"}))
	got, err = b.GetReferenceUserInfo(context.Background(), legacy.TextFromString("9"), legacy.TextFromString("1000"))
	if got != nil || err != nil {
		t.Fatal("empty user result", err)
	}
	mock.ExpectClose()
	if err := repo.DB.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = b.GetReferenceUserInfo(context.Background(), legacy.TextFromString("bad"), legacy.TextFromString("bad"))
	if err == nil || errors.As(err, &parameter) || clocks != 2 {
		t.Fatal("open must precede ID conversion", err)
	}
}

func TestWAPReferenceUserInfoSummarySQL(t *testing.T) {
	for _, tc := range []struct {
		kind, where, table, view, predicate string
		size                                int64
	}{
		{"wap_log", "  siteid=1000 and oper_userid=1001 and oper_type=1", "wap_log", "wap_log", "`siteid`=? AND `oper_userid`=? AND `oper_type`=1", 3},
		{"wap_rizhi", "ischeck=0 and ishidden=0 and book_type=0 and userid=1000 and makerid=1001", "wap_rizhi", "wap_rizhi_view", "`ischeck`=0 AND `ishidden`=0 AND `book_type`=0 AND `userid`=? AND `makerid`=?", 3},
		{"wap_album", " ischeck=0 and ishidden=0  and userid=1000 and makerid=1001", "wap_album", "wap_album_view", "`ischeck`=0 AND `ishidden`=0 AND `userid`=? AND `makerid`=?", 4},
		{"wap2_userGuessBook", " ischeck=0 and siteid=1000 and userid=1001", "wap2_userguessbook", "wap2_userguessbook", "`ischeck`=0 AND `siteid`=? AND `userid`=?", 3},
		{"wap_friends", "siteid=1000 and friendtype=0 and frienduserid=1001", "wap_friends", "wap_friends", "`siteid`=? AND `friendtype`=0 AND `frienduserid`=?", 3},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			repo, mock := testRepo(t)
			b := &WAPReferenceUserInfoBLL{connection: &WAPBLLConnection{CommandDB: repo.DB}, kind: tc.kind}
			mock.ExpectQuery("SELECT COUNT(*) FROM `"+tc.table+"` WHERE "+tc.predicate).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
			count, err := b.Count(context.Background(), legacy.TextFromString(tc.where))
			if err != nil || count != 2 {
				t.Fatal(count, err)
			}
			if tc.kind == "wap_friends" {
				return
			}
			for _, total := range []int64{0, 2, 100} {
				query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `" + tc.view + "` WHERE " + tc.predicate + " ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT ?) AS ui_inner ORDER BY `id` ASC,`HangBiaoShi` DESC LIMIT ?) AS ui_outer ORDER BY `id` DESC,`HangBiaoShi` ASC"
				mock.ExpectQuery(query).WithArgs(int64(1000), int64(1001), tc.size, min(tc.size, total)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
				list, err := b.List(context.Background(), auth.WAPReferenceUserInfoListQuery{Size: tc.size, Page: 1, Total: total, Where: legacy.TextFromString(tc.where), Fields: legacy.TextFromString("*"), Order: legacy.TextFromString("id"), Direction: 1})
				if err != nil || list != nil {
					t.Fatal("empty original DAL list is null", err)
				}
			}
		})
	}
}

func referenceUserInfoTestRow(kind string) referenceUserInfoRow {
	r := referenceUserInfoRow{}
	for _, name := range strings.Fields("id siteid userid oper_userid oper_type book_classid book_click ischeck book_re book_type ishidden makerid book_good money expr smalltype fromuserid frienduserid rank friendtype hangbiaoshi") {
		r[name] = sql.NullString{String: "7", Valid: true}
	}
	for _, name := range strings.Fields("oper_nickname log_info oper_ip classname book_title book_content book_img book_file sex city headimg idname isonline nickname book_author fromnickname content friendusername friendnickname") {
		r[name] = sql.NullString{String: name, Valid: true}
	}
	for _, name := range strings.Fields("oper_time book_date addtime") {
		r[name] = sql.NullString{String: "2026-11-09 12:34:56.123", Valid: true}
	}
	return r
}

func TestWAPReferenceUserInfoSummaryMapsAllDALFields(t *testing.T) {
	for _, tc := range []struct{ kind, required, optional, text, date string }{
		{"wap_log", "id siteid oper_userid", "oper_type", "oper_nickname log_info oper_ip", "oper_time"},
		{"wap_rizhi", "userid book_classid id book_click ischeck book_re book_type", "ishidden makerid book_good money expr", "classname book_title book_content book_img book_file sex city headimg idname isonline nickname", "book_date"},
		{"wap_album", "userid book_classid id ischeck book_click", "ishidden smalltype", "classname book_title book_author book_img book_file", "book_date"},
		{"wap2_userGuessBook", "id siteid userid fromuserid ischeck", "", "fromnickname content", "addtime"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			base := referenceUserInfoTestRow(tc.kind)
			got, err := mapReferenceUserInfoItem(tc.kind, base)
			if err != nil || got.ID != 7 {
				t.Fatal("valid DAL mapping", err)
			}
			for _, name := range strings.Fields(tc.required + " " + tc.optional + " " + tc.text + " " + tc.date) {
				r := maps.Clone(base)
				delete(r, name)
				if _, err := mapReferenceUserInfoItem(tc.kind, r); err == nil {
					t.Errorf("ignored missing DAL field %s", name)
				}
			}
			for _, name := range strings.Fields(tc.required + " " + tc.date) {
				r := maps.Clone(base)
				r[name] = sql.NullString{}
				if _, err := mapReferenceUserInfoItem(tc.kind, r); err == nil {
					t.Errorf("ignored required null %s", name)
				}
			}
			for _, name := range strings.Fields(tc.optional + " " + tc.text) {
				r := maps.Clone(base)
				r[name] = sql.NullString{}
				if _, err := mapReferenceUserInfoItem(tc.kind, r); err != nil {
					t.Errorf("rejected optional/ToString null %s: %v", name, err)
				}
			}
			for _, name := range strings.Fields(tc.required + " " + tc.optional) {
				r := maps.Clone(base)
				r[name] = sql.NullString{String: "9223372036854775808", Valid: true}
				if _, err := mapReferenceUserInfoItem(tc.kind, r); !errors.Is(err, legacy.ErrCLROverflow) {
					t.Errorf("ignored numeric overflow %s: %v", name, err)
				}
			}
		})
	}
}

func TestWAPReferenceUserInfoSummaryGuardsAndRowErrors(t *testing.T) {
	for _, raw := range []string{"siteid=1000", "  siteid=01000 and oper_userid=1001 and oper_type=1", "  siteid=1000 and oper_userid=1001 and oper_type=1 OR 1=1"} {
		if _, _, err := referenceUserInfoWhere("wap_log", legacy.TextFromString(raw)); err == nil {
			t.Fatal("arbitrary SQL accepted")
		}
	}
	repo, mock := testRepo(t)
	b := &WAPReferenceUserInfoBLL{connection: &WAPBLLConnection{CommandDB: repo.DB}, kind: "wap_log"}
	q := auth.WAPReferenceUserInfoListQuery{Size: 3, Page: 1, Total: 3, Where: legacy.TextFromString("  siteid=1000 and oper_userid=1001 and oper_type=1"), Fields: legacy.TextFromString("*"), Order: legacy.TextFromString("id"), Direction: 1}
	for _, field := range []string{"size", "page", "total", "fields", "order", "direction"} {
		bad := q
		switch field {
		case "size":
			bad.Size = 4
		case "page":
			bad.Page = 2
		case "total":
			bad.Total = 2147483648
		case "fields":
			bad.Fields = legacy.TextFromString("id")
		case "order":
			bad.Order = legacy.TextFromString("other")
		case "direction":
			bad.Direction = 0
		}
		if _, err := b.List(context.Background(), bad); err == nil {
			t.Error("invalid query", field)
		}
	}
	conn, err := repo.DB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	failure := errors.New("late row failure")
	mock.ExpectQuery("SELECT rows").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1).AddRow(2).RowError(1, failure))
	rows, err := readReferenceUserInfoRows(context.Background(), conn, "SELECT rows")
	if rows != nil || !errors.Is(err, failure) {
		t.Fatal("partial dataset escaped", err)
	}
	mock.ExpectQuery("SELECT duplicate").WillReturnRows(sqlmock.NewRows([]string{"ID", "id"}).AddRow(1, 2))
	if _, err := readReferenceUserInfoRows(context.Background(), conn, "SELECT duplicate"); err == nil {
		t.Fatal("ambiguous result was accepted")
	}
}

func TestWAPReferenceUserInfoFriendTwoReadsAndMappingOrder(t *testing.T) {
	repo, mock := testRepo(t)
	b := &WAPReferenceUserInfoBLL{connection: &WAPBLLConnection{CommandDB: repo.DB}, kind: "wap_friends"}
	mock.ExpectQuery("SELECT `id` FROM `wap_friends` WHERE `siteid`=? AND `userid`=? AND `friendtype`=? AND `frienduserid`=? LIMIT 1").WithArgs(int64(1000), int64(1001), int32(0), int64(1002)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	names := strings.Split("id,siteid,userid,frienduserid,friendusername,friendnickname,rank,addtime,friendtype,HangBiaoShi", ",")
	mock.ExpectQuery("SELECT `id`,`siteid`,`userid`,`frienduserid`,`friendusername`,`friendnickname`,`rank`,`addtime`,`friendtype`,`HangBiaoShi` FROM `wap_friends` WHERE `id`=? LIMIT 1").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows(names).AddRow(7, 1000, 1001, 1002, "remark", "name", 1, "2026-11-09 12:34:56.123", 0, 9))
	got, err := b.Friend(context.Background(), 1000, 1001, 0, 1002)
	if err != nil || got.ID != 7 || got.FriendUsername.String() != "remark" || got.HangBiaoShi != 9 {
		t.Fatal(got, err)
	}
	base := referenceUserInfoTestRow("wap_friends")
	for i, name := range names {
		r := maps.Clone(base)
		for _, suffix := range names[i:] {
			delete(r, strings.ToLower(suffix))
		}
		_, err := mapReferenceUserInfoFriend(r)
		var col *UserInfoColumnError
		var missing *auth.WAPCounterDataColumnError
		if errors.As(err, &col) {
			if col.Column != name {
				t.Errorf("first failed field %s got %s", name, col.Column)
			}
		} else if !errors.As(err, &missing) || missing.Name.String() != name {
			t.Errorf("first failed field %s: %v", name, err)
		}
	}
	for _, name := range names {
		base[strings.ToLower(name)] = sql.NullString{}
	}
	empty, err := mapReferenceUserInfoFriend(base)
	if err != nil || empty == nil || empty.ID != 0 || empty.FriendUsername == nil {
		t.Fatal("nullable friend defaults", err)
	}
}

func TestWAPReferenceUserInfoBackgroundClanAndClass(t *testing.T) {
	repo, mock := testRepo(t)
	c := &WAPBLLConnection{CommandDB: repo.DB}
	txt := legacy.TextFromString
	for _, tc := range []struct {
		input any
		want  string
	}{{nil, "/background/sysimg/1.jpg"}, {"", "/background/sysimg/1.jpg"}, {"background/member.jpg", "/background/member.jpg"}, {"/already.jpg", "//already.jpg"}} {
		mock.ExpectQuery(referenceUserInfoBackgroundSQL).WithArgs(int64(1001), int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"bgimage"}).AddRow(tc.input))
		got, err := c.ReferenceUserInfoBackground(context.Background(), txt("1000"), txt("1001"))
		if err != nil || got.String() != tc.want {
			t.Fatal(got, err)
		}
	}
	got, err := c.ReferenceUserInfoBackground(context.Background(), txt("bad"), txt("1001"))
	if err != nil || got.String() != "/background/sysimg/1.jpg" {
		t.Fatal(got, err)
	}
	mock.ExpectQuery(referenceUserInfoClanSQL).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"id", "clan_name"}).AddRow(9, "<clan>").AddRow(3, nil))
	clan, err := c.ReferenceUserInfoClan(context.Background(), 1000, 1001)
	if err != nil || !reflect.DeepEqual(clan, [][2]legacy.Text{{txt("9"), txt("<clan>")}, {txt("3"), txt("")}}) {
		t.Fatal("clan order/raw text", err)
	}
	mock.ExpectQuery(referenceUserInfoClassSQL).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "adminusername"}).AddRow(8, "first", "1001|2").AddRow(9, "skip", "11001").AddRow(3, "second", "|1001|").AddRow(1, "third", "1001"))
	got, err = c.ReferenceUserInfoClassAdmin(context.Background(), txt("/"), txt("s"), txt("1000"), txt("1001"))
	want := "<a href=\"/wapindex.aspx?siteid=1000&amp;classid=8&amp;sid=s\">first</a> <a href=\"/wapindex.aspx?siteid=1000&amp;classid=3&amp;sid=s\">second</a><br/><a href=\"/wapindex.aspx?siteid=1000&amp;classid=1&amp;sid=s\">third</a> <br/>"
	if err != nil || got.String() != want {
		t.Fatal("class list order/pipes/separators", got.String(), err)
	}
}
