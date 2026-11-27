package httpapp

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var bookAddJointInsert = "INSERT INTO `wap_bbs` (`" + strings.ReplaceAll("userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,ischeck,isVote,whylock,sendMoney,hasMoney,isdown,smalltype,HangBiaoShi,viewtype,viewmoney,freeMoney,freeLeftMoney,freeRule", ",", "`,`") + "`) VALUES (" + strings.TrimSuffix(strings.Repeat("?,", 31), ",") + ")"

const bookAddJointReward = "UPDATE `user` SET `money`=(CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0))),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))"

type bookAddJointGuard struct{ *replyJointGuard }

func bookAddJointStage(query string) string {
	switch query {
	case bookAddJointInsert:
		return "post-insert"
	case bookAddJointReward:
		return "post-reward"
	case bbsHTTPTemporaryOnlineUpdate:
		return "visit-online-update"
	case bbsSearchHTTPLogInsert:
		return "visit-log-insert"
	}
	return ""
}

func (g *bookAddJointGuard) check(ctx context.Context, conn driver.Conn, query string) error {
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
	stage := bookAddJointStage(query)
	if !g.active || g.base.readOnly || stage == "" || homepageChargeOriginalQualifier.MatchString(query) {
		g.denied = append(g.denied, query)
		return errors.New("post joint only exact four independent normal-chain writes")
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
	if g.pending == nil {
		g.pending = &replyJointWrite{SQL: query, Stage: stage, Before: before}
	}
	if g.pending.SQL != query {
		return errors.New("post joint lost native write order")
	}
	return nil
}

func (g *bookAddJointGuard) observe(ctx context.Context, conn driver.Conn, query string, args []driver.NamedValue, result driver.Result, execErr error) {
	if !g.active || bookAddJointStage(query) == "" {
		return
	}
	item := replyJointWrite{SQL: query, Stage: bookAddJointStage(query), Arguments: append([]driver.NamedValue(nil), args...)}
	if g.pending == nil || g.pending.SQL != query {
		item.ObservationError = "native before snapshot lost"
	} else {
		item.Before = g.pending.Before
	}
	g.pending = nil
	if execErr != nil {
		item.Error = execErr.Error()
	}
	var err error
	item.After, err = replyJointRawWitness(ctx, conn)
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

// Reuse the existing pinned creator-session ownership and complete eight-table
// cleanup. The reply table is cloned empty; no completed reply flow is replayed.
func bookAddJointOpen(t *testing.T, mode, output string) (*replyJointOwned, *bookAddJointGuard, *bookAddJointGuard) {
	t.Helper()
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("post joint only managed local source", err)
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
		t.Fatal("post joint fresh schema", err)
	}
	ddl, seed, made := map[string]string{}, map[string]string{}, map[string]bool{}
	for name, table := range x.before {
		if !strings.HasPrefix(table.DDL, "CREATE TABLE `"+name+"` (") || homepageChargeOriginalQualifier.MatchString(table.DDL) || strings.Contains(table.DDL, ";") {
			t.Fatal("post joint unexpected source DDL", name)
		}
		ddl[name] = table.DDL
	}
	seed["user"] = "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`money`,`expR`,`LoginTimes`,`LastLoginTime`) VALUES (23,1000,'member','member','keep',5,3,10,'2026-11-01 12:34:00'),(24,1000,'overflow','member','keep',9223372036854775807,3,10,'2026-11-01 12:34:00')"
	seed["fcount"] = "INSERT INTO `fcount` (`fid`,`fuserid`,`userid`,`fip`,`ftime`,`nickname`,`classid`,`classname`,`fuser`,`fsystem`,`fwindows`,`furl`,`SubMoneyFlag`,`HangBiaoShi`) VALUES (1,1000,23,'127.0.0.1','2026-11-01 12:32:00','member',42,'before','owner','agent','os','ref','keep',0)"
	seed["wap_bbs"] = "INSERT INTO `wap_bbs` (`id`,`userid`,`book_classid`,`book_title`,`book_pub`,`book_content`,`book_re`,`isdown`,`freeleftMoney`,`reDate`,`book_date`) VALUES (101,1000,42,'prior post','99','prior content',1,2,2,'2020-01-02 03:04:05','2020-01-02 03:04:00')"
	settings := map[string]bool{"SET SESSION sql_mode=?": true, "SET timestamp=1793507652.000000": true}
	x.cg = &replyJointGuard{base: &bbsSearchHTTPGuard{schema: x.schema, uuid: x.sg.uuid, setup: true, ddl: ddl, seed: seed, created: made}, settings: settings, output: output}
	x.qg = &replyJointGuard{base: &bbsSearchHTTPGuard{schema: x.schema, uuid: x.sg.uuid, readOnly: true, ddl: ddl, seed: seed, created: made}, settings: settings, output: output}
	cg, qg := &bookAddJointGuard{x.cg}, &bookAddJointGuard{x.qg}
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
		t.Fatal("post joint CREATE native/readonly ownership validation failed; tracked cleanup follows", createErr, readErr, actualExists)
	}
	t.Logf("post joint owned schema %s CREATED; creator session=%d", x.schema, x.sg.id)
	isolated := cfg.MySQL
	isolated.Database = x.schema
	x.command, err = database.OpenGuardedLegacyCommandPool(isolated, cg.check, cg.observe)
	if err != nil {
		t.Fatal(err)
	}
	x.query, err = database.OpenGuardedLegacyCommandPool(isolated, qg.check)
	if err != nil {
		t.Fatal(err)
	}
	for _, db := range []*sql.DB{x.command, x.query} {
		if err := db.PingContext(context.Background()); err != nil || !database.LegacyCommandUsesMatchedRows(db) {
			t.Fatal("post joint native matched-row pool", err)
		}
	}
	if x.sg.id == qg.base.id || x.sg.id == cg.base.id || qg.base.id == cg.base.id {
		t.Fatal("post joint three distinct pinned sessions")
	}
	for _, table := range replyJointTables {
		if _, err := x.command.Exec(ddl[table.name]); err != nil {
			t.Fatal("post joint exact clone DDL", table.name, err)
		}
		made[table.name] = true
	}
	cloned := replyJointWitness(t, x.query)
	for name, original := range x.before {
		a, ae := homepageChargeDDLShape(original.DDL)
		b, be := homepageChargeDDLShape(cloned[name].DDL)
		if ae != nil || be != nil || a != b || len(cloned[name].Rows.Rows) != 0 || !reflect.DeepEqual(bbsHTTPTemporaryAllocator.FindAllString(original.DDL, -1), bbsHTTPTemporaryAllocator.FindAllString(cloned[name].DDL, -1)) {
			t.Fatal("post joint complete mapped DDL/allocator or empty clone differs", name)
		}
	}
	for _, name := range []string{"user", "fcount", "wap_bbs"} {
		if _, err := x.command.Exec(seed[name]); err != nil {
			t.Fatal("post joint exact independent seed", name, err)
		}
	}
	for _, db := range []*sql.DB{x.command, x.query} {
		if _, err := db.Exec("SET SESSION sql_mode=?", mode); err != nil {
			t.Fatal(err)
		}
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
			t.Fatal("post joint actual mode flags", actual, mode)
		}
	}
	cg.base.setup = false
	t.Logf("post joint owned schema %s READY; command session=%d query session=%d", x.schema, cg.base.id, qg.base.id)
	return x, cg, qg
}

func bookAddJointFlow(t *testing.T, x *replyJointOwned) LegacyFlow {
	t.Helper()
	f := runtimeWAPRender(t)
	fixed := time.Date(2026, 11, 1, 12, 34, 12, 0, legacy.Shanghai())
	if fixed.Unix() != 1793507652 {
		t.Fatal("post joint fixed numeric clock differs")
	}
	f.Now = func() time.Time { return fixed }
	f.TickCount = legacy.EnvironmentTickCount
	f.WAPBLL = repository.NewWAPBLLRuntimeWithCommands(repository.Users{DB: x.query, Timeout: 30 * time.Second}, x.command, f.Now)
	settings := map[string]*string{}
	for key, value := range map[string]string{"InstanceName": "kelinkWAP_Check", "KL_CheckBBSCount": "0", "KL_OpenCache": "1", "KL_OpenCacheTime": "1", "KL_Kill_None": "0", "KL_OrderByNew": "100"} {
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
	return f
}

func bookAddJointPrime(t *testing.T, f LegacyFlow) (*auth.WAPBBSList, int32) {
	t.Helper()
	tx := legacy.TextFromString
	bll, err := f.WAPBLL.NewBBSListBLL(context.Background(), tx("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	where := tx("userid=1000 and book_classid=42")
	count, err := bll.GetListCount(where)
	if err != nil {
		t.Fatal("post joint native cached count", err)
	}
	rows, err := bll.GetListVo(100, 1, where, tx("*"), tx("id"), int64(count), 1)
	if err != nil || len(rows) != int(count) {
		t.Fatal("post joint native cached list", err)
	}
	list := &auth.WAPBBSList{Rows: rows}
	lists, err := f.WAPCache.BookListCache()
	if err != nil || lists == nil {
		t.Fatal(err)
	}
	counts, err := f.WAPCache.BookListTotalCache()
	if err != nil || counts == nil {
		t.Fatal(err)
	}
	if err := lists.Add(tx("bbs100042native"), list); err != nil {
		t.Fatal(err)
	}
	if err := counts.Add(tx("bbsTotal100042native"), tx(fmt.Sprint(count))); err != nil {
		t.Fatal(err)
	}
	return list, count
}

func TestWAPBookAddNormalJointIsolated(t *testing.T) {
	output := os.Getenv("KELIN_TEST_BOOK_ADD_JOINT_OUTPUT")
	if output == "" || os.Getenv("KELIN_TEST_BOOK_ADD_JOINT") != "1" || os.Getenv("KELIN_TEST_BOOK_ADD_APPROVED") != "1" || os.Getenv("KELIN_TEST_USER_VISIT_FIXTURES") != "1" || os.Getenv("KELIN_TEST_MYSQL_CONFIG") == "" {
		t.Skip("requires separate reviewed and explicitly approved local post-fixture acceptance")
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
			x, cg, qg := bookAddJointOpen(t, mode, directory)
			var cases []map[string]any
			for caseIndex, specification := range []struct {
				name, rewardMoney, rewardExpr string
				lateFailure, overflow         bool
				wantMoney, wantExpr           int64
			}{
				{"normal-zero", "0", "0", false, false, 5, 3},
				{"normal-reward", "5", "7", false, false, 10, 10},
				{"late-cache-pending", "0", "0", true, false, 10, 10},
				{"native-reward-overflow", "5", "7", false, true, math.MaxInt64, 3},
			} {
				f := bookAddJointFlow(t, x)
				lateFailure, overflow := specification.lateFailure, specification.overflow
				userID := int64(23)
				if overflow {
					userID = 24
				}
				tx := legacy.TextFromString
				caseDir := filepath.Join(directory, fmt.Sprintf("case-%d", caseIndex+1))
				if err := os.Mkdir(caseDir, 0700); err != nil {
					t.Fatal(err)
				}
				cg.output, qg.output = caseDir, caseDir
				cg.writes, cg.queries, qg.queries = nil, nil, nil
				qg.active = true
				oldList, oldCount := bookAddJointPrime(t, f)
				qg.active = false
				bbsDictionary, tempDictionary := f.WAPCache.BBS.Load(), f.WAPCache.Temp.Load()
				before := replyJointWitness(t, x.query)
				if err := replyJointSave(filepath.Join(caseDir, "chain-before.json"), map[string]any{"tables": before, "cached_actual_list": oldList, "cached_actual_count": oldCount, "priming_queries": qg.queries}); err != nil {
					t.Fatal(err)
				}
				frame, err := auth.NewWAPBookAddState(f.WAPSettings.GetAppString)
				if err != nil {
					t.Fatal(err)
				}
				main, err := f.WAPBLL.NewUserBLL(tx("kelinkWAP_Check"))
				if err != nil {
					t.Fatal(err)
				}
				frame.BLL = main
				frame.SiteID, frame.UserID, frame.ClassID, frame.Page = tx("1000"), tx(fmt.Sprint(userID)), tx("42"), tx("1")
				frame.IP, frame.Nickname, frame.UA = tx("127.0.0.1"), tx("member"), tx("Mozilla/5.0 Windows NT 10.0")
				frame.HTTPStart, frame.SID, frame.Ver, frame.Lang = tx("/"), tx("fixture-sid"), tx("2"), tx("0")
				frame.INFO, frame.NeedPasswordFlag = tx("WAITING"), tx("0")
				frame.Class = auth.NewWAPClassModel()
				parts := make([]string, 27)
				for i := range parts {
					parts[i] = "0"
				}
				parts[21] = ""
				frame.Class.SmallImg, frame.Class.Admin = tx(strings.Join(parts, "|")), tx("")
				site := auth.NewWAPUserModel()
				site.UserID, site.MoneyRegular, site.LvlRegular, site.Version = 1000, tx(strings.Repeat("0|", 20)), tx(strings.Repeat("0|", 20)), tx(strings.Repeat("0|", 27))
				site.MoneyRegular = tx(specification.rewardMoney + "|" + strings.Repeat("0|", 19))
				site.LvlRegular = tx(specification.rewardExpr + "|" + strings.Repeat("0|", 19))
				frame.Site = site
				member := auth.NewWAPUserModel()
				member.UserID, member.Nickname, member.ManagerLevel, member.Money = userID, tx("member"), tx("02"), specification.wantMoney
				frame.User = member
				originalModel := frame.BBS
				store, err := NewASPNETSessionStore(20*time.Minute, f.Now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
				if err != nil {
					t.Fatal(err)
				}
				session, _, err := store.Open(nil)
				if err != nil {
					t.Fatal(err)
				}
				title := fmt.Sprintf("normal ASCII post %d", caseIndex+1)
				form := url.Values{"action": {"gomod"}, "book_title": {title}, "book_content": {"normal ASCII content"}, "needpw": {""}, "face": {""}, "stype": {""}, "viewtype": {"0"}, "viewmoney": {"0"}, "reshow": {"0"}, "sendmoney": {"0"}}
				request := httptest.NewRequest("POST", "http://127.0.0.1:8080/bbs/book_view_add.aspx?siteid=1000&classid=42&page=1", strings.NewReader(form.Encode()))
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				request.Header.Set("Referer", "http://127.0.0.1:8080/bbs/book_list.aspx?siteid=1000&classid=42")
				h, _ := homepageHTTPForTest(request, WAPHomepageHTTPOptions{})
				base := auth.WAPHomepageSteps{}.WithUserModelAccessors()
				base.Body.Clock = func() (time.Time, error) { return f.Now(), nil }
				base = f.bindHomepageMessage(base, frame.WAPLoadBodyState, h)
				base = f.bindHomepageRequestValue(h, frame.WAPLoadBodyState, base)
				base = f.bindHomepageVisit(context.Background(), base, frame.WAPLoadBodyState, h)
				admissions, visits, bbsClears, tempClears := 0, 0, 0, 0
				var savedBBS *repository.WAPBBSListBLL
				var savedConnection *repository.WAPBLLConnection
				var insertedModel *auth.WAPBBSModel
				var visitAction legacy.Text
				var heldSession uint64
				p := f.bindBookAddSubmit(context.Background(), frame, h, base, session, auth.WAPBookAddSubmitSteps{
					Add: func(owner any, model *auth.WAPBBSModel) (int64, error) {
						bll, ok := owner.(*repository.WAPBBSListBLL)
						if !ok || bll == nil || frame.BLL != main {
							return 0, errors.New("post joint lost saved BBS/Main owner")
						}
						savedBBS, insertedModel = bll, model
						admit := newBookAddAdmission(main, true) // Test-only admission, not a production proof promotion.
						return bll.AddAdmitted(model, func(ctx context.Context, saved *repository.WAPBLLConnection, held *sql.Conn, captured *auth.WAPBBSModel) error {
							admissions++
							savedConnection = saved
							if saved == nil || saved.CommandDB != x.command || held == nil || captured != model || captured.SendMoney != 0 {
								return errors.New("post joint admission pool/plan owner differs")
							}
							if err := held.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&heldSession); err != nil {
								return err
							}
							return admit(ctx, saved, held, captured)
						})
					},
				})
				visit, clearBBS, clearTemp := p.Visit, p.ClearBBS, p.ClearTemp
				update := p.UpdateSQL
				var rewardError error
				var rewardSQL legacy.Text
				p.UpdateSQL = func(owner any, source legacy.Text) (int64, error) {
					if owner != main {
						return 0, errors.New("post joint reward Main owner changed")
					}
					rewardSQL = append(legacy.Text(nil), source...)
					rows, err := update(owner, source)
					rewardError = err
					return rows, err
				}
				p.Visit = func(action legacy.Text) error {
					visits++
					visitAction = append(legacy.Text(nil), action...)
					return visit(action)
				}
				p.ClearBBS = func(key legacy.Text) error { bbsClears++; return clearBBS(key) }
				lateErr := fmt.Errorf("%w: controlled before second cache clear, not original CLR error equivalence", auth.ErrWAPBookAddPending)
				p.ClearTemp = func(key legacy.Text) error {
					tempClears++
					if lateFailure {
						return lateErr
					}
					return clearTemp(key)
				}
				qg.queries = nil
				cg.active, qg.active = true, true
				loadErr := auth.LoadWAPBookAddSubmit(frame, p)
				cg.active, qg.active = false, false
				after := replyJointWitness(t, x.query)
				storedTitle, hasTitle := session.GetText("content")
				_, bbsFound, bbsErr := bbsDictionary.TryGet(tx("bbs100042native"))
				cachedCount, countFound, countErr := tempDictionary.TryGet(tx("bbsTotal100042native"))
				var count, money, expr, loginTimes, logCount, storedSite, storedClass int64
				var storedTitleDB, storedAuthor, storedPub, storedContent, postDate, reDate, logAction, onlineAction string
				for _, read := range []struct {
					sql     string
					targets []any
				}{
					{"SELECT COUNT(*) FROM `wap_bbs`", []any{&count}},
					{"SELECT money,expR,LoginTimes FROM `user` WHERE userid=?", []any{&money, &expr, &loginTimes}},
					{"SELECT COUNT(*) FROM `wap_log`", []any{&logCount}},
					{"SELECT userid,book_classid,book_title,book_author,book_pub,book_content,DATE_FORMAT(book_date,'%Y-%m-%d %H:%i:%s'),DATE_FORMAT(reDate,'%Y-%m-%d %H:%i:%s.%f') FROM `wap_bbs` WHERE id=?", []any{&storedSite, &storedClass, &storedTitleDB, &storedAuthor, &storedPub, &storedContent, &postDate, &reDate}},
					{"SELECT log_info FROM `wap_log` ORDER BY id DESC LIMIT 1", []any{&logAction}},
					{"SELECT classname FROM `fcount` WHERE fid=1", []any{&onlineAction}},
				} {
					var args []any
					if strings.Contains(read.sql, "id=?") {
						args = []any{frame.GetID}
					}
					if strings.Contains(read.sql, "userid=?") {
						args = []any{userID}
					}
					if overflow && strings.Contains(read.sql, "log_info") {
						continue
					}
					if err := x.query.QueryRow(read.sql, args...).Scan(read.targets...); err != nil {
						t.Error("post joint observation read", read.sql, err)
					}
				}
				errorText := ""
				if loadErr != nil {
					errorText = loadErr.Error()
				}
				rewardErrorText := ""
				var nativeRewardError *mysql.MySQLError
				if rewardError != nil {
					rewardErrorText = rewardError.Error()
					errors.As(rewardError, &nativeRewardError)
				}
				var nativeRewardNumber uint16
				if nativeRewardError != nil {
					nativeRewardNumber = nativeRewardError.Number
				}
				report := map[string]any{"database": x.schema, "mode": mode, "case": caseIndex + 1, "controlled_late_cache_failure": lateFailure, "original_error_equivalence_proven": false, "load_error": errorText, "info": frame.INFO.String(), "error": frame.ERROR.String(), "identity": frame.GetID, "writes": cg.writes, "queries": qg.queries, "denied": append(cg.denied, qg.denied...), "before": before, "after": after, "admission_calls": admissions, "held_command_session": heldSession, "main_and_bbs_command_pool_shared": savedConnection != nil && savedConnection.CommandDB == x.command, "saved_bbs_owner_observed": savedBBS != nil, "local_submit_model_preserved": insertedModel != nil && insertedModel != originalModel && frame.BBS == originalModel, "session_content": storedTitle, "session_content_present": hasTitle, "visit_calls": visits, "visit_action": visitAction, "actual_log_action": logAction, "actual_online_action": onlineAction, "clear_bbs_calls": bbsClears, "clear_temp_calls": tempClears, "actual_bbs_entry_removed": !bbsFound, "actual_total_entry_present": countFound, "cached_actual_total": cachedCount, "cache_dictionaries_preserved": f.WAPCache.BBS.Load() == bbsDictionary && f.WAPCache.Temp.Load() == tempDictionary, "stored_post_count": count, "stored_post_site": storedSite, "stored_post_class": storedClass, "stored_post_title": storedTitleDB, "stored_post_author": storedAuthor, "stored_post_publisher": storedPub, "stored_post_content": storedContent, "stored_post_date": postDate, "stored_post_redate": reDate, "stored_user_money": money, "stored_user_expr": expr, "stored_user_logintimes": loginTimes, "actual_log_rows": logCount, "real_request_filter_bound": h.options.RequestValue != nil, "real_tip_bound": base.Body.ShowTip != nil, "production_proof_promoted": bookAddNormalFlowVerified, "http_handler_executed": false, "banklog_branch_tested": false}
				report["case_name"], report["native_reward_overflow"] = specification.name, overflow
				report["reward_sql"], report["reward_native_error"], report["reward_native_number"] = rewardSQL, rewardErrorText, nativeRewardNumber
				report["reward_money"], report["reward_expr"] = specification.rewardMoney, specification.rewardExpr
				if err := replyJointSave(filepath.Join(caseDir, "chain-observed.json"), report); err != nil {
					t.Fatal(err)
				}
				wantInfo := "OK"
				if overflow {
					wantInfo = "WAITING"
				}
				if (lateFailure || overflow) && !errors.Is(loadErr, auth.ErrWAPBookAddPending) || !lateFailure && !overflow && loadErr != nil || frame.INFO.String() != wantInfo || frame.ERROR.String() != "" || overflow && (nativeRewardError == nil || nativeRewardNumber != 1264) || !overflow && rewardError != nil {
					t.Fatal("post joint normal or controlled late outcome differs", loadErr)
				}
				wantCalls := 1
				if overflow {
					wantCalls = 0
				}
				if admissions != 1 || heldSession != cg.base.id || savedBBS == nil || savedConnection == nil || frame.BBS != originalModel || insertedModel == originalModel || !hasTitle || storedTitle.String() != title || visits != wantCalls || bbsClears != wantCalls || tempClears != wantCalls || bbsErr != nil || countErr != nil || bbsFound != overflow || countFound != (lateFailure || overflow) || (lateFailure || overflow) && cachedCount.String() != fmt.Sprint(oldCount) {
					t.Fatal("post joint saved owner/session/held connection/cache state differs")
				}
				wantLogs := int64(caseIndex + 1)
				if overflow {
					wantLogs = 3
				}
				if bookAddNormalFlowVerified || h.options.RequestValue == nil || base.Body.ShowTip == nil || count != int64(caseIndex+2) || logCount != wantLogs || storedSite != 1000 || storedClass != 42 || storedTitleDB != title || storedAuthor != "member" || storedPub != fmt.Sprint(userID) || storedContent != "normal ASCII content" || postDate != "2026-11-01 12:34:00" || reDate != "2026-11-01 12:34:12.000000" || money != specification.wantMoney || expr != specification.wantExpr || loginTimes != 10 || !overflow && (logAction != visitAction.String() || onlineAction != logAction) {
					t.Fatal("post joint real post/reward/Visit durable state differs")
				}
				var stages []string
				for _, write := range cg.writes {
					stages = append(stages, write.Stage)
					failedReward := overflow && write.Stage == "post-reward"
					if (!failedReward && (write.Error != "" || write.RowsAffected != 1)) || failedReward && (write.Error == "" || !reflect.DeepEqual(write.Before, write.After)) || write.ObservationError != "" || len(write.Before) != 8 || len(write.After) != 8 {
						t.Fatal("post joint native write observation differs", write.Stage)
					}
				}
				wantStages := []string{"post-insert", "post-reward", "visit-online-update", "visit-log-insert"}
				if overflow {
					wantStages = wantStages[:2]
				}
				if !slices.Equal(stages, wantStages) || len(cg.writes[0].Arguments) != 31 || len(cg.denied) != 0 || len(qg.denied) != 0 || cg.pending != nil {
					t.Fatal("post joint four actual native writes/31 parameters differ", stages)
				}
				expected := []any{int64(1000), int64(42), title, "member", fmt.Sprint(userID), "normal ASCII content", int64(0), int64(0), "2026-11-01 12:34:00", int64(0), int64(0), int64(0), "2026-11-01 12:34:12.000", int64(0), int64(0), int64(0), int64(0), int64(0), int64(0), int64(0), nil, int64(0), int64(0), int64(0), int64(0), int64(0), int64(0), int64(0), int64(0), int64(0), nil}
				for i, value := range expected {
					argument := cg.writes[0].Arguments[i]
					if argument.Ordinal != i+1 || !reflect.DeepEqual(argument.Value, value) {
						t.Fatal("post joint independent 31-parameter value/order differs", i+1, argument.Value, value)
					}
				}
				if !strings.Contains(rewardSQL.String(), "+"+specification.rewardMoney+"-0)") || !strings.Contains(rewardSQL.String(), "expR=expR+"+specification.rewardExpr+" where userid="+fmt.Sprint(userID)) {
					t.Fatal("post joint original reward source or subtraction-zero lost")
				}
				for _, name := range []string{"class", "user_lock", "wap_bbsre", "wap_message"} {
					if !reflect.DeepEqual(before[name], after[name]) {
						t.Fatal("post joint unreached branch changed", name)
					}
				}
				if overflow {
					for _, name := range []string{"user", "fcount", "wap_log"} {
						if !reflect.DeepEqual(before[name], after[name]) {
							t.Fatal("native reward failure changed user/Visit state", name)
						}
					}
				}
				report["complete"] = true
				cases = append(cases, report)
			}
			x.cleanup(t)
			if t.Failed() || !x.dropped {
				t.Fatal("post joint owned cleanup incomplete")
			}
			reports = append(reports, map[string]any{"complete": true, "database": x.schema, "mode": mode, "creator_session": x.sg.id, "command_session": cg.base.id, "query_session": qg.base.id, "drop_absence_verified": true, "source_eight_unchanged": true, "cases": cases, "production_proof_promoted": bookAddNormalFlowVerified})
		})
		if t.Failed() {
			break
		}
	}
	if t.Failed() || len(reports) != 2 {
		t.Fatal("post joint acceptance incomplete; preserve evidence, no replay")
	}
	if err := replyJointSave(filepath.Join(output, "joint-report.json"), reports); err != nil {
		t.Fatal(err)
	}
}
