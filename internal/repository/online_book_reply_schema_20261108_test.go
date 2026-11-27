package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func onlineReplySchema20261108(t *testing.T, table string) string {
	t.Helper()
	switch table {
	case "user":
		return onlineVisitSchema(t, table)
	case "wap_bbs":
		return onlineBBSViewSchema(t)
	}
	want := map[string]string{
		"wap_bbsre":   "A56C5DEE58AD9BE8B479069FB253C00D2C7BD604939328B7CFAAE00ED6DC6A7A",
		"wap_message": "720AECCE579C4E5D2CAD52428113FB955AD2D427075094BD17B271B4F7ED9413",
	}[table]
	raw, err := os.ReadFile("testdata/online_reply_" + table + "_20261108.sql")
	if err != nil || want == "" {
		t.Fatal("missing full saved reply schema", table, err)
	}
	ddl := strings.TrimSuffix(string(raw), "\n")
	if fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) != want {
		t.Fatal("complete saved reply DDL differs", table)
	}
	return ddl
}

func TestOnlineBookReplySchemas20261108(t *testing.T) {
	profiles := []struct {
		table          string
		proven, shared func(string) bool
	}{
		{"wap_bbsre", bookReplyAddDDLProven, replyAddDDLProven},
		{"wap_message", bookReplyMessageDDLProven, wapBookReplyMessageDDLProven},
		{"wap_bbs", bookReplyPostDDLProven, wapBBSXiNuHanDDLProven},
		{"user", bookReplyRewardDDLProven, userVisitWriteDDLProven},
	}
	for _, profile := range profiles {
		t.Run(profile.table, func(t *testing.T) {
			ddl := onlineReplySchema20261108(t, profile.table)
			if !profile.proven(ddl) || profile.shared(ddl) {
				t.Fatal("restored command profile rejected or shared guard widened")
			}
			for _, allocator := range []string{"1", "777", "9223372036854775807"} {
				if !profile.proven(userVisitWriteAutoIncrement.ReplaceAllString(ddl, "AUTO_INCREMENT="+allocator)) {
					t.Fatal("identity-only counter normalization changed", allocator)
				}
			}
			without := userVisitWriteAutoIncrement.ReplaceAllString(ddl, "")
			without = strings.Replace(without, "ENGINE=InnoDB  DEFAULT", "ENGINE=InnoDB DEFAULT", 1)
			if !profile.proven(without) || profile.proven(ddl+"\n") {
				t.Fatal("empty allocator option or exact full-DDL boundary changed")
			}
			for _, mutation := range [][2]string{
				{"bigint", "bigint unsigned"}, {"DEFAULT NULL", "NOT NULL"},
				{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
				{"CREATE TABLE", "CREATE TEMPORARY TABLE"},
				{" (\n", " (\n  `unexpected` bigint DEFAULT NULL,\n"},
			} {
				changed := strings.Replace(ddl, mutation[0], mutation[1], 1)
				if changed == ddl || profile.proven(changed) {
					t.Fatal("full structure mutation admitted", mutation[0])
				}
			}
		})
	}
	for _, item := range []struct{ table, from, to string }{
		{"wap_bbsre", "`redate` datetime DEFAULT NULL", "`redate` datetime DEFAULT CURRENT_TIMESTAMP"},
		{"wap_bbsre", "`book_top` smallint", "`book_top` int"},
		{"wap_bbsre", "UNIQUE KEY `PK_id`", "KEY `PK_id`"},
		{"wap_message", "`addtime` datetime", "`addtime` datetime(3)"},
		{"wap_message", "`isnew` smallint DEFAULT '1'", "`isnew` smallint DEFAULT '0'"},
		{"wap_message", "KEY `PK_touserid` (`touserid`)", "KEY `PK_touserid` (`userid`)"},
	} {
		ddl := onlineReplySchema20261108(t, item.table)
		changed := strings.Replace(ddl, item.from, item.to, 1)
		if changed == ddl || onlineBookReplyInsertDDLProven(item.table, changed) {
			t.Fatal("reply-specific date/default/index mutation admitted", item)
		}
	}
	if onlineBookReplyInsertDDLProven("user", onlineReplySchema20261108(t, "user")) ||
		onlineBookReplyInsertDDLProven("", "") || !bookReplyAddDDLProven(replyAddMappedDDL) ||
		!bookReplyMessageDDLProven(wapBookReplyMessageMappedDDL) {
		t.Fatal("table scope or old insert profile changed")
	}
	for _, item := range []struct {
		path   string
		proven func(string) bool
	}{
		{"testdata/mysql_wap_bbs_xinuhan_ddl.txt", bookReplyPostDDLProven},
		{"testdata/mysql_wap_user_write_ddl.txt", bookReplyRewardDDLProven},
	} {
		raw, err := os.ReadFile(item.path)
		if err != nil || !item.proven(strings.TrimRight(string(raw), "\r\n")) {
			t.Fatal("old bounded update profile lost", item.path, err)
		}
	}
}

func expectOnlineReplyMetadata20261108(t *testing.T, mock sqlmock.Sqlmock, table string, triggers int) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).
		WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, onlineReplySchema20261108(t, table))).RowsWillBeClosed()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).
		WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT TRIGGER ON `fixture`.`" + table + "` TO `fixture`@`localhost`")).RowsWillBeClosed()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'")).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(triggers)).RowsWillBeClosed()
}

func expectOnlineReplyGuard20261108(t *testing.T, mock sqlmock.Sqlmock, table string, triggers int) {
	t.Helper()
	if table == "wap_bbs" {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()")).
			WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "db", "role"}).AddRow("STRICT_TRANS_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE")).RowsWillBeClosed()
	} else {
		mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).
			WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "db", "role"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "2026-11-08 12:00:00.123456", "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE")).RowsWillBeClosed()
	}
	expectOnlineReplyMetadata20261108(t, mock, table, triggers)
	if table == "wap_message" && triggers == 0 {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).
			WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1)).RowsWillBeClosed()
	}
}

func expectOnlineReplyTypedGuard20261108(t *testing.T, mock sqlmock.Sqlmock, triggers int) {
	t.Helper()
	mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT @@session.sql_mode").
		WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "db", "roles", "increment", "offset", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE", 1, 1, 67108864)).RowsWillBeClosed()
	expectOnlineReplyMetadata20261108(t, mock, "wap_bbsre", triggers)
	if triggers == 0 {
		mock.ExpectQuery("SELECT AUTO_INCREMENT FROM information_schema.TABLES").
			WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(1)).RowsWillBeClosed()
	}
}

func expectOnlineReplyPrivilege20261108(mock sqlmock.Sqlmock, table, privilege string) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"db"}).AddRow("fixture")).RowsWillBeClosed()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT " + privilege + " ON `fixture`.`" + table + "` TO `fixture`@`localhost`")).RowsWillBeClosed()
}

func TestOnlineBookReplyTypedSavedConnection20261108(t *testing.T) {
	for _, mode := range []string{"success", "trigger", "missing-insert"} {
		t.Run(mode, func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			c.CommandDB.SetMaxOpenConns(1)
			decoy, _ := userVisitReadTestConnection(t)
			c.Users.DB = decoy.CommandDB
			params := replyTypedParameters(t, replyTypedModel())
			params[5].Value = legacy.Text(nil)
			triggers := 0
			if mode == "trigger" {
				triggers = 1
			}
			expectOnlineReplyTypedGuard20261108(t, mock, triggers)
			if triggers == 0 {
				privilege := "INSERT"
				if mode == "missing-insert" {
					privilege = "TRIGGER"
				}
				expectOnlineReplyPrivilege20261108(mock, "wap_bbsre", privilege)
			}
			err := c.CheckBBSReplyAddProfile(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), params)
			if value, ok := params[5].Value.(legacy.Text); !ok || value != nil {
				t.Fatal("admission mutated actual captured parameter container")
			}
			if mode != "success" {
				if err == nil {
					t.Fatal("trigger/privilege rejection lost")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			planned := replyTypedParameters(t, replyTypedModel())
			planned[5].Value = legacy.Text(nil)
			plan, err := planWAPBBSReplyAdd(1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), planned)
			if err != nil || len(plan.args) != 13 || plan.args[6] != "2024-02-29 12:35:00" || plan.args[5] != nil {
				t.Fatal("original13 parameters/date changed", plan, err)
			}
			values := make([]driver.Value, len(plan.args))
			for i, v := range plan.args {
				values[i] = v
			}
			expectOnlineReplyTypedGuard20261108(t, mock, 0)
			mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(values...).WillReturnResult(sqlmock.NewResult(999, 1))
			mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(77)).RowsWillBeClosed()
			id, err := c.ExecuteWAPBBSReplyAdd(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), params)
			if err != nil || !reflect.DeepEqual(id, int64(77)) {
				t.Fatal("saved typed session/native identity changed", id, err)
			}
			if _, ok := params[5].Value.(*auth.WAPCountDBNull); !ok {
				t.Fatal("real ExecuteScalar preparation no longer mutates original parameter")
			}
		})
	}
}

func TestOnlineBookReplyAdmission20261108(t *testing.T) {
	for _, mode := range []string{"with-message", "without-message", "missing-update", "trigger"} {
		t.Run(mode, func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			bll := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
			mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0")).WillReturnResult(sqlmock.NewResult(0, 0))
			triggers := 0
			if mode == "trigger" {
				triggers = 1
			}
			expectOnlineReplyGuard20261108(t, mock, "wap_bbs", triggers)
			if triggers == 0 {
				expectOnlineReplyPrivilege20261108(mock, "wap_bbs", "UPDATE")
				if mode != "without-message" {
					expectOnlineReplyGuard20261108(t, mock, "wap_message", 0)
					expectOnlineReplyPrivilege20261108(mock, "wap_message", "INSERT")
					mock.ExpectQuery("SELECT AUTO_INCREMENT FROM information_schema.TABLES").WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(1)).RowsWillBeClosed()
				}
				expectOnlineReplyGuard20261108(t, mock, "user", 0)
				privilege := "UPDATE"
				if mode == "missing-update" {
					privilege = "TRIGGER"
				}
				expectOnlineReplyPrivilege20261108(mock, "user", privilege)
			}
			err := bll.CheckBookReplyWriteProfile(context.Background(), mode != "without-message")
			if (mode == "trigger" || mode == "missing-update") != (err != nil) {
				t.Fatal("admission gate changed", mode, err)
			}
		})
	}
}

func TestOnlineBookReplyContinuation20261108(t *testing.T) {
	sources := []string{
		"update [wap_bbs] set book_re=book_re+1 ,reDate='2026/11/8 12:00:00' where id=1",
		"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,17,'fixture','title','content',18,0)",
		"update [user] set [money]=([money]+0),expR=expR+0 where userid=17",
	}
	for fail := 0; fail <= 3; fail++ {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			decoy, _ := userVisitReadTestConnection(t)
			c.Users.DB = decoy.CommandDB
			bll := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
			cause := errors.New("owned continuation error")
			completed := 0
			for i, source := range sources {
				plan, err := planWAPBookReplyWrite(legacy.TextFromString(source))
				if err != nil {
					t.Fatal(err)
				}
				if plan.table == "wap_message" && (!strings.Contains(plan.query, "`addtime`") || !strings.Contains(plan.query, visitSmallClockSQL("CURRENT_TIMESTAMP(6)"))) {
					t.Fatal("notification explicit original clock omitted")
				}
				expectOnlineReplyGuard20261108(t, mock, plan.table, 0)
				values := make([]driver.Value, len(plan.args))
				for j, v := range plan.args {
					values[j] = v
				}
				expect := mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(values...)
				if fail == i+1 {
					expect.WillReturnError(cause)
				} else {
					expect.WillReturnResult(driver.RowsAffected(0))
				}
				n, err := bll.UpdateWAPBookReplySQL(context.Background(), legacy.TextFromString(source))
				if fail == i+1 {
					if !errors.Is(err, cause) {
						t.Fatal(err)
					}
					break
				}
				if err != nil || n != 0 {
					t.Fatal("zero reward/matched count changed", n, err)
				}
				completed++
			}
			want := 3
			if fail > 0 {
				want = fail - 1
			}
			if completed != want {
				t.Fatal("independent command prefix changed", completed, want)
			}
		})
	}
}
