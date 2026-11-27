package httpapp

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
	"net/url"
	"os"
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

const guestbookChainSource = "kelin_runtime_work_a996309d38784182af838919cb9d3ae6"
const guestbookChainUUID = "9389647c-d2a4-11f1-92c6-e43a6e12ac2d"
const guestbookChainPrefix = "kelin_guestbook_chain_"
const guestbookChainStrict = "STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION"

var guestbookChainTables = []string{"wap2_userguessbook", "wap_message", "user", "fcount", "wap_log", "wap_action", "wap_banklog", "user_lock"}
var guestbookChainNow = time.Date(2026, 11, 9, 12, 34, 12, 0, legacy.Shanghai())

func guestbookChainConfig(name string) config.MySQL {
	return config.MySQL{Host: "127.0.0.1", Port: 13306, Username: "root", Database: name,
		PasswordEnv: "KELIN_GUESTBOOK_ACCEPT_ROOT_PASSWORD", Charset: "utf8mb4", Collation: "utf8mb4_general_ci",
		ConnectTimeout: 10 * time.Second, MaxOpenConnections: 1, MaxIdleConnections: 1}
}

func guestbookChainIdentity(ctx context.Context, c driver.Conn, name string) error {
	r, err := homepageChargeRawRows(ctx, c, "SELECT COALESCE(DATABASE(),''),@@server_uuid,CURRENT_USER(),@@port,@@autocommit,@@time_zone,CURRENT_ROLE()")
	if err != nil {
		return err
	}
	if len(r.Rows) != 1 || len(r.Rows[0]) != 7 {
		return errors.New("chain identity shape")
	}
	v := r.Rows[0]
	if v[0].String != name || v[1].String != guestbookChainUUID || !strings.HasPrefix(v[2].String, "root@") || v[3].String != "13306" || v[4].String != "1" || v[5].String != "+08:00" || v[6].String != "NONE" {
		return errors.New("chain server/database/actor/session mismatch")
	}
	return nil
}

func guestbookChainVerify(ctx context.Context, c *sql.Conn, name string) error {
	return c.Raw(func(raw any) error { return guestbookChainIdentity(ctx, raw.(driver.Conn), name) })
}

// Full multisets include every NULL, column, value and duplicate, but never log
// restored private data. This connection never selects an owned default schema.
func guestbookChainWitness(ctx context.Context, c *sql.Conn) (string, error) {
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	hash := sha256.New()
	queries := []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'"}
	for _, table := range guestbookChainTables {
		queries = append(queries, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`"+table+"`", "SELECT * FROM `"+guestbookChainSource+"`.`"+table+"`")
	}
	for _, query := range queries {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return "", err
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return "", err
		}
		var rowHashes []string
		for rows.Next() {
			values, dest := make([]sql.NullString, len(cols)), make([]any, len(cols))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				return "", err
			}
			data, err := json.Marshal(values)
			if err != nil {
				rows.Close()
				return "", err
			}
			rowHashes = append(rowHashes, fmt.Sprintf("%x", sha256.Sum256(data)))
		}
		err = errors.Join(rows.Err(), rows.Close())
		if err != nil {
			return "", err
		}
		slices.Sort(rowHashes)
		data, err := json.Marshal([]any{query, cols, rowHashes})
		if err != nil {
			return "", err
		}
		hash.Write(data)
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), tx.Rollback()
}

func guestbookChainStage(query string) string {
	for _, p := range [][2]string{
		{"INSERT INTO `wap2_userguessbook` ", "guestbook"}, {"INSERT INTO `wap_message` ", "notification"},
		{"UPDATE `fcount` SET ", "visit-online"}, {"UPDATE `user` SET `lastlogintime`=", "visit-user"},
		{"INSERT INTO `wap_log` ", "visit-log"}, {"UPDATE `wap_action` SET ", "progress"},
		{"UPDATE `user` SET `money`=`money`+", "reward"}, {"INSERT INTO `wap_banklog` ", "banklog"},
	} {
		if strings.HasPrefix(query, p[0]) {
			return p[1]
		}
	}
	return ""
}

type guestbookChainEvent struct {
	Stage, SQL, Error string
	Rows              int64
	Snapshot          map[string]homepageVisitRows
}

type guestbookChainGuard struct {
	name, mode, branch string
	events             []guestbookChainEvent
	attempts           []string
	denied             []string
	injectionError     error
	renamed            bool
}

func (g *guestbookChainGuard) check(ctx context.Context, c driver.Conn, query string) error {
	if query == "" {
		for _, set := range []string{"SET SESSION time_zone='+08:00'", "SET SESSION sql_mode='" + g.mode + "'", fmt.Sprintf("SET SESSION timestamp=%d", guestbookChainNow.Unix())} {
			if _, err := c.(driver.ExecerContext).ExecContext(ctx, set, nil); err != nil {
				return err
			}
		}
	}
	if err := guestbookChainIdentity(ctx, c, g.name); err != nil {
		return err
	}
	upper := strings.ToUpper(strings.TrimSpace(query))
	read := strings.HasPrefix(upper, "SELECT ") || strings.HasPrefix(upper, "SHOW ") || strings.HasPrefix(upper, "WITH ")
	if query == "" || read || query == "SET SESSION information_schema_stats_expiry=0" {
		return nil
	}
	// Only the bound writes may execute; no DDL, GRANT, cross-schema writes,
	// fixture seeding or rollback is reachable from the production pool.
	if guestbookChainStage(query) == "" || strings.Contains(query, "`.") || strings.Contains(query, guestbookChainSource) || strings.Contains(query, ";") {
		g.denied = append(g.denied, query)
		return fmt.Errorf("chain unreviewed write: %s", query)
	}
	stage := guestbookChainStage(query)
	if len(g.attempts) == 0 || g.attempts[len(g.attempts)-1] != stage {
		g.attempts = append(g.attempts, stage)
	}
	return nil
}

func (g *guestbookChainGuard) observe(ctx context.Context, c driver.Conn, query string, _ []driver.NamedValue, result driver.Result, execErr error) {
	stage := guestbookChainStage(query)
	if stage == "" && execErr == nil {
		return
	}
	e := guestbookChainEvent{Stage: stage, SQL: query}
	if execErr != nil {
		e.Error = execErr.Error()
	}
	if result != nil {
		var err error
		e.Rows, err = result.RowsAffected()
		g.injectionError = errors.Join(g.injectionError, err)
	}
	if stage != "" {
		e.Snapshot = map[string]homepageVisitRows{}
		for _, table := range guestbookChainTables {
			if table == "user" && g.renamed || table == "wap_message" && g.branch == "notification-fails" || table == "wap_banklog" && g.branch == "banklog-fails" || table == "fcount" && g.branch == "visit-sql-caught" {
				continue
			}
			r, err := homepageChargeRawRows(ctx, c, "SELECT * FROM `"+table+"`")
			g.injectionError = errors.Join(g.injectionError, err)
			e.Snapshot[table] = r
		}
	}
	g.events = append(g.events, e)
	if stage == "progress" && execErr == nil && g.branch == "reward-fails" && !g.renamed {
		// Observe the actual committed progress first, then cause an actual
		// missing-table Reward UPDATE. Never substitute a fabricated Go error.
		_, err := c.(driver.ExecerContext).ExecContext(ctx, "RENAME TABLE `user` TO `held_user`", nil)
		g.injectionError = errors.Join(g.injectionError, err)
		g.renamed = err == nil
	}
}

func guestbookChainExec(t *testing.T, ctx context.Context, c *sql.Conn, query string) {
	t.Helper()
	if _, err := c.ExecContext(ctx, query); err != nil {
		t.Fatal(err)
	}
}

// Real Add bindings, Session/token, native storage, online Visit and Action5.
// Login/state preparation and page chrome are controlled; this is not a live
// authenticated router test, business-actor permission proof or offline Visit.
func TestIsolatedReferenceGuestbookChain(t *testing.T) {
	if os.Getenv("KELIN_GUESTBOOK_CHAIN_ISOLATED") != "1" {
		t.Skip("explicit independent guestbook chain acceptance")
	}
	if os.Getenv("KELIN_GUESTBOOK_ACCEPT_ROOT_PASSWORD") == "" {
		t.Fatal("missing isolated credential")
	}
	f0 := runtimeWAPRender(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	driverConfig := database.LegacyCommandDriverConfig(guestbookChainConfig(""), os.Getenv("KELIN_GUESTBOOK_ACCEPT_ROOT_PASSWORD"))
	driverConfig.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'" + guestbookChainStrict + "'"}
	connector, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal(err)
	}
	control := sql.OpenDB(connector)
	defer control.Close()
	c, err := control.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := guestbookChainVerify(ctx, c, ""); err != nil {
		t.Fatal(err)
	}
	before, err := guestbookChainWitness(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("source-before", before)
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := guestbookChainPrefix + hex.EncodeToString(random[:])
	var count int
	if err := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&count); err != nil || count != 0 {
		t.Fatal("owned name not absent", err)
	}
	t.Log("CREATE_INTENT", name)
	guestbookChainExec(t, ctx, c, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci")
	t.Log("CREATED", name)
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 45*time.Second)
		defer done()
		if err := guestbookChainVerify(cleanup, c, ""); err != nil {
			t.Error("cleanup refused", err)
			return
		}
		if !strings.HasPrefix(name, guestbookChainPrefix) || len(name) != len(guestbookChainPrefix)+32 || name == guestbookChainSource {
			t.Error("unsafe cleanup name")
			return
		}
		if _, err := c.ExecContext(cleanup, "DROP DATABASE `"+name+"`"); err != nil {
			t.Error("owned cleanup failed", err)
			return
		}
		if err := c.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&count); err != nil || count != 0 {
			t.Error("owned absence not proven", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
		after, err := guestbookChainWitness(cleanup, c)
		if err != nil || before != after {
			t.Error("protected full rows/DDL/grants changed", before, after, err)
			return
		}
		t.Log("source-after-unchanged", after)
	}()
	for _, table := range guestbookChainTables {
		guestbookChainExec(t, ctx, c, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+guestbookChainSource+"`.`"+table+"`")
	}
	for _, branch := range []string{"reward-and-end", "progress-and-list", "notification-fails", "reward-fails", "banklog-fails", "visit-sql-caught", "visit-lax-pending"} {
		t.Run(branch, func(t *testing.T) {
			ownedConfig := driverConfig.Clone()
			ownedConfig.DBName = name
			oc, err := mysql.NewConnector(ownedConfig)
			if err != nil {
				t.Fatal(err)
			}
			fixture := sql.OpenDB(oc)
			defer fixture.Close()
			fc, err := fixture.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer fc.Close()
			if err := guestbookChainVerify(ctx, fc, name); err != nil {
				t.Fatal(err)
			}
			for _, table := range guestbookChainTables {
				guestbookChainExec(t, ctx, fc, "TRUNCATE TABLE `"+table+"`")
			}
			guestbookChainExec(t, ctx, fc, "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`money`,`expR`,`LoginTimes`,`LastLoginTime`,`actionstate`,`actiontime`) VALUES (23,1000,'member','actor','keep',10,20,10,'2026-11-09 12:32:00',0,'2026-11-09 00:00:00')")
			guestbookChainExec(t, ctx, fc, "INSERT INTO `fcount` (`fid`,`fuserid`,`userid`,`fip`,`ftime`,`nickname`,`classid`,`classname`,`fuser`,`fsystem`,`fwindows`,`furl`,`SubMoneyFlag`,`HangBiaoShi`) VALUES (1,1000,23,'127.0.0.1','2026-11-09 12:32:00','actor',9,'before','owner','agent','os','ref','keep',0)")
			guestbookChainExec(t, ctx, fc, "INSERT INTO `wap_action` (`id`,`siteid`,`userid`,`actionID`,`issystem`,`actionName`,`actionPath`,`num`,`numFinish`,`state`,`per`,`addtime`) VALUES (1,1000,23,5,0,'guestbook','bbs/userguessbook.aspx',1,0,0,0,'2026-11-09 00:00:00')")
			if branch == "progress-and-list" || branch == "visit-sql-caught" {
				guestbookChainExec(t, ctx, fc, "UPDATE `user` SET `actionstate`=1 WHERE `userid`=23")
			}
			g := &guestbookChainGuard{name: name, mode: guestbookChainStrict, branch: branch}
			if branch == "visit-lax-pending" {
				g.mode = "NO_ENGINE_SUBSTITUTION"
			}
			held := ""
			switch branch {
			case "notification-fails":
				held = "wap_message"
			case "banklog-fails":
				held = "wap_banklog"
			case "visit-sql-caught":
				held = "fcount"
			}
			if held != "" {
				guestbookChainExec(t, ctx, fc, "RENAME TABLE `"+held+"` TO `held_"+held+"`")
			}
			defer func() {
				cleanup, done := context.WithTimeout(context.Background(), 20*time.Second)
				defer done()
				if g.renamed {
					if _, err := fc.ExecContext(cleanup, "RENAME TABLE `held_user` TO `user`"); err != nil {
						t.Error(err)
					}
				}
				if held != "" {
					if _, err := fc.ExecContext(cleanup, "RENAME TABLE `held_"+held+"` TO `"+held+"`"); err != nil {
						t.Error(err)
					}
				}
			}()
			db, err := database.OpenGuardedLegacyCommandPool(guestbookChainConfig(name), g.check, g.observe)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			f := f0
			f.Now = func() time.Time { return guestbookChainNow }
			f.WAPBLL = repository.NewWAPBLLRuntimeWithCommands(repository.Users{DB: db, Timeout: 30 * time.Second}, db, f.Now)
			f.WAPCache = NewWAPCacheRuntime(f.WAPSettings, f.WAPBLL, f.Now, f.Culture)
			if err := f.WAPCache.Ensure(); err != nil {
				t.Fatal(err)
			}
			x := legacy.TextFromString
			s := guestbookHTTPTestState()
			s.InstanceName, s.HTTPStart, s.IP, s.UA = x("kelinkWAP_Check"), x("/"), x("127.0.0.1"), x("Mozilla/5.0 Windows NT 10.0")
			s.Ver, s.Lang, s.LPage, s.OT = x("2"), x("0"), x("1"), x("0")
			s.BLL, err = f.WAPBLL.NewUserBLL(s.InstanceName)
			if err != nil {
				t.Fatal(err)
			}
			site, member := auth.NewWAPUserModel(), auth.NewWAPUserModel()
			site.SiteID, site.UserID, site.SiteMoneyName = 1000, 1000, x("coin")
			parts := strings.Split(strings.Repeat("0|", 40), "|")
			parts[36], parts[37], parts[38] = "1", "5", "6"
			site.Version = x(strings.Join(parts, "|"))
			parts[10] = "3"
			site.LvlRegular = x(strings.Join(parts, "|"))
			member.UserID, member.SiteID, member.Nickname, member.ManagerLevel = 23, 1000, x("actor"), x("00")
			s.Site, s.User, s.Class = site, member, auth.NewWAPClassModel()
			frame := guestbookHTTPTestFrame(s)
			frame.viewer = auth.NewWAPReferenceUserInfoUser()
			frame.viewer.WAPUserModel, frame.viewer.ActionTime, frame.viewer.ActionState = member, guestbookChainNow, x("0")
			if branch == "progress-and-list" || branch == "visit-sql-caught" {
				frame.viewer.ActionState = x("1")
			}
			store := bookListLifecycleSession(t, nil)
			f.Sessions = store
			session, _, err := store.Open(nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.LockRequest()()
			get, _ := friendWriteTestHTTP("GET", "/bbs/userguessbook.aspx", "", "")
			token, err := f.bindReferenceGuestbookRender(ctx, s, get, auth.WAPHomepageSteps{}, session).GetGuestbookActionToken()
			if err != nil {
				t.Fatal(err)
			}
			h, w := friendWriteTestHTTP("POST", "/bbs/userguessbook.aspx", "siteid=1000&classid=9&touserid=42", url.Values{"action": {"add"}, "content": {"chain content"}, "actiontoken": {token.String()}}.Encode())
			h.context.Request.Header.Set("Cookie", ASPNETSessionCookieName+"="+session.ID())
			h.options.PageURLIndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
			base := auth.WAPHomepageSteps{}.WithUserModelAccessors()
			base.Body.Clock = func() (time.Time, error) { return guestbookChainNow, nil }
			base.Page.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x("<html><body>"), nil }
			base.Page.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return x("</body></html>"), nil }
			base.Page.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil }
			base.Page.WebTemplate = &auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return x("0"), nil }}
			base = f.bindHomepageMessage(base, s.WAPLoadBodyState, h)
			base = f.bindHomepageRequestValue(h, s.WAPLoadBodyState, base)
			base = f.bindHomepageVisit(ctx, base, s.WAPLoadBodyState, h)
			var caught error
			if branch == "visit-sql-caught" {
				steps := f.homepageVisitSteps(ctx, base, h)
				steps.ObservedCatch = func(err error) { caught = err }
				base.Page.Visit = func(action legacy.Text) error { return auth.RunWAPLiveVisit(s.WAPLoadBodyState, action, steps) }
			}
			q := f.bindReferenceGuestbookPage(ctx, s, h, base)
			listCalls := 0
			list := q.List
			q.List = func(a, b, c, d int64, e int32) ([]*auth.WAPReferenceGuestbookItem, error) {
				listCalls++
				return list(a, b, c, d, e)
			}
			p := f.bindReferenceGuestbookAdd(ctx, s, h, base, session, frame, q)
			var notificationError error
			notify := p.InsertMessage
			p.InsertMessage = func(target int64, title, content legacy.Text) error {
				notificationError = notify(target, title, content)
				return notificationError
			}
			visit, resetBeforeVisit := p.Visit, false
			p.Visit = func(action legacy.Text) error {
				valid, err := p.ValidToken(x("bbs_guestbook_add"), auth.WAPReferenceGuestbookActionObject(s))
				if err != nil || valid {
					t.Fatal("Visit before token reset", err)
				}
				resetBeforeVisit = true
				return visit(action)
			}
			err = auth.AddWAPReferenceGuestbook(s, p)
			for _, event := range g.events {
				data, _ := json.Marshal(event)
				t.Log(string(data))
			}
			if g.injectionError != nil || len(g.denied) != 0 {
				t.Fatal("harness observation/guard", g.injectionError, g.denied)
			}
			valid, tokenErr := p.ValidToken(x("bbs_guestbook_add"), auth.WAPReferenceGuestbookActionObject(s))
			if tokenErr != nil || valid {
				t.Fatal("token not consumed", tokenErr)
			}
			stored, ok := session.GetText("content")
			if !ok || stored.String() != "chain content" {
				t.Fatal("original shared Session content lost")
			}
			var stages []string
			for _, e := range g.events {
				if e.Stage != "" && e.Error == "" {
					if e.Rows != 1 {
						t.Fatal("successful command did not affect exactly one row", e.Stage, e.Rows)
					}
					stages = append(stages, e.Stage)
				}
			}
			want := []string{"guestbook", "notification", "visit-online", "visit-user", "visit-log", "progress"}
			switch branch {
			case "reward-and-end":
				want = append(want, "reward", "banklog")
				if !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || bookViewHTTPError(h, err) != nil || !strings.Contains(w.Body.String(), "coin:5") || !strings.Contains(w.Body.String(), ":6") {
					t.Fatal("real ShowTip/End missing", err, h.ended, w.Body.String())
				}
			case "progress-and-list":
				if err != nil || listCalls != 1 || len(s.List) != 1 {
					t.Fatal("real list continuation", err, listCalls, len(s.List))
				}
			case "notification-fails":
				want = []string{"guestbook"}
				var native *mysql.MySQLError
				if !errors.As(notificationError, &native) || native.Number != 1146 {
					t.Fatal("notification was not a native missing-table failure", notificationError)
				}
				if err != nil || s.ERROR.String() != "Operation failed." || resetBeforeVisit || listCalls != 1 {
					t.Fatal("notification catch boundary", err, s.ERROR, listCalls)
				}
			case "reward-fails":
			case "banklog-fails":
				want = append(want, "reward")
			case "visit-sql-caught":
				want = []string{"guestbook", "notification", "progress"}
				var native *mysql.MySQLError
				actual := errors.As(caught, &native) && native.Number == 1146 && strings.Contains(native.Message, "fcount")
				t.Log("first-base native caught", caught)
				if err != nil || !actual || listCalls != 1 {
					t.Fatal("first-base SQL catch not witnessed", err, actual, listCalls)
				}
			case "visit-lax-pending":
				want = []string{"guestbook", "notification"}
				if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal("actual lax session did not stop at pending", err)
				}
			}
			if branch == "reward-fails" || branch == "banklog-fails" {
				var native *mysql.MySQLError
				if !errors.As(err, &native) || native.Number != 1146 {
					t.Fatal("not actual native missing-table error", err)
				}
			}
			if !slices.Equal(stages, want) {
				t.Fatal("committed native order", stages, want, err)
			}
			wantAttempts := slices.Clone(want)
			if failure := map[string]string{"notification-fails": "notification", "reward-fails": "reward", "banklog-fails": "banklog"}[branch]; failure != "" {
				wantAttempts = append(wantAttempts, failure)
			}
			if !slices.Equal(g.attempts, wantAttempts) {
				t.Fatal("native prepare/execute attempts", g.attempts, wantAttempts)
			}
			t.Logf("native attempts=%v committed=%v final_error=%v notification_error=%v", g.attempts, stages, err, notificationError)
			if branch != "notification-fails" && !resetBeforeVisit {
				t.Fatal("Visit not reached")
			}
			if branch != "progress-and-list" && branch != "notification-fails" && branch != "visit-sql-caught" && listCalls != 0 {
				t.Fatal("list executed after stop", listCalls)
			}
			if branch != "reward-and-end" && (h.ended || w.Body.Len() != 0) {
				t.Fatal("unexpected ShowTip/response")
			}
			// Check persisted independent effects using a separate fixture connection.
			userTable := "user"
			if g.renamed {
				userTable = "held_user"
			}
			var money, expr, login, state, progress int64
			if err := fc.QueryRowContext(ctx, "SELECT money,expR,LoginTimes,actionstate FROM `"+userTable+"` WHERE userid=23").Scan(&money, &expr, &login, &state); err != nil {
				t.Fatal(err)
			}
			wantMoney, wantExpr, wantLogin, wantState := int64(10), int64(20), int64(10), int64(0)
			if branch == "progress-and-list" || branch == "visit-sql-caught" {
				wantState = 1
			}
			if slices.Contains(stages, "visit-user") {
				wantExpr += 6
				wantLogin += 120
			}
			if slices.Contains(stages, "reward") {
				wantMoney += 5
				wantExpr += 6
				wantState = 1
			}
			if money != wantMoney || expr != wantExpr || login != wantLogin || state != wantState {
				t.Fatal("independent Visit/reward amounts", money, expr, login, state, wantMoney, wantExpr, wantLogin, wantState)
			}
			if err := fc.QueryRowContext(ctx, "SELECT numFinish FROM wap_action WHERE id=1").Scan(&progress); err != nil {
				t.Fatal(err)
			}
			if (progress == 1) != slices.Contains(stages, "progress") {
				t.Fatal("progress commit missing", progress)
			}
			for _, item := range [][2]string{{"wap2_userguessbook", "guestbook"}, {"wap_message", "notification"}, {"wap_log", "visit-log"}, {"wap_banklog", "banklog"}} {
				table := item[0]
				if held == table {
					table = "held_" + table
				}
				var rows int
				if err := fc.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&rows); err != nil {
					t.Fatal(err)
				}
				wantRows := 0
				if slices.Contains(stages, item[1]) {
					wantRows = 1
				}
				if rows != wantRows {
					t.Fatal("persisted independent row count", item[0], rows, wantRows)
				}
			}
			var siteID, target, author int64
			var nick, content string
			if err := fc.QueryRowContext(ctx, "SELECT siteid,userid,fromuserid,fromnickname,content FROM wap2_userguessbook").Scan(&siteID, &target, &author, &nick, &content); err != nil {
				t.Fatal(err)
			}
			if siteID != 1000 || target != 42 || author != 23 || nick != "actor" || !strings.HasSuffix(content, "chain content") || !strings.Contains(content, "11-09 12:34") {
				t.Fatal("persisted guestbook payload mismatch")
			}
			if slices.Contains(stages, "notification") {
				var system int
				if err := fc.QueryRowContext(ctx, "SELECT siteid,userid,touserid,issystem FROM wap_message").Scan(&siteID, &author, &target, &system); err != nil {
					t.Fatal(err)
				}
				if siteID != 1000 || author != 1000 || target != 42 || system != 1 {
					t.Fatal("notification sender/scope mismatch", siteID, author, target, system)
				}
			}
			fcount := "fcount"
			if held == fcount {
				fcount = "held_" + fcount
			}
			var action, stamp string
			if err := fc.QueryRowContext(ctx, "SELECT classname,DATE_FORMAT(ftime,'%Y-%m-%d %H:%i:%s') FROM `"+fcount+"` WHERE fid=1").Scan(&action, &stamp); err != nil {
				t.Fatal(err)
			}
			if slices.Contains(stages, "visit-online") {
				if !strings.Contains(action, "bbs/userinfo.aspx") || stamp != "2026-11-09 12:34:00" {
					t.Fatal("fcount committed update", action, stamp)
				}
			} else if action != "before" || stamp != "2026-11-09 12:32:00" {
				t.Fatal("fcount changed before Visit", action, stamp)
			}
			if slices.Contains(stages, "banklog") {
				var award, left string
				if err := fc.QueryRowContext(ctx, "SELECT siteid,userid,money,leftMoney FROM wap_banklog").Scan(&siteID, &author, &award, &left); err != nil {
					t.Fatal(err)
				}
				if siteID != 1000 || author != 23 || award != "5" || left != "15" {
					t.Fatal("banklog committed amount", siteID, author, award, left)
				}
			}
			t.Logf("CHAIN %s token_consumed=true list=%d money=%d expr=%d login=%d actionstate=%d progress=%d", branch, listCalls, money, expr, login, state, progress)
		})
	}
}
