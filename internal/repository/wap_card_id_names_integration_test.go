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
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func openCardReplay(t *testing.T, temporary bool) *sql.DB {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || temporary && os.Getenv("KELIN_TEST_CARD_FIXTURES") != "1" {
		t.Skip("requires managed MySQL and explicit temporary Card opt-in")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("Card replay restricted to managed development database")
	}
	if temporary {
		cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_CARD_PASSWORD"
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

func originalCardState(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query("SELECT * FROM `kelin`.`wap2_smallType` ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var state [][]*string
	for rows.Next() {
		cells := make([]sql.NullString, 8)
		dest := make([]any, 8)
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		row := make([]*string, 8)
		for i, c := range cells {
			if c.Valid {
				v := c.String
				row[i] = &v
			}
		}
		state = append(state, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_card_names.json")
	if err != nil {
		t.Fatal(err)
	}
	var source struct {
		Before struct{ Rows [][]*string } `json:"source_before"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(state, source.Before.Rows) {
		t.Fatal("Card original snapshot changed; do not repair/seed it")
	}
	var table, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `kelin`.`wap2_smallType`").Scan(&table, &ddl); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(struct {
		DDL  string
		Rows [][]*string
	}{ddl, state})
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func replayCardNames(t *testing.T, db *sql.DB, site, ids, lang string) (legacy.Text, error) {
	t.Helper()
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Fatal("explicit original NLS resource required")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c := &WAPBLLConnection{CommandDB: db}
	p := auth.WAPCardIDDatasetSteps()
	p.Trim = auth.TrimWAPVersionAuto
	p.Numeric = auth.WAPRequestNumeric
	p.Connection = func() (any, error) { return c, nil }
	p.ExecuteDataset = func(_ any, command int32, source legacy.Text) (any, error) {
		return c.QueryCardIDNames(context.Background(), command, source)
	}
	p.MyID = func(id, lang legacy.Text) (legacy.Text, error) {
		return auth.GetWAPMyID(id, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: auth.NewWAPCultureSteps(engine).IndexOf})
	}
	return auth.GetWAPCardIDNames(legacy.TextFromString(site), legacy.TextFromString(ids), legacy.TextFromString(lang), p)
}

func TestMySQLWAPCardOriginalRows(t *testing.T) {
	db := openCardReplay(t, false)
	before := originalCardState(t, db)
	var principal string
	if err := db.QueryRow("SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "kelin@localhost" {
		t.Fatal("not original application principal", err)
	}
	for _, tc := range []struct{ site, ids, lang, want string }{
		{"1000", "101|100|101", "2", "\u94f6\u5361\u4f1a\u5458 ; <img src=\"/NetImages/vip.gif\" alt=\"PIC\"/> ; "},
		{"1000", "100|101", "0", "\u94f6\u5361\u4f1a\u5458 ; <img src=\"/NetImages/vip.gif\" alt=\"\u56fe\"/> ; "},
		{"1000", "101", "1", "<img src=\"/NetImages/vip.gif\" alt=\"\u5716\"/> ; "},
		{"2000", "100|101", "0", " "}, {"1000", "notnumeric| |bad", "2", ""}, {"1000", "9223372036854775807", "0", " "},
	} {
		got, err := replayCardNames(t, db, tc.site, tc.ids, tc.lang)
		if err != nil || got.String() != tc.want {
			t.Fatal("original Card data/display differs", tc.site, tc.ids, got.String(), err)
		}
	}
	if after := originalCardState(t, db); after != before {
		t.Fatal("original Card schema/data changed")
	}
	t.Log("6 real application Card reads: original 100/101 rows, duplicate input retained in SQL, database order, language/image, empty-vs-space; original schema/data unchanged")
}

func TestMySQLWAPCardTemporaryComparison(t *testing.T) {
	db := openCardReplay(t, true)
	before := originalCardState(t, db)
	var table, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `kelin`.`wap2_smallType`").Scan(&table, &ddl); err != nil {
		t.Fatal(err)
	}
	setup, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Close()
	var sqlMode string
	if err := setup.QueryRowContext(context.Background(), "SELECT @@SESSION.sql_mode").Scan(&sqlMode); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(table, "wap2_smallType") {
		t.Fatal("unexpected original Card table identity")
	}
	const createPrefix = "CREATE TABLE `"
	if !strings.HasPrefix(ddl, createPrefix) {
		t.Fatal("unexpected original Card DDL prefix")
	}
	ddlName, _, found := strings.Cut(ddl[len(createPrefix):], "`")
	if !found || !strings.EqualFold(ddlName, table) {
		t.Fatal("unexpected original Card DDL target")
	}
	// lower_case_table_names=1 normalizes the DDL's name, while SHOW's first
	// column can echo the requested casing. Copy the validated actual DDL.
	ddl = strings.Replace(ddl, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)
	if _, err := setup.ExecContext(context.Background(), ddl); err != nil {
		t.Fatal(err)
	}
	defer func() {
		// Fatal setup errors must release the sole pool slot before cleanup.
		if err := setup.Close(); err != nil && !errors.Is(err, sql.ErrConnDone) {
			t.Error("temporary setup release failed", err)
		}
		if _, err := db.Exec("DROP TEMPORARY TABLE `wap2_smallType`"); err != nil {
			t.Error("temporary Card cleanup failed", err)
		}
		if _, err := db.Exec("SET SESSION sql_mode=?", sqlMode); err != nil {
			t.Error("temporary SQL mode restore failed", err)
		}
		if after := originalCardState(t, db); after != before {
			t.Error("original Card schema/data changed")
		}
	}()
	// Preserve an explicit synthetic zero ID rather than MySQL identity's
	// auto-generated value. This setting is local to the fixture connection.
	if !strings.Contains(sqlMode, "NO_AUTO_VALUE_ON_ZERO") {
		if _, err := setup.ExecContext(context.Background(), "SET SESSION sql_mode=?", sqlMode+",NO_AUTO_VALUE_ON_ZERO"); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct {
		id, site  int64
		name, typ string
	}{
		{-100, -1000, "alpha", "CARD "}, {-101, -1000, "/NetImages/vip.gif", "card"}, {0, -1000, "zero", "card"},
		{-102, -1000, "excluded", "group"}, {-103, -2000, "foreign", "card"},
	} {
		if _, err := setup.ExecContext(context.Background(), "INSERT INTO `wap2_smallType` (`id`,`siteid`,`subclassName`,`maker`,`rank`,`systype`) VALUES(?,?,?,0,0,?)", row.id, row.site, row.name, row.typ); err != nil {
			t.Fatal(err)
		}
	}
	if err := setup.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ site, ids, want string }{
		{"-1000", "-100", "alpha ; zero ; "}, {"-1000", "-101", "<img src=\"/NetImages/vip.gif\" alt=\"PIC\"/> ; zero ; "},
		{"-1000", "-102", "zero ; "}, {"-1000", "-103", "zero ; "}, {"-2000", "-103", "foreign ; "}, {"NULL", "-100", " "},
	} {
		got, err := replayCardNames(t, db, tc.site, tc.ids, "2")
		if err != nil || got.String() != tc.want {
			t.Fatal("temporary Card comparison/sentinel differs", tc, got.String(), err)
		}
	}
	t.Log("6 session-local MySQL Card cases: ASCII case/trailing space, site filter, zero sentinel; setup pinned, adapter SELECT-only, DROP followed by original-state verification")
}
