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
	"math/big"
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

var wapChargeMoneyIsolationName = regexp.MustCompile(`^kelin_charge_money_verify_[0-9a-f]{32}$`)
var wapChargeMoneyOriginalQualifier = regexp.MustCompile("(?i)(?:`kelin`|\\bkelin)\\s*\\.")

type wapChargeMoneyIsolatedConnector struct {
	inner              driver.Connector
	schema, serverUUID string
	id                 atomic.Uint64
}

type wapChargeMoneyIsolatedConn struct {
	driver.Conn
	owner *wapChargeMoneyIsolatedConnector
}

type wapChargeMoneyIsolatedStmt struct {
	driver.Stmt
	conn  driver.Conn
	owner *wapChargeMoneyIsolatedConnector
}

func (c *wapChargeMoneyIsolatedConnector) Driver() driver.Driver { return c.inner.Driver() }

func (c *wapChargeMoneyIsolatedConnector) verify(ctx context.Context, conn driver.Conn) error {
	query, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("money fixture lacks actual driver query boundary")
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
	if err != nil || id == 0 || !wapChargeMoneyIsolationName.MatchString(c.schema) || value(values[1]) != c.schema || value(values[2]) != "root@localhost" || value(values[3]) != c.serverUUID {
		return errors.New("money fixture actual session/database/principal/server boundary failed; refusing command")
	}
	c.id.CompareAndSwap(0, id)
	if c.id.Load() != id {
		return errors.New("money fixture lost pinned session; refusing reconnect")
	}
	return nil
}

func (c *wapChargeMoneyIsolatedConnector) check(ctx context.Context, conn driver.Conn, query string) error {
	if err := c.verify(ctx, conn); err != nil {
		return err
	}
	if wapChargeMoneyOriginalQualifier.MatchString(query) {
		return errors.New("money fixture refuses explicit original business database command")
	}
	return nil
}

func (c *wapChargeMoneyIsolatedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.verify(ctx, conn); err != nil {
		conn.Close()
		return nil, err
	}
	return &wapChargeMoneyIsolatedConn{Conn: conn, owner: c}, nil
}

func (c *wapChargeMoneyIsolatedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := c.owner.check(ctx, c.Conn, query); err != nil {
		return nil, err
	}
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, query, args)
}

func (c *wapChargeMoneyIsolatedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := c.owner.check(ctx, c.Conn, query); err != nil {
		return nil, err
	}
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
}

// Placeholder commands can fall back from ExecContext/QueryContext to Prepare.
// Guard that boundary and each prepared execution as well, not only text SQL.
func (c *wapChargeMoneyIsolatedConn) Prepare(query string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), query)
}

func (c *wapChargeMoneyIsolatedConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if err := c.owner.check(ctx, c.Conn, query); err != nil {
		return nil, err
	}
	stmt, err := c.Conn.(driver.ConnPrepareContext).PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return &wapChargeMoneyIsolatedStmt{Stmt: stmt, conn: c.Conn, owner: c.owner}, nil
}

func (s *wapChargeMoneyIsolatedStmt) Exec(args []driver.Value) (driver.Result, error) {
	if err := s.owner.verify(context.Background(), s.conn); err != nil {
		return nil, err
	}
	return s.Stmt.Exec(args)
}

func (s *wapChargeMoneyIsolatedStmt) Query(args []driver.Value) (driver.Rows, error) {
	if err := s.owner.verify(context.Background(), s.conn); err != nil {
		return nil, err
	}
	return s.Stmt.Query(args)
}

func (s *wapChargeMoneyIsolatedStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	if err := s.owner.verify(ctx, s.conn); err != nil {
		return nil, err
	}
	return s.Stmt.(driver.StmtExecContext).ExecContext(ctx, args)
}

func (s *wapChargeMoneyIsolatedStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if err := s.owner.verify(ctx, s.conn); err != nil {
		return nil, err
	}
	return s.Stmt.(driver.StmtQueryContext).QueryContext(ctx, args)
}

func newWAPChargeMoneyIsolation(t *testing.T) userVisitTemporary {
	t.Helper()
	if os.Getenv("KELIN_TEST_CHARGE_MONEY_ISOLATED_DATABASE_FIXTURES") != "1" {
		t.Skip("requires separately approved explicit random isolated-database money write fixtures")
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
		t.Fatal("money isolation admin boundary failed", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_charge_money_verify_" + hex.EncodeToString(random[:])
	if !wapChargeMoneyIsolationName.MatchString(schema) {
		t.Fatal("money isolation name outside fixed random whitelist")
	}
	var exists int
	if err := conn.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("money isolation schema is not fresh", err)
	}
	owned := false
	var pool *sql.DB
	t.Cleanup(func() {
		defer func() {
			if after, d := visitInsertPersistentSnapshot(t, admin); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
				t.Error("money isolated fixtures changed persistent complete user/fcount/vcount/wap_log rows or DDL")
			}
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
			t.Error("cannot clean owned isolated money schema", err)
			return
		}
		defer conn.Close()
		var catalog, current, uuid string
		if err := conn.QueryRowContext(context.Background(), "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&catalog, &current, &uuid); err != nil || catalog != "kelin" || current != "root@localhost" || uuid != serverUUID || !wapChargeMoneyIsolationName.MatchString(schema) {
			t.Error("money cleanup identity boundary changed; refusing DROP", err)
			return
		}
		var unrelated int
		if err := conn.QueryRowContext(context.Background(), "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'user' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)", schema, schema, schema, schema).Scan(&unrelated); err != nil || unrelated != 0 {
			t.Error("owned money schema contains unexpected objects; refusing DROP", err)
			return
		}
		if _, err := conn.ExecContext(context.Background(), "DROP DATABASE `"+schema+"`"); err != nil {
			t.Error("owned isolated money schema cleanup failed", err)
			return
		}
		if err := conn.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("owned isolated money schema still exists after DROP", err)
			return
		}
		t.Logf("owned isolated money schema %s DROP confirmed absent", schema)
	})
	if _, err := conn.ExecContext(context.Background(), "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("random isolated money database create failed", err)
	}
	owned = true
	conn.Close()
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("money isolation is not managed local fixture", err)
	}
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if !ok {
		t.Fatal("money isolation credential missing")
	}
	cfg.MySQL.Username, cfg.MySQL.Database = "root", schema
	driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
	driverConfig.ClientFoundRows = true
	inner, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal(err)
	}
	pool = sql.OpenDB(&wapChargeMoneyIsolatedConnector{inner: inner, schema: schema, serverUUID: serverUUID})
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	if err := pool.PingContext(context.Background()); err != nil {
		t.Fatal("money actual isolated driver identity failed", err)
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
	if !strings.HasPrefix(ddl["user"], "CREATE TABLE `user` (") || !userVisitWriteDDLProven(ddl["user"]) {
		t.Fatal("money isolation requires complete source user DDL witness")
	}
	if _, err := conn.ExecContext(context.Background(), ddl["user"]); err != nil {
		t.Fatal("exact source user structure copy failed", err)
	}
	if err := guardUserVisitWrite(context.Background(), conn); err != nil {
		t.Fatal("money isolation actual complete source user DDL/storage/trigger guard failed", err)
	}
	t.Logf("owned isolated money schema %s; exact original MySQL user structure and synthetic oracle rows only; per-command actual session/schema/root/server guards including prepared executions; existing root permissions only", schema)
	return s
}

func wapChargeMoneySavedUserBLL(t *testing.T, db *sql.DB) *WAPUserBLL {
	t.Helper()
	identity := legacy.TextFromString("kelinkWAP_Check")
	connection := &WAPBLLConnection{CommandDB: db, Identity: identity, userVisitWriteFoundRows: true}
	resolved := 0
	runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if !slices.Equal(instance, identity) {
			t.Fatal("money native fixture changed original provider identity")
		}
		resolved++
		return connection, nil
	}}
	bll, err := runtime.NewUserBLL(identity)
	if err != nil || resolved != 1 {
		t.Fatal("money native saved BLL construction failed", resolved, err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("money native UpdateSQL refreshed saved provider")
		return nil, auth.ErrWAPBootstrapPending
	}
	return bll
}

var wapChargeMoneyUserColumns = []string{
	"userid", "siteid", "username", "nickname", "password", "managerlvl", "sex", "age", "shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "email", "money", "moneyname", "moneyregular", "RegTime", "LastLoginIP", "LastLoginTime", "LoginTimes", "LockUser", "headimg", "remark", "sitename", "siteimg", "siteuptip", "sitedowntip", "siteposition", "siterowremark", "sitelistflag", "sitelist", "sitetype", "MaxPerPage_Default", "MaxPerPage_Content", "MaxFileSize", "SaveUpFilesPath", "UpFileType", "CharFilter", "UAFilter", "SessionTimeout", "MailServer", "MailServerUserName", "MailServerPassWord", "sitemoneyname", "sitespace", "myspace", "siteRight", "SidTimeOut", "lvlNumer", "lvlTimeImg", "lvlRegular", "myBankMoney", "myBankTime", "chuiNiu", "expR", "endTime", "version", "RMB", "siteVIP", "ZoneCount", "HangBiaoShi", "isCheck",
}

var wapChargeMoneyUserTextColumns = []int{2, 3, 4, 5, 8, 9, 10, 11, 12, 13, 14, 15, 16, 18, 19, 21, 25, 26, 27, 28, 29, 30, 31, 32, 39, 40, 41, 42, 44, 45, 46, 47, 51, 52, 53, 54, 57, 60, 62}
var wapChargeMoneyDecimalLiteral = regexp.MustCompile(`^-?[0-9]+(?:\.[0-9]{1,4})?$`)

func wapChargeMoneyValidateDataset(t *testing.T, data counterSQLDataset) {
	t.Helper()
	if len(wapChargeMoneyUserColumns) != 66 || len(wapChargeMoneyUserTextColumns) != 39 || len(data.Tables) != 1 || len(data.Tables[0].Columns) != 105 {
		t.Fatal("money original complete 66 user columns and 39 independent UTF16 wires absent")
	}
	for i, column := range wapChargeMoneyUserColumns {
		if data.Tables[0].Columns[i].Name != column {
			t.Fatal("money original complete user column order changed", i, column)
		}
	}
	for i, column := range wapChargeMoneyUserTextColumns {
		if data.Tables[0].Columns[66+i].Name != wapChargeMoneyUserColumns[column]+"_wire" || data.Tables[0].Columns[66+i].CLRType != "System.Byte[]" {
			t.Fatal("money original full UTF16 wire declaration changed", i)
		}
	}
	for _, row := range data.Tables[0].Rows {
		if len(row) != 105 {
			t.Fatal("money original complete user row width changed")
		}
		for i, cell := range row[:66] {
			if cell.Kind != "System.DBNull" && cell.Kind != data.Tables[0].Columns[i].CLRType {
				t.Fatal("money original cell/declaration CLR type mismatch", wapChargeMoneyUserColumns[i])
			}
		}
		for i, column := range wapChargeMoneyUserTextColumns {
			cell, wire := row[column], row[66+i]
			if cell.Kind == "System.DBNull" {
				if wire.Kind != "System.DBNull" {
					t.Fatal("money original NULL text/wire mismatch", wapChargeMoneyUserColumns[column])
				}
			} else if cell.Kind != "System.String" || wire.Kind != "System.Byte[]" || vcountVisitWriteUTF16Wire(cell.Text) != wire.Hex {
				t.Fatal("money original independent UTF16 wire mismatch", wapChargeMoneyUserColumns[column])
			}
		}
		for _, column := range []int{20, 22, 56, 59} {
			cell := row[column]
			if cell.Kind == "System.DBNull" {
				continue
			}
			if cell.Kind != "System.DateTime" || cell.DateKind != "Unspecified" || cell.Ticks%10000 != 0 || (column == 20 || column == 22) && cell.Ticks%600000000 != 0 {
				t.Fatal("money original user date outside exact mapped precision", wapChargeMoneyUserColumns[column])
			}
		}
		if row[61].Kind != "System.Decimal" || !wapChargeMoneyDecimalLiteral.MatchString(row[61].Number) {
			t.Fatal("money original RMB exact MONEY/Decimal witness absent")
		}
	}
}

func wapChargeMoneySeedOriginal(t *testing.T, s userVisitTemporary, data counterSQLDataset) {
	t.Helper()
	wapChargeMoneyValidateDataset(t, data)
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "DELETE FROM `user`"); err != nil {
		t.Fatal(err)
	}
	query := "INSERT INTO `user` (`" + strings.Join(wapChargeMoneyUserColumns, "`,`") + "`) VALUES(" + strings.TrimRight(strings.Repeat("?,", 66), ",") + ")"
	for _, row := range data.Tables[0].Rows {
		values := make([]any, 66)
		for i, cell := range row[:66] {
			switch cell.Kind {
			case "System.DBNull":
				values[i] = nil
			case "System.String":
				if !slices.Equal(legacy.TextFromString(cell.Text.String()), cell.Text) {
					t.Fatal("money baseline text is not lossless through original MySQL utf8mb4 mapping", wapChargeMoneyUserColumns[i])
				}
				values[i] = cell.Text.String()
			case "System.Int16", "System.Int32", "System.Int64":
				value, err := strconv.ParseInt(cell.Number, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				values[i] = value
			case "System.DateTime":
				values[i] = userVisitOriginalDate(t, cell)
			case "System.Decimal":
				if i != 61 || !wapChargeMoneyDecimalLiteral.MatchString(cell.Number) {
					t.Fatal("money baseline has unsupported exact Decimal column/domain")
				}
				values[i] = cell.Number
			default:
				t.Fatal("money original baseline cell CLR type unsupported", cell.Kind)
			}
		}
		if _, err := conn.ExecContext(context.Background(), query, values...); err != nil {
			t.Fatal("money full 66-column original synthetic baseline insert failed", err)
		}
	}
}

func wapChargeMoneyVerifyOriginal(t *testing.T, db *sql.DB, expected counterSQLDataset) {
	t.Helper()
	wapChargeMoneyValidateDataset(t, expected)
	rows, err := db.Query("SELECT `" + strings.Join(wapChargeMoneyUserColumns, "`,`") + "` FROM `user` ORDER BY `userid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, wapChargeMoneyUserColumns) {
		t.Fatal("money native complete user projection changed", err)
	}
	for _, want := range expected.Tables[0].Rows {
		if !rows.Next() {
			t.Fatal("money native writer lost an original row", rows.Err())
		}
		values := make([]sql.NullString, 66)
		dest := make([]any, 66)
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		for i, got := range values {
			cell := want[i]
			if got.Valid != (cell.Kind != "System.DBNull") {
				t.Fatal("money native NULL differs from full original snapshot", wapChargeMoneyUserColumns[i])
			}
			if !got.Valid {
				continue
			}
			match := false
			switch cell.Kind {
			case "System.String":
				match = slices.Equal(legacy.TextFromString(got.String), cell.Text)
			case "System.Int16", "System.Int32", "System.Int64":
				match = got.String == cell.Number
			case "System.DateTime":
				date, err := time.Parse("2006-01-02 15:04:05.999999999", strings.ReplaceAll(got.String, "T", " "))
				match = err == nil && (date.Unix()+62135596800)*10000000+int64(date.Nanosecond()/100) == cell.Ticks
			case "System.Decimal":
				gotValue, gotOK := new(big.Rat).SetString(got.String)
				wantValue, wantOK := new(big.Rat).SetString(cell.Number)
				match = gotOK && wantOK && wapChargeMoneyDecimalLiteral.MatchString(got.String) && gotValue.Cmp(wantValue) == 0
			default:
				t.Fatal("money native original comparison CLR type unsupported", cell.Kind)
			}
			if !match {
				t.Fatalf("money native complete original column %s differs: got %q original %+v", wapChargeMoneyUserColumns[i], got.String, cell)
			}
		}
		for i, column := range wapChargeMoneyUserTextColumns {
			if values[column].Valid && vcountVisitWriteUTF16Wire(legacy.TextFromString(values[column].String)) != want[66+i].Hex {
				t.Fatal("money native independent full UTF16 wire differs", wapChargeMoneyUserColumns[column])
			}
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("money native writer produced extra original rows", rows.Err())
	}
}

func wapChargeMoneyDDL(t *testing.T, db *sql.DB) string {
	t.Helper()
	var name, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `user`").Scan(&name, &ddl); err != nil || name != "user" || !userVisitWriteDDLProven(ddl) {
		t.Fatal("money actual complete user DDL witness failed", err)
	}
	return ddl
}

func wapChargeMoneyDatasetBytes(t *testing.T, data counterSQLDataset) []byte {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type wapChargeMoneyOriginalCase struct {
	ID, Group      string
	LogicalSQL     legacy.Text `json:"logical_sql_utf16"`
	LogicalSQLKind string      `json:"logical_sql_kind"`
	Input          struct {
		Money    *int64
		Price    legacy.Text `json:"raw_price_utf16"`
		SiteID   legacy.Text `json:"raw_siteid_utf16"`
		UserID   legacy.Text `json:"raw_userid_utf16"`
		SeedKind string      `json:"seed_kind"`
		Empty    bool
	}
	Before, After counterSQLDataset
	Affected      *int32
	ReturnCLRType string `json:"return_clr_type"`
	Exception     *struct {
		Type      string
		SQLNumber *int `json:"sql_number"`
	}
}

var wapChargeMoneyAdmissionShape = regexp.MustCompile(`(?i)^[ \t\r\n]*update[ \t\r\n]+(?:user|\[user\])[ \t\r\n]+set[ \t\r\n]+(?:money|\[money\])[ \t\r\n]*=[ \t\r\n]*(?:money|\[money\])(?:[ \t\r\n]*-[ \t\r\n]*([+-]?[ \t\r\n]*[0-9]+))?(?:[ \t\r\n]+where[ \t\r\n]+(?:siteid|\[siteid\])[ \t\r\n]*=[ \t\r\n]*([+-]?[ \t\r\n]*[0-9]+)[ \t\r\n]+and[ \t\r\n]+(?:userid|\[userid\])[ \t\r\n]*=[ \t\r\n]*([+-]?[ \t\r\n]*[0-9]+))?[ \t\r\n]*$`)

// Admission is an independent frozen evidence domain, not plan success. A
// production parser regression must fail the replay rather than become pending.
func wapChargeMoneyOriginalAdmitted(source legacy.Text) bool {
	clean := make(legacy.Text, 0, len(source))
	comment := false
	for i := 0; i < len(source); i++ {
		if source[i] == '-' && i+1 < len(source) && source[i+1] == '-' {
			comment = true
			i += 2
			for i < len(source) && source[i] != '\r' && source[i] != '\n' {
				i++
			}
			if i == len(source) {
				break
			}
		}
		if source[i] > 127 || source[i] == '\'' {
			return false
		}
		if source[i] == 0 {
			clean = append(clean, ' ')
		} else {
			clean = append(clean, source[i])
		}
	}
	matched := wapChargeMoneyAdmissionShape.FindStringSubmatch(clean.String())
	if matched == nil || matched[1] == "" && !comment || matched[2] == "" && !comment {
		return false
	}
	for _, value := range matched[1:] {
		if value == "" {
			continue
		}
		value = strings.Map(func(unit rune) rune {
			if strings.ContainsRune(" \t\r\n", unit) {
				return -1
			}
			return unit
		}, value)
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return false
		}
	}
	return true
}

func readWAPChargeMoneyOriginalCases(t *testing.T) []wapChargeMoneyOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_charge_money.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "0CFFC7EE984DEA0503D01889934C8D05C3AD59B587973DC311B911C95E235FD2" {
		t.Fatal("frozen original money UPDATE fixture signature changed")
	}
	var fixture struct {
		BackupSHA256             string            `json:"backup_sha256"`
		ClassSHA256              string            `json:"class_sha256"`
		Cleanup                  string            `json:"cleanup"`
		TemporaryColumnCount     int               `json:"temporary_column_count"`
		IndependentTextWireCount int               `json:"independent_text_wire_count"`
		TemporarySelectTemplate  legacy.Text       `json:"temporary_select_template_utf16"`
		SourceBefore             json.RawMessage   `json:"source_before"`
		SourceAfter              json.RawMessage   `json:"source_after"`
		SchemaBefore             json.RawMessage   `json:"schema_before"`
		SchemaAfter              json.RawMessage   `json:"schema_after"`
		DDLBefore                json.RawMessage   `json:"ddl_before"`
		DDLAfter                 json.RawMessage   `json:"ddl_after"`
		LiteralProbes            []json.RawMessage `json:"literal_probes"`
		ExpressionProbes         []json.RawMessage `json:"expression_probes"`
		Cases                    []wapChargeMoneyOriginalCase
		Identity                 struct {
			Database struct {
				Database, Collation string
				Compatibility       int
				ReadOnly            bool `json:"read_only"`
			}
		}
		QueryAudit struct {
			DefaultTimeout      int    `json:"default_timeout"`
			ExplicitTransaction bool   `json:"explicit_transaction"`
			ILSHA256            string `json:"il_sha256"`
			Method              string
			ReturnType          string `json:"return_type"`
		} `json:"query_audit"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal("invalid frozen original money UPDATE corpus", err)
	}
	if len(fixture.Cases) != 360 || len(fixture.LiteralProbes) != 19 || len(fixture.ExpressionProbes) != 60 || fixture.TemporaryColumnCount != 66 || fixture.IndependentTextWireCount != 39 || fixture.BackupSHA256 != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" || fixture.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Cleanup != "explicit DROP before source postflight" {
		t.Fatal("money original provider/backup/corpus/scope witness changed")
	}
	if fixture.Identity.Database.Database != "kelin_legacy_source" || fixture.Identity.Database.Collation != "Chinese_PRC_CI_AS" || fixture.Identity.Database.Compatibility != 80 || !fixture.Identity.Database.ReadOnly {
		t.Fatal("money original saved provider is not witnessed read-only SQL compatibility80 source")
	}
	if fixture.QueryAudit.DefaultTimeout != 30 || fixture.QueryAudit.ExplicitTransaction || fixture.QueryAudit.ILSHA256 != "3492BAF6868A7C96D3D0FE9F810B1E5770347CD568449E4F75CAFC65D8F3DD56" || fixture.QueryAudit.Method != "System.Int32 KeLin.ClassManager.ExUtility.DbHelperSQL::ExecuteQuery(System.String,System.String)" || fixture.QueryAudit.ReturnType != "System.Int32" {
		t.Fatal("money original ExecuteQuery IL/provider/default-timeout/no-transaction audit changed")
	}
	for _, pair := range [][2]json.RawMessage{{fixture.SourceBefore, fixture.SourceAfter}, {fixture.SchemaBefore, fixture.SchemaAfter}, {fixture.DDLBefore, fixture.DDLAfter}} {
		if len(pair[0]) == 0 || !slices.Equal(pair[0], pair[1]) {
			t.Fatal("money oracle did not preserve full source four-table rows/schema/DDL")
		}
	}
	projection := make([]string, 0, 105)
	for _, column := range wapChargeMoneyUserColumns {
		projection = append(projection, "["+column+"]")
	}
	for _, column := range wapChargeMoneyUserTextColumns {
		name := wapChargeMoneyUserColumns[column]
		expression := "[" + name + "]"
		if slices.Contains([]int{18, 19, 29, 30, 32, 40, 41, 42, 44, 52, 53, 54, 60}, column) {
			expression = "CONVERT(nvarchar(max)," + expression + ")"
		}
		projection = append(projection, "CONVERT(varbinary(max),"+expression+") AS ["+name+"_wire]")
	}
	if !slices.Equal(fixture.TemporarySelectTemplate, legacy.TextFromString("SELECT "+strings.Join(projection, ",")+" FROM {table} ORDER BY userid")) {
		t.Fatal("money exact full original SELECT projection/independent ntext UTF16 witness changed")
	}
	seen := make(map[string]bool)
	for _, c := range fixture.Cases {
		if c.ID == "" || seen[c.ID] || c.LogicalSQLKind != "template-not-captured-SQL" {
			t.Fatal("money original case identity/template provenance changed", c.ID)
		}
		seen[c.ID] = true
		expectedSource := append(legacy.TextFromString("update {table} set money=money-"), c.Input.Price...)
		expectedSource = append(expectedSource, legacy.TextFromString(" where siteid=")...)
		expectedSource = append(expectedSource, c.Input.SiteID...)
		if c.Input.UserID == nil {
			if c.Group != "diagnostic-multirow-not-original-admission" {
				t.Fatal("money original caller template unexpectedly removed userid predicate", c.ID)
			}
		} else {
			expectedSource = append(expectedSource, legacy.TextFromString(" and userid=")...)
			expectedSource = append(expectedSource, c.Input.UserID...)
		}
		if c.Group == "diagnostic-NUL-word-boundary-not-original-admission" {
			switch c.ID {
			case "nul-word-356":
				expectedSource = expectedSource.Replace("update", "up\x00date")
			case "nul-word-357":
				expectedSource = expectedSource.Replace("set money=", "set mo\x00ney=")
			case "nul-word-358":
				expectedSource = expectedSource.Replace("where siteid=", "where si\x00teid=")
			case "nul-word-359":
				expectedSource = append(expectedSource, legacy.TextFromString("\x00AND siteid=1000")...)
			default:
				t.Fatal("money original diagnostic NUL-word profile changed", c.ID)
			}
		}
		if !slices.Equal(c.LogicalSQL, expectedSource) {
			t.Fatal("money original raw concatenation/template changed", c.ID)
		}
		wapChargeMoneyValidateDataset(t, c.Before)
		wapChargeMoneyValidateDataset(t, c.After)
		if !slices.Contains([]string{"standard", "last-min", "last-max"}, c.Input.SeedKind) || c.Input.Empty != (len(c.Before.Tables[0].Rows) == 0) {
			t.Fatal("money original keeper synthetic baseline profile changed", c.ID)
		}
		if c.Exception != nil {
			if c.Affected != nil || c.Exception.Type != "System.Data.SqlClient.SqlException" || c.Exception.SQLNumber == nil || !slices.Equal(wapChargeMoneyDatasetBytes(t, c.Before), wapChargeMoneyDatasetBytes(t, c.After)) {
				t.Fatal("money original failing statement/provider/full-row atomicity changed", c.ID)
			}
		} else if c.Affected == nil || c.ReturnCLRType != "System.Int32" {
			t.Fatal("money original boxed matched count witness missing", c.ID)
		}
	}
	return fixture.Cases
}

func TestWAPNativeChargeMoneyFrozenOriginalEvidence(t *testing.T) {
	admitted, pending := []string{}, []string{}
	originalErrors, unchangedMatches := 0, 0
	for _, c := range readWAPChargeMoneyOriginalCases(t) {
		source := c.LogicalSQL.Replace("{table}", "[user]")
		native := wapChargeMoneyOriginalAdmitted(source)
		plan, err := planWAPVisitWrite(source)
		if native {
			admitted = append(admitted, c.ID)
			if err != nil || plan.table != "user" || !plan.chargeMoney {
				t.Fatal("controlled production parser refused independently admitted original money shape", c.ID, err)
			}
			if c.Exception != nil {
				originalErrors++
			} else if *c.Affected > 0 && slices.Equal(wapChargeMoneyDatasetBytes(t, c.Before), wapChargeMoneyDatasetBytes(t, c.After)) {
				unchangedMatches++
			}
		} else {
			pending = append(pending, c.ID)
			if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("controlled production parser enlarged independently pending original money domain", c.ID, err)
			}
		}
	}
	admittedHash, pendingHash := fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(admitted, "\n")))), fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(pending, "\n"))))
	if len(admitted) != 229 || len(pending) != 131 || admittedHash != "A8DFD1A78CB025747B01A41F6DC67B6E0F2498917BF429E5773B849C051F9511" || pendingHash != "EA507E5B6AEF6C40C4C052077694DBB9657C23AB40B5ACB59579AA2C71C55D5A" {
		t.Fatal("money independent frozen admission/pending count or exact case-ID set changed", len(admitted), len(pending), admittedHash, pendingHash)
	}
	if originalErrors != 17 || unchangedMatches != 110 {
		t.Fatal("money independently admitted original provider-error/unchanged-matched coverage changed", originalErrors, unchangedMatches)
	}
	t.Logf("360 frozen original money UPDATE cases: independent admission=%d pending=%d; admitted IDs SHA256=%s pending IDs SHA256=%s; %d admitted original errors/%d unchanged-positive matched cases; full66/39 UTF16 wires, civil dates, exact Decimal, original errors and complete source four-table witnesses; parser admission only, no database execution", len(admitted), len(pending), admittedHash, pendingHash, originalErrors, unchangedMatches)
}

func TestMySQLWAPChargeMoneyOriginalIsolatedReplay(t *testing.T) {
	cases := readWAPChargeMoneyOriginalCases(t)
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newWAPChargeMoneyIsolation(t)
			conn := s.acquire(t)
			if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			var actualMode string
			if err := conn.QueryRowContext(context.Background(), "SELECT @@session.sql_mode").Scan(&actualMode); err != nil {
				t.Fatal(err)
			}
			wantModes, gotModes := strings.Split(mode, ","), strings.Split(actualMode, ",")
			slices.Sort(wantModes)
			slices.Sort(gotModes)
			if !slices.Equal(wantModes, gotModes) {
				t.Fatal("money native fixture did not use exact strict SQL mode", mode, actualMode)
			}
			conn.Close()
			bll := wapChargeMoneySavedUserBLL(t, s.db)
			admitted, pending, unchangedMatches, originalErrors := 0, 0, 0, 0
			for _, c := range cases {
				t.Run(c.ID, func(t *testing.T) {
					wapChargeMoneySeedOriginal(t, s, c.Before)
					wapChargeMoneyVerifyOriginal(t, s.db, c.Before)
					before := userVisitWriteSnapshotAll(t, s.db)
					beforeDDL := wapChargeMoneyDDL(t, s.db)
					source := c.LogicalSQL.Replace("{table}", "[user]")
					expected := c.After
					count, err := bll.UpdateSQL(context.Background(), source)
					native := wapChargeMoneyOriginalAdmitted(source)
					if !native {
						pending++
						if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
							t.Fatal("money unproved literal/expression/batch domain became business success or provider error", count, err)
						}
						expected = c.Before
					} else {
						admitted++
						if c.Exception != nil {
							originalErrors++
							var sqlError interface {
								error
								SQLNumber() int
								CLRType() string
							}
							if count != 0 || !errors.As(err, &sqlError) || sqlError.SQLNumber() != *c.Exception.SQLNumber || sqlError.CLRType() != c.Exception.Type {
								t.Fatal("money original provider exception differs from native saved BLL", count, err, c.Exception)
							}
						} else {
							if err != nil || count != int64(*c.Affected) {
								t.Fatal("money native saved BLL differs from original matched count", count, err, c.Affected)
							}
							if count > 0 && slices.Equal(wapChargeMoneyDatasetBytes(t, c.Before), wapChargeMoneyDatasetBytes(t, c.After)) {
								unchangedMatches++
							}
						}
					}
					if !native || c.Exception != nil {
						if !slices.Equal(before, userVisitWriteSnapshotAll(t, s.db)) {
							t.Fatal("money failed/pending statement changed complete user rows/dates")
						}
					}
					if wapChargeMoneyDDL(t, s.db) != beforeDDL {
						t.Fatal("money native command changed complete user DDL/identity counter")
					}
					wapChargeMoneyVerifyOriginal(t, s.db, expected)
				})
			}
			if admitted != 229 || pending != 131 || unchangedMatches != 110 || originalErrors != 17 {
				t.Fatal("money full corpus/matched-unchanged handshake/original error coverage absent", admitted, pending, unchangedMatches, originalErrors)
			}
			t.Logf("360 original cases: %d admitted/%d explicit pending; %d native unchanged-positive matched rows prove actual CLIENT_FOUND_ROWS and %d original provider errors; full 66 fields/39 independent UTF16 wires/civil dates/exact Decimal and DDL; original four persistent tables checked unchanged after protected owned DROP and absence check", admitted, pending, unchangedMatches, originalErrors)
		})
	}
}
