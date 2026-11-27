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
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var wapChargeBanklogIsolationName = regexp.MustCompile(`^kelin_charge_banklog_verify_[0-9a-f]{32}$`)
var wapChargeBanklogOriginalQualifier = regexp.MustCompile("(?i)(?:`kelin`|\\bkelin)\\s*\\.")

// This acceptance-only candidate is never imported into the kelin database.
// CURRENT_TIMESTAMP(3) here is not a claim of generic GETDATE equivalence.
const wapChargeBanklogCandidateDDL = "CREATE TABLE `wap_banklog` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `userid` bigint NOT NULL,\n" +
	"  `remark` varchar(500) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `money` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `addtime` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

type wapChargeBanklogIsolatedConnector struct {
	inner              driver.Connector
	schema, serverUUID string
	id                 atomic.Uint64
}

type wapChargeBanklogIsolatedConn struct {
	driver.Conn
	owner *wapChargeBanklogIsolatedConnector
}

type wapChargeBanklogIsolatedStmt struct {
	driver.Stmt
	conn  driver.Conn
	owner *wapChargeBanklogIsolatedConnector
}

func (c *wapChargeBanklogIsolatedConnector) Driver() driver.Driver { return c.inner.Driver() }

func (c *wapChargeBanklogIsolatedConnector) verify(ctx context.Context, conn driver.Conn) error {
	query, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("banklog fixture lacks actual driver query boundary")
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
	if err != nil || id == 0 || !wapChargeBanklogIsolationName.MatchString(c.schema) || value(values[1]) != c.schema || value(values[2]) != "root@localhost" || value(values[3]) != c.serverUUID {
		return errors.New("banklog fixture actual session/database/principal/server boundary failed; refusing command")
	}
	c.id.CompareAndSwap(0, id)
	if c.id.Load() != id {
		return errors.New("banklog fixture lost pinned session; refusing reconnect")
	}
	return nil
}

func (c *wapChargeBanklogIsolatedConnector) check(ctx context.Context, conn driver.Conn, query string) error {
	if err := c.verify(ctx, conn); err != nil {
		return err
	}
	if wapChargeBanklogOriginalQualifier.MatchString(query) {
		return errors.New("banklog fixture refuses explicit original business database command")
	}
	return nil
}

func (c *wapChargeBanklogIsolatedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.verify(ctx, conn); err != nil {
		conn.Close()
		return nil, err
	}
	return &wapChargeBanklogIsolatedConn{Conn: conn, owner: c}, nil
}

func (c *wapChargeBanklogIsolatedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := c.owner.check(ctx, c.Conn, query); err != nil {
		return nil, err
	}
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, query, args)
}

func (c *wapChargeBanklogIsolatedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := c.owner.check(ctx, c.Conn, query); err != nil {
		return nil, err
	}
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
}

// MySQL placeholder commands can fall back to Prepare. Verify that boundary
// and every prepared execution, so the guard cannot disappear during fallback.
func (c *wapChargeBanklogIsolatedConn) Prepare(query string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), query)
}

func (c *wapChargeBanklogIsolatedConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if err := c.owner.check(ctx, c.Conn, query); err != nil {
		return nil, err
	}
	stmt, err := c.Conn.(driver.ConnPrepareContext).PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return &wapChargeBanklogIsolatedStmt{Stmt: stmt, conn: c.Conn, owner: c.owner}, nil
}

func (s *wapChargeBanklogIsolatedStmt) Exec(args []driver.Value) (driver.Result, error) {
	if err := s.owner.verify(context.Background(), s.conn); err != nil {
		return nil, err
	}
	return s.Stmt.Exec(args)
}

func (s *wapChargeBanklogIsolatedStmt) Query(args []driver.Value) (driver.Rows, error) {
	if err := s.owner.verify(context.Background(), s.conn); err != nil {
		return nil, err
	}
	return s.Stmt.Query(args)
}

func (s *wapChargeBanklogIsolatedStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	if err := s.owner.verify(ctx, s.conn); err != nil {
		return nil, err
	}
	return s.Stmt.(driver.StmtExecContext).ExecContext(ctx, args)
}

func (s *wapChargeBanklogIsolatedStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if err := s.owner.verify(ctx, s.conn); err != nil {
		return nil, err
	}
	return s.Stmt.(driver.StmtQueryContext).QueryContext(ctx, args)
}

func wapChargeBanklogPersistentMissing(t *testing.T, db *sql.DB) {
	t.Helper()
	var tables, columns, indices int
	query := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA='kelin' AND TABLE_NAME='wap_banklog'),(SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA='kelin' AND TABLE_NAME='wap_banklog'),(SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA='kelin' AND TABLE_NAME='wap_banklog')"
	if err := db.QueryRow(query).Scan(&tables, &columns, &indices); err != nil || tables != 0 || columns != 0 || indices != 0 {
		t.Fatal("banklog acceptance requires unchanged missing persistent kelin wap_banklog; refuses import or repair", tables, columns, indices, err)
	}
}

func newWAPChargeBanklogIsolation(t *testing.T) userVisitTemporary {
	t.Helper()
	if os.Getenv("KELIN_TEST_CHARGE_BANKLOG_ISOLATED_DATABASE_FIXTURES") != "1" {
		t.Skip("requires separately approved explicit random isolated-database banklog write fixtures")
	}
	admin := openUserVisitWriteReplay(t)
	before, ddl := visitInsertPersistentSnapshot(t, admin)
	wapChargeBanklogPersistentMissing(t, admin)
	conn, err := admin.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var sourceCatalog, principal, serverUUID string
	if err := conn.QueryRowContext(context.Background(), "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&sourceCatalog, &principal, &serverUUID); err != nil || sourceCatalog != "kelin" || principal != "root@localhost" || serverUUID == "" {
		t.Fatal("banklog isolation admin boundary failed", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_charge_banklog_verify_" + hex.EncodeToString(random[:])
	if !wapChargeBanklogIsolationName.MatchString(schema) {
		t.Fatal("banklog isolation name outside fixed random whitelist")
	}
	var exists int
	if err := conn.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("banklog isolation schema is not fresh", err)
	}
	owned := false
	var pool *sql.DB
	t.Cleanup(func() {
		defer func() {
			if after, d := visitInsertPersistentSnapshot(t, admin); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
				t.Error("banklog isolated fixtures changed persistent complete user/fcount/vcount/wap_log rows or DDL")
			}
			wapChargeBanklogPersistentMissing(t, admin)
		}()
		if pool != nil {
			if err := pool.Close(); err != nil {
				t.Error(err)
			}
		}
		if !owned {
			return
		}
		conn, err := admin.Conn(context.Background())
		if err != nil {
			t.Error("cannot clean owned isolated banklog schema", err)
			return
		}
		defer conn.Close()
		var catalog, current, uuid string
		if err := conn.QueryRowContext(context.Background(), "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&catalog, &current, &uuid); err != nil || catalog != "kelin" || current != "root@localhost" || uuid != serverUUID || !wapChargeBanklogIsolationName.MatchString(schema) {
			t.Error("banklog cleanup identity boundary changed; refusing DROP", err)
			return
		}
		var unrelated int
		if err := conn.QueryRowContext(context.Background(), "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'wap_banklog' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)", schema, schema, schema, schema).Scan(&unrelated); err != nil || unrelated != 0 {
			t.Error("owned banklog schema contains unexpected objects; refusing DROP", err)
			return
		}
		if _, err := conn.ExecContext(context.Background(), "DROP DATABASE `"+schema+"`"); err != nil {
			t.Error("owned isolated banklog schema cleanup failed", err)
			return
		}
		if err := conn.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("owned isolated banklog schema still exists after DROP", err)
			return
		}
		t.Logf("owned isolated banklog schema %s DROP confirmed absent", schema)
	})
	if _, err := conn.ExecContext(context.Background(), "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("random isolated banklog database create failed", err)
	}
	owned = true
	conn.Close()
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("banklog isolation is not managed local fixture", err)
	}
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if !ok {
		t.Fatal("banklog isolation credential missing")
	}
	cfg.MySQL.Username, cfg.MySQL.Database = "root", schema
	driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
	driverConfig.ClientFoundRows = true
	inner, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal(err)
	}
	pool = sql.OpenDB(&wapChargeBanklogIsolatedConnector{inner: inner, schema: schema, serverUUID: serverUUID})
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	if err := pool.PingContext(context.Background()); err != nil {
		t.Fatal("banklog actual isolated driver identity failed", err)
	}
	s := userVisitTemporary{db: pool}
	conn, err = pool.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.QueryRowContext(context.Background(), "SELECT CONNECTION_ID()").Scan(&s.session); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(context.Background(), wapChargeBanklogCandidateDDL); err != nil {
		t.Fatal("acceptance-only seven-column banklog mapping create failed", err)
	}
	var name, actualDDL string
	if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `wap_banklog`").Scan(&name, &actualDDL); err != nil || name != "wap_banklog" {
		t.Fatal("banklog candidate actual DDL identity failed", err)
	}
	if !wapChargeBanklogWriteDDLProven(actualDDL) {
		t.Fatal("banklog acceptance-only full seven-column mapping differs from complete production DDL witness")
	}
	if err := guardWAPChargeBanklogWrite(context.Background(), conn); err != nil {
		t.Fatal("banklog actual isolated full DDL/session/trigger guard failed", err)
	}
	t.Logf("owned isolated banklog schema %s; acceptance-only original7-column mapping candidate DDL SHA256=%X; persistent kelin banklog stays missing; existing root permissions only; actual session/schema/root/server guards include prepared executions", schema, sha256.Sum256([]byte(actualDDL)))
	return s
}

var wapChargeBanklogStaticColumns = []string{"id", "siteid", "userid", "remark", "money", "HangBiaoShi"}
var wapChargeBanklogFullColumns = []string{"id", "siteid", "userid", "remark", "money", "addtime", "HangBiaoShi"}

func wapChargeBanklogValidateStatic(t *testing.T, data counterSQLDataset) {
	t.Helper()
	columns := append(slices.Clone(wapChargeBanklogStaticColumns), "remark_wire", "money_wire")
	types := []string{"System.Int64", "System.Int64", "System.Int64", "System.String", "System.String", "System.Int32", "System.Byte[]", "System.Byte[]"}
	if len(data.Tables) != 1 || len(data.Tables[0].Columns) != 8 {
		t.Fatal("banklog original full six static fields and two independent wires absent")
	}
	for i, column := range columns {
		if data.Tables[0].Columns[i].Name != column || data.Tables[0].Columns[i].CLRType != types[i] {
			t.Fatal("banklog original static/wire column declaration changed", i, column)
		}
	}
	for _, row := range data.Tables[0].Rows {
		if len(row) != 8 {
			t.Fatal("banklog original full static row width changed")
		}
		for i, cell := range row {
			if cell.Kind != "System.DBNull" && cell.Kind != types[i] || cell.Kind == "System.DBNull" && i != 5 {
				t.Fatal("banklog original static cell CLR/NULL constraint changed", columns[i])
			}
		}
		for i, column := range []int{3, 4} {
			if vcountVisitWriteUTF16Wire(row[column].Text) != row[6+i].Hex {
				t.Fatal("banklog original independent complete UTF16 wire differs", columns[column])
			}
		}
	}
}

func wapChargeBanklogVerifyStatic(t *testing.T, db *sql.DB, expected counterSQLDataset) {
	t.Helper()
	wapChargeBanklogValidateStatic(t, expected)
	rows, err := db.Query("SELECT `" + strings.Join(wapChargeBanklogStaticColumns, "`,`") + "` FROM `wap_banklog` ORDER BY `id`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, want := range expected.Tables[0].Rows {
		if !rows.Next() {
			t.Fatal("banklog native lost original static row", rows.Err())
		}
		values := make([]sql.NullString, 6)
		dest := make([]any, 6)
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		for i, got := range values {
			cell := want[i]
			if got.Valid != (cell.Kind != "System.DBNull") || got.Valid && (cell.Kind == "System.String" && !slices.Equal(legacy.TextFromString(got.String), cell.Text) || cell.Kind != "System.String" && got.String != cell.Number) {
				t.Fatal("banklog native complete static original cell differs", wapChargeBanklogStaticColumns[i], got, cell)
			}
		}
		for i, column := range []int{3, 4} {
			if vcountVisitWriteUTF16Wire(legacy.TextFromString(values[column].String)) != want[6+i].Hex {
				t.Fatal("banklog native independent complete UTF16 wire differs", wapChargeBanklogStaticColumns[column])
			}
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("banklog native produced extra original static rows", rows.Err())
	}
}

func wapChargeBanklogSnapshotAll(t *testing.T, db *sql.DB) []byte {
	t.Helper()
	rows, err := db.Query("SELECT `" + strings.Join(wapChargeBanklogFullColumns, "`,`") + "` FROM `wap_banklog` ORDER BY `id`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, wapChargeBanklogFullColumns) {
		t.Fatal("banklog native complete seven-column projection changed", err)
	}
	var state [][]sql.NullString
	for rows.Next() {
		values := make([]sql.NullString, 7)
		dest := make([]any, 7)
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

func wapChargeBanklogVerifyExistingRowsPreserved(t *testing.T, before, after []byte) {
	t.Helper()
	var oldRows, newRows [][]sql.NullString
	if err := json.Unmarshal(before, &oldRows); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(after, &newRows); err != nil {
		t.Fatal(err)
	}
	if len(newRows) < len(oldRows) {
		t.Fatal("banklog INSERT changed a pre-existing complete row/date")
	}
	for i, row := range oldRows {
		if !slices.Equal(row, newRows[i]) {
			t.Fatal("banklog INSERT changed a pre-existing complete row/date")
		}
	}
}

type wapChargeBanklogNativeIdentity struct {
	Next, Count int64
	Max         sql.NullInt64
}

func wapChargeBanklogReadIdentity(t *testing.T, s userVisitTemporary) wapChargeBanklogNativeIdentity {
	t.Helper()
	conn := s.acquire(t)
	defer conn.Close()
	state := wapChargeBanklogNativeIdentity{Next: 1}
	if err := conn.QueryRowContext(context.Background(), "SELECT COUNT(*),MAX(`id`) FROM `wap_banklog`").Scan(&state.Count, &state.Max); err != nil {
		t.Fatal(err)
	}
	var name, ddl string
	if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `wap_banklog`").Scan(&name, &ddl); err != nil || name != "wap_banklog" {
		t.Fatal("banklog native allocator actual DDL identity changed", err)
	}
	lines := strings.Split(ddl, "\n")
	last := lines[len(lines)-1]
	match := regexp.MustCompile(`AUTO_INCREMENT=([0-9]+)`).FindStringSubmatch(last)
	if len(match) == 2 {
		next, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		state.Next = next
	} else if last != ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin" {
		t.Fatal("banklog native implicit allocator DDL rendering unproved", last)
	}
	return state
}

type wapChargeBanklogDateNull struct {
	ID     string
	IsNull bool `json:"is_null"`
}

func wapChargeBanklogExpectedNext(t *testing.T, identity visitInsertOriginalIdentity) int64 {
	t.Helper()
	if identity.SeedValue != "1" || identity.IncrementValue != "1" {
		t.Fatal("banklog original allocator is not witnessed IDENTITY(1,1)")
	}
	if identity.LastValue == nil {
		if identity.IdentCurrent != "1" {
			t.Fatal("banklog original fresh allocator IDENT_CURRENT witness changed")
		}
		return 1
	}
	last, err := strconv.ParseInt(*identity.LastValue, 10, 64)
	if err != nil || last < 1 || last == 9223372036854775807 || identity.IdentCurrent != *identity.LastValue {
		t.Fatal("banklog original allocator outside witnessed finite replay domain", err)
	}
	return last + 1
}

func wapChargeBanklogVerifyIdentity(t *testing.T, s userVisitTemporary, original visitInsertOriginalIdentity) {
	t.Helper()
	state := wapChargeBanklogReadIdentity(t, s)
	count, err := strconv.ParseInt(original.RowCount, 10, 64)
	if err != nil || state.Count != count || state.Next != wapChargeBanklogExpectedNext(t, original) || state.Max.Valid != (original.MaxID != nil) || state.Max.Valid && strconv.FormatInt(state.Max.Int64, 10) != *original.MaxID {
		t.Fatal("banklog native actual allocator/count/max differs from original", state, original, err)
	}
}

// Only independent statement fixtures may establish this synthetic baseline.
// Never call between an unadapted failing statement and its next chain member.
func wapChargeBanklogSeedIndependentBefore(t *testing.T, s userVisitTemporary, data counterSQLDataset, identity visitInsertOriginalIdentity, dates []wapChargeBanklogDateNull) {
	t.Helper()
	wapChargeBanklogValidateStatic(t, data)
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "DELETE FROM `wap_banklog`"); err != nil {
		t.Fatal(err)
	}
	for _, row := range data.Tables[0].Rows {
		values := make([]any, 7)
		for i, cell := range row[:6] {
			switch cell.Kind {
			case "System.DBNull":
				values[i] = nil
			case "System.Int64", "System.Int32":
				value, err := strconv.ParseInt(cell.Number, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				values[i] = value
			case "System.String":
				if !slices.Equal(legacy.TextFromString(cell.Text.String()), cell.Text) {
					t.Fatal("banklog original baseline text cannot roundtrip MySQL utf8mb4 losslessly")
				}
				values[i] = cell.Text.String()
			default:
				t.Fatal("banklog independent baseline CLR type unsupported", cell.Kind)
			}
		}
		found := false
		for _, date := range dates {
			if date.ID == row[0].Number {
				found = true
				if !date.IsNull {
					values[6] = "2000-01-02 03:04:05.003"
				}
				break
			}
		}
		if !found {
			t.Fatal("banklog independent original baseline date-NULL witness absent")
		}
		if _, err := conn.ExecContext(context.Background(), "INSERT INTO `wap_banklog` (`id`,`siteid`,`userid`,`remark`,`money`,`HangBiaoShi`,`addtime`) VALUES(?,?,?,?,?,?,?)", values...); err != nil {
			t.Fatal("banklog independent full-seven-column synthetic baseline insert failed", err)
		}
	}
	if _, err := conn.ExecContext(context.Background(), "ALTER TABLE `wap_banklog` AUTO_INCREMENT="+strconv.FormatInt(wapChargeBanklogExpectedNext(t, identity), 10)); err != nil {
		t.Fatal("banklog independent original-before allocator baseline failed", err)
	}
}

func wapChargeBanklogVerifyDateNulls(t *testing.T, s userVisitTemporary, expected []wapChargeBanklogDateNull) {
	t.Helper()
	conn := s.acquire(t)
	defer conn.Close()
	rows, err := conn.QueryContext(context.Background(), "SELECT `id`,(`addtime` IS NULL) FROM `wap_banklog` ORDER BY `id`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, want := range expected {
		if !rows.Next() {
			t.Fatal("banklog native date-NULL witness lost original row", rows.Err())
		}
		var id string
		var isNull bool
		if err := rows.Scan(&id, &isNull); err != nil || id != want.ID || isNull != want.IsNull {
			t.Fatal("banklog native original date-NULL witness differs", id, isNull, want, err)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("banklog native date-NULL witness produced extra rows", rows.Err())
	}
}

func wapChargeBanklogClock(t *testing.T, s userVisitTemporary) time.Time {
	t.Helper()
	conn := s.acquire(t)
	defer conn.Close()
	var value string
	if err := conn.QueryRowContext(context.Background(), "SELECT DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')").Scan(&value); err != nil {
		t.Fatal(err)
	}
	clock, err := time.Parse("2006-01-02 15:04:05.999999999", value)
	if err != nil {
		t.Fatal("banklog actual database civil clock capture failed", err)
	}
	return clock
}

func wapChargeBanklogQuantizedClock(clock time.Time) time.Time {
	// SQL2008 datetime2 -> datetime first rounds to whole milliseconds, then
	// to 300 units per second; SqlDateTime exposes nearest milliseconds.
	wholeMilliseconds := (int64(clock.Nanosecond()) + 500000) / 1000000
	unit := (wholeMilliseconds*300 + 500) / 1000
	milliseconds := (unit*1000 + 150) / 300
	return clock.Truncate(time.Second).Add(time.Duration(milliseconds) * time.Millisecond)
}

func TestWAPChargeBanklogQuantizedClockAgainstOriginal(t *testing.T) {
	for i, c := range readUserVisitClockFixture(t) {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			row := userVisitSQLOriginalRow(t, &c.Dataset, "lastLogintime", "ftime", "clock_input", "clock_datetime", "n", "ss")
			input, expected := row[2], row[3]
			if input.Kind != "System.DateTime" || expected.Kind != "System.DateTime" || input.DateKind != "Unspecified" || expected.DateKind != "Unspecified" {
				t.Fatal("original typed civil clock input/result witness changed")
			}
			clock := time.Unix(input.Ticks/10000000-62135596800, input.Ticks%10000000*100).UTC()
			got := wapChargeBanklogQuantizedClock(clock)
			gotTicks := (got.Unix()+62135596800)*10000000 + int64(got.Nanosecond()/100)
			if gotTicks != expected.Ticks {
				t.Fatal("banklog independent datetime2-to-datetime clock differs from original SQL2008", c.ClockInput, gotTicks, expected.Ticks)
			}
		})
	}
	t.Log("28 frozen original clock_input/clock_datetime pairs match the independent whole-millisecond then 300-unit double-round model; 998334/998499 do not carry, 998500 does; pure Go, no production expected values or database execution")
}

func wapChargeBanklogVerifyNewDates(t *testing.T, s userVisitTemporary, ids []string, before, after time.Time) {
	t.Helper()
	lo, hi := wapChargeBanklogQuantizedClock(before), wapChargeBanklogQuantizedClock(after)
	if hi.Before(lo) {
		t.Fatal("banklog actual database clock moved backwards across INSERT")
	}
	conn := s.acquire(t)
	defer conn.Close()
	for _, id := range ids {
		var raw sql.NullString
		if err := conn.QueryRowContext(context.Background(), "SELECT `addtime` FROM `wap_banklog` WHERE `id`=?", id).Scan(&raw); err != nil || !raw.Valid {
			t.Fatal("banklog inserted row date absent or NULL", id, err)
		}
		date, err := time.Parse("2006-01-02 15:04:05.999999999", strings.ReplaceAll(raw.String, "T", " "))
		if err != nil || date.Before(lo) || date.After(hi) || !date.Equal(wapChargeBanklogQuantizedClock(date)) {
			t.Fatal("banklog native inserted date outside independent original DATETIME quantization/envelope", id, raw.String, lo, hi, err)
		}
	}
}

func wapChargeBanklogSavedUserBLL(t *testing.T, db *sql.DB) *WAPUserBLL {
	t.Helper()
	identity := legacy.TextFromString("kelinkWAP_Check")
	connection := &WAPBLLConnection{CommandDB: db, Identity: identity, userVisitWriteFoundRows: true}
	resolved := 0
	runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if !slices.Equal(instance, identity) {
			t.Fatal("banklog native fixture changed original provider identity")
		}
		resolved++
		return connection, nil
	}}
	bll, err := runtime.NewUserBLL(identity)
	if err != nil || resolved != 1 {
		t.Fatal("banklog native saved BLL construction failed", resolved, err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("banklog native UpdateSQL refreshed saved provider")
		return nil, auth.ErrWAPBootstrapPending
	}
	return bll
}

type wapChargeBanklogOriginalCase struct {
	ID, Group        string
	PreviousCaseID   string      `json:"previous_case_id"`
	LogicalSQL       legacy.Text `json:"logical_sql_utf16"`
	LogicalSQLKind   string      `json:"logical_sql_kind"`
	OriginalTableSQL legacy.Text `json:"original_table_sql_utf16"`
	RawColumns       struct {
		SiteID     legacy.Text `json:"siteid"`
		UserID     legacy.Text `json:"userid"`
		Remark     legacy.Text
		Money      legacy.Text
		NullColumn *string `json:"null_column"`
	} `json:"raw_columns"`
	Before, After  counterSQLDataset
	IdentityBefore visitInsertOriginalIdentity `json:"identity_before"`
	IdentityAfter  visitInsertOriginalIdentity `json:"identity_after"`
	InsertedIDs    []string                    `json:"inserted_ids"`
	BeforeDates    []wapChargeBanklogDateNull  `json:"time_is_null_before"`
	AfterDates     []wapChargeBanklogDateNull  `json:"time_is_null_after"`
	ClockVerified  bool                        `json:"clock_interval_verified"`
	Affected       *int32
	ReturnCLRType  string `json:"return_clr_type"`
	Exception      *struct {
		Type      string
		SQLNumber *int `json:"sql_number"`
	}
}

var wapChargeBanklogAdmissionNumber = regexp.MustCompile(`^[ \t\r\n\x00]*[+-]?[ \t\r\n\x00]*[0-9]+[ \t\r\n\x00]*$`)

func wapChargeBanklogOriginalNumberAdmitted(raw legacy.Text) bool {
	for _, unit := range raw {
		if unit > 127 {
			return false
		}
	}
	if !wapChargeBanklogAdmissionNumber.MatchString(raw.String()) {
		return false
	}
	value := strings.Map(func(unit rune) rune {
		if strings.ContainsRune(" \t\r\n\x00", unit) {
			return -1
		}
		return unit
	}, raw.String())
	_, err := strconv.ParseInt(value, 10, 64)
	return err == nil
}

func wapChargeBanklogOriginalTextAdmitted(raw legacy.Text, limit int) bool {
	text := make(legacy.Text, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\'' {
			if i+1 == len(raw) || raw[i+1] != '\'' {
				return false
			}
			i++
		}
		text = append(text, raw[i])
	}
	encoded, err := legacy.EncodeSQLVarCharCP936(text)
	if err != nil || len(encoded) > 8000 {
		return false
	}
	converted, err := legacy.ClassSQLText(text, 0)
	if err != nil {
		return false
	}
	units := legacy.TextFromString(converted)
	for _, unit := range units[min(limit, len(units)):] {
		if unit != ' ' {
			return false
		}
	}
	return true
}

// The exact raw-column template is pinned independently by the loader. Domain
// admission never asks the production parser whether it happened to succeed.
func wapChargeBanklogOriginalAdmitted(c wapChargeBanklogOriginalCase) bool {
	return c.RawColumns.NullColumn == nil && wapChargeBanklogOriginalNumberAdmitted(c.RawColumns.SiteID) && wapChargeBanklogOriginalNumberAdmitted(c.RawColumns.UserID) && wapChargeBanklogOriginalTextAdmitted(c.RawColumns.Remark, 500) && wapChargeBanklogOriginalTextAdmitted(c.RawColumns.Money, 50)
}

func readWAPChargeBanklogOriginalCases(t *testing.T) []wapChargeBanklogOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_charge_banklog.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "6F2657210062585F3806C70F7FB1F6F3C8CE76D3498EFF3AA58B1763960C7A83" {
		t.Fatal("frozen original banklog INSERT fixture signature changed")
	}
	var fixture struct {
		BackupSHA256     string          `json:"backup_sha256"`
		CallerSHA256     string          `json:"caller_sha256"`
		ClassSHA256      string          `json:"class_sha256"`
		WebSHA256        string          `json:"web_sha256"`
		CleanupAbsent    bool            `json:"cleanup_absent"`
		SourceBefore     json.RawMessage `json:"source_before"`
		SourceAfter      json.RawMessage `json:"source_after"`
		DDLBefore        json.RawMessage `json:"ddl_before"`
		DDLAfter         json.RawMessage `json:"ddl_after"`
		StaticProjection []string        `json:"static_projection"`
		FullProjection   []string        `json:"full_projection"`
		SuccessfulIDs    []string        `json:"successful_inserted_ids"`
		TemporaryProfile struct {
			Columns  bool `json:"full_seven_columns"`
			Identity bool `json:"identity_seed_increment"`
			Indices  bool `json:"all_logical_indices_constraints"`
			Default  bool `json:"default_getdate"`
		} `json:"temporary_profile_verified"`
		Identity struct {
			Database struct {
				Database, Collation string
				Compatibility       int
				ReadOnly            bool `json:"read_only"`
			}
		}
		QueryAudit struct {
			Timeout     int    `json:"default_timeout"`
			Transaction bool   `json:"explicit_transaction"`
			ILSHA256    string `json:"il_sha256"`
			Method      string
			ReturnType  string `json:"return_type"`
		} `json:"query_audit"`
		Cases []wapChargeBanklogOriginalCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal("invalid frozen original banklog INSERT corpus", err)
	}
	if len(fixture.Cases) != 118 || fixture.BackupSHA256 != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" || fixture.CallerSHA256 != "7D28CCD63A57FE46FF1B4890B85C9F6F338994F27524FE51A6F493FC7AFC8666" || fixture.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.WebSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || !fixture.CleanupAbsent {
		t.Fatal("banklog original provider/caller/backup/corpus/owned cleanup witness changed")
	}
	if !fixture.TemporaryProfile.Columns || !fixture.TemporaryProfile.Identity || !fixture.TemporaryProfile.Indices || !fixture.TemporaryProfile.Default || fixture.Identity.Database.Database != "kelin_legacy_source" || fixture.Identity.Database.Collation != "Chinese_PRC_CI_AS" || fixture.Identity.Database.Compatibility != 80 || !fixture.Identity.Database.ReadOnly {
		t.Fatal("banklog original full source/TEMP7-column/default/identity/index profile or saved read-only provider changed")
	}
	if fixture.QueryAudit.Timeout != 30 || fixture.QueryAudit.Transaction || fixture.QueryAudit.ILSHA256 != "3492BAF6868A7C96D3D0FE9F810B1E5770347CD568449E4F75CAFC65D8F3DD56" || fixture.QueryAudit.Method != "System.Int32 KeLin.ClassManager.ExUtility.DbHelperSQL::ExecuteQuery(System.String,System.String)" || fixture.QueryAudit.ReturnType != "System.Int32" {
		t.Fatal("banklog original ExecuteQuery IL/return/timeout/no-transaction audit changed")
	}
	if !slices.Equal(fixture.StaticProjection, append(slices.Clone(wapChargeBanklogStaticColumns), "remark_wire", "money_wire")) || !slices.Equal(fixture.FullProjection, append(slices.Clone(wapChargeBanklogFullColumns), "remark_wire", "money_wire")) {
		t.Fatal("banklog original fixed8/raw9 complete projection changed")
	}
	for _, pair := range [][2]json.RawMessage{{fixture.SourceBefore, fixture.SourceAfter}, {fixture.DDLBefore, fixture.DDLAfter}} {
		if len(pair[0]) == 0 || !slices.Equal(pair[0], pair[1]) {
			t.Fatal("banklog oracle changed complete persistent five-table rows/schema/DDL")
		}
	}
	seen := make(map[string]bool)
	var inserted []string
	exceptions := make(map[int]int)
	for i, c := range fixture.Cases {
		if c.ID == "" || seen[c.ID] || c.LogicalSQLKind != "template-not-captured-SQL" || !c.ClockVerified {
			t.Fatal("banklog original case identity/raw-template/date-envelope witness changed", c.ID)
		}
		seen[c.ID] = true
		expected := append(legacy.TextFromString("insert into {table}(siteid,userid,remark,money)values("), c.RawColumns.SiteID...)
		expected = append(expected, ',')
		expected = append(expected, c.RawColumns.UserID...)
		for _, column := range []struct {
			name string
			raw  legacy.Text
		}{{"remark", c.RawColumns.Remark}, {"money", c.RawColumns.Money}} {
			expected = append(expected, ',')
			if c.RawColumns.NullColumn != nil && *c.RawColumns.NullColumn == column.name {
				expected = append(expected, legacy.TextFromString("NULL")...)
			} else {
				expected = append(expected, '\'')
				expected = append(expected, column.raw...)
				expected = append(expected, '\'')
			}
		}
		expected = append(expected, ')')
		if !slices.Equal(expected, c.LogicalSQL) || !slices.Equal(c.OriginalTableSQL, expected.Replace("{table}", "wap_banklog")) {
			t.Fatal("banklog original exact raw-column concatenation changed", c.ID)
		}
		wapChargeBanklogValidateStatic(t, c.Before)
		wapChargeBanklogValidateStatic(t, c.After)
		if len(c.BeforeDates) != len(c.Before.Tables[0].Rows) || len(c.AfterDates) != len(c.After.Tables[0].Rows) {
			t.Fatal("banklog original full addtime-NULL witness absent", c.ID)
		}
		for _, dates := range [][]wapChargeBanklogDateNull{c.BeforeDates, c.AfterDates} {
			for _, date := range dates {
				if date.IsNull {
					t.Fatal("banklog original NOT NULL default date unexpectedly NULL", c.ID)
				}
			}
		}
		if i == 0 {
			if c.PreviousCaseID != "" || len(c.Before.Tables[0].Rows) != 0 || c.IdentityBefore.LastValue != nil {
				t.Fatal("banklog original initial owned chain is not empty/fresh")
			}
		} else {
			previous := fixture.Cases[i-1]
			if c.PreviousCaseID != previous.ID || !reflect.DeepEqual(c.Before, previous.After) || !reflect.DeepEqual(c.IdentityBefore, previous.IdentityAfter) || !reflect.DeepEqual(c.BeforeDates, previous.AfterDates) {
				t.Fatal("banklog original sequential complete state/allocator chain broken", c.ID)
			}
		}
		beforeNext, afterNext := wapChargeBanklogExpectedNext(t, c.IdentityBefore), wapChargeBanklogExpectedNext(t, c.IdentityAfter)
		if c.Exception == nil {
			if c.Affected == nil || *c.Affected != 1 || c.ReturnCLRType != "System.Int32" || len(c.InsertedIDs) != 1 || c.InsertedIDs[0] != strconv.FormatInt(beforeNext, 10) || afterNext != beforeNext+1 {
				t.Fatal("banklog original successful matched count/allocator evidence changed", c.ID)
			}
			inserted = append(inserted, c.InsertedIDs[0])
		} else {
			if c.Affected != nil || c.Exception.Type != "System.Data.SqlClient.SqlException" || c.Exception.SQLNumber == nil || len(c.InsertedIDs) != 0 || !reflect.DeepEqual(c.Before, c.After) || !reflect.DeepEqual(c.BeforeDates, c.AfterDates) {
				t.Fatal("banklog original failed statement/provider/full row/date atomicity changed", c.ID)
			}
			number := *c.Exception.SQLNumber
			exceptions[number]++
			burn := int64(1)
			if number == 102 {
				burn = 0
			}
			if afterNext != beforeNext+burn {
				t.Fatal("banklog original data/syntax failure allocator evidence changed", c.ID)
			}
		}
	}
	if len(inserted) != 93 || !slices.Equal(inserted, fixture.SuccessfulIDs) || exceptions[102] != 7 || exceptions[8152] != 10 || exceptions[515] != 4 || exceptions[8115] != 4 || len(exceptions) != 4 {
		t.Fatal("banklog frozen original success/syntax-no-burn/data-burn corpus changed", len(inserted), exceptions)
	}
	return fixture.Cases
}

func TestWAPNativeChargeBanklogFrozenOriginalEvidence(t *testing.T) {
	admitted, pending := []string{}, []string{}
	cases := readWAPChargeBanklogOriginalCases(t)
	for _, c := range cases {
		native := wapChargeBanklogOriginalAdmitted(c)
		plan, err := planWAPVisitWrite(c.OriginalTableSQL)
		if native {
			admitted = append(admitted, c.ID)
			if c.Exception != nil || err != nil || plan.table != "wap_banklog" || !plan.insert {
				t.Fatal("banklog independently admitted original success was refused by controlled production parser", c.ID, err, c.Exception)
			}
		} else {
			pending = append(pending, c.ID)
			if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("banklog controlled production parser enlarged independently unproved raw-input domain", c.ID, err)
			}
		}
	}
	wapChargeBanklogAssertAdmissionIDs(t, admitted, pending)
	longTail := legacy.TextFromString(strings.Repeat("x", 500) + strings.Repeat(" ", 9000))
	if wapChargeBanklogOriginalTextAdmitted(longTail, 500) {
		t.Fatal("banklog independent finite non-N literal domain admitted unproved VARCHAR(MAX) bytes")
	}
	longSQL := append(legacy.TextFromString("insert into wap_banklog(siteid,userid,remark,money)values(1000,7,'"), longTail...)
	longSQL = append(longSQL, legacy.TextFromString("','-1')")...)
	if _, err := planWAPVisitWrite(longSQL); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("banklog controlled production parser admitted unwitnessed >8000-byte non-N literal", err)
	}
	run := wapChargeBanklogOriginalSuccessRun(cases)
	if len(run) != 32 || run[0].ID != "initial-remark-501-success-after-error" || run[len(run)-1].ID != "remark-ascii-500" {
		t.Fatal("banklog frozen all-supported contiguous success segment changed", len(run))
	}
	t.Logf("118 original banklog cases: %d independently admitted/%d pending; admitted IDs SHA256=%X pending IDs SHA256=%X; original 18 data errors burn one identity and seven syntax errors do not; complete fixed8/raw9 projection, default date envelope and unchanged source five-table witnesses; controlled parser only, no MySQL execution or whole Charge success", len(admitted), len(pending), sha256.Sum256([]byte(strings.Join(admitted, "\n"))), sha256.Sum256([]byte(strings.Join(pending, "\n"))))
}

func wapChargeBanklogAssertAdmissionIDs(t *testing.T, admitted, pending []string) {
	t.Helper()
	aHash, pHash := fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(admitted, "\n")))), fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(pending, "\n"))))
	if len(admitted) != 89 || len(pending) != 29 || aHash != "BCF1D840C8E3AD61F9C7BB5C6BD73C82C59D2848C0F5E3358B56CF73D5D2745E" || pHash != "01753FBAF16967DA7CFEF79AB79A4B8A6DD73D59F9DFB5B0A87D81CC26D5D785" {
		t.Fatal("banklog independent frozen admission/pending count or exact case-ID set changed", len(admitted), len(pending), aHash, pHash)
	}
}

func wapChargeBanklogOriginalSuccessRun(cases []wapChargeBanklogOriginalCase) []wapChargeBanklogOriginalCase {
	var longest, current []wapChargeBanklogOriginalCase
	for _, c := range cases {
		if !wapChargeBanklogOriginalAdmitted(c) || c.Exception != nil {
			current = nil
			continue
		}
		current = append(current, c)
		if len(current) > len(longest) {
			longest = slices.Clone(current)
		}
	}
	return longest
}

func wapChargeBanklogSetSQLMode(t *testing.T, s userVisitTemporary, mode string) {
	t.Helper()
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
		t.Fatal(err)
	}
	var actual string
	if err := conn.QueryRowContext(context.Background(), "SELECT @@session.sql_mode").Scan(&actual); err != nil {
		t.Fatal(err)
	}
	wantParts, actualParts := strings.Split(mode, ","), strings.Split(actual, ",")
	slices.Sort(wantParts)
	slices.Sort(actualParts)
	if !slices.Equal(wantParts, actualParts) {
		t.Fatal("banklog acceptance did not use exact strict SQL mode", mode, actual)
	}
}

func wapChargeBanklogVerifySuccessfulCall(t *testing.T, s userVisitTemporary, bll *WAPUserBLL, c wapChargeBanklogOriginalCase) {
	t.Helper()
	if !wapChargeBanklogOriginalAdmitted(c) || c.Exception != nil {
		t.Fatal("banklog successful native call attempted outside independently witnessed domain", c.ID)
	}
	wapChargeBanklogVerifyStatic(t, s.db, c.Before)
	wapChargeBanklogVerifyDateNulls(t, s, c.BeforeDates)
	wapChargeBanklogVerifyIdentity(t, s, c.IdentityBefore)
	before := wapChargeBanklogSnapshotAll(t, s.db)
	lo := wapChargeBanklogClock(t, s)
	count, err := bll.UpdateSQL(context.Background(), c.OriginalTableSQL)
	hi := wapChargeBanklogClock(t, s)
	if err != nil || count != int64(*c.Affected) {
		t.Fatal("banklog native saved BLL differs from original affected count", c.ID, count, err)
	}
	wapChargeBanklogVerifyExistingRowsPreserved(t, before, wapChargeBanklogSnapshotAll(t, s.db))
	wapChargeBanklogVerifyStatic(t, s.db, c.After)
	wapChargeBanklogVerifyDateNulls(t, s, c.AfterDates)
	wapChargeBanklogVerifyIdentity(t, s, c.IdentityAfter)
	wapChargeBanklogVerifyNewDates(t, s, c.InsertedIDs, lo, hi)
}

func TestMySQLWAPChargeBanklogOriginalIsolatedReplay(t *testing.T) {
	cases := readWAPChargeBanklogOriginalCases(t)
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newWAPChargeBanklogIsolation(t)
			wapChargeBanklogSetSQLMode(t, s, mode)
			bll := wapChargeBanklogSavedUserBLL(t, s.db)
			admitted, pending := []string{}, []string{}
			originalBurnGaps := 0
			for _, c := range cases {
				t.Run(c.ID, func(t *testing.T) {
					// Each statement is independent here. This does not replay the
					// unadapted error-to-success allocator chain from the original.
					wapChargeBanklogSeedIndependentBefore(t, s, c.Before, c.IdentityBefore, c.BeforeDates)
					if wapChargeBanklogOriginalAdmitted(c) {
						admitted = append(admitted, c.ID)
						wapChargeBanklogVerifySuccessfulCall(t, s, bll, c)
						return
					}
					pending = append(pending, c.ID)
					wapChargeBanklogVerifyStatic(t, s.db, c.Before)
					wapChargeBanklogVerifyDateNulls(t, s, c.BeforeDates)
					wapChargeBanklogVerifyIdentity(t, s, c.IdentityBefore)
					before, identity := wapChargeBanklogSnapshotAll(t, s.db), wapChargeBanklogReadIdentity(t, s)
					count, err := bll.UpdateSQL(context.Background(), c.OriginalTableSQL)
					if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
						t.Fatal("banklog unproved raw-input/failure allocator domain became business success or provider error", c.ID, count, err)
					}
					if !slices.Equal(before, wapChargeBanklogSnapshotAll(t, s.db)) || identity != wapChargeBanklogReadIdentity(t, s) {
						t.Fatal("banklog pending statement changed complete seven-column rows/dates or actual allocator", c.ID)
					}
					if c.Exception != nil && *c.Exception.SQLNumber != 102 {
						originalBurnGaps++
						if identity.Next == wapChargeBanklogExpectedNext(t, c.IdentityAfter) {
							t.Fatal("banklog pending data failure fabricated original consumed identity", c.ID)
						}
					}
				})
			}
			wapChargeBanklogAssertAdmissionIDs(t, admitted, pending)
			if originalBurnGaps != 18 {
				t.Fatal("banklog original data-error burn/pending gap accounting changed", originalBurnGaps)
			}
			t.Log("118 independent original-before statement fixtures: 89 native successes/29 explicit pending; all six static fields/two independent UTF16 wires, seven-column old-row/date preservation, new date original DATETIME clock envelopes and actual allocator verified. Eighteen original data-error identity burns remain unadapted; no original success-error-success chain or whole Charge completion claimed. Persistent kelin banklog stays absent, full four-table rows/DDL witnessed unchanged after owned DROP/absence check.")
		})
	}
}

func TestMySQLWAPChargeBanklogOriginalSupportedSuccessChain(t *testing.T) {
	run := wapChargeBanklogOriginalSuccessRun(readWAPChargeBanklogOriginalCases(t))
	if len(run) != 32 || run[0].ID != "initial-remark-501-success-after-error" || run[len(run)-1].ID != "remark-ascii-500" {
		t.Fatal("banklog frozen all-supported original success segment changed")
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newWAPChargeBanklogIsolation(t)
			wapChargeBanklogSetSQLMode(t, s, mode)
			wapChargeBanklogSeedIndependentBefore(t, s, run[0].Before, run[0].IdentityBefore, run[0].BeforeDates)
			bll := wapChargeBanklogSavedUserBLL(t, s.db)
			for _, c := range run {
				t.Run(c.ID, func(t *testing.T) { wapChargeBanklogVerifySuccessfulCall(t, s, bll, c) })
			}
			t.Log("32 contiguous original all-supported success statements completed with one explicit independent source-before baseline, no intervening reseed/ALTER/reset, real saved BLL and original complete static/date/allocator results. This segment is not a continuation of a native pending error or a claim that the original error-to-success chain is adapted.")
		})
	}
}

func TestMySQLWAPChargeBanklogFailureAllocatorNativeDiagnostic(t *testing.T) {
	cases := readWAPChargeBanklogOriginalCases(t)
	var failing, afterError wapChargeBanklogOriginalCase
	for _, c := range cases {
		if c.ID == "initial-remark-501" {
			failing = c
		}
		if c.ID == "initial-remark-501-success-after-error" {
			afterError = c
		}
	}
	if failing.Exception == nil || *failing.Exception.SQLNumber != 8152 || len(afterError.InsertedIDs) != 1 || afterError.PreviousCaseID != failing.ID {
		t.Fatal("banklog original strict truncation-burn-followup diagnostic witness absent")
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newWAPChargeBanklogIsolation(t)
			wapChargeBanklogSetSQLMode(t, s, mode)
			wapChargeBanklogSeedIndependentBefore(t, s, failing.Before, failing.IdentityBefore, failing.BeforeDates)
			wapChargeBanklogVerifyIdentity(t, s, failing.IdentityBefore)
			before, identity := wapChargeBanklogSnapshotAll(t, s.db), wapChargeBanklogReadIdentity(t, s)
			plan, err := planWAPChargeBanklogWrite(afterError.OriginalTableSQL)
			if err != nil || len(plan.args) != 4 {
				t.Fatal("banklog native diagnostic lacks actual bound production SQL shape", err)
			}
			args := slices.Clone(plan.args)
			args[2] = failing.RawColumns.Remark.String()
			conn := s.acquire(t)
			_, err = conn.ExecContext(context.Background(), plan.query, args...)
			conn.Close()
			var mysqlError *mysql.MySQLError
			if !errors.As(err, &mysqlError) || mysqlError.Number != 1406 {
				t.Fatal("banklog actual strict native truncation diagnostic changed", err)
			}
			if !slices.Equal(before, wapChargeBanklogSnapshotAll(t, s.db)) {
				t.Fatal("banklog actual failed native INSERT changed complete rows/dates")
			}
			failedIdentity := wapChargeBanklogReadIdentity(t, s)
			if failedIdentity.Count != identity.Count || failedIdentity.Max != identity.Max || failedIdentity.Next < identity.Next {
				t.Fatal("banklog actual failed native INSERT allocator observation invalid", identity, failedIdentity)
			}
			bll := wapChargeBanklogSavedUserBLL(t, s.db)
			lo := wapChargeBanklogClock(t, s)
			count, err := bll.UpdateSQL(context.Background(), afterError.OriginalTableSQL)
			hi := wapChargeBanklogClock(t, s)
			if err != nil || count != 1 {
				t.Fatal("banklog native diagnostic followup success failed", count, err)
			}
			followup := wapChargeBanklogReadIdentity(t, s)
			if followup.Count != identity.Count+1 || !followup.Max.Valid || followup.Max.Int64 != failedIdentity.Next || followup.Next != failedIdentity.Next+1 {
				t.Fatal("banklog actual native failure/followup allocator observation inconsistent", identity, failedIdentity, followup)
			}
			wapChargeBanklogVerifyExistingRowsPreserved(t, before, wapChargeBanklogSnapshotAll(t, s.db))
			wapChargeBanklogVerifyNewDates(t, s, []string{strconv.FormatInt(followup.Max.Int64, 10)}, lo, hi)
			t.Logf("actual native strict1406 mechanism only: allocator before=%d after-error=%d followup-id=%d; original8152 burned identity=%s and followup-id=%s. No reseed after failure, full existing seven-column rows/dates preserved. This direct driver diagnostic intentionally bypasses the migration-pending length guard to observe allocation; it is not a mapped business exception or successful original error-chain/Charge proof.", identity.Next, failedIdentity.Next, followup.Max.Int64, *failing.IdentityAfter.LastValue, afterError.InsertedIDs[0])
		})
	}
}
