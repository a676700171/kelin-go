package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

var linkLatestNativeExtraTables = []string{"sys_wap_files", "wap_link"}

func linkLatestNativeExtraWitness(ctx context.Context, c *sql.Conn) (string, error) {
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var queries []string
	for _, table := range linkLatestNativeExtraTables {
		queries = append(queries, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`"+table+"`", "SELECT * FROM `"+guestbookChainSource+"`.`"+table+"`")
	}
	queries = append(queries, "SELECT * FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='"+guestbookChainSource+"' AND EVENT_OBJECT_TABLE IN ('sys_wap_files','wap_link')")
	digest, err := albumHTTPNativeDigest(ctx, tx, queries)
	if err != nil {
		return "", err
	}
	return digest, tx.Rollback()
}

// Keep the previous 20-table harness unchanged. These two independently owned
// tables are removed first, while its native fixture connection is still alive.
func prepareLinkLatestNativeExtraTables(t *testing.T, h *albumHTTPNativeHarness) {
	t.Helper()
	if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
		t.Fatal(err)
	}
	before, err := linkLatestNativeExtraWitness(h.ctx, h.fixture)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("link-latest-extra-source-before", before)
	grants, err := albumHTTPNativeDigest(h.ctx, h.fixture, albumHTTPNativeGrantQueries())
	if err != nil {
		t.Fatal(err)
	}
	type intent struct {
		attempted bool
		ddl       string
		createErr error
	}
	intents := map[string]*intent{}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := albumHTTPNativeVerify(ctx, h.fixture, h.name); err != nil {
			t.Error("extra cleanup identity", err)
			return
		}
		after, err := linkLatestNativeExtraWitness(ctx, h.fixture)
		if err != nil || after != before {
			t.Error("protected extra source changed", before, after, err)
			return
		} else {
			t.Log("link-latest-extra-source-after-unchanged", after)
		}
		var charset, collation string
		if err := h.fixture.QueryRowContext(ctx, "SELECT DEFAULT_CHARACTER_SET_NAME,DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", h.name).Scan(&charset, &collation); err != nil || charset != "utf8mb4" || collation != "utf8mb4_general_ci" {
			t.Error("extra cleanup schema defaults differ; left untouched", charset, collation, err)
			return
		}
		currentGrants, err := albumHTTPNativeDigest(ctx, h.fixture, albumHTTPNativeGrantQueries())
		if err != nil || currentGrants != grants {
			t.Error("extra cleanup grants differ; left untouched", err)
			return
		}
		rows, err := h.fixture.QueryContext(ctx, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", h.name)
		if err != nil {
			t.Error(err)
			return
		}
		var extras []string
		count := 0
		for rows.Next() {
			var table, kind string
			if err := rows.Scan(&table, &kind); err != nil {
				rows.Close()
				t.Error(err)
				return
			}
			count++
			if kind != "BASE TABLE" {
				rows.Close()
				t.Error("unowned view in upload fixture")
				return
			}
			if albumHTTPNativeTable(table) {
				continue
			}
			i := intents[strings.ToLower(table)]
			if i == nil || !i.attempted || i.ddl == "" {
				rows.Close()
				t.Error("unproved extra upload table", table)
				return
			}
			var rejected *mysql.MySQLError
			if errors.As(i.createErr, &rejected) {
				rows.Close()
				t.Error("CREATE explicitly rejected but extra exists; left untouched", table)
				return
			}
			extras = append(extras, table)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil || count != len(albumHTTPNativeTables)+len(extras) {
			t.Error("extra cleanup table closure differs", count, err)
			return
		}
		for _, object := range []struct{ table, column string }{
			{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"}, {"information_schema.ROUTINES", "ROUTINE_SCHEMA"}, {"information_schema.EVENTS", "EVENT_SCHEMA"},
			{"information_schema.SCHEMA_PRIVILEGES", "TABLE_SCHEMA"}, {"information_schema.TABLE_PRIVILEGES", "TABLE_SCHEMA"}, {"information_schema.COLUMN_PRIVILEGES", "TABLE_SCHEMA"},
			{"mysql.db", "Db"}, {"mysql.tables_priv", "Db"}, {"mysql.columns_priv", "Db"}, {"mysql.procs_priv", "Db"},
		} {
			var n int
			if err := h.fixture.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+object.table+" WHERE "+object.column+"=?", h.name).Scan(&n); err != nil || n != 0 {
				t.Error("unexpected owned upload metadata; left untouched", object.table, n, err)
				return
			}
		}
		for _, table := range extras {
			var actual, ddl string
			if err := h.fixture.QueryRowContext(ctx, "SHOW CREATE TABLE `"+h.name+"`.`"+table+"`").Scan(&actual, &ddl); err != nil || !strings.EqualFold(actual, table) || albumHTTPNativeDDL(ddl) != intents[strings.ToLower(table)].ddl {
				t.Error("extra full DDL changed; left untouched", table, err)
				return
			}
		}
		for _, table := range extras {
			if err := albumHTTPNativeVerify(ctx, h.fixture, h.name); err != nil {
				t.Error(err)
				return
			}
			if _, err := h.fixture.ExecContext(ctx, "DROP TABLE `"+h.name+"`.`"+table+"`"); err != nil {
				t.Error("owned extra DROP failed", table, err)
				return
			}
			var present int
			if err := h.fixture.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME=?", h.name, table).Scan(&present); err != nil || present != 0 {
				t.Error("owned extra absence failed", table, present, err)
				return
			}
			t.Log("LINK_LATEST_EXTRA_DROPPED_ABSENT", h.name, table)
		}
	})
	for _, table := range linkLatestNativeExtraTables {
		var present int
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME=?", h.name, table).Scan(&present); err != nil || present != 0 {
			t.Fatal("extra table was not absent", table, present, err)
		}
		var actual, ddl string
		if err := h.fixture.QueryRowContext(h.ctx, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`"+table+"`").Scan(&actual, &ddl); err != nil || !strings.EqualFold(actual, table) {
			t.Fatal("source extra DDL", table, err)
		}
		table = actual
		i := &intent{ddl: albumHTTPNativeDDL(ddl)}
		intents[strings.ToLower(table)] = i
		t.Log("LINK_LATEST_EXTRA_CREATE_INTENT", h.name, table)
		i.attempted = true
		_, i.createErr = h.fixture.ExecContext(h.ctx, "CREATE TABLE `"+h.name+"`.`"+table+"` LIKE `"+guestbookChainSource+"`.`"+table+"`")
		if i.createErr != nil {
			t.Fatal("extra CREATE failed; registered cleanup resolves ownership", table, i.createErr)
		}
		if err := h.fixture.QueryRowContext(h.ctx, "SHOW CREATE TABLE `"+h.name+"`.`"+table+"`").Scan(&actual, &ddl); err != nil || !strings.EqualFold(actual, table) || albumHTTPNativeDDL(ddl) != i.ddl {
			t.Fatal("extra copied DDL differs", table, err)
		}
	}
}
