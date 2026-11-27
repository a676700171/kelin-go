package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"kelin-go/internal/config"
)

var bbsSearchFalseIsolationName = regexp.MustCompile(`^kelin_bbs_false_[a-f0-9]{32}$`)
var bbsIsolatedExplicitCharset = regexp.MustCompile("(?m)^(  `[A-Za-z_][A-Za-z0-9_]*` (?:varchar\\([0-9]+\\)|longtext)) CHARACTER SET utf8mb4 (COLLATE utf8mb4_bin(?:[ ,].*)?)$")

// SHOW CREATE may expand an implied column charset in a newly created schema.
// Only this redundant declaration is normalized; defaults, allocator, indexes
// and every other byte remain significant. Column metadata is checked as well.
func bbsIsolatedDDLShape(ddl string) string {
	return bbsIsolatedExplicitCharset.ReplaceAllString(ddl, "$1 $2")
}

func bbsIsolatedColumns(db *sql.DB, schema, table string) ([][]sql.NullString, error) {
	rows, err := db.Query("SELECT COLUMN_NAME,ORDINAL_POSITION,COLUMN_DEFAULT,IS_NULLABLE,DATA_TYPE,CHARACTER_MAXIMUM_LENGTH,CHARACTER_OCTET_LENGTH,NUMERIC_PRECISION,NUMERIC_SCALE,DATETIME_PRECISION,CHARACTER_SET_NAME,COLLATION_NAME,COLUMN_TYPE,COLUMN_KEY,EXTRA,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY ORDINAL_POSITION", schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, 16)
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		result = append(result, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, rows.Close()
}

// This separately authorized fixture avoids MySQL's TEMPORARY-table reopen
// limitation without changing production SQL. The caller seeds only the two
// cloned tables; source kelin is never a write target. No opt-in, no DB calls.
func beginBBSSearchFalseFixture(t *testing.T, db, witness *sql.DB) func() {
	t.Helper()
	if os.Getenv("KELIN_TEST_BBS_SEARCH_FALSE_ISOLATED") != "1" {
		t.Fatal("isolated forum acceptance requires separately approved KELIN_TEST_BBS_SEARCH_FALSE_ISOLATED=1; no automatic database creation")
	}
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || os.Getenv("KELIN_TEST_BBS_SEARCH_FALSE_FIXTURES") != "1" || os.Getenv("KELIN_TEST_USER_VISIT_FIXTURES") != "1" || db == nil || witness == nil || db == witness {
		t.Fatal("isolated forum fixture requires the existing managed pinned DB and independent source witness")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || db.Stats().MaxOpenConnections != 1 || witness.Stats().MaxOpenConnections != 1 {
		t.Fatal("isolated forum fixture scope must remain the existing managed local kelin source and single-connection pools", err)
	}
	ctx := context.Background()
	checkPinned := func(conn *sql.Conn) error {
		return conn.Raw(func(actual any) error {
			wrapped, ok := actual.(*bbsSearchFalseTraceConn)
			if !ok {
				return errors.New("isolated forum fixture requires the actual SQL trace connection")
			}
			if _, ok := wrapped.Conn.(*userVisitWritePinnedConn); !ok {
				return errors.New("isolated forum fixture requires the existing reconnect-refusing pinned connection")
			}
			return nil
		})
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPinned(conn); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	var catalog, principal, serverUUID string
	var connectionID int64
	err = conn.QueryRowContext(ctx, "SELECT DATABASE(),CURRENT_USER(),@@server_uuid,CONNECTION_ID()").Scan(&catalog, &principal, &serverUUID, &connectionID)
	closeErr := conn.Close()
	if err != nil || closeErr != nil || catalog != "kelin" || principal != "root@localhost" || serverUUID == "" || connectionID <= 0 {
		t.Fatal("isolated forum pinned source identity failed", err, closeErr)
	}
	var witnessCatalog, witnessPrincipal, witnessUUID string
	var witnessID int64
	if err := witness.QueryRow("SELECT DATABASE(),CURRENT_USER(),@@server_uuid,CONNECTION_ID()").Scan(&witnessCatalog, &witnessPrincipal, &witnessUUID, &witnessID); err != nil || witnessCatalog != "kelin" || witnessPrincipal != principal || witnessUUID != serverUUID || witnessID <= 0 || witnessID == connectionID {
		t.Fatal("isolated forum source witness is not an independent same-server local source connection", err)
	}
	before := bbsSourceWitness(t, witness)
	if bbsSourceWitness(t, db) != before {
		t.Fatal("isolated forum baseline contains changed source rows/DDL or leftover temporary-table shadows")
	}
	ddl := make(map[string]string)
	for _, table := range []string{"class", "wap_bbs"} {
		var name, definition string
		if err := witness.QueryRow("SHOW CREATE TABLE `kelin`.`"+table+"`").Scan(&name, &definition); err != nil || name != table || !strings.HasPrefix(definition, "CREATE TABLE `"+table+"` (") || strings.Contains(definition, "CREATE TEMPORARY TABLE") {
			t.Fatal("isolated forum requires original source ordinary-table DDL", table, err)
		}
		ddl[table] = definition
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_bbs_false_" + hex.EncodeToString(random[:])
	if !bbsSearchFalseIsolationName.MatchString(schema) {
		t.Fatal("isolated forum random database name outside exact owned whitelist")
	}
	var exists int
	if err := witness.QueryRow("SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("isolated forum random database is not fresh; refuses reuse", err)
	}
	created, dropped := false, false
	verifySource := func() {
		t.Helper()
		var current string
		if err := witness.QueryRow("SELECT DATABASE()").Scan(&current); err != nil || current != "kelin" {
			t.Error("isolated forum independent source witness catalog changed", err)
			return
		}
		if bbsSourceWitness(t, witness) != before {
			t.Error("isolated forum fixtures changed original source complete class/wap_bbs rows or DDL")
		}
		if err := db.QueryRow("SELECT DATABASE()").Scan(&current); err != nil || current != "kelin" {
			t.Error("isolated forum pinned connection was not restored to source kelin", err)
			return
		}
		if bbsSourceWitness(t, db) != before {
			t.Error("isolated forum same-session restored source full rows/DDL differ")
		}
	}
	cleanup := func() {
		t.Helper()
		defer verifySource()
		if !bbsSearchFalseIsolationName.MatchString(schema) || schema == "kelin" {
			t.Error("isolated forum cleanup ownership-name guard changed; refusing DROP")
			return
		}
		if !created {
			if dropped {
				if err := witness.QueryRow("SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
					t.Error("isolated forum previously dropped owned database is present again", err)
				}
			}
			return
		}
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Error("isolated forum original pinned connection unavailable; refusing witness-connection DROP", err)
			return
		}
		defer conn.Close()
		var current, user, uuid string
		var id int64
		if err := checkPinned(conn); err != nil {
			t.Error("isolated forum cleanup pinned boundary changed; refusing DROP", err)
			return
		}
		if err := conn.QueryRowContext(ctx, "SELECT DATABASE(),CURRENT_USER(),@@server_uuid,CONNECTION_ID()").Scan(&current, &user, &uuid, &id); err != nil || current != schema && current != "kelin" || user != principal || uuid != serverUUID || id != connectionID {
			t.Error("isolated forum cleanup session/server/root/catalog ownership changed; refusing DROP", err)
			return
		}
		if _, err := conn.ExecContext(ctx, "USE `kelin`"); err != nil {
			t.Error("isolated forum cleanup cannot restore source catalog; refusing DROP", err)
			return
		}
		var unrelated int
		if err := conn.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME NOT IN ('class','wap_bbs') OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM INFORMATION_SCHEMA.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM INFORMATION_SCHEMA.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM INFORMATION_SCHEMA.TRIGGERS WHERE TRIGGER_SCHEMA=?)", schema, schema, schema, schema).Scan(&unrelated); err != nil || unrelated != 0 {
			t.Error("isolated forum owned database contains unexpected objects; refusing DROP", err)
			return
		}
		if _, err := conn.ExecContext(ctx, "DROP DATABASE `"+schema+"`"); err != nil {
			t.Error("isolated forum owned random database DROP failed", err)
			return
		}
		created, dropped = false, true
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("isolated forum database still exists after same-session DROP", err)
			return
		}
		if err := witness.QueryRow("SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("isolated forum independent witness did not confirm database absence", err)
			return
		}
		t.Logf("isolated forum owned database %s DROP independently confirmed absent; source kelin never written", schema)
	}
	t.Cleanup(cleanup)
	if _, err := db.Exec("CREATE DATABASE `" + schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("isolated forum owned random database creation failed", err)
	}
	created = true
	if _, err := db.Exec("USE `" + schema + "`"); err != nil {
		t.Fatal("isolated forum cannot select its owned random database", err)
	}
	var activeCatalog string
	if err := db.QueryRow("SELECT DATABASE()").Scan(&activeCatalog); err != nil || activeCatalog != schema {
		t.Fatal("isolated forum pinned database selection failed; refusing cloned table creation", err)
	}
	for _, table := range []string{"class", "wap_bbs"} {
		if _, err := db.Exec(ddl[table]); err != nil {
			t.Fatal("isolated forum original ordinary-table DDL clone failed", table, err)
		}
		var name, actual string
		if err := db.QueryRow("SHOW CREATE TABLE `"+table+"`").Scan(&name, &actual); err != nil || name != table || bbsIsolatedDDLShape(actual) != bbsIsolatedDDLShape(ddl[table]) {
			t.Logf("isolated original %s DDL: %s\ncloned DDL: %s", table, ddl[table], actual)
			t.Fatal("isolated forum cloned ordinary-table DDL differs from original", table, err)
		}
		sourceColumns, err := bbsIsolatedColumns(witness, "kelin", table)
		if err != nil || len(sourceColumns) == 0 {
			t.Fatal("isolated forum source column metadata unavailable", table, err)
		}
		clonedColumns, err := bbsIsolatedColumns(db, schema, table)
		if err != nil || !reflect.DeepEqual(sourceColumns, clonedColumns) {
			t.Fatal("isolated forum cloned complete column metadata differs", table, err)
		}
	}
	if bbsSourceWitness(t, witness) != before {
		t.Fatal("isolated forum setup changed original source full rows/DDL")
	}
	t.Logf("isolated forum fixture owns random database %s with exact original class/wap_bbs DDL; caller alone seeds cloned rows", schema)
	return cleanup
}
