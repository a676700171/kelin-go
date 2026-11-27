package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

var bookDelWriteSources = []string{
	"update wap_bbs set ischeck=2 where userid=1000 and id=101",
	"update [class] set total=total-1 where classid=7",
	"update [user] set money=money -10,expR=expR-14 where siteid=1000 and userid=99",
	bookLockWriteSources[1], bookLockWriteSources[2],
}

func TestWAPBookDelWriteOriginalPlansAndSeparateScopes(t *testing.T) {
	wantArgs := [][]any{{"2", "1000", "101"}, {"7"}, {"10", "14", "1000", "99"}}
	for i, source := range bookDelWriteSources {
		plan, err := planWAPBookDelWrite(legacy.TextFromString(source))
		if err != nil {
			t.Fatal(source, err)
		}
		if i < 3 {
			if plan.insert || !reflect.DeepEqual(plan.args, wantArgs[i]) {
				t.Fatal(plan)
			}
		} else {
			want, err := planWAPBookLockWrite(legacy.TextFromString(source))
			if err != nil || !reflect.DeepEqual(plan, want) {
				t.Fatal("notification/default clock/log differs", plan, err)
			}
		}
	}
	for _, amounts := range [][2]string{{"0", "0"}, {"5", "7"}, {"9223372036854775807", "0"}} {
		plan, err := planWAPBookDelWrite(legacy.TextFromString("update [user] set money=money -" + amounts[0] + ",expR=expR-" + amounts[1] + " where siteid=1000 and userid=99"))
		if err != nil || !reflect.DeepEqual(plan.args, []any{amounts[0], amounts[1], "1000", "99"}) {
			t.Fatal("zero or positive original subtraction", plan, err)
		}
	}
	for _, source := range []string{
		"delete from wap_bbs where userid=1000 and id=101",
		"update wap_bbs set ischeck=0 where userid=1000 and id=101",
		"update wap_bbs set ischeck=2,whylock='r' where userid=1000 and id=101",
		"update wap_bbs set ischeck=2 where id=101",
		"update wap_bbs set ischeck=2 where userid=1000 and id=101 and classid=7",
		"update [class] set total=total-2 where classid=7",
		"update [class] set total=total-1 where classid=7 and userid=1000",
		"update [user] set money=money -10,expR=expR-14 where userid=99",
		"update [user] set money=money --10,expR=expR-14 where siteid=1000 and userid=99",
		"update [user] set money=money -10,expR=expR--14 where siteid=1000 and userid=99",
		"update [user] set money=money - -10,expR=expR-14 where siteid=1000 and userid=99",
		"update [user] set money=money -10,expR=expR-14 where siteid=1000 and userid=99;delete from user",
		"update fcount set SubMoneyFlag='X' where fip='::1' and fuserid=1000 and userid=23",
		visitInsertLogOriginal, visitInsertFcountOriginal,
	} {
		if _, err := planWAPBookDelWrite(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBookDelWritePending) {
			t.Fatal(source, err)
		}
	}
	for _, planner := range []func(legacy.Text) (userVisitWritePlan, error){planWAPBookLockWrite, planWAPBookEndWrite, planWAPBookDownWrite, planWAPBookTopWrite, planWAPBookGoodWrite} {
		for _, source := range bookDelWriteSources[:3] {
			if _, err := planner(legacy.TextFromString(source)); err == nil {
				t.Fatal("old management scope widened", source)
			}
		}
	}
}

func expectBookDelClassGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	raw, err := os.ReadFile("testdata/wap_index_edit_class_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	mock.ExpectQuery(regexp.QuoteMeta(adminTipClassSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_ALL_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `class`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("class", ddl))
	adminTipExpectGrants(mock, "GRANT TRIGGER ON `kelin`.`class` TO `fixture`@`localhost`")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='class'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func TestWAPBookDelWriteSavedFiveIndependentCommands(t *testing.T) {
	for fail := 0; fail <= len(bookDelWriteSources); fail++ {
		connection, mock := userVisitWriteTestConnection(t)
		decoy, unused := userVisitReadTestConnection(t)
		connection.Users.DB = decoy.CommandDB
		bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
		cause, completed := errors.New("later independent delete command failed"), 0
		for i, source := range bookDelWriteSources {
			plan, err := planWAPBookDelWrite(legacy.TextFromString(source))
			if err != nil {
				t.Fatal(err)
			}
			switch plan.table {
			case "class":
				expectBookDelClassGuard(t, mock)
			case "user":
				expectUserVisitWriteGuard(t, mock)
			default:
				expectBookLockGuard(t, mock, plan.table)
			}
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
			n, err := bll.UpdateWAPBookDelSQL(context.Background(), legacy.TextFromString(source))
			if fail == i+1 {
				if !errors.Is(err, cause) {
					t.Fatal(err)
				}
				break
			}
			if n != 0 || err != nil {
				t.Fatal(n, err)
			}
			completed++
		}
		want := len(bookDelWriteSources)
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
			t.Fatal("saved Main DAL ownership differs", err)
		}
	}
}

func TestWAPBookDelWriteMissingPoolAndMatchedProof(t *testing.T) {
	for _, connection := range []*WAPBLLConnection{nil, {}} {
		if _, err := connection.ExecuteWAPBookDelQuery(context.Background(), legacy.TextFromString(bookDelWriteSources[0])); !errors.Is(err, ErrWAPBookDelWritePending) {
			t.Fatal(err)
		}
	}
	connection, mock := userVisitWriteTestConnection(t)
	connection.userVisitWriteFoundRows = false
	if _, err := connection.ExecuteWAPBookDelQuery(context.Background(), legacy.TextFromString(bookDelWriteSources[0])); !errors.Is(err, ErrWAPBookDelWritePending) {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
