package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

func TestMySQLWAPBBSXiNuHanDevelopmentMetadataReadOnly(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_XINUHAN_DEV_METADATA") != "1" {
		t.Skip("requires explicit managed development-account metadata check")
	}
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Fatal("managed local configuration is required; no fixture fallback")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" || cfg.MySQL.PasswordEnv != "KELIN_MYSQL_PASSWORD" {
		t.Fatal("metadata verification is restricted to the existing local development account")
	}
	password, ok := os.LookupEnv(cfg.MySQL.PasswordEnv)
	if !ok || password == "" {
		t.Fatal("managed development credential is missing")
	}
	driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
	if !driverConfig.ClientFoundRows {
		t.Fatal("development command connector lost matched-row configuration")
	}
	inner, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal("development command connector configuration failed")
	}
	trace := &bbsSearchFalseSQLTrace{}
	db := sql.OpenDB(&bbsSearchFalseTraceConnector{pinned: &userVisitWritePinnedConnector{inner: inner}, trace: trace})
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { _ = db.Close() })
	witness := sql.OpenDB(inner)
	witness.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = witness.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, target := range []*sql.DB{db, witness} {
		var account, catalog, uuid, roles string
		var port int
		if err := target.QueryRowContext(ctx, "SELECT CURRENT_USER(),DATABASE(),@@server_uuid,@@port,CURRENT_ROLE()").Scan(&account, &catalog, &uuid, &port, &roles); err != nil {
			t.Fatal(err)
		}
		if account != "kelin@localhost" || catalog != "kelin" || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || port != 13306 || roles != "NONE" {
			t.Fatal("actual development metadata account/server/session changed")
		}
	}
	grants := func() []string {
		rows, err := witness.QueryContext(ctx, "SHOW GRANTS")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var result []string
		for rows.Next() {
			var grant string
			if err := rows.Scan(&grant); err != nil {
				t.Fatal(err)
			}
			result = append(result, grant)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		slices.Sort(result)
		return result
	}
	before, beforeGrants := bbsSourceWitness(t, witness), grants()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	start := len(trace.Snapshot())
	guardErr := guardWAPBBSXiNuHan(ctx, conn)
	commands := trace.Snapshot()[start:]
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	after, afterGrants := bbsSourceWitness(t, witness), grants()
	if before != after || !reflect.DeepEqual(beforeGrants, afterGrants) {
		t.Fatal("read-only metadata check changed complete source rows/columns/DDL or effective grants")
	}
	if guardErr != nil {
		t.Fatal("actual development-account XiNuHan metadata admission failed", guardErr)
	}
	expectedCommands := []string{
		"SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()",
		"SHOW CREATE TABLE `wap_bbs`",
		"SHOW GRANTS",
		"SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'",
	}
	if !slices.Equal(commands, expectedCommands) {
		t.Fatal("metadata guard executed an unexpected statement or business DML", commands)
	}
	var update, trigger int
	if err := witness.QueryRowContext(ctx, "SELECT SUM(PRIVILEGE_TYPE='UPDATE'),SUM(PRIVILEGE_TYPE='TRIGGER') FROM information_schema.TABLE_PRIVILEGES WHERE GRANTEE='''kelin''@''localhost''' AND TABLE_SCHEMA='kelin' AND TABLE_NAME='wap_bbs'").Scan(&update, &trigger); err != nil || update != 1 || trigger != 1 {
		t.Fatal("actual development account lacks the two authorized table privileges", err)
	}
	var columnCount, triggerCount, rowCount int
	if err := witness.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA='kelin' AND TABLE_NAME='wap_bbs'").Scan(&columnCount); err != nil || columnCount != 33 {
		t.Fatal("complete forum physical columns differ", err)
	}
	if err := witness.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='kelin' AND EVENT_OBJECT_TABLE='wap_bbs'").Scan(&triggerCount); err != nil || triggerCount != 0 {
		t.Fatal("development account cannot prove zero forum triggers", err)
	}
	if err := witness.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_bbs`").Scan(&rowCount); err != nil {
		t.Fatal(err)
	}
	receipt := map[string]any{
		"purpose": "actual development-account XiNuHan metadata admission; no business DML",
		"account": "kelin@localhost", "database": "kelin", "port": 13306,
		"server_uuid":          "9389647c-d2a4-11f1-92c6-e43a6e12ac2d",
		"source_before_sha256": before, "source_after_sha256": after,
		"complete_rows_columns_ddl_unchanged": true, "effective_grants_unchanged": true,
		"effective_grants": afterGrants, "table_update_privilege": update, "table_trigger_privilege": trigger,
		"physical_columns": columnCount, "forum_rows": rowCount, "visible_triggers": triggerCount,
		"guard_passed": true, "guard_commands": commands, "guard_query_count": len(commands),
		"business_dml_executed": false, "business_click_flow_proven": false,
		"database_or_fixture_created": false, "original_sqlserver_modified": false,
	}
	report := os.Getenv("KELIN_TEST_BBS_XINUHAN_DEV_REPORT")
	if report == "" {
		t.Fatal("fresh project-local receipt path is required")
	}
	if !filepath.IsAbs(report) {
		t.Fatal("receipt path must be absolute")
	}
	file, err := os.OpenFile(report, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("fresh receipt could not be created", err)
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(receipt)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatal("metadata receipt write failed", err, closeErr)
	}
	t.Logf("actual dev metadata PASS: %d read-only guard queries; %d complete 33-column forum rows; source/grants unchanged; no business DML", len(commands), rowCount)
}
