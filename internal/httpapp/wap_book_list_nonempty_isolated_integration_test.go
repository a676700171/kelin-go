package httpapp

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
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

type bbsNonemptyOwned struct {
	path, schema, catalogBefore, catalogAfter string
	cfg                                       config.Config
	source, query, command                    *sql.DB
	sg, qg, cg                                *bbsSearchHTTPGuard
	trace                                     *bbsSearchHTTPTrace
	beforeSource, afterSource                 map[string]homepageChargeTableWitness
	ddl, seed                                 map[string]string
	created, dropped                          bool
}

func bbsNonemptySave(t *testing.T, name string, value any) {
	t.Helper()
	path := os.Getenv("KELIN_TEST_BBS_NONEMPTY_HTTP_REPORT")
	if path == "" {
		return
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), name), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func (x *bbsNonemptyOwned) cleanup(t *testing.T) {
	t.Helper()
	if x.dropped {
		return
	}
	for _, db := range []*sql.DB{x.query, x.command} {
		if db != nil {
			_ = db.Close()
		}
	}
	if x.created {
		if !bbsSearchHTTPName.MatchString(x.schema) || !x.sg.owned {
			t.Error("nonempty DROP ownership lost")
			return
		}
		rows, err := x.source.Query("SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", x.schema)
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
			_, allowed := x.ddl[name]
			valid = valid && allowed
		}
		if rows.Err() != nil || rows.Close() != nil {
			valid = false
		}
		var extras int
		if err := x.source.QueryRow("SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)", x.schema, x.schema, x.schema).Scan(&extras); err != nil || extras != 0 || !valid {
			t.Error("nonempty DROP refused unexpected owned objects", err)
			return
		}
		if _, err := x.source.Exec("DROP DATABASE `" + x.schema + "`"); err != nil {
			t.Error(err)
			return
		}
		x.sg.owned, x.created = false, false
		var exists int
		if err := x.source.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", x.schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("nonempty independent DROP absence differs", err)
			return
		}
	}
	x.afterSource = bbsHTTPTemporaryWitness(t, x.source, false)
	x.catalogAfter = bbsHTTPTemporaryCatalog(t, x.source)
	bbsHTTPTemporaryAdMissing(t, x.source)
	bbsNonemptySave(t, "source-after.json", x.afterSource)
	if !reflect.DeepEqual(x.beforeSource, x.afterSource) || x.catalogBefore != x.catalogAfter {
		t.Error("nonempty changed complete source nine-table rows/DDL/catalog")
	}
	x.dropped = true
}

func bbsNonemptyOpen(t *testing.T) *bbsNonemptyOwned {
	t.Helper()
	x := &bbsNonemptyOwned{ddl: map[string]string{}, seed: map[string]string{}}
	var err error
	x.path, err = filepath.Abs(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	x.cfg, err = config.Load(x.path)
	if err != nil || x.cfg.MySQL.Host != "127.0.0.1" || x.cfg.MySQL.Port != 13306 || x.cfg.MySQL.Database != "kelin" {
		t.Fatal("nonempty only managed local kelin source", err)
	}
	x.cfg.MySQL.Username, x.cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_USER_VISIT_PASSWORD"
	x.cfg.MySQL.MaxOpenConnections, x.cfg.MySQL.MaxIdleConnections, x.cfg.MySQL.ConnectionMaxLifetime = 1, 1, 0
	x.sg = &bbsSearchHTTPGuard{schema: "kelin", source: true}
	x.source, err = database.OpenGuardedLegacyCommandPool(x.cfg.MySQL, x.sg.check)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.source.Close() })
	if err := x.source.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	x.beforeSource = bbsHTTPTemporaryWitness(t, x.source, false)
	x.catalogBefore = bbsHTTPTemporaryCatalog(t, x.source)
	bbsHTTPTemporaryAdMissing(t, x.source)
	bbsNonemptySave(t, "source-before.json", x.beforeSource)
	if len(x.beforeSource["wap_bbs"].Rows.Rows) != 0 {
		t.Fatal("nonempty fixture refuses existing source posts; independent original expected scope required")
	}
	var online int
	if err := x.source.QueryRow("SELECT COUNT(*) FROM `fcount` WHERE fuserid=1000 AND userid=0 AND fip='127.0.0.1'").Scan(&online); err != nil || online != 1 {
		t.Fatal("nonempty needs actual unique current-IP guest; no reseed", online, err)
	}
	adRaw, err := os.ReadFile(filepath.Join("..", "repository", "testdata", "sql_wap_ad_show_v1.json"))
	if err != nil || strings.ToUpper(homepageFullReadonlyHash(adRaw)) != "80A8C470BDAA31C501E3C48BC3B0E5D89BACEC2656E492D773617E1F422A9773" {
		t.Fatal("original empty-ad evidence changed", err)
	}
	logRaw, err := os.ReadFile(filepath.Join("..", "repository", "testdata", "mysql_wap_log_visit_write_ddl.txt"))
	if err != nil {
		t.Fatal(err)
	}
	logDDL := strings.TrimSpace(strings.ReplaceAll(string(logRaw), "\r\n", "\n"))
	a, ae := homepageChargeDDLShape(logDDL)
	b, be := homepageChargeDDLShape(x.beforeSource["wap_log"].DDL)
	if ae != nil || be != nil || a != b || !strings.Contains(logDDL, "`oper_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)") || strings.Contains(logDDL, "PRIMARY KEY") {
		t.Fatal("nonempty frozen original mapped log/source DDL differs", ae, be)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	x.schema = "kelin_bbs_http_search_" + hex.EncodeToString(random[:])
	x.sg.createName = x.schema
	var exists int
	if err := x.source.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", x.schema).Scan(&exists); err != nil || exists != 0 || !bbsSearchHTTPName.MatchString(x.schema) {
		t.Fatal("fresh nonempty owned schema identity", err)
	}
	t.Cleanup(func() { x.cleanup(t) })
	if _, err := x.source.Exec("CREATE DATABASE `" + x.schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	x.created, x.sg.owned = true, true
	for name, table := range x.beforeSource {
		if !strings.HasPrefix(table.DDL, "CREATE TABLE `"+name+"` (") || homepageChargeOriginalQualifier.MatchString(table.DDL) || strings.Contains(table.DDL, ";") {
			t.Fatal("nonempty unproved source DDL", name)
		}
		x.ddl[name] = table.DDL
		columns := make([]string, len(table.Rows.Columns))
		for i, column := range table.Rows.Columns {
			if strings.ContainsAny(column, "`\x00") {
				t.Fatal("unsafe full source column")
			}
			columns[i] = "`" + column + "`"
		}
		x.seed[name] = "INSERT INTO `" + name + "` (" + strings.Join(columns, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",") + ")"
	}
	x.ddl["wap_log"] = logDDL
	x.ddl["sys_ad_show"] = strings.Replace(bbsHTTPTemporaryAdDDL, "CREATE TEMPORARY TABLE ", "CREATE TABLE ", 1)
	isolated := x.cfg.MySQL
	isolated.Database = x.schema
	made := map[string]bool{}
	x.trace = &bbsSearchHTTPTrace{}
	x.cg = &bbsSearchHTTPGuard{schema: x.schema, uuid: x.sg.uuid, setup: true, ddl: x.ddl, seed: x.seed, created: made, trace: x.trace}
	x.qg = &bbsSearchHTTPGuard{schema: x.schema, uuid: x.sg.uuid, readOnly: true, ddl: x.ddl, seed: x.seed, created: made, trace: x.trace}
	x.command, err = database.OpenGuardedLegacyCommandPool(isolated, x.cg.check, x.cg.observe)
	if err != nil {
		t.Fatal(err)
	}
	x.query, err = database.OpenGuardedLegacyCommandPool(isolated, x.qg.check)
	if err != nil {
		t.Fatal(err)
	}
	for _, db := range []*sql.DB{x.query, x.command} {
		if err := db.PingContext(context.Background()); err != nil || !database.LegacyCommandUsesMatchedRows(db) {
			t.Fatal("nonempty actual native matched-row pool", err)
		}
	}
	if x.sg.id == x.qg.id || x.sg.id == x.cg.id || x.qg.id == x.cg.id {
		t.Fatal("nonempty requires three pinned distinct native sessions")
	}
	for _, table := range append(append([]struct{ name, key string }{}, bbsHTTPTemporaryTables...), struct{ name, key string }{"sys_ad_show", "id"}) {
		name := table.name
		if _, err := x.command.Exec(x.ddl[name]); err != nil {
			t.Fatal("nonempty exact complete owned CREATE", name, err)
		}
		made[name] = true
		if name == "sys_ad_show" {
			var actualName, actualDDL string
			if err := x.query.QueryRow("SHOW CREATE TABLE `sys_ad_show`").Scan(&actualName, &actualDDL); err != nil || actualName != name || !strings.HasPrefix(actualDDL, "CREATE TABLE `sys_ad_show` (") {
				t.Fatal("nonempty empty-ad native expanded DDL", err)
			}
			x.ddl[name] = actualDDL
		}
		for _, row := range x.beforeSource[name].Rows.Rows {
			values := make([]any, len(row))
			for i, cell := range row {
				if cell.Valid {
					values[i] = cell.String
				}
			}
			if _, err := x.command.Exec(x.seed[name], values...); err != nil {
				t.Fatal("nonempty complete source row clone", name, err)
			}
		}
	}
	cloned := bbsHTTPTemporaryWitness(t, x.query, true)
	for name, original := range x.beforeSource {
		actual := cloned[name]
		a, ae := homepageChargeDDLShape(original.DDL)
		b, be := homepageChargeDDLShape(actual.DDL)
		if !reflect.DeepEqual(original.Rows, actual.Rows) || ae != nil || be != nil || a != b || !reflect.DeepEqual(bbsHTTPTemporaryAllocator.FindAllString(original.DDL, -1), bbsHTTPTemporaryAllocator.FindAllString(actual.DDL, -1)) {
			t.Fatal("nonempty cloned complete rows/DDL/allocator differs", name, ae, be)
		}
	}
	return x
}

func bbsNonemptyFullInsert(t *testing.T, x *bbsNonemptyOwned, table string, values map[string]string) []any {
	t.Helper()
	columns := x.beforeSource[table].Rows.Columns
	if len(columns) != len(values) {
		t.Fatal("nonempty synthetic full physical column count differs", table, len(columns), len(values))
	}
	args := make([]any, len(columns))
	for i, column := range columns {
		value, ok := values[strings.ToLower(column)]
		if !ok {
			t.Fatal("nonempty synthetic full column missing", table, column)
		}
		args[i] = value
	}
	if _, err := x.command.Exec(x.seed[table], args...); err != nil {
		t.Fatal("nonempty exact complete synthetic INSERT", table, err)
	}
	return args
}

func bbsNonemptySeed(t *testing.T, x *bbsNonemptyOwned) []map[string]any {
	t.Helper()
	var typeID string
	if err := x.query.QueryRow("SELECT typeid FROM `systype` WHERE typepath='bbs/index.aspx'").Scan(&typeID); err != nil {
		t.Fatal("nonempty actual copied bbs systype linkage", err)
	}
	if n, err := strconv.ParseInt(typeID, 10, 32); err != nil || n <= 0 {
		t.Fatal("nonempty original bbs typeid invalid", err)
	}
	var fixtures []map[string]any
	for _, input := range []struct{ id, parent int }{{42, 0}, {43, 42}, {44, 43}, {99, 0}} {
		var exists int
		if err := x.query.QueryRow("SELECT COUNT(*) FROM `class` WHERE classid=?", input.id).Scan(&exists); err != nil || exists != 0 {
			t.Fatal("nonempty synthetic class refuses existing source ID", input.id, err)
		}
		values := map[string]string{
			"classid": strconv.Itoa(input.id), "childid": strconv.Itoa(input.parent), "userid": "1000", "classname": "fixture-class-" + strconv.Itoa(input.id), "typeid": typeID,
			"position": "left", "smallimg": "", "siteimg": "NetImages/no.gif", "sitelist": "1", "siterowremark": "", "sitedowntip": "",
			"hits": "0", "articlenum": "0", "adminusername": "", "introduce": "", "rank": "0", "creatdate": "2000-01-01 00:00:00",
			"ismodel": "0", "ishidden": "0", "password": "", "needmoney": "", "submoney": "", "allowuser": "", "topicid": "",
			"bbsface": "", "bbstype": "", "total": "0", "hangbiaoshi": "0", "ischeck": "0",
		}
		args := bbsNonemptyFullInsert(t, x, "class", values)
		fixtures = append(fixtures, map[string]any{"table": "class", "id": input.id, "column_count": len(args), "values": args, "original_systype_typeid": typeID})
	}
	for id := 101; id <= 122; id++ {
		classID := "42"
		switch {
		case id >= 109 && id <= 113:
			classID = "43"
		case id >= 114 && id <= 115:
			classID = "44"
		case id >= 116 && id <= 118:
			classID = "99"
		}
		values := map[string]string{
			"id": strconv.Itoa(id), "userid": "1000", "book_classid": classID, "book_title": "fixture-post-" + strconv.Itoa(id), "book_author": "fixture-author-" + strconv.Itoa(id), "book_pub": "1", "book_content": "",
			"book_re": "0", "book_click": strconv.Itoa(10000 - id), "book_date": "2026-10-31 12:00:00", "book_good": "1", "book_top": "0", "sysid": "0", "redate": "2026-10-31 12:00:00", "reshow": "0",
			"suport": "0", "oppose": "0", "topic": "0", "islock": "0", "isvote": "0", "whylock": "", "sendmoney": "0", "hasmoney": "0", "isdown": "0", "ischeck": "0", "smalltype": "0", "makerid": "0", "hangbiaoshi": "0", "viewtype": "0", "viewmoney": "0", "freemoney": "0", "freeleftmoney": "0", "freerule": "",
		}
		if id == 119 || id == 120 {
			values["book_good"] = "0"
		}
		if id == 121 {
			values["ischeck"] = "1"
		}
		if id == 122 {
			values["userid"] = "2000"
		}
		args := bbsNonemptyFullInsert(t, x, "wap_bbs", values)
		fixtures = append(fixtures, map[string]any{"table": "wap_bbs", "id": id, "column_count": len(args), "values": args})
	}
	bbsNonemptySave(t, "synthetic-fixtures.json", fixtures)
	return fixtures
}

type bbsNonemptyValue struct {
	Kind   string      `json:"kind"`
	Number string      `json:"number,omitempty"`
	Text   legacy.Text `json:"text,omitempty"`
}

type bbsNonemptyCase struct {
	Name       string                         `json:"name"`
	Action     string                         `json:"action"`
	ClassID    string                         `json:"classid"`
	Page       int64                          `json:"page_index"`
	Size       int64                          `json:"page_size"`
	Count      int64                          `json:"count"`
	IDs        []string                       `json:"page_ids"`
	Condition  legacy.Text                    `json:"original_condition_utf16"`
	Order      string                         `json:"original_order"`
	Sort       int32                          `json:"original_sort"`
	Parameters []struct{ Name, Value string } `json:"parameters"`
	Models     []map[string]bbsNonemptyValue  `json:"original_models"`
}

type bbsNonemptyRenderCase struct {
	Name        string      `json:"name"`
	IDs         []string    `json:"page_ids"`
	HTTPStart   legacy.Text `json:"http_start_utf16"`
	SID         legacy.Text `json:"sid_utf16"`
	Top         legacy.Text `json:"paging_top_utf16"`
	Down        legacy.Text `json:"paging_down_utf16"`
	PostBuilder legacy.Text `json:"post_builder_utf16"`
	PagingHrefs []string    `json:"paging_hrefs"`
	PostHrefs   []string    `json:"post_hrefs"`
	ReplyHrefs  []string    `json:"reply_hrefs"`
}

func bbsNonemptyModels(t *testing.T, models []*auth.WAPBBSModel) []map[string]bbsNonemptyValue {
	t.Helper()
	var result []map[string]bbsNonemptyValue
	for _, model := range models {
		if model == nil {
			t.Fatal("nonempty actual mapper returned nil model")
		}
		value, typ := reflect.ValueOf(*model), reflect.TypeOf(*model)
		snapshot := map[string]bbsNonemptyValue{}
		for i := 0; i < value.NumField(); i++ {
			name := typ.Field(i).Tag.Get("json")
			var cell bbsNonemptyValue
			switch v := value.Field(i).Interface().(type) {
			case int64:
				cell.Kind, cell.Number = "number", strconv.FormatInt(v, 10)
			case legacy.Text:
				cell.Kind, cell.Text = "text", v
			case legacy.CLRDateTimeValue:
				if v.Kind != 0 {
					t.Fatal("nonempty original DateTime Kind is unspecified", name)
				}
				cell.Kind, cell.Number = "date", strconv.FormatInt(v.Ticks, 10)
			default:
				t.Fatal("nonempty unknown complete mapper property", name)
			}
			snapshot[name] = cell
		}
		if len(snapshot) != 33 {
			t.Fatal("nonempty original model must include all 33 properties")
		}
		result = append(result, snapshot)
	}
	return result
}

type bbsNonemptyOnlineExpected struct {
	FID                     string
	Values                  map[string]string
	ClockBefore, ClockAfter time.Time
}

func bbsNonemptyDatabaseClock(t *testing.T, db *sql.DB) time.Time {
	t.Helper()
	var raw string
	if err := db.QueryRow("SELECT DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')").Scan(&raw); err != nil {
		t.Fatal("nonempty independent native database clock", err)
	}
	clock, err := time.ParseInLocation("2006-01-02 15:04:05.000000", raw, legacy.Shanghai())
	if err != nil {
		t.Fatal("nonempty actual database civil clock", err)
	}
	return clock
}

// Original GETDATE-to-SMALLDATETIME evidence rounds to the next minute at
// 29.999 seconds after the integer millisecond rounding of the wall clock.
func bbsNonemptySmallClock(clock time.Time) time.Time {
	minute := clock.Truncate(time.Minute)
	milliseconds := int64(clock.Second())*1000 + (int64(clock.Nanosecond())/1000+500)/1000
	if milliseconds >= 29999 {
		return minute.Add(time.Minute)
	}
	return minute
}

func bbsNonemptyOnlineRows(before, after map[string]homepageChargeTableWitness, expected bbsNonemptyOnlineExpected) error {
	a, b := before["fcount"], after["fcount"]
	if a.DDL != b.DDL || !reflect.DeepEqual(a.Rows.Columns, b.Rows.Columns) || len(a.Rows.Rows) != len(b.Rows.Rows) {
		return fmt.Errorf("nonempty online write changed complete table layout")
	}
	if expected.FID == "" || len(expected.Values) != 4 || expected.ClockBefore.IsZero() || expected.ClockAfter.Before(expected.ClockBefore) {
		return fmt.Errorf("nonempty online target/value/clock expectation incomplete")
	}
	idColumn, timeColumn := -1, -1
	for i, name := range a.Rows.Columns {
		switch strings.ToLower(name) {
		case "fid":
			idColumn = i
		case "ftime":
			timeColumn = i
		}
	}
	if idColumn < 0 || timeColumn < 0 {
		return fmt.Errorf("nonempty full online witness lacks fid/ftime")
	}
	targets := 0
	for i, row := range a.Rows.Rows {
		if len(row) != len(a.Rows.Columns) || len(b.Rows.Rows[i]) != len(row) {
			return fmt.Errorf("nonempty full online row shape differs")
		}
		if !row[idColumn].Valid || row[idColumn].String != expected.FID {
			if !reflect.DeepEqual(row, b.Rows.Rows[i]) {
				return fmt.Errorf("nonempty online write changed a non-target complete row")
			}
			continue
		}
		targets++
		for j, cell := range row {
			name := strings.ToLower(a.Rows.Columns[j])
			actual := b.Rows.Rows[i][j]
			if want, assigned := expected.Values[name]; assigned {
				if !actual.Valid || !reflect.DeepEqual(legacy.TextFromString(actual.String), legacy.TextFromString(want)) {
					return fmt.Errorf("nonempty online target %s differs from original Visit expected value", name)
				}
			} else if name != "ftime" && cell != actual {
				return fmt.Errorf("nonempty online target changed unassigned column %s", name)
			}
		}
		actual := b.Rows.Rows[i][timeColumn]
		if !actual.Valid {
			return fmt.Errorf("nonempty online target ftime is NULL")
		}
		ftime, err := time.ParseInLocation("2006-01-02 15:04:05", actual.String, legacy.Shanghai())
		low, high := bbsNonemptySmallClock(expected.ClockBefore), bbsNonemptySmallClock(expected.ClockAfter)
		if err != nil || ftime.Second() != 0 || ftime.Nanosecond() != 0 || ftime.Before(low) || ftime.After(high) {
			return fmt.Errorf("nonempty online target ftime outside independent original rounded database clock interval")
		}
	}
	if targets != 1 {
		return fmt.Errorf("nonempty expected fid must target exactly one original row")
	}
	for name, table := range before {
		if name != "fcount" && !reflect.DeepEqual(table, after[name]) {
			return fmt.Errorf("nonempty browsing changed non-online table %s", name)
		}
	}
	return nil
}

func bbsNonemptyGuestFID(t *testing.T, source map[string]homepageChargeTableWitness) string {
	t.Helper()
	columns := source["fcount"].Rows.Columns
	var id string
	count := 0
	for _, row := range source["fcount"].Rows.Rows {
		values := map[string]sql.NullString{}
		for i, name := range columns {
			values[strings.ToLower(name)] = row[i]
		}
		if values["fuserid"].Valid && values["fuserid"].String == "1000" && values["userid"].Valid && values["userid"].String == "0" && values["fip"].Valid && values["fip"].String == "127.0.0.1" {
			if !values["fid"].Valid || values["fid"].String == "" {
				t.Fatal("original target guest fid absent")
			}
			id = values["fid"].String
			count++
		}
	}
	if count != 1 {
		t.Fatal("original full source witness must identify one exact IP guest fid")
	}
	identities := 0
	for _, row := range source["fcount"].Rows.Rows {
		for i, name := range columns {
			if strings.EqualFold(name, "fid") && row[i].Valid && row[i].String == id {
				identities++
			}
		}
	}
	if identities != 1 {
		t.Fatal("expected original guest fid is not unique in complete source table")
	}
	return id
}

func bbsNonemptyDerivedVisitLedger(t *testing.T) (map[string]string, map[string]string, map[string]string) {
	t.Helper()
	names, prefixes, hashes := map[string]string{}, map[string]string{}, map[string]string{}
	for _, fixture := range []struct{ file, sha string }{{"csharp_wap_bbs_new_page.json", "F774103BDF04373F80833452E4635FFA5DCA4BDC14085882AECFE27AE44C46B0"}, {"csharp_wap_bbs_hot_good_page.json.gz", "AD2EE670E7F81BAD2BE456C785E0BAA23F8C059CDBD74AA05BD2BBCF8428B295"}} {
		raw, err := os.ReadFile(filepath.Join("..", "auth", "testdata", fixture.file))
		if err != nil || strings.ToUpper(homepageFullReadonlyHash(raw)) != fixture.sha {
			t.Fatal("original derived-page Visit ledger changed", fixture.file, err)
		}
		hashes[fixture.file] = homepageFullReadonlyHash(raw)
		if strings.HasSuffix(fixture.file, ".gz") {
			reader, err := gzip.NewReader(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			raw, err = io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			if err := reader.Close(); err != nil {
				t.Fatal(err)
			}
		}
		var receipt struct {
			Cases []json.RawMessage `json:"cases"`
		}
		if err := json.Unmarshal(raw, &receipt); err != nil {
			t.Fatal(err)
		}
		selected := map[string]struct{ action, column string }{"root": {"new", "0"}, "branch": {"new", "42"}, "showhot-root": {"hot", "0"}, "showhot-branch": {"hot", "42"}, "showgood-root": {"good", "0"}, "showgood-branch": {"good", "42"}}
		for _, rawCase := range receipt.Cases {
			var identity struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(rawCase, &identity); err != nil {
				t.Fatal(err)
			}
			profile, ok := selected[identity.Name]
			if !ok {
				continue
			}
			var c struct {
				Input struct {
					ClassName legacy.Text `json:"class_name"`
				} `json:"input"`
				State struct {
					Column struct {
						Name legacy.Text `json:"classname"`
					} `json:"column"`
				} `json:"state"`
				Events []struct {
					Stage string             `json:"stage"`
					Args  []bbsNonemptyValue `json:"args"`
				} `json:"events"`
			}
			if err := json.Unmarshal(rawCase, &c); err != nil {
				t.Fatal(err)
			}
			name := c.State.Column.Name.String()
			if profile.column == "42" {
				originalInput := c.Input.ClassName.String()
				if originalInput == "" || !strings.HasPrefix(name, originalInput) || name == originalInput {
					t.Fatal("original nonroot suffix ledger incomplete", identity.Name)
				}
				name = "fixture-class-42" + strings.TrimPrefix(name, originalInput)
			}
			names[profile.action+"-"+profile.column] = name
			for _, event := range c.Events {
				if event.Stage == "visit" && len(event.Args) == 1 {
					action := event.Args[0].Text.String()
					end := strings.Index(action, "<a href=\"")
					if end <= 0 {
						t.Fatal("original Visit action prefix absent", identity.Name)
					}
					prefix := action[:end]
					if prior := prefixes[profile.action]; prior != "" && prior != prefix {
						t.Fatal("original root/nonroot Visit prefixes differ")
					}
					prefixes[profile.action] = prefix
				}
			}
		}
	}
	if len(names) != 6 || len(prefixes) != 3 {
		t.Fatal("original six derived-page names/three Visit prefixes not proved")
	}
	return names, prefixes, hashes
}

func bbsNonemptyVisitExpected(t *testing.T, input bbsNonemptyCase, render bbsNonemptyRenderCase, names, prefixes map[string]string) string {
	t.Helper()
	className, prefix := names[input.Action+"-"+input.ClassID], prefixes[input.Action]
	if className == "" || prefix == "" {
		t.Fatal("original derived-page exact Visit input absent")
	}
	query := "bbs/book_list.aspx?siteid=1000&amp;classid=" + input.ClassID + "&amp;action=" + input.Action
	if input.Page == 2 {
		query = "bbs/book_list.aspx?action=" + input.Action + "&amp;siteid=1000&amp;classid=" + input.ClassID + "&amp;getTotal=" + strconv.FormatInt(input.Count, 10) + "&amp;page=2"
	}
	return prefix + "<a href=\"" + render.HTTPStart.String() + query + "&amp;sid=[sid]\">" + className + "</a>"
}

func TestBBSNonemptyOnlineTargetAndClockWitnessRejectsMutations(t *testing.T) {
	columns := []string{"fid", "fuserid", "userid", "fip", "nickname", "classid", "classname", "ftime", "SubMoneyFlag"}
	row := func(values ...string) []sql.NullString {
		result := make([]sql.NullString, len(values))
		for i, value := range values {
			result[i] = sql.NullString{String: value, Valid: true}
		}
		return result
	}
	before := map[string]homepageChargeTableWitness{"fcount": {DDL: "original-ddl", Rows: homepageVisitRows{Columns: columns, Rows: [][]sql.NullString{row("1", "1000", "0", "127.0.0.1", "old", "0", "old", "2000-01-01 00:00:00", "keep"), row("2", "1000", "0", "other-ip", "other", "0", "other", "2000-01-01 00:00:00", "keep-other")}}}}
	clock := time.Date(2026, 10, 31, 12, 0, 12, 0, legacy.Shanghai())
	expected := bbsNonemptyOnlineExpected{FID: "1", Values: map[string]string{"userid": "0", "nickname": "\u6e38\u5ba273992", "classid": "42", "classname": "original-visit"}, ClockBefore: clock, ClockAfter: clock.Add(time.Second)}
	baseline := func() map[string]homepageChargeTableWitness {
		rows := make([][]sql.NullString, len(before["fcount"].Rows.Rows))
		for i, r := range before["fcount"].Rows.Rows {
			rows[i] = append([]sql.NullString{}, r...)
		}
		for i, name := range columns {
			if value, ok := expected.Values[strings.ToLower(name)]; ok {
				rows[0][i] = sql.NullString{String: value, Valid: true}
			}
		}
		rows[0][7] = sql.NullString{String: "2026-10-31 12:00:00", Valid: true}
		return map[string]homepageChargeTableWitness{"fcount": {DDL: "original-ddl", Rows: homepageVisitRows{Columns: columns, Rows: rows}}}
	}
	if err := bbsNonemptyOnlineRows(before, baseline(), expected); err != nil {
		t.Fatal("exact original online target/values/clock rejected", err)
	}
	for _, input := range []struct {
		name        string
		row, column int
	}{{"userid", 0, 2}, {"nickname", 0, 4}, {"classid", 0, 5}, {"classname", 0, 6}, {"identity", 0, 0}, {"unassigned", 0, 8}, {"other-userid", 1, 2}, {"other-nickname", 1, 4}, {"other-classid", 1, 5}, {"other-classname", 1, 6}, {"other-ftime", 1, 7}} {
		t.Run(input.name, func(t *testing.T) {
			after := baseline()
			after["fcount"].Rows.Rows[input.row][input.column] = sql.NullString{String: "changed", Valid: true}
			if err := bbsNonemptyOnlineRows(before, after, expected); err == nil {
				t.Fatal("mutated complete row accepted")
			}
		})
	}
	for _, ftime := range []sql.NullString{{}, {String: "2026-10-31 12:01:00", Valid: true}, {String: "2026-10-31 12:00:01", Valid: true}} {
		after := baseline()
		after["fcount"].Rows.Rows[0][7] = ftime
		if err := bbsNonemptyOnlineRows(before, after, expected); err == nil {
			t.Fatal("invalid target ftime accepted", ftime)
		}
	}
	for _, input := range []struct {
		nanoseconds int
		minute      int
	}{{29998499000, 0}, {29998500000, 1}, {29999000000, 1}, {59999999000, 1}} {
		wall := time.Date(2026, 10, 31, 12, 0, 0, input.nanoseconds, legacy.Shanghai())
		if got := bbsNonemptySmallClock(wall); !got.Equal(time.Date(2026, 10, 31, 12, input.minute, 0, 0, legacy.Shanghai())) {
			t.Fatal("original SQL minute rounding boundary changed", input, got)
		}
	}
}

func TestBBSNonemptyOriginalDerivedVisitLedger(t *testing.T) {
	names, prefixes, hashes := bbsNonemptyDerivedVisitLedger(t)
	if len(hashes) != 2 {
		t.Fatal("original derived ledger not fully pinned")
	}
	for key, want := range map[string]string{"new-0": "\u6240\u6709\u6700\u65b0\u8d34\u5b50", "new-42": "fixture-class-42.\u6700\u65b0\u8d34\u5b50", "hot-0": "\u6240\u6709\u6700\u70ed\u5185\u5bb9", "hot-42": "fixture-class-42.\u6700\u70ed\u5185\u5bb9", "good-0": "\u6240\u6709\u7cbe\u534e\u8d34\u5b50", "good-42": "fixture-class-42.\u6700\u65b0\u7cbe\u534e\u8d34\u5b50"} {
		if names[key] != want {
			t.Fatal("original derived name/suffix differs", key, names[key])
		}
	}
	for action, want := range map[string]string{"new": "\u6b63\u5728\u6d4f\u89c8\u6700\u65b0:", "hot": "\u6b63\u5728\u6d4f\u89c8\u70ed\u95e8:", "good": "\u6b63\u5728\u6d4f\u89c8\u7cbe\u534e:"} {
		if prefixes[action] != want {
			t.Fatal("original derived Visit prefix differs", action, prefixes[action])
		}
	}
}

func TestMySQLWAPBookListNonemptyIsolatedHTTP(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_NONEMPTY_HTTP_ISOLATED") != "1" || os.Getenv("KELIN_TEST_MYSQL_CONFIG") == "" {
		t.Skip("requires approved local independent nonempty forum HTTP acceptance")
	}
	nonceRaw, err := os.ReadFile(filepath.Join("..", "legacy", "testdata", "csharp_default_random.json"))
	if err != nil || strings.ToUpper(homepageFullReadonlyHash(nonceRaw)) != "AE128D04D8BD10B2EF039222502CB22192B185928EA9D8285A943B3C90A43F01" {
		t.Fatal("original CLR default Random witness changed", err)
	}
	var nonceEvidence struct {
		Cases []struct {
			Tick  int32 `json:"tick"`
			Calls []struct {
				Min, Max int
				Result   *int
			} `json:"calls"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(nonceRaw, &nonceEvidence); err != nil {
		t.Fatal(err)
	}
	nonceProved := false
	for _, input := range nonceEvidence.Cases {
		if input.Tick == 0 && len(input.Calls) > 0 && input.Calls[0].Min == 5000 && input.Calls[0].Max == 99999 && input.Calls[0].Result != nil && *input.Calls[0].Result == 73992 {
			nonceProved = true
		}
	}
	if !nonceProved {
		t.Fatal("original CLR seed-zero guest nonce not witnessed")
	}
	derivedNames, visitPrefixes, derivedHashes := bbsNonemptyDerivedVisitLedger(t)
	nativeRaw, err := os.ReadFile(os.Getenv("KELIN_TEST_BBS_NONEMPTY_NATIVE_ORACLE"))
	if err != nil || strings.ToUpper(homepageFullReadonlyHash(nativeRaw)) != "1D84C5CBE82F95350022B23D10F5BA5A295C8E5D46F12224961C7CEF97726768" {
		t.Fatal("nonempty independent original SQL/DAL oracle changed", err)
	}
	renderRaw, err := os.ReadFile(os.Getenv("KELIN_TEST_BBS_NONEMPTY_RENDER_ORACLE"))
	if err == nil && strings.HasSuffix(os.Getenv("KELIN_TEST_BBS_NONEMPTY_RENDER_ORACLE"), ".gz") {
		if strings.ToUpper(homepageFullReadonlyHash(renderRaw)) != "419776609CFF215504737CE56EE94081B3E953F1A6D9A08F205FAC41C3A7ED31" {
			t.Fatal("nonempty original compressed render oracle changed")
		}
		reader, openErr := gzip.NewReader(bytes.NewReader(renderRaw))
		if openErr != nil {
			t.Fatal(openErr)
		}
		renderRaw, err = io.ReadAll(reader)
		if closeErr := reader.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if err != nil || strings.ToUpper(homepageFullReadonlyHash(renderRaw)) != "58B7496B48968CBCA1DDDA4894FE24E0ECAE3EBF8FD9079A6909277BD3188592" {
		t.Fatal("nonempty independent original ASPX/pager oracle changed", err)
	}
	var native struct {
		Cases         []bbsNonemptyCase `json:"cases"`
		MPS           string            `json:"real_max_per_page"`
		Before, After string
		Session       bool `json:"same_session_verified"`
		Dropped       bool `json:"temporary_fixture_removed"`
		Absent        bool `json:"independent_physical_fixture_absent"`
	}
	var renders struct {
		Cases      []bbsNonemptyRenderCase `json:"cases"`
		NativeHash string                  `json:"native_receipt_sha256"`
	}
	if err := json.Unmarshal(nativeRaw, &native); err != nil || len(native.Cases) != 12 || native.MPS != "10" || !native.Session || !native.Dropped || !native.Absent {
		t.Fatal("nonempty original native accounting", err)
	}
	if err := json.Unmarshal(renderRaw, &renders); err != nil || len(renders.Cases) != 12 || renders.NativeHash != strings.ToUpper(homepageFullReadonlyHash(nativeRaw)) {
		t.Fatal("nonempty original render/native binding", err)
	}
	renderByName := map[string]bbsNonemptyRenderCase{}
	for _, r := range renders.Cases {
		renderByName[r.Name] = r
	}
	x := bbsNonemptyOpen(t)
	guestFID := bbsNonemptyGuestFID(t, x.beforeSource)
	fixtures := bbsNonemptySeed(t, x)
	var actualMPS int64
	if err := x.query.QueryRow("SELECT MaxPerPage_Default FROM `user` WHERE userid=siteid AND userid=1000").Scan(&actualMPS); err != nil || actualMPS != 10 {
		t.Fatal("actual copied site page size differs from original source", actualMPS, err)
	}
	resolve := func(name string) string {
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(filepath.Dir(x.path), name)
	}
	culture, err := clrculture.LoadFile(resolve(x.cfg.Legacy.CultureResource))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := legacy.NewAppSettings(x.cfg.Legacy.AppSettings)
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
	authorityPath := filepath.Join(t.TempDir(), "forum-nonempty-isolated-authority.json")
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
	users := repository.Users{DB: x.query, Timeout: x.cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntimeWithCommands(users, x.command, now)
	// The fixed test clock uses the frozen original CLR seed-zero result
	// Random.Next(5000,99999)=73992, not the Go Random output as an expectation.
	flow := LegacyFlow{Users: users, MobileUAs: repository.MobileUAs{DB: x.query, Timeout: x.cfg.MySQL.QueryTimeout}, WAPSettings: settings, WAPStatics: statics, WAPBLL: bll, WAPCache: NewWAPCacheRuntime(settings, bll, now, culture), Culture: culture, Sessions: sessions, Now: now, TickCount: func() (int32, error) { return 0, nil }, SelfLicenses: authority, LicenseOperations: &sync.Mutex{}, OfficialDomain: x.cfg.Branding.OfficialDomain}
	runtime := &bbsHTTPTemporaryObservedRuntime{WAPHomepageRuntime: WAPHomepageRuntime{flow}}
	router := Router(runtime, PendingAuthenticator{}, flow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	sourceCSS, err := (repository.Users{DB: x.source, Timeout: x.cfg.MySQL.QueryTimeout}).GetWAPUserCSS(context.Background(), legacy.TextFromString("1000"), legacy.TextFromString("0"))
	if err != nil {
		t.Fatal(err)
	}
	ownedCSS, err := users.GetWAPUserCSS(context.Background(), legacy.TextFromString("1000"), legacy.TextFromString("0"))
	if err != nil || !reflect.DeepEqual(sourceCSS, ownedCSS) {
		t.Fatal("nonempty copied source CSS differs", err)
	}
	wantCSS := strings.ReplaceAll(ownedCSS.Trim().String(), "[width]", "320")
	base := flow.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	open, err := base.Page.WebTemplate.OpenWeb()
	if err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"0", "42"} {
		web, err := auth.ShowWAPWEBList(auth.WAPWebTemplateState{Open: open, Version: legacy.TextFromString("4"), SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString(column), CSS: legacy.TextFromString("0")}, base.Page.WebTemplate.Template)
		if err != nil || len(web) != 0 {
			t.Fatal("nonempty real root/nonroot WEB template must be actual empty; no substitution", column, err)
		}
	}
	x.cg.setup = false
	refused := []string{bbsHTTPTemporaryOnlineUpdate + "; DELETE FROM `user`", bbsSearchHTTPLogInsert + " /* altered */", "DELETE FROM `wap_log`", "UPDATE `class` SET `classname`='x'", "USE `kelin`", "INSERT INTO `fcount` (`fid`) VALUES (0)", "UPDATE `fcount` f JOIN `user` u ON f.userid=u.userid SET u.userid=0"}
	for _, sql := range refused {
		if _, err := x.command.Exec(sql); err == nil || len(x.cg.writes) != 0 || x.cg.prefix != nil {
			t.Fatal("nonempty runtime refused-write whitelist changed", sql, err)
		}
	}
	var receipts []map[string]any
	nextURLs := map[string]string{}
	priorSession := ""
	provider := &repository.WAPBLLConnection{CommandDB: x.command}
	for _, input := range native.Cases {
		render, ok := renderByName[input.Name]
		if !ok || !reflect.DeepEqual(input.IDs, render.IDs) || render.HTTPStart.String() != "http://127.0.0.1:8080/" || render.SID.String() != "-4-0-0-0-320" || len(input.Models) != len(input.IDs) {
			t.Fatal("nonempty original native/render case binding", input.Name)
		}
		fields := ""
		for _, parameter := range input.Parameters {
			if parameter.Name == "@fldName" {
				fields = parameter.Value
			}
		}
		if fields == "" {
			t.Fatal("original complete selected fields absent", input.Name)
		}
		// This independent real mapper read is not part of the following HTTP
		// trace and never supplies a model or render callback to the route.
		x.cg.caseName, x.qg.caseName = input.Name+"-mapper-read", input.Name+"-mapper-read"
		x.trace.queries = nil
		data, err := provider.QueryWAPBBSListPage(context.Background(), repository.WAPBBSPageQuery{Fields: legacy.TextFromString(fields), OrderField: legacy.TextFromString(input.Order), Where: input.Condition, TotalCount: input.Count, PageSize: input.Size, PageIndex: input.Page, OrderType: input.Sort})
		if err != nil {
			t.Fatal("nonempty earliest real DAL dependency", input.Name, err)
		}
		models, err := auth.MapWAPBBSList(data)
		if err != nil {
			t.Fatal("nonempty earliest real mapper dependency", input.Name, err)
		}
		mapped := bbsNonemptyModels(t, models)
		if !reflect.DeepEqual(mapped, input.Models) {
			bbsNonemptySave(t, input.Name+"-mapper-actual.json", mapped)
			t.Fatal("nonempty complete 33-property raw/null/default mapper differs from original", input.Name)
		}
		mapperQueries := append([]string{}, x.trace.queries...)
		pair := input.Action + "-" + input.ClassID
		requestURL := "http://127.0.0.1:8080/bbs/book_list.aspx?siteid=1000&classid=" + input.ClassID + "&sid=-4-0-0-0-320&action=" + input.Action
		if input.Page == 2 {
			requestURL = nextURLs[pair]
			if requestURL == "" {
				t.Fatal("page2 must follow actual page1 href", input.Name)
			}
		}
		before := bbsHTTPTemporaryWitness(t, x.query, true)
		clockBefore := bbsNonemptyDatabaseClock(t, x.command)
		x.cg.caseName, x.qg.caseName = input.Name, input.Name
		x.cg.queries, x.qg.queries, x.cg.writes, x.trace.queries = nil, nil, nil, nil
		runtime.returned = nil
		calls := runtime.calls
		request := httptest.NewRequest(http.MethodGet, requestURL, nil)
		request.RemoteAddr = "127.0.0.1:40000"
		request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/192.0.2.59 Safari/537.36")
		for _, cookie := range jar.Cookies(request.URL) {
			request.AddCookie(cookie)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request.WithContext(ctx))
		cancel()
		queries, writes := append([]string{}, x.trace.queries...), append([]homepageFullOwnedPrefix{}, x.cg.writes...)
		x.cg.caseName, x.qg.caseName = "", ""
		clockAfter := bbsNonemptyDatabaseClock(t, x.command)
		after := bbsHTTPTemporaryWitness(t, x.query, true)
		body := w.Body.String()
		bbsNonemptySave(t, input.Name+"-http.json", map[string]any{"url": requestURL, "status": w.Code, "body": body, "queries": queries, "writes": writes})
		if runtime.calls != calls+1 || runtime.returned != nil || x.cg.observationError != nil || x.cg.prefix != nil {
			t.Fatal("nonempty real Router earliest runtime dependency", input.Name, runtime.returned, x.cg.observationError)
		}
		stages := bbsSearchHTTPStages(queries)
		wantStages := []string{"Count", "Page", "Ad", "Visit"}
		if input.Page == 2 {
			wantStages = []string{"Page", "Ad", "Visit"}
			if request.URL.Query().Get("getTotal") != strconv.FormatInt(input.Count, 10) {
				t.Fatal("actual followed page2 href lost original getTotal", input.Name)
			}
		}
		if w.Code != http.StatusOK || !w.Flushed || w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("X-Kelin-Preview") != "" || !strings.HasSuffix(body, "\r\n") || !strings.Contains(body, wantCSS) || !reflect.DeepEqual(stages, wantStages) {
			t.Fatal("nonempty real Load/Page/Ad/Visit/Render/Complete chain differs", input.Name, w.Code, stages)
		}
		if !strings.Contains(body, render.PostBuilder.String()) || !strings.Contains(body, render.Top.String()) || !strings.Contains(body, render.Down.String()) {
			t.Fatal("real complete post block/pager bytes differ from original ASPX/WapTool", input.Name)
		}
		if !strings.Contains(body, "<title>"+derivedNames[input.Action+"-"+input.ClassID]+"</title>") {
			t.Fatal("real page title differs from original derived name/suffix", input.Name)
		}
		var postHrefs, replyHrefs []string
		for _, match := range regexp.MustCompile(`href="([^"]*)"`).FindAllStringSubmatch(body, -1) {
			if strings.Contains(match[1], "bbs/book_view.aspx?") {
				postHrefs = append(postHrefs, match[1])
			}
			if strings.Contains(match[1], "bbs/book_re.aspx?") {
				replyHrefs = append(replyHrefs, match[1])
			}
			if input.Page == 1 && strings.Contains(match[1], "bbs/book_list.aspx?") {
				link, err := url.Parse(html.UnescapeString(match[1]))
				if err != nil {
					t.Fatal(err)
				}
				if link.Query().Get("page") == "2" && link.Query().Get("action") == input.Action && link.Query().Get("classid") == input.ClassID {
					if link.Scheme != "http" || link.Host != "127.0.0.1:8080" || link.Path != "/bbs/book_list.aspx" || link.Query().Get("getTotal") != strconv.FormatInt(input.Count, 10) {
						t.Fatal("original next-page href escaped fixture scope")
					}
					nextURLs[pair] = link.String()
				}
			}
		}
		if !reflect.DeepEqual(postHrefs, render.PostHrefs) || !reflect.DeepEqual(replyHrefs, render.ReplyHrefs) || len(postHrefs) != len(input.IDs) {
			t.Fatal("actual original row order/post/reply href differs", input.Name)
		}
		if len(writes) != 1 || writes[0].NativeSQL != bbsHTTPTemporaryOnlineUpdate || writes[0].Error != "" || writes[0].RowsAffected == nil || *writes[0].RowsAffected != 1 {
			t.Fatal("original browsing must update online once and not insert a log", input.Name, writes)
		}
		onlineExpected := bbsNonemptyOnlineExpected{FID: guestFID, Values: map[string]string{"userid": "0", "nickname": "\u6e38\u5ba273992", "classid": input.ClassID, "classname": bbsNonemptyVisitExpected(t, input, render, derivedNames, visitPrefixes)}, ClockBefore: clockBefore, ClockAfter: clockAfter}
		actualTarget := map[string]sql.NullString{}
		for _, row := range after["fcount"].Rows.Rows {
			for i, name := range after["fcount"].Rows.Columns {
				if strings.EqualFold(name, "fid") && row[i].Valid && row[i].String == guestFID {
					for j, column := range after["fcount"].Rows.Columns {
						actualTarget[column] = row[j]
					}
				}
			}
		}
		bbsNonemptySave(t, input.Name+"-online-target.json", map[string]any{"expected": onlineExpected, "actual_complete_target_row": actualTarget, "original_rounded_ftime_low": bbsNonemptySmallClock(clockBefore), "original_rounded_ftime_high": bbsNonemptySmallClock(clockAfter)})
		if err := bbsNonemptyOnlineRows(before, after, onlineExpected); err != nil {
			t.Fatal("nonempty exact original target/value/time witness", input.Name, err)
		}
		emitted, sessionHash := false, ""
		for _, cookie := range w.Result().Cookies() {
			emitted = emitted || cookie.Name == ASPNETSessionCookieName
		}
		jar.SetCookies(request.URL, w.Result().Cookies())
		for _, cookie := range jar.Cookies(request.URL) {
			if cookie.Name == ASPNETSessionCookieName {
				sessionHash = homepageFullReadonlyHash([]byte(cookie.Value))
			}
		}
		if sessionHash == "" || priorSession == "" && !emitted || priorSession != "" && (emitted || sessionHash != priorSession) {
			t.Fatal("nonempty natural CookieJar session replaced", input.Name)
		}
		priorSession = sessionHash
		if !reflect.DeepEqual(x.beforeSource, bbsHTTPTemporaryWitness(t, x.source, false)) || x.catalogBefore != bbsHTTPTemporaryCatalog(t, x.source) {
			t.Fatal("nonempty HTTP changed original source witnesses", input.Name)
		}
		bbsHTTPTemporaryAdMissing(t, x.source)
		receipts = append(receipts, map[string]any{"name": input.Name, "url": requestURL, "action": input.Action, "classid": input.ClassID, "page": input.Page, "count": input.Count, "ids": input.IDs, "status": w.Code, "stages": stages, "writes": writes, "body_sha256": homepageFullReadonlyHash(w.Body.Bytes()), "body_bytes": w.Body.Len(), "post_builder_original_sha256": homepageFullReadonlyJSONHash(render.PostBuilder), "post_builder_matches_original": true, "pager_matches_original": true, "mapper_complete_33_matches_original": true, "mapper_models_sha256": homepageFullReadonlyJSONHash(mapped), "mapper_queries_separate": mapperQueries, "http_queries": queries, "session_sha256": sessionHash, "session_emitted": emitted, "flushed": w.Flushed, "crlf_tail": true, "css_matches_source": true, "before": homepageFullOwnedHashes(before), "after": homepageFullOwnedHashes(after), "log_next_before": bbsSearchHTTPNext(t, before["wap_log"].DDL), "log_next_after": bbsSearchHTTPNext(t, after["wap_log"].DDL)})
		item := receipts[len(receipts)-1]
		item["online_target_fid"], item["online_expected_values"], item["online_target_four_values_match_original"], item["online_other_complete_rows_unchanged"] = guestFID, onlineExpected.Values, true, true
		item["online_actual_complete_target_row"] = actualTarget
		item["database_clock_before"], item["database_clock_after"], item["original_rounded_ftime_low"], item["original_rounded_ftime_high"], item["online_ftime_matches_original_database_clock"] = clockBefore.Format("2006-01-02 15:04:05.000000"), clockAfter.Format("2006-01-02 15:04:05.000000"), bbsNonemptySmallClock(clockBefore).Format("2006-01-02 15:04:05"), bbsNonemptySmallClock(clockAfter).Format("2006-01-02 15:04:05"), true
		t.Logf("%s: actual %v/Render/Complete, IDs %v; original 33 models/post block/pager; one native online write/no log", input.Name, stages, input.IDs)
	}
	authorityAfter, err := os.ReadFile(authorityPath)
	if err != nil || !reflect.DeepEqual(authorityBefore, authorityAfter) {
		t.Fatal("nonempty owned authority mutated", err)
	}
	x.cleanup(t)
	if t.Failed() || !x.dropped {
		return
	}
	report := map[string]any{"purpose": "real independent MySQL nonempty HTTP/mapper acceptance against original SQL/DAL/ASPX/pager leaves; not full IIS HTTP equivalence", "case_count": len(receipts), "receipts": receipts, "owned_schema": x.schema, "owned_schema_drop_independently_absent": true, "source_before_sha256": homepageFullOwnedHashes(x.beforeSource), "source_after_sha256": homepageFullOwnedHashes(x.afterSource), "source_catalog_before_sha256": x.catalogBefore, "source_catalog_after_sha256": x.catalogAfter, "source_nine_table_rows_ddl_catalog_unchanged": true, "source_ad_absent": true, "owned_empty_ad_rows": 0, "synthetic_fixture_rows": fixtures, "source_connection_id": x.sg.id, "query_connection_id": x.qg.id, "command_connection_id": x.cg.id, "server_uuid": x.sg.uuid, "query_connection_checks": x.qg.checks, "command_connection_checks": x.cg.checks, "single_connection_no_reconnect_each_pool": true, "runtime_unknown_writes_refused": len(refused), "original_native_oracle_sha256": homepageFullReadonlyHash(nativeRaw), "original_render_oracle_sha256": homepageFullReadonlyHash(renderRaw), "actual_site_page_size": actualMPS, "source_css_sha256": homepageFullReadonlyJSONHash(sourceCSS), "owned_css_sha256": homepageFullReadonlyJSONHash(ownedCSS), "actual_root_nonroot_web_template_empty": true, "test_authority_unchanged": true, "flow_clock": ordinary.Format(time.RFC3339Nano), "pending": []string{"original IIS full HTTP equivalence", "ordinary class/top/topic/cache paths", "membership/payment/trial branches beyond public new/hot/good fixtures"}}
	report["original_seed_zero_guest_nonce"], report["test_tick_count"], report["online_target_fid_unique_in_full_source"], report["online_target_fid"] = 73992, 0, true, guestFID
	report["original_default_random_oracle_sha256"] = homepageFullReadonlyHash(nonceRaw)
	report["original_derived_page_ledger_sha256"], report["original_derived_page_class_names"], report["original_derived_page_visit_prefixes"] = derivedHashes, derivedNames, visitPrefixes
	path := os.Getenv("KELIN_TEST_BBS_NONEMPTY_HTTP_REPORT")
	if path != "" {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
