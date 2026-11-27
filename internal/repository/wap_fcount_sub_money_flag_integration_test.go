package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func openFcountFlagReplay(t *testing.T, temporary bool) *sql.DB {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || temporary && os.Getenv("KELIN_TEST_FCOUNT_FLAG_FIXTURES") != "1" {
		t.Skip("requires managed MySQL and explicit temporary Fcount flag opt-in")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("Fcount replay restricted to managed development database")
	}
	if temporary {
		cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_FCOUNT_FLAG_PASSWORD"
		if os.Getenv(cfg.MySQL.PasswordEnv) == "" {
			t.Fatal("temporary fixture credential missing")
		}
	}
	db, err := database.OpenLegacyCommandPool(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	t.Cleanup(func() { db.Close() })
	return db
}

type fcountFlagSnapshotRow struct {
	ID   string      `json:"id"`
	IP   legacy.Text `json:"ip"`
	Site *string     `json:"site"`
	User *string     `json:"user"`
	Flag legacy.Text `json:"flag"`
}

func originalFcountFlagState(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query("SELECT `fid`,`fip`,`fuserid`,`userid`,`SubMoneyFlag` FROM `kelin`.`fcount` ORDER BY `fid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var state []fcountFlagSnapshotRow
	for rows.Next() {
		var id string
		var ip, site, user, flag sql.NullString
		if err := rows.Scan(&id, &ip, &site, &user, &flag); err != nil {
			t.Fatal(err)
		}
		row := fcountFlagSnapshotRow{ID: id}
		if ip.Valid {
			row.IP = legacy.TextFromString(ip.String)
		}
		if site.Valid {
			v := site.String
			row.Site = &v
		}
		if user.Valid {
			v := user.String
			row.User = &v
		}
		if flag.Valid {
			row.Flag = legacy.TextFromString(flag.String)
		}
		state = append(state, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	var table, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `kelin`.`fcount`").Scan(&table, &ddl); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(struct {
		DDL  string
		Rows []fcountFlagSnapshotRow
	}{ddl, state})
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestMySQLWAPFcountFlagOriginalRows(t *testing.T) {
	db := openFcountFlagReplay(t, false)
	before := originalFcountFlagState(t, db)
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_fcount_flag.json")
	if err != nil {
		t.Fatal(err)
	}
	var source struct {
		Rows []fcountFlagSnapshotRow `json:"source_before"`
	}
	var current struct{ Rows []fcountFlagSnapshotRow }
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(before), &current); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(source.Rows, current.Rows) {
		t.Fatalf("source backup Fcount flag baseline differs: source rows=%d mysql rows=%d; do not seed/repair", len(source.Rows), len(current.Rows))
	}
	var principal string
	if err := db.QueryRow("SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "kelin@localhost" {
		t.Fatal("not original application principal", err)
	}
	c := &WAPBLLConnection{CommandDB: db}
	for _, tc := range []struct{ site, user, ip, want string }{
		{"1000", "0", "127.0.0.1", ""}, {"1000", "0", "192.0.2.11", "~,~,"},
		{"1000", "1000", "192.0.2.11", "ADMPASS,"}, {" +001000 ", " +001000 ", "192.0.2.11 ", "ADMPASS,"},
		{"1000", "1000", "127.0.0.1", ""}, {"2000", "1000", "192.0.2.11", ""},
	} {
		got, err := replayFcountFlag(t, c, tc.site, tc.user, tc.ip)
		if err != nil || got == nil || got.String() != tc.want {
			t.Fatal("original flag storage/leaf differs", tc.site, tc.user, tc.ip, got, err)
		}
	}
	if after := originalFcountFlagState(t, db); after != before {
		t.Fatal("original Fcount schema/flag rows changed")
	}
	t.Log("6 real application Fcount SELECTs through original leaf: original null/flags, parsed IDs, trailing space, absent rows, site isolation; original state unchanged")
}

func TestMySQLWAPFcountFlagCurrentRows(t *testing.T) {
	db := openFcountFlagReplay(t, false)
	before := originalFcountFlagState(t, db)
	var principal string
	if err := db.QueryRow("SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "kelin@localhost" {
		t.Fatal("not original application principal", err)
	}
	c := &WAPBLLConnection{CommandDB: db}
	for _, tc := range []struct{ site, user, ip, want string }{
		{"1000", "0", "127.0.0.1", "~,~,~,"}, {"1000", "0", "192.0.2.11", "~,~,"},
		{"1000", "1000", "192.0.2.11", "ADMPASS,"}, {" +001000 ", " +001000 ", "127.0.0.1 ", "ADMPASS,"},
		{"1000", "1000", "127.0.0.2", ""}, {"2000", "1000", "192.0.2.11", ""},
	} {
		got, err := replayFcountFlag(t, c, tc.site, tc.user, tc.ip)
		if err != nil || got == nil || got.String() != tc.want {
			t.Fatal("captured current MySQL flag/leaf differs", tc.site, tc.user, tc.ip, got, err)
		}
	}
	if after := originalFcountFlagState(t, db); after != before {
		t.Fatal("current Fcount schema/flag rows changed")
	}
	t.Log("6 current application flag reads verified; current 4 rows differ from original backup 3 rows (fid453 flag changed, fid456 added). This is not backup-data equivalence; no data repaired")
}

func TestMySQLWAPFcountFlagTemporaryRows(t *testing.T) {
	db := openFcountFlagReplay(t, true)
	before := originalFcountFlagState(t, db)
	var table, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `kelin`.`fcount`").Scan(&table, &ddl); err != nil || !strings.EqualFold(table, "fcount") {
		t.Fatal("unexpected Fcount DDL identity", err)
	}
	const prefix = "CREATE TABLE `"
	if !strings.HasPrefix(ddl, prefix) {
		t.Fatal("unexpected Fcount DDL prefix")
	}
	name, _, ok := strings.Cut(ddl[len(prefix):], "`")
	if !ok || !strings.EqualFold(name, table) {
		t.Fatal("unexpected Fcount DDL target")
	}
	setup, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Close()
	if _, err := setup.ExecContext(context.Background(), strings.Replace(ddl, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		// Release the sole pool slot before cleanup, including a Fatal setup path.
		if err := setup.Close(); err != nil && !errors.Is(err, sql.ErrConnDone) {
			t.Error(err)
		}
		if _, err := db.Exec("DROP TEMPORARY TABLE `fcount`"); err != nil {
			t.Error("temporary Fcount cleanup failed", err)
		}
		if after := originalFcountFlagState(t, db); after != before {
			t.Error("original Fcount schema/flag rows changed")
		}
	}()
	for _, row := range []struct {
		ip   string
		site int64
		user int64
		flag any
	}{
		{"2001:DB8::A ", -1000, -1000, "CPASS7,"}, {"::1", -1000, 0, nil}, {"::2", -1000, 0, ""},
		{"::1", -2000, 0, "foreign"}, {"::1", -1000, 1, "other-user"},
	} {
		if _, err := setup.ExecContext(context.Background(), "INSERT INTO `fcount` (`fip`,`fuserid`,`userid`,`SubMoneyFlag`) VALUES(?,?,?,?)", row.ip, row.site, row.user, row.flag); err != nil {
			t.Fatal(err)
		}
	}
	if err := setup.Close(); err != nil {
		t.Fatal(err)
	}
	c := &WAPBLLConnection{CommandDB: db}
	for _, tc := range []struct{ site, user, ip, want string }{
		{"-1000", "-1000", "2001:db8::a", "CPASS7,"}, {"-1000", "0", "::1", ""}, {"-1000", "0", "::2", ""},
		{"-2000", "0", "::1", "foreign"}, {"-1000", "1", "::1", "other-user"}, {"-1000", "0", "::3", ""},
	} {
		got, err := replayFcountFlag(t, c, tc.site, tc.user, tc.ip)
		if err != nil || got == nil || got.String() != tc.want {
			t.Fatal("temporary Fcount flag differs", tc, got, err)
		}
	}
	if _, err := db.Exec("INSERT INTO `fcount` (`fip`,`fuserid`,`userid`,`SubMoneyFlag`) VALUES('::1 ',-1000,0,'second')"); err != nil {
		t.Fatal(err)
	}
	if _, err := replayFcountFlag(t, c, "-1000", "0", "::1"); !errors.Is(err, auth.ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("ambiguous original first-row winner invented", err)
	}
	t.Log("6 session-local MySQL reads plus duplicate-order guard; real copied schema, setup pinned, SELECT-only adapter, DROP and qualified original snapshot verification")
}
