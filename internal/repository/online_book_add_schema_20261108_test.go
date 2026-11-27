package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestOnlineBookAddSchemas20261108(t *testing.T) {
	post, user := onlineBBSViewSchema(t), onlineVisitSchema(t, "user")
	if !bookAddDDLProven(post) || !bookAddRewardDDLProven(user) {
		t.Fatal("complete saved posting schemas rejected")
	}
	if wapBBSXiNuHanDDLProven(post) || userVisitWriteDDLProven(user) {
		t.Fatal("posting profiles widened shared write predicates")
	}
	for _, counter := range []string{"1", "575", "9223372036854775807"} {
		if !bookAddDDLProven(userVisitWriteAutoIncrement.ReplaceAllString(post, "AUTO_INCREMENT="+counter)) ||
			!bookAddRewardDDLProven(userVisitWriteAutoIncrement.ReplaceAllString(user, "AUTO_INCREMENT="+counter)) {
			t.Fatal("changing identity counter rejected", counter)
		}
	}
	for _, item := range []struct {
		ddl    string
		proven func(string) bool
	}{
		{post, bookAddDDLProven}, {user, bookAddRewardDDLProven},
	} {
		without := userVisitWriteAutoIncrement.ReplaceAllString(item.ddl, "")
		without = strings.Replace(without, "ENGINE=InnoDB  DEFAULT", "ENGINE=InnoDB DEFAULT", 1)
		if !item.proven(without) || item.proven(item.ddl+"\n") {
			t.Fatal("identity-only canonicalization changed")
		}
	}
	for _, mutation := range [][2]string{
		{"`MakerID` bigint DEFAULT NULL", "`MakerID` bigint NOT NULL DEFAULT '0'"},
		{"`myGetMoney` bigint NOT NULL DEFAULT '0'", "`myGetMoney` bigint NOT NULL DEFAULT '1'"},
		{"`book_img` varchar(200)", "`book_img` varchar(201)"},
		{"  `MarkSixBetID` bigint DEFAULT NULL,\n", ""},
		{"`MarkSixWin` int DEFAULT NULL", "`MarkSixWin` bigint DEFAULT NULL"},
		{"`book_date` datetime DEFAULT NULL", "`book_date` datetime DEFAULT CURRENT_TIMESTAMP"},
		{"`reDate` datetime(3) DEFAULT NULL", "`reDate` datetime(6) DEFAULT NULL"},
		{"UNIQUE KEY `PK_id`", "KEY `PK_id`"},
	} {
		changed := strings.Replace(post, mutation[0], mutation[1], 1)
		if changed == post || bookAddDDLProven(changed) {
			t.Fatal("posting column/default/index mutation admitted", mutation[0])
		}
	}
	for _, mutation := range [][2]string{
		{"`money` bigint DEFAULT '100'", "`money` bigint unsigned DEFAULT '100'"},
		{"`money` bigint DEFAULT '100'", "`money` bigint NOT NULL DEFAULT '100'"},
		{"`expR` bigint NOT NULL DEFAULT '0'", "`expR` bigint DEFAULT '0'"},
		{"`RMB` decimal(19,4)", "`RMB` decimal(18,2)"},
		{"UNIQUE KEY `PK_username`", "KEY `PK_username`"},
	} {
		changed := strings.Replace(user, mutation[0], mutation[1], 1)
		if changed == user || bookAddRewardDDLProven(changed) {
			t.Fatal("reward full-schema mutation admitted", mutation[0])
		}
	}
	oldPost, err := os.ReadFile("testdata/mysql_wap_bbs_xinuhan_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	oldUser, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !bookAddDDLProven(string(oldPost)) || !bookAddRewardDDLProven(strings.TrimRight(string(oldUser), "\r\n")) {
		t.Fatal("existing original profiles lost")
	}
}

func expectOnlineBookAddMetadata20261108(t *testing.T, mock sqlmock.Sqlmock, table string, triggers int) {
	t.Helper()
	ddl := onlineVisitSchema(t, "user")
	if table == "wap_bbs" {
		ddl = onlineBBSViewSchema(t)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).
		WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, ddl)).RowsWillBeClosed()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).
		WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT INSERT, UPDATE, TRIGGER ON `kelin_runtime_work_fixture`.`" + table + "` TO `fixture`@`localhost`")).RowsWillBeClosed()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'")).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(triggers)).RowsWillBeClosed()
}

func expectOnlineBookAddRewardSession20261108(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).
			AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "2026-11-08 12:00:00.123456", "utf8mb4", "utf8mb4", "utf8mb4", "kelin_runtime_work_fixture", "NONE")).RowsWillBeClosed()
}

func TestOnlineBookAddSavedInsert20261108(t *testing.T) {
	for _, triggers := range []int{0, 1} {
		t.Run(string(rune('0'+triggers)), func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			c.CommandDB.SetMaxOpenConns(1)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			b := &WAPBBSListBLL{ctx: ctx, dal: &wapBBSListDAL{connection: c}}
			main := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
			model := bbsAddTestModel(t)
			plan, err := planWAPBBSAdd(model)
			if err != nil {
				t.Fatal(err)
			}
			fields := strings.Split("userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,ischeck,isVote,whylock,sendMoney,hasMoney,isdown,smalltype,HangBiaoShi,viewtype,viewmoney,freeMoney,freeLeftMoney,freeRule", ",")
			quoted := make([]string, len(fields))
			for i, field := range fields {
				quoted[i] = "`" + field + "`"
			}
			wantSQL := "INSERT INTO `wap_bbs` (" + strings.Join(quoted, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", 31), ",") + ")"
			if plan.query != wantSQL || len(plan.args) != 31 {
				t.Fatal("original 31-slot INSERT changed", plan.query, len(plan.args))
			}
			mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0")).WillReturnResult(driver.RowsAffected(0))
			mock.ExpectQuery(regexp.QuoteMeta(bbsAddSessionGuardSQL)).
				WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "db", "role", "increment", "offset", "packet"}).
					AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin_runtime_work_fixture", "NONE", 1, 1, 67108864)).RowsWillBeClosed()
			expectOnlineBookAddMetadata20261108(t, mock, "wap_bbs", triggers)
			if triggers == 0 {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbs' AND TABLE_TYPE='BASE TABLE'")).
					WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(574)).RowsWillBeClosed()
				expectOnlineBookAddRewardSession20261108(mock)
				expectOnlineBookAddMetadata20261108(t, mock, "user", 0)
				args := make([]driver.Value, len(plan.args))
				for i, value := range plan.args {
					args[i] = value
				}
				mock.ExpectExec(regexp.QuoteMeta(wantSQL)).WithArgs(args...).WillReturnResult(driver.RowsAffected(1))
				mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).
					WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(574)).RowsWillBeClosed()
			}
			admissions := 0
			id, err := b.AddAdmitted(model, func(ctx context.Context, owner *WAPBLLConnection, held *sql.Conn, actual *auth.WAPBBSModel) error {
				admissions++
				if owner != c || held == nil || actual != model {
					t.Fatal("saved owner, held connection or model replaced")
				}
				return main.CheckBookAddRewardProfileOn(ctx, owner, held)
			})
			if triggers == 0 && (err != nil || id != 574 || admissions != 1) ||
				triggers != 0 && (!errors.Is(err, auth.ErrWAPUserVisitDALPending) || id != 0 || admissions != 0) {
				t.Fatal("insert/held admission or trigger rejection changed", id, err, admissions)
			}
			// No transaction, second pool lease, compensating write or replay is expected.
		})
	}
}

func TestOnlineBookAddRewardEntries20261108(t *testing.T) {
	for _, entry := range []string{"execute", "preflight", "held-preflight", "shared-guard-closed"} {
		t.Run(entry, func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			c.CommandDB.SetMaxOpenConns(1)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
			expectOnlineBookAddRewardSession20261108(mock)
			if entry == "shared-guard-closed" {
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).
					WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", onlineVisitSchema(t, "user"))).RowsWillBeClosed()
			} else {
				expectOnlineBookAddMetadata20261108(t, mock, "user", 0)
			}
			var err error
			switch entry {
			case "execute":
				source := legacy.TextFromString("update [user] set [money]=([money]+5-0),expR=expR+7 where userid=1000")
				plan, planErr := planWAPBookAddReward(source)
				if planErr != nil {
					t.Fatal(planErr)
				}
				mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("5", "0", "7", "1000").WillReturnResult(driver.RowsAffected(2))
				var rows int64
				rows, err = b.UpdateWAPBookAddReward(ctx, source)
				if rows != 2 {
					t.Fatal("matched-row count changed", rows, err)
				}
			case "preflight":
				err = b.CheckBookAddRewardProfile(ctx)
			default:
				held, openErr := c.CommandDB.Conn(ctx)
				if openErr != nil {
					t.Fatal(openErr)
				}
				defer held.Close()
				if entry == "held-preflight" {
					err = b.CheckBookAddRewardProfileOn(ctx, c, held)
				} else {
					err = guardUserVisitWrite(ctx, held)
				}
			}
			if entry == "shared-guard-closed" {
				if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal("shared guard gained posting qualification", err)
				}
			} else if err != nil {
				t.Fatal("posting-specific reward entry rejected online schema", entry, err)
			}
		})
	}
}
