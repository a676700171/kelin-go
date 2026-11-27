package httpapp

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/licensing"
)

const linkListHTTPSession = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),CURRENT_TIMESTAMP(6)"
const linkListHTTPCount = "SELECT COUNT(*) FROM `wap_link` WHERE `ishidden`=0 AND `userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0))"
const linkListHTTPAd = "SELECT `id` AS `id`,`siteid` AS `siteid`,`systype` AS `systype`,`secondShowTop` AS `secondShowTop`,`secondShowDown` AS `secondShowDown`,`threeShowTop` AS `threeShowTop`,`threeShowDown` AS `threeShowDown`,`HangBiaoShi` AS `HangBiaoShi` FROM `sys_ad_show` WHERE `siteid`=CAST(? AS DECIMAL(38,0))"

// Independent literal admission for this fixture's three windows. This does
// not invoke the production planner to decide which SQL should be allowed.
func linkListHTTPWindow(first int) string {
	projection := "`id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_good`,`book_top`,`book_click`,`book_date`,`ishidden`,`HangBiaoShi`,`classname`,`Expr1`,`last_time`,`smalltype`,`MakerID`,`redirectURL`,`book_img`,`PV`,`UV`,`IP`,`VV`,`everyDate`"
	view := "SELECT a.`id`,a.`userid`,a.`book_classid`,a.`book_title`,a.`book_author`,a.`book_pub`,a.`book_content`,a.`book_re`,a.`book_good`,a.`book_top`,a.`book_click`,a.`book_date`,COALESCE(a.`ishidden`,1) AS `ishidden`,a.`HangBiaoShi`," +
		"COALESCE(b.`classname`,CASE WHEN CHAR_LENGTH(CAST(a.`book_classid` AS CHAR))<=16 THEN CONCAT('\u5df2\u5220\u9664ID=',CAST(a.`book_classid` AS CHAR)) ELSE NULL END) AS `classname`," +
		"a.`ishidden` AS `Expr1`,a.`last_time`,a.`smalltype`,a.`MakerID`,a.`redirectURL`,a.`book_img`,v.`PV`,v.`UV`,v.`IP`,v.`VV`,v.`everyDate` FROM `wap_link` a LEFT JOIN `wap_vcount_everydate` v ON a.`userid`=v.`siteid` AND a.`id`=v.`types` AND DATE(v.`everyDate`)=DATE(TIMESTAMPADD(MICROSECOND,FLOOR((FLOOR((FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)*3+5)/10)*1000+150)/300)*1000,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s'))) LEFT JOIN `class` b ON a.`book_classid`=b.`classid`"
	forward := "`book_top` DESC,`last_time` DESC,`HangBiaoShi` ASC"
	inner := "SELECT " + projection + " FROM (" + view + ") AS `wap_link_view` WHERE `ishidden`=0 AND `userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0)) ORDER BY " + forward + " LIMIT " + strconv.Itoa(first)
	middle := "SELECT * FROM (" + inner + ") AS `link_first` ORDER BY `book_top` DESC,`last_time` ASC,`HangBiaoShi` DESC LIMIT 2"
	return "SELECT * FROM (" + middle + ") AS `link_last` ORDER BY " + forward
}

type linkListHTTPPolicy struct {
	base    *albumHTTPNativeGuard
	mu      sync.Mutex
	checked []string
	writes  []string
}

func (g *linkListHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	extra := q == linkListHTTPSession || q == linkListHTTPCount || q == "SHOW CREATE TABLE `wap_link`" || q == "SHOW CREATE TABLE `wap_vcount_everydate`" || q == signinHTTPPruneOnline
	for _, first := range []int{0, 2, 4} {
		extra = extra || q == linkListHTTPWindow(first)
	}
	var err error
	if extra {
		err = g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	} else if albumHTTPNativeWrites[q] || albumHTTPNativeSharedWrites[q] || !albumHTTPNativeCommandAllowed(q) {
		err = fmt.Errorf("outside isolated Link List HTTP allowance: %s", q)
		g.base.failed(err)
	} else {
		err = g.base.check(ctx, c, q)
	}
	if err == nil {
		g.mu.Lock()
		g.checked = append(g.checked, q)
		g.mu.Unlock()
	}
	return err
}

func (g *linkListHTTPPolicy) observe(_ context.Context, _ driver.Conn, q string, _ []driver.NamedValue, result driver.Result, err error) {
	if errors.Is(err, driver.ErrSkip) {
		return
	}
	if err != nil {
		g.base.failed(err)
		return
	}
	if result == nil {
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		g.base.failed(err)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.writes = append(g.writes, fmt.Sprintf("%s; affected=%d", q, n))
}

func (g *linkListHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }
func (g *linkListHTTPPolicy) trace() ([]string, []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.checked), slices.Clone(g.writes)
}

func linkListHTTPDailyWitness(ctx context.Context, c *sql.Conn) (string, error) {
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	digest, err := albumHTTPNativeDigest(ctx, tx, []string{
		"SHOW CREATE TABLE `" + guestbookChainSource + "`.`wap_vcount_everydate`",
		"SELECT * FROM `" + guestbookChainSource + "`.`wap_vcount_everydate`",
		"SELECT * FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='" + guestbookChainSource + "' AND EVENT_OBJECT_TABLE='wap_vcount_everydate'",
	})
	if err != nil {
		return "", err
	}
	return digest, tx.Rollback()
}

// Registered after Link, so daily is checked and dropped first. The closed
// Link/base factories keep their original table membership and cleanup rules.
func prepareLinkListHTTPDaily(t *testing.T, h *albumHTTPNativeHarness) {
	t.Helper()
	if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
		t.Fatal(err)
	}
	before, err := linkListHTTPDailyWitness(h.ctx, h.fixture)
	if err != nil {
		t.Fatal(err)
	}
	grants, err := albumHTTPNativeDigest(h.ctx, h.fixture, albumHTTPNativeGrantQueries())
	if err != nil {
		t.Fatal(err)
	}
	var expectedDDL string
	var createErr error
	attempted := false
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := albumHTTPNativeVerify(ctx, h.fixture, h.name); err != nil {
			t.Error("daily cleanup identity", err)
			return
		}
		after, err := linkListHTTPDailyWitness(ctx, h.fixture)
		if err != nil || after != before {
			t.Error("protected daily source rows/NULL/duplicates/DDL/triggers changed", before, after, err)
			return
		}
		t.Log("link-list-daily-source-after-unchanged", after)
		currentGrants, err := albumHTTPNativeDigest(ctx, h.fixture, albumHTTPNativeGrantQueries())
		if err != nil || grants != currentGrants {
			t.Error("daily grants changed; left untouched", err)
			return
		}
		var charset, collation string
		if err := h.fixture.QueryRowContext(ctx, "SELECT DEFAULT_CHARACTER_SET_NAME,DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", h.name).Scan(&charset, &collation); err != nil || charset != "utf8mb4" || collation != "utf8mb4_general_ci" {
			t.Error("daily schema defaults changed; left untouched", err)
			return
		}
		rows, err := h.fixture.QueryContext(ctx, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", h.name)
		if err != nil {
			t.Error(err)
			return
		}
		seen := map[string]bool{}
		for rows.Next() {
			var name, kind string
			if err := rows.Scan(&name, &kind); err != nil {
				rows.Close()
				t.Error(err)
				return
			}
			name = strings.ToLower(name)
			if kind != "BASE TABLE" || seen[name] || !albumHTTPNativeTable(name) && name != "wap_link" && name != "wap_vcount_everydate" {
				rows.Close()
				t.Error("unproved daily cleanup object; left untouched", name)
				return
			}
			seen[name] = true
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Error(err)
			return
		}
		for _, table := range append(slices.Clone(albumHTTPNativeTables), "wap_link") {
			if !seen[strings.ToLower(table)] {
				t.Error("daily prerequisite membership changed; left untouched", table)
				return
			}
		}
		for _, object := range []struct{ table, column string }{
			{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"}, {"information_schema.ROUTINES", "ROUTINE_SCHEMA"}, {"information_schema.EVENTS", "EVENT_SCHEMA"},
			{"information_schema.SCHEMA_PRIVILEGES", "TABLE_SCHEMA"}, {"information_schema.TABLE_PRIVILEGES", "TABLE_SCHEMA"}, {"information_schema.COLUMN_PRIVILEGES", "TABLE_SCHEMA"},
			{"mysql.db", "Db"}, {"mysql.tables_priv", "Db"}, {"mysql.columns_priv", "Db"}, {"mysql.procs_priv", "Db"},
		} {
			q := "SELECT COUNT(*) FROM " + object.table + " WHERE " + object.column + "=?"
			args := []any{h.name}
			if object.table == "mysql.db" {
				q += " OR " + object.column + "=?"
				args = append(args, strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(h.name))
			}
			var count int
			if err := h.fixture.QueryRowContext(ctx, q, args...).Scan(&count); err != nil || count != 0 {
				t.Error("unexpected daily metadata; left untouched", object.table, count, err)
				return
			}
		}
		if !seen["wap_vcount_everydate"] {
			t.Log("LINK_LIST_DAILY_ABSENT", h.name)
			return
		}
		var rejected *mysql.MySQLError
		if !attempted || expectedDDL == "" || errors.As(createErr, &rejected) {
			t.Error("daily CREATE ownership unproved; left untouched", createErr)
			return
		}
		var name, ddl string
		if err := h.fixture.QueryRowContext(ctx, "SHOW CREATE TABLE `"+h.name+"`.`wap_vcount_everydate`").Scan(&name, &ddl); err != nil || name != "wap_vcount_everydate" || albumHTTPNativeDDL(ddl) != expectedDDL {
			t.Error("daily full DDL changed; left untouched", err)
			return
		}
		if err := albumHTTPNativeVerify(ctx, h.fixture, h.name); err != nil {
			t.Error(err)
			return
		}
		if _, err := h.fixture.ExecContext(ctx, "DROP TABLE `"+h.name+"`.`wap_vcount_everydate`"); err != nil {
			t.Error(err)
			return
		}
		var present int
		if err := h.fixture.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='wap_vcount_everydate'", h.name).Scan(&present); err != nil || present != 0 {
			t.Error("daily DROP absence failed", present, err)
			return
		}
		t.Log("LINK_LIST_DAILY_DROPPED_ABSENT", h.name)
	})
	var present int
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='wap_vcount_everydate'", h.name).Scan(&present); err != nil || present != 0 {
		t.Fatal("daily not absent before intent", present, err)
	}
	var name, ddl string
	if err := h.fixture.QueryRowContext(h.ctx, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`wap_vcount_everydate`").Scan(&name, &ddl); err != nil || name != "wap_vcount_everydate" {
		t.Fatal("source daily DDL", err)
	}
	expectedDDL = albumHTTPNativeDDL(ddl)
	t.Log("LINK_LIST_DAILY_CREATE_INTENT", h.name, "source-before", before)
	attempted = true
	_, createErr = h.fixture.ExecContext(h.ctx, "CREATE TABLE `"+h.name+"`.`wap_vcount_everydate` LIKE `"+guestbookChainSource+"`.`wap_vcount_everydate`")
	if createErr != nil {
		t.Fatal("daily CREATE failed; registered cleanup resolves presence", createErr)
	}
	if err := h.fixture.QueryRowContext(h.ctx, "SHOW CREATE TABLE `"+h.name+"`.`wap_vcount_everydate`").Scan(&name, &ddl); err != nil || name != "wap_vcount_everydate" || albumHTTPNativeDDL(ddl) != expectedDDL {
		t.Fatal("daily full clone DDL differs", err)
	}
}

type linkListHTTPRuntime struct {
	*LegacySiteRuntime
	errors []string
}

func (r *linkListHTTPRuntime) ServeWAPLinkList(c *gin.Context) error {
	err := r.LegacySiteRuntime.ServeWAPLinkList(c)
	if err != nil {
		r.errors = append(r.errors, fmt.Sprintf("%T: %v", err, err))
	}
	return err
}

func TestIsolatedWAPLinkListNaturalHTTP(t *testing.T) {
	if os.Getenv("KELIN_LINK_LIST_HTTP_ISOLATED") != "1" {
		t.Skip("explicit owned Link List natural HTTP acceptance")
	}
	run := os.Getenv("KELIN_LINK_LIST_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-list-http-")
	if filepath.Dir(run) != `D:\kelin-go-runtime` || filepath.Clean(run) != run || !albumHTTPNativeOwned(albumHTTPNativePrefix+nonce) {
		t.Fatal("owned List evidence directory differs")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("evidence directory missing", err)
	}
	leaves := []string{"get-class-count-vo-render", "post-served-page2-vo-render", "get-empty-class-vo-render"}
	selected := os.Getenv("KELIN_LINK_LIST_HTTP_LEAF")
	if selected != "" && !slices.Contains(leaves, selected) {
		t.Fatal("unknown List HTTP leaf")
	}
	var policy *linkListHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_LIST_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		policy = &linkListHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}
		return policy
	})
	prepareLinkAddHTTPExtraTable(t, h)
	prepareLinkListHTTPDaily(t, h)
	class, _ := seedLinkAddHTTP(t, h)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		if _, err := h.fixture.ExecContext(h.ctx, q, args...); err != nil {
			t.Fatal("owned List fixture", err)
		}
	}
	var small, path, allow, password, need, sub string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COALESCE(c.smallimg,''),s.typepath,COALESCE(c.allowUser,''),COALESCE(c.password,''),COALESCE(c.needMoney,''),COALESCE(c.subMoney,'') FROM class c INNER JOIN systype s ON c.typeid=s.typeid WHERE c.userid=1000 AND c.classid=?", class).Scan(&small, &path, &allow, &password, &need, &sub); err != nil || path != "link/index.aspx" || allow != "" || password != "" || need != "" || sub != "" && sub != "0" {
		t.Fatal("natural free Link class prerequisites differ", class, path, allow, password, need, sub, err)
	}
	parts := strings.Split(small+"||||||", "|")
	parts[4], parts[6] = "class", ""
	exec("UPDATE class SET ismodel=2,smallimg=?,siteimg='NetImages/no.gif',introduce='',sitedowntip='' WHERE userid=1000 AND classid=?", strings.Join(parts, "|"), class)
	for i, year := range []int{2004, 2003, 2002, 2001} {
		top, good := 0, 0
		if i < 2 {
			top = 1
		}
		if i == 0 {
			good = 2
		} else if i == 1 {
			good = 1
		}
		exec("INSERT INTO wap_link (id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_good,book_top,book_click,book_date,ishidden,HangBiaoShi,last_time,smalltype,MakerID,redirectURL,book_img) VALUES (?,1000,?,?, 'author','pub','content',0,?,?,0,'2000-01-01 00:00:00',0,0,?,0,0,'','')", 8101+i, class, "HTTP-"+string(rune('A'+i)), good, top, fmt.Sprintf("%d-01-01 00:00:00", year))
	}
	exec("INSERT INTO sys_ad_show (id,siteid,systype,secondShowTop,secondShowDown,threeShowTop,threeShowDown,HangBiaoShi) VALUES (1,1000,'link','<div id=\"link-http-ad-top\">LIST-AD-TOP</div>','<div id=\"link-http-ad-down\">LIST-AD-DOWN</div>','','',0)")
	authority, err := licensing.OpenAuthority(filepath.Join(run, "owned-self-license.json"), "", true)
	if err != nil {
		t.Fatal("owned signing authority", err)
	}
	claims, code, err := authority.Issue(licensing.IssueInput{Domain: "127.0.0.1", SiteID: 1000, Version: "3", Features: []string{"lin"}, RequestID: nonce, Note: "owned List HTTP fixture"}, h.flow.Now())
	if err != nil {
		t.Fatal("owned signed license issuance", err)
	}
	if err := authority.Activate(code, "127.0.0.1", 1000, h.flow.Now()); err != nil {
		t.Fatal("owned signed license activation", err)
	}
	h.flow.SelfLicenses = authority
	h.runtime, err = NewLegacySiteRuntime(h.flow)
	if err != nil {
		t.Fatal(err)
	}
	observed := &linkListHTTPRuntime{LegacySiteRuntime: h.runtime}
	h.handler = Router(observed, PendingAuthenticator{}, h.flow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	classText := strconv.FormatInt(class, 10)
	var servedBody string
	if selected == leaves[1] {
		prior := os.Getenv("KELIN_LINK_LIST_HTTP_PRIOR_FORM")
		if prior == "" {
			t.Fatal("selected POST requires saved successful GET form; do not replay GET")
		}
		data, err := os.ReadFile(prior)
		if err != nil {
			t.Fatal(err)
		}
		servedBody = string(data)
	}
	sessionID := ""
	observations := map[string]any{"owned_database": h.name, "signed_claims": claims, "aspx_literal_tail": "native compiler boundary pending; not qualified by this Go HTTP run"}
	requests := 0
	for i, leaf := range leaves {
		if selected != "" && selected != leaf {
			continue
		}
		if !t.Run(leaf, func(t *testing.T) {
			method, query, form := "GET", url.Values{"action": {"class"}, "siteid": {"1000"}, "classid": {classText}, "page": {"1"}, "go": {"first"}, "sid": {"-2-0-0-0-320"}, "ver": {"2"}}, url.Values{}
			page, first := 1, 2
			if i == 1 {
				method, query, page, first = "POST", url.Values{}, 2, 4
				var matches int
				for _, node := range albumHTTPElements(albumHTTPDocument(t, servedBody), "form") {
					if favoritesHTTPNativeAttr(node, "name") != "f" {
						continue
					}
					matches++
					if favoritesHTTPNativeAttr(node, "action") != origin.String()+"link/book_list.aspx" || favoritesHTTPNativeAttr(node, "method") != "get" {
						t.Fatal("served original GET selector contract differs")
					}
					for _, input := range albumHTTPElements(node, "input") {
						if favoritesHTTPNativeAttr(input, "type") == "hidden" {
							form.Add(favoritesHTTPNativeAttr(input, "name"), favoritesHTTPNativeAttr(input, "value"))
						}
					}
				}
				if matches != 1 || form.Get("siteid") != "1000" || form.Get("classid") != classText {
					t.Fatal("served selector fields differ", matches, form)
				}
				var pager *url.URL
				for _, a := range albumHTTPElements(albumHTTPDocument(t, servedBody), "a") {
					u, err := url.Parse(favoritesHTTPNativeAttr(a, "href"))
					if err == nil && u.Path == "/link/book_list.aspx" && u.Query().Get("page") == "2" && u.Query().Get("getTotal") == "4" {
						pager = u
						break
					}
				}
				if pager == nil {
					t.Fatal("served page2/total4 link missing; do not invent pager values")
				}
				form.Set("action", pager.Query().Get("action"))
				form.Set("page", pager.Query().Get("page"))
				form.Set("getTotal", pager.Query().Get("getTotal"))
			} else if i == 2 {
				exec("DELETE FROM wap_link WHERE userid=1000 AND book_classid=?", class)
				page, first = 0, 0
			}
			wantSID := query.Get("sid")
			if method == "POST" {
				wantSID = form.Get("sid")
			}
			beforeRows, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{"SELECT * FROM wap_link", "SELECT * FROM class", "SELECT * FROM wap_vcount_everydate", "SELECT * FROM user", "SELECT * FROM fcount"})
			if err != nil {
				t.Fatal(err)
			}
			start, writeStart := policy.trace()
			u := origin.ResolveReference(&url.URL{Path: "/link/book_list.aspx", RawQuery: query.Encode()})
			r := httptest.NewRequest(method, u.String(), strings.NewReader(form.Encode()))
			r.RemoteAddr = "127.0.0.1:30000"
			r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
			if method == "POST" {
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
			}
			for _, cookie := range jar.Cookies(u) {
				r.AddCookie(cookie)
			}
			r = r.WithContext(context.WithValue(h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
			w := httptest.NewRecorder()
			h.handler.ServeHTTP(w, r)
			requests++
			jar.SetCookies(u, w.Result().Cookies())
			for name, value := range map[string]any{"body": w.Body.Bytes(), "headers.json": w.Result().Header} {
				data, ok := value.([]byte)
				if !ok {
					data, err = json.Marshal(value)
					if err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(run, leaf+"."+name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("LINK_LIST_HTTP %s %s status=%d bytes=%d", leaf, method, w.Code, w.Body.Len())
			checked, writes := policy.trace()
			checked, writes = checked[len(start):], writes[len(writeStart):]
			observations[leaf] = map[string]any{"method": method, "url": r.URL.String(), "form": form, "status": w.Code, "guard_checked_only": checked, "completed_exec_only": writes, "actual_http_errors": slices.Clone(observed.errors), "pool_in_use_after": h.db.Stats().InUse}
			save := func() {
				data, err := json.MarshalIndent(observations, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(run, "list-http-observed.json"), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			save()
			failures, _ := policy.snapshot()
			if w.Code != 200 || len(observed.errors) != 0 || len(failures) != 0 || w.Header().Get("Location") != "" || h.db.Stats().InUse != 0 {
				t.Fatal("natural List lifecycle/provider/render failed", w.Code, observed.errors, failures, h.db.Stats())
			}
			for _, cookie := range jar.Cookies(u) {
				if cookie.Name == ASPNETSessionCookieName {
					if sessionID != "" && cookie.Value != sessionID {
						t.Fatal("List Session identity changed")
					}
					sessionID = cookie.Value
				}
			}
			if sessionID == "" {
				t.Fatal("natural shared Session missing")
			}
			countAt, listAt, adAt := -1, -1, -1
			for j, q := range checked {
				if q == linkListHTTPCount && countAt < 0 {
					countAt = j
				}
				if q == linkListHTTPWindow(first) && listAt < 0 {
					listAt = j
				}
				if q == linkListHTTPAd && adAt < 0 {
					adAt = j
				}
			}
			if listAt < 0 || adAt <= listAt || i != 1 && (countAt < 0 || countAt >= listAt) || i == 1 && countAt >= 0 {
				t.Fatal("Count/list/F-link-ad admission order differs", countAt, listAt, adAt, checked)
			}
			for _, write := range writes {
				if write != signinHTTPPruneOnline+"; affected=0" {
					t.Fatal("unexpected completed List write/Visit/charge", write)
				}
			}
			afterRows, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{"SELECT * FROM wap_link", "SELECT * FROM class", "SELECT * FROM wap_vcount_everydate", "SELECT * FROM user", "SELECT * FROM fcount"})
			if err != nil || beforeRows != afterRows {
				t.Fatal("List request mutated owned business rows", beforeRows, afterRows, err)
			}
			body := w.Body.String()
			for _, marker := range []string{"LIST-AD-TOP", "LIST-AD-DOWN", "<form name=\"f\"", "method=\"get\"", "<div class=\"mylink\">", "link/admin_WAPadd.aspx?action=go&amp;siteid=1000&amp;classid=" + classText + "&amp;page=" + strconv.Itoa(page)} {
				if !strings.Contains(body, marker) {
					t.Fatal("original final HTML marker absent", marker)
				}
			}
			if strings.Contains(body, "HTTP-C") || strings.Contains(body, "HTTP-D") {
				t.Fatal("original composite window changed")
			}
			doc := albumHTTPDocument(t, body)
			formCount := 0
			for _, node := range albumHTTPElements(doc, "form") {
				if favoritesHTTPNativeAttr(node, "name") != "f" {
					continue
				}
				formCount++
				var options []string
				for _, option := range albumHTTPElements(node, "option") {
					options = append(options, favoritesHTTPNativeAttr(option, "value"))
					for _, attr := range option.Attr {
						if attr.Key == "selected" {
							t.Fatal("class selector must not add selected")
						}
					}
				}
				if !slices.Equal(options, []string{"class", "hot", "new", "back", "smalltype", "good", "checking"}) {
					t.Fatal("original seven options/order differs", options)
				}
				hidden := url.Values{}
				for _, input := range albumHTTPElements(node, "input") {
					if favoritesHTTPNativeAttr(input, "type") == "hidden" {
						hidden.Add(favoritesHTTPNativeAttr(input, "name"), favoritesHTTPNativeAttr(input, "value"))
					}
				}
				if len(hidden) != 3 || hidden.Get("siteid") != "1000" || hidden.Get("classid") != classText || hidden.Get("sid") != wantSID {
					t.Fatal("original served hidden fields differ", hidden)
				}
			}
			if formCount != 1 {
				t.Fatal("original selector form membership differs", formCount)
			}
			rows := []string{}
			for _, a := range albumHTTPElements(doc, "a") {
				u, err := url.Parse(favoritesHTTPNativeAttr(a, "href"))
				if err != nil || u.Path != "/link/book_view.aspx" {
					continue
				}
				if u.Query().Get("action") != "class" || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != classText || u.Query().Get("lpage") != strconv.Itoa(page) || u.Query().Get("sid") != wantSID {
					t.Fatal("final row URL differs", u)
				}
				rows = append(rows, u.Query().Get("id")+":"+linkAddHTTPText(a))
			}
			if i == 2 {
				if len(rows) != 0 || !strings.Contains(body, "\u6682\u65e0\u8bb0\u5f55\uff01") {
					t.Fatal("natural zero-row Vo nil/render tip differs", rows)
				}
			} else {
				tops, goods, lineCount := 0, 0, 0
				for _, div := range albumHTTPElements(doc, "div") {
					line := favoritesHTTPNativeAttr(div, "class")
					if line != "line1" && line != "line2" {
						continue
					}
					lineCount++
					for _, img := range albumHTTPElements(div, "img") {
						switch favoritesHTTPNativeAttr(img, "src") {
						case origin.String() + "NetImages/ding.gif":
							tops++
						case origin.String() + "NetImages/jing.gif":
							goods++
						}
					}
				}
				if !slices.Equal(rows, []string{"8101:HTTP-A", "8102:HTTP-B"}) || tops != 2 || goods != 1 || lineCount != 2 {
					t.Fatal("actual Vo rows/top==1/good==1 differ", rows)
				}
				if !strings.Contains(body, "<div class=\"line1\">"+strconv.Itoa(2*(page-1)+1)+".") || !strings.Contains(body, "<div class=\"line2\">"+strconv.Itoa(2*(page-1)+2)+".") {
					t.Fatal("served original ordinal differs")
				}
			}
			if i == 0 {
				servedBody = body
			}
			observations[leaf] = map[string]any{"method": method, "url": r.URL.String(), "form": form, "status": w.Code, "rows": rows, "session": sessionID, "guard_checked_only": checked, "completed_exec_only": writes, "pool_in_use_after": h.db.Stats().InUse, "owned_rows_unchanged": beforeRows}
			save()
		}) {
			return
		}
	}
	wantRequests := 3
	if selected != "" {
		wantRequests = 1
	}
	if requests != wantRequests {
		t.Fatal("new List request membership differs", requests, wantRequests)
	}
	t.Logf("LINK_LIST_HTTP_COMPLETE requests=%d selected=%q class=%d source_writes=0 pool_in_use=%d", requests, selected, class, h.db.Stats().InUse)
}
