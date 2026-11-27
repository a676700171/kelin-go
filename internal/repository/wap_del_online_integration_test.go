package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const (
	delOnlineFixtureSite int64 = -922334410000000301
	delOnlineOtherSite   int64 = -922334410000000302
	delOnlineFirstFID    int64 = -922334410000000311
	delOnlineMarker            = "__codex_del_online__"
)

func openDelOnlineReplay(t *testing.T) *sql.DB {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || os.Getenv("KELIN_TEST_DEL_ONLINE_WRITES") != "1" {
		t.Skip("requires explicit KELIN_TEST_DEL_ONLINE_WRITES=1 and local MySQL configuration")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("DelOnline fixture replay is restricted to 127.0.0.1:13306/kelin")
	}
	if os.Getenv("KELIN_TEST_DEL_ONLINE_AS_APP") != "1" {
		if os.Getenv("KELIN_TEST_DEL_ONLINE_PASSWORD") == "" {
			t.Fatal("requires the existing local fixture credential; no grants are changed")
		}
		cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_DEL_ONLINE_PASSWORD"
	} else if cfg.MySQL.Username != "kelin" {
		t.Fatal("application replay requires the existing kelin account")
	}
	db, err := database.OpenLegacyCommandPool(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	// Raw SQL transaction state must survive each adapter's sql.Conn.Close.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	t.Cleanup(func() { db.Close() })
	return db
}

func requireDelOnlineSchema(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	var engine, collation, name string
	var next sql.NullInt64
	if err := db.QueryRowContext(ctx, "SELECT DATABASE(),ENGINE,TABLE_COLLATION,AUTO_INCREMENT FROM information_schema.tables WHERE table_schema=DATABASE() AND BINARY table_name='fcount'").Scan(&name, &engine, &collation, &next); err != nil || name != "kelin" || engine != "InnoDB" || collation != "utf8mb4_bin" || !next.Valid {
		t.Fatal("fcount engine/collation/identity preflight failed; no fixture writes", err)
	}
	for _, query := range []string{
		"SELECT COUNT(*) FROM information_schema.triggers WHERE trigger_schema=DATABASE() AND BINARY event_object_table='fcount'",
		"SELECT COUNT(*) FROM information_schema.key_column_usage WHERE (table_schema=DATABASE() AND BINARY table_name='fcount' AND referenced_table_name IS NOT NULL) OR (referenced_table_schema=DATABASE() AND BINARY referenced_table_name='fcount')",
	} {
		var count int
		if err := db.QueryRowContext(ctx, query).Scan(&count); err != nil || count != 0 {
			t.Fatal("fcount trigger/foreign-key preflight failed; no fixture writes", err)
		}
	}
	want := []struct {
		name, typ, extra, def string
	}{
		{"fid", "bigint", "auto_increment", ""},
		{"fyear", "varchar(50)", "", ""},
		{"fmonth", "varchar(50)", "", ""},
		{"fweek", "varchar(50)", "", ""},
		{"fday", "varchar(50)", "", ""},
		{"fhour", "varchar(50)", "", ""},
		{"fip", "varchar(200)", "", ""},
		{"fwindows", "varchar(50)", "", ""},
		{"fsystem", "varchar(50)", "", ""},
		{"furl", "varchar(250)", "", ""},
		{"ftime", "datetime", "DEFAULT_GENERATED", "CURRENT_TIMESTAMP"},
		{"fweeknum", "varchar(50)", "", ""},
		{"fuserid", "bigint", "", "0"},
		{"fuser", "varchar(50)", "", ""},
		{"userid", "bigint", "", "0"},
		{"nickname", "varchar(50)", "", ""},
		{"classid", "bigint", "", "0"},
		{"classname", "longtext", "", ""},
		{"SubMoneyFlag", "longtext", "", ""},
		{"HangBiaoShi", "int", "", ""},
	}
	rows, err := db.QueryContext(ctx, "SELECT COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,EXTRA,COLUMN_DEFAULT,COLLATION_NAME FROM information_schema.columns WHERE table_schema=DATABASE() AND BINARY table_name='fcount' ORDER BY ORDINAL_POSITION")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for rows.Next() {
		var column, typ, nullable, extra string
		var def, coll sql.NullString
		if err := rows.Scan(&column, &typ, &nullable, &extra, &def, &coll); err != nil || count >= len(want) {
			rows.Close()
			t.Fatal("fcount column preflight failed", err)
		}
		w := want[count]
		textColumn := strings.HasPrefix(w.typ, "varchar") || w.typ == "longtext"
		if column != w.name || typ != w.typ || (nullable == "YES") != (count != 0) || extra != w.extra || def.Valid != (w.def != "") || def.Valid && !strings.EqualFold(strings.TrimSuffix(def.String, "()"), w.def) || coll.Valid != textColumn || coll.Valid && coll.String != "utf8mb4_bin" {
			rows.Close()
			t.Fatalf("fcount column %d differs from the imported original mapping; no writes", count)
		}
		count++
	}
	err = rows.Err()
	rows.Close()
	if err != nil || count != len(want) {
		t.Fatal("fcount column count differs; no fixture writes", err)
	}
	rows, err = db.QueryContext(ctx, "SELECT INDEX_NAME,NON_UNIQUE,SEQ_IN_INDEX,COLUMN_NAME,COLLATION FROM information_schema.statistics WHERE table_schema=DATABASE() AND BINARY table_name='fcount' ORDER BY INDEX_NAME,SEQ_IN_INDEX")
	if err != nil {
		t.Fatal(err)
	}
	var indexes []string
	for rows.Next() {
		var index, column, direction string
		var nonUnique, ordinal int
		if err := rows.Scan(&index, &nonUnique, &ordinal, &column, &direction); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		indexes = append(indexes, index+":"+strconv.Itoa(nonUnique)+":"+strconv.Itoa(ordinal)+":"+column+":"+direction)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || !slices.Equal(indexes, []string{"PK_fcount:1:1:ftime:A", "PK_fcount:1:2:fuserid:A", "PK_fid:0:1:fid:A", "PL_S:1:1:fip:A", "PL_S:1:2:fuserid:A", "PL_S:1:3:userid:A"}) {
		t.Fatal("fcount original index membership differs; do not infer a primary key", err)
	}
}

type delOnlineSnapshot struct {
	rows int
	next sql.NullInt64
	hash [32]byte
}

func snapshotDelOnlineRows(ctx context.Context, db *sql.DB) (delOnlineSnapshot, error) {
	var result delOnlineSnapshot
	if err := db.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.tables WHERE table_schema=DATABASE() AND BINARY table_name='fcount'").Scan(&result.next); err != nil {
		return result, err
	}
	rows, err := db.QueryContext(ctx, "SELECT * FROM `fcount` ORDER BY `fid`")
	if err != nil {
		return result, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return result, err
	}
	values, args := make([]sql.RawBytes, len(columns)), make([]any, len(columns))
	for i := range values {
		args[i] = &values[i]
	}
	hash := sha256.New()
	for rows.Next() {
		if err := rows.Scan(args...); err != nil {
			return result, err
		}
		for _, value := range values {
			if value == nil {
				hash.Write([]byte{0})
				continue
			}
			hash.Write([]byte{1})
			var size [8]byte
			binary.LittleEndian.PutUint64(size[:], uint64(len(value)))
			hash.Write(size[:])
			hash.Write(value)
		}
		result.rows++
	}
	copy(result.hash[:], hash.Sum(nil))
	return result, rows.Err()
}

func checkDelOnlineSession(ctx context.Context, db *sql.DB, connection int64, transaction bool) error {
	var actual int64
	if err := db.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&actual); err != nil {
		return err
	}
	if actual != connection {
		return errors.New("DelOnline replay changed its single connection")
	}
	// MySQL has no MariaDB @@in_transaction variable. A reversible savepoint
	// probes the actual current transaction without an InnoDB metadata cache.
	if _, err := db.ExecContext(ctx, "SAVEPOINT codex_del_online_session_probe"); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "ROLLBACK TO SAVEPOINT codex_del_online_session_probe")
	if !transaction {
		var missing *mysql.MySQLError
		if !errors.As(err, &missing) || missing.Number != 1305 {
			return errors.New("DelOnline expected no active transaction")
		}
		return nil
	}
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "RELEASE SAVEPOINT codex_del_online_session_probe")
	return err
}

func requireDelOnlineSession(t *testing.T, ctx context.Context, db *sql.DB, connection int64, transaction bool) {
	t.Helper()
	if err := checkDelOnlineSession(ctx, db, connection, transaction); err != nil {
		t.Fatal("DelOnline replay connection/transaction invariant failed", err)
	}
}

func TestMySQLWAPDelOnlineFilteredTransaction(t *testing.T) {
	db := openDelOnlineReplay(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var principal string
	if err := db.QueryRowContext(ctx, "SELECT CURRENT_USER()").Scan(&principal); err != nil {
		t.Fatal(err)
	}
	wantPrincipal := "root@localhost"
	if os.Getenv("KELIN_TEST_DEL_ONLINE_AS_APP") == "1" {
		wantPrincipal = "kelin@localhost"
	}
	if principal != wantPrincipal {
		t.Fatal("saved command connection principal differs", principal)
	}
	t.Log("actual saved command principal:", principal)
	// AUTO_INCREMENT must come from the current engine, not cached table stats.
	if _, err := db.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		t.Fatal(err)
	}
	requireDelOnlineSchema(t, ctx, db)
	var collision int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `fcount` WHERE `fid` BETWEEN ? AND ? OR `fuserid` IN (?,?) OR BINARY `fip`=?", delOnlineFirstFID-7, delOnlineFirstFID, delOnlineFixtureSite, delOnlineOtherSite, delOnlineMarker).Scan(&collision); err != nil || collision != 0 {
		t.Fatal("reserved negative fixture collision; no writes", err)
	}
	before, err := snapshotDelOnlineRows(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	var connection int64
	if err := db.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&connection); err != nil {
		t.Fatal(err)
	}
	requireDelOnlineSession(t, ctx, db, connection, false)
	if _, err := db.ExecContext(ctx, "START TRANSACTION"); err != nil {
		t.Fatal(err)
	}
	// Rollback uses an independent deadline, including after Fatal/cancellation.
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := db.ExecContext(cleanup, "ROLLBACK"); err != nil {
			t.Error("DelOnline transaction rollback failed; inspect reserved fixture", err)
		}
		if _, err := db.ExecContext(cleanup, "SET timestamp=0"); err != nil {
			t.Error("DelOnline session clock reset failed", err)
		}
		if err := checkDelOnlineSession(cleanup, db, connection, false); err != nil {
			t.Error("DelOnline rollback connection/transaction invariant failed", err)
		}
		after, err := snapshotDelOnlineRows(cleanup, db)
		if err != nil || before != after {
			t.Error("DelOnline rollback did not preserve total rows, AUTO_INCREMENT and all original fcount bytes", err)
		} else {
			t.Log("ROLLBACK verified: connection ID, all original fcount bytes, total rows and AUTO_INCREMENT unchanged; no user or schema writes.")
		}
	}()
	requireDelOnlineSession(t, ctx, db, connection, true)
	for i, fixture := range []struct {
		owner any
		at    any
	}{
		{delOnlineFixtureSite, "2026-10-30 11:58:00"},
		{delOnlineFixtureSite, "2026-10-30 11:59:00"},
		{delOnlineFixtureSite, "2026-10-30 12:01:00"},
		{delOnlineFixtureSite, "2026-10-30 12:02:00"},
		{delOnlineFixtureSite, "2026-10-30 12:03:00"},
		{delOnlineFixtureSite, nil},
		{delOnlineOtherSite, "2026-10-30 11:58:00"},
		{nil, "2026-10-30 11:58:00"},
	} {
		if _, err := db.ExecContext(ctx, "INSERT INTO `fcount` (`fid`,`fuserid`,`ftime`,`fip`,`userid`) VALUES (?,?,?,?,?)", delOnlineFirstFID-int64(i), fixture.owner, fixture.at, delOnlineMarker, delOnlineFixtureSite); err != nil {
			t.Fatal("reserved transactional fcount fixture insert failed", err)
		}
	}
	fixture, err := snapshotDelOnlineRows(ctx, db)
	if err != nil || fixture.rows != before.rows+8 || fixture.next != before.next {
		t.Fatal("explicit negative fid changed AUTO_INCREMENT or row count", err)
	}
	if _, err := db.ExecContext(ctx, "SAVEPOINT codex_del_online_fixture"); err != nil {
		t.Fatal(err)
	}
	runtime := NewWAPBLLRuntimeWithCommands(Users{Timeout: time.Nanosecond}, db, nil)
	bll, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	text := legacy.TextFromString
	site := text(strconv.FormatInt(delOnlineFixtureSite, 10))
	for _, c := range []struct {
		name, expectedClock string
		fraction            int
		site, interval      legacy.Text
		deleted             []int
		errorParameter      string
		errorNumber         int
	}{
		{"datetime-below-minute-carry", "2026-10-30 12:00:00", 998334000, site, text("1"), []int{0}, "", 0},
		{"datetime-carry-strict-greater", "2026-10-30 12:01:00", 999000000, site, text("2"), []int{0}, "", 0},
		{"datetime-carry-one-minute", "2026-10-30 12:01:00", 999000000, site, text("1"), []int{0, 1}, "", 0},
		{"null-interval", "2026-10-30 12:01:00", 999000000, site, nil, nil, "", 0},
		{"exact-zero-skip", "2026-10-30 12:01:00", 999000000, site, text("0"), nil, "", 0},
		{"nonexact-zero-executes", "2026-10-30 12:01:00", 999000000, site, text("00"), []int{0, 1}, "", 0},
		{"negative-one-keeps-equal-future", "2026-10-30 12:01:00", 999000000, site, text("-1"), []int{0, 1, 2}, "", 0},
		{"negative-two-keeps-equal-future", "2026-10-30 12:01:00", 999000000, site, text("-2"), []int{0, 1, 2, 3}, "", 0},
		{"interval-error-atomic", "2026-10-30 12:01:00", 999000000, site, text("bad"), nil, "@delTime", 245},
		{"site-error-atomic", "2026-10-30 12:01:00", 999000000, text("-922334410000000301x"), text("00"), nil, "@SiteID", 8114},
		{"site-overflow-atomic", "2026-10-30 12:01:00", 999000000, text("-9999999999999999999"), text("00"), nil, "@SiteID", 8115},
		{"null-interval-still-converts-site", "2026-10-30 12:01:00", 999000000, text("-bad"), nil, nil, "@SiteID", 8114},
		{"interval-error-before-site-error", "2026-10-30 12:01:00", 999000000, text("-bad"), text("bad"), nil, "@delTime", 245},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Cleanup(func() {
				if _, err := db.ExecContext(ctx, "ROLLBACK TO SAVEPOINT codex_del_online_fixture"); err != nil {
					t.Error("DelOnline fixture savepoint restore failed", err)
				}
				restored, err := snapshotDelOnlineRows(ctx, db)
				if err != nil || restored != fixture {
					t.Error("DelOnline savepoint did not restore all fcount cells and identity", err)
				}
			})
			requireDelOnlineSession(t, ctx, db, connection, true)
			at := time.Date(2026, 10, 30, 12, 0, 59, c.fraction, legacy.Shanghai())
			if _, err := db.ExecContext(ctx, "SET timestamp=?", float64(at.Unix())+float64(at.Nanosecond())/1e9); err != nil {
				t.Fatal(err)
			}
			var actualClock string
			if err := db.QueryRowContext(ctx, "SELECT DATE_FORMAT("+visitMinuteClockSQL("CURRENT_TIMESTAMP(6)")+",'%Y-%m-%d %H:%i:%s')").Scan(&actualClock); err != nil || actualClock != c.expectedClock {
				t.Fatal("frozen GETDATE minute differs from original SQL evidence", actualClock, err)
			}
			// No all-site DELETE is allowed, even if a future case is misconfigured.
			parameters, prepareErr := legacy.PrepareWAPDelOnlineParameters(c.site, c.interval, legacy.WAPDelOnlineSQLZeroEqual)
			if prepareErr == nil && !parameters.Skip && (!parameters.Filtered || parameters.SiteID == nil || *parameters.SiteID != delOnlineFixtureSite) {
				t.Fatal("test refused a nonfixture/unfiltered DelOnline command")
			}
			err := bll.DelOnline(ctx, c.site, c.interval)
			if c.errorParameter != "" {
				var conversion *legacy.WAPDelOnlineParameterError
				if !errors.As(err, &conversion) || conversion.Parameter != c.errorParameter || conversion.Number != c.errorNumber {
					t.Fatal("original conversion error/order differs", err)
				}
				unchanged, readErr := snapshotDelOnlineRows(ctx, db)
				if readErr != nil || unchanged != fixture {
					t.Fatal("failed conversion partially changed fcount/identity", readErr)
				}
			} else if err != nil {
				t.Fatal("filtered DelOnline adapter failed", err)
			}
			requireDelOnlineSession(t, ctx, db, connection, true)
			for i := 0; i < 8; i++ {
				var present int
				want := 1
				if slices.Contains(c.deleted, i) {
					want = 0
				}
				if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `fcount` WHERE `fid`=? AND BINARY `fip`=?", delOnlineFirstFID-int64(i), delOnlineMarker).Scan(&present); err != nil || present != want {
					t.Fatalf("fixture %d deletion/NULL/site/boundary differs: count=%d err=%v", i, present, err)
				}
			}
			state, err := snapshotDelOnlineRows(ctx, db)
			if err != nil || state.rows != before.rows+8-len(c.deleted) || state.next != before.next {
				t.Fatal("filtered DELETE changed nonfixture rows or AUTO_INCREMENT", err)
			}
		})
	}
}
