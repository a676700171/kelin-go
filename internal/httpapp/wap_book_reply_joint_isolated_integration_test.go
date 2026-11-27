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
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Reuse the existing HTTP-owned schema/session/DDL guards, not a new bridge
// into private production binders or a fixture in the development database.
var replyJointTables = []struct{ name, key string }{
	{"class", "classid"}, {"fcount", "fid"}, {"user", "userid"}, {"user_lock", "id"},
	{"wap_bbs", "id"}, {"wap_bbsre", "id"}, {"wap_message", "id"}, {"wap_log", "id"},
}

const replyJointInsert = "INSERT INTO `wap_bbsre` (`devid`,`userid`,`nickname`,`classid`,`bookid`,`content`,`redate`,`myGetMoney`,`book_top`,`HangBiaoShi`,`ischeck`,`isdown`,`reply`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)"
const replyJointPostUpdate = "UPDATE `wap_bbs` SET `book_re`=CAST(`book_re` AS DECIMAL(38,0))+1 WHERE `id`=CAST(? AS DECIMAL(38,0))"
const replyJointUserUpdate = "UPDATE `user` SET `money`=(CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))"

type replyJointWrite struct {
	SQL, Stage                 string
	Arguments                  []driver.NamedValue
	Before, After              map[string]homepageChargeTableWitness
	RowsAffected, LastInsertID int64
	Error, ObservationError    string
}

type replyJointGuard struct {
	base     *bbsSearchHTTPGuard
	settings map[string]bool
	active   bool
	writes   []replyJointWrite
	pending  *replyJointWrite
	queries  []string
	denied   []string
	output   string
}

func replyJointSave(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(append(raw, '\n'))
	closeErr := file.Close()
	return errors.Join(writeErr, closeErr)
}

func replyJointRawWitness(ctx context.Context, conn driver.Conn) (map[string]homepageChargeTableWitness, error) {
	result := map[string]homepageChargeTableWitness{}
	for _, table := range replyJointTables {
		value, err := bbsHTTPTemporaryRawTable(ctx, conn, table.name, table.key)
		if err != nil {
			return nil, err
		}
		result[table.name] = value
	}
	return result, nil
}

func replyJointWitness(t *testing.T, db *sql.DB) map[string]homepageChargeTableWitness {
	t.Helper()
	result := map[string]homepageChargeTableWitness{}
	for _, table := range replyJointTables {
		rows := homepageVisitReadRows(t, db, table.name, table.key)
		homepageFullOwnedSort(&rows)
		result[table.name] = homepageChargeTableWitness{Rows: rows, DDL: homepageVisitReadDDL(t, db, table.name)}
	}
	return result
}

func replyJointWriteStage(query string) string {
	switch query {
	case replyJointInsert:
		return "reply-insert"
	case replyJointPostUpdate:
		return "post-update"
	case replyJointUserUpdate:
		return "reply-user-update"
	case bbsHTTPTemporaryOnlineUpdate:
		return "visit-online-update"
	case bbsSearchHTTPLogInsert:
		return "visit-log-insert"
	default:
		return ""
	}
}

func (g *replyJointGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	if g.base.source {
		return g.base.check(ctx, conn, query)
	}
	if query == "" || homepageFullReadonlySQL(query) || g.base.setup && !g.settings[query] {
		if err := g.base.check(ctx, conn, query); err != nil {
			g.denied = append(g.denied, query)
			return err
		}
		if g.active && query != "" && (len(g.queries) == 0 || g.queries[len(g.queries)-1] != query) {
			g.queries = append(g.queries, query)
		}
		return nil
	}
	if err := g.base.verify(ctx, conn); err != nil {
		return err
	}
	if g.settings[query] || query == "SET SESSION information_schema_stats_expiry=0" {
		return nil
	}
	stage := replyJointWriteStage(query)
	if !g.active || g.base.readOnly || stage == "" || homepageChargeOriginalQualifier.MatchString(query) {
		g.denied = append(g.denied, query)
		return errors.New("reply joint only exact five independent normal-chain writes")
	}
	for _, table := range replyJointTables {
		if err := g.base.confirm(ctx, conn, table.name); err != nil {
			return err
		}
	}
	before, err := replyJointRawWitness(ctx, conn)
	if err != nil {
		return err
	}
	// The driver may check the same prepared command twice; keep its original
	// before snapshot until the one actual native execution is observed.
	if g.pending == nil {
		g.pending = &replyJointWrite{SQL: query, Stage: stage, Before: before}
	}
	if g.pending.SQL != query {
		return errors.New("reply joint lost native write order")
	}
	return nil
}

func (g *replyJointGuard) observe(ctx context.Context, conn driver.Conn, query string, args []driver.NamedValue, result driver.Result, execErr error) {
	if !g.active || replyJointWriteStage(query) == "" {
		return
	}
	item := replyJointWrite{SQL: query, Stage: replyJointWriteStage(query), Arguments: append([]driver.NamedValue(nil), args...)}
	if g.pending == nil || g.pending.SQL != query {
		item.ObservationError = "native before snapshot lost"
	} else {
		item.Before = g.pending.Before
	}
	g.pending = nil
	if execErr != nil {
		item.Error = execErr.Error()
	}
	after, err := replyJointRawWitness(ctx, conn)
	item.After = after
	if err != nil {
		item.ObservationError = err.Error()
	}
	if result != nil {
		item.RowsAffected, err = result.RowsAffected()
		if err != nil {
			item.ObservationError = err.Error()
		}
		item.LastInsertID, err = result.LastInsertId()
		if err != nil {
			item.ObservationError = err.Error()
		}
	}
	g.writes = append(g.writes, item)
	if err := replyJointSave(filepath.Join(g.output, fmt.Sprintf("write-%02d-%s.json", len(g.writes), item.Stage)), item); err != nil {
		g.denied = append(g.denied, "durable observation: "+err.Error())
	}
}

type replyJointOwned struct {
	schema, output         string
	source, query, command *sql.DB
	sg                     *bbsSearchHTTPGuard
	qg, cg                 *replyJointGuard
	before                 map[string]homepageChargeTableWitness
	created, dropped       bool
	createAttempted        bool
	creationReadbackError  string
}

// MySQL has no database-owner field. Ownership is the persisted random-name
// intent, pre-CREATE absence and this exact pinned creator session/server, plus
// unchanged ordinary schema/object definitions. A reconnect cannot inherit it.
func (x *replyJointOwned) inspectOwned() (bool, map[string]string, error) {
	if !x.createAttempted || !bbsSearchHTTPName.MatchString(x.schema) || x.sg.createName != x.schema || x.sg.id == 0 {
		return false, nil, errors.New("reply joint missing persisted CREATE intent/session owner")
	}
	var exists int
	if err := x.source.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", x.schema).Scan(&exists); err != nil {
		return false, nil, err
	}
	if exists == 0 {
		return false, map[string]string{}, nil
	}
	if exists != 1 {
		return false, nil, errors.New("reply joint ambiguous owned schema existence")
	}
	var charset, collation string
	if err := x.source.QueryRow("SELECT DEFAULT_CHARACTER_SET_NAME,DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", x.schema).Scan(&charset, &collation); err != nil || charset != "utf8mb4" || collation != "utf8mb4_bin" {
		return false, nil, fmt.Errorf("reply joint owned database definition differs: %w", err)
	}
	rows, err := x.source.Query("SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", x.schema)
	if err != nil {
		return false, nil, err
	}
	var names []string
	valid := true
	for rows.Next() {
		var name, kind string
		if err := rows.Scan(&name, &kind); err != nil || kind != "BASE TABLE" {
			valid = false
		}
		_, owned := x.cg.base.ddl[name]
		valid = valid && owned
		names = append(names, name)
	}
	if rows.Err() != nil || rows.Close() != nil {
		valid = false
	}
	if !valid {
		return false, nil, errors.New("reply joint owned table name/type differs")
	}
	slices.Sort(names)
	definitions := map[string]string{}
	for _, name := range names {
		var actualName, actualDDL string
		// The same guarded source session checks complete owned DDL before DROP;
		// only the allocator may advance through the independent fixture writes.
		if err := x.source.QueryRow("SHOW CREATE TABLE `"+x.schema+"`.`"+name+"`").Scan(&actualName, &actualDDL); err != nil || actualName != name {
			return false, nil, fmt.Errorf("reply joint owned SHOW CREATE identity: %w", err)
		}
		a, ae := homepageChargeDDLShape(actualDDL)
		b, be := homepageChargeDDLShape(x.cg.base.ddl[name])
		if ae != nil || be != nil || a != b {
			return false, nil, errors.New("reply joint owned mapped DDL differs: " + name)
		}
		definitions[name] = actualDDL
	}
	var extras int
	if err := x.source.QueryRow("SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)", x.schema, x.schema, x.schema).Scan(&extras); err != nil || extras != 0 {
		return false, nil, fmt.Errorf("reply joint unowned trigger/routine/event: %w", err)
	}
	return true, definitions, nil
}

func (x *replyJointOwned) cleanup(t *testing.T) {
	t.Helper()
	if x.dropped {
		return
	}
	for _, db := range []*sql.DB{x.query, x.command} {
		if db != nil {
			_ = db.Close()
		}
	}
	if x.creationReadbackError != "" {
		_ = replyJointSave(filepath.Join(x.output, "cleanup-refused.json"), map[string]any{"database": x.schema, "create_intent_recorded": x.createAttempted, "readback_error": x.creationReadbackError, "drop_executed": false, "automatic_reconnect_or_retry": false})
		t.Error("reply joint CREATE acknowledgement ownership unresolved; retain intent, no DROP/reconnect", x.creationReadbackError)
		return
	}
	exists, definitions, err := x.inspectOwned()
	if err != nil {
		_ = replyJointSave(filepath.Join(x.output, "cleanup-refused.json"), map[string]any{"database": x.schema, "error": err.Error(), "drop_executed": false})
		t.Error("reply joint DROP complete owned DDL/session validation refused", err)
		return
	}
	if err := replyJointSave(filepath.Join(x.output, "cleanup-owned-ddl.json"), map[string]any{"database": x.schema, "creator_session": x.sg.id, "server_uuid": x.sg.uuid, "schema_exists": exists, "mapped_definitions": definitions, "complete_mapped_shape_verified": true, "allocator_may_advance": true}); err != nil {
		t.Error(err)
		return
	}
	if exists {
		x.created, x.sg.owned = true, true
		if _, err := x.source.Exec("DROP DATABASE `" + x.schema + "`"); err != nil {
			t.Error(err)
			return
		}
		x.created, x.sg.owned = false, false
		var exists int
		if err := x.source.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", x.schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("reply joint DROP absence", err)
			return
		}
	}
	after := replyJointWitness(t, x.source)
	unchanged := reflect.DeepEqual(x.before, after)
	if err := replyJointSave(filepath.Join(x.output, "source-after.json"), after); err != nil {
		t.Error(err)
	}
	if err := replyJointSave(filepath.Join(x.output, "cleanup.json"), map[string]any{"database": x.schema, "drop_absence_verified": true, "source_eight_unchanged": unchanged, "no_forced_rollback": true, "create_intent_recorded": x.createAttempted, "complete_owned_mapped_ddl_checked_before_drop": true, "creator_session": x.sg.id}); err != nil {
		t.Error(err)
	}
	if !unchanged {
		t.Error("reply joint source complete eight-table rows/DDL/allocators changed")
	}
	x.dropped = true
	t.Logf("reply joint owned schema %s DROP confirmed absent; source eight-table witness follows", x.schema)
}

func replyJointOpen(t *testing.T, mode, output string) *replyJointOwned {
	t.Helper()
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("reply joint only managed local source", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_USER_VISIT_PASSWORD"
	cfg.MySQL.MaxOpenConnections, cfg.MySQL.MaxIdleConnections, cfg.MySQL.ConnectionMaxLifetime = 1, 1, 0
	x := &replyJointOwned{output: output, sg: &bbsSearchHTTPGuard{source: true, schema: "kelin", uuid: "9389647c-d2a4-11f1-92c6-e43a6e12ac2d"}}
	x.source, err = database.OpenGuardedLegacyCommandPool(cfg.MySQL, x.sg.check)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.source.Close() })
	if err := x.source.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	x.before = replyJointWitness(t, x.source)
	if err := replyJointSave(filepath.Join(output, "source-before.json"), x.before); err != nil {
		t.Fatal(err)
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	x.schema = "kelin_bbs_http_search_" + hex.EncodeToString(token[:])
	x.sg.createName = x.schema
	var exists int
	if err := x.source.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", x.schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("reply joint fresh schema", err)
	}
	ddl, seed, made := map[string]string{}, map[string]string{}, map[string]bool{}
	for name, table := range x.before {
		if !strings.HasPrefix(table.DDL, "CREATE TABLE `"+name+"` (") || homepageChargeOriginalQualifier.MatchString(table.DDL) || strings.Contains(table.DDL, ";") {
			t.Fatal("reply joint unexpected source DDL", name)
		}
		ddl[name] = table.DDL
	}
	seed["user"] = "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`money`,`expR`,`LoginTimes`,`LastLoginTime`) VALUES (23,1000,'member','member','keep',5,3,10,'2026-11-01 12:34:00')"
	seed["fcount"] = "INSERT INTO `fcount` (`fid`,`fuserid`,`userid`,`fip`,`ftime`,`nickname`,`classid`,`classname`,`fuser`,`fsystem`,`fwindows`,`furl`,`SubMoneyFlag`,`HangBiaoShi`) VALUES (1,1000,23,'127.0.0.1','2026-11-01 12:32:00','member',42,'before','owner','agent','os','ref','keep',0)"
	seed["wap_bbs"] = "INSERT INTO `wap_bbs` (`id`,`userid`,`book_classid`,`book_title`,`book_pub`,`book_re`,`isdown`,`freeleftMoney`,`reDate`) VALUES (101,1000,42,'post',99,1,2,2,'2020-01-02 03:04:05')"
	seed["wap_bbsre"] = "INSERT INTO `wap_bbsre` (`id`,`devid`,`userid`,`nickname`,`classid`,`bookid`,`content`,`redate`,`myGetMoney`,`book_top`,`HangBiaoShi`,`ischeck`,`isdown`,`reply`) VALUES (1,'1000',99,'prior',42,101,'prior reply','2020-01-02 03:04:00',0,0,0,0,0,0)"
	settings := map[string]bool{"SET SESSION sql_mode=?": true, "SET timestamp=1793507652.000000": true}
	isolated := cfg.MySQL
	isolated.Database = x.schema
	x.cg = &replyJointGuard{base: &bbsSearchHTTPGuard{schema: x.schema, uuid: x.sg.uuid, setup: true, ddl: ddl, seed: seed, created: made}, settings: settings, output: output}
	x.qg = &replyJointGuard{base: &bbsSearchHTTPGuard{schema: x.schema, uuid: x.sg.uuid, readOnly: true, ddl: ddl, seed: seed, created: made}, settings: settings, output: output}
	t.Cleanup(func() { x.cleanup(t) })
	if err := replyJointSave(filepath.Join(output, "create-intent.json"), map[string]any{"database": x.schema, "preexisting_schema_count": exists, "creator_session": x.sg.id, "source_schema": "kelin", "principal": "root@localhost", "server_uuid": x.sg.uuid, "expected_mapped_ddl": ddl, "query": "CREATE DATABASE `" + x.schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", "random_name_generated_here": true}); err != nil {
		t.Fatal(err)
	}
	x.createAttempted = true
	_, createErr := x.source.Exec("CREATE DATABASE `" + x.schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	createError := ""
	if createErr != nil {
		createError = createErr.Error()
	}
	if err := replyJointSave(filepath.Join(output, "create-native-return.json"), map[string]any{"database": x.schema, "acknowledged_success": createErr == nil, "error": createError}); err != nil {
		t.Fatal(err)
	}
	actualExists, definitions, readErr := x.inspectOwned()
	if readErr != nil {
		x.creationReadbackError = readErr.Error()
	}
	if readErr == nil && actualExists {
		x.created, x.sg.owned = true, true
	}
	if err := replyJointSave(filepath.Join(output, "create-observed.json"), map[string]any{"database": x.schema, "actual_schema_exists": actualExists, "owned_source_session_verified": readErr == nil, "creator_session": x.sg.id, "mapped_definitions": definitions, "readback_error": x.creationReadbackError, "acknowledged_success": createErr == nil}); err != nil {
		t.Fatal(err)
	}
	if createErr != nil || readErr != nil || !actualExists || len(definitions) != 0 {
		t.Fatal("reply joint CREATE native/readonly ownership validation failed; tracked cleanup follows", createErr, readErr, actualExists)
	}
	t.Logf("reply joint owned schema %s CREATED; creator session=%d", x.schema, x.sg.id)
	x.command, err = database.OpenGuardedLegacyCommandPool(isolated, x.cg.check, x.cg.observe)
	if err != nil {
		t.Fatal(err)
	}
	x.query, err = database.OpenGuardedLegacyCommandPool(isolated, x.qg.check)
	if err != nil {
		t.Fatal(err)
	}
	for _, db := range []*sql.DB{x.command, x.query} {
		if err := db.PingContext(context.Background()); err != nil || !database.LegacyCommandUsesMatchedRows(db) {
			t.Fatal("reply joint native matched-row pool", err)
		}
	}
	if x.sg.id == x.qg.base.id || x.sg.id == x.cg.base.id || x.qg.base.id == x.cg.base.id {
		t.Fatal("reply joint three distinct pinned sessions")
	}
	for _, table := range replyJointTables {
		if _, err := x.command.Exec(ddl[table.name]); err != nil {
			t.Fatal("reply joint exact clone DDL", table.name, err)
		}
		made[table.name] = true
	}
	cloned := replyJointWitness(t, x.query)
	for name, original := range x.before {
		a, ae := homepageChargeDDLShape(original.DDL)
		b, be := homepageChargeDDLShape(cloned[name].DDL)
		if ae != nil || be != nil || a != b || !reflect.DeepEqual(bbsHTTPTemporaryAllocator.FindAllString(original.DDL, -1), bbsHTTPTemporaryAllocator.FindAllString(cloned[name].DDL, -1)) {
			t.Fatal("reply joint original mapped DDL/allocator differs", name, ae, be)
		}
	}
	for _, name := range []string{"user", "fcount", "wap_bbs", "wap_bbsre"} {
		if _, err := x.command.Exec(seed[name]); err != nil {
			t.Fatal("reply joint exact independent seed", name, err)
		}
	}
	for _, db := range []*sql.DB{x.command, x.query} {
		if _, err := db.Exec("SET SESSION sql_mode=?", mode); err != nil {
			t.Fatal(err)
		}
		// Fixed numeric timestamp avoids MySQL1232 from a prepared string value.
		if _, err := db.Exec("SET timestamp=1793507652.000000"); err != nil {
			t.Fatal(err)
		}
		var actual string
		if err := db.QueryRow("SELECT @@session.sql_mode").Scan(&actual); err != nil {
			t.Fatal(err)
		}
		a, b := strings.Split(actual, ","), strings.Split(mode, ",")
		slices.Sort(a)
		slices.Sort(b)
		if !slices.Equal(a, b) {
			t.Fatal("reply joint actual mode flags", actual, mode)
		}
	}
	x.cg.base.setup = false
	t.Logf("reply joint owned schema %s READY; command session=%d query session=%d", x.schema, x.cg.base.id, x.qg.base.id)
	return x
}

func TestWAPBookReplyNormalJointIsolated(t *testing.T) {
	output := os.Getenv("KELIN_TEST_REPLY_NORMAL_JOINT_OUTPUT")
	if output == "" || os.Getenv("KELIN_TEST_REPLY_NORMAL_JOINT") != "1" || os.Getenv("KELIN_TEST_USER_VISIT_FIXTURES") != "1" || os.Getenv("KELIN_TEST_MYSQL_CONFIG") == "" {
		t.Skip("requires reviewed local independent normal-chain acceptance")
	}
	if os.Getenv("KELIN_TEST_NLS_TABLE") == "" {
		t.Fatal("real private CLR NLS prerequisite missing")
	}
	var reports []map[string]any
	for index, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(fmt.Sprintf("mode-%d", index+1), func(t *testing.T) {
			directory := filepath.Join(output, fmt.Sprintf("mode-%d", index+1))
			if err := os.Mkdir(directory, 0700); err != nil {
				t.Fatal(err)
			}
			x := replyJointOpen(t, mode, directory)
			before := replyJointWitness(t, x.query)
			if err := replyJointSave(filepath.Join(directory, "chain-before.json"), before); err != nil {
				t.Fatal(err)
			}
			fixed := time.Date(2026, 11, 1, 12, 34, 12, 0, legacy.Shanghai())
			if fixed.Unix() != 1793507652 {
				t.Fatal("reviewed fixed numeric database clock differs", fixed.Unix())
			}
			f := runtimeWAPRender(t)
			f.Now = func() time.Time { return fixed }
			var randomTicks []int32
			f.TickCount = func() (int32, error) {
				value, err := legacy.EnvironmentTickCount()
				if err == nil {
					randomTicks = append(randomTicks, value)
				}
				return value, err
			}
			users := repository.Users{DB: x.query, Timeout: 30 * time.Second}
			f.WAPBLL = repository.NewWAPBLLRuntimeWithCommands(users, x.command, f.Now)
			settings := map[string]*string{}
			for key, value := range map[string]string{"InstanceName": "kelinkWAP_Check", "KL_OpenCache": "1", "KL_OpenCacheTime": "1", "KL_Kill_None": "0", "KL_OrderByNew": "100"} {
				v := value
				settings[key] = &v
			}
			var err error
			f.WAPSettings, err = legacy.NewAppSettings(settings)
			if err != nil {
				t.Fatal(err)
			}
			f.WAPCache = NewWAPCacheRuntime(f.WAPSettings, f.WAPBLL, f.Now, f.Culture)
			if err := f.WAPCache.Ensure(); err != nil {
				t.Fatal(err)
			}
			tx := legacy.TextFromString
			frame, err := auth.NewWAPBookReplyState(f.WAPSettings.GetAppString)
			if err != nil {
				t.Fatal(err)
			}
			main, err := f.WAPBLL.NewUserBLL(tx("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			frame.BLL = main
			frame.SiteID, frame.UserID, frame.ClassID, frame.ID = tx("1000"), tx("23"), tx("42"), tx("101")
			frame.IP, frame.Nickname, frame.UA = tx("127.0.0.1"), tx("member"), tx("Mozilla/5.0 Windows NT 10.0")
			frame.HTTPStart, frame.SID, frame.Ver, frame.Lang, frame.LPage, frame.OT = tx("/"), tx("fixture-sid"), tx("2"), tx("0"), tx("1"), tx("0")
			frame.SendMsg, frame.NeedPasswordFlag, frame.CheckIPTime, frame.CheckBBSReCount = tx("0"), tx("0"), tx("0"), tx("0")
			frame.Class = auth.NewWAPClassModel()
			frame.Class.SmallImg, frame.Class.BBSFace, frame.Class.BBSType, frame.Class.IsModel = tx(strings.Repeat("0|", 27)), tx("_"), tx("_"), 10
			site := auth.NewWAPUserModel()
			site.UserID, site.MoneyRegular, site.LvlRegular, site.Version = 1000, tx(strings.Repeat("0|", 20)), tx(strings.Repeat("0|", 20)), tx(strings.Repeat("0|", 20))
			frame.Site = site
			member := auth.NewWAPUserModel()
			member.UserID = 23
			frame.User = member
			frame.Book = auth.NewWAPBBSModel()
			frame.Book.ID, frame.Book.BookClassID, frame.Book.BookRe, frame.Book.IsDown, frame.Book.BookPub, frame.Book.BookTitle = 101, 42, 1, 2, tx("99"), tx("post")
			book := frame.Book
			key := tx("bbsRe1000101")
			dictionary := f.WAPCache.BBSRe.Load()
			store, err := NewASPNETSessionStore(20*time.Minute, f.Now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
			if err != nil {
				t.Fatal(err)
			}
			session, _, err := store.Open(nil)
			if err != nil {
				t.Fatal(err)
			}
			form := url.Values{"content": {"normal ASCII reply"}, "face": {""}, "reply": {"0"}, "backurl": {""}, "page": {"1"}}
			request := httptest.NewRequest("POST", "http://127.0.0.1:8080/bbs/book_re.aspx?siteid=1000&classid=42&id=101&page=1", strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			request.Header.Set("Referer", "http://127.0.0.1:8080/bbs/book_view.aspx?siteid=1000&classid=42&id=101")
			h, _ := homepageHTTPForTest(request, WAPHomepageHTTPOptions{})
			base := auth.WAPHomepageSteps{}.WithUserModelAccessors()
			base.Body.Clock = func() (time.Time, error) { return fixed, nil }
			base = f.bindHomepageMessage(base, frame.WAPLoadBodyState, h)
			base = f.bindHomepageRequestValue(h, frame.WAPLoadBodyState, base)
			base = f.bindHomepageVisit(context.Background(), base, frame.WAPLoadBodyState, h)
			// Prime the real old list from the existing reply, through the same
			// saved ShowClass/driver/cache path; no sentinel or fabricated row.
			x.qg.active = true
			var primeEvents []string
			primeCause := ""
			primeSteps := f.bindBookReplyShowClass(context.Background(), h, base, auth.WAPBookReplyShowClassSteps{Observe: func(e *auth.WAPBookReplyEvent) error {
				primeEvents = append(primeEvents, fmt.Sprintf("%04x:%s:%s", e.Offset, e.Stage, e.Name))
				if e.Stage == "outer-catch" && len(e.Args) > 0 {
					primeCause = fmt.Sprintf("%T: %v", e.Args[0], e.Args[0])
				}
				return nil
			}})
			primeErr := auth.LoadWAPBookReplyShowClass(frame, primeSteps)
			x.qg.active = false
			stale, _ := frame.ReplyList.(*auth.WAPBBSReplyList)
			primeCached, primeFound, primeCacheErr := dictionary.TryGet(key)
			primeError := ""
			if primeErr != nil {
				primeError = primeErr.Error()
			}
			if err := replyJointSave(filepath.Join(directory, "cache-before.json"), map[string]any{"database": x.schema, "actual_old_list": stale, "real_saved_showclass_error": primeError, "cache_entry_found": primeFound, "cache_shares_actual_list": primeCached == frame.ReplyList, "actual_queries": x.qg.queries, "events": primeEvents, "original_cause": primeCause, "actual_environment_tickcount": randomTicks, "real_request_filter_bound": h.options.RequestValue != nil, "real_tip_bound": base.Body.ShowTip != nil}); err != nil {
				t.Fatal(err)
			}
			if primeErr != nil || primeCacheErr != nil || stale == nil || len(stale.Rows) != 1 || stale.Rows[0].ID != 1 || stale.Rows[0].Content.String() != "prior reply" || !primeFound || primeCached != frame.ReplyList || len(randomTicks) != 1 {
				t.Fatal("reply joint real existing reply/cache priming failed", primeErr, primeCacheErr)
			}
			x.qg.queries = nil
			var events []string
			var visitAction legacy.Text
			profileReply, profileMain, clears, visits, shows := 0, 0, 0, 0, 0
			cleared, sharedFrame, refreshedBook := false, false, false
			var identity int64
			p := f.bindBookReplyAdd(context.Background(), frame, h, base, session, auth.WAPBookReplyAddSteps{
				Add: func(owner any, model *auth.WAPBBSReplyModel) (int64, error) {
					bll, ok := owner.(*repository.WAPBBSReplyBLL)
					if !ok || bll == nil {
						return 0, errors.New("reply joint lost saved reply BLL")
					}
					admit := newBookReplyAddAdmission(main, bookReplyAddCapabilities{NormalFlowProven: true}, bookReplyAddProfileChecks{
						Reply: func(ctx context.Context, saved *repository.WAPBLLConnection, command int32, source legacy.Text, captured []*auth.WAPBBSReplyParameter) error {
							profileReply++
							return saved.CheckBBSReplyAddProfile(ctx, command, source, captured)
						},
						Main: func(ctx context.Context, saved *repository.WAPUserBLL, includeMessage bool) error {
							profileMain++
							if saved != main || !includeMessage {
								return errors.New("reply joint admission saved Main/profile changed")
							}
							return saved.CheckBookReplyWriteProfile(ctx, includeMessage)
						},
					})
					var err error
					identity, err = bll.AddAdmitted(model, admit)
					return identity, err
				},
				Observe: func(e *auth.WAPBookReplyEvent) error { events = append(events, e.Stage+":"+e.Name); return nil },
			})
			clear, visit, show := p.ClearCache, p.Visit, p.ShowClass
			p.ClearCache = func(k legacy.Text) error {
				clears++
				if err := clear(k); err != nil {
					return err
				}
				_, found, err := dictionary.TryGet(key)
				cleared = err == nil && !found && f.WAPCache.BBSRe.Load() == dictionary
				return err
			}
			p.Visit = func(action legacy.Text) error {
				visits++
				visitAction = append(legacy.Text(nil), action...)
				return visit(action)
			}
			p.ShowClass = func(s *auth.WAPBookReplyState) error {
				shows++
				sharedFrame = s == frame
				refreshedBook = s.Book == book && s.Book.BookRe == 2
				return show(s)
			}
			x.cg.active, x.qg.active = true, true
			loadErr := auth.LoadWAPBookReplyAdd(frame, p)
			x.cg.active, x.qg.active = false, false
			after := replyJointWitness(t, x.query)
			storedContent, hasContent := session.GetText("content")
			list, _ := frame.ReplyList.(*auth.WAPBBSReplyList)
			var ids []int64
			if list != nil {
				for _, row := range list.Rows {
					ids = append(ids, row.ID)
				}
			}
			cached, found, cacheErr := dictionary.TryGet(key)
			var postCount, userMoney, userExpr, replyCount, logCount, loginTimes int64
			var postDate, logAction, onlineAction, actualMode string
			for _, query := range []struct {
				sql     string
				targets []any
			}{
				{"SELECT book_re,DATE_FORMAT(reDate,'%Y-%m-%d %H:%i:%s') FROM `wap_bbs` WHERE id=101", []any{&postCount, &postDate}},
				{"SELECT money,expR,LoginTimes FROM `user` WHERE userid=23", []any{&userMoney, &userExpr, &loginTimes}},
				{"SELECT COUNT(*) FROM `wap_bbsre`", []any{&replyCount}},
				{"SELECT COUNT(*) FROM `wap_log`", []any{&logCount}},
				{"SELECT log_info FROM `wap_log` ORDER BY id DESC", []any{&logAction}},
				{"SELECT classname FROM `fcount` WHERE fid=1", []any{&onlineAction}},
				{"SELECT @@session.sql_mode", []any{&actualMode}},
			} {
				if err := x.query.QueryRow(query.sql).Scan(query.targets...); err != nil {
					t.Error("reply joint observation read", query.sql, err)
				}
			}
			errorText := ""
			if loadErr != nil {
				errorText = loadErr.Error()
			}
			report := map[string]any{"database": x.schema, "mode": mode, "actual_mode": actualMode, "creator_session": x.sg.id, "command_session": x.cg.base.id, "query_session": x.qg.base.id, "load_error": errorText, "info": frame.INFO.String(), "error": frame.ERROR.String(), "identity": identity, "events": events, "writes": x.cg.writes, "queries": x.qg.queries, "denied": append(x.cg.denied, x.qg.denied...), "session_content": storedContent, "session_content_present": hasContent, "reply_profile_calls": profileReply, "main_profile_calls": profileMain, "clear_calls": clears, "actual_cache_entry_removed": cleared, "visit_calls": visits, "visit_action": visitAction, "actual_log_action": logAction, "actual_online_action": onlineAction, "showclass_calls": shows, "showclass_shared_frame": sharedFrame, "showclass_sees_refreshed_book": refreshedBook, "book_re": book.BookRe, "stored_book_re": postCount, "stored_post_redate": postDate, "stored_user_money": userMoney, "stored_user_expr": userExpr, "stored_user_logintimes": loginTimes, "actual_reply_rows": replyCount, "actual_log_rows": logCount, "reply_list": list, "selected_ids": ids, "total": frame.Total, "cache_contains_actual_list": found && cached == frame.ReplyList, "before": before, "after": after, "http_handler_executed": false, "original_sqlserver_accessed": false, "full_fidelity_caps_promoted": false, "actual_environment_tickcount": randomTicks, "real_request_filter_bound": h.options.RequestValue != nil, "real_tip_bound": base.Body.ShowTip != nil}
			if err := replyJointSave(filepath.Join(directory, "chain-observed.json"), report); err != nil {
				t.Fatal(err)
			}
			// Observations are durable before asserting success or mutating ownership.
			if loadErr != nil || frame.INFO.String() != "OK" || frame.ERROR.String() != "" {
				t.Fatal("real normal Add/Visit/ShowClass did not complete", loadErr, frame.INFO.String(), frame.ERROR.String())
			}
			if len(randomTicks) != 2 || h.options.RequestValue == nil || base.Body.ShowTip == nil {
				t.Fatal("real request/tip/default random joint binding differs")
			}
			if identity != 2 || profileReply != 1 || profileMain != 1 || !hasContent || storedContent.String() != "normal ASCII reply" {
				t.Fatal("real admitted INSERT/saved session ledger differs", identity, profileReply, profileMain)
			}
			if clears != 1 || !cleared || visits != 1 || shows != 1 || !sharedFrame || !refreshedBook || cacheErr != nil || !found || cached != frame.ReplyList || list == stale {
				t.Fatal("real clear/saved Visit/shared ShowClass/cache ownership differs")
			}
			if book.BookRe != 2 || postCount != 2 || frame.Total != 2 || replyCount != 2 || !slices.Equal(ids, []int64{2, 1}) || postDate != "2020-01-02 03:04:05" || userMoney != 5 || userExpr != 3 || loginTimes != 10 || logCount != 1 || logAction != visitAction.String() || onlineAction != logAction {
				t.Fatal("normal chain complete state/list/log differs", ids, postCount, frame.Total, logCount)
			}
			var stages []string
			for _, write := range x.cg.writes {
				stages = append(stages, write.Stage)
				if write.Error != "" || write.ObservationError != "" || write.RowsAffected != 1 || len(write.Before) != 8 || len(write.After) != 8 {
					t.Fatal("actual independent write observation differs", write.Stage, write.Error, write.ObservationError)
				}
			}
			if !slices.Equal(stages, []string{"reply-insert", "post-update", "reply-user-update", "visit-online-update", "visit-log-insert"}) || len(x.cg.denied) != 0 || len(x.qg.denied) != 0 {
				t.Fatal("five actual independent native writes differ", stages, x.cg.denied, x.qg.denied)
			}
			for _, name := range []string{"class", "user_lock", "wap_message"} {
				if !reflect.DeepEqual(before[name], after[name]) {
					t.Fatal("unreached normal branch table changed", name)
				}
			}
			x.cleanup(t)
			if t.Failed() || !x.dropped {
				t.Fatal("normal-chain owned cleanup did not finish")
			}
			report["complete"], report["drop_absence_verified"], report["source_eight_unchanged"] = true, true, true
			reports = append(reports, report)
		})
		if t.Failed() {
			break
		}
	}
	if t.Failed() || len(reports) != 2 {
		t.Fatal("normal joint acceptance incomplete; preserve observations/cleanup, no replay")
	}
	if err := replyJointSave(filepath.Join(output, "joint-report.json"), reports); err != nil {
		t.Fatal(err)
	}
}

// One positive prerequisite check, with the real NLS/filter/model/request
// adapters and no database, credential, reply engine or mocked permission.
func TestWAPBookReplyNormalJointRequestValueBinding(t *testing.T) {
	f := runtimeWAPRender(t)
	tx := legacy.TextFromString
	frame, err := auth.NewWAPBookReplyState(f.WAPSettings.GetAppString)
	if err != nil {
		t.Fatal(err)
	}
	frame.SiteID, frame.UserID, frame.ClassID = tx("1000"), tx("23"), tx("42")
	frame.Class = auth.NewWAPClassModel()
	frame.Site, frame.User = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	frame.User.(*auth.WAPUserModel).UserID = 23
	form := url.Values{"content": {"normal ASCII reply"}, "face": {""}, "reply": {"0"}, "backurl": {""}}
	request := httptest.NewRequest("POST", "http://127.0.0.1:8080/bbs/book_re.aspx?siteid=1000&classid=42&id=101&page=1", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h, _ := homepageHTTPForTest(request, WAPHomepageHTTPOptions{})
	base := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	base = f.bindHomepageMessage(base, frame.WAPLoadBodyState, h)
	base = f.bindHomepageRequestValue(h, frame.WAPLoadBodyState, base)
	if h.options.RequestValue == nil || base.Body.ShowTip == nil {
		t.Fatal("real request/tip not bound")
	}
	for _, item := range []struct{ name, want string }{{"page", "1"}, {"content", "normal ASCII reply"}, {"face", ""}, {"reply", "0"}, {"backurl", ""}} {
		value, err := h.RequestValue(tx(item.name))
		if err != nil || value.String() != item.want {
			t.Fatal("real positive request/filter prerequisite", item.name, value.String(), err)
		}
	}
}
