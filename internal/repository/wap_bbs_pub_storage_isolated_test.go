// Opt-in, independently owned MySQL acceptance for the saved pub candidate.
package repository

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const pubOwnedScope = "pub-candidate-storage-only"
const pubOwnedUUID = "9389647c-d2a4-11f1-92c6-e43a6e12ac2d"
const pubOwnedIdentitySQL = "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid,@@port,@@session.sql_mode,@@session.autocommit,@@session.time_zone,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,CURRENT_ROLE(),@@session.information_schema_stats_expiry,@@session.auto_increment_increment,@@session.auto_increment_offset"
const pubOwnedColumnsSQL = "SELECT COLUMN_NAME,ORDINAL_POSITION,COLUMN_DEFAULT,IS_NULLABLE,DATA_TYPE,CHARACTER_MAXIMUM_LENGTH,CHARACTER_OCTET_LENGTH,NUMERIC_PRECISION,NUMERIC_SCALE,DATETIME_PRECISION,CHARACTER_SET_NAME,COLLATION_NAME,COLUMN_TYPE,COLUMN_KEY,EXTRA,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY ORDINAL_POSITION"
const pubOwnedAllocatorSQL = "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME=? AND TABLE_TYPE='BASE TABLE'"
const pubOwnedRawSQL = "SELECT `id`,`book_pub`,HEX(CAST(`book_pub` AS BINARY)) AS `_pub_bytes`,OCTET_LENGTH(`book_pub`) AS `_pub_octets`,CHAR_LENGTH(`book_pub`) AS `_pub_characters` FROM `wap_bbs` ORDER BY `id`"

var pubOwnedName = regexp.MustCompile(`^kelin_bbs_pub_mysql_[a-f0-9]{32}$`)
var pubOwnedNonce = regexp.MustCompile(`^[a-f0-9]{32}$`)
var pubOwnedAllocator = regexp.MustCompile(`\bAUTO_INCREMENT=([0-9]+)\b`)
var pubOwnedRedundantCharset = regexp.MustCompile("(?m)^(  `[A-Za-z_][A-Za-z0-9_]*` (?:varchar\\([0-9]+\\)|longtext)) CHARACTER SET utf8mb4 (COLLATE utf8mb4_bin(?:[ ,].*)?)$")

type pubOwnedManifest struct {
	Version           int      `json:"version"`
	Scope             string   `json:"scope"`
	Nonce             string   `json:"nonce"`
	ApprovalReference string   `json:"approval_reference"`
	Config            string   `json:"config"`
	BundleSHA256      string   `json:"bundle_sha256"`
	Sequence          string   `json:"sequence"`
	SequenceSHA256    string   `json:"sequence_sha256"`
	Output            string   `json:"output"`
	Modes             []string `json:"modes"`
}

func pubOwnedHash(raw []byte) string { return fmt.Sprintf("%X", sha256.Sum256(raw)) }
func pubOwnedPinnedRead(path, want string) ([]byte, error) {
	if !filepath.IsAbs(path) || len(want) != 64 {
		return nil, errors.New("absolute input path/hash required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if pubOwnedHash(raw) != want {
		return nil, fmt.Errorf("immutable input differs: %s", path)
	}
	return raw, nil
}
func pubOwnedSave(dir, leaf string, v any) error {
	if filepath.Base(leaf) != leaf {
		return errors.New("evidence filename escaped owner directory")
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, leaf), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(append(raw, '\n'))
	return errors.Join(writeErr, f.Close())
}
func pubOwnedErr(err error) any {
	if err == nil {
		return nil
	}
	out := map[string]any{"go_type": fmt.Sprintf("%T", err), "message": err.Error()}
	var my *mysql.MySQLError
	if errors.As(err, &my) {
		out["mysql_number"] = my.Number
		out["sqlstate"] = string(my.SQLState[:])
	}
	var inv *sql80resources.InvocationError
	if errors.As(err, &inv) {
		out["scalar_stage"] = inv.Stage
	}
	return out
}
func pubOwnedText(v any) string {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}
func pubOwnedCopy(v driver.Value) any {
	if b, ok := v.([]byte); ok {
		return map[string]any{"driver_bytes": slices.Clone(b), "utf8_valid": utf8.Valid(b)}
	}
	return v
}

type pubOwnedRule struct {
	Kind string
	Exec bool
}
type pubOwnedTrace struct {
	SQL              string              `json:"sql"`
	Kind             string              `json:"kind"`
	Args             []driver.NamedValue `json:"args"`
	Prepared         bool                `json:"prepared"`
	Executed         bool                `json:"executed"`
	Deadline         bool                `json:"deadline"`
	RemainingSeconds float64             `json:"remaining_seconds"`
	Columns          []map[string]any    `json:"columns,omitempty"`
	Rows             [][]any             `json:"rows,omitempty"`
	Error            any                 `json:"error"`
	CloseError       any                 `json:"close_error"`
	EOF              bool                `json:"eof"`
}
type pubOwnedGuard struct {
	Catalog, Mode    string
	Session          uint64
	Rules            map[string]pubOwnedRule
	Traces           []*pubOwnedTrace
	Identities       [][]string
	MetadataCatalogs map[string]bool
}

func (g *pubOwnedGuard) args(q string, a []driver.NamedValue, exec bool) error {
	rule, ok := g.Rules[q]
	if !ok || rule.Exec != exec {
		return errors.New("execution outside exact query/exec allowlist")
	}
	if q == pubOwnedColumnsSQL || q == pubOwnedAllocatorSQL {
		if len(a) != 2 || !g.MetadataCatalogs[pubOwnedText(a[0].Value)] || (pubOwnedText(a[1].Value) != "class" && pubOwnedText(a[1].Value) != "wap_bbs") {
			return errors.New("metadata schema/table parameters outside exact source or owned pair")
		}
	}
	return nil
}
func (g *pubOwnedGuard) check(ctx context.Context, c driver.Conn, q string, exec bool) error {
	if g.Catalog != "kelin" && !pubOwnedName.MatchString(g.Catalog) {
		return errors.New("owner catalog outside exact pub scope")
	}
	if q != "" {
		r, ok := g.Rules[q]
		if !ok || r.Exec != exec {
			return errors.New("SQL outside exact read/owned-write allowlist")
		}
	}
	reader, ok := c.(driver.QueryerContext)
	if !ok {
		return errors.New("identity query interface unavailable")
	}
	rows, err := reader.QueryContext(ctx, pubOwnedIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]driver.Value, 15)
	if err = rows.Next(values); err != nil {
		return err
	}
	texts := make([]string, 15)
	for i, x := range values {
		texts[i] = pubOwnedText(x)
	}
	id, err := strconv.ParseUint(texts[0], 10, 64)
	mode := strings.Split(texts[5], ",")
	wantMode := strings.Split(g.Mode, ",")
	sort.Strings(mode)
	sort.Strings(wantMode)
	if err != nil || id == 0 || (g.Session != 0 && id != g.Session) || texts[1] != g.Catalog || texts[2] != "root@localhost" || texts[3] != pubOwnedUUID || texts[4] != "13306" || !slices.Equal(mode, wantMode) || texts[6] != "1" || texts[7] != "+00:00" || texts[8] != "utf8mb4" || texts[9] != "utf8mb4" || texts[10] != "utf8mb4" || texts[11] != "NONE" || texts[12] != "0" || texts[13] != "1" || texts[14] != "1" {
		return errors.New("session/catalog/principal/UUID/port/mode/autocommit/timezone/charset/role/stats-expiry pin changed")
	}
	if err = rows.Next(make([]driver.Value, 15)); err != io.EOF {
		return errors.New("ambiguous identity result")
	}
	if err = rows.Close(); err != nil {
		return err
	}
	g.Session = id
	g.Identities = append(g.Identities, texts)
	return nil
}
func (g *pubOwnedGuard) record(ctx context.Context, q string, a []driver.NamedValue, prepared bool) *pubOwnedTrace {
	copied := make([]driver.NamedValue, len(a))
	copy(copied, a)
	for i := range copied {
		if b, ok := copied[i].Value.([]byte); ok {
			copied[i].Value = slices.Clone(b)
		}
	}
	r := &pubOwnedTrace{SQL: q, Kind: g.Rules[q].Kind, Args: copied, Prepared: prepared}
	if end, ok := ctx.Deadline(); ok {
		r.Deadline = true
		r.RemainingSeconds = time.Until(end).Seconds()
	}
	g.Traces = append(g.Traces, r)
	return r
}

type pubOwnedConnector struct {
	Inner     driver.Connector
	Guard     *pubOwnedGuard
	Attempted atomic.Bool
}

func (c *pubOwnedConnector) Driver() driver.Driver { return c.Inner.Driver() }
func (c *pubOwnedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if !c.Attempted.CompareAndSwap(false, true) {
		return nil, errors.New("pub owned connection lost; reconnect forbidden before handshake")
	}
	actual, err := c.Inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if _, ok := actual.(driver.QueryerContext); !ok {
		actual.Close()
		return nil, errors.New("real MySQL QueryerContext unavailable")
	}
	if _, ok := actual.(driver.ExecerContext); !ok {
		actual.Close()
		return nil, errors.New("real MySQL ExecerContext unavailable")
	}
	if _, ok := actual.(driver.ConnPrepareContext); !ok {
		actual.Close()
		return nil, errors.New("real MySQL ConnPrepareContext unavailable")
	}
	if err = c.Guard.check(ctx, actual, "", false); err != nil {
		actual.Close()
		return nil, err
	}
	return &pubOwnedConn{Conn: actual, Guard: c.Guard}, nil
}

type pubOwnedConn struct {
	driver.Conn
	Guard *pubOwnedGuard
}

func (c *pubOwnedConn) Begin() (driver.Tx, error) {
	return nil, errors.New("owned acceptance forbids transactions")
}
func (c *pubOwnedConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}
func (c *pubOwnedConn) CheckNamedValue(v *driver.NamedValue) error {
	if x, ok := c.Conn.(driver.NamedValueChecker); ok {
		return x.CheckNamedValue(v)
	}
	return driver.ErrSkip
}
func (c *pubOwnedConn) ResetSession(ctx context.Context) error {
	if x, ok := c.Conn.(driver.SessionResetter); ok {
		if err := x.ResetSession(ctx); err != nil {
			return err
		}
	}
	return c.Guard.check(ctx, c.Conn, "", false)
}
func (c *pubOwnedConn) IsValid() bool {
	if x, ok := c.Conn.(driver.Validator); ok {
		return x.IsValid()
	}
	return true
}
func (c *pubOwnedConn) Ping(ctx context.Context) error { return c.Guard.check(ctx, c.Conn, "", false) }
func (c *pubOwnedConn) ExecContext(ctx context.Context, q string, a []driver.NamedValue) (driver.Result, error) {
	if err := c.Guard.args(q, a, true); err != nil {
		return nil, err
	}
	if err := c.Guard.check(ctx, c.Conn, q, true); err != nil {
		return nil, err
	}
	r := c.Guard.record(ctx, q, a, false)
	value, err := c.Conn.(driver.ExecerContext).ExecContext(ctx, q, a)
	r.Executed = !errors.Is(err, driver.ErrSkip)
	r.Error = pubOwnedErr(err)
	return value, err
}
func (c *pubOwnedConn) QueryContext(ctx context.Context, q string, a []driver.NamedValue) (driver.Rows, error) {
	if err := c.Guard.args(q, a, false); err != nil {
		return nil, err
	}
	if err := c.Guard.check(ctx, c.Conn, q, false); err != nil {
		return nil, err
	}
	r := c.Guard.record(ctx, q, a, false)
	rows, err := c.Conn.(driver.QueryerContext).QueryContext(ctx, q, a)
	return pubOwnedObserveRows(r, rows, err)
}
func (c *pubOwnedConn) Prepare(q string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), q)
}
func (c *pubOwnedConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	rule, ok := c.Guard.Rules[q]
	if !ok {
		return nil, errors.New("prepared SQL outside exact whitelist")
	}
	if err := c.Guard.check(ctx, c.Conn, q, rule.Exec); err != nil {
		return nil, err
	}
	var s driver.Stmt
	var err error
	if p, ok := c.Conn.(driver.ConnPrepareContext); ok {
		s, err = p.PrepareContext(ctx, q)
	} else {
		s, err = c.Conn.Prepare(q)
	}
	if err != nil {
		return nil, err
	}
	return &pubOwnedStmt{Stmt: s, Owner: c, SQL: q}, nil
}

type pubOwnedStmt struct {
	driver.Stmt
	Owner *pubOwnedConn
	SQL   string
}

func pubOwnedNamed(a []driver.Value) []driver.NamedValue {
	out := make([]driver.NamedValue, len(a))
	for i, x := range a {
		out[i] = driver.NamedValue{Ordinal: i + 1, Value: x}
	}
	return out
}
func (s *pubOwnedStmt) Exec(a []driver.Value) (driver.Result, error) {
	return s.ExecContext(context.Background(), pubOwnedNamed(a))
}
func (s *pubOwnedStmt) Query(a []driver.Value) (driver.Rows, error) {
	return s.QueryContext(context.Background(), pubOwnedNamed(a))
}
func (s *pubOwnedStmt) CheckNamedValue(v *driver.NamedValue) error {
	if x, ok := s.Stmt.(driver.NamedValueChecker); ok {
		return x.CheckNamedValue(v)
	}
	return driver.ErrSkip
}
func (s *pubOwnedStmt) ExecContext(ctx context.Context, a []driver.NamedValue) (driver.Result, error) {
	if err := s.Owner.Guard.args(s.SQL, a, true); err != nil {
		return nil, err
	}
	c := s.Owner
	if err := c.Guard.check(ctx, c.Conn, s.SQL, true); err != nil {
		return nil, err
	}
	x, ok := s.Stmt.(driver.StmtExecContext)
	if !ok {
		return nil, errors.New("prepared exec context unavailable")
	}
	r := c.Guard.record(ctx, s.SQL, a, true)
	value, err := x.ExecContext(ctx, a)
	r.Executed = true
	r.Error = pubOwnedErr(err)
	return value, err
}
func (s *pubOwnedStmt) QueryContext(ctx context.Context, a []driver.NamedValue) (driver.Rows, error) {
	if err := s.Owner.Guard.args(s.SQL, a, false); err != nil {
		return nil, err
	}
	c := s.Owner
	if err := c.Guard.check(ctx, c.Conn, s.SQL, false); err != nil {
		return nil, err
	}
	x, ok := s.Stmt.(driver.StmtQueryContext)
	if !ok {
		return nil, errors.New("prepared query context unavailable")
	}
	r := c.Guard.record(ctx, s.SQL, a, true)
	rows, err := x.QueryContext(ctx, a)
	return pubOwnedObserveRows(r, rows, err)
}
func pubOwnedObserveRows(r *pubOwnedTrace, rows driver.Rows, err error) (driver.Rows, error) {
	r.Executed = !errors.Is(err, driver.ErrSkip)
	r.Error = pubOwnedErr(err)
	if err != nil {
		return rows, err
	}
	if rows == nil {
		return nil, errors.New("driver returned nil successful rows")
	}
	for i, name := range rows.Columns() {
		col := map[string]any{"ordinal": i, "name": name}
		if x, ok := rows.(driver.RowsColumnTypeDatabaseTypeName); ok {
			col["database_type"] = x.ColumnTypeDatabaseTypeName(i)
		}
		if x, ok := rows.(driver.RowsColumnTypeNullable); ok {
			v, known := x.ColumnTypeNullable(i)
			col["nullable"] = v
			col["nullable_known"] = known
		}
		if x, ok := rows.(driver.RowsColumnTypeLength); ok {
			v, known := x.ColumnTypeLength(i)
			col["length"] = v
			col["length_known"] = known
		}
		r.Columns = append(r.Columns, col)
	}
	return &pubOwnedRows{Rows: rows, Trace: r}, nil
}

type pubOwnedRows struct {
	driver.Rows
	Trace *pubOwnedTrace
}

func (r *pubOwnedRows) Next(v []driver.Value) error {
	err := r.Rows.Next(v)
	if err == nil {
		row := make([]any, len(v))
		for i, x := range v {
			row[i] = pubOwnedCopy(x)
		}
		r.Trace.Rows = append(r.Trace.Rows, row)
	} else if err == io.EOF {
		r.Trace.EOF = true
	} else {
		r.Trace.Error = pubOwnedErr(err)
	}
	return err
}
func (r *pubOwnedRows) Close() error {
	err := r.Rows.Close()
	r.Trace.CloseError = pubOwnedErr(err)
	return err
}

func pubOwnedOpen(c config.MySQL, password string, g *pubOwnedGuard) (*sql.DB, error) {
	if g == nil || (g.Catalog != "kelin" && !pubOwnedName.MatchString(g.Catalog)) || (g.Mode != "STRICT_TRANS_TABLES" && g.Mode != "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES") {
		return nil, errors.New("catalog/mode not approved before real handshake")
	}
	if c.Host != "127.0.0.1" || c.Port != 13306 || c.Username != "root" || c.Database != g.Catalog || c.Charset != "utf8mb4" || c.Collation != "utf8mb4_bin" {
		return nil, errors.New("constructed managed connection scope differs")
	}
	d := database.LegacyCommandDriverConfig(c, password)
	d.Params = map[string]string{"sql_mode": "'" + g.Mode + "'", "time_zone": "'+00:00'", "autocommit": "1", "information_schema_stats_expiry": "0", "auto_increment_increment": "1", "auto_increment_offset": "1"}
	if d.Net != "tcp" || d.Addr != "127.0.0.1:13306" || d.ParseTime || d.MultiStatements || d.InterpolateParams || !d.ClientFoundRows || d.ReadTimeout != 0 || d.WriteTimeout != 0 {
		return nil, errors.New("driver capability differs")
	}
	inner, err := mysql.NewConnector(d)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(&pubOwnedConnector{Inner: inner, Guard: g})
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	if err = db.PingContext(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

type pubOwnedTable struct {
	Name, Key, DDL, Insert string
	Names                  []string
	Columns                [][]sql.NullString
}
type pubOwnedTableState struct {
	DDL, Allocator, EffectiveAllocator  string
	AllocatorPresent, AllocatorDeclared bool
	MetadataAllocator                   sql.NullString
	Names                               []string
	Columns, Rows                       [][]sql.NullString
}
type pubOwnedState map[string]pubOwnedTableState

func pubOwnedScanRows(db *sql.DB, q string, a ...any) (names []string, values [][]sql.NullString, err error) {
	rows, err := db.QueryContext(context.Background(), q, a...)
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	names, err = rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return nil, nil, err
		}
		values = append(values, cells)
	}
	return names, values, rows.Err()
}
func pubOwnedSourceRules() map[string]pubOwnedRule {
	r := map[string]pubOwnedRule{pubOwnedColumnsSQL: {Kind: "metadata"}, pubOwnedAllocatorSQL: {Kind: "metadata"}}
	for _, name := range []string{"class", "wap_bbs"} {
		key := "id"
		if name == "class" {
			key = "classid"
		}
		r["SHOW CREATE TABLE `"+name+"`"] = pubOwnedRule{Kind: "metadata"}
		r["SELECT * FROM `"+name+"` ORDER BY `"+key+"`"] = pubOwnedRule{Kind: "source-witness"}
	}
	return r
}
func pubOwnedReadTable(db *sql.DB, catalog, name, key string) (pubOwnedTableState, error) {
	return pubOwnedReadTableQualified(db, catalog, name, key, false)
}
func pubOwnedReadTableQualified(db *sql.DB, catalog, name, key string, qualified bool) (pubOwnedTableState, error) {
	var s pubOwnedTableState
	if (catalog != "kelin" && !pubOwnedName.MatchString(catalog)) || (name != "class" && name != "wap_bbs") || (name == "class" && key != "classid") || (name == "wap_bbs" && key != "id") {
		return s, errors.New("complete table read outside finite source/owned pair")
	}
	ref := "`" + name + "`"
	if qualified {
		ref = "`" + catalog + "`." + ref
	}
	var actualName string
	if err := db.QueryRow("SHOW CREATE TABLE "+ref).Scan(&actualName, &s.DDL); err != nil {
		return s, err
	}
	if actualName != name || !strings.HasPrefix(s.DDL, "CREATE TABLE `"+name+"` (") {
		return s, errors.New("ordinary full DDL unavailable")
	}
	if err := db.QueryRow(pubOwnedAllocatorSQL, catalog, name).Scan(&s.MetadataAllocator); err != nil {
		return s, err
	}
	_, cols, err := pubOwnedScanRows(db, pubOwnedColumnsSQL, catalog, name)
	if err != nil {
		return s, err
	}
	s.Columns = cols
	if err := pubOwnedObserveAllocator(&s, key); err != nil {
		return s, err
	}
	s.Names, s.Rows, err = pubOwnedScanRows(db, "SELECT * FROM "+ref+" ORDER BY `"+key+"`")
	return s, err
}
func pubOwnedObserveAllocator(s *pubOwnedTableState, key string) error {
	matches := pubOwnedAllocator.FindAllStringSubmatch(s.DDL, -1)
	if len(matches) > 1 {
		return errors.New("ambiguous live SHOW allocator")
	}
	s.AllocatorPresent, s.Allocator = len(matches) == 1, ""
	if s.AllocatorPresent {
		s.Allocator = matches[0][1]
	}
	autoColumns := 0
	for _, col := range s.Columns {
		if len(col) != 16 {
			return errors.New("complete metadata width differs")
		}
		if strings.Contains(col[14].String, "auto_increment") {
			autoColumns++
			if col[0].String != key || col[4].String != "bigint" || col[12].String != "bigint" || (col[13].String != "PRI" && col[13].String != "UNI") {
				return errors.New("allocator is not the declared unique signed key")
			}
		}
	}
	if autoColumns != 1 {
		return errors.New("fixture must retain exactly one declared key allocator")
	}
	s.AllocatorDeclared = true
	s.EffectiveAllocator = s.Allocator
	if !s.AllocatorPresent {
		s.EffectiveAllocator = "1"
	}
	next, err := strconv.ParseInt(s.EffectiveAllocator, 10, 64)
	if err != nil || next <= 0 || strconv.FormatInt(next, 10) != s.EffectiveAllocator {
		return errors.New("live allocator outside positive canonical signed-key domain")
	}
	// Retain raw I_S cache observations as evidence, never as allocator authority.
	return nil
}
func pubOwnedReadState(db *sql.DB, catalog string) (pubOwnedState, error) {
	out := pubOwnedState{}
	for _, name := range []string{"class", "wap_bbs"} {
		key := "id"
		if name == "class" {
			key = "classid"
		}
		s, err := pubOwnedReadTable(db, catalog, name, key)
		if err != nil {
			return nil, err
		}
		out[name] = s
	}
	return out, nil
}
func pubOwnedDDLShape(s string) string { return pubOwnedRedundantCharset.ReplaceAllString(s, "$1 $2") }
func pubOwnedTables(state pubOwnedState) ([]pubOwnedTable, error) {
	var out []pubOwnedTable
	for _, name := range []string{"class", "wap_bbs"} {
		s := state[name]
		expected := 33
		key := "id"
		if name == "class" {
			expected = 29
			key = "classid"
		}
		if len(s.Names) != expected || len(s.Columns) != expected {
			return nil, errors.New("complete original physical column count differs")
		}
		t := pubOwnedTable{Name: name, Key: key, DDL: s.DDL, Columns: s.Columns, Names: slices.Clone(s.Names)}
		var quoted, marks []string
		for i, n := range t.Names {
			if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(n) || len(t.Columns[i]) != 16 || t.Columns[i][0].String != n {
				return nil, errors.New("complete column order/metadata differs")
			}
			quoted = append(quoted, "`"+n+"`")
			marks = append(marks, "?")
		}
		t.Insert = "INSERT INTO `" + name + "` (" + strings.Join(quoted, ",") + ") VALUES (" + strings.Join(marks, ",") + ")"
		out = append(out, t)
	}
	return out, nil
}

func pubOwnedCloneTableState(s pubOwnedTableState) pubOwnedTableState {
	s.Names = slices.Clone(s.Names)
	cloneRows := func(rows [][]sql.NullString) [][]sql.NullString {
		if rows == nil {
			return nil
		}
		out := make([][]sql.NullString, len(rows))
		for i, row := range rows {
			out[i] = slices.Clone(row)
		}
		return out
	}
	s.Columns, s.Rows = cloneRows(s.Columns), cloneRows(s.Rows)
	return s
}
func pubOwnedSameTable(a, b pubOwnedTableState) bool {
	a.DDL, b.DDL = pubOwnedDDLShape(a.DDL), pubOwnedDDLShape(b.DDL)
	a.MetadataAllocator, b.MetadataAllocator = sql.NullString{}, sql.NullString{}
	return reflect.DeepEqual(a, b)
}
func pubOwnedSameState(a, b pubOwnedState) bool {
	if len(a) != len(b) {
		return false
	}
	for name, before := range a {
		after, ok := b[name]
		if !ok || !pubOwnedSameTable(before, after) {
			return false
		}
	}
	return true
}
func pubOwnedExpectedStoredCell(name string, col []sql.NullString, value any) (sql.NullString, error) {
	var out sql.NullString
	if len(col) != 16 || col[0].String != name || !col[4].Valid || !col[12].Valid || col[15].String != "" {
		return out, bbsListPending("independent owned physical column mapping")
	}
	if value == nil {
		if col[3].String != "YES" {
			return out, bbsListPending("independent owned nonnullable seed")
		}
		return out, nil
	}
	out.Valid = true
	switch col[4].String {
	case "bigint", "int", "smallint":
		if col[12].String != col[4].String {
			return sql.NullString{}, bbsListPending("independent owned unsigned or display-width integer")
		}
		n, ok := value.(int64)
		if !ok || (col[4].String == "int" && (n < math.MinInt32 || n > math.MaxInt32)) || (col[4].String == "smallint" && (n < math.MinInt16 || n > math.MaxInt16)) {
			return sql.NullString{}, bbsListPending("independent owned signed integer range")
		}
		out.String = strconv.FormatInt(n, 10)
	case "varchar", "longtext":
		text, ok := value.(string)
		if !ok || !utf8.ValidString(text) || col[10].String != "utf8mb4" || col[11].String != "utf8mb4_bin" {
			return sql.NullString{}, bbsListPending("independent owned UTF8 character mapping")
		}
		if col[4].String == "varchar" {
			limit, err := strconv.ParseInt(col[5].String, 10, 64)
			if err != nil || limit <= 0 || col[12].String != fmt.Sprintf("varchar(%d)", limit) || int64(utf8.RuneCountInString(text)) > limit {
				return sql.NullString{}, bbsListPending("independent owned varchar width")
			}
		} else if col[12].String != "longtext" {
			return sql.NullString{}, bbsListPending("independent owned longtext shape")
		}
		out.String = text
	case "datetime":
		text, ok := value.(string)
		precision, err := strconv.Atoi(col[9].String)
		if !ok || err != nil || (precision != 0 && precision != 3) || (precision == 0 && col[12].String != "datetime") || (precision == 3 && col[12].String != "datetime(3)") {
			return sql.NullString{}, bbsListPending("independent owned datetime precision")
		}
		stamp, err := time.Parse("2006-01-02 15:04:05.999999999", text)
		quantum := 1000000000
		if precision == 3 {
			quantum = 1000000
		}
		if err != nil || stamp.Year() < 1000 || stamp.Year() > 9999 || stamp.Nanosecond()%quantum != 0 {
			return sql.NullString{}, bbsListPending("independent owned datetime without implicit rounding")
		}
		out.String = stamp.Format("2006-01-02 15:04:05")
		if precision == 3 {
			out.String += fmt.Sprintf(".%03d", stamp.Nanosecond()/1000000)
		}
	default:
		return sql.NullString{}, bbsListPending("independent owned unproved physical type")
	}
	return out, nil
}
func pubOwnedExpectedInsert(before pubOwnedTableState, tab pubOwnedTable, seed map[string]any) (pubOwnedTableState, error) {
	var empty pubOwnedTableState
	if len(seed) != len(tab.Names) || !slices.Equal(before.Names, tab.Names) || !reflect.DeepEqual(before.Columns, tab.Columns) {
		return empty, errors.New("INSERT baseline or complete explicit seed shape differs")
	}
	if err := pubOwnedObserveAllocator(&before, tab.Key); err != nil {
		return empty, err
	}
	key, ok := seed[tab.Key].(int64)
	if !ok || key <= 0 || key == math.MaxInt64 {
		return empty, bbsListPending("owned explicit positive nonoverflowing key")
	}
	next, err := strconv.ParseInt(before.EffectiveAllocator, 10, 64)
	if err != nil {
		return empty, err
	}
	next = max(next, key+1)
	cell := make([]sql.NullString, len(tab.Names))
	keyIndex := -1
	for i, name := range tab.Names {
		value, found := seed[name]
		if !found || i >= len(tab.Columns) {
			return empty, errors.New("physical INSERT seed omitted column")
		}
		cell[i], err = pubOwnedExpectedStoredCell(name, tab.Columns[i], value)
		if err != nil {
			return empty, fmt.Errorf("%s: %w", name, err)
		}
		if name == tab.Key {
			keyIndex = i
		}
	}
	if keyIndex < 0 {
		return empty, errors.New("explicit key column absent")
	}
	type keyedRow struct {
		key int64
		row []sql.NullString
	}
	ordered := make([]keyedRow, 0, len(before.Rows)+1)
	seen := map[int64]bool{key: true}
	for _, row := range before.Rows {
		if len(row) != len(tab.Names) || !row[keyIndex].Valid {
			return empty, errors.New("confirmed row has unknown width or NULL key")
		}
		id, err := strconv.ParseInt(row[keyIndex].String, 10, 64)
		if err != nil || id <= 0 || seen[id] || strconv.FormatInt(id, 10) != row[keyIndex].String {
			return empty, errors.New("owned key duplicate/noncanonical; no INSERT replay")
		}
		seen[id] = true
		ordered = append(ordered, keyedRow{id, slices.Clone(row)})
	}
	ordered = append(ordered, keyedRow{key, cell})
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].key < ordered[j].key })
	expected := pubOwnedCloneTableState(before)
	expected.Rows = make([][]sql.NullString, len(ordered))
	for i, row := range ordered {
		expected.Rows[i] = row.row
	}
	nextText := strconv.FormatInt(next, 10)
	if nextText != before.EffectiveAllocator {
		if before.AllocatorPresent {
			expected.DDL = pubOwnedAllocator.ReplaceAllString(before.DDL, "AUTO_INCREMENT="+nextText)
		} else {
			if strings.Count(before.DDL, " ENGINE=InnoDB ") != 1 {
				return empty, bbsListPending("independent owned allocator table-option placement")
			}
			expected.DDL = strings.Replace(before.DDL, " ENGINE=InnoDB ", " ENGINE=InnoDB AUTO_INCREMENT="+nextText+" ", 1)
		}
		expected.AllocatorPresent, expected.Allocator, expected.EffectiveAllocator = true, nextText, nextText
	}
	return expected, nil
}
func (o *pubOwnedLife) confirmTable(name string, state pubOwnedTableState) {
	if o.KnownDDL == nil {
		o.KnownDDL = map[string]map[string]bool{}
	}
	if o.LastConfirmed == nil {
		o.LastConfirmed = pubOwnedState{}
	}
	if o.KnownDDL[name] == nil {
		o.KnownDDL[name] = map[string]bool{}
	}
	o.KnownDDL[name][pubOwnedDDLShape(state.DDL)] = true
	o.LastConfirmed[name] = pubOwnedCloneTableState(state)
}
func (o *pubOwnedLife) admitClone(tab pubOwnedTable, observed pubOwnedTableState) error {
	if _, exists := o.LastConfirmed[tab.Name]; exists {
		return errors.New("clone confirmation already exists; no overwrite")
	}
	if err := pubOwnedObserveAllocator(&observed, tab.Key); err != nil {
		return err
	}
	original, exists := o.Source[tab.Name]
	if !exists || len(observed.Rows) != 0 {
		return errors.New("successful clone does not have independently expected empty rows")
	}
	original.Rows = nil
	observed.Rows = nil
	if !pubOwnedSameTable(original, observed) {
		return errors.New("clone full columns/DDL/live original allocator differ")
	}
	o.confirmTable(tab.Name, observed)
	return nil
}
func (o *pubOwnedLife) admitInsert(tab pubOwnedTable, seed map[string]any, observed pubOwnedTableState) error {
	before, exists := o.LastConfirmed[tab.Name]
	if !exists {
		return errors.New("INSERT has no confirmed clone/baseline; retaining owner")
	}
	expected, err := pubOwnedExpectedInsert(before, tab, seed)
	if err != nil {
		return err
	}
	if err := pubOwnedObserveAllocator(&observed, tab.Key); err != nil {
		return err
	}
	if !pubOwnedSameTable(expected, observed) {
		return errors.New("acknowledged INSERT does not equal confirmed rows plus exact seed and max(old,key+1) allocator; retaining owner")
	}
	o.confirmTable(tab.Name, observed)
	return nil
}

type pubOwnedLife struct {
	Manifest                                   pubOwnedManifest
	Dir, Schema, Mode                          string
	Creator, Witness, Candidate                *sql.DB
	CreatorGuard, WitnessGuard, CandidateGuard *pubOwnedGuard
	Source                                     pubOwnedState
	Tables                                     []pubOwnedTable
	Created, Dropped, Ready                    bool
	ClassSeeded                                bool
	SeedPhases                                 map[string]bool
	KnownDDL                                   map[string]map[string]bool
	LastConfirmed                              pubOwnedState
	Step                                       int
	CleanupError                               any
}

func (o *pubOwnedLife) save(stage string, extra any) error {
	o.Step++
	return pubOwnedSave(o.Dir, fmt.Sprintf("ledger-%02d-%s.json", o.Step, stage), map[string]any{"scope": pubOwnedScope, "run_nonce": o.Manifest.Nonce, "schema": o.Schema, "mode": o.Mode, "created": o.Created, "ready": o.Ready, "dropped": o.Dropped, "creator_session": o.CreatorGuard.Session, "witness_session": o.WitnessGuard.Session, "candidate_session": func() uint64 {
		if o.CandidateGuard != nil {
			return o.CandidateGuard.Session
		}
		return 0
	}(), "server_uuid": pubOwnedUUID, "cleanup_error": o.CleanupError, "details": extra})
}
func (o *pubOwnedLife) absenceSQL() string {
	return "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME='" + o.Schema + "'"
}
func (o *pubOwnedLife) objectsSQL() string {
	return "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA='" + o.Schema + "' AND (TABLE_NAME NOT IN ('class','wap_bbs') OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA='" + o.Schema + "')+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA='" + o.Schema + "')+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='" + o.Schema + "')"
}
func (o *pubOwnedLife) absence(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRow(o.absenceSQL()).Scan(&n)
	return n, err
}
func (o *pubOwnedLife) cleanup() (err error) {
	defer func() { o.CleanupError = pubOwnedErr(err); err = errors.Join(err, o.save("cleanup-terminal", nil)) }()
	if o.Candidate != nil {
		if e := o.Candidate.Close(); e != nil {
			return e
		}
	}
	if !pubOwnedName.MatchString(o.Schema) {
		return errors.New("owner name changed; refusing DROP")
	}
	a, e := o.absence(o.Creator)
	if e != nil {
		return e
	}
	b, e := o.absence(o.Witness)
	if e != nil {
		return e
	}
	if a == 0 && b == 0 {
		o.Dropped = true
	} else {
		if a != 1 || b != 1 || !o.Created {
			return errors.New("CREATE outcome/ownership unknown; retaining schema")
		}
		var unexpected int
		if e = o.Creator.QueryRow(o.objectsSQL()).Scan(&unexpected); e != nil || unexpected != 0 {
			return fmt.Errorf("extra objects; retain owner: %d %v", unexpected, e)
		}
		for _, t := range o.Tables {
			var count int
			q := "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA='" + o.Schema + "' AND TABLE_NAME='" + t.Name + "'"
			if e = o.Creator.QueryRow(q).Scan(&count); e != nil {
				return e
			}
			if count == 0 {
				if _, confirmed := o.LastConfirmed[t.Name]; confirmed || o.Ready {
					return errors.New("confirmed table disappeared; retaining owner")
				}
				continue
			}
			if count != 1 {
				return errors.New("ambiguous owned table")
			}
			confirmed, known := o.LastConfirmed[t.Name]
			if !known {
				return errors.New("table CREATE/initial clone outcome unconfirmed; retaining schema")
			}
			observed, e := pubOwnedReadTableQualified(o.Creator, o.Schema, t.Name, t.Key, true)
			if e != nil {
				return e
			}
			// The independent creator reads full rows, not just a seen DDL token.
			if !o.KnownDDL[t.Name][pubOwnedDDLShape(observed.DDL)] || !pubOwnedSameTable(confirmed, observed) {
				return errors.New("owned cleanup rows/DDL/live allocator/full16 columns differ from last confirmed state; retaining schema")
			}
			if e = o.save("cleanup-owned-confirmed", map[string]any{"table": t.Name, "independent_creator_state": observed}); e != nil {
				return e
			}
		}
		if e = o.save("drop-attempt", map[string]any{"independent_before_count": b}); e != nil {
			return e
		}
		if _, e = o.Creator.Exec("DROP DATABASE `" + o.Schema + "`"); e != nil {
			return e
		}
		a, e = o.absence(o.Creator)
		if e != nil {
			return e
		}
		b, e = o.absence(o.Witness)
		if e != nil {
			return e
		}
		if a != 0 || b != 0 {
			return errors.New("DROP absence not independently confirmed")
		}
		o.Dropped = true
	}
	after, e := pubOwnedReadState(o.Witness, "kelin")
	if e != nil {
		return e
	}
	if !pubOwnedSameState(after, o.Source) {
		return errors.New("two-table source rows/DDL/columns/allocator changed")
	}
	return o.save("drop-absent", map[string]any{"creator_count": a, "independent_witness_count": b, "source_state": after})
}
func pubOwnedStart(t *testing.T, m pubOwnedManifest, c config.MySQL, password, mode string) *pubOwnedLife {
	t.Helper()
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_bbs_pub_mysql_" + hex.EncodeToString(nonce[:])
	if !pubOwnedName.MatchString(schema) {
		t.Fatal("unsafe fresh owner name")
	}
	o := &pubOwnedLife{Manifest: m, Schema: schema, Mode: mode, Dir: filepath.Join(m.Output, schema)}
	if err := os.Mkdir(o.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	o.CreatorGuard = &pubOwnedGuard{Catalog: "kelin", Mode: mode, Rules: pubOwnedSourceRules(), MetadataCatalogs: map[string]bool{"kelin": true, schema: true}}
	o.WitnessGuard = &pubOwnedGuard{Catalog: "kelin", Mode: mode, Rules: pubOwnedSourceRules(), MetadataCatalogs: map[string]bool{"kelin": true}}
	for _, g := range []*pubOwnedGuard{o.CreatorGuard, o.WitnessGuard} {
		g.Rules[o.absenceSQL()] = pubOwnedRule{Kind: "lifecycle"}
	}
	o.CreatorGuard.Rules[o.objectsSQL()] = pubOwnedRule{Kind: "lifecycle"}
	o.CreatorGuard.Rules["CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"] = pubOwnedRule{Kind: "lifecycle", Exec: true}
	o.CreatorGuard.Rules["DROP DATABASE `"+schema+"`"] = pubOwnedRule{Kind: "lifecycle", Exec: true}
	for _, name := range []string{"class", "wap_bbs"} {
		o.CreatorGuard.Rules["SHOW CREATE TABLE `"+schema+"`.`"+name+"`"] = pubOwnedRule{Kind: "lifecycle"}
		key := "id"
		if name == "class" {
			key = "classid"
		}
		o.CreatorGuard.Rules["SELECT * FROM `"+schema+"`.`"+name+"` ORDER BY `"+key+"`"] = pubOwnedRule{Kind: "lifecycle"}
		o.CreatorGuard.Rules["SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA='"+schema+"' AND TABLE_NAME='"+name+"'"] = pubOwnedRule{Kind: "lifecycle"}
	}
	var err error
	o.Creator, err = pubOwnedOpen(c, password, o.CreatorGuard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if o.Creator != nil {
			o.Creator.Close()
		}
	})
	o.Witness, err = pubOwnedOpen(c, password, o.WitnessGuard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if o.Witness != nil {
			o.Witness.Close()
		}
	})
	if o.CreatorGuard.Session == o.WitnessGuard.Session {
		t.Fatal("source witness must be a different real connection")
	}
	o.Source, err = pubOwnedReadState(o.Witness, "kelin")
	if err != nil {
		t.Fatal(err)
	}
	o.Tables, err = pubOwnedTables(o.Source)
	if err != nil {
		t.Fatal(err)
	}
	for _, tab := range o.Tables {
		if tab.Name == "class" && !wapIndexEditClassDDLProven(tab.DDL) || tab.Name == "wap_bbs" && !wapBBSXiNuHanDDLProven(tab.DDL) {
			t.Fatal("current original source DDL differs from mapped complete structure")
		}
	}
	same, err := pubOwnedReadState(o.Creator, "kelin")
	if err != nil || !pubOwnedSameState(same, o.Source) {
		t.Fatal("source witness disagrees before CREATE", err)
	}
	a, err := o.absence(o.Creator)
	if err != nil {
		t.Fatal(err)
	}
	b, err := o.absence(o.Witness)
	if err != nil || a != 0 || b != 0 {
		t.Fatal("fresh random owner is present; refusing reuse", err)
	}
	// Register cleanup before CREATE; an unknown CREATE is preserved and never blindly dropped.
	t.Cleanup(func() {
		if err := o.cleanup(); err != nil {
			t.Error("owned cleanup failed; retained owner ledger", err)
		}
		if err := pubOwnedSave(o.Dir, "all-sql-traces.json", map[string]any{"creator": o.CreatorGuard, "witness": o.WitnessGuard, "candidate": o.CandidateGuard}); err != nil {
			t.Error("trace evidence write failed", err)
		}
	})
	if err = o.save("create-attempt", o.Source); err != nil {
		t.Fatal(err)
	}
	if _, err = o.Creator.Exec("CREATE DATABASE `" + schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	o.Created = true
	if err = o.save("created", nil); err != nil {
		t.Fatal(err)
	}
	c.Database = schema
	o.CandidateGuard = &pubOwnedGuard{Catalog: schema, Mode: mode, Rules: pubOwnedSourceRules(), MetadataCatalogs: map[string]bool{schema: true}}
	o.CandidateGuard.Rules[pubOwnedRawSQL] = pubOwnedRule{Kind: "raw-storage"}
	for _, tab := range o.Tables {
		o.CandidateGuard.Rules[tab.DDL] = pubOwnedRule{Kind: "clone-ddl", Exec: true}
		o.CandidateGuard.Rules[tab.Insert] = pubOwnedRule{Kind: "fixture-seed", Exec: true}
	}
	o.Candidate, err = pubOwnedOpen(c, password, o.CandidateGuard)
	if err != nil {
		t.Fatal(err)
	}
	if o.CandidateGuard.Session == o.CreatorGuard.Session || o.CandidateGuard.Session == o.WitnessGuard.Session {
		t.Fatal("candidate must be independent owned connection")
	}
	for _, tab := range o.Tables {
		if _, err = o.Candidate.Exec(tab.DDL); err != nil {
			t.Fatal(err)
		}
		delete(o.CandidateGuard.Rules, tab.DDL)
		observed, err := pubOwnedReadTable(o.Candidate, schema, tab.Name, tab.Key)
		if err != nil {
			t.Fatal(err)
		}
		if err = o.admitClone(tab, observed); err != nil {
			t.Fatal(err)
		}
		if err = o.save("clone-confirmed", map[string]any{"table": tab.Name, "independently_empty_original_state": observed}); err != nil {
			t.Fatal(err)
		}
	}
	cloned, err := pubOwnedReadState(o.Candidate, schema)
	if err != nil {
		t.Fatal(err)
	}
	if !pubOwnedSameState(cloned, o.LastConfirmed) {
		t.Fatal("complete clone changed between individual confirmations and READY")
	}
	o.Ready = true
	if err = o.save("ready", cloned); err != nil {
		t.Fatal(err)
	}
	return o
}

type pubOwnedSavedRow struct {
	Input struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"input"`
	Stored  legacy.Text     `json:"stored_utf16"`
	Literal legacy.Text     `json:"literal_utf16"`
	Equal   *int            `json:"sql_equal"`
	Failure json.RawMessage `json:"failure"`
}

func pubOwnedSelectedSaved(m pubOwnedManifest) ([]pubOwnedSavedRow, error) {
	raw, err := pubOwnedPinnedRead(m.Sequence, m.SequenceSHA256)
	if err != nil {
		return nil, err
	}
	var f struct {
		Cases []pubOwnedSavedRow `json:"cases"`
	}
	if err = json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	wanted := map[int]bool{0: true, 1: true, 3: true, 4: true, 5: true, 55: true, 56: true, 136: true, 138: true, 139: true, 140: true, 141: true}
	var selected []pubOwnedSavedRow
	for _, r := range f.Cases {
		if wanted[r.Input.ID] {
			delete(wanted, r.Input.ID)
			if string(r.Failure) != "null" {
				return nil, errors.New("selected saved fact was not a successful original observation")
			}
			selected = append(selected, r)
		}
	}
	if len(wanted) != 0 {
		return nil, errors.New("saved selected identity absent")
	}
	return selected, nil
}
func pubOwnedUTF8(v legacy.Text) (any, error) {
	if v == nil {
		return nil, nil
	}
	for i := 0; i < len(v); i++ {
		u := v[i]
		if u >= 0xD800 && u <= 0xDBFF {
			if i+1 >= len(v) || v[i+1] < 0xDC00 || v[i+1] > 0xDFFF {
				return nil, errors.New("unpaired high surrogate")
			}
			i++
		} else if u >= 0xDC00 && u <= 0xDFFF {
			return nil, errors.New("unpaired low surrogate")
		}
	}
	if len(v) > 50 {
		return nil, errors.New("positive owned fixture exceeds original UTF16 50 domain")
	}
	return v.String(), nil
}
func pubOwnedBaseBBS(id int64, pub any, click, top, hang, sysid int64, userid any) map[string]any {
	return map[string]any{"id": id, "userid": userid, "book_classid": int64(41), "book_title": "owned title", "book_author": "owned author", "book_pub": pub, "book_content": "owned content", "book_re": int64(0), "book_click": click, "book_date": "2026-01-02 03:04:00", "book_good": int64(0), "book_top": top, "sysid": sysid, "reDate": "2026-01-03 04:05:06.003", "reShow": int64(0), "suport": int64(0), "oppose": int64(0), "topic": int64(0), "islock": int64(0), "isVote": int64(0), "whylock": nil, "sendMoney": int64(0), "hasMoney": int64(0), "isdown": int64(0), "isCheck": int64(0), "smalltype": nil, "MakerID": nil, "HangBiaoShi": hang, "viewType": nil, "viewMoney": nil, "freeMoney": int64(0), "freeleftMoney": int64(0), "freeRule": "owned rule"}
}
func pubOwnedBaseClass() map[string]any {
	return map[string]any{"classid": int64(41), "childid": int64(0), "userid": int64(7), "classname": "owned class", "typeid": int64(0), "position": "left", "smallimg": nil, "siteimg": nil, "sitelist": int64(1), "siterowremark": nil, "sitedowntip": nil, "hits": int64(0), "articlenum": int64(0), "adminusername": nil, "introduce": nil, "rank": int64(0), "creatdate": "2026-01-02 03:04:00", "ismodel": int64(0), "ishidden": int64(0), "password": nil, "needMoney": nil, "subMoney": nil, "allowUser": nil, "topicID": nil, "bbsFace": nil, "bbsType": nil, "total": int64(0), "HangBiaoShi": int64(0), "isCheck": int64(0)}
}
func pubOwnedSeed(t *testing.T, o *pubOwnedLife, rows []map[string]any, phase string) {
	t.Helper()
	if o.SeedPhases == nil {
		o.SeedPhases = map[string]bool{}
	}
	if o.SeedPhases[phase] {
		t.Fatal("phase already seeded; do not replay completed insertion")
	}
	o.SeedPhases[phase] = true
	for _, tab := range o.Tables {
		if tab.Name == "class" && o.ClassSeeded {
			continue
		}
		values := rows
		if tab.Name == "class" {
			values = []map[string]any{pubOwnedBaseClass()}
		}
		for _, row := range values {
			if len(row) != len(tab.Names) {
				t.Fatal("fixture must supply every physical column", tab.Name)
			}
			args := make([]any, len(tab.Names))
			for i, name := range tab.Names {
				v, found := row[name]
				if !found {
					t.Fatal("physical column not explicitly seeded", name)
				}
				args[i] = v
			}
			before, err := pubOwnedReadState(o.Candidate, o.Schema)
			if err != nil || !pubOwnedSameState(before, o.LastConfirmed) {
				t.Fatal("owned state drifted before explicit INSERT; retaining owner", err)
			}
			if _, err := pubOwnedExpectedInsert(o.LastConfirmed[tab.Name], tab, row); err != nil {
				t.Fatal("cannot independently construct exact INSERT result", err)
			}
			if _, err := o.Candidate.Exec(tab.Insert, args...); err != nil {
				t.Fatal(err)
			}
			observedState, err := pubOwnedReadState(o.Candidate, o.Schema)
			if err != nil {
				t.Fatal(err)
			}
			for name, last := range o.LastConfirmed {
				if name != tab.Name && !pubOwnedSameTable(last, observedState[name]) {
					t.Fatal("acknowledged INSERT changed another confirmed table; retaining owner")
				}
			}
			observed := observedState[tab.Name]
			if err := o.admitInsert(tab, row, observed); err != nil {
				t.Fatal(err)
			}
			if err = o.save("acknowledged-owned-insert", map[string]any{"phase": phase, "table": tab.Name, "explicit_key": row[tab.Key], "observed_DDL": observed.DDL, "allocator_present": observed.AllocatorPresent, "allocator": observed.Allocator, "metadata_allocator": observed.MetadataAllocator, "confirmed_full_state": observed, "independent_transition": "previous exact confirmed rows + explicit full seed; next=max(old,key+1), session increment/offset=1"}); err != nil {
				t.Fatal(err)
			}
		}
		if tab.Name == "class" {
			o.ClassSeeded = true
		}
	}
	state, err := pubOwnedReadState(o.Candidate, o.Schema)
	if err != nil {
		t.Fatal(err)
	}
	if !pubOwnedSameState(state, o.LastConfirmed) {
		t.Fatal("confirmed owned state drifted before phase-ready; retaining owner")
	}
	if err = o.save("phase-ready", map[string]any{"phase": phase, "state": state}); err != nil {
		t.Fatal(err)
	}
}
func pubOwnedRawRoundTrip(t *testing.T, o *pubOwnedLife, facts []pubOwnedSavedRow) {
	t.Helper()
	var seeded []map[string]any
	expected := map[int64]legacy.Text{}
	for _, f := range facts {
		value, err := pubOwnedUTF8(f.Stored)
		if err != nil {
			t.Fatal(err)
		}
		id := int64(200 + f.Input.ID)
		seeded = append(seeded, pubOwnedBaseBBS(id, value, id, id, 0, 601, int64(7)))
		expected[id] = f.Stored
	}
	pubOwnedSeed(t, o, seeded, "raw")
	before, err := pubOwnedReadState(o.Candidate, o.Schema)
	if err != nil {
		t.Fatal(err)
	}
	if !pubOwnedSameState(before, o.LastConfirmed) {
		t.Fatal("raw roundtrip starting state is not the exact last confirmed owned state")
	}
	names, rows, err := pubOwnedScanRows(o.Candidate, pubOwnedRawSQL)
	saveErr := pubOwnedSave(o.Dir, "raw-roundtrip-return.json", map[string]any{"names": names, "rows": rows, "error": pubOwnedErr(err), "expected_origin": "selected saved raw UTF16 only; no scalar invocation in roundtrip", "actual_origin": "new real owned MySQL parameter binding and storage"})
	if err != nil || saveErr != nil {
		t.Fatal(err, saveErr)
	}
	if len(rows) != len(expected) || !slices.Equal(names, []string{"id", "book_pub", "_pub_bytes", "_pub_octets", "_pub_characters"}) {
		t.Fatal("raw projection/count differs", names)
	}
	for _, row := range rows {
		id, e := strconv.ParseInt(row[0].String, 10, 64)
		if e != nil {
			t.Fatal(e)
		}
		units, ok := expected[id]
		if !ok {
			t.Fatal("unexpected raw stored id", id)
		}
		if units == nil {
			if row[1].Valid || row[2].Valid || row[3].Valid || row[4].Valid {
				t.Fatal("stored NULL conflated with empty", id)
			}
			continue
		}
		want, _ := pubOwnedUTF8(units)
		text := want.(string)
		if !row[1].Valid || !utf8.ValidString(row[1].String) || !reflect.DeepEqual(legacy.TextFromString(row[1].String), units) || row[1].String != text || !row[2].Valid || row[2].String != strings.ToUpper(hex.EncodeToString([]byte(text))) || row[3].String != strconv.Itoa(len(text)) || row[4].String != strconv.Itoa(utf8.RuneCountInString(text)) {
			t.Fatal("raw UTF8/UTF16/NUL/width/length roundtrip differs", id)
		}
	}
	after, err := pubOwnedReadState(o.Candidate, o.Schema)
	if err != nil || !pubOwnedSameState(before, after) || !pubOwnedSameState(after, o.LastConfirmed) {
		t.Fatal("raw read changed complete owned rows/DDL/columns/allocator", err)
	}
	if err = o.save("raw-roundtrip-closed", map[string]any{"count": len(rows), "full_state_unchanged": true}); err != nil {
		t.Fatal(err)
	}
}

func pubOwnedDecodeManifest(raw []byte) (pubOwnedManifest, error) {
	var m pubOwnedManifest
	keys := map[string]bool{}
	tokens := json.NewDecoder(bytes.NewReader(raw))
	first, err := tokens.Token()
	if err != nil || first != json.Delim('{') {
		return m, errors.New("manifest must be one object")
	}
	for tokens.More() {
		token, err := tokens.Token()
		if err != nil {
			return m, err
		}
		key, ok := token.(string)
		if !ok || keys[key] {
			return m, errors.New("duplicate or invalid manifest key")
		}
		keys[key] = true
		var value json.RawMessage
		if err = tokens.Decode(&value); err != nil {
			return m, err
		}
	}
	last, err := tokens.Token()
	if err != nil || last != json.Delim('}') {
		return m, errors.New("incomplete manifest object")
	}
	var extra any
	if err = tokens.Decode(&extra); err != io.EOF {
		return m, errors.New("trailing manifest JSON rejected")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&m); err != nil {
		return m, err
	}
	if m.Version != 1 || m.Scope != pubOwnedScope || !pubOwnedNonce.MatchString(m.Nonce) || strings.TrimSpace(m.ApprovalReference) == "" || !filepath.IsAbs(m.Output) || m.BundleSHA256 != bbsPubScalarBundleSHA256 || m.SequenceSHA256 != "048E478D18903D560F9A508EC14A006809BFD72BBBA5E8F25BFB3C3157AB6664" || !slices.Equal(m.Modes, []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"}) {
		return m, errors.New("manifest exact scope/profile/modes/pins differ")
	}
	root := filepath.Clean(`E:\kelin-go\.tools`) + string(os.PathSeparator)
	if !strings.HasPrefix(strings.ToLower(filepath.Clean(m.Output)+string(os.PathSeparator)), strings.ToLower(root)) {
		return m, errors.New("owned output outside project .tools")
	}
	if !strings.EqualFold(filepath.Clean(m.Config), filepath.Clean(`E:\kelin-go\config\local.yaml`)) || !strings.EqualFold(filepath.Clean(m.Sequence), filepath.Clean(`E:\kelin-go\internal\repository\testdata\sql_wap_bbs_pub_sequence_v1.json`)) {
		return m, errors.New("config/sequence not exact project paths")
	}
	return m, nil
}
func pubOwnedRejectLinks(path string) error {
	for cursor := filepath.Clean(path); ; cursor = filepath.Dir(cursor) {
		info, err := os.Lstat(cursor)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("reparse/symlink paths forbidden")
		}
		if filepath.Dir(cursor) == cursor {
			return nil
		}
	}
}
func pubOwnedConnectionConfig(c config.MySQL) (config.MySQL, error) {
	if c.Host != "127.0.0.1" || c.Port != 13306 || c.Database != "kelin" || c.Username != "kelin" || c.PasswordEnv != "KELIN_MYSQL_PASSWORD" || c.Charset != "utf8mb4" || c.Collation != "utf8mb4_general_ci" {
		return config.MySQL{}, errors.New("managed normal config scope differs")
	}
	// Only these isolated connections use the approved root/binary session;
	// the application's configuration and the source table DDL stay unchanged.
	c.Username = "root"
	c.Collation = "utf8mb4_bin"
	return c, nil
}

func pubOwnedInputs(t *testing.T) (pubOwnedManifest, config.MySQL, string, *sql80resources.Bundle, []pubOwnedSavedRow) {
	t.Helper()
	raw, err := pubOwnedPinnedRead(os.Getenv("KELIN_TEST_BBS_PUB_STORAGE_MANIFEST"), os.Getenv("KELIN_TEST_BBS_PUB_STORAGE_MANIFEST_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pubOwnedDecodeManifest(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{m.Config, m.Sequence, m.Output, os.Getenv("KELIN_TEST_BBS_PUB_STORAGE_MANIFEST")} {
		if err = pubOwnedRejectLinks(path); err != nil {
			t.Fatal(err)
		}
	}
	facts, err := pubOwnedSelectedSaved(m)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := sql80resources.OriginalBundle()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(bundle.Digest(), sql80resources.OriginalBundleSHA256) {
		t.Fatal("embedded original resource digest differs")
	}
	cfg, err := config.Load(m.Config)
	if err != nil {
		t.Fatal("managed config load failed", err)
	}
	ownedConfig, err := pubOwnedConnectionConfig(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	password, ok := os.LookupEnv("KELIN_TEST_BBS_PUB_STORAGE_PASSWORD")
	if !ok {
		t.Fatal("approved managed credential missing")
	}
	return m, ownedConfig, password, bundle, facts
}

type pubOwnedCase struct {
	Name, Kind, Phase, Source, Pending string
	Page                               WAPBBSPageQuery
	IDs                                []int64
	Count                              int32
	Seed                               map[int64]map[string]any
}

func pubOwnedPage(where, order string, direction int32, total, size, index int64) WAPBBSPageQuery {
	return WAPBBSPageQuery{Fields: legacy.TextFromString("id,book_click,hangbiaoshi,book_pub,classname"), OrderField: legacy.TextFromString(order), Where: legacy.TextFromString(where), TotalCount: total, PageSize: size, PageIndex: index, OrderType: direction}
}
func pubOwnedRowMap(rows []map[string]any) map[int64]map[string]any {
	out := map[int64]map[string]any{}
	for _, r := range rows {
		out[r["id"].(int64)] = r
	}
	return out
}
func pubOwnedCasePlan(t *testing.T, c pubOwnedCase, b *sql80resources.Bundle) wapBBSListPlan {
	t.Helper()
	var p wapBBSListPlan
	var err error
	switch c.Kind {
	case "count":
		p, err = planWAPBBSListCountWithPub(legacy.TextFromString(c.Source), b)
	case "top":
		p, err = planWAPBBSListTopWithPub(legacy.TextFromString(c.Source), b)
	case "page":
		p, err = planWAPBBSListPageWithPub(c.Page, b)
	default:
		t.Fatal("unknown new storage case kind")
	}
	if err != nil || p.pub == nil || p.dateClock {
		t.Fatal("new explicit candidate plan missing or accidental days clock path", c.Name, err)
	}
	if c.Kind == "page" && p.pub.first != 0 && p.pub.last != 0 && strings.Contains(p.query, " LIMIT ") {
		t.Fatal("candidate limit before Go filtering", c.Name)
	}
	if strings.Contains(p.query, "`book_pub`=") {
		t.Fatal("pub scalar replaced with MySQL equality", c.Name)
	}
	if c.Kind == "page" {
		order := c.Page.OrderField.String()
		direction := " ASC"
		if c.Page.OrderType != 0 {
			direction = " DESC"
		}
		suffix := "ORDER BY `" + order + "`" + direction
		if order != "hangbiaoshi" {
			suffix += ",`hangbiaoshi` ASC"
		}
		if p.pub.first == 0 || p.pub.last == 0 {
			suffix += " LIMIT 0"
		}
		if !strings.HasSuffix(p.query, suffix) {
			t.Fatal("original order/direction/zeroTOP or added id tie-breaker differs", c.Name)
		}
	}
	return p
}
func pubOwnedExpectedCell(column string, row map[string]any) (any, error) {
	var value any
	found := false
	if column == "classname" {
		value = "owned class"
		found = true
	} else {
		for k, v := range row {
			if strings.EqualFold(k, column) {
				value = v
				found = true
				break
			}
		}
	}
	if !found {
		return nil, fmt.Errorf("expected complete column not seeded: %s", column)
	}
	if value == nil {
		return &auth.WAPCountDBNull{}, nil
	}
	switch column {
	case "book_title", "book_author", "book_pub", "book_content", "classname", "freerule":
		text, ok := value.(string)
		if !ok {
			return nil, errors.New("expected string seed type differs")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(text)}, nil
	case "book_date", "redate":
		stamp := "2006-01-02 15:04:05.999999"
		d, err := time.Parse(stamp, value.(string))
		if err != nil {
			return nil, err
		}
		// Independently construct expected CLR ticks from the explicit fixed seed.
		return &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: (d.Unix()+62135596800)*10000000 + int64(d.Nanosecond()/100)}}, nil
	}
	n, ok := value.(int64)
	if !ok {
		return nil, errors.New("expected integer seed type differs")
	}
	switch column {
	case "book_good", "book_top", "isvote", "sendmoney", "hangbiaoshi":
		return &auth.WAPCounterInt32{Value: int32(n)}, nil
	case "islock", "ischeck", "isdown":
		return &auth.WAPBBSListInt16{Value: int16(n)}, nil
	default:
		return &auth.WAPCountInt64{Value: n}, nil
	}
}
func pubOwnedCompareDataset(c pubOwnedCase, data *auth.WAPCounterDataset, columns []string) error {
	if data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || data.Tables.Values[0] == nil || data.Tables.Values[0].Rows == nil {
		return errors.New("typed dataset/table/rows shape differs")
	}
	rows := data.Tables.Values[0].Rows.Values
	if len(rows) != len(c.IDs) {
		return fmt.Errorf("row count differs: %d != %d", len(rows), len(c.IDs))
	}
	for i, row := range rows {
		if row == nil || len(row.Cells) != len(columns) {
			return errors.New("full projection or hidden helper leakage differs")
		}
		seed, ok := c.Seed[c.IDs[i]]
		if !ok {
			return errors.New("expected ordered id absent from independent seed map")
		}
		for _, column := range columns {
			expected, err := pubOwnedExpectedCell(column, seed)
			if err != nil {
				return err
			}
			actual, ok := row.Cells[column]
			if !ok || !reflect.DeepEqual(actual, expected) {
				return fmt.Errorf("typed row %d column %s differs", i, column)
			}
		}
	}
	return nil
}
func pubOwnedTraceText(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	if x, ok := v.(map[string]any); ok {
		b, ok := x["driver_bytes"].([]byte)
		if !ok {
			return "", false
		}
		return string(b), true
	}
	return pubOwnedText(v), true
}
func pubOwnedRunCase(t *testing.T, o *pubOwnedLife, b *sql80resources.Bundle, c pubOwnedCase) {
	t.Helper()
	before, err := pubOwnedReadState(o.Candidate, o.Schema)
	if err != nil {
		t.Fatal(err)
	}
	if !pubOwnedSameState(before, o.LastConfirmed) {
		t.Fatal("candidate starting state not the last confirmed exact owned state")
	}
	plan := pubOwnedCasePlan(t, c, b)
	o.CandidateGuard.Rules[plan.query] = pubOwnedRule{Kind: "business"}
	start := len(o.CandidateGuard.Traces)
	owner := &WAPBLLConnection{CommandDB: o.Candidate}
	var data *auth.WAPCounterDataset
	var count int32
	var callErr error
	switch c.Kind {
	case "count":
		count, callErr = owner.queryWAPBBSListCountWithPub(context.Background(), legacy.TextFromString(c.Source), b)
	case "top":
		data, callErr = owner.queryWAPBBSListTopWithPub(context.Background(), legacy.TextFromString(c.Source), b)
	case "page":
		data, callErr = owner.queryWAPBBSListPageWithPub(context.Background(), c.Page, b)
	}
	trace := o.CandidateGuard.Traces[start:]
	// Freeze return and real driver traces BEFORE state reads or result assertions.
	if err = pubOwnedSave(o.Dir, "return-"+c.Name+".json", map[string]any{"case": c, "count": count, "dataset": data, "error": pubOwnedErr(callErr), "trace": trace, "expected_origin": "finite saved SQL80 sequence facts + complete SQL3value/current window contract", "actual_origin": "new real owned MySQL storage/private explicit candidate call", "not_new_native_sql_or_HTTP": true}); err != nil {
		t.Fatal(err)
	}
	var executed []*pubOwnedTrace
	for _, r := range trace {
		if r.Kind == "business" && r.Executed {
			executed = append(executed, r)
		}
	}
	if len(executed) != 1 || executed[0].SQL != plan.query {
		t.Fatal("not exactly one actual business data SELECT", c.Name, len(executed))
	}
	r := executed[0]
	actualArgs := make([]any, len(r.Args))
	for i, a := range r.Args {
		actualArgs[i] = a.Value
	}
	if !reflect.DeepEqual(actualArgs, plan.args) && !(len(actualArgs) == 0 && len(plan.args) == 0) {
		t.Fatal("real driver parameter occurrence order differs", c.Name)
	}
	if !r.Deadline || r.RemainingSeconds <= 0 || r.RemainingSeconds > 120 {
		t.Fatal("original command deadline missing", c.Name)
	}
	expectedNames, _, err := bbsPubCandidateNames(plan, c.Kind == "count")
	if err != nil {
		t.Fatal(err)
	}
	actualNames := make([]string, len(r.Columns))
	for i, col := range r.Columns {
		actualNames[i] = col["name"].(string)
	}
	if !slices.Equal(actualNames, expectedNames) {
		t.Fatal("real candidate projection extent differs", c.Name)
	}
	if c.Name == "ordinary-three-valued-or" {
		truth := map[string]bool{}
		for _, raw := range r.Rows {
			if len(raw) != 4 {
				t.Fatal("ordinary candidate row width differs")
			}
			text, valid := pubOwnedTraceText(raw[3])
			if !valid {
				truth["NULL"] = true
			} else if text == "0" || text == "1" {
				truth[text] = true
			} else {
				t.Fatal("MySQL ordinary truth not canonical 0/1/NULL", text)
			}
		}
		if len(truth) != 3 {
			t.Fatal("real ordinary SQL truth did not cover 0/1/NULL", truth)
		}
	}
	if c.Pending != "" {
		if !errors.Is(callErr, ErrWAPBBSListStoragePending) || callErr.Error() != bbsListPending(c.Pending).Error() || data != nil {
			t.Fatal("expected narrowly unsupported complete ordering tie differs", c.Name, callErr)
		}
	} else {
		if callErr != nil {
			t.Fatal("unexpected candidate error", c.Name, callErr)
		}
		if c.Kind == "count" {
			if count != c.Count {
				t.Fatal("candidate count differs", c.Name, count, c.Count)
			}
		} else if err = pubOwnedCompareDataset(c, data, plan.columns); err != nil {
			t.Fatal(c.Name, err)
		}
	}
	after, err := pubOwnedReadState(o.Candidate, o.Schema)
	if err != nil || !pubOwnedSameState(before, after) || !pubOwnedSameState(after, o.LastConfirmed) {
		t.Fatal("read changed full33/29 rows/columns/DDL/allocator", c.Name, err)
	}
	if err = o.save("case-closed", map[string]any{"name": c.Name, "one_business_execution": true, "full_owned_state_unchanged": true, "expected_pending": c.Pending}); err != nil {
		t.Fatal(err)
	}
}
func pubOwnedCandidateCases(t *testing.T, o *pubOwnedLife, b *sql80resources.Bundle, facts []pubOwnedSavedRow) int {
	t.Helper()
	closed := 0
	for _, f := range facts {
		for _, u := range f.Literal {
			if u < '0' || u > '9' {
				t.Fatal("selected raw non-N literal must remain ASCII digits/empty")
			}
		}
		want := int32(0)
		if f.Equal != nil && *f.Equal == 1 {
			want = 1
		}
		c := pubOwnedCase{Name: fmt.Sprintf("saved-storage-%d", f.Input.ID), Kind: "count", Phase: "raw", Source: fmt.Sprintf("select count(id) from wap_bbs where id=%d and book_pub='%s'", 200+f.Input.ID, f.Literal.String()), Count: want}
		pubOwnedRunCase(t, o, b, c)
		closed++
	}
	positive := "\uff11\uff12"
	negative := "1\x00\u0e4c2"
	var paging []map[string]any
	for ordinal := int64(1); ordinal <= 5; ordinal++ {
		id := ordinal*20 - 10
		paging = append(paging, pubOwnedBaseBBS(id, positive, ordinal, 11-ordinal*2, ordinal, 602, int64(7)))
		if ordinal < 5 {
			paging = append(paging, pubOwnedBaseBBS(id+10, negative, ordinal, 11-ordinal*2, ordinal, 602, int64(7)))
		}
	}
	pubOwnedSeed(t, o, paging, "paging-602")
	seed := pubOwnedRowMap(paging)
	cases := []pubOwnedCase{
		{Name: "paging-count", Kind: "count", Phase: "paging", Source: "select count(id) from wap_bbs where sysid=602 and book_pub='12'", Count: 5},
		{Name: "pinned-discarded-ties", Kind: "top", Phase: "paging", Source: "select " + wapBBSListTopColumns + " from wap_bbs where sysid=602 and book_pub='12' order by book_top desc", IDs: []int64{10, 30, 50, 70, 90}, Seed: seed},
		{Name: "page-asc", Kind: "page", Phase: "paging", Page: pubOwnedPage("sysid=602 and book_pub='12'", "book_click", 0, 5, 2, 2), IDs: []int64{50, 70}, Seed: seed},
		{Name: "page-desc", Kind: "page", Phase: "paging", Page: pubOwnedPage("sysid=602 and book_pub='12'", "book_click", 1, 5, 2, 2), IDs: []int64{50, 30}, Seed: seed},
		{Name: "stale-asc", Kind: "page", Phase: "paging", Page: pubOwnedPage("sysid=602 and book_pub='12'", "book_click", 0, 3, 2, 2), IDs: []int64{70}, Seed: seed},
		{Name: "stale-desc", Kind: "page", Phase: "paging", Page: pubOwnedPage("sysid=602 and book_pub='12'", "book_click", 1, 3, 2, 2), IDs: []int64{30}, Seed: seed},
		{Name: "single-hang-asc", Kind: "page", Phase: "paging", Page: pubOwnedPage("sysid=602 and book_pub='12'", "hangbiaoshi", 0, 5, 2, 2), IDs: []int64{50, 70}, Seed: seed},
		{Name: "single-hang-desc", Kind: "page", Phase: "paging", Page: pubOwnedPage("sysid=602 and book_pub='12'", "hangbiaoshi", 1, 5, 2, 2), IDs: []int64{50, 30}, Seed: seed},
		{Name: "zero-top-select", Kind: "page", Phase: "paging", Page: pubOwnedPage("sysid=602 and book_pub='12'", "book_click", 0, 5, 0, 2), Seed: seed},
	}
	for _, c := range cases {
		pubOwnedRunCase(t, o, b, c)
		closed++
	}
	ties := []map[string]any{pubOwnedBaseBBS(501, positive, 8, 8, 0, 603, int64(7)), pubOwnedBaseBBS(502, positive, 8, 8, 0, 603, int64(7))}
	pubOwnedSeed(t, o, ties, "selected-tie-603")
	pubOwnedRunCase(t, o, b, pubOwnedCase{Name: "qualified-tie-outside-window", Kind: "page", Page: pubOwnedPage("sysid=603 and book_pub='12'", "book_click", 0, 1, 1, 1), Pending: "complete native ordering tie"})
	closed++
	unselected := []map[string]any{pubOwnedBaseBBS(601, positive, 1, 3, 0, 604, int64(7)), pubOwnedBaseBBS(602, positive, 2, 2, 0, 604, int64(7)), pubOwnedBaseBBS(603, positive, 2, 2, 0, 604, int64(7))}
	pubOwnedSeed(t, o, unselected, "unselected-tie-604")
	pubOwnedRunCase(t, o, b, pubOwnedCase{Name: "unselected-tie", Kind: "page", Page: pubOwnedPage("sysid=604 and book_pub='12'", "book_click", 0, 3, 1, 1), IDs: []int64{601}, Seed: pubOwnedRowMap(unselected)})
	closed++
	pubOwnedRunCase(t, o, b, pubOwnedCase{Name: "pinned-qualified-tie", Kind: "top", Source: "select " + wapBBSListTopColumns + " from wap_bbs where sysid=604 and book_pub='12' order by book_top desc", Pending: "complete native ordering tie"})
	closed++
	discarded := []map[string]any{pubOwnedBaseBBS(701, positive, 8, 8, 0, 605, int64(7)), pubOwnedBaseBBS(702, negative, 8, 8, 0, 605, int64(7))}
	pubOwnedSeed(t, o, discarded, "discarded-tie-605")
	pubOwnedRunCase(t, o, b, pubOwnedCase{Name: "page-discarded-tie", Kind: "page", Page: pubOwnedPage("sysid=605 and book_pub='12'", "book_click", 0, 1, 1, 1), IDs: []int64{701}, Seed: pubOwnedRowMap(discarded)})
	closed++
	ordinary := []map[string]any{pubOwnedBaseBBS(801, positive, 1, 1, 0, 606, nil), pubOwnedBaseBBS(802, negative, 2, 2, 0, 606, int64(7)), pubOwnedBaseBBS(803, nil, 3, 3, 0, 606, int64(7)), pubOwnedBaseBBS(804, nil, 4, 4, 0, 606, nil), pubOwnedBaseBBS(805, negative, 5, 5, 0, 606, nil), pubOwnedBaseBBS(806, negative, 6, 6, 0, 606, int64(8)), pubOwnedBaseBBS(807, positive, 7, 7, 0, 606, int64(8))}
	pubOwnedSeed(t, o, ordinary, "ordinary-606")
	pubOwnedRunCase(t, o, b, pubOwnedCase{Name: "ordinary-three-valued-or", Kind: "count", Source: "select count(id) from wap_bbs where sysid=606 and (book_pub='12' or userid=7)", Count: 4})
	closed++
	return closed
}

func TestNewMySQLBBSPubCandidateOwnedStorage(t *testing.T) {
	opt := os.Getenv("KELIN_TEST_BBS_PUB_STORAGE_ISOLATED")
	if opt == "" {
		t.Skip("requires explicit new owned pub storage acceptance")
	}
	if opt != pubOwnedScope {
		t.Fatal("unknown explicit pub acceptance opt-in")
	}
	m, c, password, bundle, facts := pubOwnedInputs(t)
	total := 0
	for _, mode := range m.Modes {
		if !t.Run(mode, func(t *testing.T) {
			o := pubOwnedStart(t, m, c, password, mode)
			pubOwnedRawRoundTrip(t, o, facts)
			n := pubOwnedCandidateCases(t, o, bundle, facts)
			if n != 26 {
				t.Fatal("new finite candidate case accounting differs", n)
			}
			total += n
		}) {
			break
		}
	}
	if !t.Failed() {
		if err := pubOwnedSave(m.Output, "mysql-receipt.json", map[string]any{"complete": true, "scope": pubOwnedScope, "nonce": m.Nonce, "candidate_case_count": total, "raw_roundtrip_cases_per_mode": len(facts), "mode_count": len(m.Modes), "development_DML": 0, "grants": 0, "native_sql": 0, "HTTP": 0, "production_pub_enabled": false, "normal_caller_equivalence": false, "expected_origin": "saved facts only", "actual_origin": "new owned MySQL storage/private explicit candidate"}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNewBBSPubOwnedManagedConfigScope(t *testing.T) {
	normal := config.MySQL{Host: "127.0.0.1", Port: 13306, Database: "kelin", Username: "kelin", PasswordEnv: "KELIN_MYSQL_PASSWORD", Charset: "utf8mb4", Collation: "utf8mb4_general_ci"}
	owned, err := pubOwnedConnectionConfig(normal)
	if err != nil || owned.Username != "root" || owned.Collation != "utf8mb4_bin" {
		t.Fatal("normal config did not produce isolated pinned session", err)
	}
	restored := owned
	restored.Username, restored.Collation = normal.Username, normal.Collation
	if restored != normal || normal.Username != "kelin" || normal.Collation != "utf8mb4_general_ci" {
		t.Fatal("unrelated fields or normal configuration changed")
	}
	for _, edit := range []func(*config.MySQL){func(c *config.MySQL) { c.Host = "localhost" }, func(c *config.MySQL) { c.Port++ }, func(c *config.MySQL) { c.Database = "other" }, func(c *config.MySQL) { c.Username = "root" }, func(c *config.MySQL) { c.PasswordEnv = "OTHER" }, func(c *config.MySQL) { c.Charset = "utf8" }, func(c *config.MySQL) { c.Collation = "utf8mb4_bin" }} {
		bad := normal
		edit(&bad)
		if _, err := pubOwnedConnectionConfig(bad); err == nil {
			t.Fatal("unpinned normal config admitted")
		}
	}
}

func TestNewBBSPubOwnedStaticScope(t *testing.T) {
	good := "kelin_bbs_pub_mysql_00000000000000000000000000000000"
	if !pubOwnedName.MatchString(good) {
		t.Fatal("exact new owner rejected")
	}
	for _, bad := range []string{"kelin", "kelin_bbs_admin_mysql_00000000000000000000000000000000", good + "_tail", strings.ToUpper(good), "kelin_bbs_pub_mysql_0000000000000000", "kelin_bbs_pub_mysql_00000000000000000123456789abcdeg"} {
		if pubOwnedName.MatchString(bad) {
			t.Fatal("unsafe/foreign owner accepted", bad)
		}
	}
	source := &pubOwnedGuard{Catalog: "kelin", Rules: pubOwnedSourceRules(), MetadataCatalogs: map[string]bool{"kelin": true}}
	owned := &pubOwnedGuard{Catalog: good, Rules: pubOwnedSourceRules(), MetadataCatalogs: map[string]bool{good: true}}
	for _, g := range []*pubOwnedGuard{source, owned} {
		for _, q := range []string{"UPDATE `wap_bbs` SET `book_pub`='12'", "DELETE FROM `wap_bbs`", "TRUNCATE TABLE `wap_bbs`", "ALTER TABLE `wap_bbs` ADD x int", "GRANT SELECT ON *.* TO root", "INSERT INTO `kelin`.`wap_bbs` (`id`) VALUES (?)", "DROP DATABASE `kelin`", "USE `kelin`", "SELECT * FROM `other`.`wap_bbs`", "SET GLOBAL general_log=1"} {
			if err := g.args(q, nil, true); err == nil {
				t.Fatal("forbidden SQL accepted", q)
			}
		}
		for _, args := range [][]driver.NamedValue{nil, pubOwnedNamed([]driver.Value{"other", "wap_bbs"}), pubOwnedNamed([]driver.Value{g.Catalog, "users"}), pubOwnedNamed([]driver.Value{g.Catalog, "wap_bbs", int64(1)})} {
			if err := g.args(pubOwnedColumnsSQL, args, false); err == nil {
				t.Fatal("metadata parameter scope escaped", args)
			}
		}
		if err := g.args(pubOwnedColumnsSQL, pubOwnedNamed([]driver.Value{g.Catalog, "wap_bbs"}), false); err != nil {
			t.Fatal("permitted complete metadata rejected", err)
		}
	}
	if err := source.args(pubOwnedColumnsSQL, pubOwnedNamed([]driver.Value{good, "class"}), false); err == nil {
		t.Fatal("source witness metadata broadened to owned without permission")
	}
	if err := owned.args(pubOwnedColumnsSQL, pubOwnedNamed([]driver.Value{"kelin", "class"}), false); err == nil {
		t.Fatal("owned candidate metadata escaped back to source")
	}
	fake := &pubOwnedConn{}
	if _, err := fake.Begin(); err == nil {
		t.Fatal("transaction allowed")
	}
	if _, err := fake.BeginTx(context.Background(), driver.TxOptions{}); err == nil {
		t.Fatal("context transaction allowed")
	}
	connector := &pubOwnedConnector{}
	connector.Attempted.Store(true)
	if _, err := connector.Connect(context.Background()); err == nil {
		t.Fatal("reconnection reached real connector")
	}
}

func TestNewBBSPubOwnedStaticManifest(t *testing.T) {
	good := pubOwnedManifest{Version: 1, Scope: pubOwnedScope, Nonce: "00000000000000000000000000000000", ApprovalReference: "explicit current human owned-forum fixture authorization", Config: `E:\kelin-go\config\local.yaml`, BundleSHA256: sql80resources.OriginalBundleSHA256, Sequence: `E:\kelin-go\internal\repository\testdata\sql_wap_bbs_pub_sequence_v1.json`, SequenceSHA256: "048E478D18903D560F9A508EC14A006809BFD72BBBA5E8F25BFB3C3157AB6664", Output: `E:\kelin-go\.tools\pub-storage-static-manifest-only`, Modes: []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"}}
	raw, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pubOwnedDecodeManifest(raw); err != nil {
		t.Fatal("valid manifest rejected", err)
	}
	duplicateGood := strings.TrimSuffix(string(raw), "}") + `,"version":1}`
	if _, err = pubOwnedDecodeManifest([]byte(duplicateGood)); err == nil || err.Error() != "duplicate or invalid manifest key" {
		t.Fatal("complete valid manifest with same-value duplicate key admitted", err)
	}
	for _, bad := range [][]byte{append(slices.Clone(raw), []byte(" {}")...), append(slices.Clone(raw), []byte(" null")...), []byte(`{"version":1,"version":1}`), []byte(`[]`)} {
		if _, err = pubOwnedDecodeManifest(bad); err == nil {
			t.Fatal("duplicate/trailing/nonobject manifest accepted")
		}
	}
	for _, edit := range []func(*pubOwnedManifest){func(m *pubOwnedManifest) { m.Config = `C:\other\local.yaml` }, func(m *pubOwnedManifest) { m.Sequence = `C:\saved\other.json` }, func(m *pubOwnedManifest) { m.Output = `E:\kelin-go\.tools-foreign\output` }, func(m *pubOwnedManifest) { m.Scope = "owned-bbs-admin-storage-only" }, func(m *pubOwnedManifest) { m.Modes = []string{"STRICT_TRANS_TABLES"} }, func(m *pubOwnedManifest) { m.ApprovalReference = "" }, func(m *pubOwnedManifest) { m.BundleSHA256 = strings.Repeat("0", 64) }} {
		copy := good
		edit(&copy)
		bad, _ := json.Marshal(copy)
		if _, err = pubOwnedDecodeManifest(bad); err == nil {
			t.Fatal("manifest scope/path/profile mutation admitted", copy)
		}
	}
	unknown := strings.TrimSuffix(string(raw), "}") + `,"runtime_bundle_path":"C:\\not-allowed\\bundle.json"}`
	if _, err = pubOwnedDecodeManifest([]byte(unknown)); err == nil {
		t.Fatal("unknown/runtime path manifest field admitted")
	}
}

func TestNewBBSPubOwnedStaticSeedsAndUTF16(t *testing.T) {
	for _, spec := range []struct {
		Path  string
		Row   map[string]any
		Count int
	}{{"testdata/wap_index_edit_class_ddl.txt", pubOwnedBaseClass(), 29}, {"testdata/mysql_wap_bbs_xinuhan_ddl.txt", pubOwnedBaseBBS(1, "12", 1, 1, 0, 601, int64(7)), 33}} {
		raw, err := os.ReadFile(spec.Path)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "`") {
				continue
			}
			end := strings.Index(line[1:], "`")
			if end < 0 {
				t.Fatal("DDL column shape")
			}
			name := line[1 : end+1]
			if seen[name] {
				t.Fatal("duplicate physical column", name)
			}
			seen[name] = true
			if _, ok := spec.Row[name]; !ok {
				t.Fatal("complete explicit seed omitted original column", name)
			}
		}
		if len(seen) != spec.Count || len(spec.Row) != spec.Count {
			t.Fatal("complete physical seed count differs", spec.Path)
		}
	}
	for _, units := range []legacy.Text{nil, {}, {'1', '2'}, {0, '1', 0, '2'}, {0xFF11, 0xFF12}, {0xD83D, 0xDE00, '1', '2'}, legacy.TextFromString(strings.Repeat("1", 50))} {
		value, err := pubOwnedUTF8(units)
		if err != nil {
			t.Fatal(err)
		}
		if units == nil {
			if value != nil {
				t.Fatal("NULL seed conflated with empty")
			}
		} else if text, ok := value.(string); !ok || !reflect.DeepEqual(legacy.TextFromString(text), units) {
			t.Fatal("seed UTF16 roundtrip differs", units)
		}
	}
	for _, bad := range []legacy.Text{{0xD800}, {0xDC00}, {0xD800, '1'}, {0xD800, 0xD800}, legacy.TextFromString(strings.Repeat("1", 51)), legacy.TextFromString(strings.Repeat("\U0001f600", 26))} {
		if _, err := pubOwnedUTF8(bad); err == nil {
			t.Fatal("unpaired or over50 UTF16 fixture admitted", bad)
		}
	}
}

func pubOwnedStaticTransitionTable(t *testing.T) (pubOwnedTable, pubOwnedTableState) {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_bbs_xinuhan_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	state := pubOwnedTableState{DDL: strings.TrimSpace(string(raw)), MetadataAllocator: sql.NullString{String: "999", Valid: true}}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "`") {
			continue
		}
		end := strings.Index(line[1:], "`") + 1
		if end <= 0 {
			t.Fatal("static original physical column shape")
		}
		name := line[1:end]
		tokens := strings.Fields(line[end+1:])
		if len(tokens) == 0 {
			t.Fatal("static physical type missing")
		}
		physical := strings.TrimSuffix(tokens[0], ",")
		kind := strings.Split(physical, "(")[0]
		col := make([]sql.NullString, 16)
		set := func(i int, value string) { col[i] = sql.NullString{String: value, Valid: true} }
		set(0, name)
		set(1, strconv.Itoa(len(state.Names)+1))
		set(3, "YES")
		if strings.Contains(line, " NOT NULL") {
			set(3, "NO")
		}
		set(4, kind)
		set(12, physical)
		set(15, "")
		if strings.Contains(line, " AUTO_INCREMENT") {
			set(13, "UNI")
			set(14, "auto_increment")
		}
		if kind == "varchar" || kind == "longtext" {
			set(10, "utf8mb4")
			set(11, "utf8mb4_bin")
			if kind == "varchar" {
				set(5, strings.TrimSuffix(strings.TrimPrefix(physical, "varchar("), ")"))
			}
		}
		if kind == "datetime" {
			set(9, "0")
			if physical == "datetime(3)" {
				set(9, "3")
			}
		}
		state.Names = append(state.Names, name)
		state.Columns = append(state.Columns, col)
	}
	if len(state.Names) != 33 {
		t.Fatal("transition control must use all original 33 physical columns")
	}
	if err := pubOwnedObserveAllocator(&state, "id"); err != nil || state.EffectiveAllocator != "21" {
		t.Fatal("static original SHOW allocator control", err)
	}
	return pubOwnedTable{Name: "wap_bbs", Key: "id", DDL: state.DDL, Names: slices.Clone(state.Names), Columns: pubOwnedCloneTableState(state).Columns}, state
}
func pubOwnedStaticExplicitRow(t *testing.T, tab pubOwnedTable, seed map[string]any) []sql.NullString {
	t.Helper()
	row := make([]sql.NullString, len(tab.Names))
	// Reference rows use the explicit fixed seed text, not the admission builder.
	for i, name := range tab.Names {
		value, found := seed[name]
		if !found {
			t.Fatal("static explicit row omitted physical column", name)
		}
		switch value := value.(type) {
		case nil:
		case int64:
			row[i] = sql.NullString{String: strconv.FormatInt(value, 10), Valid: true}
		case string:
			row[i] = sql.NullString{String: value, Valid: true}
		default:
			t.Fatal("unsupported static seed type")
		}
	}
	return row
}
func TestNewBBSPubOwnedStaticStateTransitions(t *testing.T) {
	tab, baseline := pubOwnedStaticTransitionTable(t)
	seed := pubOwnedBaseBBS(22, "1\x00\u0e4c2", 1, 1, 0, 601, int64(7))
	valid := pubOwnedCloneTableState(baseline)
	valid.DDL = strings.Replace(valid.DDL, "AUTO_INCREMENT=21", "AUTO_INCREMENT=23", 1)
	valid.Allocator, valid.EffectiveAllocator = "23", "23"
	valid.MetadataAllocator = sql.NullString{String: "1", Valid: true}
	valid.Rows = [][]sql.NullString{pubOwnedStaticExplicitRow(t, tab, seed)}
	newOwner := func(t *testing.T) *pubOwnedLife {
		t.Helper()
		o := &pubOwnedLife{Source: pubOwnedState{tab.Name: pubOwnedCloneTableState(baseline)}}
		if err := o.admitClone(tab, pubOwnedCloneTableState(baseline)); err != nil {
			t.Fatal("valid full empty clone rejected", err)
		}
		return o
	}
	t.Run("valid-full33-transition-and-cache-only-drift", func(t *testing.T) {
		o := newOwner(t)
		if err := o.admitInsert(tab, seed, pubOwnedCloneTableState(valid)); err != nil {
			t.Fatal("valid explicit NUL/NULL/date0/date3 transition rejected", err)
		}
		if !pubOwnedSameTable(o.LastConfirmed[tab.Name], valid) || !o.KnownDDL[tab.Name][pubOwnedDDLShape(valid.DDL)] {
			t.Fatal("valid transition not confirmed")
		}
		lowSeed := pubOwnedBaseBBS(10, "", 1, 1, 0, 601, int64(7))
		second := pubOwnedCloneTableState(valid)
		second.Rows = [][]sql.NullString{pubOwnedStaticExplicitRow(t, tab, lowSeed), slices.Clone(valid.Rows[0])}
		second.MetadataAllocator = sql.NullString{}
		if err := o.admitInsert(tab, lowSeed, second); err != nil {
			t.Fatal("lower explicit key incorrectly advances allocator or cache rejected", err)
		}
		if o.LastConfirmed[tab.Name].EffectiveAllocator != "23" || len(o.LastConfirmed[tab.Name].Rows) != 2 {
			t.Fatal("max(old,key+1) or numeric row ordering differs")
		}
	})
	t.Run("previous-confirmed-row-cannot-disappear-or-change", func(t *testing.T) {
		lowSeed := pubOwnedBaseBBS(10, "", 1, 1, 0, 601, int64(7))
		for _, change := range []string{"missing-previous", "changed-previous"} {
			o := newOwner(t)
			if err := o.admitInsert(tab, seed, pubOwnedCloneTableState(valid)); err != nil {
				t.Fatal("valid previous row rejected", err)
			}
			bad := pubOwnedCloneTableState(valid)
			bad.Rows = [][]sql.NullString{pubOwnedStaticExplicitRow(t, tab, lowSeed), slices.Clone(valid.Rows[0])}
			if change == "missing-previous" {
				bad.Rows = bad.Rows[:1]
			} else {
				bad.Rows[1][3].String = "unknown previous title"
			}
			if err := o.admitInsert(tab, lowSeed, bad); err == nil || !pubOwnedSameTable(o.LastConfirmed[tab.Name], valid) {
				t.Fatal("previous confirmed row washed into a new baseline", change, err)
			}
		}
	})
	t.Run("absent-SHOW-default-derived-only-from-declared-key", func(t *testing.T) {
		initial := pubOwnedCloneTableState(baseline)
		initial.DDL = strings.Replace(initial.DDL, " AUTO_INCREMENT=21", "", 1)
		if err := pubOwnedObserveAllocator(&initial, "id"); err != nil || initial.AllocatorPresent || initial.EffectiveAllocator != "1" {
			t.Fatal("declared allocator absent SHOW observation", err)
		}
		localTable := tab
		localTable.DDL = initial.DDL
		o := &pubOwnedLife{Source: pubOwnedState{tab.Name: initial}}
		if err := o.admitClone(localTable, initial); err != nil {
			t.Fatal("valid absent-SHOW clone rejected", err)
		}
		one := pubOwnedBaseBBS(1, "12", 1, 1, 0, 601, int64(7))
		observed := pubOwnedCloneTableState(initial)
		observed.DDL = strings.Replace(initial.DDL, "ENGINE=InnoDB", "ENGINE=InnoDB AUTO_INCREMENT=2", 1)
		observed.AllocatorPresent, observed.Allocator, observed.EffectiveAllocator = true, "2", "2"
		observed.Rows = [][]sql.NullString{pubOwnedStaticExplicitRow(t, tab, one)}
		if err := o.admitInsert(localTable, one, observed); err != nil {
			t.Fatal("independent absent-SHOW to explicit next2 transition", err)
		}
		undeclared := pubOwnedCloneTableState(initial)
		undeclared.Columns[0][14] = sql.NullString{}
		if err := pubOwnedObserveAllocator(&undeclared, "id"); err == nil {
			t.Fatal("default1 guessed without declared unique auto key")
		}
	})
	mutations := []struct {
		name string
		edit func(*pubOwnedTableState)
	}{
		{"extra-row", func(s *pubOwnedTableState) {
			s.Rows = append(s.Rows, pubOwnedStaticExplicitRow(t, tab, pubOwnedBaseBBS(33, "12", 1, 1, 0, 601, int64(7))))
		}},
		{"missing-row", func(s *pubOwnedTableState) { s.Rows = nil }},
		{"tampered-row", func(s *pubOwnedTableState) { s.Rows[0][3].String = "unknown title" }},
		{"unknown-allocator999", func(s *pubOwnedTableState) {
			s.DDL = strings.Replace(s.DDL, "AUTO_INCREMENT=23", "AUTO_INCREMENT=999", 1)
			s.Allocator, s.EffectiveAllocator = "999", "999"
		}},
		{"other-DDL", func(s *pubOwnedTableState) { s.DDL = strings.Replace(s.DDL, "ENGINE=InnoDB", "ENGINE=MyISAM", 1) }},
		{"other-metadata", func(s *pubOwnedTableState) { s.Columns[3][11].String = "utf8mb4_general_ci" }},
		{"NULL-became-empty", func(s *pubOwnedTableState) {
			for i, name := range s.Names {
				if name == "whylock" {
					s.Rows[0][i] = sql.NullString{Valid: true}
				}
			}
		}},
		{"datetime3-not-physical-output", func(s *pubOwnedTableState) {
			for i, name := range s.Names {
				if name == "reDate" {
					s.Rows[0][i].String = "2026-01-03 04:05:06.003000"
				}
			}
		}},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			o := newOwner(t)
			before := pubOwnedCloneTableState(o.LastConfirmed[tab.Name])
			bad := pubOwnedCloneTableState(valid)
			mutation.edit(&bad)
			if err := o.admitInsert(tab, seed, bad); err == nil {
				t.Fatal("unknown observed state admitted", mutation.name)
			}
			if !pubOwnedSameTable(before, o.LastConfirmed[tab.Name]) || len(o.KnownDDL[tab.Name]) != 1 {
				t.Fatal("rejected observation polluted confirmed state/DDL allowlist")
			}
		})
	}
	t.Run("no-confirmed-clone-or-unknown-initial-state", func(t *testing.T) {
		o := &pubOwnedLife{}
		if err := o.admitInsert(tab, seed, valid); err == nil || o.LastConfirmed != nil || o.KnownDDL != nil {
			t.Fatal("INSERT unknown baseline was admitted")
		}
		for _, changed := range []string{"rows", "allocator", "DDL", "metadata"} {
			bad := pubOwnedCloneTableState(baseline)
			switch changed {
			case "rows":
				bad.Rows = [][]sql.NullString{pubOwnedStaticExplicitRow(t, tab, seed)}
			case "allocator":
				bad.DDL = strings.Replace(bad.DDL, "AUTO_INCREMENT=21", "AUTO_INCREMENT=999", 1)
			case "DDL":
				bad.DDL = strings.Replace(bad.DDL, "ENGINE=InnoDB", "ENGINE=MyISAM", 1)
			case "metadata":
				bad.Columns[3][11].String = "unknown"
			}
			owner := &pubOwnedLife{Source: pubOwnedState{tab.Name: baseline}}
			if err := owner.admitClone(tab, bad); err == nil || owner.LastConfirmed != nil || owner.KnownDDL != nil {
				t.Fatal("unknown initial clone accepted", changed)
			}
		}
	})
	t.Run("independent-physical-datetime-and-null-normalization", func(t *testing.T) {
		for i, name := range tab.Names {
			switch name {
			case "book_date":
				cell, err := pubOwnedExpectedStoredCell(name, tab.Columns[i], "2026-01-02 03:04:00.000")
				if err != nil || cell.String != "2026-01-02 03:04:00" {
					t.Fatal("datetime0 canonical output", cell, err)
				}
				if _, err = pubOwnedExpectedStoredCell(name, tab.Columns[i], "2026-01-02 03:04:00.001"); err == nil {
					t.Fatal("unproved datetime0 rounding accepted")
				}
			case "reDate":
				cell, err := pubOwnedExpectedStoredCell(name, tab.Columns[i], "2026-01-03 04:05:06.003000")
				if err != nil || cell.String != "2026-01-03 04:05:06.003" {
					t.Fatal("datetime3 canonical output", cell, err)
				}
				if _, err = pubOwnedExpectedStoredCell(name, tab.Columns[i], "2026-01-03 04:05:06.0031"); err == nil {
					t.Fatal("unproved datetime3 rounding accepted")
				}
			case "whylock":
				cell, err := pubOwnedExpectedStoredCell(name, tab.Columns[i], nil)
				if err != nil || cell.Valid {
					t.Fatal("NULL became empty", cell, err)
				}
			}
		}
	})
}
