package httpapp

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

var bbsHTTPTemporaryTables = []struct{ name, key string }{
	{"user", "userid"}, {"fcount", "fid"}, {"vcount", "vid"}, {"class", "classid"},
	{"systype", "typeid"}, {"wap2_style", "id"}, {"wap_log", "id"},
	{"wap3_htmlcontent", "classid"}, {"wap_bbs", "id"},
}

// Same mapped DDL as repository.adShowTemporaryDDL; there are no ad seed rows.
const bbsHTTPTemporaryAdDDL = "CREATE TEMPORARY TABLE `sys_ad_show` (`id` BIGINT NOT NULL AUTO_INCREMENT,`siteid` BIGINT NOT NULL,`systype` VARCHAR(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,`secondShowTop` LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,`secondShowDown` LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,`threeShowTop` LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,`threeShowDown` LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,`makerID` BIGINT NULL,`HangBiaoShi` INT NULL,KEY `PK_siteid` (`siteid`,`systype`),UNIQUE KEY `PK_id` (`id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

// Only the exact previously verified Visit statements are in scope. A
// confirmed first target alone cannot make a JOIN/multi-table UPDATE safe.
const bbsHTTPTemporaryOnlineUpdate = "UPDATE `fcount` SET `userid`=CAST(? AS DECIMAL(38,0)),`nickname`=?,`classid`=CAST(? AS DECIMAL(38,0)),`classname`=?,`ftime`=" +
	"TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=29999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00'))" +
	" WHERE CASE WHEN `fuserid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) THEN" +
	" CASE WHEN `fip` IS NULL THEN 0 WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-zA-Z0-9._@ :]','c')" +
	" THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY)" +
	" ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END"

var bbsHTTPTemporaryAllocator = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)
var bbsHTTPTemporaryReference = regexp.MustCompile("(?i)\\b(?:FROM|JOIN)\\s+`?([a-z_][a-z0-9_]*)`?")
var bbsHTTPTemporaryWrite = regexp.MustCompile("(?i)^(?:UPDATE|INSERT INTO|DELETE FROM)\\s+`([a-z_][a-z0-9_]*)`(?:\\s|\\()")

type bbsHTTPTemporaryWriteReceipt struct {
	SQL             string `json:"native_sql"`
	ArgumentsSHA256 string `json:"arguments_sha256"`
	BeforeSHA256    string `json:"target_rows_ddl_before_sha256"`
	AfterSHA256     string `json:"target_rows_ddl_after_sha256"`
	RowsAffected    int64  `json:"matched_rows"`
	LastInsertID    int64  `json:"last_insert_id"`
	Error           string `json:"error,omitempty"`
}

type bbsHTTPTemporaryGuard struct {
	mu               sync.Mutex
	id               uint64
	uuid             string
	source           bool
	setup            bool
	checks           int
	ddl              map[string]string
	created          map[string]bool
	seed             map[string]string
	caseName         string
	queries          []string
	writes           []bbsHTTPTemporaryWriteReceipt
	prefix           *bbsHTTPTemporaryWriteReceipt
	observationError error
}

func bbsHTTPTemporaryCanonicalDDL(ddl string) string {
	shape, err := homepageChargeDDLShape(strings.Replace(ddl, "CREATE TEMPORARY TABLE ", "CREATE TABLE ", 1))
	if err != nil {
		return ""
	}
	return shape
}

func bbsHTTPTemporaryRawTable(ctx context.Context, conn driver.Conn, table, key string) (homepageChargeTableWitness, error) {
	rows, err := homepageChargeRawRows(ctx, conn, "SELECT * FROM `"+table+"` ORDER BY `"+key+"`")
	if err != nil {
		return homepageChargeTableWitness{}, err
	}
	homepageFullOwnedSort(&rows)
	ddl, err := homepageChargeRawRows(ctx, conn, "SHOW CREATE TABLE `"+table+"`")
	if err != nil || len(ddl.Rows) != 1 || len(ddl.Rows[0]) != 2 || !ddl.Rows[0][1].Valid {
		return homepageChargeTableWitness{}, fmt.Errorf("temporary HTTP complete DDL witness %s: %w", table, err)
	}
	return homepageChargeTableWitness{Rows: rows, DDL: ddl.Rows[0][1].String}, nil
}

func (g *bbsHTTPTemporaryGuard) verify(ctx context.Context, conn driver.Conn) error {
	rows, err := homepageChargeRawRows(ctx, conn, "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid")
	if err != nil || len(rows.Rows) != 1 || len(rows.Rows[0]) != 4 {
		return fmt.Errorf("temporary HTTP actual connection witness: %w", err)
	}
	row := rows.Rows[0]
	for _, cell := range row {
		if !cell.Valid || cell.String == "" {
			return errors.New("temporary HTTP null connection witness")
		}
	}
	id, err := strconv.ParseUint(row[0].String, 10, 64)
	if err != nil || id == 0 || row[1].String != "kelin" || row[2].String != "root@localhost" {
		return errors.New("temporary HTTP actual schema/principal differs")
	}
	if g.id == 0 {
		g.id = id
	}
	if g.uuid == "" && g.source {
		g.uuid = row[3].String
	}
	if id != g.id || g.uuid == "" || g.uuid != row[3].String {
		return errors.New("temporary HTTP reconnect/server retarget refused")
	}
	g.checks++
	return nil
}

func (g *bbsHTTPTemporaryGuard) confirm(ctx context.Context, conn driver.Conn, table string) error {
	if !g.created[table] {
		return errors.New("temporary HTTP business table not yet shadowed: " + table)
	}
	rows, err := homepageChargeRawRows(ctx, conn, "SHOW CREATE TABLE `"+table+"`")
	if err != nil || len(rows.Rows) != 1 || len(rows.Rows[0]) != 2 || !rows.Rows[0][1].Valid {
		return fmt.Errorf("temporary HTTP shadow DDL %s: %w", table, err)
	}
	ddl := rows.Rows[0][1].String
	shape, want := bbsHTTPTemporaryCanonicalDDL(ddl), bbsHTTPTemporaryCanonicalDDL(g.ddl[table])
	if !strings.HasPrefix(ddl, "CREATE TEMPORARY TABLE `"+table+"` (") || shape == "" || want == "" || shape != want {
		return errors.New("temporary HTTP refuses persistent/changed target: " + table)
	}
	return nil
}

func (g *bbsHTTPTemporaryGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.verify(ctx, conn); err != nil {
		return err
	}
	if query == "" {
		return nil
	}
	read := homepageFullReadonlySQL(query)
	if g.source {
		if read {
			return nil
		}
		return errors.New("temporary HTTP independent source is strictly readonly")
	}
	if homepageChargeOriginalQualifier.MatchString(query) {
		return errors.New("temporary HTTP explicit persistent qualifier refused")
	}
	if read {
		// Metadata reads describe the real source schema. All direct business
		// reads must instead resolve to the confirmed connection-local shadow.
		for _, match := range bbsHTTPTemporaryReference.FindAllStringSubmatch(homepageFullReadonlyLiteral.ReplaceAllString(query, "''"), -1) {
			table := strings.ToLower(match[1])
			if table == "information_schema" {
				continue
			}
			if table == "sys_ad_show" && !g.created[table] {
				continue
			} // Deliberate missing-ad admission case.
			if err := g.confirm(ctx, conn, table); err != nil {
				return err
			}
		}
		if !g.setup && g.caseName != "" && (len(g.queries) == 0 || g.queries[len(g.queries)-1] != query) {
			g.queries = append(g.queries, query)
		}
		return nil
	}
	for table, ddl := range g.ddl {
		if g.setup && query == ddl && !g.created[table] {
			return nil
		}
		if query == "DROP TEMPORARY TABLE `"+table+"`" && g.created[table] {
			return g.confirm(ctx, conn, table)
		}
	}
	match := bbsHTTPTemporaryWrite.FindStringSubmatch(query)
	if len(match) != 2 {
		return errors.New("temporary HTTP refuses non-owned DDL/DML/session command")
	}
	if !g.setup && query != bbsHTTPTemporaryOnlineUpdate && query != bbsSearchHTTPLogInsert {
		return errors.New("temporary HTTP runtime permits only exact online fcount UPDATE and wap_log INSERT")
	}
	table := strings.ToLower(match[1])
	if err := g.confirm(ctx, conn, table); err != nil {
		return err
	}
	if g.setup {
		if query == g.seed[table] {
			return nil
		}
		return errors.New("temporary HTTP setup permits only complete copied-row inserts")
	}
	witness, err := bbsHTTPTemporaryRawTable(ctx, conn, table, bbsHTTPTemporaryKey(table))
	if err != nil {
		return err
	}
	g.prefix = &bbsHTTPTemporaryWriteReceipt{SQL: query, BeforeSHA256: homepageFullReadonlyJSONHash(witness)}
	if g.caseName != "" && (len(g.queries) == 0 || g.queries[len(g.queries)-1] != query) {
		g.queries = append(g.queries, query)
	}
	return nil
}

func bbsHTTPTemporaryKey(table string) string {
	for _, entry := range bbsHTTPTemporaryTables {
		if entry.name == table {
			return entry.key
		}
	}
	return "id"
}

func (g *bbsHTTPTemporaryGuard) observe(ctx context.Context, conn driver.Conn, query string, args []driver.NamedValue, result driver.Result, execErr error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.setup || strings.HasPrefix(query, "DROP TEMPORARY TABLE ") {
		return
	}
	match := bbsHTTPTemporaryWrite.FindStringSubmatch(query)
	if len(match) != 2 {
		return
	}
	if g.prefix == nil || g.prefix.SQL != query {
		g.observationError = errors.New("temporary HTTP native pre-write receipt lost")
		return
	}
	item := *g.prefix
	g.prefix = nil
	item.ArgumentsSHA256 = homepageFullReadonlyJSONHash(args)
	after, err := bbsHTTPTemporaryRawTable(ctx, conn, strings.ToLower(match[1]), bbsHTTPTemporaryKey(strings.ToLower(match[1])))
	if err != nil {
		g.observationError = err
		return
	}
	item.AfterSHA256 = homepageFullReadonlyJSONHash(after)
	if execErr != nil {
		item.Error = execErr.Error()
	}
	if result == nil {
		g.observationError = errors.New("temporary HTTP native write returned no result")
		return
	}
	item.RowsAffected, err = result.RowsAffected()
	if err != nil {
		g.observationError = err
		return
	}
	item.LastInsertID, err = result.LastInsertId()
	if err != nil {
		g.observationError = err
		return
	}
	g.writes = append(g.writes, item)
}

func bbsHTTPTemporaryWitness(t *testing.T, db *sql.DB, ad bool) map[string]homepageChargeTableWitness {
	t.Helper()
	result := make(map[string]homepageChargeTableWitness)
	tables := append([]struct{ name, key string }{}, bbsHTTPTemporaryTables...)
	if ad {
		tables = append(tables, struct{ name, key string }{"sys_ad_show", "id"})
	}
	for _, table := range tables {
		rows := homepageVisitReadRows(t, db, table.name, table.key)
		homepageFullOwnedSort(&rows)
		result[table.name] = homepageChargeTableWitness{Rows: rows, DDL: homepageVisitReadDDL(t, db, table.name)}
	}
	return result
}

func bbsHTTPTemporaryCatalog(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query("SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() ORDER BY BINARY TABLE_NAME")
	if err != nil {
		t.Fatal(err)
	}
	var entries [][2]string
	for rows.Next() {
		var entry [2]string
		if err := rows.Scan(&entry[0], &entry[1]); err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	err = rows.Err()
	closeErr := rows.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	return homepageFullReadonlyJSONHash(entries)
}

func bbsHTTPTemporaryAdMissing(t *testing.T, db *sql.DB) {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND BINARY TABLE_NAME='sys_ad_show'").Scan(&n); err != nil || n != 0 {
		t.Fatal("persistent advertisement absence changed", n, err)
	}
	var name, ddl string
	err := db.QueryRow("SHOW CREATE TABLE `sys_ad_show`").Scan(&name, &ddl)
	var native *mysql.MySQLError
	if !errors.As(err, &native) || native.Number != 1146 {
		t.Fatal("independent actual missing advertisement table not witnessed", err)
	}
}

type bbsHTTPTemporaryObservedRuntime struct {
	WAPHomepageRuntime
	returned error
	calls    int
}

func (r *bbsHTTPTemporaryObservedRuntime) ServeWAPBookList(c *gin.Context) error {
	r.calls++
	r.returned = r.WAPHomepageRuntime.ServeWAPBookList(c)
	return r.returned
}

func bbsHTTPTemporaryStages(queries []string) []string {
	var stages []string
	for _, query := range queries {
		upper := strings.ToUpper(query)
		stage := ""
		switch {
		case strings.HasPrefix(upper, "SELECT COUNT(`ID`) FROM `WAP_BBS`"):
			stage = "Count"
		case strings.Contains(query, "`_bbs_first`") && strings.Contains(query, "`_bbs_last`"):
			stage = "Page"
		case strings.HasPrefix(upper, "SELECT ") && strings.Contains(upper, " FROM `SYS_AD_SHOW`"):
			stage = "Ad"
		case strings.HasPrefix(upper, "UPDATE `FCOUNT`") || strings.HasPrefix(upper, "INSERT INTO `FCOUNT`"):
			stage = "Visit"
		case query == bbsSearchHTTPLogInsert:
			stage = "Log"
		}
		if stage != "" && (len(stages) == 0 || stages[len(stages)-1] != stage) {
			stages = append(stages, stage)
		}
	}
	return stages
}

type bbsHTTPTemporaryHTTPReceipt struct {
	Name                 string                         `json:"name"`
	Method               string                         `json:"method"`
	URL                  string                         `json:"url"`
	Status               int                            `json:"status"`
	Error                string                         `json:"actual_runtime_error,omitempty"`
	BodySHA256           string                         `json:"body_sha256"`
	BodyBytes            int                            `json:"body_bytes"`
	HeadersSHA256        string                         `json:"response_headers_sha256"`
	SessionIDSHA256      string                         `json:"session_id_sha256"`
	SessionCookieEmitted bool                           `json:"session_cookie_emitted"`
	CSSMatched           bool                           `json:"css_matches_source_selection"`
	CRLFTail             bool                           `json:"aspx_literal_crlf_tail"`
	RenderMode           string                         `json:"render_mode"`
	Stages               []string                       `json:"connection_guard_sql_stages"`
	Queries              []string                       `json:"connection_guard_issued_sql"`
	Writes               []bbsHTTPTemporaryWriteReceipt `json:"actual_completed_native_writes"`
	Before               map[string]string              `json:"temporary_before_sha256"`
	After                map[string]string              `json:"temporary_after_sha256"`
}

// Actual Router/BLL/DAL/mapper/Visit/ASPX execution; no core/state/render hooks.
// This connection-local test does not authorize or create an isolated database.
func TestMySQLWAPBookListTemporaryHTTP(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_HTTP_TEMPORARY") != "1" {
		t.Skip("requires explicit connection-local forum HTTP acceptance")
	}
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		path = filepath.Join("..", "..", "config", "local.yaml")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("temporary HTTP restricted to managed local kelin", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_USER_VISIT_PASSWORD"
	cfg.MySQL.MaxOpenConnections, cfg.MySQL.MaxIdleConnections, cfg.MySQL.ConnectionMaxLifetime = 1, 1, 0
	sourceGuard := &bbsHTTPTemporaryGuard{source: true}
	source, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, sourceGuard.check)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = source.Close() })
	if err := source.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	beforeSource := bbsHTTPTemporaryWitness(t, source, false)
	catalogBefore := bbsHTTPTemporaryCatalog(t, source)
	bbsHTTPTemporaryAdMissing(t, source)
	if len(beforeSource["wap_bbs"].Rows.Rows) != 0 {
		t.Fatal("minimal empty-original forum profile changed; do not discard source rows")
	}
	var online int
	if err := source.QueryRow("SELECT COUNT(*) FROM `fcount` WHERE fuserid=1000 AND userid=0 AND fip='127.0.0.1'").Scan(&online); err != nil || online != 1 {
		t.Fatal("one actual source current-IP guest required; no seed or repair", online, err)
	}
	// Independently frozen original SQL Server site-1000/bbs ad query is empty.
	adRaw, err := os.ReadFile(filepath.Join("..", "repository", "testdata", "sql_wap_ad_show_v1.json"))
	if err != nil || strings.ToUpper(homepageFullReadonlyHash(adRaw)) != "80A8C470BDAA31C501E3C48BC3B0E5D89BACEC2656E492D773617E1F422A9773" {
		t.Fatal("independent original advertisement freeze changed", err)
	}
	var adOracle struct {
		Identity string `json:"identity"`
		Before   string `json:"source_before_sha256"`
		After    string `json:"source_after_sha256"`
		Commands []struct {
			Command  string `json:"command"`
			Expected struct {
				Rows []json.RawMessage `json:"rows"`
			} `json:"expected"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(adRaw, &adOracle); err != nil || adOracle.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || adOracle.Before != adOracle.After || len(adOracle.Commands) != 6 || !strings.HasSuffix(adOracle.Commands[0].Command, " and systype='bbs' and siteid=1000") || len(adOracle.Commands[0].Expected.Rows) != 0 {
		t.Fatal("original empty advertisement query witness", err)
	}
	guard := &bbsHTTPTemporaryGuard{uuid: sourceGuard.uuid, setup: true, ddl: map[string]string{}, created: map[string]bool{}, seed: map[string]string{}}
	for name, table := range beforeSource {
		if !strings.HasPrefix(table.DDL, "CREATE TABLE `"+name+"` (") || homepageChargeOriginalQualifier.MatchString(table.DDL) || strings.Contains(table.DDL, ";") {
			t.Fatal("unproved original shadow DDL", name)
		}
		guard.ddl[name] = strings.Replace(table.DDL, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)
		columns := make([]string, len(table.Rows.Columns))
		for i, column := range table.Rows.Columns {
			if strings.ContainsAny(column, "`\x00") {
				t.Fatal("unsafe copied column")
			}
			columns[i] = "`" + column + "`"
		}
		guard.seed[name] = "INSERT INTO `" + name + "` (" + strings.Join(columns, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",") + ")"
	}
	guard.ddl["sys_ad_show"] = bbsHTTPTemporaryAdDDL
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard.check, guard.observe)
	if err != nil {
		t.Fatal(err)
	}
	var receipts []bbsHTTPTemporaryHTTPReceipt
	var afterSource map[string]homepageChargeTableWitness
	var catalogAfter string
	dropped := false
	cleanup := func() {
		if dropped {
			return
		}
		guard.caseName = ""
		for i := len(bbsHTTPTemporaryTables); i >= 0; i-- {
			name := "sys_ad_show"
			if i < len(bbsHTTPTemporaryTables) {
				name = bbsHTTPTemporaryTables[i].name
			}
			if !guard.created[name] {
				continue
			}
			if _, err := db.Exec("DROP TEMPORARY TABLE `" + name + "`"); err != nil {
				t.Error("same-connection temporary DROP", name, err)
				continue
			}
			guard.created[name] = false
			var table, ddl string
			err := db.QueryRow("SHOW CREATE TABLE `"+name+"`").Scan(&table, &ddl)
			if name == "sys_ad_show" {
				var native *mysql.MySQLError
				if !errors.As(err, &native) || native.Number != 1146 {
					t.Error("temporary ad still visible after DROP", err)
				}
			} else if err != nil || ddl != beforeSource[name].DDL {
				t.Error("DROP did not reveal exact original persistent DDL", name, err)
			}
		}
		_ = db.Close()
		afterSource = bbsHTTPTemporaryWitness(t, source, false)
		catalogAfter = bbsHTTPTemporaryCatalog(t, source)
		bbsHTTPTemporaryAdMissing(t, source)
		if !reflect.DeepEqual(beforeSource, afterSource) || catalogBefore != catalogAfter {
			t.Error("temporary HTTP altered independent source rows/DDL/catalog")
		}
		dropped = true
	}
	t.Cleanup(cleanup)
	if err := db.PingContext(context.Background()); err != nil || guard.id == sourceGuard.id || !database.LegacyCommandUsesMatchedRows(db) {
		t.Fatal("independent source/pinned matched-row runtime connection", err)
	}
	for _, entry := range bbsHTTPTemporaryTables {
		name, original := entry.name, beforeSource[entry.name]
		if _, err := db.Exec(guard.ddl[name]); err != nil {
			t.Fatal("complete original temporary DDL", name, err)
		}
		guard.created[name] = true
		for _, row := range original.Rows.Rows {
			values := make([]any, len(row))
			for i, cell := range row {
				if cell.Valid {
					values[i] = cell.String
				}
			}
			if _, err := db.Exec(guard.seed[name], values...); err != nil {
				t.Fatal("complete original temporary row clone", name, err)
			}
		}
	}
	cloned := bbsHTTPTemporaryWitness(t, db, false)
	for name, original := range beforeSource {
		copy := cloned[name]
		if !reflect.DeepEqual(original.Rows, copy.Rows) || bbsHTTPTemporaryCanonicalDDL(copy.DDL) == "" || bbsHTTPTemporaryCanonicalDDL(copy.DDL) != bbsHTTPTemporaryCanonicalDDL(original.DDL) || !reflect.DeepEqual(bbsHTTPTemporaryAllocator.FindAllString(original.DDL, -1), bbsHTTPTemporaryAllocator.FindAllString(copy.DDL, -1)) {
			t.Fatal("complete original shadow rows/DDL/allocator differ", name)
		}
	}
	resolve := func(name string) string {
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(filepath.Dir(path), name)
	}
	culture, err := clrculture.LoadFile(resolve(cfg.Legacy.CultureResource))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal(err)
	}
	statics, err := NewWAPPageStatics(settings)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	wall := time.Now().In(legacy.Shanghai())
	ordinary := time.Date(wall.Year(), wall.Month(), wall.Day(), wall.Hour(), 1, 12, 0, legacy.Shanghai())
	now := func() time.Time { return ordinary }
	authorityPath := filepath.Join(t.TempDir(), "forum-temporary-self-authority.json")
	authority, err := licensing.OpenAuthority(authorityPath, "", true)
	if err != nil {
		t.Fatal(err)
	}
	_, code, err := authority.Issue(licensing.IssueInput{Domain: "127.0.0.1", SiteID: 1000, Version: "3", Features: []string{"website", "bbs"}, RequestID: strings.Repeat("a", 32)}, ordinary.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if err := authority.Activate(code, "127.0.0.1", 1000, ordinary); err != nil {
		t.Fatal(err)
	}
	authorityBefore, err := os.ReadFile(authorityPath)
	if err != nil {
		t.Fatal(err)
	}
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntimeWithCommands(users, db, now)
	flow := LegacyFlow{Users: users, MobileUAs: repository.MobileUAs{DB: db, Timeout: cfg.MySQL.QueryTimeout}, WAPSettings: settings, WAPStatics: statics, WAPBLL: bll, WAPCache: NewWAPCacheRuntime(settings, bll, now, culture), Culture: culture, Sessions: sessions, Now: now, TickCount: legacy.EnvironmentTickCount, SelfLicenses: authority, LicenseOperations: &sync.Mutex{}, OfficialDomain: cfg.Branding.OfficialDomain}
	runtime := &bbsHTTPTemporaryObservedRuntime{WAPHomepageRuntime: WAPHomepageRuntime{flow}}
	router := Router(runtime, PendingAuthenticator{}, flow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	sourceCSS, err := (repository.Users{DB: source, Timeout: cfg.MySQL.QueryTimeout}).GetWAPUserCSS(context.Background(), legacy.TextFromString("1000"), legacy.TextFromString("0"))
	if err != nil {
		t.Fatal(err)
	}
	temporaryCSS, err := users.GetWAPUserCSS(context.Background(), legacy.TextFromString("1000"), legacy.TextFromString("0"))
	if err != nil || !reflect.DeepEqual(sourceCSS, temporaryCSS) {
		t.Fatal("actual source/temporary CSS selections differ", err)
	}
	wantCSS := strings.ReplaceAll(temporaryCSS.Trim().String(), "[width]", "320")
	// Observe the actual existing root WEB-list selection using production
	// data/template code; never inject a template or change render callbacks.
	webBase := flow.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	if webBase.Page.WebTemplate == nil || webBase.Page.WebTemplate.OpenWeb == nil {
		t.Fatal("actual base WEB-list dependencies missing")
	}
	openWeb, err := webBase.Page.WebTemplate.OpenWeb()
	if err != nil {
		t.Fatal(err)
	}
	webTemplate, err := auth.ShowWAPWEBList(auth.WAPWebTemplateState{Open: openWeb, Version: legacy.TextFromString("4"), SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString("0"), CSS: legacy.TextFromString("0")}, webBase.Page.WebTemplate.Template)
	if err != nil {
		t.Fatal("actual source-derived root WEB-list mode", err)
	}
	webMode := len(webTemplate) != 0
	guard.setup = false
	refusedWrites := []string{
		"UPDATE `fcount` f JOIN `not_shadowed` x ON f.fid=x.id SET x.id=0",
		"UPDATE `fcount` f, `not_shadowed` x SET x.id=0",
		"UPDATE `fcount` f JOIN other_schema.`not_shadowed` x ON f.fid=x.id SET x.id=0",
		"UPDATE `fcount` SET `userid`=(SELECT id FROM `not_shadowed` LIMIT 1)",
		"INSERT INTO `fcount` (`fid`) VALUES (0)",
		"DELETE FROM `fcount` WHERE `fid`=0",
		bbsHTTPTemporaryOnlineUpdate + "; DELETE FROM `not_shadowed`",
		bbsHTTPTemporaryOnlineUpdate + " /* different runtime SQL */",
	}
	for _, query := range refusedWrites {
		if _, err := db.Exec(query); err == nil || !strings.Contains(err.Error(), "only exact online fcount UPDATE") || guard.prefix != nil || len(guard.writes) != 0 {
			t.Fatal("runtime DML whitelist did not reject before driver execution", query, err)
		}
	}
	query := "siteid=1000&classid=0&sid=-4-0-0-0-320"
	priorSessionHash := ""
	for _, input := range []struct {
		name, method, path, query, body  string
		missingAd, defaultAction, search bool
	}{
		{"missing-ad-real-pending", "GET", "/bbs/book_list.aspx", query + "&action=new", "", true, false, false},
		{"root-new-get", "GET", "/bbs/book_list.aspx", query + "&action=new", "", false, false, false},
		{"root-new-post-form-first", "POST", "/bbs/Book_List.aspx", query + "&action=class", "action=new", false, false, false},
		{"root-new-uppercase-get", "GET", "/BBS/BOOK_LIST.ASPX", query + "&action=new", "", false, false, false},
		{"root-search-invalid-pub-get", "GET", "/bbs/book_list.aspx", query + "&action=search&type=pub&key=invalid", "", false, false, true},
		{"root-search-invalid-pub-post-form-first", "POST", "/BBS/BOOK_LIST.ASPX", query + "&action=new&type=title&key=1", "action=search&type=pub&key=invalid", false, false, true},
		{"root-default-original-tip", "GET", "/bbs/Book_List.aspx", query, "", false, true, false},
	} {
		if input.name == "root-new-get" {
			guard.setup = true
			if _, err := db.Exec(bbsHTTPTemporaryAdDDL); err != nil {
				t.Fatal(err)
			}
			guard.created["sys_ad_show"] = true
			var adName, actualAdDDL string
			if err := db.QueryRow("SHOW CREATE TABLE `sys_ad_show`").Scan(&adName, &actualAdDDL); err != nil || adName != "sys_ad_show" || !strings.HasPrefix(actualAdDDL, "CREATE TEMPORARY TABLE `sys_ad_show` (") || bbsHTTPTemporaryCanonicalDDL(actualAdDDL) == "" {
				t.Fatal("actual exact-created temporary ad DDL", err)
			}
			// Pin the server's full rendering after executing only the constant
			// mapped DDL; later commands must retain every column/index/default.
			guard.ddl["sys_ad_show"] = actualAdDDL
			guard.setup = false
		}
		ad := guard.created["sys_ad_show"]
		before := bbsHTTPTemporaryWitness(t, db, ad)
		guard.caseName, guard.queries, guard.writes = input.name, nil, nil
		runtime.returned = nil
		calls := runtime.calls
		request := httptest.NewRequest(input.method, "http://127.0.0.1:8080"+input.path+"?"+input.query, strings.NewReader(input.body))
		request.RemoteAddr = "127.0.0.1:40000"
		request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/192.0.2.59 Safari/537.36")
		if input.method == http.MethodPost {
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for _, cookie := range jar.Cookies(request.URL) {
			request.AddCookie(cookie)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request.WithContext(ctx))
		cancel()
		queries := append([]string(nil), guard.queries...)
		writes := append([]bbsHTTPTemporaryWriteReceipt(nil), guard.writes...)
		guard.caseName = ""
		after := bbsHTTPTemporaryWitness(t, db, ad)
		item := bbsHTTPTemporaryHTTPReceipt{Name: input.name, Method: input.method, URL: request.URL.String(), Status: w.Code, BodySHA256: homepageFullReadonlyHash(w.Body.Bytes()), BodyBytes: w.Body.Len(), HeadersSHA256: homepageFullReadonlyJSONHash(w.Header()), CSSMatched: strings.Contains(w.Body.String(), wantCSS), CRLFTail: strings.HasSuffix(w.Body.String(), "\r\n"), Stages: bbsHTTPTemporaryStages(queries), Queries: queries, Writes: writes, Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after)}
		item.RenderMode = "default-HTML-with-ASPX-literal-tail"
		if webMode {
			item.RenderMode = "existing-WEB-list-Clear-Write-End-without-ASPX-tail"
		}
		if input.missingAd {
			item.RenderMode = "admission-pending-before-render"
		}
		if input.defaultAction {
			item.RenderMode = "original-ShowTipInfo-End-before-forum-render"
		}
		if runtime.returned != nil {
			item.Error = runtime.returned.Error()
		}
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == ASPNETSessionCookieName {
				item.SessionCookieEmitted = true
			}
		}
		jar.SetCookies(request.URL, w.Result().Cookies())
		for _, cookie := range jar.Cookies(request.URL) {
			if cookie.Name == ASPNETSessionCookieName {
				item.SessionIDSHA256 = homepageFullReadonlyHash([]byte(cookie.Value))
			}
		}
		receipts = append(receipts, item)
		if runtime.calls != calls+1 || guard.observationError != nil || item.SessionIDSHA256 == "" {
			t.Fatal("real Router/runtime/session/write receipt incomplete", item.Name, item.Error, guard.observationError)
		}
		if priorSessionHash == "" {
			if !item.SessionCookieEmitted {
				t.Fatal("first actual session cookie absent")
			}
			priorSessionHash = item.SessionIDSHA256
		} else if item.SessionCookieEmitted || priorSessionHash != item.SessionIDSHA256 {
			t.Fatal("natural browser session replaced", item.Name)
		}
		if input.search {
			// Count and Page must execute the original invalid-pub branch;
			// POST must not leak query-string title/key values into Search.
			falseQueries := 0
			for _, sql := range queries {
				if strings.Contains(sql, "1=2") {
					falseQueries++
				}
				if strings.Contains(strings.ToUpper(sql), " LIKE ") || strings.Contains(strings.ToLower(sql), "book_pub='") {
					t.Fatal("search form-first request took another search branch", item.Name, sql)
				}
			}
			if falseQueries != 2 {
				t.Fatal("invalid pub must execute both native false Count and Page", item.Name, falseQueries)
			}
		}
		if input.missingAd {
			if w.Code != http.StatusServiceUnavailable || !errors.Is(runtime.returned, repository.ErrWAPAdShowStoragePending) || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || !reflect.DeepEqual(item.Stages, []string{"Count", "Page", "Ad"}) || len(writes) != 0 || !reflect.DeepEqual(before, after) {
				t.Fatal("missing-ad actual Count/Page/Ad pending branch differs", item.Name, item.Error, item.Stages)
			}
		} else if input.search {
			// Search's action lacks the original browse/enter/message logging
			// exclusions. The approved source DDL repair must permit its real
			// log INSERT, not suppress the log or substitute a successful hook.
			if w.Code != http.StatusOK || runtime.returned != nil || !w.Flushed || w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("X-Kelin-Preview") != "" || !item.CSSMatched || !strings.Contains(w.Body.String(), "\u6682\u65e0\u8bb0\u5f55") || !webMode && (!item.CRLFTail || !strings.Contains(w.Body.String(), "\u67e5\u8be2\u5185\u5bb9:invalid")) || !reflect.DeepEqual(item.Stages, []string{"Count", "Page", "Ad", "Visit", "Log"}) || len(writes) != 2 || writes[0].Error != "" || writes[0].RowsAffected != 1 || writes[0].SQL != bbsHTTPTemporaryOnlineUpdate || writes[1].Error != "" || writes[1].RowsAffected != 1 || writes[1].SQL != bbsSearchHTTPLogInsert {
				t.Fatal("actual Search log/render chain did not complete", item.Name, item.Error, item.Stages, writes)
			}
			logID := bbsSearchHTTPNext(t, before["wap_log"].DDL)
			if writes[1].LastInsertID != logID || bbsSearchHTTPNext(t, after["wap_log"].DDL) != logID+1 || bbsHTTPTemporaryCanonicalDDL(before["wap_log"].DDL) != bbsHTTPTemporaryCanonicalDDL(after["wap_log"].DDL) {
				t.Fatal("actual Search log IDENTITY/full DDL differs", item.Name)
			}
			bbsSearchHTTPAssertRows(t, before, after, logID)
			for name, table := range before {
				if name != "fcount" && name != "wap_log" && !reflect.DeepEqual(table, after[name]) {
					t.Fatal("Search changed a non-Visit temporary table", name)
				}
			}
		} else {
			if w.Code != http.StatusOK || runtime.returned != nil || !w.Flushed || w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("X-Kelin-Preview") != "" || !item.CSSMatched {
				t.Fatal("real forum HTTP/CSS did not complete", item.Name, item.Error, w.Code)
			}
			if input.defaultAction {
				if !strings.Contains(w.Body.String(), "\u65e0\u6b64\u680f\u76eeID") || len(item.Stages) != 0 || len(writes) != 0 || !reflect.DeepEqual(before, after) {
					t.Fatal("root default must End at original no-column tip without new/Visit", item.Name, item.Stages)
				}
			} else {
				title := "\u6240\u6709\u6700\u65b0\u8d34\u5b50"
				if !webMode && (!strings.Contains(w.Body.String(), title) || !item.CRLFTail) || !strings.Contains(w.Body.String(), "\u6682\u65e0\u8bb0\u5f55") || !reflect.DeepEqual(item.Stages, []string{"Count", "Page", "Ad", "Visit"}) || len(writes) != 1 || writes[0].Error != "" || writes[0].RowsAffected != 1 || !strings.HasPrefix(strings.ToUpper(writes[0].SQL), "UPDATE `FCOUNT`") {
					t.Fatal("actual empty root list SQL/mapper/Visit/ASPX chain differs", item.Name, item.Stages, item.Error)
				}
				for name, table := range before {
					if name != "fcount" && !reflect.DeepEqual(table, after[name]) {
						t.Fatal("root list changed non-Visit temporary table", name)
					}
				}
			}
		}
		if !reflect.DeepEqual(beforeSource, bbsHTTPTemporaryWitness(t, source, false)) || catalogBefore != bbsHTTPTemporaryCatalog(t, source) {
			t.Fatal("HTTP request changed independent source rows/DDL/catalog", item.Name)
		}
		bbsHTTPTemporaryAdMissing(t, source)
		if ad && len(after["sys_ad_show"].Rows.Rows) != 0 {
			t.Fatal("ad rows invented during temporary HTTP")
		}
	}
	authorityAfter, err := os.ReadFile(authorityPath)
	if err != nil || !reflect.DeepEqual(authorityBefore, authorityAfter) {
		t.Fatal("temporary authority changed during HTTP", err)
	}
	cleanup()
	if t.Failed() || !dropped {
		return
	}
	if reportPath := os.Getenv("KELIN_TEST_BBS_HTTP_REPORT"); reportPath != "" {
		report := map[string]any{"purpose": "connection-local complete forum Router/BLL/DAL/mapper/Visit/ASPX replay; not original IIS HTTP equivalence", "case_count": len(receipts), "receipts": receipts, "source_before_sha256": homepageFullOwnedHashes(beforeSource), "source_after_sha256": homepageFullOwnedHashes(afterSource), "source_catalog_before_sha256": catalogBefore, "source_catalog_after_sha256": catalogAfter, "source_rows_ddl_catalog_unchanged": true, "runtime_connection_id": guard.id, "independent_source_connection_id": sourceGuard.id, "server_uuid": guard.uuid, "runtime_connection_checks": guard.checks, "single_connection_no_reconnect": true, "same_session_drop_verified": true, "persistent_ad_absent": true, "temporary_ad_rows": 0, "original_ad_oracle_sha256": homepageFullReadonlyHash(adRaw), "source_css_sha256": homepageFullReadonlyJSONHash(sourceCSS), "temporary_css_sha256": homepageFullReadonlyJSONHash(temporaryCSS), "actual_existing_web_list_nonempty": webMode, "actual_existing_web_list_sha256": homepageFullReadonlyJSONHash(webTemplate), "temporary_authority_unchanged": true, "explicit_flow_clock": ordinary.Format(time.RFC3339Nano), "sql_trace_boundary": "SELECT guard arrivals are deduplicated transport attempts, not a Query completion observer; full HTTP completion proves the accepted read chain; native writes have actual completed driver results", "pending": []string{"original IIS complete HTTP equivalence", "first-offline visitor vcount TEMPORARY reopen boundary", "non-root repeated TEMPORARY reference/reopen boundary", "non-root independent forum HTTP harness not implemented", "numeric pub and LIKE sequence compiler"}}
		report["runtime_unknown_writes_refused"] = len(refusedWrites)
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(reportPath, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
