package httpapp

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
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

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

var bbsSearchHTTPName = regexp.MustCompile(`^kelin_bbs_http_search_[a-f0-9]{32}$`)

// These are the existing Visit translator's complete statements, not substitute
// callbacks. The runtime must also pass its unchanged full-DDL/trigger guards.
const bbsSearchHTTPLogInsert = "INSERT INTO `wap_log` (`siteid`,`oper_userid`,`oper_nickname`,`oper_type`,`log_info`,`oper_ip`,`oper_time`) VALUES(CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),?,CAST(? AS DECIMAL(38,0)),?,?," +
	"TIMESTAMPADD(MICROSECOND,FLOOR((FLOOR((FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)*3+5)/10)*1000+150)/300)*1000,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s')))"

type bbsSearchHTTPGuard struct {
	mu                             sync.Mutex
	schema, uuid, createName       string
	id                             uint64
	source, owned, setup, readOnly bool
	checks                         int
	ddl, seed                      map[string]string
	created                        map[string]bool
	caseName                       string
	queries                        []string
	prefix                         *homepageFullOwnedPrefix
	writes                         []homepageFullOwnedPrefix
	observationError               error
	trace                          *bbsSearchHTTPTrace
}

type bbsSearchHTTPTrace struct {
	mu      sync.Mutex
	queries []string
}

func (g *bbsSearchHTTPGuard) record(query string) {
	if g.caseName == "" || g.trace == nil {
		return
	}
	g.trace.mu.Lock()
	defer g.trace.mu.Unlock()
	if len(g.trace.queries) == 0 || g.trace.queries[len(g.trace.queries)-1] != query {
		g.trace.queries = append(g.trace.queries, query)
	}
}

func (g *bbsSearchHTTPGuard) verify(ctx context.Context, conn driver.Conn) error {
	rows, err := homepageChargeRawRows(ctx, conn, "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid")
	if err != nil || len(rows.Rows) != 1 || len(rows.Rows[0]) != 4 {
		return fmt.Errorf("isolated Search actual session witness: %w", err)
	}
	row := rows.Rows[0]
	for _, cell := range row {
		if !cell.Valid || cell.String == "" {
			return errors.New("isolated Search null session identity")
		}
	}
	id, err := strconv.ParseUint(row[0].String, 10, 64)
	if err != nil || id == 0 || row[1].String != g.schema || row[2].String != "root@localhost" || g.source && g.schema != "kelin" || !g.source && !bbsSearchHTTPName.MatchString(g.schema) {
		return errors.New("isolated Search session/schema/principal differs")
	}
	if g.id == 0 {
		g.id = id
	}
	if g.uuid == "" && g.source {
		g.uuid = row[3].String
	}
	if id != g.id || g.uuid == "" || g.uuid != row[3].String {
		return errors.New("isolated Search reconnect/server retarget refused")
	}
	g.checks++
	return nil
}

func (g *bbsSearchHTTPGuard) confirm(ctx context.Context, conn driver.Conn, table string) error {
	if !g.created[table] {
		return errors.New("isolated Search unowned business table: " + table)
	}
	rows, err := homepageChargeRawRows(ctx, conn, "SHOW CREATE TABLE `"+table+"`")
	if err != nil || len(rows.Rows) != 1 || len(rows.Rows[0]) != 2 || !rows.Rows[0][1].Valid {
		return fmt.Errorf("isolated Search complete table DDL %s: %w", table, err)
	}
	actual, want := rows.Rows[0][1].String, g.ddl[table]
	a, ae := homepageChargeDDLShape(actual)
	b, be := homepageChargeDDLShape(want)
	if !strings.HasPrefix(actual, "CREATE TABLE `"+table+"` (") || ae != nil || be != nil || a != b {
		return errors.New("isolated Search changed/non-ordinary owned table: " + table)
	}
	return nil
}

func bbsSearchHTTPRawWitness(ctx context.Context, conn driver.Conn) (map[string]homepageChargeTableWitness, error) {
	result := make(map[string]homepageChargeTableWitness)
	for _, table := range append(append([]struct{ name, key string }{}, bbsHTTPTemporaryTables...), struct{ name, key string }{"sys_ad_show", "id"}) {
		item, err := bbsHTTPTemporaryRawTable(ctx, conn, table.name, table.key)
		if err != nil {
			return nil, err
		}
		result[table.name] = item
	}
	return result, nil
}

func (g *bbsSearchHTTPGuard) check(ctx context.Context, conn driver.Conn, query string) error {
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
		if bbsSearchHTTPName.MatchString(g.createName) && !g.owned && query == "CREATE DATABASE `"+g.createName+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin" {
			return nil
		}
		if bbsSearchHTTPName.MatchString(g.createName) && g.owned && query == "DROP DATABASE `"+g.createName+"`" {
			return nil
		}
		return errors.New("isolated Search source strictly readonly except exact owned-schema lifecycle")
	}
	if homepageChargeOriginalQualifier.MatchString(query) {
		return errors.New("isolated Search original schema qualifier refused")
	}
	if read {
		for _, match := range bbsHTTPTemporaryReference.FindAllStringSubmatch(homepageFullReadonlyLiteral.ReplaceAllString(query, "''"), -1) {
			table := strings.ToLower(match[1])
			if table == "information_schema" {
				continue
			}
			if err := g.confirm(ctx, conn, table); err != nil {
				return err
			}
		}
		if g.caseName != "" && (len(g.queries) == 0 || g.queries[len(g.queries)-1] != query) {
			g.queries = append(g.queries, query)
		}
		g.record(query)
		return nil
	}
	if g.readOnly {
		return errors.New("isolated Search query pool refuses writes")
	}
	if g.setup {
		for table, ddl := range g.ddl {
			if !g.created[table] && query == ddl {
				return nil
			}
			if g.created[table] && query == g.seed[table] {
				return g.confirm(ctx, conn, table)
			}
		}
		return errors.New("isolated Search setup only exact original mapped DDL/full copied-row INSERT")
	}
	if query != bbsHTTPTemporaryOnlineUpdate && query != bbsSearchHTTPLogInsert {
		return errors.New("isolated Search runtime only exact fcount UPDATE/wap_log INSERT")
	}
	before, err := bbsSearchHTTPRawWitness(ctx, conn)
	if err != nil {
		return err
	}
	g.prefix = &homepageFullOwnedPrefix{Case: g.caseName, NativeSQL: query, Before: homepageFullOwnedHashes(before)}
	if g.caseName != "" && (len(g.queries) == 0 || g.queries[len(g.queries)-1] != query) {
		g.queries = append(g.queries, query)
	}
	g.record(query)
	return nil
}

func (g *bbsSearchHTTPGuard) observe(ctx context.Context, conn driver.Conn, query string, args []driver.NamedValue, result driver.Result, execErr error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.setup || query != bbsHTTPTemporaryOnlineUpdate && query != bbsSearchHTTPLogInsert {
		return
	}
	if g.prefix == nil || g.prefix.NativeSQL != query {
		g.observationError = errors.New("isolated Search native pre-exec receipt lost")
		return
	}
	item := *g.prefix
	g.prefix = nil
	item.ArgumentsSHA256 = homepageFullReadonlyJSONHash(args)
	after, err := bbsSearchHTTPRawWitness(ctx, conn)
	if err != nil {
		g.observationError = err
		return
	}
	item.After = homepageFullOwnedHashes(after)
	if execErr != nil {
		item.Error = execErr.Error()
	}
	if result == nil {
		g.observationError = errors.New("isolated Search native write returned no result")
		return
	}
	rows, err := result.RowsAffected()
	if err != nil {
		g.observationError = err
		return
	}
	id, err := result.LastInsertId()
	if err != nil {
		g.observationError = err
		return
	}
	item.RowsAffected, item.LastInsertID = &rows, &id
	g.writes = append(g.writes, item)
}

func bbsSearchHTTPStages(queries []string) []string {
	var result []string
	for _, query := range queries {
		stage := bbsHTTPTemporaryStages([]string{query})
		if query == bbsSearchHTTPLogInsert {
			stage = []string{"log"}
		}
		if len(stage) != 0 && (len(result) == 0 || result[len(result)-1] != stage[0]) {
			result = append(result, stage[0])
		}
	}
	return result
}

func TestBBSSearchHTTPTraceKeepsCrossPoolVisitLogOrder(t *testing.T) {
	trace := &bbsSearchHTTPTrace{}
	query := &bbsSearchHTTPGuard{caseName: "fixture", trace: trace}
	command := &bbsSearchHTTPGuard{caseName: "fixture", trace: trace}
	count := "SELECT COUNT(`id`) FROM `wap_bbs` WHERE 1=2"
	query.record(count)
	query.record(count) // The connector may repeat the same prepare/query check.
	command.record("SELECT `_bbs_first`.id FROM `_bbs_first` JOIN `_bbs_last` ON 1=2")
	query.record("SELECT id FROM `sys_ad_show`")
	command.record(bbsHTTPTemporaryOnlineUpdate)
	command.record(bbsSearchHTTPLogInsert)
	query.record("SELECT html4_3 FROM `wap3_htmlcontent`")
	if got := bbsSearchHTTPStages(trace.queries); !reflect.DeepEqual(got, []string{"Count", "Page", "Ad", "Visit", "log"}) || len(trace.queries) != 6 {
		t.Fatal("cross-pool arrival trace reordered/dropped actual stages", got, trace.queries)
	}
	if strings.Count(bbsSearchHTTPLogInsert, "?") != 6 || !strings.Contains(bbsSearchHTTPLogInsert, "`oper_time`") || !strings.Contains(bbsSearchHTTPLogInsert, "MICROSECOND(CURRENT_TIMESTAMP(6))") {
		t.Fatal("exact existing Visit log shape/default-clock mapping changed")
	}
	for _, name := range []string{"kelin", "kelin_bbs_http_search_", "kelin_bbs_http_search_" + strings.Repeat("a", 31), "kelin_bbs_http_search_" + strings.Repeat("a", 32) + "`"} {
		if bbsSearchHTTPName.MatchString(name) {
			t.Fatal("owned schema whitelist admitted non-random/non-exact target", name)
		}
	}
}

func bbsSearchHTTPNext(t *testing.T, ddl string) int64 {
	t.Helper()
	match := regexp.MustCompile(` AUTO_INCREMENT=([0-9]+)`).FindStringSubmatch(ddl)
	if len(match) != 2 {
		t.Fatal("actual owned log allocator witness absent")
	}
	n, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil || n <= 0 {
		t.Fatal("actual owned log allocator witness invalid", err)
	}
	return n
}

func bbsSearchHTTPAssertRows(t *testing.T, before, after map[string]homepageChargeTableWitness, logID int64) {
	t.Helper()
	onlineBefore, onlineAfter := before["fcount"], after["fcount"]
	if onlineBefore.DDL != onlineAfter.DDL || !reflect.DeepEqual(onlineBefore.Rows.Columns, onlineAfter.Rows.Columns) || len(onlineBefore.Rows.Rows) != len(onlineAfter.Rows.Rows) {
		t.Fatal("online UPDATE changed table definition/columns/row count")
	}
	mutable := map[string]bool{"userid": true, "nickname": true, "classid": true, "classname": true, "ftime": true}
	for i, row := range onlineBefore.Rows.Rows {
		for j, cell := range row {
			if !mutable[onlineBefore.Rows.Columns[j]] && cell != onlineAfter.Rows.Rows[i][j] {
				t.Fatal("online UPDATE changed an unassigned column", onlineBefore.Rows.Columns[j])
			}
		}
	}
	logBefore, logAfter := before["wap_log"], after["wap_log"]
	if !reflect.DeepEqual(logBefore.Rows.Columns, logAfter.Rows.Columns) {
		t.Fatal("log INSERT changed complete column layout")
	}
	old := map[string]int{}
	idColumn := -1
	for i, name := range logBefore.Rows.Columns {
		if name == "id" {
			idColumn = i
		}
	}
	if idColumn < 0 {
		t.Fatal("log identity column absent")
	}
	for _, row := range logBefore.Rows.Rows {
		old[homepageFullReadonlyJSONHash(row)]++
	}
	newCount := 0
	for _, row := range logAfter.Rows.Rows {
		id := row[idColumn].String
		hash := homepageFullReadonlyJSONHash(row)
		if old[hash] > 0 {
			old[hash]--
			if old[hash] == 0 {
				delete(old, hash)
			}
			continue
		}
		newCount++
		if id != strconv.FormatInt(logID, 10) {
			t.Fatal("unexpected new log identity", id)
		}
		cells := map[string]sql.NullString{}
		for i, name := range logAfter.Rows.Columns {
			cells[name] = row[i]
		}
		for name, want := range map[string]string{"siteid": "1000", "oper_userid": "0", "oper_type": "1", "log_info": "\u6b63\u5728\u8bba\u575b\u67e5\u8be2\u5173\u952e\u5b57:invalid", "oper_ip": "127.0.0.1"} {
			if !cells[name].Valid || cells[name].String != want {
				t.Fatal("actual original Search log value differs", name, cells[name])
			}
		}
		if !cells["oper_time"].Valid || cells["oper_time"].String == "" {
			t.Fatal("native datetime log clock absent")
		}
	}
	if len(old) != 0 || newCount != 1 {
		t.Fatal("log INSERT did not preserve old complete rows/add exactly one")
	}
}

type bbsSearchHTTPReceipt struct {
	ClassID                                       string
	SyntheticClass                                bool
	Name, Method, URL                             string
	Status                                        int
	RuntimeError                                  string `json:"runtime_error,omitempty"`
	BodySHA256, HeadersSHA256, SessionSHA256      string
	BodyBytes                                     int
	SessionEmitted, CSSMatched, CRLFTail, Flushed bool
	Stages, Queries                               []string
	Writes                                        []homepageFullOwnedPrefix
	Before, After                                 map[string]string
	LogNextBefore, LogNextAfter                   int64
}

// Real Router/base Load/Search/BLL/DAL/Visit/Render/Complete. Independent owned
// metadata avoids TEMPORARY reopen and never substitutes a page/model callback.
func TestMySQLWAPBookListSearchIsolatedHTTP(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_SEARCH_HTTP_ISOLATED") != "1" || os.Getenv("KELIN_TEST_MYSQL_CONFIG") == "" {
		t.Skip("requires explicit approved local isolated forum HTTP acceptance")
	}
	path, err := filepath.Abs(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("isolated Search restricted to managed local kelin source", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_USER_VISIT_PASSWORD"
	cfg.MySQL.MaxOpenConnections, cfg.MySQL.MaxIdleConnections, cfg.MySQL.ConnectionMaxLifetime = 1, 1, 0
	sourceGuard := &bbsSearchHTTPGuard{schema: "kelin", source: true}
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
	var online int
	if err := source.QueryRow("SELECT COUNT(*) FROM `fcount` WHERE fuserid=1000 AND userid=0 AND fip='127.0.0.1'").Scan(&online); err != nil || online != 1 {
		t.Fatal("one actual source current-IP guest required; no reseed", online, err)
	}
	adRaw, err := os.ReadFile(filepath.Join("..", "repository", "testdata", "sql_wap_ad_show_v1.json"))
	if err != nil || strings.ToUpper(homepageFullReadonlyHash(adRaw)) != "80A8C470BDAA31C501E3C48BC3B0E5D89BACEC2656E492D773617E1F422A9773" {
		t.Fatal("original empty ad evidence changed", err)
	}
	logRaw, err := os.ReadFile(filepath.Join("..", "repository", "testdata", "mysql_wap_log_visit_write_ddl.txt"))
	if err != nil {
		t.Fatal(err)
	}
	logDDL := strings.TrimSpace(strings.ReplaceAll(string(logRaw), "\r\n", "\n"))
	logShape, err := homepageChargeDDLShape(logDDL)
	if err != nil || !strings.HasPrefix(logDDL, "CREATE TABLE `wap_log` (") || !strings.Contains(logDDL, "`oper_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)") || strings.Contains(logDDL, "PRIMARY KEY") {
		t.Fatal("complete frozen mapped log DDL invalid", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_bbs_http_search_" + hex.EncodeToString(random[:])
	sourceGuard.createName = schema
	var exists int
	if err := source.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 || !bbsSearchHTTPName.MatchString(schema) {
		t.Fatal("fresh owned schema identity failed", err)
	}
	var commandDB, queryDB *sql.DB
	created, dropped := false, false
	var afterSource map[string]homepageChargeTableWitness
	var catalogAfter string
	cleanup := func() {
		if dropped {
			return
		}
		for _, db := range []*sql.DB{queryDB, commandDB} {
			if db != nil {
				_ = db.Close()
			}
		}
		if created {
			if !bbsSearchHTTPName.MatchString(schema) || !sourceGuard.owned {
				t.Error("isolated Search DROP ownership lost")
				return
			}
			rows, err := source.Query("SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", schema)
			if err != nil {
				t.Error(err)
				return
			}
			valid := true
			for rows.Next() {
				var name, kind string
				if err := rows.Scan(&name, &kind); err != nil || kind != "BASE TABLE" {
					valid = false
				}
				allowed := name == "sys_ad_show"
				for _, table := range bbsHTTPTemporaryTables {
					allowed = allowed || table.name == name
				}
				valid = valid && allowed
			}
			if rows.Err() != nil || rows.Close() != nil {
				valid = false
			}
			var extras int
			if err := source.QueryRow("SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)", schema, schema, schema).Scan(&extras); err != nil || extras != 0 || !valid {
				t.Error("isolated Search DROP refused: unexpected owned objects", err)
				return
			}
			if _, err := source.Exec("DROP DATABASE `" + schema + "`"); err != nil {
				t.Error(err)
				return
			}
			sourceGuard.owned, created = false, false
			if err := source.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
				t.Error("isolated Search independently observed DROP absence failed", err)
				return
			}
			t.Logf("isolated Search owned schema %s DROP independently confirmed absent", schema)
		}
		afterSource = bbsHTTPTemporaryWitness(t, source, false)
		catalogAfter = bbsHTTPTemporaryCatalog(t, source)
		bbsHTTPTemporaryAdMissing(t, source)
		if !reflect.DeepEqual(beforeSource, afterSource) || catalogBefore != catalogAfter {
			t.Error("isolated Search changed complete source nine-table rows/DDL/catalog")
		}
		dropped = true
	}
	t.Cleanup(cleanup)
	if _, err := source.Exec("CREATE DATABASE `" + schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	created, sourceGuard.owned = true, true
	ddl, seed, made := map[string]string{}, map[string]string{}, map[string]bool{}
	for name, table := range beforeSource {
		if !strings.HasPrefix(table.DDL, "CREATE TABLE `"+name+"` (") || homepageChargeOriginalQualifier.MatchString(table.DDL) || strings.Contains(table.DDL, ";") {
			t.Fatal("unproved original table DDL", name)
		}
		ddl[name] = table.DDL
		columns := make([]string, len(table.Rows.Columns))
		for i, name := range table.Rows.Columns {
			if strings.ContainsAny(name, "`\x00") {
				t.Fatal("unsafe original column identifier")
			}
			columns[i] = "`" + name + "`"
		}
		seed[name] = "INSERT INTO `" + name + "` (" + strings.Join(columns, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",") + ")"
	}
	ddl["wap_log"] = logDDL
	ddl["sys_ad_show"] = strings.Replace(bbsHTTPTemporaryAdDDL, "CREATE TEMPORARY TABLE ", "CREATE TABLE ", 1)
	isolated := cfg.MySQL
	isolated.Database = schema
	commandGuard := &bbsSearchHTTPGuard{schema: schema, uuid: sourceGuard.uuid, setup: true, ddl: ddl, seed: seed, created: made}
	queryGuard := &bbsSearchHTTPGuard{schema: schema, uuid: sourceGuard.uuid, readOnly: true, ddl: ddl, seed: seed, created: made}
	trace := &bbsSearchHTTPTrace{}
	commandGuard.trace, queryGuard.trace = trace, trace
	commandDB, err = database.OpenGuardedLegacyCommandPool(isolated, commandGuard.check, commandGuard.observe)
	if err != nil {
		t.Fatal(err)
	}
	queryDB, err = database.OpenGuardedLegacyCommandPool(isolated, queryGuard.check)
	if err != nil {
		t.Fatal(err)
	}
	for _, db := range []*sql.DB{queryDB, commandDB} {
		if err := db.PingContext(context.Background()); err != nil || !database.LegacyCommandUsesMatchedRows(db) {
			t.Fatal("isolated Search actual matched-row pool identity", err)
		}
	}
	if sourceGuard.id == queryGuard.id || sourceGuard.id == commandGuard.id || queryGuard.id == commandGuard.id {
		t.Fatal("isolated Search requires three distinct real sessions")
	}
	for _, table := range append(append([]struct{ name, key string }{}, bbsHTTPTemporaryTables...), struct{ name, key string }{"sys_ad_show", "id"}) {
		name := table.name
		if _, err := commandDB.Exec(ddl[name]); err != nil {
			t.Fatal("owned original mapped DDL create", name, err)
		}
		made[name] = true
		if name == "sys_ad_show" {
			// This fresh owned table was created only by the exact complete
			// mapped constant. Pin MySQL's expanded rendering, not the compact
			// input's whitespace/index ordering, for all subsequent accesses.
			var actualName, actualDDL string
			if err := queryDB.QueryRow("SHOW CREATE TABLE `sys_ad_show`").Scan(&actualName, &actualDDL); err != nil || actualName != name || !strings.HasPrefix(actualDDL, "CREATE TABLE `sys_ad_show` (") {
				t.Fatal("owned mapped advertisement native DDL witness", err)
			}
			ddl[name] = actualDDL
		}
		for _, row := range beforeSource[name].Rows.Rows {
			values := make([]any, len(row))
			for i, cell := range row {
				if cell.Valid {
					values[i] = cell.String
				}
			}
			if _, err := commandDB.Exec(seed[name], values...); err != nil {
				t.Fatal("owned complete source row clone", name, err)
			}
		}
	}
	cloned := bbsHTTPTemporaryWitness(t, queryDB, true)
	for name, original := range beforeSource {
		actual := cloned[name]
		if !reflect.DeepEqual(original.Rows, actual.Rows) {
			t.Fatal("owned full source rows differ", name)
		}
		a, ae := homepageChargeDDLShape(original.DDL)
		b, be := homepageChargeDDLShape(actual.DDL)
		if name == "wap_log" {
			a, ae = logShape, nil
		}
		if ae != nil || be != nil || a != b {
			t.Fatal("owned complete mapped DDL differs", name, ae, be)
		}
		if name != "wap_log" && !reflect.DeepEqual(bbsHTTPTemporaryAllocator.FindAllString(original.DDL, -1), bbsHTTPTemporaryAllocator.FindAllString(actual.DDL, -1)) {
			t.Fatal("owned source allocator differs", name)
		}
	}
	// An explicitly synthetic DB record, never an auth.Class callback. Every
	// physical column is supplied; real base Load joins the copied systype.
	classTypeID := ""
	typeIDColumn, typePathColumn := -1, -1
	for i, name := range beforeSource["systype"].Rows.Columns {
		switch strings.ToLower(name) {
		case "typeid":
			typeIDColumn = i
		case "typepath":
			typePathColumn = i
		}
	}
	if typeIDColumn < 0 || typePathColumn < 0 {
		t.Fatal("complete original systype linkage columns missing")
	}
	for _, row := range beforeSource["systype"].Rows.Rows {
		if row[typePathColumn].Valid && strings.EqualFold(row[typePathColumn].String, "bbs/index.aspx") {
			classTypeID = row[typeIDColumn].String
			break
		}
	}
	if n, err := strconv.ParseInt(classTypeID, 10, 32); err != nil || n <= 0 {
		t.Fatal("existing original bbs systype linkage unavailable", err)
	}
	classValues := map[string]string{
		"classid": "42", "childid": "0", "userid": "1000", "classname": "synthetic-forum-42", "typeid": classTypeID,
		"position": "left", "smallimg": "", "siteimg": "NetImages/no.gif", "sitelist": "1", "siterowremark": "", "sitedowntip": "",
		"hits": "0", "articlenum": "0", "adminusername": "", "introduce": "", "rank": "0", "creatdate": "2000-01-01 00:00:00",
		"ismodel": "0", "ishidden": "0", "password": "", "needmoney": "", "submoney": "", "allowuser": "", "topicid": "",
		"bbsface": "", "bbstype": "", "total": "0", "hangbiaoshi": "0", "ischeck": "0",
	}
	classFixture := make([]any, len(beforeSource["class"].Rows.Columns))
	if len(classValues) != len(classFixture) {
		t.Fatal("synthetic full class fixture requires exact original complete column layout")
	}
	for i, name := range beforeSource["class"].Rows.Columns {
		value, ok := classValues[strings.ToLower(name)]
		if !ok {
			t.Fatal("synthetic full class fixture lacks original column", name)
		}
		classFixture[i] = value
	}
	var classExists int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` WHERE classid=42").Scan(&classExists); err != nil || classExists != 0 {
		t.Fatal("class42 synthetic fixture refuses existing original row", err)
	}
	if _, err := commandDB.Exec(seed["class"], classFixture...); err != nil {
		t.Fatal("owned complete synthetic class42 row insert", err)
	}
	var fixtureCount int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` c INNER JOIN `systype` s ON c.typeid=s.typeid WHERE c.classid=42 AND c.userid=1000 AND s.typepath='bbs/index.aspx' AND c.allowUser='' AND c.needMoney='' AND c.password='' AND c.smallimg=''").Scan(&fixtureCount); err != nil || fixtureCount != 1 {
		t.Fatal("synthetic original complete class42 linkage/public input differs", err)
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
	authorityPath := filepath.Join(t.TempDir(), "forum-search-isolated-authority.json")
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
	users := repository.Users{DB: queryDB, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntimeWithCommands(users, commandDB, now)
	flow := LegacyFlow{Users: users, MobileUAs: repository.MobileUAs{DB: queryDB, Timeout: cfg.MySQL.QueryTimeout}, WAPSettings: settings, WAPStatics: statics, WAPBLL: bll, WAPCache: NewWAPCacheRuntime(settings, bll, now, culture), Culture: culture, Sessions: sessions, Now: now, TickCount: legacy.EnvironmentTickCount, SelfLicenses: authority, LicenseOperations: &sync.Mutex{}, OfficialDomain: cfg.Branding.OfficialDomain}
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
	ownedCSS, err := users.GetWAPUserCSS(context.Background(), legacy.TextFromString("1000"), legacy.TextFromString("0"))
	if err != nil || !reflect.DeepEqual(sourceCSS, ownedCSS) {
		t.Fatal("real source/owned CSS selection differs", err)
	}
	wantCSS := strings.ReplaceAll(ownedCSS.Trim().String(), "[width]", "320")
	webBase := flow.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	open, err := webBase.Page.WebTemplate.OpenWeb()
	if err != nil {
		t.Fatal(err)
	}
	web, err := auth.ShowWAPWEBList(auth.WAPWebTemplateState{Open: open, Version: legacy.TextFromString("4"), SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString("0"), CSS: legacy.TextFromString("0")}, webBase.Page.WebTemplate.Template)
	if err != nil {
		t.Fatal("actual owned WEB-list selection", err)
	}
	if len(web) != 0 {
		t.Fatal("root owned source has nonempty WEB template; this minimal Complete profile requires actual empty selection, not a replacement")
	}
	nonrootWeb, err := auth.ShowWAPWEBList(auth.WAPWebTemplateState{Open: open, Version: legacy.TextFromString("4"), SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString("42"), CSS: legacy.TextFromString("0")}, webBase.Page.WebTemplate.Template)
	if err != nil || len(nonrootWeb) != 0 {
		t.Fatal("actual owned class42 WEB selection must be empty; no root template fallback/replacement", err)
	}
	commandGuard.setup = false
	refused := []string{bbsHTTPTemporaryOnlineUpdate + "; DELETE FROM `user`", bbsSearchHTTPLogInsert + " /* altered */", "DELETE FROM `wap_log`", "UPDATE `class` SET `classname`='x'", "USE `kelin`", "INSERT INTO `fcount` (`fid`) VALUES (0)", "UPDATE `fcount` f JOIN `user` u ON f.userid=u.userid SET u.userid=0"}
	for _, sql := range refused {
		if _, err := commandDB.Exec(sql); err == nil || len(commandGuard.writes) != 0 || commandGuard.prefix != nil {
			t.Fatal("exact runtime guard admitted unapproved write", sql, err)
		}
	}
	var receipts []bbsSearchHTTPReceipt
	priorSession := ""
	for _, input := range []struct{ name, method, path, query, body, classID string }{
		{"root-search-invalid-pub-get", "GET", "/bbs/book_list.aspx", "siteid=1000&classid=0&sid=-4-0-0-0-320&action=search&type=pub&key=invalid", "", "0"},
		{"root-search-uppercase-post-form-first", "POST", "/BBS/BOOK_LIST.ASPX", "siteid=1000&classid=0&sid=-4-0-0-0-320&action=hot&type=title&key=1", "action=search&type=pub&key=invalid", "0"},
		{"root-search-post-form-first", "POST", "/bbs/book_list.aspx", "siteid=1000&classid=0&sid=-4-0-0-0-320&action=good&type=author&key=2", "action=search&type=pub&key=invalid", "0"},
		{"nonroot-search-invalid-pub-get", "GET", "/bbs/book_list.aspx", "siteid=1000&classid=42&sid=-4-0-0-0-320&action=search&type=pub&key=invalid", "", "42"},
		{"nonroot-search-uppercase-post-form-first", "POST", "/BBS/BOOK_LIST.ASPX", "siteid=1000&classid=0&sid=-4-0-0-0-320&action=hot&type=title&key=1", "classid=42&action=search&type=pub&key=invalid", "42"},
	} {
		before := bbsHTTPTemporaryWitness(t, queryDB, true)
		commandGuard.caseName, queryGuard.caseName = input.name, input.name
		commandGuard.queries, queryGuard.queries, commandGuard.writes = nil, nil, nil
		trace.queries = nil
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
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request.WithContext(ctx))
		cancel()
		queries := append([]string{}, trace.queries...)
		writes := append([]homepageFullOwnedPrefix{}, commandGuard.writes...)
		commandGuard.caseName, queryGuard.caseName = "", ""
		after := bbsHTTPTemporaryWitness(t, queryDB, true)
		item := bbsSearchHTTPReceipt{Name: input.name, Method: input.method, URL: request.URL.String(), Status: w.Code, BodySHA256: homepageFullReadonlyHash(w.Body.Bytes()), BodyBytes: w.Body.Len(), HeadersSHA256: homepageFullReadonlyJSONHash(w.Header()), CSSMatched: strings.Contains(w.Body.String(), wantCSS), CRLFTail: strings.HasSuffix(w.Body.String(), "\r\n"), Flushed: w.Flushed, Stages: bbsSearchHTTPStages(queries), Queries: queries, Writes: writes, Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), LogNextBefore: bbsSearchHTTPNext(t, before["wap_log"].DDL), LogNextAfter: bbsSearchHTTPNext(t, after["wap_log"].DDL)}
		if runtime.returned != nil {
			item.RuntimeError = runtime.returned.Error()
		}
		item.ClassID, item.SyntheticClass = input.classID, input.classID == "42"
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == ASPNETSessionCookieName {
				item.SessionEmitted = true
			}
		}
		jar.SetCookies(request.URL, w.Result().Cookies())
		for _, cookie := range jar.Cookies(request.URL) {
			if cookie.Name == ASPNETSessionCookieName {
				item.SessionSHA256 = homepageFullReadonlyHash([]byte(cookie.Value))
			}
		}
		receipts = append(receipts, item)
		if runtime.calls != calls+1 || commandGuard.observationError != nil || commandGuard.prefix != nil || item.SessionSHA256 == "" {
			t.Fatal("actual Router/session/native write receipt incomplete", input.name, item.RuntimeError, commandGuard.observationError)
		}
		if priorSession == "" {
			if !item.SessionEmitted {
				t.Fatal("first natural session cookie absent")
			}
			priorSession = item.SessionSHA256
		} else if item.SessionEmitted || priorSession != item.SessionSHA256 {
			t.Fatal("natural CookieJar session replaced", input.name)
		}
		falseQueries := 0
		for _, sql := range queries {
			if strings.Contains(sql, "1=2") {
				falseQueries++
			}
			if strings.Contains(strings.ToUpper(sql), " LIKE ") || strings.Contains(strings.ToLower(sql), "book_pub='") {
				t.Fatal("form-first Search took another branch", input.name, sql)
			}
		}
		if falseQueries != 2 {
			t.Fatal("invalid pub requires real Count and Page false predicates", input.name, falseQueries)
		}
		title := "\u67e5\u8be2\u5185\u5bb9:invalid"
		if input.classID == "42" {
			title = "synthetic-forum-42:invalid"
		}
		if w.Code != http.StatusOK || runtime.returned != nil || !w.Flushed || w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("X-Kelin-Preview") != "" || !item.CSSMatched || !item.CRLFTail || !strings.Contains(w.Body.String(), title) || !strings.Contains(w.Body.String(), "\u6682\u65e0\u8bb0\u5f55") || strings.Contains(w.Body.String(), "bbs/book_view.aspx?") || !reflect.DeepEqual(item.Stages, []string{"Count", "Page", "Ad", "Visit", "log"}) {
			t.Fatal("real Search/Render/Complete chain failed", input.name, item.Status, item.RuntimeError, item.Stages)
		}
		if len(writes) != 2 || writes[0].NativeSQL != bbsHTTPTemporaryOnlineUpdate || writes[1].NativeSQL != bbsSearchHTTPLogInsert || writes[0].Error != "" || writes[1].Error != "" || writes[0].RowsAffected == nil || *writes[0].RowsAffected != 1 || writes[1].RowsAffected == nil || *writes[1].RowsAffected != 1 || writes[1].LastInsertID == nil || *writes[1].LastInsertID != item.LogNextBefore || item.LogNextAfter != item.LogNextBefore+1 {
			t.Fatal("actual original online/log writes or allocator differ", input.name, writes)
		}
		for name, table := range before {
			if name != "fcount" && name != "wap_log" && !reflect.DeepEqual(table, after[name]) {
				t.Fatal("Search changed non-Visit owned table", name)
			}
		}
		if len(after["wap_log"].Rows.Rows) != len(before["wap_log"].Rows.Rows)+1 || len(after["sys_ad_show"].Rows.Rows) != 0 {
			t.Fatal("actual log row/ad empty witness differs")
		}
		bbsSearchHTTPAssertRows(t, before, after, item.LogNextBefore)
		if !reflect.DeepEqual(beforeSource, bbsHTTPTemporaryWitness(t, source, false)) || catalogBefore != bbsHTTPTemporaryCatalog(t, source) {
			t.Fatal("request changed source full nine-table rows/DDL/catalog")
		}
		bbsHTTPTemporaryAdMissing(t, source)
		t.Logf("%s: 200 actual Count/Page/Ad/Visit/log/Render/Complete, two native writes, log identity %d", input.name, item.LogNextBefore)
	}
	authorityAfter, err := os.ReadFile(authorityPath)
	if err != nil || !reflect.DeepEqual(authorityBefore, authorityAfter) {
		t.Fatal("test-owned authority changed during HTTP", err)
	}
	cleanup()
	if t.Failed() || !dropped {
		return
	}
	if reportPath := os.Getenv("KELIN_TEST_BBS_SEARCH_HTTP_REPORT"); reportPath != "" {
		report := map[string]any{"purpose": "real isolated forum HTTP invalid-pub false branch; not original IIS end-to-end equivalence", "case_count": len(receipts), "receipts": receipts, "owned_schema": schema, "owned_schema_drop_independently_absent": true, "source_before_sha256": homepageFullOwnedHashes(beforeSource), "source_after_sha256": homepageFullOwnedHashes(afterSource), "source_catalog_before_sha256": catalogBefore, "source_catalog_after_sha256": catalogAfter, "source_nine_table_rows_ddl_catalog_unchanged": true, "source_ad_absent": true, "original_ad_oracle_sha256": homepageFullReadonlyHash(adRaw), "owned_empty_ad_rows": 0, "complete_log_mapped_ddl_sha256": homepageFullReadonlyHash([]byte(logDDL)), "source_log_ddl_sha256": homepageFullReadonlyHash([]byte(beforeSource["wap_log"].DDL)), "owned_log_ddl_intentionally_uses_frozen_original_mapping_only": true, "source_connection_id": sourceGuard.id, "query_connection_id": queryGuard.id, "command_connection_id": commandGuard.id, "server_uuid": sourceGuard.uuid, "query_connection_checks": queryGuard.checks, "command_connection_checks": commandGuard.checks, "single_connection_no_reconnect_each_pool": true, "runtime_unknown_writes_refused": len(refused), "source_css_sha256": homepageFullReadonlyJSONHash(sourceCSS), "owned_css_sha256": homepageFullReadonlyJSONHash(ownedCSS), "actual_existing_web_template_empty": true, "test_authority_unchanged": true, "flow_clock": ordinary.Format(time.RFC3339Nano), "sql_trace_boundary": "guard arrivals on real distinct pinned query/command sessions; SELECT completion proved by successful real HTTP, writes have completed native result and full ten-table pre/post hashes; render/Complete proved by unchanged real route, CRLF literal tail, flushed 200", "pending": []string{"original IIS full HTTP equivalence", "numeric pub sequence compiler", "nonroot synthetic full-class HTTP fixture"}}
		report["synthetic_fixture"] = map[string]any{"classid": 42, "siteid": 1000, "complete_original_class_column_count": len(classFixture), "full_class_insert_values_sha256": homepageFullReadonlyJSONHash(classFixture), "original_systype_typeid": classTypeID, "permissions": "allowUser/needMoney/password/smallimg empty; real base CheckUserView/typePath/closed-column gates are not replaced", "scope": "one synthetic complete DB row only in owned schema; no auth model callbacks, no posts seeded, not evidence of nonempty forum completion"}
		report["actual_nonroot_web_template_empty"] = true
		report["pending"] = []string{"original IIS full HTTP equivalence", "numeric pub sequence compiler", "nonempty forum posts/permissions/payment/trial branches beyond this empty public fixture"}
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(reportPath, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
