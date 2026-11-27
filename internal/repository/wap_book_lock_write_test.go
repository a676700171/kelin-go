package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var bookLockWriteSources = []string{
	"update wap_bbs set islock=1,whylock='{reason}<br/>old' where userid=1000 and  id=101",
	"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,23,'member','title','content',99,0)",
	"insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,23,'member',0,'reason','127.0.0.1')",
}

func TestWAPBookLockWriteOriginalPlans(t *testing.T) {
	wants := [][]any{{"1", "{reason}<br/>old", "1000", "101"}, {"1000", "23", "member", "title", "content", "99", "0"}, {"1000", "23", "member", "0", "reason", "127.0.0.1"}}
	for i, source := range bookLockWriteSources {
		plan, err := planWAPBookLockWrite(legacy.TextFromString(source))
		if err != nil || !reflect.DeepEqual(plan.args, wants[i]) || plan.insert != (i != 0) {
			t.Fatal(source, plan, err)
		}
		if i == 0 && (!strings.Contains(plan.query, "WHERE `userid`=") || !strings.Contains(plan.query, "AND `id`=") || strings.Contains(plan.query, "classid")) {
			t.Fatal("original site/post predicates changed", plan)
		}
		if i == 1 && !strings.Contains(plan.query, visitSmallClockSQL("CURRENT_TIMESTAMP(6)")) || i == 2 && !strings.Contains(plan.query, visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")) {
			t.Fatal("original independent INSERT clock defaults changed", plan)
		}
	}
	source := "UPDATE [WAP_BBS] SET [ISLOCK]=0,[WHYLOCK]='a''b' WHERE [USERID]=-1 AND [ID]=9223372036854775807"
	plan, err := planWAPBookLockWrite(legacy.TextFromString(source))
	if err != nil || !reflect.DeepEqual(plan.args, []any{"0", "a'b", "-1", "9223372036854775807"}) {
		t.Fatal("original unlock/literal/numeric SQL domain changed", plan, err)
	}
}

func TestWAPBookLockWriteLiteralAndSeparatedScopes(t *testing.T) {
	for _, value := range []legacy.Text{legacy.TextFromString("\u4e2d\u6587\x00"), {0xd800}, {0xd83d, 0xde00}} {
		source := append(legacy.TextFromString("update wap_bbs set islock=0,whylock='"), value...)
		source = append(source, legacy.TextFromString("' where userid=1000 and id=101")...)
		plan, err := planWAPBookLockWrite(source)
		want, e := legacy.ClassSQLText(value, 0)
		if err != nil || e != nil || plan.args[1] != want {
			t.Fatal("original non-N CP936 literal boundary changed", plan, err, e)
		}
	}
	if _, err := planWAPVisitInsert(legacy.TextFromString(bookLockWriteSources[2])); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("management log expanded the existing Visit oper_type scope", err)
	}
	for _, source := range []string{
		visitInsertLogOriginal, visitInsertFcountOriginal,
		"update wap_bbs set islock=2,whylock='r' where userid=1000 and id=101",
		"update wap_bbs set isdown=1,whylock='r' where userid=1000 and id=101",
		"update wap_bbs set whylock='r',islock=0 where userid=1000 and id=101",
		"update wap_bbs set islock=0,whylock='r' where id=101",
		"update wap_bbs set islock=0,whylock='r' where userid=1000 and id=101 and classid=1",
		"update wap_bbs set islock=0,whylock='r' where userid=1000 and id=101;delete from user",
		"update wap_bbs set islock=0,whylock=N'r' where userid=1000 and id=101",
		"update wap_bbs set islock=0,whylock='a'b' where userid=1000 and id=101",
	} {
		if _, err := planWAPBookLockWrite(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBookLockWritePending) {
			t.Fatal("unsupported lock statement became accepted", source, err)
		}
	}
}

func expectBookLockGuard(t *testing.T, mock sqlmock.Sqlmock, table string) {
	t.Helper()
	switch table {
	case "wap_bbs":
		expectBookReplyPostGuard(t, mock)
	case "wap_message":
		expectBookReplyMessageGuard(t, mock)
	case "wap_log":
		expectVisitInsertLogGuard(t, mock)
		expectVisitInsertIdentityGuard(mock, 1, 1)
	}
}

func TestWAPBookLockWriteSavedDALIndependentCommands(t *testing.T) {
	for fail := 0; fail <= 3; fail++ {
		connection, mock := userVisitWriteTestConnection(t)
		decoy, unused := userVisitReadTestConnection(t)
		connection.Users.DB = decoy.CommandDB
		bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
		cause, completed := errors.New("later independent command failed"), 0
		for i, source := range bookLockWriteSources {
			plan, err := planWAPBookLockWrite(legacy.TextFromString(source))
			if err != nil {
				t.Fatal(err)
			}
			expectBookLockGuard(t, mock, plan.table)
			args := make([]driver.Value, len(plan.args))
			for j, a := range plan.args {
				args[j] = a
			}
			exec := mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...)
			if fail == i+1 {
				exec.WillReturnError(cause)
			} else {
				exec.WillReturnResult(driver.RowsAffected(0))
			}
			n, err := bll.UpdateWAPBookLockSQL(context.Background(), legacy.TextFromString(source))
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
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		if err := unused.ExpectationsWereMet(); err != nil {
			t.Fatal("lock command changed its saved owner", err)
		}
	}
	for _, count := range []int64{0, 1, 2, math.MaxInt32, math.MaxInt32 + 1, -1} {
		connection, mock := userVisitWriteTestConnection(t)
		plan, _ := planWAPBookLockWrite(legacy.TextFromString(bookLockWriteSources[0]))
		expectBookLockGuard(t, mock, plan.table)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("1", "{reason}<br/>old", "1000", "101").WillReturnResult(driver.RowsAffected(count))
		n, err := connection.ExecuteWAPBookLockQuery(context.Background(), legacy.TextFromString(bookLockWriteSources[0]))
		if count >= 0 && count <= math.MaxInt32 {
			if n != int32(count) || err != nil {
				t.Fatal(n, err)
			}
		} else if !errors.Is(err, ErrWAPBookLockWritePending) {
			t.Fatal("unproved Int32 row count accepted", err)
		}
	}
}
