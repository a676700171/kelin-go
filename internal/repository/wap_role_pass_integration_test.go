package repository

import (
	"context"
	"database/sql"
	"os"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func openRolePassReplay(t *testing.T, fixtures bool) *sql.DB {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || fixtures && os.Getenv("KELIN_TEST_ROLE_PASS_FIXTURES") != "1" {
		t.Skip("requires managed MySQL and explicit temporary role fixtures opt-in")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("role replay restricted to managed development database")
	}
	if fixtures {
		cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_ROLE_PASS_PASSWORD"
		if os.Getenv(cfg.MySQL.PasswordEnv) == "" {
			t.Fatal("fixture root credential missing")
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

func requireRolePassEmptyOriginal(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, table := range []string{"sys_role_class", "sys_user_role"} {
		var engine, collation string
		var next sql.NullInt64
		if err := db.QueryRow("SELECT ENGINE,TABLE_COLLATION,AUTO_INCREMENT FROM information_schema.tables WHERE table_schema=DATABASE() AND BINARY table_name=?", table).Scan(&engine, &collation, &next); err != nil || engine != "InnoDB" || collation != "utf8mb4_bin" || next.Valid {
			t.Fatal("original role heap metadata differs", table, err)
		}
		for _, q := range []string{
			"SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema=DATABASE() AND BINARY table_name=?",
			"SELECT COUNT(*) FROM information_schema.triggers WHERE trigger_schema=DATABASE() AND BINARY event_object_table=?",
			"SELECT COUNT(*) FROM information_schema.table_constraints WHERE table_schema=DATABASE() AND BINARY table_name=?",
		} {
			var n int
			if err := db.QueryRow(q, table).Scan(&n); err != nil || n != 0 {
				t.Fatal("unexpected role index/trigger/constraint", table, n, err)
			}
		}
		first, second := "role_id", "classid"
		if table == "sys_user_role" {
			first, second = "user_id", "role_id"
		}
		want := []string{first, second, "siteid", "HangBiaoShi"}
		rows, err := db.Query("SELECT COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA FROM information_schema.columns WHERE table_schema=DATABASE() AND BINARY table_name=? ORDER BY ORDINAL_POSITION", table)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for rows.Next() {
			var name, typ, nullable, extra string
			var def sql.NullString
			if err := rows.Scan(&name, &typ, &nullable, &def, &extra); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			expectedType, expectedNull := "bigint", "NO"
			if n == 3 {
				expectedType, expectedNull = "int", "YES"
			}
			if n >= 4 || name != want[n] || typ != expectedType || nullable != expectedNull || def.Valid || extra != "" {
				rows.Close()
				t.Fatal("original role column differs", table, name, typ, nullable, extra)
			}
			n++
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		if n != 4 {
			t.Fatal("original role column count differs", n)
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM `" + table + "`").Scan(&count); err != nil || count != 0 {
			t.Fatal("original empty role baseline changed", table, count, err)
		}
	}
}

func TestMySQLWAPRolePassOriginalEmptyTables(t *testing.T) {
	db := openRolePassReplay(t, false)
	requireRolePassEmptyOriginal(t, db)
	var principal string
	if err := db.QueryRow("SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "kelin@localhost" {
		t.Fatal("not actual application principal", principal, err)
	}
	c := &WAPBLLConnection{CommandDB: db}
	for _, values := range [][2]string{{"7", "99"}, {"+0007", "00099"}, {"-7", "-99"}, {"NULL", "99"}, {"7", "NULL"}} {
		data, err := c.QueryRolePass(context.Background(), 1, rolePassSource(values[0], values[1]))
		if err != nil || data == nil || len(data.Tables.Values) != 1 || len(data.Tables.Values[0].Rows.Values) != 0 {
			t.Fatal("missing table/query failure treated as zero rows", err)
		}
	}
	requireRolePassEmptyOriginal(t, db)
	t.Log("actual application kelin@localhost: two original 4-column empty heaps, SELECT only, no fabricated roles")
}

func TestMySQLWAPRolePassTemporaryMatrix(t *testing.T) {
	db := openRolePassReplay(t, true)
	requireRolePassEmptyOriginal(t, db)
	var principal string
	if err := db.QueryRow("SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "root@localhost" {
		t.Fatal("not fixture principal", principal, err)
	}
	// Session-local copies shadow only this one connection. No business role
	// is inserted, and the actual application connection cannot see the copies.
	created := []string{}
	defer func() {
		for _, table := range created {
			if _, err := db.Exec("DROP TEMPORARY TABLE `" + table + "`"); err != nil {
				t.Error("temporary cleanup failed", err)
			}
		}
		requireRolePassEmptyOriginal(t, db)
	}()
	setup, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Close()
	for _, table := range []string{"sys_role_class", "sys_user_role"} {
		first, second := "role_id", "classid"
		if table == "sys_user_role" {
			first, second = "user_id", "role_id"
		}
		// MySQL rejects CREATE TEMPORARY TABLE x LIKE database.x (1066).
		// Use the exact four-column heap verified immediately above instead.
		ddl := "CREATE TEMPORARY TABLE `" + table + "` (`" + first + "` BIGINT NOT NULL,`" + second + "` BIGINT NOT NULL,`siteid` BIGINT NOT NULL,`HangBiaoShi` INT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
		if _, err := setup.ExecContext(context.Background(), ddl); err != nil {
			t.Fatal(err)
		}
		created = append(created, table)
	}
	for _, q := range []string{
		"INSERT INTO `sys_role_class` VALUES (-10,-99,-1000,NULL),(-10,-99,-2000,7),(-11,-98,-1000,NULL),(-12,-97,-3000,NULL)",
		"INSERT INTO `sys_user_role` VALUES (-7,-10,-4000,NULL),(-7,-10,-5000,8),(-8,-11,-1000,NULL),(-9,-13,-3000,NULL)",
	} {
		if _, err := setup.ExecContext(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	if err := setup.Close(); err != nil {
		t.Fatal(err)
	}
	c := &WAPBLLConnection{CommandDB: db}
	checks := []struct {
		user, class string
		want        bool
	}{
		{"-7", "-99", true}, {" -0007\t", "-00099\r\n", true}, {"-7", "-98", false}, {"-8", "-98", true}, {"-9", "-97", false}, {"-7", "99", false}, {"NULL", "-99", false}, {"-7", "NULL", false}, {"-9223372036854775808", "-99", false}, {"9223372036854775807", "-99", false},
	}
	for _, tc := range checks {
		data, err := c.QueryRolePass(context.Background(), 1, rolePassSource(tc.user, tc.class))
		if err != nil {
			t.Fatal(tc, err)
		}
		p := auth.WAPCountDatasetSteps(nil)
		got, err := auth.IsWAPUserRightPASS(legacy.TextFromString(tc.user), legacy.TextFromString(tc.class), auth.WAPRolePassSteps{Connection: func() (any, error) { return c, nil }, ExecuteDataset: func(any, int32, legacy.Text) (any, error) { return data, nil }, Tables: p.Tables, Table: p.Table, Rows: p.Rows, Count: p.Count})
		if err != nil || got != tc.want {
			t.Fatal("temporary real role matrix differs", tc, got, err)
		}
	}
	for _, table := range created {
		rows, err := db.Query("SELECT * FROM `" + table + "` LIMIT 0")
		if err != nil {
			t.Fatal(err)
		}
		names, err := rows.Columns()
		rows.Close()
		if err != nil || len(names) != 4 || !slices.Equal(names[2:], []string{"siteid", "HangBiaoShi"}) {
			t.Fatal("temporary original projection changed", err, names)
		}
	}
	t.Log("10 real MySQL temporary role cases: cross-site and duplicate roles retained, NULL and boundaries; original heaps untouched and verified after DROP TEMPORARY TABLE")
}
