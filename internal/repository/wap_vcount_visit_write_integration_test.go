package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"

	"kelin-go/internal/legacy"
)

var vcountVisitWriteIsolationName = regexp.MustCompile(`^kelin_vcount_verify_[0-9a-f]{32}$`)

type vcountVisitWriteIsolatedConnector struct {
	inner              driver.Connector
	schema, serverUUID string
	id                 atomic.Uint64
}

type vcountVisitWriteIsolatedConn struct {
	driver.Conn
	owner *vcountVisitWriteIsolatedConnector
}

func (c *vcountVisitWriteIsolatedConnector) Driver() driver.Driver { return c.inner.Driver() }

func (c *vcountVisitWriteIsolatedConnector) verify(ctx context.Context, conn driver.Conn) error {
	query, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("isolated fixture lacks actual driver query boundary")
	}
	rows, err := query.QueryContext(ctx, "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid", nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]driver.Value, 4)
	if err := rows.Next(values); err != nil {
		return err
	}
	value := func(v driver.Value) string {
		switch v := v.(type) {
		case []byte:
			return string(v)
		case string:
			return v
		case int64:
			return strconv.FormatInt(v, 10)
		case uint64:
			return strconv.FormatUint(v, 10)
		default:
			return ""
		}
	}
	id, err := strconv.ParseUint(value(values[0]), 10, 64)
	if err != nil || id == 0 || !vcountVisitWriteIsolationName.MatchString(c.schema) || value(values[1]) != c.schema || value(values[2]) != "root@localhost" || value(values[3]) != c.serverUUID {
		return errors.New("isolated fixture identity/database/server boundary failed; refusing command")
	}
	c.id.CompareAndSwap(0, id)
	if c.id.Load() != id {
		return errors.New("isolated fixture lost pinned session; refusing reconnect")
	}
	return nil
}

func (c *vcountVisitWriteIsolatedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.verify(ctx, conn); err != nil {
		conn.Close()
		return nil, err
	}
	return &vcountVisitWriteIsolatedConn{Conn: conn, owner: c}, nil
}

func (c *vcountVisitWriteIsolatedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := c.owner.verify(ctx, c.Conn); err != nil {
		return nil, err
	}
	if strings.Contains(query, "`kelin`") {
		return nil, errors.New("isolated fixture refuses explicit original business database DML")
	}
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, query, args)
}

func (c *vcountVisitWriteIsolatedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := c.owner.verify(ctx, c.Conn); err != nil {
		return nil, err
	}
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
}

type vcountVisitWriteIsolation struct {
	userVisitTemporary
	newPool func(*testing.T) *sql.DB
}

func newVcountVisitWriteIsolated(t *testing.T) vcountVisitWriteIsolation {
	t.Helper()
	if os.Getenv("KELIN_TEST_VCOUNT_ISOLATED_DATABASE_FIXTURES") != "1" {
		t.Skip("requires separately approved explicit random isolated-database vcount write fixtures; TEMP self-reference fails native MySQL1137")
	}
	admin := openUserVisitWriteReplay(t)
	before, ddl := visitInsertPersistentSnapshot(t, admin)
	conn, err := admin.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var sourceCatalog, principal, serverUUID string
	if err := conn.QueryRowContext(context.Background(), "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&sourceCatalog, &principal, &serverUUID); err != nil || sourceCatalog != "kelin" || principal != "root@localhost" || serverUUID == "" {
		t.Fatal("isolated fixture admin boundary failed", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_vcount_verify_" + hex.EncodeToString(random[:])
	if !vcountVisitWriteIsolationName.MatchString(schema) {
		t.Fatal("isolated fixture schema name outside fixed random whitelist")
	}
	var exists int
	if err := conn.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("random fixture schema is not fresh", err)
	}
	owned := false
	var pools []*sql.DB
	t.Cleanup(func() {
		defer func() {
			if after, d := visitInsertPersistentSnapshot(t, admin); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
				t.Error("isolated vcount write fixtures changed full persistent four-table rows/DDL")
			}
		}()
		for _, pool := range pools {
			if err := pool.Close(); err != nil {
				t.Error(err)
			}
		}
		if owned {
			conn, err := admin.Conn(context.Background())
			if err != nil {
				t.Error("cannot clean owned isolated schema", err)
				return
			}
			defer conn.Close()
			var catalog, current, uuid string
			if err := conn.QueryRowContext(context.Background(), "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&catalog, &current, &uuid); err != nil || catalog != "kelin" || current != "root@localhost" || uuid != serverUUID || !vcountVisitWriteIsolationName.MatchString(schema) {
				t.Error("isolated cleanup identity boundary changed; refusing DROP", err)
				return
			}
			var unrelated int
			if err := conn.QueryRowContext(context.Background(), "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'vcount' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)", schema, schema, schema, schema).Scan(&unrelated); err != nil || unrelated != 0 {
				t.Error("owned isolated cleanup contains unexpected objects; refusing DROP", err)
				return
			}
			if _, err := conn.ExecContext(context.Background(), "DROP DATABASE `"+schema+"`"); err != nil {
				t.Error("owned isolated fixture cleanup failed", err)
				return
			}
			conn.Close()
		}
	})
	if _, err := conn.ExecContext(context.Background(), "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("random isolated fixture database create failed", err)
	}
	owned = true
	conn.Close()
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("isolated connector is not managed development fixture", err)
	}
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if !ok {
		t.Fatal("isolated fixture credential missing")
	}
	cfg.MySQL.Username, cfg.MySQL.Database = "root", schema
	newPool := func(t *testing.T) *sql.DB {
		t.Helper()
		driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
		driverConfig.ClientFoundRows = true
		inner, err := mysql.NewConnector(driverConfig)
		if err != nil {
			t.Fatal(err)
		}
		pool := sql.OpenDB(&vcountVisitWriteIsolatedConnector{inner: inner, schema: schema, serverUUID: serverUUID})
		pool.SetMaxOpenConns(1)
		pool.SetMaxIdleConns(1)
		pools = append(pools, pool)
		if err := pool.PingContext(context.Background()); err != nil {
			t.Fatal("isolated fixture connection identity failed", err)
		}
		return pool
	}
	db := newPool(t)
	s := userVisitTemporary{db: db}
	conn, err = db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.QueryRowContext(context.Background(), "SELECT CONNECTION_ID()").Scan(&s.session); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ddl["vcount"], "CREATE TABLE `vcount` (") || !vcountVisitWriteDDLProven(ddl["vcount"]) {
		t.Fatal("isolated fixture requires actual source full vcount DDL witness")
	}
	if _, err := conn.ExecContext(context.Background(), ddl["vcount"]); err != nil {
		t.Fatal("exact source structure copy into isolated random database failed", err)
	}
	t.Logf("owned isolated schema %s; only exact vcount structure/test rows, root existing permissions, same production SQL and driver with per-command actual session/database/principal/server guard; full original four-table witnesses checked after protected DROP", schema)
	return vcountVisitWriteIsolation{userVisitTemporary: s, newPool: newPool}
}

func newVcountVisitWriteTemporary(t *testing.T) userVisitTemporary {
	t.Helper()
	db := openUserVisitWriteReplay(t)
	before, ddl := visitInsertPersistentSnapshot(t, db)
	s := userVisitTemporary{db: db}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.QueryRowContext(context.Background(), "SELECT CONNECTION_ID()").Scan(&s.session); err != nil {
		t.Fatal(err)
	}
	created := false
	t.Cleanup(func() {
		conn := s.acquire(t)
		if created {
			if _, err := conn.ExecContext(context.Background(), "DROP TEMPORARY TABLE `vcount`"); err != nil {
				t.Error("pinned temporary vcount cleanup failed", err)
			}
		}
		if _, err := conn.ExecContext(context.Background(), "SET timestamp=0"); err != nil {
			t.Error(err)
		}
		conn.Close()
		if after, d := visitInsertPersistentSnapshot(t, db); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
			t.Error("vcount temporary UPDATE fixture changed full persistent user/fcount/vcount/wap_log rows or DDL")
		}
	})
	create := ddl["vcount"]
	if !strings.HasPrefix(create, "CREATE TABLE `vcount` (") {
		t.Fatal("unexpected vcount source DDL identity")
	}
	if _, err := conn.ExecContext(context.Background(), strings.Replace(create, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)); err != nil {
		t.Fatal("same-schema pinned temporary vcount create failed", err)
	}
	created = true
	return s
}

func vcountVisitWriteSnapshotAll(t *testing.T, db *sql.DB) []byte {
	t.Helper()
	rows, err := db.Query("SELECT * FROM `vcount` ORDER BY `vid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || len(columns) != 25 {
		t.Fatal("vcount full snapshot column count", err)
	}
	var state [][]sql.NullString
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		state = append(state, values)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func vcountVisitWriteSeedOriginal(t *testing.T, s userVisitTemporary, c vcountVisitWriteOriginalCase) {
	t.Helper()
	vcountVisitWriteValidateOriginalDataset(t, c.Before)
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "DELETE FROM `vcount`"); err != nil {
		t.Fatal(err)
	}
	query := "INSERT INTO `vcount` (`" + strings.Join(vcountVisitWriteColumns, "`,`") + "`) VALUES(" + strings.TrimRight(strings.Repeat("?,", 25), ",") + ")"
	for _, row := range c.Before.Tables[0].Rows {
		values := make([]any, 25)
		for i, cell := range row[:25] {
			switch cell.Kind {
			case "System.DBNull":
				values[i] = nil
			case "System.String":
				values[i] = cell.Text.String()
			case "System.DateTime":
				values[i] = userVisitOriginalDate(t, cell)
			case "System.Int64", "System.Int32":
				value, err := strconv.ParseInt(cell.Number, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				values[i] = value
			default:
				t.Fatal("unexpected original vcount storage cell", cell.Kind)
			}
		}
		if _, err := conn.ExecContext(context.Background(), query, values...); err != nil {
			t.Fatal("full original vcount baseline seed failed", c.ID, err)
		}
	}
}

func vcountVisitWriteVerifyOriginal(t *testing.T, db *sql.DB, expected counterSQLDataset) {
	t.Helper()
	vcountVisitWriteValidateOriginalDataset(t, expected)
	rows, err := db.Query("SELECT `" + strings.Join(vcountVisitWriteColumns, "`,`") + "` FROM `vcount` ORDER BY `vid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, want := range expected.Tables[0].Rows {
		if !rows.Next() {
			t.Fatal("native vcount writer lost original row", rows.Err())
		}
		values := make([]sql.NullString, 25)
		dest := make([]any, 25)
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		for i, got := range values {
			cell := want[i]
			if got.Valid != (cell.Kind != "System.DBNull") {
				t.Fatal("native vcount NULL differs", vcountVisitWriteColumns[i])
			}
			if !got.Valid {
				continue
			}
			var expectedValue string
			switch cell.Kind {
			case "System.String":
				expectedValue = cell.Text.String()
			case "System.Int64", "System.Int32":
				expectedValue = cell.Number
			case "System.DateTime":
				expectedValue = strings.TrimSuffix(userVisitOriginalDate(t, cell).(string), ".000000")
			default:
				t.Fatal("unknown original vcount comparison cell", cell.Kind)
			}
			if got.String != expectedValue {
				t.Fatalf("native vcount %s differs: got %q want %q", vcountVisitWriteColumns[i], got.String, expectedValue)
			}
		}
		for i, column := range vcountVisitWriteTextColumns {
			got, wire := values[column], want[25+i]
			if got.Valid && vcountVisitWriteUTF16Wire(legacy.TextFromString(got.String)) != wire.Hex {
				t.Fatal("native vcount independent UTF16 wire differs", vcountVisitWriteColumns[column])
			}
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("native vcount writer produced extra rows", rows.Err())
	}
}

func vcountVisitWriteOriginalPending(c vcountVisitWriteOriginalCase) bool {
	if !c.Native {
		return true
	}
	// Original restricted equality now proves width/alphanumeric, question mark
	// and apostrophe keys. General Chinese comparison remains unadapted.
	return c.ID == "key-5"
}

func TestMySQLWAPVcountVisitWriteFinalOriginalShapes(t *testing.T) {
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newVcountVisitWriteIsolated(t).userVisitTemporary
			conn := s.acquire(t)
			if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			conn.Close()
			bll := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}}}
			admitted, pending := 0, 0
			for _, c := range readVcountVisitWriteOriginalCases(t) {
				t.Run(c.ID, func(t *testing.T) {
					vcountVisitWriteSeedOriginal(t, s, c)
					vcountVisitWriteVerifyOriginal(t, s.db, c.Before)
					before := vcountVisitWriteSnapshotAll(t, s.db)
					count, err := bll.UpdateSQL(context.Background(), c.LogicalSQL.Replace("{table}", "vcount"))
					expected := c.After
					if vcountVisitWriteOriginalPending(c) {
						pending++
						if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
							t.Fatal("unproved vcount domain became business success/error", count, err)
						}
						expected = c.Before
					} else {
						admitted++
						if c.Exception != nil {
							var sqlError interface {
								error
								SQLNumber() int
								CLRType() string
							}
							if count != 0 || !errors.As(err, &sqlError) || sqlError.SQLNumber() != *c.Exception.SQLNumber || sqlError.CLRType() != c.Exception.Type {
								t.Fatal("vcount original 8115/8152 provider exception differs", count, err, c.Exception)
							}
						} else if err != nil || c.Affected == nil || count != int64(*c.Affected) {
							t.Fatal("native original matched count differs", count, err, c.Affected)
						}
					}
					if vcountVisitWriteOriginalPending(c) || c.Exception != nil {
						if !slices.Equal(before, vcountVisitWriteSnapshotAll(t, s.db)) {
							t.Fatal("failed/pending vcount write changed complete rows/dates")
						}
					}
					vcountVisitWriteVerifyOriginal(t, s.db, expected)
				})
			}
			if admitted != 44 || pending != 5 {
				t.Fatal("frozen original vcount native accounting changed", admitted, pending)
			}
			t.Logf("49 original cases: %d admitted / %d explicit pending; full 25 fields, exact civil dates and 11 UTF16 wires; original UNIQUE CI legal baselines only; persistent full four-table witnesses checked at cleanup", admitted, pending)
		})
	}
}

func TestMySQLWAPVcountVisitWriteGlobalUnknownOrDuplicateDomainsAtomic(t *testing.T) {
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newVcountVisitWriteIsolated(t).userVisitTemporary
			conn := s.acquire(t)
			if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			conn.Close()
			connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
			baseline := readVcountVisitWriteOriginalCases(t)[0]
			cases := []struct {
				name  string
				owner any
			}{
				{"active-case-duplicate", "WAP"}, {"nonactive-case-duplicate", "OTHER"}, {"nonactive-case-and-space-duplicate", "OTHER "}, {"duplicate-NULL", nil},
				{"nonactive-Chinese", "\u4e2d"}, {"nonactive-fullwidth", "\uff4f\uff54\uff48\uff45\uff52"}, {"nonactive-fullwidth-quote", "a\uff07b"}, {"nonactive-NUL", "other\x00"}, {"nonactive-tab", "other\t"}, {"nonactive-slash", "other/1"},
			}
			for _, c := range cases {
				for _, id := range []int{-1, 20} {
					t.Run(c.name+"/id-"+strconv.Itoa(id), func(t *testing.T) {
						vcountVisitWriteSeedOriginal(t, s, baseline)
						conn := s.acquire(t)
						if _, err := conn.ExecContext(context.Background(), "INSERT INTO `vcount` (`vid`,`vuser`,`vstarttime`,`vdate`,`vregtime`) VALUES(?,?,'2012-08-02 10:30:00','2026-10-31 00:00:00','2012-08-02 10:30:00')", id, c.owner); err != nil {
							t.Fatal("binary unique diagnostic baseline unexpectedly refused", err)
						}
						conn.Close()
						before := vcountVisitWriteSnapshotAll(t, s.db)
						count, err := connection.ExecuteWAPUserVisitQuery(context.Background(), baseline.LogicalSQL.Replace("{table}", "vcount"))
						if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
							t.Fatal("unproved full-table original CI legality became update", count, err)
						}
						if !slices.Equal(before, vcountVisitWriteSnapshotAll(t, s.db)) {
							t.Fatal("window/materialized duplicate/unknown guard failed to roll back whole statement")
						}
					})
				}
			}
			vcountVisitWriteSeedOriginal(t, s, baseline)
			if count, err := connection.ExecuteWAPUserVisitQuery(context.Background(), baseline.LogicalSQL.Replace("{table}", "vcount")); err != nil || count != 1 {
				t.Fatal("guard refused original legal single-target CI state", count, err)
			}
			vcountVisitWriteVerifyOriginal(t, s.db, baseline.After)
			t.Log("actual MySQL UPDATE JOIN/window accepted legal CI state (no 1093), refused active or nonactive ASCII duplicates, multiple NULLs and unknown stored keys in both ID orders atomically; no read-modify-write success claimed")
		})
	}
}

func TestMySQLWAPVcountVisitWriteCompleteTemporaryDDL(t *testing.T) {
	s := newVcountVisitWriteTemporary(t)
	conn := s.acquire(t)
	defer conn.Close()
	var name, ddl string
	if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `vcount`").Scan(&name, &ddl); err != nil || name != "vcount" || !strings.HasPrefix(ddl, "CREATE TEMPORARY TABLE `vcount` (") || !vcountVisitWriteDDLProven(ddl) {
		t.Fatal("complete actual pinned TEMP vcount DDL not proven", err, ddl)
	}
	if err := guardVcountVisitWrite(context.Background(), conn); err != nil {
		t.Fatal("actual temporary vcount full guard pending", err)
	}
	if _, err := conn.ExecContext(context.Background(), "ALTER TABLE `vcount` MODIFY `vip` varchar(101) COLLATE utf8mb4_bin DEFAULT '127'"); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	baseline := readVcountVisitWriteOriginalCases(t)[0]
	vcountVisitWriteSeedOriginal(t, s, baseline)
	before := vcountVisitWriteSnapshotAll(t, s.db)
	connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
	if count, err := connection.ExecuteWAPUserVisitQuery(context.Background(), baseline.LogicalSQL.Replace("{table}", "vcount")); count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("changed vcount full DDL allowed UPDATE", count, err)
	}
	if !slices.Equal(before, vcountVisitWriteSnapshotAll(t, s.db)) {
		t.Fatal("changed-DDL pending modified rows/dates")
	}
}

func TestMySQLWAPVcountVisitWriteApplicationVisibilityPendingReadonly(t *testing.T) {
	root := openUserVisitWriteReplay(t)
	before, ddl := visitInsertPersistentSnapshot(t, root)
	t.Cleanup(func() {
		if after, d := visitInsertPersistentSnapshot(t, root); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
			t.Error("metadata-only application vcount guard changed persistent complete four-table rows/DDL")
		}
	})
	app := openUserVisitReplay(t, false)
	conn, err := app.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var principal string
	if err := conn.QueryRowContext(context.Background(), "SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "kelin@localhost" {
		t.Fatal("vcount guard did not use saved real application principal", err, principal)
	}
	if err := guardVcountVisitWrite(context.Background(), conn); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		if err == nil {
			t.Skip("negative trigger-visibility prerequisite changed after independent application grant approval")
		}
		t.Fatal("current missing vcount trigger visibility was not explicit pending", err)
	}
	t.Log("real kelin@localhost CommandDB vcount metadata guard remains pending; no application DML, no DCL, persistent full four-table rows and DDL witnessed unchanged")
}

func TestMySQLWAPVcountVisitWritePersistentExplainReadonly(t *testing.T) {
	// EXPLAIN compiles the actual permanent-table UPDATE JOIN/window plan. It
	// does not execute the UPDATE and is not a successful write compatibility test.
	db := openUserVisitWriteReplay(t)
	before, ddl := visitInsertPersistentSnapshot(t, db)
	t.Cleanup(func() {
		if after, d := visitInsertPersistentSnapshot(t, db); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
			t.Error("read-only permanent EXPLAIN changed full persistent four-table rows or DDL")
		}
	})
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	seen := make(map[string]bool)
	for _, c := range readVcountVisitWriteOriginalCases(t) {
		plan, err := planVcountVisitWrite(c.LogicalSQL.Replace("{table}", "vcount"))
		if err != nil {
			continue
		}
		argsJSON, err := json.Marshal(plan.args)
		if err != nil {
			t.Fatal(err)
		}
		key := plan.query + string(argsJSON)
		if seen[key] {
			continue
		}
		seen[key] = true
		var raw string
		if err := conn.QueryRowContext(context.Background(), "EXPLAIN FORMAT=JSON "+plan.query, plan.args...).Scan(&raw); err != nil {
			t.Fatal("actual permanent vcount production plan did not compile (1093/syntax/optimizer)", c.ID, err)
		}
		var explain any
		if err := json.Unmarshal([]byte(raw), &explain); err != nil {
			t.Fatal(err)
		}
		materialized, windowed, target := 0, 0, false
		var walk func(any)
		walk = func(node any) {
			switch node := node.(type) {
			case map[string]any:
				if _, ok := node["materialized_from_subquery"]; ok {
					materialized++
				}
				if _, ok := node["windowing"]; ok {
					windowed++
				}
				if update, ok := node["update"].(bool); ok && update {
					target = true
				}
				for _, value := range node {
					walk(value)
				}
			case []any:
				for _, value := range node {
					walk(value)
				}
			}
		}
		walk(explain)
		if materialized < 2 || windowed < 2 || !target {
			t.Fatal("EXPLAIN did not retain two materialized window layers and UPDATE target", c.ID, materialized, windowed, target, raw)
		}
		t.Logf("permanent readonly EXPLAIN %s: derived materializations=%d window layers=%d update target=%t JSON SHA256=%X", c.ID, materialized, windowed, target, sha256.Sum256([]byte(raw)))
	}
	if len(seen) < 20 {
		t.Fatal("too few distinct original production plans compiled", len(seen))
	}
	t.Logf("%d distinct bound original production UPDATE plans parsed and materialized on permanent vcount via EXPLAIN only; full source four-table rows SHA256=%s before/after equal; no UPDATE execution or temporary 1137 workaround", len(seen), fmt.Sprintf("%X", sha256.Sum256(before)))
}

func TestMySQLWAPVcountVisitWriteIsolatedConcurrentSameOwnerNoLostIncrement(t *testing.T) {
	isolation := newVcountVisitWriteIsolated(t)
	s := isolation.userVisitTemporary
	var c vcountVisitWriteOriginalCase
	for _, fixture := range readVcountVisitWriteOriginalCases(t) {
		if fixture.ID == "first-ip-2" {
			c = fixture
			break
		}
	}
	if c.ID == "" {
		t.Fatal("concurrent six-column original baseline absent")
	}
	vcountVisitWriteSeedOriginal(t, s, c)
	connections := []*WAPBLLConnection{
		{CommandDB: s.db, userVisitWriteFoundRows: true},
		{CommandDB: isolation.newPool(t), userVisitWriteFoundRows: true},
	}
	source := c.LogicalSQL.Replace("{table}", "vcount")
	const writes = 10
	start := make(chan struct{})
	results := make(chan error, len(connections)*writes)
	var wg sync.WaitGroup
	for _, connection := range connections {
		wg.Add(1)
		go func(connection *WAPBLLConnection) {
			defer wg.Done()
			<-start
			for i := 0; i < writes; i++ {
				count, err := connection.ExecuteWAPUserVisitQuery(context.Background(), source)
				if err == nil && count != 1 {
					err = fmt.Errorf("concurrent original owner matched count %d", count)
				}
				results <- err
			}
		}(connection)
	}
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal("actual concurrent native UPDATE did not complete; no retry/bypass added", err)
		}
	}
	expected := c.After
	for _, column := range []int{2, 4, 7, 10, 13, 14} {
		cell := &expected.Tables[0].Rows[0][column]
		value, err := strconv.ParseInt(cell.Number, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		cell.Number = strconv.FormatInt(value+int64(len(connections)*writes)-1, 10)
	}
	vcountVisitWriteVerifyOriginal(t, s.db, expected)
	t.Log("two independent actual pinned CommandDB sessions each completed ten original same-owner UPDATEs; all six counters increased twenty with no lost increment, retry or read-modify-write; full other rows/columns/wires/civil dates unchanged")
}
