package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeBankRepoPlan(t *testing.T) auth.NativeMemberBankPlan {
	t.Helper()
	p, err := auth.PlanNativeMemberBankInterest(auth.NativeMemberBankInput{SiteID: 1000, UserID: 1003, BankMoney: 1000, Days: 61,
		LevelRegular: legacy.TextFromString("0|0|0|0|0|0|0|7"), SiteNickname: legacy.TextFromString("site 'name"), IP: legacy.TextFromString("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func nativeBankRepoMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, m, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return db, m
}

func nativeBankRepoDDL(t *testing.T, table string) string {
	t.Helper()
	if table == "wap_banklog" {
		return strings.Replace(nativeBankLogDDL, "AUTO_INCREMENT=0", "AUTO_INCREMENT=797", 1)
	}
	file := map[string]string{"user": "admin_site_settings_runtime_user_ddl.txt", "wap_message": "online_reply_wap_message_20261108.sql"}[table]
	raw, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\r\n")
}

func nativeBankRepoSession(m sqlmock.Sqlmock, mode, zone string, auto int) {
	m.ExpectQuery(userVisitWriteGuardSessionSQL).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "roles"}).AddRow(mode, zone, auto, "2026-11-15 12:00:00.123456", "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE"))
}
func nativeBankRepoGrants(m sqlmock.Sqlmock, grant string) {
	m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant))
}
func nativeBankRepoGuard(t *testing.T, m sqlmock.Sqlmock, table string) {
	t.Helper()
	nativeBankRepoSession(m, "STRICT_ALL_TABLES", "+08:00", 1)
	m.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, nativeBankRepoDDL(t, table)))
	nativeBankRepoGrants(m, "GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`")
	m.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	m.ExpectQuery("SELECT DATABASE()").WillReturnRows(sqlmock.NewRows([]string{"database"}).AddRow("owned"))
	nativeBankRepoGrants(m, "GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`")
}
func nativeBankRepoGuards(t *testing.T, m sqlmock.Sqlmock, p auth.NativeMemberBankPlan) {
	t.Helper()
	nativeBankRepoGuard(t, m, "user")
	if p.Input.BankMoney != 0 {
		nativeBankRepoGuard(t, m, "wap_banklog")
		nativeBankRepoGuard(t, m, "wap_message")
	}
}

func nativeBankRepoOpen(t *testing.T) (*nativeMemberBankOperation, sqlmock.Sqlmock) {
	t.Helper()
	db, m := nativeBankRepoMock(t)
	p := nativeBankRepoPlan(t)
	nativeBankRepoGuards(t, m, p)
	m.ExpectQuery(nativeBankSnapshotSQL).WithArgs(p.Input.SiteID, p.Input.UserID).WillReturnRows(sqlmock.NewRows([]string{"userid", "siteid", "myBankMoney", "days"}).AddRow(1003, 1000, 1000, 61))
	op, err := (NativeMemberBankInterestRepository{DB: db}).OpenBankInterest(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	o := op.(*nativeMemberBankOperation)
	t.Cleanup(func() { _ = o.Close() })
	return o, m
}

const nativeBankRepoTarget = "2026-11-14 12:00:00.123"

var nativeBankRepoBalanceColumns = []string{"userid", "siteid", "myBankMoney", "bank_time"}
var nativeBankRepoLogColumns = []string{"id", "siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "log_time", "HangBiaoShi"}
var nativeBankRepoMessageColumns = []string{"id", "siteid", "userid", "nickname", "title", "content", "touserid", "tonickname", "isnew", "issystem", "message_time", "HangBiaoShi"}

func nativeBankRepoTargetQuery(m sqlmock.Sqlmock) {
	m.ExpectQuery(nativeBankTargetTimeSQL).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"target_time"}).AddRow(nativeBankRepoTarget))
}
func nativeBankRepoBalance(t *testing.T, o *nativeMemberBankOperation, m sqlmock.Sqlmock, affected int64) {
	t.Helper()
	nativeBankRepoTargetQuery(m)
	m.ExpectExec(nativeBankUpdateSQL).WithArgs(int64(1140), nativeBankRepoTarget, int64(1000), int64(1003)).WillReturnResult(sqlmock.NewResult(0, affected))
	m.ExpectQuery(nativeBankBalanceReadSQL).WithArgs(int64(1000), int64(1003)).WillReturnRows(sqlmock.NewRows(nativeBankRepoBalanceColumns).AddRow(1003, 1000, 1140, nativeBankRepoTarget))
	r, err := o.UpdateBalance(context.Background())
	if err != nil || !r.Confirmed || !r.Attempted || r.Affected != affected {
		t.Fatalf("balance=%+v %v", r, err)
	}
}
func nativeBankRepoLogExec(m sqlmock.Sqlmock) *sqlmock.ExpectedExec {
	return m.ExpectExec(nativeBankLogInsertSQL).WithArgs(int64(1000), int64(1003), "\u94f6\u884c\u5229\u606f", "140", int64(1000), "\u7cfb\u7edf", "\u94f6\u884c\u6708\u7ed3\u606f", "127.0.0.1", int64(1003), int64(1000))
}
func nativeBankRepoLogValues(cash driver.Value) []driver.Value {
	return []driver.Value{41, 1000, 1003, "\u94f6\u884c\u5229\u606f", "140", cash, 1000, "\u7cfb\u7edf", "\u94f6\u884c\u6708\u7ed3\u606f", "127.0.0.1", "2026-11-15 12:00:00.123", nil}
}
func nativeBankRepoLog(t *testing.T, o *nativeMemberBankOperation, m sqlmock.Sqlmock, cash driver.Value) auth.NativeMemberBankReceipt {
	t.Helper()
	nativeBankRepoLogExec(m).WillReturnResult(sqlmock.NewResult(41, 1))
	m.ExpectQuery(nativeBankLogReadSQL).WithArgs(int64(41)).WillReturnRows(sqlmock.NewRows(nativeBankRepoLogColumns).AddRow(nativeBankRepoLogValues(cash)...))
	r, err := o.InsertInterestLog(context.Background())
	if err != nil || !r.Confirmed || !r.Attempted || r.InsertID != 41 {
		t.Fatalf("log=%+v %v", r, err)
	}
	return r
}
func nativeBankRepoMessageExec(m sqlmock.Sqlmock) *sqlmock.ExpectedExec {
	return m.ExpectExec(nativeBankMessageInsertSQL).WithArgs(int64(1000), int64(1000), "site 'name", "title 'quoted", "content ? --", int64(1003))
}
func nativeBankRepoMessageValues() []driver.Value {
	return []driver.Value{42, 1000, 1000, "site 'name", "title 'quoted", "content ? --", 1003, nil, 1, 1, "2026-11-15 12:00:00", nil}
}

func TestNativeMemberBankRepositoryTypedFlow(t *testing.T) {
	for _, cash := range []driver.Value{"345", "0", nil} {
		t.Run(fmt.Sprint(cash), func(t *testing.T) {
			o, m := nativeBankRepoOpen(t)
			nativeBankRepoBalance(t, o, m, 1)
			r := nativeBankRepoLog(t, o, m, cash)
			if r.LeftMoneyValid != (cash != nil) || (cash != nil && r.LeftMoney != cash.(string)) {
				t.Fatalf("lost cash null/value: %+v", r)
			}
			nativeBankRepoMessageExec(m).WillReturnResult(sqlmock.NewResult(42, 1))
			m.ExpectQuery(nativeBankMessageReadSQL).WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows(nativeBankRepoMessageColumns).AddRow(nativeBankRepoMessageValues()...))
			r, err := o.InsertInterestMessage(context.Background(), legacy.TextFromString("title 'quoted"), legacy.TextFromString("content ? --"))
			if err != nil || !r.Confirmed || r.InsertID != 42 || o.phase != 3 {
				t.Fatalf("message=%+v %v", r, err)
			}
			if r, err := o.UpdateBalance(context.Background()); err == nil || r.Attempted {
				t.Fatal("replayed balance")
			}
			if r, err := o.InsertInterestLog(context.Background()); err == nil || r.Attempted {
				t.Fatal("replayed log")
			}
			if r, err := o.InsertInterestMessage(context.Background(), nil, nil); err == nil || r.Attempted {
				t.Fatal("replayed message")
			}
			if err := o.Close(); err != nil {
				t.Fatal(err)
			}
			if err := o.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
	if !strings.Contains(nativeBankTargetTimeSQL, "AS DATETIME(3)") || !strings.Contains(nativeBankLogInsertSQL, "`money`") || strings.Contains(nativeBankLogInsertSQL, "VALUES") {
		t.Fatal("clock precision/cash SELECT changed")
	}
}

func TestNativeMemberBankRepositoryInvalidInput(t *testing.T) {
	for _, name := range []string{"nil_db", "negative_timeout", "skip", "fake_interest", "fake_balance", "fake_remainder", "fake_rate", "bad_ip", "bad_nickname", "long_ip", "long_nickname"} {
		t.Run(name, func(t *testing.T) {
			db, _ := nativeBankRepoMock(t)
			p := nativeBankRepoPlan(t)
			r := NativeMemberBankInterestRepository{DB: db}
			switch name {
			case "nil_db":
				r.DB = nil
			case "negative_timeout":
				r.Timeout = -1
			case "skip":
				p.Input.Days = 29
			case "fake_interest":
				p.Interest++
			case "fake_balance":
				p.Balance++
			case "fake_remainder":
				p.Remainder++
			case "fake_rate":
				p.Rate++
			case "bad_ip":
				p.Input.IP = legacy.Text{0xdc00}
			case "bad_nickname":
				p.Input.SiteNickname = legacy.Text{0xd800}
			case "long_ip":
				p.Input.IP = legacy.TextFromString(strings.Repeat("a", 31))
			case "long_nickname":
				p.Input.SiteNickname = legacy.TextFromString(strings.Repeat("a", 51))
			}
			if op, err := r.OpenBankInterest(context.Background(), p); op != nil || !errors.Is(err, auth.ErrNativeMemberBankDependencies) {
				t.Fatalf("opened invalid %s: %v", name, err)
			}
		})
	}
	for _, v := range []legacy.Text{nil, {}, legacy.TextFromString("a"), {0xd83d, 0xde00}} {
		if !nativeBankWellFormed(v) {
			t.Fatal("rejected well-formed text")
		}
	}
	for _, v := range []legacy.Text{{0xd800}, {0xdc00}, {0xd800, 'a'}} {
		if nativeBankWellFormed(v) {
			t.Fatal("accepted malformed UTF16")
		}
	}
	if !nativeBankLogDDLProven(nativeBankRepoDDL(t, "wap_banklog")) || nativeBankLogDDLProven("CREATE TABLE `wap_banklog` (`id` bigint)") {
		t.Fatal("DDL fingerprint changed")
	}
	if nativeBankLogDDLProven(strings.Replace(nativeBankLogDDL, "`money` varchar(20)", "`money` varchar(21)", 1)) {
		t.Fatal("accepted different log type")
	}
	if !nativeBankLogDDLProven(strings.Replace(nativeBankLogDDL, " AUTO_INCREMENT=0", "", 1)) {
		t.Fatal("rejected untouched next-id=1 schema")
	}
}

func TestNativeMemberBankRepositorySnapshotConflicts(t *testing.T) {
	for _, name := range []string{"missing", "duplicate", "cross_site", "cross_user", "changed_bank", "changed_days", "null_bank", "null_days", "wrong_columns", "scan", "rows_error", "close_error", "query_error"} {
		t.Run(name, func(t *testing.T) {
			db, m := nativeBankRepoMock(t)
			p := nativeBankRepoPlan(t)
			nativeBankRepoGuards(t, m, p)
			cols := []string{"userid", "siteid", "myBankMoney", "days"}
			values := []driver.Value{1003, 1000, 1000, 61}
			switch name {
			case "cross_site":
				values[1] = 1001
			case "cross_user":
				values[0] = 1004
			case "changed_bank":
				values[2] = 1001
			case "changed_days":
				values[3] = 60
			case "null_bank":
				values[2] = nil
			case "null_days":
				values[3] = nil
			case "wrong_columns":
				cols[3] = "not_days"
			case "scan":
				values[2] = "invalid"
			}
			e := m.ExpectQuery(nativeBankSnapshotSQL).WithArgs(int64(1000), int64(1003))
			rows := sqlmock.NewRows(cols)
			if name != "missing" {
				rows.AddRow(values...)
			}
			if name == "duplicate" {
				rows.AddRow(values...)
			}
			cause := errors.New("controlled snapshot error")
			if name == "rows_error" {
				rows.RowError(0, cause)
			}
			if name == "close_error" {
				rows.CloseError(cause)
			}
			if name == "query_error" {
				e.WillReturnError(cause)
			} else {
				e.WillReturnRows(rows).RowsWillBeClosed()
			}
			op, err := (NativeMemberBankInterestRepository{DB: db}).OpenBankInterest(context.Background(), p)
			if op != nil || err == nil {
				t.Fatalf("accepted %s", name)
			}
		})
	}
}

func TestNativeMemberBankRepositoryPrewriteGuards(t *testing.T) {
	for _, name := range []string{"mode", "zone", "autocommit", "ddl", "old_log_ddl", "trigger_visibility", "trigger", "update_privilege"} {
		t.Run(name, func(t *testing.T) {
			db, m := nativeBankRepoMock(t)
			p := nativeBankRepoPlan(t)
			if name == "old_log_ddl" {
				nativeBankRepoGuard(t, m, "user")
			}
			mode, zone, auto := "STRICT_ALL_TABLES", "+08:00", 1
			switch name {
			case "mode":
				mode = "NO_ENGINE_SUBSTITUTION"
			case "zone":
				zone = "SYSTEM"
			case "autocommit":
				auto = 0
			}
			nativeBankRepoSession(m, mode, zone, auto)
			if name != "mode" && name != "zone" && name != "autocommit" {
				table := "user"
				if name == "old_log_ddl" {
					table = "wap_banklog"
				}
				ddl := nativeBankRepoDDL(t, table)
				if name == "ddl" || name == "old_log_ddl" {
					ddl = "CREATE TABLE `" + table + "` (`id` bigint)"
				}
				m.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, ddl))
				if name != "ddl" && name != "old_log_ddl" {
					grant := "GRANT TRIGGER ON *.* TO `fixture`@`localhost`"
					if name == "trigger_visibility" {
						grant = "GRANT SELECT ON *.* TO `fixture`@`localhost`"
					}
					nativeBankRepoGrants(m, grant)
					if name != "trigger_visibility" {
						count := 0
						if name == "trigger" {
							count = 1
						}
						m.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
						if name == "update_privilege" {
							m.ExpectQuery("SELECT DATABASE()").WillReturnRows(sqlmock.NewRows([]string{"database"}).AddRow("owned"))
							nativeBankRepoGrants(m, grant)
						}
					}
				}
			}
			op, err := (NativeMemberBankInterestRepository{DB: db}).OpenBankInterest(context.Background(), p)
			if op != nil || err == nil {
				t.Fatalf("opened unsupported guard %s", name)
			}
		})
	}
}

func TestNativeMemberBankRepositoryBalanceFailures(t *testing.T) {
	for _, name := range []string{"target_error", "target_null", "exec", "affected_error", "affected_two", "read_error", "missing", "duplicate", "scope", "balance", "time", "null"} {
		t.Run(name, func(t *testing.T) {
			o, m := nativeBankRepoOpen(t)
			cause := errors.New("controlled balance error")
			if name == "target_error" {
				m.ExpectQuery(nativeBankTargetTimeSQL).WithArgs(int64(1)).WillReturnError(cause)
			} else if name == "target_null" {
				m.ExpectQuery(nativeBankTargetTimeSQL).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"target_time"}).AddRow(nil))
			} else {
				nativeBankRepoTargetQuery(m)
				e := m.ExpectExec(nativeBankUpdateSQL).WithArgs(int64(1140), nativeBankRepoTarget, int64(1000), int64(1003))
				switch name {
				case "exec":
					e.WillReturnError(cause)
				case "affected_error":
					e.WillReturnResult(sqlmock.NewErrorResult(cause))
				case "affected_two":
					e.WillReturnResult(sqlmock.NewResult(0, 2))
				default:
					e.WillReturnResult(sqlmock.NewResult(0, 1))
					q := m.ExpectQuery(nativeBankBalanceReadSQL).WithArgs(int64(1000), int64(1003))
					if name == "read_error" {
						q.WillReturnError(cause)
					} else {
						v := []driver.Value{1003, 1000, 1140, nativeBankRepoTarget}
						switch name {
						case "scope":
							v[1] = 1001
						case "balance":
							v[2] = 1141
						case "time":
							v[3] = "2026-11-14 12:00:00.123000"
						case "null":
							v[2] = nil
						}
						rows := sqlmock.NewRows(nativeBankRepoBalanceColumns)
						if name != "missing" {
							rows.AddRow(v...)
						}
						if name == "duplicate" {
							rows.AddRow(v...)
						}
						q.WillReturnRows(rows).RowsWillBeClosed()
					}
				}
			}
			r, err := o.UpdateBalance(context.Background())
			attempted := name != "target_error" && name != "target_null"
			if err == nil || r.Confirmed || r.Attempted != attempted {
				t.Fatalf("%s receipt=%+v %v", name, r, err)
			}
			if r, err := o.UpdateBalance(context.Background()); err == nil || r.Attempted {
				t.Fatal("retried uncertain update")
			}
		})
	}
	for _, affected := range []int64{0, 1} {
		o, m := nativeBankRepoOpen(t)
		nativeBankRepoBalance(t, o, m, affected)
	}
}

type nativeBankIDErrorResult struct{ affected int64 }

func (r nativeBankIDErrorResult) RowsAffected() (int64, error) { return r.affected, nil }
func (nativeBankIDErrorResult) LastInsertId() (int64, error) {
	return 0, errors.New("controlled last id error")
}

func TestNativeMemberBankRepositoryInsertFailures(t *testing.T) {
	for _, stage := range []string{"banklog", "message"} {
		for _, name := range []string{"exec", "affected_error", "zero", "two", "id_error", "id_zero", "read_error", "missing", "duplicate", "mismatch", "null_time", "wrong_hang"} {
			t.Run(stage+"/"+name, func(t *testing.T) {
				o, m := nativeBankRepoOpen(t)
				nativeBankRepoBalance(t, o, m, 1)
				if stage == "message" {
					nativeBankRepoLog(t, o, m, "345")
				}
				var e *sqlmock.ExpectedExec
				if stage == "banklog" {
					e = nativeBankRepoLogExec(m)
				} else {
					e = nativeBankRepoMessageExec(m)
				}
				cause := errors.New("controlled insert error")
				id := int64(41)
				if stage == "message" {
					id = 42
				}
				switch name {
				case "exec":
					e.WillReturnError(cause)
				case "affected_error":
					e.WillReturnResult(sqlmock.NewErrorResult(cause))
				case "zero":
					e.WillReturnResult(sqlmock.NewResult(id, 0))
				case "two":
					e.WillReturnResult(sqlmock.NewResult(id, 2))
				case "id_error":
					e.WillReturnResult(nativeBankIDErrorResult{1})
				case "id_zero":
					e.WillReturnResult(sqlmock.NewResult(0, 1))
				default:
					e.WillReturnResult(sqlmock.NewResult(id, 1))
					query, cols, v := nativeBankLogReadSQL, nativeBankRepoLogColumns, nativeBankRepoLogValues("345")
					if stage == "message" {
						query, cols, v = nativeBankMessageReadSQL, nativeBankRepoMessageColumns, nativeBankRepoMessageValues()
					}
					q := m.ExpectQuery(query).WithArgs(id)
					if name == "read_error" {
						q.WillReturnError(cause)
					} else {
						switch name {
						case "mismatch":
							v[1] = 1001
						case "null_time":
							v[10] = nil
						case "wrong_hang":
							v[11] = 0
						}
						rows := sqlmock.NewRows(cols)
						if name != "missing" {
							rows.AddRow(v...)
						}
						if name == "duplicate" {
							rows.AddRow(v...)
						}
						q.WillReturnRows(rows).RowsWillBeClosed()
					}
				}
				run := func() (auth.NativeMemberBankReceipt, error) {
					if stage == "banklog" {
						return o.InsertInterestLog(context.Background())
					}
					return o.InsertInterestMessage(context.Background(), legacy.TextFromString("title 'quoted"), legacy.TextFromString("content ? --"))
				}
				r, err := run()
				if err == nil || !r.Attempted || r.Confirmed {
					t.Fatalf("receipt=%+v %v", r, err)
				}
				if r, err := run(); err == nil || r.Attempted {
					t.Fatal("replayed failed INSERT")
				}
			})
		}
	}
}

func TestNativeMemberBankRepositoryCancellationAndZero(t *testing.T) {
	o, m := nativeBankRepoOpen(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := o.UpdateBalance(ctx)
	if !errors.Is(err, context.Canceled) || r.Attempted {
		t.Fatalf("canceled=%+v %v", r, err)
	}
	if r, err := o.UpdateBalance(context.Background()); err == nil || r.Attempted {
		t.Fatal("canceled operation replayed")
	}
	_ = m
	o, m = nativeBankRepoOpen(t)
	nativeBankRepoBalance(t, o, m, 1)
	nativeBankRepoLog(t, o, m, "345")
	r, err = o.InsertInterestMessage(context.Background(), legacy.Text{0xd800}, nil)
	if err == nil || r.Attempted {
		t.Fatal("malformed message wrote")
	}
	db, m := nativeBankRepoMock(t)
	p := nativeBankRepoPlan(t)
	p.Input.BankMoney = 0
	p, err = auth.PlanNativeMemberBankInterest(p.Input)
	if err != nil {
		t.Fatal(err)
	}
	nativeBankRepoGuards(t, m, p)
	m.ExpectQuery(nativeBankSnapshotSQL).WithArgs(int64(1000), int64(1003)).WillReturnRows(sqlmock.NewRows([]string{"userid", "siteid", "myBankMoney", "days"}).AddRow(1003, 1000, 0, 61))
	op, err := (NativeMemberBankInterestRepository{DB: db}).OpenBankInterest(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer op.Close()
	m.ExpectQuery(nativeBankTargetTimeSQL).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"target_time"}).AddRow(nativeBankRepoTarget))
	m.ExpectExec(nativeBankUpdateSQL).WithArgs(int64(0), nativeBankRepoTarget, int64(1000), int64(1003)).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectQuery(nativeBankBalanceReadSQL).WithArgs(int64(1000), int64(1003)).WillReturnRows(sqlmock.NewRows(nativeBankRepoBalanceColumns).AddRow(1003, 1000, 0, nativeBankRepoTarget))
	if r, err := op.UpdateBalance(context.Background()); err != nil || !r.Confirmed {
		t.Fatalf("zero=%+v %v", r, err)
	}
	if r, err := op.InsertInterestLog(context.Background()); err == nil || r.Attempted {
		t.Fatal("zero bank logged")
	}
}

func TestNativeMemberBankRepositoryReadbackFields(t *testing.T) {
	for _, stage := range []string{"banklog", "message"} {
		indices := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
		for _, index := range indices {
			t.Run(fmt.Sprintf("%s/field_%d", stage, index), func(t *testing.T) {
				o, m := nativeBankRepoOpen(t)
				nativeBankRepoBalance(t, o, m, 1)
				if stage == "message" {
					nativeBankRepoLog(t, o, m, "345")
				}
				query, cols, v, id := nativeBankLogReadSQL, nativeBankRepoLogColumns, nativeBankRepoLogValues("345"), int64(41)
				if stage == "banklog" {
					nativeBankRepoLogExec(m).WillReturnResult(sqlmock.NewResult(id, 1))
				} else {
					query, cols, v, id = nativeBankMessageReadSQL, nativeBankRepoMessageColumns, nativeBankRepoMessageValues(), 42
					nativeBankRepoMessageExec(m).WillReturnResult(sqlmock.NewResult(id, 1))
				}
				v[index] = "unexpected"
				if index == 10 {
					v[index] = nil
				}
				m.ExpectQuery(query).WithArgs(id).WillReturnRows(sqlmock.NewRows(cols).AddRow(v...))
				var r auth.NativeMemberBankReceipt
				var err error
				if stage == "banklog" {
					r, err = o.InsertInterestLog(context.Background())
				} else {
					r, err = o.InsertInterestMessage(context.Background(), legacy.TextFromString("title 'quoted"), legacy.TextFromString("content ? --"))
				}
				if err == nil || r.Confirmed || !r.Attempted {
					t.Fatalf("changed field accepted: %+v %v", r, err)
				}
			})
		}
	}
}

func TestNativeMemberBankRepositoryLaterContext(t *testing.T) {
	o, m := nativeBankRepoOpen(t)
	nativeBankRepoBalance(t, o, m, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	nativeBankRepoLogExec(m).WillDelayFor(250 * time.Millisecond).WillReturnResult(sqlmock.NewResult(41, 1))
	r, err := o.InsertInterestLog(ctx)
	if err == nil || !r.Attempted || r.Confirmed {
		t.Fatalf("later context ignored: %+v %v", r, err)
	}
	if r, err := o.InsertInterestLog(context.Background()); err == nil || r.Attempted {
		t.Fatal("canceled INSERT replayed")
	}
}

// Explicitly opt in only to the authorized local instance. Clone schemas, never
// source rows; even a failure must close the owned database's DROP ledger.
func TestNativeMemberBankMySQLOwned(t *testing.T) {
	if os.Getenv("KELIN_NATIVE_BANK_INTEGRATION") != "1" {
		t.Skip("owned local MySQL integration not requested")
	}
	password := os.Getenv("KELIN_NATIVE_BANK_ROOT_PASSWORD")
	if password == "" {
		t.Fatal("approved root credential unavailable")
	}
	const source = "kelin_runtime_work_a996309d38784182af838919cb9d3ae6"
	cfg := mysql.NewConfig()
	cfg.User = "root"
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = "127.0.0.1:13306"
	cfg.Timeout = 5 * time.Second
	cfg.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+08:00'", "sql_mode": "'STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION'", "autocommit": "1"}
	root, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("open approved root connection failed")
	}
	defer root.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var uuid, actor string
	var port int
	if err := root.QueryRowContext(ctx, "SELECT @@server_uuid,@@port,CURRENT_USER()").Scan(&uuid, &port, &actor); err != nil {
		t.Fatal("identity query failed")
	}
	if uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || port != 13306 || !strings.HasPrefix(actor, "root@") {
		t.Fatal("approved MySQL identity mismatch")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	owned := "native_bank_" + hex.EncodeToString(random[:])
	quoted := "`" + owned + "`"
	if _, err := root.ExecContext(ctx, "CREATE DATABASE "+quoted+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("create owned database failed")
	}
	t.Logf("owned_database=%s source_metadata_only=%s server_uuid=%s", owned, source, uuid)
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		if _, err := root.ExecContext(cleanup, "DROP DATABASE "+quoted); err != nil {
			t.Error("owned database DROP failed")
			return
		}
		var count int
		if err := root.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", owned).Scan(&count); err != nil || count != 0 {
			t.Error("owned database absence not confirmed")
		} else {
			t.Logf("owned_database_absent=%s", owned)
		}
	}()
	for _, table := range []string{"user", "wap_banklog", "wap_message"} {
		if _, err := root.ExecContext(ctx, "CREATE TABLE "+quoted+".`"+table+"` LIKE `"+source+"`.`"+table+"`"); err != nil {
			t.Fatal("clone source table metadata failed: " + table)
		}
	}
	cfg.DBName = owned
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("open owned connection failed")
	}
	defer db.Close()
	for _, c := range []struct {
		name string
		bank int64
		cash any
		days int64
	}{
		{"two_months", 1000, int64(345), 61}, {"zero_bank", 0, int64(345), 30}, {"null_cash", 1000, nil, 30},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := db.ExecContext(ctx, "DELETE FROM `wap_message`"); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, "DELETE FROM `wap_banklog`"); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, "DELETE FROM `user`"); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO `user` (`userid`,`siteid`,`nickname`,`password`,`money`,`myBankMoney`,`myBankTime`) VALUES (1003,1000,'fixture','fixture',?,?,TIMESTAMPADD(DAY,-?,CURRENT_TIMESTAMP(3)))", c.cash, c.bank, c.days); err != nil {
				t.Fatal(err)
			}
			i := nativeBankRepoPlan(t).Input
			i.BankMoney, i.Days = c.bank, c.days
			s := auth.NativeMemberBankInterestService{Store: NativeMemberBankInterestRepository{DB: db}, Now: func() (time.Time, error) { return time.Date(2026, 11, 15, 4, 34, 56, 0, time.UTC), nil }}
			r, err := s.Apply(ctx, i)
			if err != nil || r.State != "complete" {
				t.Fatalf("real service result=%+v error=%v", r, err)
			}
			var balance, days int64
			if err := db.QueryRowContext(ctx, "SELECT `myBankMoney`,DATEDIFF(CURRENT_DATE(),`myBankTime`) FROM `user` WHERE `userid`=1003 AND `siteid`=1000").Scan(&balance, &days); err != nil || balance != r.Plan.Balance || days != c.days%30 {
				t.Fatalf("real balance=%d days=%d %v", balance, days, err)
			}
			var logs, messages int
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_banklog`").Scan(&logs); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_message`").Scan(&messages); err != nil {
				t.Fatal(err)
			}
			want := 1
			if c.bank == 0 {
				want = 0
			}
			if logs != want || messages != want {
				t.Fatalf("real logs=%d messages=%d", logs, messages)
			}
			if c.bank != 0 {
				log := r.Receipts[1]
				if log.LeftMoneyValid != (c.cash != nil) || (c.cash != nil && log.LeftMoney != strconv.FormatInt(c.cash.(int64), 10)) {
					t.Fatalf("real cash=%+v", log)
				}
				var title, content string
				if err := db.QueryRowContext(ctx, "SELECT `title`,`content` FROM `wap_message`").Scan(&title, &content); err != nil {
					t.Fatal(err)
				}
				wantTitle := "\u60a8\u7684\u94f6\u884c\u6708\u7ed3\u606f:" + strconv.FormatInt(r.Plan.Months, 10) + "\u4e2a\u6708\uff0c\u5229\u606f:" + strconv.FormatInt(r.Plan.Interest, 10)
				if title != wantTitle || content != "\u6267\u884c\u65f6\u95f42026/11/15 12:34:56" {
					t.Fatalf("real title=%q content=%q", title, content)
				}
			}
			t.Logf("complete=true bank=%d months=%d interest=%d balance=%d remainder=%d confirmed=%d logs=%d messages=%d cash_null=%t", c.bank, r.Plan.Months, r.Plan.Interest, balance, days, len(r.Receipts), logs, messages, c.cash == nil)
			if op, err := (NativeMemberBankInterestRepository{DB: db}).OpenBankInterest(ctx, r.Plan); op != nil || !errors.Is(err, ErrNativeMemberBankConflict) {
				t.Fatal("stale hydration accepted after first write")
			}
		})
	}
}
