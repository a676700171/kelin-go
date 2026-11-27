// Opt-in read-only diagnosis of the normal public Count and Page boundary.
package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const ndScope = "normal-public-pub-diagnostic-v1"
const ndConfigPath = `E:\kelin-go\config\local.yaml`
const ndDDLPath = `E:\kelin-go\.tools\bbs-pub-storage-config-recovery-20261106\before-protection\before-wap_bbs-ddl.txt`
const ndDDLHash = "4BFFCB9A6BE5B72C62A2A87F3768A68B41C70610FF4CA7A4F12DD1F9D268FC58"
const ndCondition = " ischeck=0 and userid=1000 and book_pub='1000'"
const ndFields = "book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,isdown,hangbiaoshi,freeMoney"
const ndIdentitySQL = "SELECT DATABASE(),CURRENT_USER(),@@server_uuid,@@port,CONNECTION_ID(),@@character_set_client,@@character_set_connection,@@character_set_results,@@collation_connection,@@session.sql_mode,@@session.time_zone,@@session.autocommit"
const ndColumnsSQL = "SELECT COLUMN_NAME,ORDINAL_POSITION,COLUMN_DEFAULT,IS_NULLABLE,DATA_TYPE,CHARACTER_MAXIMUM_LENGTH,CHARACTER_OCTET_LENGTH,NUMERIC_PRECISION,NUMERIC_SCALE,DATETIME_PRECISION,CHARACTER_SET_NAME,COLLATION_NAME,COLUMN_TYPE,COLUMN_KEY,EXTRA,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY ORDINAL_POSITION"

type ndError struct {
	Type                string    `json:"type"`
	Text                string    `json:"text"`
	NativeNumber        *uint16   `json:"native_number"`
	CompatibilityNumber *int      `json:"compatibility_number"`
	Pending             bool      `json:"pending"`
	PendingStage        string    `json:"pending_stage"`
	Causes              []ndCause `json:"cause_chain"`
	CauseChainTruncated bool      `json:"cause_chain_truncated"`
}

type ndCause struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func ndErrorOf(err error) *ndError {
	if err == nil {
		return nil
	}
	r := &ndError{Type: fmt.Sprintf("%T", err), Text: err.Error()}
	queue := []error{err}
	for len(queue) != 0 && len(r.Causes) < 64 {
		cause := queue[0]
		queue = queue[1:]
		if cause == nil {
			continue
		}
		r.Causes = append(r.Causes, ndCause{Type: fmt.Sprintf("%T", cause), Text: cause.Error()})
		if joined, ok := cause.(interface{ Unwrap() []error }); ok {
			queue = append(queue, joined.Unwrap()...)
		} else if single, ok := cause.(interface{ Unwrap() error }); ok {
			queue = append(queue, single.Unwrap())
		}
	}
	r.CauseChainTruncated = len(queue) != 0
	var native *mysql.MySQLError
	if errors.As(err, &native) {
		n := native.Number
		r.NativeNumber = &n
	}
	var compatible *WAPBBSListSQLError
	if errors.As(err, &compatible) {
		n := compatible.Number
		r.CompatibilityNumber = &n
	}
	r.Pending = errors.Is(err, ErrWAPBBSListStoragePending) || errors.Is(err, auth.ErrWAPBootstrapPending)
	if r.Pending {
		r.PendingStage = err.Error()
	}
	return r
}

type ndCell struct {
	Kind  string `json:"kind"`
	Null  bool   `json:"sql_null"`
	Value any    `json:"value"`
}

func ndCellOf(value any) ndCell {
	r := ndCell{Kind: fmt.Sprintf("%T", value), Null: value == nil, Value: value}
	if b, ok := value.([]byte); ok {
		r.Value = append([]byte{}, b...)
	}
	return r
}

func ndText(c ndCell) string {
	if c.Null {
		return "<SQL NULL>"
	}
	if b, ok := c.Value.([]byte); ok {
		return string(b)
	}
	return fmt.Sprint(c.Value)
}

type ndType struct {
	Name              string `json:"name"`
	DatabaseType      string `json:"database_type"`
	ScanType          string `json:"scan_type"`
	Length            int64  `json:"length"`
	LengthAvailable   bool   `json:"length_available"`
	Nullable          bool   `json:"nullable"`
	NullableAvailable bool   `json:"nullable_available"`
	Precision         int64  `json:"precision"`
	Scale             int64  `json:"scale"`
	DecimalAvailable  bool   `json:"decimal_available"`
}

type ndAdmission struct {
	Phase                  string    `json:"phase"`
	At                     time.Time `json:"at"`
	SQL                    string    `json:"sql"`
	Allowed                bool      `json:"allowed"`
	Identity               []string  `json:"identity"`
	Error                  *ndError  `json:"error"`
	IdentityQueryAttempted bool      `json:"identity_query_attempted"`
	IdentityRowsReturned   bool      `json:"identity_rows_returned"`
	IdentityConsumed       bool      `json:"identity_consumed"`
	IdentityCloseError     *ndError  `json:"identity_close_error"`
}

type ndGuard struct {
	mu             sync.Mutex
	phase          string
	allowed        map[string]bool
	first          []string
	admissions     []ndAdmission
	identityBroken bool
}

func (g *ndGuard) mark(phase string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.phase = phase
	return len(g.admissions)
}

func (g *ndGuard) take() []ndAdmission {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]ndAdmission(nil), g.admissions...)
}

func (g *ndGuard) usable() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return !g.identityBroken
}

func (g *ndGuard) check(ctx context.Context, conn driver.Conn, query string) (result error) {
	g.mu.Lock()
	r := ndAdmission{Phase: g.phase, At: time.Now().UTC(), SQL: query, Allowed: query == "" || g.allowed[query]}
	broken := g.identityBroken
	g.mu.Unlock()
	defer func() {
		r.Error = ndErrorOf(result)
		g.mu.Lock()
		// The Close defer runs first, so a failed identity read cannot be retried
		// on a replacement session during the deferred protection reads.
		if r.Allowed && result != nil {
			g.identityBroken = true
		}
		g.admissions = append(g.admissions, r)
		g.mu.Unlock()
	}()
	if !r.Allowed {
		return errors.New("diagnostic guard forbids SQL before execution")
	}
	if broken {
		return errors.New("diagnostic original session lost; no reconnect or retry")
	}
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("normal inner connector lacks QueryerContext")
	}
	r.IdentityQueryAttempted = true
	rows, err := reader.QueryContext(ctx, ndIdentitySQL, nil)
	if err != nil {
		return err
	}
	r.IdentityRowsReturned = true
	defer func() {
		closeErr := rows.Close()
		r.IdentityCloseError = ndErrorOf(closeErr)
		result = errors.Join(result, closeErr)
	}()
	if len(rows.Columns()) != 12 {
		return errors.New("normal actual identity columns differ")
	}
	values := make([]driver.Value, 12)
	if err := rows.Next(values); err != nil {
		return err
	}
	for _, value := range values {
		r.Identity = append(r.Identity, ndText(ndCellOf(value)))
	}
	if err := rows.Next(values); err != io.EOF {
		return errors.New("normal identity is not exactly one row")
	}
	r.IdentityConsumed = true
	id := r.Identity
	if id[0] != "kelin" || id[1] != "kelin@localhost" || id[2] != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || id[3] != "13306" || id[4] == "0" || id[4] == "<SQL NULL>" || id[5] != "utf8mb4" || id[6] != "utf8mb4" || id[7] != "utf8mb4" || id[8] != "utf8mb4_general_ci" || id[11] != "1" {
		g.mu.Lock()
		g.identityBroken = true
		g.mu.Unlock()
		return errors.New("normal actual database/session identity differs")
	}
	if n, err := strconv.ParseUint(id[4], 10, 64); err != nil || n == 0 {
		return errors.New("normal physical connection ID invalid")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.first == nil {
		g.first = slices.Clone(id)
	}
	if !slices.Equal(g.first, id) {
		g.identityBroken = true
		return errors.New("normal physical connection/session changed; no replacement accepted")
	}
	return nil
}

type ndRaw struct {
	Name                       string      `json:"name"`
	IndependentOfPublic        bool        `json:"independent_of_public"`
	SeparateSnapshot           bool        `json:"separate_snapshot"`
	SQL                        string      `json:"sql"`
	Args                       []ndCell    `json:"arguments"`
	Start                      time.Time   `json:"started_at"`
	End                        time.Time   `json:"ended_at"`
	GuardFirst                 int         `json:"guard_first"`
	GuardLast                  int         `json:"guard_last"`
	PhysicalIdentities         [][]string  `json:"physical_identities"`
	ConnectionAcquireAttempted bool        `json:"connection_acquire_attempted"`
	ConnectionAcquireError     *ndError    `json:"connection_acquire_error"`
	QueryContextAttempts       int         `json:"actual_database_sql_query_context_attempts"`
	InternalDriverQueryCount   *int        `json:"internal_driver_query_count_unobserved"`
	QueryError                 *ndError    `json:"query_error"`
	RowsReturned               bool        `json:"rows_returned"`
	Columns                    []string    `json:"columns"`
	Types                      []ndType    `json:"column_types"`
	MetadataError              *ndError    `json:"metadata_error"`
	NextCalls                  int         `json:"next_calls"`
	ScanCalls                  int         `json:"scan_calls"`
	ScanError                  *ndError    `json:"scan_error"`
	Rows                       [][]ndCell  `json:"copied_driver_rows"`
	RowsError                  *ndError    `json:"rows_error"`
	CloseAttempted             bool        `json:"rows_close_attempted"`
	CloseError                 *ndError    `json:"rows_close_error"`
	ConnectionReturnError      *ndError    `json:"connection_return_error"`
	Error                      *ndError    `json:"error"`
	StatsBefore                sql.DBStats `json:"stats_before"`
	StatsAfter                 sql.DBStats `json:"stats_after"`
}

func ndQuery(ctx context.Context, db *sql.DB, g *ndGuard, name, query string, witness bool, args ...any) (r ndRaw, result error) {
	r = ndRaw{Name: name, SQL: query, IndependentOfPublic: witness, SeparateSnapshot: witness, Start: time.Now().UTC(), StatsBefore: db.Stats(), Rows: make([][]ndCell, 0)}
	for _, value := range args {
		r.Args = append(r.Args, ndCellOf(value))
	}
	r.GuardFirst = g.mark(name)
	var conn *sql.Conn
	var rows *sql.Rows
	defer func() {
		if rows != nil {
			r.RowsError = ndErrorOf(rows.Err())
			result = errors.Join(result, rows.Err())
			r.CloseAttempted = true
			err := rows.Close()
			r.CloseError = ndErrorOf(err)
			result = errors.Join(result, err)
		}
		if conn != nil {
			err := conn.Close()
			r.ConnectionReturnError = ndErrorOf(err)
			result = errors.Join(result, err)
		}
		admissions := g.take()
		r.GuardLast = len(admissions)
		for _, a := range admissions[r.GuardFirst:r.GuardLast] {
			if a.Identity != nil {
				r.PhysicalIdentities = append(r.PhysicalIdentities, slices.Clone(a.Identity))
			}
		}
		r.StatsAfter = db.Stats()
		if r.StatsAfter.InUse != 0 {
			result = errors.Join(result, errors.New("raw query left pool InUse nonzero"))
		}
		r.End = time.Now().UTC()
		r.Error = ndErrorOf(result)
	}()
	if !g.usable() {
		return r, errors.New("diagnostic original session unavailable; connection acquisition not attempted")
	}
	r.ConnectionAcquireAttempted = true
	var err error
	conn, err = db.Conn(ctx)
	if err != nil {
		g.mu.Lock()
		g.identityBroken = true
		g.mu.Unlock()
		r.ConnectionAcquireError = ndErrorOf(err)
		return r, err
	}
	r.QueryContextAttempts++
	rows, err = conn.QueryContext(ctx, query, args...)
	if err != nil {
		r.QueryError = ndErrorOf(err)
		return r, err
	}
	r.RowsReturned = true
	r.Columns, err = rows.Columns()
	if err != nil {
		r.MetadataError = ndErrorOf(err)
		return r, err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		r.MetadataError = ndErrorOf(err)
		return r, err
	}
	for _, column := range types {
		x := ndType{Name: column.Name(), DatabaseType: column.DatabaseTypeName()}
		if column.ScanType() != nil {
			x.ScanType = column.ScanType().String()
		}
		x.Length, x.LengthAvailable = column.Length()
		x.Nullable, x.NullableAvailable = column.Nullable()
		x.Precision, x.Scale, x.DecimalAvailable = column.DecimalSize()
		r.Types = append(r.Types, x)
	}
	for {
		r.NextCalls++
		if !rows.Next() {
			break
		}
		values := make([]any, len(r.Columns))
		targets := make([]any, len(values))
		for i := range targets {
			targets[i] = &values[i]
		}
		r.ScanCalls++
		if err := rows.Scan(targets...); err != nil {
			r.ScanError = ndErrorOf(err)
			return r, err
		}
		cells := make([]ndCell, len(values))
		for i, value := range values {
			cells[i] = ndCellOf(value)
		}
		r.Rows = append(r.Rows, cells)
	}
	return r, rows.Err()
}

type ndMethod struct {
	Name                             string         `json:"name"`
	Inputs                           map[string]any `json:"inputs"`
	Invocations                      int            `json:"method_invocations"`
	Start                            time.Time      `json:"started_at"`
	End                              time.Time      `json:"ended_at"`
	GuardFirst                       int            `json:"guard_first"`
	GuardLast                        int            `json:"guard_last"`
	PlannedSQLAdmissions             int            `json:"planned_sql_admissions"`
	PlannedSQLSeen                   bool           `json:"planned_sql_seen"`
	InternalActualQueries            *int           `json:"internal_actual_queries_unobserved"`
	PublicArgsObserved               bool           `json:"public_args_observed"`
	InternalRowsObserved             bool           `json:"internal_rows_observed"`
	SourceBackedSingleQueryInference bool           `json:"source_backed_single_query_inference_not_intercepted"`
	Count                            *int32         `json:"count"`
	MappedLength                     *int           `json:"mapped_length"`
	MappedSliceNil                   bool           `json:"mapped_slice_nil"`
	Error                            *ndError       `json:"actual_public_error"`
	StatsBefore                      sql.DBStats    `json:"stats_before"`
	StatsAfter                       sql.DBStats    `json:"stats_after"`
}

func ndMethodFinish(r *ndMethod, g *ndGuard, db *sql.DB, plannedSQL string, err error) error {
	a := g.take()
	r.GuardLast = len(a)
	for _, x := range a[r.GuardFirst:r.GuardLast] {
		if x.SQL == plannedSQL && x.Allowed && x.Error == nil {
			r.PlannedSQLAdmissions++
		}
	}
	r.PlannedSQLSeen = r.PlannedSQLAdmissions != 0
	r.Error = ndErrorOf(err)
	r.End = time.Now().UTC()
	r.StatsAfter = db.Stats()
	r.SourceBackedSingleQueryInference = err == nil && r.PlannedSQLSeen
	if r.StatsAfter.InUse != 0 {
		return errors.Join(err, errors.New("public return left pool InUse nonzero"))
	}
	if err == nil && !r.PlannedSQLSeen {
		return errors.New("public return lacks matching guarded SQL admission")
	}
	return err
}

func ndCountCall(bll *WAPBBSListBLL) (n int32, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("public Count panic of type %T", p)
		}
	}()
	return bll.GetListCount(legacy.TextFromString(ndCondition))
}

func ndPageCall(bll *WAPBBSListBLL) (rows []*auth.WAPBBSModel, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("public Page panic of type %T", p)
		}
	}()
	return bll.GetListVo(20, 0, legacy.TextFromString(ndCondition), legacy.TextFromString(ndFields), legacy.TextFromString("id"), 0, 1)
}

type ndSnapshot struct {
	Stage     string   `json:"stage"`
	Count     ndRaw    `json:"count"`
	DDL       ndRaw    `json:"ddl"`
	Columns   ndRaw    `json:"columns_33_by_16"`
	Indexes   ndRaw    `json:"indexes"`
	RawRows   ndRaw    `json:"raw_33_columns"`
	Allocator string   `json:"allocator_from_complete_ddl"`
	Complete  bool     `json:"complete"`
	Error     *ndError `json:"error"`
}

func ndSnapshotRead(ctx context.Context, db *sql.DB, g *ndGuard, stage, expectedDDL string) (s ndSnapshot, result error) {
	s.Stage = stage
	defer func() { s.Error = ndErrorOf(result) }()
	var err error
	s.Count, err = ndQuery(ctx, db, g, stage+"-count", "SELECT COUNT(*) FROM `wap_bbs`", false)
	if err != nil {
		return s, err
	}
	if len(s.Count.Rows) != 1 || len(s.Count.Rows[0]) != 1 || ndText(s.Count.Rows[0][0]) != "0" {
		return s, errors.New("normal source COUNT(*) is not exactly zero; stop without fixtures")
	}
	s.DDL, err = ndQuery(ctx, db, g, stage+"-ddl", "SHOW CREATE TABLE `wap_bbs`", false)
	if err != nil {
		return s, err
	}
	if len(s.DDL.Rows) != 1 || len(s.DDL.Rows[0]) != 2 || ndText(s.DDL.Rows[0][1]) != expectedDDL {
		return s, errors.New("normal complete DDL/allocator differs from closed witness")
	}
	allocators := regexp.MustCompile(`\bAUTO_INCREMENT=([0-9]+)\b`).FindAllStringSubmatch(expectedDDL, -1)
	if len(allocators) > 1 {
		return s, errors.New("ambiguous DDL allocator")
	}
	s.Allocator = "1"
	if len(allocators) == 1 {
		s.Allocator = allocators[0][1]
	}
	s.Columns, err = ndQuery(ctx, db, g, stage+"-columns", ndColumnsSQL, false, "kelin", "wap_bbs")
	if err != nil {
		return s, err
	}
	if len(s.Columns.Columns) != 16 || len(s.Columns.Rows) != 33 {
		return s, errors.New("normal column metadata is not 33 by 16")
	}
	pubFound, idFound := false, false
	seen := make(map[string]bool)
	for i, row := range s.Columns.Rows {
		if len(row) != 16 || ndText(row[1]) != strconv.Itoa(i+1) || seen[ndText(row[0])] {
			return s, errors.New("normal full ordered column metadata differs")
		}
		seen[ndText(row[0])] = true
		if ndText(row[0]) == "book_pub" {
			pubFound = row[2].Null && ndText(row[3]) == "YES" && ndText(row[4]) == "varchar" && ndText(row[5]) == "50" && ndText(row[6]) == "200" && ndText(row[10]) == "utf8mb4" && ndText(row[11]) == "utf8mb4_bin"
		}
		if ndText(row[0]) == "id" {
			idFound = strings.Contains(ndText(row[14]), "auto_increment")
		}
	}
	if !pubFound || !idFound {
		return s, errors.New("normal pub storage or allocator column differs")
	}
	s.Indexes, err = ndQuery(ctx, db, g, stage+"-index", "SHOW INDEX FROM `wap_bbs`", false)
	if err != nil {
		return s, err
	}
	if len(s.Indexes.Rows) == 0 {
		return s, errors.New("complete normal index witness unavailable")
	}
	s.RawRows, err = ndQuery(ctx, db, g, stage+"-raw", "SELECT * FROM `wap_bbs` ORDER BY `id`", false)
	if err != nil {
		return s, err
	}
	if len(s.RawRows.Columns) != 33 || len(s.RawRows.Types) != 33 || len(s.RawRows.Rows) != 0 {
		return s, errors.New("raw normal source is not the empty 33-column table")
	}
	for i, name := range s.RawRows.Columns {
		if name != ndText(s.Columns.Rows[i][0]) {
			return s, errors.New("raw source column order differs from metadata")
		}
	}
	s.Complete = true
	return s, nil
}

func ndRawSame(a, b ndRaw) bool {
	return reflect.DeepEqual(a.Columns, b.Columns) && reflect.DeepEqual(a.Types, b.Types) && reflect.DeepEqual(a.Rows, b.Rows)
}
func ndSnapshotsSame(a, b ndSnapshot) bool {
	return a.Complete && b.Complete && a.Allocator == b.Allocator && ndRawSame(a.Count, b.Count) && ndRawSame(a.DDL, b.DDL) && ndRawSame(a.Columns, b.Columns) && ndRawSame(a.Indexes, b.Indexes) && ndRawSame(a.RawRows, b.RawRows)
}

type ndPin struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}
type ndPrepare struct {
	Complete         bool    `json:"complete"`
	Scope            string  `json:"scope"`
	ConfigSHA256     string  `json:"config_sha256"`
	Pins             []ndPin `json:"pins"`
	Executable       string  `json:"executable"`
	ExecutableSHA256 string  `json:"executable_sha256"`
	NoDB             bool    `json:"no_db_http_or_credentials_in_prepare"`
}

type ndProtectorConfirmation struct {
	Complete    bool    `json:"complete"`
	Scope       string  `json:"scope"`
	WAPBBSEmpty bool    `json:"wap_bbs_empty"`
	FileCount   int     `json:"file_count"`
	Files       []ndPin `json:"files"`
}

func ndCheckProtector(out string) error {
	path := filepath.Join(out, "before-protection-validation.json")
	if err := ndCheckHash(path, os.Getenv("KELIN_TEST_NORMAL_PUBLIC_PROTECTION_SHA256")); err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var confirmation ndProtectorConfirmation
	if err := json.Unmarshal(b, &confirmation); err != nil {
		return err
	}
	if !confirmation.Complete || confirmation.Scope != ndScope || !confirmation.WAPBBSEmpty || confirmation.FileCount != 90 || len(confirmation.Files) != 90 {
		return errors.New("fresh complete before90 and empty wap_bbs interlock absent")
	}
	dir := filepath.Join(out, "before-protection")
	if err := ndPlain(dir, true); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 90 {
		return errors.New("before90 membership changed")
	}
	seen := make(map[string]bool)
	for _, pin := range confirmation.Files {
		if filepath.Dir(pin.Path) != dir || seen[pin.Path] {
			return errors.New("before90 file scope or uniqueness differs")
		}
		seen[pin.Path] = true
		if err := ndCheckHash(pin.Path, pin.SHA256); err != nil {
			return err
		}
	}
	for _, entry := range entries {
		if entry.IsDir() || !seen[filepath.Join(dir, entry.Name())] {
			return errors.New("before90 contains unknown member")
		}
	}
	return nil
}

func ndPlain(path string, directory bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.IsDir() != directory {
		return errors.New("diagnostic path kind differs")
	}
	for current := filepath.Clean(path); ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("diagnostic reparse/symlink path forbidden")
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return nil
}

func ndHash(path string) (string, error) {
	if err := ndPlain(path, false); err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%X", sha256.Sum256(b)), nil
}

func ndCheckHash(path, hash string) error {
	if !regexp.MustCompile(`^[A-F0-9]{64}$`).MatchString(hash) {
		return errors.New("diagnostic pin is not uppercase SHA256")
	}
	actual, err := ndHash(path)
	if err != nil {
		return err
	}
	if actual != hash {
		return fmt.Errorf("reviewed nonsecret input changed: %s", path)
	}
	return nil
}

func ndOutputScope(out string) bool {
	return filepath.Dir(out) == `E:\kelin-go\.tools` && regexp.MustCompile(`^bbs-pub-normal-public-[a-f0-9]{32}$`).MatchString(filepath.Base(out))
}

func ndSave(out, leaf string, value any) error {
	if filepath.Base(leaf) != leaf {
		return errors.New("diagnostic output leaf escaped")
	}
	if err := ndPlain(out, true); err != nil {
		return err
	}
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(out, leaf), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(append(b, '\n'))
	return errors.Join(writeErr, f.Close())
}

type ndReceipt struct {
	Scope                    string        `json:"scope"`
	Complete                 bool          `json:"complete"`
	Stage                    string        `json:"stage"`
	FirstFailedStage         string        `json:"first_failed_stage"`
	Failure                  *ndError      `json:"failure"`
	Before                   ndSnapshot    `json:"before"`
	After                    ndSnapshot    `json:"after"`
	AfterAttempted           bool          `json:"after_attempted"`
	ProtectionEqual          bool          `json:"normal_snapshot_equal"`
	Methods                  []ndMethod    `json:"public_methods"`
	Witnesses                []ndRaw       `json:"independent_raw_witnesses"`
	Admissions               []ndAdmission `json:"guard_admissions_not_query_completions"`
	CountTransportSQL        string        `json:"count_transport_sql"`
	CountTransportArgs       []ndCell      `json:"count_transport_args"`
	PageTransportSQL         string        `json:"page_transport_sql"`
	PageTransportArgs        []ndCell      `json:"page_transport_args"`
	CountCandidateNames      []string      `json:"count_candidate_names"`
	PageCandidateNames       []string      `json:"page_candidate_names"`
	PageFirst                int32         `json:"page_first"`
	PageLast                 int32         `json:"page_last"`
	CallerPageIndex          int64         `json:"caller_page_index"`
	StateIndex               int64         `json:"state_index_not_dal_page"`
	NamedProviderRetained    bool          `json:"named_provider_retained"`
	ConfigSHA256             string        `json:"config_sha256"`
	PrepareSHA256            string        `json:"prepare_sha256"`
	TerminalPinsVerified     bool          `json:"terminal_input_pins_verified"`
	PoolStats                sql.DBStats   `json:"terminal_pool_stats_before_close"`
	PoolCloseError           *ndError      `json:"pool_close_error"`
	HTTPVerified             bool          `json:"member_http_verified"`
	NativeComparatorVerified bool          `json:"nonempty_native_comparator_verified"`
	AdVisitRenderVerified    bool          `json:"ad_visit_render_verified"`
	WholeGoalComplete        bool          `json:"whole_goal_complete"`
	OriginalFullSuiteExit    int           `json:"original_full_suite_actual_exit"`
}

func ndRun(out string) (receipt ndReceipt, result error) {
	receipt = ndReceipt{Scope: ndScope, Stage: "preflight", CallerPageIndex: 0, StateIndex: -20, OriginalFullSuiteExit: 1}
	if !ndOutputScope(out) {
		return receipt, errors.New("fresh canonical normal-public output required")
	}
	if err := ndPlain(out, true); err != nil {
		return receipt, err
	}
	for _, leaf := range []string{"normal-public-progress-001.json", "normal-public-receipt.json"} {
		if _, err := os.Lstat(filepath.Join(out, leaf)); !os.IsNotExist(err) {
			return receipt, errors.New("diagnostic execution already attempted or state unknown")
		}
	}
	var db *sql.DB
	var guard *ndGuard
	var prepare ndPrepare
	expectedDDL := ""
	progress := 0
	markFailure := func(stage string, err error) {
		if err != nil && receipt.FirstFailedStage == "" {
			receipt.FirstFailedStage = stage
			receipt.Failure = ndErrorOf(err)
		}
	}
	saveProgress := func() error {
		if guard != nil {
			receipt.Admissions = guard.take()
		}
		progress++
		return ndSave(out, fmt.Sprintf("normal-public-progress-%03d.json", progress), receipt)
	}
	defer func() {
		if p := recover(); p != nil {
			result = errors.Join(result, fmt.Errorf("diagnostic panic of type %T", p))
		}
		markFailure(receipt.Stage, result)
		if db != nil {
			receipt.AfterAttempted = true
			afterCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			after, err := ndSnapshotRead(afterCtx, db, guard, "after", expectedDDL)
			cancel()
			receipt.After = after
			result = errors.Join(result, err)
			markFailure("protected-after", err)
			receipt.ProtectionEqual = ndSnapshotsSame(receipt.Before, receipt.After)
			if !receipt.ProtectionEqual {
				result = errors.Join(result, errors.New("normal before/after full snapshot protection did not pass"))
			}
			receipt.PoolStats = db.Stats()
			if receipt.PoolStats.InUse != 0 {
				result = errors.Join(result, errors.New("terminal pool InUse is nonzero"))
			}
			err = db.Close()
			receipt.PoolCloseError = ndErrorOf(err)
			result = errors.Join(result, err)
			receipt.Admissions = guard.take()
		}
		if len(prepare.Pins) != 0 {
			pinErr := error(nil)
			for _, pin := range prepare.Pins {
				pinErr = errors.Join(pinErr, ndCheckHash(pin.Path, pin.SHA256))
			}
			pinErr = errors.Join(pinErr, ndCheckHash(prepare.Executable, prepare.ExecutableSHA256))
			pinErr = errors.Join(pinErr, ndCheckProtector(out))
			receipt.TerminalPinsVerified = pinErr == nil
			result = errors.Join(result, pinErr)
		}
		markFailure("terminal-protection-and-pins", result)
		receipt.Complete = result == nil
		receipt.Failure = ndErrorOf(result)
		result = errors.Join(result, saveProgress())
		if result != nil {
			receipt.Complete = false
			receipt.Failure = ndErrorOf(result)
		}
		result = errors.Join(result, ndSave(out, "normal-public-receipt.json", receipt))
	}()
	if os.Getenv("KELIN_TEST_NORMAL_PUBLIC_CONFIG") != ndConfigPath {
		return receipt, errors.New("normal config path differs")
	}
	preparePath := filepath.Join(out, "prepare.json")
	receipt.PrepareSHA256 = os.Getenv("KELIN_TEST_NORMAL_PUBLIC_PREPARE_SHA256")
	if err := ndCheckHash(preparePath, receipt.PrepareSHA256); err != nil {
		return receipt, err
	}
	b, err := os.ReadFile(preparePath)
	if err != nil {
		return receipt, err
	}
	if err = json.Unmarshal(b, &prepare); err != nil {
		return receipt, err
	}
	if !prepare.Complete || prepare.Scope != ndScope || !prepare.NoDB || prepare.Executable != filepath.Join(out, "normal-public.test.exe") || len(prepare.Pins) == 0 {
		return receipt, errors.New("reviewed Prepare contract differs")
	}
	receipt.ConfigSHA256 = prepare.ConfigSHA256
	for _, pin := range prepare.Pins {
		if err := ndCheckHash(pin.Path, pin.SHA256); err != nil {
			return receipt, err
		}
	}
	if err := ndCheckHash(prepare.Executable, prepare.ExecutableSHA256); err != nil {
		return receipt, err
	}
	if err := ndCheckHash(ndConfigPath, prepare.ConfigSHA256); err != nil {
		return receipt, err
	}
	if err := ndCheckHash(ndDDLPath, ndDDLHash); err != nil {
		return receipt, err
	}
	if err := ndCheckProtector(out); err != nil {
		return receipt, err
	}
	ddl, err := os.ReadFile(ndDDLPath)
	if err != nil {
		return receipt, err
	}
	expectedDDL = strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(string(ddl), "wap_bbs\t"), "\n"), "\r")
	cfg, err := config.Load(ndConfigPath)
	if err != nil {
		return receipt, err
	}
	c := cfg.MySQL
	if c.Host != "127.0.0.1" || c.Port != 13306 || c.Database != "kelin" || c.Username != "kelin" || c.PasswordEnv != "KELIN_MYSQL_PASSWORD" || c.Charset != "utf8mb4" || c.Collation != "utf8mb4_general_ci" {
		return receipt, errors.New("unchanged normal config required")
	}
	if os.Getenv(c.PasswordEnv) == "" {
		return receipt, errors.New("managed normal password environment absent")
	}
	bundle, err := sql80resources.OriginalBundle()
	if err != nil {
		return receipt, err
	}
	countSource := legacy.TextFromString("select count(id) FROM wap_bbs  where " + ndCondition)
	countPlan, err := planWAPBBSListCountWithPub(countSource, bundle)
	if err != nil {
		return receipt, err
	}
	pageInput := WAPBBSPageQuery{Fields: legacy.TextFromString(ndFields), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(ndCondition), TotalCount: 0, PageSize: 20, PageIndex: 0, OrderType: 1}
	pagePlan, err := planWAPBBSListPageWithPub(pageInput, bundle)
	if err != nil {
		return receipt, err
	}
	receipt.CountCandidateNames, _, err = bbsPubCandidateNames(countPlan, true)
	if err != nil {
		return receipt, err
	}
	receipt.PageCandidateNames, _, err = bbsPubCandidateNames(pagePlan, false)
	if err != nil {
		return receipt, err
	}
	if pagePlan.pub == nil || !pagePlan.pub.page || pagePlan.pub.first != 0 || pagePlan.pub.last != 20 || !strings.HasSuffix(pagePlan.query, " ORDER BY `id` DESC,`hangbiaoshi` ASC LIMIT 0") || pagePlan.dateClock || countPlan.dateClock {
		return receipt, errors.New("exact public candidate window/transport differs")
	}
	receipt.PageFirst, receipt.PageLast = pagePlan.pub.first, pagePlan.pub.last
	receipt.CountTransportSQL, receipt.PageTransportSQL = countPlan.query, pagePlan.query
	for _, arg := range countPlan.args {
		receipt.CountTransportArgs = append(receipt.CountTransportArgs, ndCellOf(arg))
	}
	for _, arg := range pagePlan.args {
		receipt.PageTransportArgs = append(receipt.PageTransportArgs, ndCellOf(arg))
	}
	guard = &ndGuard{phase: "pool-open", allowed: map[string]bool{countPlan.query: true, pagePlan.query: true, ndColumnsSQL: true, "SELECT COUNT(*) FROM `wap_bbs`": true, "SHOW CREATE TABLE `wap_bbs`": true, "SHOW INDEX FROM `wap_bbs`": true, "SELECT * FROM `wap_bbs` ORDER BY `id`": true}}
	db, err = database.OpenGuardedLegacyCommandPool(c, guard.check, nil)
	if err != nil {
		return receipt, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	runtime := NewWAPBLLRuntimeWithCommands(Users{Timeout: c.QueryTimeout}, db, time.Now)
	bll, err := runtime.NewBBSListBLL(ctx, legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		return receipt, err
	}
	connection, err := bll.connection()
	if err != nil {
		return receipt, err
	}
	receipt.NamedProviderRetained = connection != nil && connection.CommandDB == db && connection.Users.DB == nil && connection.Identity.String() == "kelinkWAP_Check"
	if !receipt.NamedProviderRetained {
		return receipt, errors.New("retained normal named command provider differs")
	}
	receipt.Stage = "protected-before"
	receipt.Before, err = ndSnapshotRead(ctx, db, guard, "before", expectedDDL)
	markFailure("protected-before", err)
	if err != nil {
		return receipt, err
	}
	if err := saveProgress(); err != nil {
		return receipt, err
	}
	receipt.Stage = "public-count"
	countMethod := ndMethod{Name: "BLL.GetListCount/public Count", Inputs: map[string]any{"condition": ndCondition, "source": countSource.String()}, Invocations: 1, Start: time.Now().UTC(), StatsBefore: db.Stats(), GuardFirst: guard.mark("public-count")}
	n, countErr := ndCountCall(bll)
	countMethod.Count = &n
	countCheck := ndMethodFinish(&countMethod, guard, db, countPlan.query, countErr)
	receipt.Methods = append(receipt.Methods, countMethod)
	if countCheck == nil && n != 0 {
		countCheck = errors.New("public Count is not zero; no Page or comparator")
	}
	markFailure("public-count", countCheck)
	if err := saveProgress(); err != nil {
		return receipt, errors.Join(countCheck, err)
	}
	// A nonzero result invalidates the empty-source diagnostic, including raw witnesses.
	if countErr == nil && n != 0 {
		return receipt, countCheck
	}
	pageAttempted := false
	var pageCheck error
	if countCheck == nil {
		receipt.Stage = "public-page"
		pageMethod := ndMethod{Name: "BLL.GetListVo/public Page+empty mapper", Inputs: map[string]any{"condition": ndCondition, "fields": ndFields, "order": "id", "size": 20, "caller_page": 0, "state_index_not_passed": -20, "total": 0, "direction": 1}, Invocations: 1, Start: time.Now().UTC(), StatsBefore: db.Stats(), GuardFirst: guard.mark("public-page")}
		pageAttempted = true
		mapped, pageErr := ndPageCall(bll)
		length := len(mapped)
		pageMethod.MappedLength = &length
		pageMethod.MappedSliceNil = mapped == nil
		pageCheck = ndMethodFinish(&pageMethod, guard, db, pagePlan.query, pageErr)
		if pageCheck == nil && length != 0 {
			pageCheck = errors.New("public mapped Page is not empty")
		}
		markFailure("public-page", pageCheck)
		receipt.Methods = append(receipt.Methods, pageMethod)
		if err := saveProgress(); err != nil {
			return receipt, errors.Join(pageCheck, err)
		}
	}
	// These are separate reads, never the public method's Rows or its snapshot.
	receipt.Stage = "independent-raw-count"
	rawCount, rawCountErr := ndQuery(ctx, db, guard, "independent-raw-count", countPlan.query, true, countPlan.args...)
	receipt.Witnesses = append(receipt.Witnesses, rawCount)
	if rawCountErr == nil && (!slices.Equal(rawCount.Columns, receipt.CountCandidateNames) || len(rawCount.Rows) != 0) {
		rawCountErr = errors.New("independent Count witness is not exact empty candidate transport")
	}
	markFailure("independent-raw-count", rawCountErr)
	if err := saveProgress(); err != nil {
		return receipt, errors.Join(countCheck, pageCheck, rawCountErr, err)
	}
	var rawPageErr error
	if countCheck == nil && pageAttempted && rawCountErr == nil {
		receipt.Stage = "independent-raw-page"
		rawPage, err := ndQuery(ctx, db, guard, "independent-raw-page", pagePlan.query, true, pagePlan.args...)
		rawPageErr = err
		receipt.Witnesses = append(receipt.Witnesses, rawPage)
		if rawPageErr == nil && (!slices.Equal(rawPage.Columns, receipt.PageCandidateNames) || len(rawPage.Rows) != 0) {
			rawPageErr = errors.New("independent Page witness is not exact empty candidate transport")
		}
		markFailure("independent-raw-page", rawPageErr)
		if err := saveProgress(); err != nil {
			return receipt, errors.Join(countCheck, pageCheck, rawCountErr, rawPageErr, err)
		}
	}
	result = errors.Join(countCheck, pageCheck, rawCountErr, rawPageErr)
	if result == nil {
		receipt.Stage = "normal-empty-query-storage-narrow-bridge"
	}
	return receipt, result
}

func TestNormalPublicPubDiagnosticStaticScopeAndCells(t *testing.T) {
	good := `E:\kelin-go\.tools\bbs-pub-normal-public-00000000000000000000000000000000`
	if !ndOutputScope(good) {
		t.Fatal("canonical output rejected")
	}
	for _, bad := range []string{good + `\child`, good + "_tail", strings.ToUpper(good), `E:\other\bbs-pub-normal-public-00000000000000000000000000000000`} {
		if ndOutputScope(bad) {
			t.Fatal("foreign output admitted")
		}
	}
	input := []byte("1000")
	copyCell := ndCellOf(input)
	input[0] = '9'
	if ndText(copyCell) != "1000" || !ndCellOf(nil).Null || ndCellOf([]byte{}).Null {
		t.Fatal("driver bytes borrowed or SQL NULL collapsed")
	}
	if b, err := json.Marshal([]ndCell{ndCellOf(nil), ndCellOf([]byte{}), copyCell}); err != nil || !strings.Contains(string(b), `"value":"MTAwMA=="`) {
		t.Fatal("typed receipt cannot retain bytes")
	}
	first, last, err := bbsListPageWindow(0, 20, 0)
	if err != nil || first != 0 || last != 20 {
		t.Fatal("caller page0 window differs")
	}
	page, err := auth.WAPCheckCurrentPage(0, 20, 1)
	if err != nil || page != 0 || 20*(page-1) != -20 {
		t.Fatal("caller page and state offset conflated")
	}
	t.Run("forbidden-before-connection", func(t *testing.T) {
		g := &ndGuard{phase: "static", allowed: map[string]bool{"SELECT COUNT(*) FROM `wap_bbs`": true}}
		for _, query := range []string{"EXEC anything", "BEGIN", "SET time_zone='+00:00'", "SELECT * FROM unknown_table", "INSERT INTO wap_bbs(id) VALUES(1)", "UPDATE wap_bbs SET id=1", "DELETE FROM wap_bbs"} {
			if err := g.check(context.Background(), nil, query); err == nil {
				t.Fatal("forbidden SQL reached nil connection")
			}
		}
		for _, a := range g.take() {
			if a.Allowed || a.IdentityQueryAttempted || a.Error == nil {
				t.Fatal("forbidden admission pretended execution")
			}
		}
	})
	t.Run("error-causes-without-native-backfill", func(t *testing.T) {
		native := &mysql.MySQLError{Number: 1054, Message: "static unknown column"}
		joined := ndErrorOf(errors.Join(bbsListPending("static projection"), &WAPBBSListSQLError{Number: 207}, native))
		if !joined.Pending || joined.NativeNumber == nil || *joined.NativeNumber != 1054 || joined.CompatibilityNumber == nil || *joined.CompatibilityNumber != 207 || len(joined.Causes) != 5 || joined.CauseChainTruncated {
			t.Fatal("actual joined causes or available error numbers lost")
		}
		mapped := ndErrorOf(bbsListQueryError(native))
		if mapped.NativeNumber != nil || mapped.CompatibilityNumber == nil || *mapped.CompatibilityNumber != 207 {
			t.Fatal("native number backfilled after production mapping erased it")
		}
		pending := ndErrorOf(bbsListPending("static pending"))
		if !pending.Pending || len(pending.Causes) != 2 {
			t.Fatal("bbs storage Pending/Unwrap cause not retained")
		}
	})
}

func TestMySQLNormalPublicPubCountPageReadOnlyDiagnostic(t *testing.T) {
	if os.Getenv("KELIN_TEST_NORMAL_PUBLIC_DIAGNOSTIC") == "" {
		t.Skip("explicit normal public diagnostic opt-in absent")
	}
	if os.Getenv("KELIN_TEST_NORMAL_PUBLIC_DIAGNOSTIC") != ndScope {
		t.Fatal("unknown normal public diagnostic scope")
	}
	out := os.Getenv("KELIN_TEST_NORMAL_PUBLIC_OUTPUT")
	if !ndOutputScope(out) {
		t.Fatal("canonical normal public diagnostic output required")
	}
	_, err := ndRun(out)
	if err != nil {
		t.Fatal("normal public diagnostic failed; retain first exclusive progress/receipt:", err)
	}
}
