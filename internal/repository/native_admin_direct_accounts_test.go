package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeDirectAccountTestRepository(t *testing.T) (NativeAdminDirectAccountsRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeAdminDirectAccountsRepository{Pool: NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second,
		Binding: NativeMemberCommonEffectsBinding{ServerUUID: "account-server", Schema: "kelin", Actor: "fixture@localhost"}}}, mock
}

func nativeDirectAccountTestDDL(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

func nativeDirectAccountUserDDL(t *testing.T, layout bool) string {
	if layout {
		return nativeDirectAccountTestDDL(t, "admin_site_settings_runtime_user_ddl.txt")
	}
	return nativeDirectAccountTestDDL(t, "mysql_wap_user_write_ddl.txt")
}

func nativeDirectAccountBinding(mock sqlmock.Sqlmock, wrong bool) {
	server := "account-server"
	if wrong {
		server = "other-server"
	}
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).
		AddRow(server, "kelin", "fixture@localhost", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}

func nativeDirectAccountMetadata(mock sqlmock.Sqlmock, table, ddl string) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow(table, ddl))
	mock.ExpectQuery("^SHOW GRANTS$").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT ALL PRIVILEGES ON `kelin`.* TO 'fixture'@'localhost'"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func nativeDirectAccountUserGuard(mock sqlmock.Sqlmock, ddl string) {
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "schema", "roles", "packet"}).
		AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(1<<24)))
	nativeDirectAccountMetadata(mock, "user", ddl)
}

func nativeDirectAccountFK(mock sqlmock.Sqlmock, query string, count int64) {
	mock.ExpectQuery(regexp.QuoteMeta(query)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
}

func nativeDirectAccountFixture(columns []string) []sql.NullString {
	cells := make([]sql.NullString, len(columns))
	for i := range cells {
		cells[i] = sql.NullString{String: "", Valid: true}
	}
	values := map[string]string{"userid": "1000", "siteid": "1000", "username": "owner", "nickname": "[name]", "city": "[city]",
		"password": "old-password", "managerlvl": "00", "lockuser": "0", "rmb": "3.1250", "expr": "4", "mybankmoney": "9",
		"regtime": "2020-02-29 13:14:15", "lastlogintime": "2026-11-16 10:20:30", "endtime": "2026-11-16 10:20:30.007",
		"mybanktime": "2026-11-16 10:20:30.123", "version": strings.Repeat("0|", 66) + "tail"}
	for i, column := range columns {
		if value, ok := values[strings.ToLower(column)]; ok {
			cells[i].String = value
		}
		if strings.EqualFold(column, "SidTimeOut") || column == "HangBiaoShi" {
			cells[i] = sql.NullString{}
		}
	}
	return cells
}

func nativeDirectAccountValues(cells []sql.NullString) []driver.Value {
	values := make([]driver.Value, len(cells))
	for i, cell := range cells {
		if cell.Valid {
			values[i] = cell.String
		}
	}
	return values
}

func nativeDirectAccountArgs(args []any) []driver.Value {
	values := make([]driver.Value, len(args))
	for i, value := range args {
		values[i] = value
	}
	return values
}

func nativeDirectAccountSnapshot(mock sqlmock.Sqlmock, columns []string, cells []sql.NullString, duplicate bool) {
	rows := sqlmock.NewRows(columns)
	if cells != nil {
		rows.AddRow(nativeDirectAccountValues(cells)...)
		if duplicate {
			rows.AddRow(nativeDirectAccountValues(cells)...)
		}
	}
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUserSnapshotSQL(columns))).WithArgs(int64(1000), int64(1000)).WillReturnRows(rows)
}

func nativeDirectAccountLease(t *testing.T, r NativeAdminDirectAccountsRepository) *sql.Conn {
	t.Helper()
	// Detached module tests do not manufacture matched-row pool provenance.
	// Public unqualified-command rejection is tested separately below.
	conn, err := r.Pool.CommandDB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestNativeAdminDirectAccountsReadExact65ProjectionAndCLRSeconds(t *testing.T) {
	for _, layout := range []bool{false, true} {
		for _, byName := range []bool{false, true} {
			t.Run(strings.Join([]string{map[bool]string{true: "layout", false: "original"}[layout], map[bool]string{true: "name", false: "id"}[byName]}, "_"), func(t *testing.T) {
				r, mock := nativeDirectAccountTestRepository(t)
				nativeDirectAccountBinding(mock, false)
				mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("user", nativeDirectAccountUserDDL(t, layout)))
				cells := nativeDirectAccountFixture(nativeAdminDirectAccountColumns)
				before := slices.Clone(cells)
				query := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectAccountQuery(byName)))
				if byName {
					query.WithArgs("owner")
				} else {
					query.WithArgs(int64(1000))
				}
				query.WillReturnRows(sqlmock.NewRows(nativeAdminDirectAccountColumns).AddRow(nativeDirectAccountValues(cells)...))
				var accountID int64
				if byName {
					account, err := r.FindAdminByName(context.Background(), "owner")
					if err != nil || account == nil {
						t.Fatal(err)
					}
					accountID = account.UserID
					if account.Profile.EndTime.Nanosecond() != 0 || account.Profile.MyBankTime.Nanosecond() != 0 || account.Profile.Nickname != "name" || account.Profile.City != "city" || account.SIDTimeOut != "" {
						t.Fatal("CLR mapping changed")
					}
				} else {
					account, err := r.FindAdminByID(context.Background(), 1000)
					if err != nil || account == nil {
						t.Fatal(err)
					}
					accountID = account.UserID
					if account.Profile.EndTime.Nanosecond() != 0 || account.Profile.MyBankMoney != 9 {
						t.Fatal("raw fractional date or bank field leaked into display")
					}
				}
				if accountID != 1000 || !slices.Equal(before, cells) {
					t.Fatal("account scope or raw cells changed")
				}
			})
		}
	}
}

func TestNativeAdminDirectAccountsReadFailuresAreAtomic(t *testing.T) {
	for _, scenario := range []string{"binding", "ddl", "projection", "duplicate", "foreign_id", "ordinary_name", "utf8", "date", "expr_null", "rmb_null", "rows", "missing"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectAccountTestRepository(t)
			nativeDirectAccountBinding(mock, scenario == "binding")
			if scenario != "binding" {
				ddl := nativeDirectAccountUserDDL(t, true)
				if scenario == "ddl" {
					ddl = strings.Replace(ddl, "PRIMARY KEY (`userid`)", "KEY (`userid`)", 1)
				}
				mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("user", ddl))
				if scenario != "ddl" {
					columns := slices.Clone(nativeAdminDirectAccountColumns)
					cells := nativeDirectAccountFixture(columns)
					switch scenario {
					case "projection":
						columns[2] = "wrong"
					case "foreign_id":
						cells[0].String = "1001"
					case "ordinary_name":
						cells[5].String = "02"
					case "utf8":
						cells[3].String = string([]byte{0xff})
					case "date":
						cells[52].String = "0000-00-00 00:00:00"
					case "expr_null":
						cells[63] = sql.NullString{}
					case "rmb_null":
						cells[62] = sql.NullString{}
					}
					rows := sqlmock.NewRows(columns)
					if scenario != "missing" {
						rows.AddRow(nativeDirectAccountValues(cells)...)
					}
					if scenario == "duplicate" {
						rows.AddRow(nativeDirectAccountValues(cells)...)
					}
					if scenario == "rows" {
						rows.RowError(0, errors.New("private row error"))
					}
					byName := scenario == "ordinary_name"
					query := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectAccountQuery(byName)))
					if byName {
						query.WithArgs("owner")
					} else {
						query.WithArgs(int64(1000))
					}
					query.WillReturnRows(rows)
				}
			}
			if scenario == "ordinary_name" {
				account, err := r.FindAdminByName(context.Background(), "owner")
				if err == nil || account != nil {
					t.Fatal("ordinary account admitted")
				}
			} else {
				account, err := r.FindAdminByID(context.Background(), 1000)
				if scenario == "missing" {
					if err != nil || account != nil {
						t.Fatal("missing account fabricated", err)
					}
					return
				}
				if err == nil || account != nil {
					t.Fatal("failed account read returned data")
				}
			}
		})
	}
}

func TestNativeAdminDirectAccountsDisplayDateStrictShape(t *testing.T) {
	for _, value := range []string{"0001-01-01 00:00:00", "2024-02-29 23:59:59.123456", "9999-12-31 23:59:59.997"} {
		result, err := nativeAdminDirectDisplayDate(value)
		if err != nil || result != value[:19] {
			t.Fatal("seconds conversion changed date", err)
		}
	}
	for _, value := range []string{"", "2023-02-29 00:00:00", "0000-01-01 00:00:00", "2026-11-16T00:00:00", "2026-11-16 00:00:00.", "2026-11-16 00:00:00.1234567", "2026-11-16 00:00:00Z", "2026-11-16 24:00:00"} {
		if _, err := nativeAdminDirectDisplayDate(value); err == nil {
			t.Fatal("invalid raw date accepted")
		}
	}
}

func TestNativeAdminDirectAccountsSIDFullCASAndOnlySIDReadback(t *testing.T) {
	for _, layout := range []bool{false, true} {
		for _, unchanged := range []bool{false, true} {
			t.Run(strings.Join([]string{map[bool]string{true: "layout", false: "original"}[layout], map[bool]string{true: "unchanged", false: "write"}[unchanged]}, "_"), func(t *testing.T) {
				r, mock := nativeDirectAccountTestRepository(t)
				conn := nativeDirectAccountLease(t, r)
				ddl := nativeDirectAccountUserDDL(t, layout)
				columns := nativeDefaultsSchemaColumns(ddl)
				cells := nativeDirectAccountFixture(columns)
				sid := "0123456789ABCDEF"
				sidIndex := slices.Index(columns, "SidTimeOut")
				if unchanged {
					cells[sidIndex] = sql.NullString{String: sid, Valid: true}
				}
				before := slices.Clone(cells)
				nativeDirectAccountUserGuard(mock, ddl)
				nativeDirectAccountFK(mock, nativeDefaultsForeignKeySQL, 0)
				nativeDirectAccountSnapshot(mock, columns, cells, false)
				if !unchanged {
					query, args, _, err := nativeAdminDirectSIDUpdate(columns, cells, sid)
					if err != nil || strings.Count(query, " <=> ") != len(columns) || !strings.HasPrefix(query, "UPDATE `user` SET `SidTimeOut`=? WHERE `userid`=? AND `siteid`=?") {
						t.Fatal("full raw scoped CAS lost", err)
					}
					nativeDirectAccountBinding(mock, false)
					nativeDirectAccountUserGuard(mock, ddl)
					nativeDirectAccountFK(mock, nativeDefaultsForeignKeySQL, 0)
					mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
					fresh := slices.Clone(cells)
					fresh[sidIndex] = sql.NullString{String: sid, Valid: true}
					nativeDirectAccountSnapshot(mock, columns, fresh, false)
				}
				attempted, err := r.setSIDOnLease(context.Background(), conn, 1000, 1000, sid)
				if err != nil || attempted == unchanged || !slices.Equal(before, cells) {
					t.Fatal("SID state/raw cells changed", err, attempted)
				}
			})
		}
	}
}

type nativeDirectAccountWriteResult struct {
	id, rows          int64
	idError, rowError error
}

func (r nativeDirectAccountWriteResult) LastInsertId() (int64, error) { return r.id, r.idError }
func (r nativeDirectAccountWriteResult) RowsAffected() (int64, error) { return r.rows, r.rowError }

func TestNativeAdminDirectAccountsSIDWriteFailuresDoNotRetry(t *testing.T) {
	for _, scenario := range []string{"exec", "rows_error", "zero", "many", "read_error", "missing", "duplicate", "other_cell", "raw_fraction", "row_error"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, r)
			ddl := nativeDirectAccountUserDDL(t, true)
			columns := nativeDefaultsSchemaColumns(ddl)
			cells := nativeDirectAccountFixture(columns)
			sid := "0123456789ABCDEF"
			nativeDirectAccountUserGuard(mock, ddl)
			nativeDirectAccountFK(mock, nativeDefaultsForeignKeySQL, 0)
			nativeDirectAccountSnapshot(mock, columns, cells, false)
			nativeDirectAccountBinding(mock, false)
			nativeDirectAccountUserGuard(mock, ddl)
			nativeDirectAccountFK(mock, nativeDefaultsForeignKeySQL, 0)
			query, args, _, err := nativeAdminDirectSIDUpdate(columns, cells, sid)
			if err != nil {
				t.Fatal(err)
			}
			exec := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...)
			result := nativeDirectAccountWriteResult{rows: 1}
			switch scenario {
			case "zero":
				result.rows = 0
			case "many":
				result.rows = 2
			case "rows_error":
				result.rowError = errors.New("unknown affected rows")
			}
			if scenario == "exec" {
				exec.WillReturnError(errors.New("write connection lost"))
			} else {
				exec.WillReturnResult(result)
			}
			if scenario != "exec" && scenario != "rows_error" && scenario != "zero" && scenario != "many" {
				read := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUserSnapshotSQL(columns))).WithArgs(int64(1000), int64(1000))
				if scenario == "read_error" {
					read.WillReturnError(errors.New("readback lost"))
				} else {
					fresh := slices.Clone(cells)
					fresh[slices.Index(columns, "SidTimeOut")] = sql.NullString{String: sid, Valid: true}
					if scenario == "other_cell" {
						fresh[4].String = "changed password"
					}
					if scenario == "raw_fraction" {
						fresh[slices.Index(columns, "endTime")].String = "2026-11-16 10:20:30.000"
					}
					rows := sqlmock.NewRows(columns)
					if scenario != "missing" {
						rows.AddRow(nativeDirectAccountValues(fresh)...)
					}
					if scenario == "duplicate" {
						rows.AddRow(nativeDirectAccountValues(fresh)...)
					}
					if scenario == "row_error" {
						rows.RowError(0, errors.New("readback row error"))
					}
					read.WillReturnRows(rows)
				}
			}
			attempted, err := r.setSIDOnLease(context.Background(), conn, 1000, 1000, sid)
			if !attempted || err == nil {
				t.Fatal("failed attempted SID reported success")
			}
			if scenario == "zero" {
				if !errors.Is(err, ErrNativeAdminDirectAccountConflict) {
					t.Fatal(err)
				}
			} else if !errors.Is(err, ErrNativeAdminDirectAccountUnconfirmed) {
				t.Fatal("write ambiguity lost", err)
			}
		})
	}
}

func TestNativeAdminDirectAccountsSIDFreshAdmissionBeforeDML(t *testing.T) {
	for _, scenario := range []string{"locked", "ordinary", "date", "missing", "duplicate", "binding_race", "foreign_key_race"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, r)
			ddl := nativeDirectAccountUserDDL(t, true)
			columns := nativeDefaultsSchemaColumns(ddl)
			cells := nativeDirectAccountFixture(columns)
			switch scenario {
			case "locked":
				cells[slices.Index(columns, "LockUser")].String = "1"
			case "ordinary":
				cells[5].String = "02"
			case "date":
				cells[slices.Index(columns, "endTime")].String = "invalid"
			}
			nativeDirectAccountUserGuard(mock, ddl)
			nativeDirectAccountFK(mock, nativeDefaultsForeignKeySQL, 0)
			if scenario == "missing" {
				nativeDirectAccountSnapshot(mock, columns, nil, false)
			} else {
				nativeDirectAccountSnapshot(mock, columns, cells, scenario == "duplicate")
			}
			if scenario == "binding_race" {
				nativeDirectAccountBinding(mock, true)
			}
			if scenario == "foreign_key_race" {
				nativeDirectAccountBinding(mock, false)
				nativeDirectAccountUserGuard(mock, ddl)
				nativeDirectAccountFK(mock, nativeDefaultsForeignKeySQL, 1)
			}
			attempted, err := r.setSIDOnLease(context.Background(), conn, 1000, 1000, "0123456789ABCDEF")
			if attempted || err == nil {
				t.Fatal("fresh SID admission failure reached DML")
			}
		})
	}
}

func TestNativeAdminDirectAccountsSIDRechecksFullDDLPacketAndTriggers(t *testing.T) {
	for _, scenario := range []string{"packet", "ddl", "trigger"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, r)
			ddl := nativeDirectAccountUserDDL(t, true)
			columns := nativeDefaultsSchemaColumns(ddl)
			cells := nativeDirectAccountFixture(columns)
			nativeDirectAccountUserGuard(mock, ddl)
			nativeDirectAccountFK(mock, nativeDefaultsForeignKeySQL, 0)
			nativeDirectAccountSnapshot(mock, columns, cells, false)
			nativeDirectAccountBinding(mock, false)
			packet := int64(1 << 24)
			if scenario == "packet" {
				packet = 4096
			}
			mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "schema", "roles", "packet"}).
				AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", packet))
			if scenario != "packet" {
				freshDDL := ddl
				if scenario == "ddl" {
					freshDDL = strings.Replace(ddl, "`SidTimeOut` varchar(16)", "`SidTimeOut` varchar(32)", 1)
				}
				mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("user", freshDDL))
				if scenario == "trigger" {
					mock.ExpectQuery("^SHOW GRANTS$").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT ALL PRIVILEGES ON `kelin`.* TO 'fixture'@'localhost'"))
					mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
				}
			}
			attempted, err := r.setSIDOnLease(context.Background(), conn, 1000, 1000, "0123456789ABCDEF")
			if attempted || err == nil {
				t.Fatal("drifted SID write guard reached DML")
			}
		})
	}
}

func nativeDirectAccountLogGuard(mock sqlmock.Sqlmock, ddl string) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(1 << 24))
	nativeDirectAccountMetadata(mock, "wap_log", ddl)
	nativeDirectAccountFK(mock, nativeAdminDirectLogFK, 0)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1))
}

func nativeDirectAccountLogPrepare(mock sqlmock.Sqlmock, ddl string) {
	nativeDirectAccountLogGuard(mock, ddl)
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectLogClockSQL())).WillReturnRows(sqlmock.NewRows([]string{"clock"}).AddRow("2026-11-16 10:20:30.123000"))
	nativeDirectAccountBinding(mock, false)
	nativeDirectAccountLogGuard(mock, ddl)
}

func nativeDirectAccountLogRead(mock sqlmock.Sqlmock, scenario string) {
	query := "SELECT " + nativeAdminDirectAccountProjection(nativeAdminDirectLogColumns) + " FROM `wap_log` WHERE `id`=? LIMIT 2"
	read := mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(77))
	if scenario == "read_error" {
		read.WillReturnError(errors.New("private readback error"))
		return
	}
	values := []driver.Value{"77", "1000", "1000", "owner", "2", nativeAdminDirectLoginInfo, "127.0.0.1", "2026-11-16 10:20:30.123", nil}
	if scenario == "marker" {
		values[8] = "0"
	}
	if scenario == "foreign" {
		values[1] = "1001"
	}
	rows := sqlmock.NewRows(nativeAdminDirectLogColumns)
	if scenario != "missing" {
		rows.AddRow(values...)
	}
	if scenario == "duplicate" {
		rows.AddRow(values...)
	}
	if scenario == "row_error" {
		rows.RowError(0, errors.New("private row error"))
	}
	read.WillReturnRows(rows)
}

func TestNativeAdminDirectAccountsLoginLogCompleteWitnessAndUniqueReadback(t *testing.T) {
	for _, file := range []string{"mysql_wap_log_visit_write_ddl.txt", "online_visit_wap_log_20261107.sql"} {
		t.Run(file, func(t *testing.T) {
			r, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, r)
			ddl := nativeDirectAccountTestDDL(t, file)
			nativeDirectAccountLogPrepare(mock, ddl)
			mock.ExpectExec(regexp.QuoteMeta(nativeAdminDirectLogInsert)).WithArgs(int64(1000), int64(1000), "owner", nativeAdminDirectLoginInfo, "127.0.0.1", "2026-11-16 10:20:30.123").WillReturnResult(sqlmock.NewResult(77, 1))
			nativeDirectAccountLogRead(mock, "success")
			attempted, err := r.recordLoginOnLease(context.Background(), conn, 1000, 1000, "owner", "127.0.0.1")
			if !attempted || err != nil {
				t.Fatal("real log insert/readback failed", err)
			}
		})
	}
}

func TestNativeAdminDirectAccountsLoginLogUnknownSchemaNeverWrites(t *testing.T) {
	r, mock := nativeDirectAccountTestRepository(t)
	conn := nativeDirectAccountLease(t, r)
	ddl := nativeDirectAccountTestDDL(t, "online_visit_wap_log_20261107.sql")
	ddl = strings.Replace(ddl, "`oper_time` datetime(3)", "`oper_time` datetime(6)", 1)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(1 << 24))
	mock.ExpectQuery("SHOW CREATE TABLE `wap_log`").WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("wap_log", ddl))
	attempted, err := r.recordLoginOnLease(context.Background(), conn, 1000, 1000, "owner", "127.0.0.1")
	if attempted || err == nil {
		t.Fatal("unknown full log DDL reached DML")
	}
}

func TestNativeAdminDirectAccountsLoginLogClockAndBindingFailBeforeDML(t *testing.T) {
	for _, scenario := range []string{"zero", "sql_minimum", "microseconds", "off_grid", "binding_race"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, r)
			nativeDirectAccountLogGuard(mock, nativeDirectAccountTestDDL(t, "online_visit_wap_log_20261107.sql"))
			clock := "2026-11-16 10:20:30.123000"
			switch scenario {
			case "zero":
				clock = "0000-00-00 00:00:00"
			case "sql_minimum":
				clock = "1752-12-31 23:59:59.997"
			case "microseconds":
				clock = "2026-11-16 10:20:30.123456"
			case "off_grid":
				clock = "2026-11-16 10:20:30.124"
			}
			mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectLogClockSQL())).WillReturnRows(sqlmock.NewRows([]string{"clock"}).AddRow(clock))
			if scenario == "binding_race" {
				nativeDirectAccountBinding(mock, true)
			}
			attempted, err := r.recordLoginOnLease(context.Background(), conn, 1000, 1000, "owner", "127.0.0.1")
			if attempted || err == nil {
				t.Fatal("unqualified login clock/binding reached DML")
			}
		})
	}
}

func TestNativeAdminDirectAccountsLoginLogPacketFKAndIdentityFailBeforeDML(t *testing.T) {
	for _, scenario := range []string{"packet", "foreign_key", "allocator"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, r)
			packet := int64(1 << 24)
			if scenario == "packet" {
				packet = 8192
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(packet))
			if scenario != "packet" {
				nativeDirectAccountMetadata(mock, "wap_log", nativeDirectAccountTestDDL(t, "online_visit_wap_log_20261107.sql"))
				foreign := int64(0)
				if scenario == "foreign_key" {
					foreign = 1
				}
				nativeDirectAccountFK(mock, nativeAdminDirectLogFK, foreign)
				if scenario == "allocator" {
					mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(2, 1))
				}
			}
			attempted, err := r.recordLoginOnLease(context.Background(), conn, 1000, 1000, "owner", "127.0.0.1")
			if attempted || err == nil {
				t.Fatal("unqualified log metadata reached DML")
			}
		})
	}
}

func TestNativeAdminDirectAccountsLoginLogAmbiguityDoesNotRetry(t *testing.T) {
	for _, scenario := range []string{"exec", "zero", "many", "rows_error", "id_error", "id_zero", "read_error", "missing", "duplicate", "marker", "foreign", "row_error"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, r)
			nativeDirectAccountLogPrepare(mock, nativeDirectAccountTestDDL(t, "online_visit_wap_log_20261107.sql"))
			exec := mock.ExpectExec(regexp.QuoteMeta(nativeAdminDirectLogInsert)).WithArgs(int64(1000), int64(1000), "owner", nativeAdminDirectLoginInfo, "127.0.0.1", "2026-11-16 10:20:30.123")
			result := nativeDirectAccountWriteResult{id: 77, rows: 1}
			switch scenario {
			case "zero":
				result.rows = 0
			case "many":
				result.rows = 2
			case "rows_error":
				result.rowError = errors.New("row count unknown")
			case "id_error":
				result.idError = errors.New("id unknown")
			case "id_zero":
				result.id = 0
			}
			if scenario == "exec" {
				exec.WillReturnError(errors.New("ambiguous execution"))
			} else {
				exec.WillReturnResult(result)
			}
			if slices.Contains([]string{"read_error", "missing", "duplicate", "marker", "foreign", "row_error"}, scenario) {
				nativeDirectAccountLogRead(mock, scenario)
			}
			attempted, err := r.recordLoginOnLease(context.Background(), conn, 1000, 1000, "owner", "127.0.0.1")
			if !attempted || !errors.Is(err, ErrNativeAdminDirectAccountUnconfirmed) {
				t.Fatal("ambiguous log became success/retry", err)
			}
		})
	}
}

func TestNativeAdminDirectAccountsMenuCompleteSchemaAndOriginalAssignment(t *testing.T) {
	for _, scenario := range []string{"success", "missing", "null_optional", "mandatory_null", "foreign", "similar_id", "date", "utf8", "projection", "duplicate", "schema"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectAccountTestRepository(t)
			nativeDirectAccountBinding(mock, false)
			ddl := nativeAdminDirectMenuDDL
			if scenario == "schema" {
				ddl = strings.Replace(ddl, "PRIMARY KEY (`id`)", "KEY (`id`)", 1)
			}
			mock.ExpectQuery("SHOW CREATE TABLE `BackGround_menu`").WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("BackGround_menu", ddl))
			if scenario != "schema" {
				columns := strings.Split(nativeAdminDirectMenuColumns, ",")
				values := []driver.Value{"7", "1000", "assigned", `{"name":"group","smalllistVo":[]}`, ",1000,1001,", "style", "-1", "2026-11-16 10:20:30.123", nil}
				switch scenario {
				case "mandatory_null":
					values[2] = nil
				case "null_optional":
					values[3], values[5], values[7] = nil, nil, nil
				case "foreign":
					values[1] = "1001"
				case "similar_id":
					values[4] = ",10010,"
				case "date":
					values[7] = "0000-01-01 00:00:00"
				case "utf8":
					values[3] = string([]byte{0xff})
				case "projection":
					columns[3] = "other"
				}
				rows := sqlmock.NewRows(columns)
				if scenario != "missing" {
					rows.AddRow(values...)
				}
				if scenario == "duplicate" {
					rows.AddRow(values...)
				}
				query := "SELECT " + nativeAdminDirectAccountProjection(strings.Split(nativeAdminDirectMenuColumns, ",")) + " FROM `BackGround_menu` WHERE `siteid`=? AND `touserid` LIKE ? LIMIT 1"
				mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000), "%,1000,%").WillReturnRows(rows)
			}
			menu, err := r.LoadNativeAdminMenu(context.Background(), 1000, 1000)
			if scenario == "missing" {
				if err != nil || menu != nil {
					t.Fatal("missing menu fabricated", err)
				}
				return
			}
			if scenario == "success" || scenario == "null_optional" {
				if err != nil || menu == nil || menu.ID != 7 || menu.SiteID != 1000 || menu.Rank != -1 || menu.Marker != 0 || menu.AddedAt.Nanosecond() != 0 {
					t.Fatal("assigned menu mapping changed", err)
				}
				if scenario == "null_optional" && (menu.AddedAt.Year() != 1 || menu.Content != "" || menu.Style != "") {
					t.Fatal("NULL source defaults changed")
				}
			} else if err == nil || menu != nil {
				t.Fatal("invalid assigned menu returned data")
			}
		})
	}
}

func TestNativeAdminDirectAccountsMenuExactWitnessMutations(t *testing.T) {
	withoutAllocator := strings.Replace(nativeAdminDirectMenuDDL, " AUTO_INCREMENT=0", "", 1)
	if !nativeAdminDirectMenuDDLProven(withoutAllocator) || !nativeAdminDirectMenuDDLProven(strings.Replace(nativeAdminDirectMenuDDL, "AUTO_INCREMENT=0", "AUTO_INCREMENT=987", 1)) {
		t.Fatal("captured allocator variants lost")
	}
	for _, mutation := range []string{
		strings.Replace(nativeAdminDirectMenuDDL, "`background_menu`", "`other`", 1),
		strings.Replace(nativeAdminDirectMenuDDL, "varchar(1000)", "varchar(999)", 1),
		strings.Replace(nativeAdminDirectMenuDDL, "datetime(3)", "datetime(6)", 1),
		strings.Replace(nativeAdminDirectMenuDDL, "PRIMARY KEY (`id`)", "KEY (`id`)", 1),
		strings.Replace(nativeAdminDirectMenuDDL, "utf8mb4_bin", "utf8mb4_general_ci", 1),
		nativeAdminDirectMenuDDL + "\n",
	} {
		if nativeAdminDirectMenuDDLProven(mutation) {
			t.Fatal("unknown menu DDL accepted")
		}
	}
}

func TestNativeAdminDirectAccountsInvalidInputsAndUnqualifiedCommandsBeforeSQL(t *testing.T) {
	r, mock := nativeDirectAccountTestRepository(t)
	for _, sid := range []string{"", "0000000000000000", "0123456789ABCDEFG", "0123456789ABCDE", "0123456789ABCDEG"} {
		if err := r.SetUserSID(context.Background(), 1000, 1000, sid); !errors.Is(err, ErrNativeAdminDirectAccountInvalid) {
			t.Fatal("invalid SID reached pool", err)
		}
	}
	if err := r.SetUserSID(context.Background(), 1000, 1000, "0123456789ABCDEF"); !errors.Is(err, ErrNativeAdminDirectPool) {
		t.Fatal("unqualified command accepted", err)
	}
	if err := r.RecordAdminLogin(context.Background(), 1000, 1000, "owner", "127.0.0.1"); !errors.Is(err, ErrNativeAdminDirectPool) {
		t.Fatal("log used unqualified command", err)
	}
	if _, err := r.FindAdminByID(context.Background(), 0); !errors.Is(err, ErrNativeAdminDirectAccountInvalid) {
		t.Fatal(err)
	}
	if _, err := r.FindAdminByName(context.Background(), string([]byte{0xff})); !errors.Is(err, ErrNativeAdminDirectAccountInvalid) {
		t.Fatal(err)
	}
	if _, err := r.LoadNativeAdminMenu(context.Background(), 0, 1000); !errors.Is(err, ErrNativeAdminDirectAccountInvalid) {
		t.Fatal(err)
	}
	if err := r.RecordAdminLogin(context.Background(), 1000, 1000, strings.Repeat("x", 51), "ip"); !errors.Is(err, ErrNativeAdminDirectAccountInvalid) {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminDirectAccountsCleanupFailurePreservesWriteUncertainty(t *testing.T) {
	closeErr := errors.New("lease cleanup failed")
	for _, attempted := range []bool{false, true} {
		for _, prior := range []error{nil, ErrNativeAdminDirectAccountConflict} {
			result := nativeAdminDirectAccountCleanupError(attempted, prior, closeErr)
			if !errors.Is(result, closeErr) || errors.Is(result, ErrNativeAdminDirectAccountUnconfirmed) != attempted {
				t.Fatal("cleanup uncertainty classification changed")
			}
			if prior != nil && !errors.Is(result, prior) {
				t.Fatal("earlier failure was discarded")
			}
		}
	}
	if nativeAdminDirectAccountCleanupError(true, nil, nil) != nil {
		t.Fatal("successful cleanup invented a failure")
	}
}
