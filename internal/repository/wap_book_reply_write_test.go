package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/legacy"
)

func TestWAPBookReplyContinuationPlans(t *testing.T) {
	for _, c := range []struct {
		source, table string
		args          []any
	}{
		{"update [wap_bbs] set book_re=book_re+1  where id=101", "wap_bbs", []any{"101"}},
		{"update [wap_bbs] set book_re=book_re+1 ,reDate='2026/11/1 9:02:03' where id=-1", "wap_bbs", []any{"2026-11-01 09:02:03", "-1"}},
		{"update [wap_bbs] set book_re=book_re+1 ,freeleftmoney=freeleftmoney - 7  where id=101", "wap_bbs", []any{"7", "101"}},
		{"update [wap_bbs] set book_re=book_re+1 ,reDate='1753/1/1 0:00:00',freeleftmoney=freeleftmoney - 9223372036854775807  where id=101", "wap_bbs", []any{"1753-01-01 00:00:00", "9223372036854775807", "101"}},
		{"update [user] set [money]=([money]+-7),expR=expR+-5 where userid=23", "user", []any{"-7", "-5", "23"}},
		{"update [user] set [money]=([money]+0),expR=expR+  +0002 where userid=23", "user", []any{"0", "+0002", "23"}},
		{"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,23,'a''b','title','content',99,0)", "wap_message", []any{"1000", "23", "a'b", "title", "content", "99", "0"}},
	} {
		plan, err := planWAPBookReplyWrite(legacy.TextFromString(c.source))
		if err != nil || plan.table != c.table || !reflect.DeepEqual(plan.args, c.args) || plan.insert != (c.table == "wap_message") {
			t.Fatal(c.source, plan, err)
		}
		if c.table != "wap_message" && strings.Contains(strings.ToLower(plan.query), "siteid") {
			t.Fatal("original id-only predicate acquired site isolation", plan)
		}
		if c.table == "wap_message" && (!strings.Contains(plan.query, "`addtime`") || !strings.Contains(plan.query, "CURRENT_TIMESTAMP(6)")) {
			t.Fatal("message original SMALLDATETIME default bypassed", plan)
		}
	}
}

func TestWAPBookReplyContinuationUnverifiedSQLStaysPending(t *testing.T) {
	for _, source := range []string{
		"update [user] set [money]=([money]+1),expR=expR+1.5 where userid=23",
		"update [user] set [money]=([money]+1),expR=expR+1e2 where userid=23",
		"update [user] set [money]=([money]+1),expR=expR+NULL where userid=23",
		"update [user] set [money]=([money]+1),expR=expR+1--2 where userid=23",
		"update [user] set [money]=([money]+1),expR=expR+9223372036854775808 where userid=23",
		"update [user] set [money]=([money]+1),expR=expR+1 where siteid=1000 and userid=23",
		"update [wap_bbs] set book_re=book_re+1 ,reDate='1752/12/31 23:59:59' where id=1",
		"update [wap_bbs] set book_re=book_re+1 ,reDate='2026/11/01 9:02:03' where id=1",
		"update [wap_bbs] set book_re=book_re+1 ,freeleftmoney=freeleftmoney - -1 where id=1",
		"update [wap_bbs] set book_re=book_re+1 ,reDate='2026/11/1 9:02:03',reDate='2026/11/1 9:02:03' where id=1",
		"update [wap_bbs] set book_re=book_re+1 where id=1;select 1",
		"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,23,'a'b','t','c',99,0)",
		"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,23,N'a','t','c',99,0)",
		"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,23,'a','t','c','99',0)",
		"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,23,'" + strings.Repeat("x", 51) + "','t','c',99,0)",
	} {
		if _, err := planWAPBookReplyWrite(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBookReplyWritePending) || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("unsupported SQL received fabricated CLR parsing/storage", source, err)
		}
	}
}

func TestWAPBookReplyContinuationNonNLiteral(t *testing.T) {
	for _, value := range []legacy.Text{legacy.TextFromString("\u4e2d\u6587\x00"), {0xd800}, {0xd83d, 0xde00}} {
		source := append(legacy.TextFromString("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,23,'"), value...)
		source = append(source, legacy.TextFromString("','t','c',99,0)")...)
		plan, err := planWAPBookReplyWrite(source)
		want, e := legacy.ClassSQLText(value, 0)
		if err != nil || e != nil || plan.args[2] != want {
			t.Fatal("SQL non-N literal lost original CP936 UTF16 conversion", plan, err)
		}
	}
}

func expectBookReplyPostGuard(t *testing.T, mock sqlmock.Sqlmock) {
	// The existing helper uses equal-query matching, while this fixture uses
	// regex matching. Capture the same full DDL through a quoted pattern.
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_bbs_xinuhan_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	dbDDL := string(raw)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()")).WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "db", "role"}).AddRow("STRICT_TRANS_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_bbs`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_bbs", dbDDL))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grants"}).AddRow("GRANT UPDATE, TRIGGER ON `kelin`.`wap_bbs` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func expectBookReplyMessageGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "2026-11-01 12:00:00.123456", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_message`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_message", strings.Replace(wapBookReplyMessageMappedDDL, "AUTO_INCREMENT=0", "AUTO_INCREMENT=2", 1)))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grants"}).AddRow("GRANT INSERT, TRIGGER ON `kelin`.`wap_message` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_message'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1))
}

func TestWAPBookReplyContinuationSavedDALCountsAndPartialSequence(t *testing.T) {
	sources := []string{
		"update [wap_bbs] set book_re=book_re+1  where id=101",
		"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,23,'u','t','c',99,0)",
		"update [user] set [money]=([money]+7),expR=expR+2 where userid=23",
	}
	for fail := 0; fail <= 3; fail++ {
		conn, mock := userVisitWriteTestConnection(t)
		decoy, _ := userVisitReadTestConnection(t)
		conn.Users.DB = decoy.CommandDB
		bll := &WAPUserBLL{dal: &wapUserDAL{connection: conn}}
		cause := errors.New("independent continuation failure")
		completed := 0
		for i, source := range sources {
			plan, err := planWAPBookReplyWrite(legacy.TextFromString(source))
			if err != nil {
				t.Fatal(err)
			}
			switch plan.table {
			case "wap_bbs":
				expectBookReplyPostGuard(t, mock)
			case "wap_message":
				expectBookReplyMessageGuard(t, mock)
			case "user":
				expectUserVisitWriteGuard(t, mock)
			}
			values := make([]driver.Value, len(plan.args))
			for j, a := range plan.args {
				values[j] = a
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
				t.Fatal(n, err)
			}
			completed++
		}
		want := 3
		if fail != 0 {
			want = fail - 1
		}
		if completed != want {
			t.Fatal(completed, want)
		}
	}
	for _, count := range []int64{1, 2, math.MaxInt32, math.MaxInt32 + 1, -1} {
		conn, mock := userVisitWriteTestConnection(t)
		plan, _ := planWAPBookReplyWrite(legacy.TextFromString(sources[0]))
		expectBookReplyPostGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("101").WillReturnResult(driver.RowsAffected(count))
		n, err := (&WAPUserBLL{dal: &wapUserDAL{connection: conn}}).UpdateWAPBookReplySQL(context.Background(), legacy.TextFromString(sources[0]))
		if count >= 0 && count <= math.MaxInt32 {
			if err != nil || n != count {
				t.Fatal(n, err)
			}
		} else if !errors.Is(err, ErrWAPBookReplyWritePending) {
			t.Fatal(err)
		}
	}
}

func TestWAPBookReplyContinuationOverflowAndDDL(t *testing.T) {
	conn, mock := userVisitWriteTestConnection(t)
	source := legacy.TextFromString("update [user] set [money]=([money]+7),expR=expR+2 where userid=23")
	plan, _ := planWAPBookReplyWrite(source)
	expectUserVisitWriteGuard(t, mock)
	cause := &mysql.MySQLError{Number: 1264, Message: "Out of range value for column 'expR' at row 1"}
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WillReturnError(cause)
	_, err := conn.ExecuteWAPBookReplyQuery(context.Background(), source)
	var overflow *WAPBookReplyWriteOverflow
	if !errors.As(err, &overflow) || !errors.Is(err, cause) || overflow.SQLNumber() != 8115 {
		t.Fatal(err)
	}
	if !wapBookReplyMessageDDLProven(wapBookReplyMessageMappedDDL) {
		t.Fatal("full message DDL refused")
	}
	for _, ddl := range []string{
		strings.Replace(wapBookReplyMessageMappedDDL, "varchar(50)", "varchar(51)", 1),
		strings.Replace(wapBookReplyMessageMappedDDL, "DEFAULT '1'", "DEFAULT '0'", 1),
		strings.Replace(wapBookReplyMessageMappedDDL, "(`touserid`)", "(`userid`)", 1),
		strings.Replace(wapBookReplyMessageMappedDDL, "datetime DEFAULT CURRENT_TIMESTAMP", "datetime(3) DEFAULT CURRENT_TIMESTAMP(3)", 1),
	} {
		if wapBookReplyMessageDDLProven(ddl) {
			t.Fatal("changed schema accepted", ddl)
		}
	}
	if _, err := (&WAPUserBLL{}).UpdateWAPBookReplySQL(context.Background(), source); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("missing DAL became normal success", err)
	}
}
