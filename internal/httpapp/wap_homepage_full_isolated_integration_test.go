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
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

var homepageFullOwnedTables = []struct{ name, key string }{
	{"user", "userid"}, {"fcount", "fid"}, {"vcount", "vid"}, {"class", "classid"},
	{"systype", "typeid"}, {"wap2_style", "id"}, {"wap_log", "id"},
	// Reached by the real Ver4 route: native Error 1146 proved this missing
	// owned read table; copy original rows/DDL, never synthesize a template.
	{"wap3_htmlcontent", "classid"},
}

func homepageFullOwnedSort(rows *homepageVisitRows) {
	sort.Slice(rows.Rows, func(i, j int) bool {
		for column := range rows.Columns {
			a, b := rows.Rows[i][column], rows.Rows[j][column]
			if a.Valid != b.Valid {
				return !a.Valid
			}
			if a.String != b.String {
				return a.String < b.String
			}
		}
		return false
	})
}

func homepageFullOwnedWitness(t *testing.T, db *sql.DB) map[string]homepageChargeTableWitness {
	t.Helper()
	result := map[string]homepageChargeTableWitness{}
	for _, table := range homepageFullOwnedTables {
		rows := homepageVisitReadRows(t, db, table.name, table.key)
		homepageFullOwnedSort(&rows)
		result[table.name] = homepageChargeTableWitness{Rows: rows, DDL: homepageVisitReadDDL(t, db, table.name)}
	}
	return result
}

func homepageFullOwnedRawWitness(ctx context.Context, conn driver.Conn) (map[string]homepageChargeTableWitness, error) {
	result := map[string]homepageChargeTableWitness{}
	for _, table := range homepageFullOwnedTables {
		rows, err := homepageChargeRawRows(ctx, conn, "SELECT * FROM `"+table.name+"` ORDER BY `"+table.key+"`")
		if err != nil {
			return nil, err
		}
		homepageFullOwnedSort(&rows)
		ddl, err := homepageChargeRawRows(ctx, conn, "SHOW CREATE TABLE `"+table.name+"`")
		if err != nil || len(ddl.Rows) != 1 || len(ddl.Rows[0]) != 2 || !ddl.Rows[0][1].Valid {
			return nil, fmt.Errorf("full homepage native DDL witness %s: %w", table.name, err)
		}
		result[table.name] = homepageChargeTableWitness{Rows: rows, DDL: ddl.Rows[0][1].String}
	}
	return result, nil
}

func homepageFullOwnedHashes(value map[string]homepageChargeTableWitness) map[string]string {
	result := map[string]string{}
	for name, table := range value {
		result[name] = homepageFullReadonlyJSONHash(table)
	}
	return result
}

func homepageFullOwnedClonedEqual(t *testing.T, source, copied map[string]homepageChargeTableWitness) bool {
	t.Helper()
	allocator := regexp.MustCompile(` AUTO_INCREMENT=([0-9]+)`)
	for name, original := range source {
		actual, ok := copied[name]
		if !ok || !reflect.DeepEqual(original.Rows, actual.Rows) {
			return false
		}
		originalShape, originalErr := homepageChargeDDLShape(original.DDL)
		actualShape, actualErr := homepageChargeDDLShape(actual.DDL)
		if originalErr != nil || actualErr != nil || originalShape != actualShape || !reflect.DeepEqual(allocator.FindAllString(original.DDL, -1), allocator.FindAllString(actual.DDL, -1)) {
			return false
		}
	}
	return len(source) == len(copied)
}

type homepageFullOwnedPrefix struct {
	Case            string            `json:"case"`
	NativeSQL       string            `json:"native_sql"`
	ArgumentsSHA256 string            `json:"arguments_sha256"`
	RowsAffected    *int64            `json:"rows_affected,omitempty"`
	LastInsertID    *int64            `json:"last_insert_id,omitempty"`
	Error           string            `json:"error,omitempty"`
	ResultError     string            `json:"result_error,omitempty"`
	Before          map[string]string `json:"full_table_rows_ddl_before_sha256"`
	After           map[string]string `json:"full_table_rows_ddl_after_sha256"`
}

type homepageFullOwnedCommandGuard struct {
	base             *homepageChargeSession
	mu               sync.Mutex
	capture          bool
	caseName         string
	before           map[string]homepageChargeTableWitness
	query            string
	prefixes         []homepageFullOwnedPrefix
	observationError error
}

func homepageFullOwnedWriteTable(query string) string {
	// Only this existing login statement is allowed without quoted table names;
	// do not broaden the owned guard to arbitrary unquoted writes.
	if query == "INSERT INTO wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip) VALUES (?,?,?,2,'\u767b\u5f55\u6210\u529f!',?)" {
		return "wap_log"
	}
	upper := strings.ToUpper(strings.TrimSpace(query))
	if strings.HasPrefix(upper, "UPDATE `WAP2_STYLE` SET `STYLE_TYPE`=") {
		return "wap2_style"
	}
	if query == "UPDATE `class` SET `position`=? WHERE `userid`=? AND `classid`=?" ||
		query == "UPDATE `class` SET `rank`=? WHERE `userid`=? AND `classid`=?" {
		return "class"
	}
	if query == "UPDATE `class` SET `introduce`=? WHERE `classid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))" ||
		query == "UPDATE `class` SET `sitedowntip`=? WHERE `classid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))" {
		return "class"
	}
	for _, table := range []string{"user", "fcount", "vcount", "wap_log"} {
		quoted := "`" + strings.ToUpper(table) + "`"
		for _, prefix := range []string{"UPDATE " + quoted + " ", "INSERT INTO " + quoted + " ", "INSERT INTO " + quoted + "(", "DELETE FROM " + quoted + " "} {
			if strings.HasPrefix(upper, prefix) {
				return table
			}
		}
	}
	return ""
}

func (g *homepageFullOwnedCommandGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	if err := g.base.check(ctx, conn, query); err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.capture || query == "" {
		return nil
	}
	upper := strings.ToUpper(strings.TrimSpace(query))
	if strings.HasPrefix(upper, "SELECT ") || strings.HasPrefix(upper, "SHOW ") {
		return nil
	}
	if homepageFullOwnedWriteTable(query) == "" {
		return errors.New("full homepage runtime refuses non-owned/non-business write or session changes")
	}
	before, err := homepageFullOwnedRawWitness(ctx, conn)
	if err != nil {
		return err
	}
	g.before, g.query = before, query
	return nil
}

func (g *homepageFullOwnedCommandGuard) observe(ctx context.Context, conn driver.Conn, query string, args []driver.NamedValue, result driver.Result, execErr error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.capture || homepageFullOwnedWriteTable(query) == "" {
		return
	}
	if g.before == nil || g.query != query {
		g.observationError = errors.New("full homepage native prefix lost its actual pre-exec snapshot")
		return
	}
	after, err := homepageFullOwnedRawWitness(ctx, conn)
	if err != nil {
		g.observationError = err
		return
	}
	item := homepageFullOwnedPrefix{Case: g.caseName, NativeSQL: query, ArgumentsSHA256: homepageFullReadonlyJSONHash(args), Before: homepageFullOwnedHashes(g.before), After: homepageFullOwnedHashes(after)}
	if execErr != nil {
		item.Error = execErr.Error()
	}
	if result != nil {
		rows, rowsErr := result.RowsAffected()
		id, idErr := result.LastInsertId()
		if rowsErr == nil {
			item.RowsAffected = &rows
		} else {
			item.ResultError = rowsErr.Error()
		}
		if idErr == nil {
			item.LastInsertID = &id
		}
	}
	g.prefixes = append(g.prefixes, item)
	g.before, g.query = nil, ""
}

type homepageFullOwnedHTTP struct {
	Name                 string                    `json:"name"`
	FlowClock            string                    `json:"flow_clock"`
	NativeClock          string                    `json:"native_clock"`
	IP                   string                    `json:"ip"`
	Error                string                    `json:"error,omitempty"`
	Status               int                       `json:"status"`
	ContentType          string                    `json:"content_type"`
	BodySHA256           string                    `json:"body_sha256"`
	BodyBytes            int                       `json:"body_bytes"`
	Committed            bool                      `json:"committed"`
	Ended                bool                      `json:"ended"`
	Version              string                    `json:"version"`
	SiteID               string                    `json:"siteid"`
	UserID               string                    `json:"userid"`
	ClassID              string                    `json:"classid"`
	SessionCookieEmitted bool                      `json:"session_cookie_emitted"`
	SessionIDSHA256      string                    `json:"session_id_sha256"`
	SessionValuesSHA256  string                    `json:"session_values_sha256"`
	CookieHeadersSHA256  string                    `json:"set_cookie_headers_sha256"`
	CookieNames          []string                  `json:"response_cookie_names"`
	Before               map[string]string         `json:"full_table_rows_ddl_before_sha256"`
	After                map[string]string         `json:"full_table_rows_ddl_after_sha256"`
	Prefixes             []homepageFullOwnedPrefix `json:"actual_native_exec_prefixes"`
}

type homepageFullOwnedRouteHTTP struct {
	Name                    string                    `json:"name"`
	Method                  string                    `json:"method"`
	URL                     string                    `json:"url"`
	StateNote               string                    `json:"state_note"`
	RequestBodySHA256       string                    `json:"request_body_sha256"`
	RequestHeadersSHA256    string                    `json:"request_headers_sha256"`
	RequestCookiesSHA256    string                    `json:"request_cookies_sha256"`
	ResponseHeadersSHA256   string                    `json:"response_headers_sha256"`
	ResponseCookiesSHA256   string                    `json:"response_set_cookie_headers_sha256"`
	ResponseCookieNames     []string                  `json:"response_cookie_names"`
	Status                  int                       `json:"status"`
	ContentType             string                    `json:"content_type"`
	BodySHA256              string                    `json:"body_sha256"`
	BodyBytes               int                       `json:"body_bytes"`
	CSSSHA256               string                    `json:"expected_actual_database_css_sha256"`
	CSSWidth320             bool                      `json:"actual_css_width_320"`
	CSSMatchesOriginal      bool                      `json:"actual_css_matches_original_selection"`
	SourceCSSHasWidthMarker bool                      `json:"source_css_has_width_marker"`
	CSSSelectionEmpty       bool                      `json:"source_owned_css_selection_empty"`
	RequestedWidth          string                    `json:"requested_sid_width"`
	SourceCSSSHA256         string                    `json:"source_selected_css_sha256"`
	OwnedCSSSHA256          string                    `json:"owned_selected_css_sha256"`
	CSSNote                 string                    `json:"css_note"`
	SessionIDSHA256         string                    `json:"session_id_sha256"`
	SessionCookieEmitted    bool                      `json:"session_cookie_emitted"`
	Before                  map[string]string         `json:"full_table_rows_ddl_before_sha256"`
	After                   map[string]string         `json:"full_table_rows_ddl_after_sha256"`
	PrefixesSHA256          string                    `json:"actual_native_exec_prefixes_sha256"`
	Prefixes                []homepageFullOwnedPrefix `json:"actual_native_exec_prefixes"`
	OriginalLoadError       string                    `json:"original_runtime_error,omitempty"`
}

type homepageFullOwnedObservedRuntime struct {
	WAPHomepageRuntime
	loadError error
}

func (f *homepageFullOwnedObservedRuntime) ServeWAPHomepage(c *gin.Context) error {
	// Observe only the actual runtime return; preserve its state, transport,
	// business callbacks and error. No diagnostic replay changes the chain.
	err := f.WAPHomepageRuntime.ServeWAPHomepage(c)
	f.loadError = err
	return err
}

func TestMySQLWAPHomepageFullIsolatedHTTP(t *testing.T) {
	if os.Getenv("KELIN_TEST_HOMEPAGE_FULL_ISOLATED") != "1" || os.Getenv("KELIN_TEST_MYSQL_CONFIG") == "" {
		t.Skip("requires explicit local full-homepage owned database acceptance")
	}
	path, err := filepath.Abs(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("full homepage acceptance restricted to managed local kelin source", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_USER_VISIT_PASSWORD"
	cfg.MySQL.MaxOpenConnections, cfg.MySQL.MaxIdleConnections, cfg.MySQL.ConnectionMaxLifetime = 1, 1, 0
	sourceGuard := &homepageChargeSession{schema: "kelin", source: true, owned: map[string]bool{}}
	source, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, sourceGuard.check)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = source.Close() })
	if err := source.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	beforeSource := homepageFullOwnedWitness(t, source)
	homepageChargeBanklogMissing(t, source)
	resolve := func(name string) string {
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(filepath.Dir(path), name)
	}
	authorityPath := resolve(cfg.SelfLicense.StateFile)
	authorityBefore, err := os.ReadFile(authorityPath)
	if err != nil {
		t.Fatal("authority must already exist; no issuer creation", err)
	}
	authority, err := licensing.OpenAuthority(authorityPath, cfg.SelfLicense.TrustedPublicKey, cfg.SelfLicense.CanIssue)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if after := homepageFullOwnedWitness(t, source); !reflect.DeepEqual(beforeSource, after) {
			t.Error("full homepage acceptance changed complete source cloned-table rows/DDL")
		}
		homepageChargeBanklogMissing(t, source)
		after, err := os.ReadFile(authorityPath)
		if err != nil || !reflect.DeepEqual(authorityBefore, after) {
			t.Error("full homepage acceptance changed authority file", err)
		}
	})
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	// Reuse the established exact ownership-name guard; this is not the old
	// three-table Charge fixture and does not create wap_banklog.
	schema := "kelin_charge_sequence_verify_" + hex.EncodeToString(token[:])
	sourceGuard.createName = schema
	var exists int
	if err := source.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("full homepage owned schema not fresh", err)
	}
	var queryDB, commandDB *sql.DB
	created := false
	t.Cleanup(func() {
		for _, db := range []*sql.DB{queryDB, commandDB} {
			if db != nil {
				_ = db.Close()
			}
		}
		if !created {
			return
		}
		if !homepageChargeSchemaName.MatchString(schema) || !sourceGuard.owned[schema] {
			t.Error("full homepage DROP owner identity failed")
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
			if err := rows.Scan(&name, &kind); err != nil || kind != "BASE TABLE" || !slices.ContainsFunc(homepageFullOwnedTables, func(table struct{ name, key string }) bool { return table.name == name }) {
				valid = false
			}
		}
		if rows.Err() != nil || rows.Close() != nil {
			valid = false
		}
		var extras int
		if err := source.QueryRow("SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)", schema, schema, schema).Scan(&extras); err != nil || extras != 0 || !valid {
			t.Error("full homepage DROP refused after unrelated object appeared", err)
			return
		}
		if _, err := source.Exec("DROP DATABASE `" + schema + "`"); err != nil {
			t.Error(err)
			return
		}
		sourceGuard.owned[schema] = false
		// Separate actual read after the DROP, not just an Exec success receipt.
		if err := source.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("full homepage owned schema still present after DROP", err)
		} else {
			t.Logf("full homepage owned schema %s DROP independently confirmed absent", schema)
		}
	})
	if _, err := source.Exec("CREATE DATABASE `" + schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	created, sourceGuard.owned[schema] = true, true
	isolated := cfg.MySQL
	isolated.Database = schema
	commandGuard := &homepageFullOwnedCommandGuard{base: &homepageChargeSession{schema: schema, serverUUID: sourceGuard.serverUUID}}
	commandDB, err = database.OpenGuardedLegacyCommandPool(isolated, commandGuard.check, commandGuard.observe)
	if err != nil {
		t.Fatal(err)
	}
	queryGuard := &homepageChargeSession{schema: schema, serverUUID: sourceGuard.serverUUID}
	queryDB, err = database.OpenGuardedLegacyCommandPool(isolated, func(ctx context.Context, conn driver.Conn, query string) error {
		if err := queryGuard.check(ctx, conn, query); err != nil {
			return err
		}
		if query != "" && !homepageFullReadonlySQL(query) {
			return errors.New("full homepage query pool refuses non-read SQL")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, db := range []*sql.DB{commandDB, queryDB} {
		if err := db.PingContext(context.Background()); err != nil || !database.LegacyCommandUsesMatchedRows(db) {
			t.Fatal("full homepage actual owned matched-row pool identity failed", err)
		}
	}
	for _, table := range homepageFullOwnedTables {
		original := beforeSource[table.name]
		if !strings.HasPrefix(original.DDL, "CREATE TABLE `"+table.name+"` (") || homepageChargeOriginalQualifier.MatchString(original.DDL) {
			t.Fatal("full homepage original DDL target unproved", table.name)
		}
		if _, err := commandDB.Exec(original.DDL); err != nil {
			t.Fatal("full homepage exact source DDL clone", table.name, err)
		}
		columns := make([]string, len(original.Rows.Columns))
		for i, name := range original.Rows.Columns {
			if strings.ContainsAny(name, "`\x00") {
				t.Fatal("unsafe source column identifier")
			}
			columns[i] = "`" + name + "`"
		}
		statement := "INSERT INTO `" + table.name + "` (" + strings.Join(columns, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",") + ")"
		for _, row := range original.Rows.Rows {
			values := make([]any, len(row))
			for i, cell := range row {
				if cell.Valid {
					values[i] = cell.String
				}
			}
			if _, err := commandDB.Exec(statement, values...); err != nil {
				t.Fatal("full homepage complete source row clone", table.name, err)
			}
		}
	}
	if copied := homepageFullOwnedWitness(t, queryDB); !homepageFullOwnedClonedEqual(t, beforeSource, copied) {
		t.Logf("source=%v cloned=%v", homepageFullOwnedHashes(beforeSource), homepageFullOwnedHashes(copied))
		t.Fatal("full homepage complete cloned rows/MySQLDDL differ before HTTP; no repair")
	}
	var online, fresh int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `fcount` WHERE fuserid=1000 AND userid=0 AND fip='127.0.0.1'").Scan(&online); err != nil || online == 0 {
		t.Fatal("full homepage current-IP original online guest prerequisite absent; no seed", err)
	}
	freshIP := ""
	for i := 77; i < 255; i++ {
		candidate := fmt.Sprintf("127.0.0.%d", i)
		if err := source.QueryRow("SELECT COUNT(*) FROM `fcount` WHERE fuserid=1000 AND userid=0 AND fip=?", candidate).Scan(&fresh); err != nil {
			t.Fatal(err)
		}
		if fresh == 0 {
			freshIP = candidate
			break
		}
	}
	if freshIP == "" {
		t.Fatal("full homepage no unused fresh loopback IP; no source/owned reseed")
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
	maintenance := time.Date(wall.Year(), wall.Month(), wall.Day(), wall.Hour(), (wall.Minute()/15)*15, 12, 0, legacy.Shanghai())
	currentClock := ordinary
	now := func() time.Time { return currentClock }
	users := repository.Users{DB: queryDB, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntimeWithCommands(users, commandDB, now)
	flow := LegacyFlow{Users: users, MobileUAs: repository.MobileUAs{DB: queryDB, Timeout: cfg.MySQL.QueryTimeout}, WAPSettings: settings, WAPStatics: statics, WAPBLL: bll, WAPCache: NewWAPCacheRuntime(settings, bll, now, culture), Culture: culture, Sessions: sessions, Now: now, TickCount: legacy.EnvironmentTickCount, SelfLicenses: authority, LicenseOperations: &sync.Mutex{}, OfficialDomain: cfg.Branding.OfficialDomain}
	commandGuard.capture = true
	var receipts []homepageFullOwnedHTTP
	var routeReceipts []homepageFullOwnedRouteHTTP
	freshJar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	reportPath := os.Getenv("KELIN_TEST_HOMEPAGE_FULL_ISOLATED_REPORT")
	for _, input := range []struct {
		name, ip string
		clock    time.Time
	}{
		{"current-ip-online-revisit", "127.0.0.1", ordinary},
		{"fresh-ip-first-offline", freshIP, ordinary},
		{"same-fresh-ip-natural-online", freshIP, ordinary},
		{"root-fifteen-minute-maintenance", freshIP, maintenance},
	} {
		currentClock, commandGuard.caseName = input.clock, input.name
		before := homepageFullOwnedWitness(t, queryDB)
		start := len(commandGuard.prefixes)
		request := httptest.NewRequest("GET", "http://127.0.0.1:8080/WapIndex.aspx?siteid=1000", nil)
		request.RemoteAddr = input.ip + ":40000"
		request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/192.0.2.59 Safari/537.36")
		if input.ip == freshIP {
			for _, cookie := range freshJar.Cookies(request.URL) {
				request.AddCookie(cookie)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		h, recorder := homepageHTTPForTest(request.WithContext(ctx), WAPHomepageHTTPOptions{})
		state := auth.NewWAPHomepageState()
		loadErr := flow.loadHomepageHTTP(h, state)
		cancel()
		after := homepageFullOwnedWitness(t, queryDB)
		item := homepageFullOwnedHTTP{Name: input.name, IP: input.ip, FlowClock: input.clock.Format(time.RFC3339Nano), Status: recorder.Code, ContentType: recorder.Header().Get("Content-Type"), BodySHA256: homepageFullReadonlyHash(recorder.Body.Bytes()), BodyBytes: recorder.Body.Len(), Committed: h.committed, Ended: h.ended, Version: state.Ver.String(), SiteID: state.SiteID.String(), UserID: state.UserID.String(), ClassID: state.ClassID.String(), Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), Prefixes: slices.Clone(commandGuard.prefixes[start:])}
		if loadErr != nil {
			item.Error = loadErr.Error()
		}
		if err := commandDB.QueryRow("SELECT CURRENT_TIMESTAMP(6)").Scan(&item.NativeClock); err != nil {
			t.Fatal(err)
		}
		item.CookieHeadersSHA256 = homepageFullReadonlyJSONHash(recorder.Header().Values("Set-Cookie"))
		responseCookies := recorder.Result().Cookies()
		if input.ip == freshIP {
			freshJar.SetCookies(request.URL, responseCookies)
		}
		var sessionCookie *http.Cookie
		for _, cookie := range responseCookies {
			item.CookieNames = append(item.CookieNames, cookie.Name)
			if cookie.Name == ASPNETSessionCookieName {
				item.SessionCookieEmitted, sessionCookie = true, cookie
			}
		}
		if sessionCookie == nil && input.ip == freshIP {
			for _, cookie := range freshJar.Cookies(request.URL) {
				if cookie.Name == ASPNETSessionCookieName {
					sessionCookie = cookie
				}
			}
		}
		if sessionCookie != nil {
			item.SessionIDSHA256 = homepageFullReadonlyHash([]byte(sessionCookie.Value))
			session, emit, err := sessions.Open(&sessionCookie.Value)
			if err != nil || emit {
				t.Fatal("actual session readback unexpectedly recreated session", err)
			}
			unlock := session.LockRequest()
			values := map[string]legacy.Text{}
			for _, key := range []string{"sid1", "sid", "siteid", "userid", "nickname"} {
				value, ok := session.GetText(key)
				if ok {
					values[key] = value
				}
			}
			unlock()
			item.SessionValuesSHA256 = homepageFullReadonlyJSONHash(values)
		}
		receipts = append(receipts, item)
		if reportPath != "" {
			bodyPath := filepath.Join(filepath.Dir(reportPath), input.name+".html")
			if err := os.WriteFile(bodyPath, recorder.Body.Bytes(), 0600); err != nil {
				t.Error(err)
			}
		}
		data, err := json.Marshal(item)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("actual full isolated HTTP receipt: %s", data)
		if loadErr != nil || commandGuard.observationError != nil || !h.committed || !h.ended || recorder.Code != http.StatusOK || recorder.Body.Len() == 0 {
			t.Errorf("full original HTTP did not complete normally: %s load=%v observation=%v", input.name, loadErr, commandGuard.observationError)
			break
		}
		var inserts, updates, cleanup, vcountUpdates int
		for _, prefix := range item.Prefixes {
			upper := strings.ToUpper(strings.TrimSpace(prefix.NativeSQL))
			if strings.HasPrefix(upper, "INSERT INTO `FCOUNT`") {
				inserts++
			}
			if strings.HasPrefix(upper, "UPDATE `FCOUNT`") {
				updates++
			}
			if strings.HasPrefix(upper, "DELETE FROM `FCOUNT`") {
				cleanup++
			}
			if strings.HasPrefix(upper, "UPDATE `VCOUNT`") {
				vcountUpdates++
			}
			if prefix.Error != "" || prefix.ResultError != "" || prefix.RowsAffected == nil {
				t.Error("full HTTP swallowed an actual native write/result failure", prefix.Error, prefix.ResultError)
			}
		}
		if input.name == "fresh-ip-first-offline" && (inserts != 1 || updates != 0 || vcountUpdates != 1) {
			t.Errorf("fresh IP did not naturally take first offline Visit: fcount inserts=%d updates=%d vcount updates=%d", inserts, updates, vcountUpdates)
		}
		if input.name != "fresh-ip-first-offline" && (inserts != 0 || updates != 1 || vcountUpdates != 0) {
			t.Errorf("same/current IP did not naturally revisit online: fcount inserts=%d updates=%d vcount updates=%d", inserts, updates, vcountUpdates)
		}
		if input.name == "root-fifteen-minute-maintenance" && cleanup == 0 || input.name != "root-fifteen-minute-maintenance" && cleanup != 0 {
			t.Error("original root minute%15 maintenance branch differs", input.name, cleanup)
		}
		if !reflect.DeepEqual(before["wap_log"], after["wap_log"]) {
			t.Error("root browsing changed negative wap_log witness")
		}
		for _, name := range []string{"user", "class", "systype", "wap2_style", "wap3_htmlcontent"} {
			if !reflect.DeepEqual(before[name], after[name]) {
				t.Error("root browsing unexpectedly changed read-only model table", name)
			}
		}
		if input.name == "same-fresh-ip-natural-online" && (item.SessionCookieEmitted || item.SessionIDSHA256 == "" || item.SessionIDSHA256 != receipts[len(receipts)-2].SessionIDSHA256) {
			t.Error("natural fresh-IP revisit did not reuse the actual prior browser session cookie")
		}
	}
	// Keep the naturally created visitor, session store, cookie jar, cache and
	// owned database from the direct chain. Route execution exposes no page state.
	if !t.Failed() {
		currentClock = ordinary
		runtime := &homepageFullOwnedObservedRuntime{WAPHomepageRuntime: WAPHomepageRuntime{flow}}
		router := Router(runtime, PendingAuthenticator{}, flow)
		ownedCSS, err := users.GetWAPUserCSS(context.Background(), legacy.TextFromString("1000"), legacy.TextFromString("0"))
		if err != nil {
			t.Fatal("actual owned original CSS selection failed; no CSS fixture", err)
		}
		sourceCSS, err := (repository.Users{DB: source, Timeout: cfg.MySQL.QueryTimeout}).GetWAPUserCSS(context.Background(), legacy.TextFromString("1000"), legacy.TextFromString("0"))
		if err != nil || !reflect.DeepEqual(sourceCSS, ownedCSS) {
			t.Fatal("source/owned original CSS selections differ; no test-side replacement", err)
		}
		var sourceCSSCell, ownedCSSCell sql.NullString
		selection := "SELECT style FROM wap2_style WHERE siteid=? AND style_type=1 AND issystem<>1 LIMIT 1"
		sourceCellErr := source.QueryRow(selection, int64(1000)).Scan(&sourceCSSCell)
		ownedCellErr := queryDB.QueryRow(selection, int64(1000)).Scan(&ownedCSSCell)
		if sourceCellErr != nil && !errors.Is(sourceCellErr, sql.ErrNoRows) || ownedCellErr != nil && !errors.Is(ownedCellErr, sql.ErrNoRows) || !reflect.DeepEqual(sourceCSSCell, ownedCSSCell) || errors.Is(sourceCellErr, sql.ErrNoRows) != errors.Is(ownedCellErr, sql.ErrNoRows) {
			t.Fatal("source/owned raw CSS selection shape differs", sourceCellErr, ownedCellErr)
		}
		t.Logf("actual original CSS selection: source/owned row_absent=%t null=%t units=%d empty=%t width_marker=%t hash=%s; no CSS is invented", errors.Is(sourceCellErr, sql.ErrNoRows), sourceCellErr == nil && !sourceCSSCell.Valid, len(ownedCSS), len(ownedCSS) == 0, strings.Contains(ownedCSS.String(), "[width]"), homepageFullReadonlyJSONHash(ownedCSS))
		// Original response preparation substitutes existing markers only. A
		// hard-coded original width is not rewritten merely because SID says 320.
		wantCSS := strings.ReplaceAll(ownedCSS.Trim().String(), "[width]", "320")
		width320 := regexp.MustCompile(`(?is)<style\b[^>]*>[^<]*\bwidth\s*:\s*320px\b`)
		query := "siteid=1000&classid=0&sid=-4-0-0-0-320"
		priorSessionHash := receipts[len(receipts)-1].SessionIDSHA256
		for _, input := range []struct{ name, method, path, body string }{
			{"router-lowercase-get-original-width320", http.MethodGet, "/wapindex.aspx", ""},
			{"router-uppercase-post-original-width320", http.MethodPost, "/WapIndex.aspx", query},
		} {
			commandGuard.caseName = input.name
			before := homepageFullOwnedWitness(t, queryDB)
			start := len(commandGuard.prefixes)
			request := httptest.NewRequest(input.method, "http://127.0.0.1:8080"+input.path+"?"+query, strings.NewReader(input.body))
			request.RemoteAddr = freshIP + ":40000"
			request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/192.0.2.59 Safari/537.36")
			if input.method == http.MethodPost {
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			for _, cookie := range freshJar.Cookies(request.URL) {
				request.AddCookie(cookie)
			}
			item := homepageFullOwnedRouteHTTP{
				Name: input.name, Method: input.method, URL: request.URL.String(),
				StateNote:         "Actual Router and WAPHomepageRuntime own the page frame; no state callbacks, invented state fields or test-only HTTP state headers are used. Requested aliases differ by path casing; logical query/UA/IP/client state remain the same, POST adds only method/urlencoded body and required Content-Type.",
				RequestBodySHA256: homepageFullReadonlyHash([]byte(input.body)), RequestHeadersSHA256: homepageFullReadonlyJSONHash(request.Header), RequestCookiesSHA256: homepageFullReadonlyJSONHash(request.Header.Values("Cookie")),
				Before: homepageFullOwnedHashes(before), CSSSHA256: homepageFullReadonlyHash([]byte(wantCSS)),
				RequestedWidth: "320", SourceCSSHasWidthMarker: strings.Contains(sourceCSS.String(), "[width]"), CSSSelectionEmpty: len(ownedCSS) == 0, SourceCSSSHA256: homepageFullReadonlyJSONHash(sourceCSS), OwnedCSSSHA256: homepageFullReadonlyJSONHash(ownedCSS),
				CSSNote: "Expected CSS comes from the real source/owned GetWAPUserCSS selection, including original no-row/DBNull/empty outcomes. Original [width] substitution is conditional on marker presence; hard-coded widths are unchanged. If selection is empty, the full HTTP/default output is observed without requiring or injecting CSS. actual_css_width_320 is only an observation.",
			}
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request.WithContext(ctx))
			cancel()
			if runtime.loadError != nil {
				item.OriginalLoadError = runtime.loadError.Error()
			}
			after := homepageFullOwnedWitness(t, queryDB)
			item.After, item.Prefixes = homepageFullOwnedHashes(after), slices.Clone(commandGuard.prefixes[start:])
			item.PrefixesSHA256 = homepageFullReadonlyJSONHash(item.Prefixes)
			item.Status, item.ContentType, item.BodyBytes = recorder.Code, recorder.Header().Get("Content-Type"), recorder.Body.Len()
			item.BodySHA256 = homepageFullReadonlyHash(recorder.Body.Bytes())
			item.ResponseHeadersSHA256, item.ResponseCookiesSHA256 = homepageFullReadonlyJSONHash(recorder.Header()), homepageFullReadonlyJSONHash(recorder.Header().Values("Set-Cookie"))
			item.CSSWidth320 = strings.Contains(recorder.Body.String(), wantCSS) && width320.Match(recorder.Body.Bytes()) && !strings.Contains(recorder.Body.String(), "[width]")
			item.CSSMatchesOriginal = strings.Contains(recorder.Body.String(), wantCSS) && !strings.Contains(recorder.Body.String(), "[width]")
			responseCookies := recorder.Result().Cookies()
			for _, cookie := range responseCookies {
				item.ResponseCookieNames = append(item.ResponseCookieNames, cookie.Name)
				if cookie.Name == ASPNETSessionCookieName {
					item.SessionCookieEmitted = true
				}
			}
			freshJar.SetCookies(request.URL, responseCookies)
			for _, cookie := range freshJar.Cookies(request.URL) {
				if cookie.Name == ASPNETSessionCookieName {
					item.SessionIDSHA256 = homepageFullReadonlyHash([]byte(cookie.Value))
				}
			}
			routeReceipts = append(routeReceipts, item)
			data, err := json.Marshal(item)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("actual full isolated Router HTTP receipt: %s", data)
			if reportPath != "" {
				if err := os.WriteFile(filepath.Join(filepath.Dir(reportPath), input.name+".html"), recorder.Body.Bytes(), 0600); err != nil {
					t.Error(err)
				}
			}
			if recorder.Code != http.StatusOK || recorder.Body.Len() == 0 || item.OriginalLoadError != "" || recorder.Header().Get("X-Kelin-Preview") != "" || strings.Contains(recorder.Body.String(), "开发预览") || strings.Contains(recorder.Body.String(), "developmentnotice") || !item.CSSMatchesOriginal {
				t.Error("actual Router did not return original selected CSS/full HTML without preview notice", input.name)
			}
			if item.SessionCookieEmitted || item.SessionIDSHA256 == "" || item.SessionIDSHA256 != priorSessionHash {
				t.Error("actual Router replaced the naturally established browser session", input.name)
			}
			if commandGuard.observationError != nil || len(item.Prefixes) != 1 || !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(item.Prefixes[0].NativeSQL)), "UPDATE `FCOUNT`") || item.Prefixes[0].Error != "" || item.Prefixes[0].ResultError != "" || item.Prefixes[0].RowsAffected == nil || *item.Prefixes[0].RowsAffected != 1 {
				t.Error("actual Router did not naturally execute the one online fcount native prefix", input.name, commandGuard.observationError)
			}
			for _, name := range []string{"user", "vcount", "class", "systype", "wap2_style", "wap_log", "wap3_htmlcontent"} {
				if !reflect.DeepEqual(before[name], after[name]) {
					t.Error("actual Router changed a non-Visit/negative-log table", input.name, name)
				}
			}
			if t.Failed() {
				break
			}
		}
	}
	var layoutReceipts []adminLayoutTipOwnedReceipt
	if os.Getenv("KELIN_TEST_ADMIN_LAYOUT_TIP_OWNED") == "1" && !t.Failed() {
		layoutReceipts = adminLayoutTipOwnedAcceptance(t, source, queryDB, commandDB, commandGuard)
	}
	var layoutHTTPReceipts []adminLayoutTipHTTPOwnedReceipt
	var previewHTTPReceipts []adminLayoutTipHTTPOwnedReceipt
	var editHTTPReceipts []adminLayoutTipHTTPOwnedReceipt
	var positionReceipts []adminIndexPositionOwnedReceipt
	if os.Getenv("KELIN_TEST_ADMIN_INDEX_POSITION_OWNED") == "1" && !t.Failed() {
		positionReceipts = adminIndexPositionOwnedAcceptance(t, queryDB, commandDB, commandGuard)
	}
	var styleReceipts []adminIndexStyleOwnedReceipt
	if os.Getenv("KELIN_TEST_ADMIN_INDEX_STYLE_OWNED") == "1" && !t.Failed() {
		styleReceipts = adminIndexStyleOwnedAcceptance(t, queryDB, commandDB, commandGuard, isolated)
	}
	var classReceipts []adminIndexClassOwnedReceipt
	if os.Getenv("KELIN_TEST_ADMIN_INDEX_CLASS_OWNED") == "1" && !t.Failed() {
		classReceipts = adminIndexClassOwnedAcceptance(t, queryDB, commandDB, commandGuard, isolated)
	}
	var classTipReceipts []adminLayoutTipOwnedReceipt
	if os.Getenv("KELIN_TEST_ADMIN_LAYOUT_CLASS_TIP_OWNED") == "1" && !t.Failed() {
		classTipReceipts = adminLayoutClassTipOwnedAcceptance(t, queryDB, commandDB, commandGuard)
	}
	if os.Getenv("KELIN_TEST_ADMIN_LAYOUT_TIP_HTTP_OWNED") == "1" && !t.Failed() {
		layoutHTTPReceipts = adminLayoutTipHTTPOwnedAcceptance(t, flow, queryDB, commandDB, commandGuard)
	}
	if os.Getenv("KELIN_TEST_ADMIN_PREVIEW_HTTP_OWNED") == "1" && !t.Failed() {
		previewHTTPReceipts, editHTTPReceipts = adminPreviewHTTPOwnedAcceptance(t, flow, queryDB, commandDB, commandGuard)
	}
	if reportPath != "" {
		report := struct {
			Purpose             string                           `json:"purpose"`
			Schema              string                           `json:"owned_schema"`
			ServerUUID          string                           `json:"server_uuid"`
			Source              map[string]string                `json:"source_full_rows_ddl_sha256"`
			ClockNote           string                           `json:"clock_note"`
			Receipts            []homepageFullOwnedHTTP          `json:"receipts"`
			RouteReceipts       []homepageFullOwnedRouteHTTP     `json:"actual_router_receipts"`
			LayoutReceipts      []adminLayoutTipOwnedReceipt     `json:"separate_layout_core_dal_receipts,omitempty"`
			LayoutHTTPReceipts  []adminLayoutTipHTTPOwnedReceipt `json:"actual_layout_router_http_receipts,omitempty"`
			PreviewHTTPReceipts []adminLayoutTipHTTPOwnedReceipt `json:"actual_preview_router_http_receipts,omitempty"`
			EditHTTPReceipts    []adminLayoutTipHTTPOwnedReceipt `json:"actual_index_edit_router_http_receipts,omitempty"`
			PositionReceipts    []adminIndexPositionOwnedReceipt `json:"root_position_native_dal_receipts,omitempty"`
			StyleReceipts       []adminIndexStyleOwnedReceipt    `json:"default_style_native_dal_receipts,omitempty"`
			ClassReceipts       []adminIndexClassOwnedReceipt    `json:"class_position_order_native_dal_receipts,omitempty"`
			ClassTipReceipts    []adminLayoutTipOwnedReceipt     `json:"class_top_down_native_dal_receipts,omitempty"`
		}{"isolated root full HTTP acceptance; no original ASPX HTTP equivalence claim", schema, sourceGuard.serverUUID, homepageFullOwnedHashes(beforeSource), "Only Flow/BLL/cache clock dependencies are fixtures; native CURRENT_TIMESTAMP is read independently and never SET timestamp", receipts, routeReceipts, layoutReceipts, layoutHTTPReceipts, previewHTTPReceipts, editHTTPReceipts, positionReceipts, styleReceipts, classReceipts, classTipReceipts}
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(reportPath, append(data, '\n'), 0600); err != nil {
			t.Error(err)
		}
	}
}
