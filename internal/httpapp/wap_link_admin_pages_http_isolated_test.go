package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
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

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

const linkAdminPagesHTTPDelete = "DELETE FROM `wap_link` WHERE `id`=?"
const linkAdminPagesHTTPSingle = "UPDATE `class` SET `smallimg`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `classid`=CAST(? AS DECIMAL(38,0))"
const linkAdminPagesHTTPSession = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet"

var linkAdminPagesHTTPAll = linkAdminPagesHTTPAllSQL()

func linkAdminPagesHTTPAllSQL() string {
	key := "`typepath`"
	for _, unit := range "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz" {
		key = "REPLACE(" + key + ",'" + string(unit+0xfee0) + "','" + string(unit) + "')"
	}
	return "UPDATE `class` SET `smallimg`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `typeid`=(SELECT `typeid` FROM `systype` WHERE CASE WHEN `typepath` IS NOT NULL AND CHAR_LENGTH(`typepath`)<=1000 AND NOT REGEXP_LIKE(" + key + ",'[^a-zA-Z0-9._@ ?''/-]','c') THEN CAST(LOWER(RTRIM(" + key + ")) AS BINARY)=CAST('link/index.aspx' AS BINARY) ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_LINK_CLASS_CONFIG_ALL_PATH_PENDING:',COALESCE(`typepath`,'')),'$') AS SIGNED) END)"
}

type linkAdminPagesHTTPAdmission struct {
	Query        string
	ConnectionID uint64
}

type linkAdminPagesHTTPPolicy struct {
	base     *albumHTTPNativeGuard
	kind     string
	mu       sync.Mutex
	admitted []linkAdminPagesHTTPAdmission
	writes   []linkAddHTTPWrite
}

func (g *linkAdminPagesHTTPPolicy) mutation(q string) bool {
	return g.kind == "del00" && q == linkAdminPagesHTTPDelete || g.kind == "configall" && (q == linkAdminPagesHTTPSingle || q == linkAdminPagesHTTPAll)
}

func (g *linkAdminPagesHTTPPolicy) extra(q string) bool {
	if g.mutation(q) {
		return true
	}
	switch q {
	case linkAdminPagesHTTPSession, linkAddHTTPSession, "SHOW GRANTS", "SELECT @@global.partial_revokes", signinHTTPPruneOnline:
		return true
	}
	if g.kind == "del00" {
		return q == "SHOW CREATE TABLE `wap_link`" || q == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_link'"
	}
	return q == "SHOW CREATE TABLE `class`" || q == "SHOW CREATE TABLE `systype`" || q == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='class'"
}

func (g *linkAdminPagesHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	var err error
	if g.extra(q) {
		err = g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	} else if albumHTTPNativeWrites[q] || !albumHTTPNativeCommandAllowed(q) {
		err = fmt.Errorf("outside owned Link %s allowance: %s", g.kind, q)
		g.base.failed(err)
	} else {
		err = g.base.check(ctx, c, q)
	}
	if err != nil {
		return err
	}
	rows, err := homepageChargeRawRows(ctx, c, "SELECT CONNECTION_ID()")
	if err != nil || len(rows.Rows) != 1 || len(rows.Columns) != 1 || !rows.Rows[0][0].Valid {
		err = fmt.Errorf("Link admin held connection witness: %v", err)
		g.base.failed(err)
		return err
	}
	id, err := strconv.ParseUint(rows.Rows[0][0].String, 10, 64)
	if err != nil || id == 0 {
		err = fmt.Errorf("Link admin invalid connection witness: %v", err)
		g.base.failed(err)
		return err
	}
	g.mu.Lock()
	g.admitted = append(g.admitted, linkAdminPagesHTTPAdmission{Query: q, ConnectionID: id})
	g.mu.Unlock()
	return nil
}

func (g *linkAdminPagesHTTPPolicy) observe(_ context.Context, _ driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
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
	if !g.mutation(q) && q != signinHTTPPruneOnline && !albumHTTPNativeSharedWrites[q] {
		g.base.failed(fmt.Errorf("foreign completed Link admin write: %s", q))
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		g.base.failed(err)
		return
	}
	values := make([]any, len(args))
	for i, arg := range args {
		if bytes, ok := arg.Value.([]byte); ok {
			values[i] = string(bytes)
		} else {
			values[i] = arg.Value
		}
	}
	g.mu.Lock()
	g.writes = append(g.writes, linkAddHTTPWrite{Query: q, Args: values, Affected: n})
	g.mu.Unlock()
}

func (g *linkAdminPagesHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }
func (g *linkAdminPagesHTTPPolicy) trace() ([]linkAdminPagesHTTPAdmission, []linkAddHTTPWrite) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.admitted), slices.Clone(g.writes)
}

type linkAdminPagesHTTPObservedRuntime struct {
	*LegacySiteRuntime
	record func(error)
}

func (r linkAdminPagesHTTPObservedRuntime) ServeWAPLinkAdminDel00(c *gin.Context) error {
	err := r.LegacySiteRuntime.ServeWAPLinkAdminDel00(c)
	r.record(err)
	return err
}

func (r linkAdminPagesHTTPObservedRuntime) ServeWAPLinkClassConfigAll(c *gin.Context) error {
	err := r.LegacySiteRuntime.ServeWAPLinkClassConfigAll(c)
	r.record(err)
	return err
}

type linkAdminPagesHTTPCase struct {
	t                  *testing.T
	h                  *albumHTTPNativeHarness
	policy             *linkAdminPagesHTTPPolicy
	jar                http.CookieJar
	origin             *url.URL
	run, kind, session string
	requests           int
	lastError          string
}

func newLinkAdminPagesHTTPCase(t *testing.T, kind string) *linkAdminPagesHTTPCase {
	t.Helper()
	if os.Getenv("KELIN_LINK_ADMIN_PAGES_HTTP_ISOLATED") != "1" {
		t.Skip("explicit new owned Link admin pages natural HTTP acceptance")
	}
	run := os.Getenv("KELIN_LINK_ADMIN_PAGES_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-admin-pages-natural-")
	if kind == "configall" && strings.HasPrefix(filepath.Base(run), "layout-link-configall-natural-retry-") {
		nonce = strings.TrimPrefix(filepath.Base(run), "layout-link-configall-natural-retry-")
	}
	_, nonceErr := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || len(nonce) != 32 || nonceErr != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("missing owned Link admin evidence nonce")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("owned Link admin evidence directory absent", err)
	}
	c := &linkAdminPagesHTTPCase{t: t, run: run, kind: kind}
	c.h = newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_ADMIN_PAGES_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		c.policy = &linkAdminPagesHTTPPolicy{base: &albumHTTPNativeGuard{name: name}, kind: kind}
		return c.policy
	})
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c.jar = jar
	c.origin, _ = url.Parse("http://127.0.0.1:8080/")
	observed := linkAdminPagesHTTPObservedRuntime{LegacySiteRuntime: c.h.runtime, record: func(err error) {
		if err != nil {
			c.lastError = fmt.Sprintf("%T: %v", err, err)
			c.t.Log("LINK_ADMIN_PAGES_SOURCE_ERROR", kind, c.lastError)
		}
	}}
	c.h.handler = Router(observed, PendingAuthenticator{}, c.h.flow)
	t.Cleanup(func() {
		admitted, writes := c.policy.trace()
		failures, _ := c.policy.snapshot()
		b, err := json.Marshal(map[string]any{"kind": kind, "schema": c.h.name, "guard_admissions": admitted, "completed_exec": writes, "guard_failures": failures})
		if err == nil {
			err = os.WriteFile(filepath.Join(run, kind+"-native-trace.json"), b, 0600)
		}
		if err != nil {
			t.Error(err)
		}
	})
	return c
}

func (c *linkAdminPagesHTTPCase) exec(q string, args ...any) {
	c.t.Helper()
	if err := albumHTTPNativeVerify(c.h.ctx, c.h.fixture, c.h.name); err != nil {
		c.t.Fatal(err)
	}
	if _, err := c.h.fixture.ExecContext(c.h.ctx, q, args...); err != nil {
		c.t.Fatal("owned Link admin fixture only", err)
	}
}

func (c *linkAdminPagesHTTPCase) request(label, method, path string, values url.Values) *httptest.ResponseRecorder {
	c.t.Helper()
	relative, err := url.Parse(path)
	if err != nil {
		c.t.Fatal(err)
	}
	u := c.origin.ResolveReference(relative)
	if u.Scheme != c.origin.Scheme || u.Host != c.origin.Host || u.User != nil {
		c.t.Fatal("outside owned Link admin origin", u)
	}
	r := httptest.NewRequest(method, u.String(), strings.NewReader(values.Encode()))
	r.RemoteAddr = "127.0.0.1:30000"
	r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	}
	for _, cookie := range c.jar.Cookies(u) {
		r.AddCookie(cookie)
	}
	r = r.WithContext(context.WithValue(c.h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
	_, beforeWrites := c.policy.trace()
	c.lastError = ""
	w := httptest.NewRecorder()
	c.h.handler.ServeHTTP(w, r)
	c.jar.SetCookies(u, w.Result().Cookies())
	session := ""
	for _, cookie := range c.jar.Cookies(u) {
		if cookie.Name == ASPNETSessionCookieName {
			session = cookie.Value
		}
	}
	c.requests++
	b, err := json.Marshal(map[string]any{"method": method, "url": u.String(), "form": values, "request_headers": r.Header, "response_headers": w.Result().Header, "status": w.Code, "session": session, "source_error": c.lastError, "body_sha256": fmt.Sprintf("%x", sha256.Sum256(w.Body.Bytes()))})
	if err == nil {
		err = os.WriteFile(filepath.Join(c.run, c.kind+"-"+label+".json"), b, 0600)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(c.run, c.kind+"-"+label+".body"), w.Body.Bytes(), 0600)
	}
	if err != nil {
		c.t.Fatal(err)
	}
	if session == "" || c.session != "" && session != c.session {
		c.t.Fatal("natural Session missing or changed", label)
	}
	c.session = session
	failures, _ := c.policy.snapshot()
	if w.Code != 200 || len(failures) != 0 || c.lastError != "" || strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "Operation failed.") {
		c.t.Fatalf("Link %s %s status=%d source=%s guard=%v body=%s", c.kind, label, w.Code, c.lastError, failures, w.Body.String())
	}
	if strings.EqualFold(u.Path, "/link/admin_WAPdel00.aspx") || strings.EqualFold(u.Path, "/link/classconfigall.aspx") {
		class := u.Query().Get("classid")
		if values.Get("classid") != "" {
			class = values.Get("classid")
		}
		_, writes := c.policy.trace()
		visits := 0
		for _, write := range writes[len(beforeWrites):] {
			if write.Query == linkViewHTTPVisit {
				visits++
				if len(write.Args) != 7 || write.Args[0] != "1000" || write.Args[1] != "fixture1000" || write.Args[2] != class || write.Args[3] != "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!" || write.Args[4] != "1000" || write.Args[5] != "1000" || write.Args[6] != "127.0.0.1" || write.Affected != 1 {
					c.t.Fatal("original admin password Visit differs", write, class)
				}
			}
		}
		if visits != 1 {
			c.t.Fatal("expected one password Visit per admin request", label, visits)
		}
	}
	return w
}

func (c *linkAdminPagesHTTPCase) loginAndPassword(entry, passwordPath string) *httptest.ResponseRecorder {
	c.t.Helper()
	login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320&backurl=" + url.QueryEscape(strings.TrimPrefix(entry, "/"))
	get := c.request("login-get", "GET", login, nil)
	form := linkAddHTTPServedForm(c.t, get.Body.String(), "/waplogin.aspx")
	if form.Values.Get("action") != "login" || !slices.Contains(form.Selects["savesid"], "1") {
		c.t.Fatal("original served login controls differ")
	}
	form.Values.Set("logname", "1000")
	form.Values.Set("logpass", "guestbook-http-fixture")
	form.Values.Set("savesid", "1")
	post := c.request("login-post", "POST", form.Action, form.Values)
	if !strings.Contains(post.Body.String(), "\u767b\u5f55\u6210\u529f") {
		c.t.Fatal("natural login did not succeed")
	}
	get = c.request("password-get", "GET", entry, nil)
	password := linkAddHTTPServedForm(c.t, get.Body.String(), passwordPath)
	if _, ok := password.Values["needpassword"]; !ok {
		c.t.Fatal("original needpassword control absent")
	}
	// manager00 uses KL_CHECKCODE only when it is nonempty. The immutable
	// runtime profile has it empty, so both scenarios use the account password.
	code, err := c.h.flow.WAPSettings.GetAppString(legacy.TextFromString("KL_CHECKCODE"))
	if err != nil || code == nil || len(code) != 0 {
		c.t.Fatal("original empty KL_CHECKCODE prerequisite differs", err)
	}
	password.Values.Set("needpassword", "guestbook-http-fixture")
	return c.request("password-post", "POST", password.Action, password.Values)
}

func (c *linkAdminPagesHTTPCase) finish(requests int, queries []string, expected [][]linkAddHTTPWrite) {
	c.t.Helper()
	admitted, writes := c.policy.trace()
	mutations := 0
	for i, query := range queries {
		var got []linkAddHTTPWrite
		admissions := 0
		for _, admission := range admitted {
			if admission.Query == query {
				admissions++
				if admission.ConnectionID == 0 {
					c.t.Fatal("mutation has no held connection witness")
				}
			}
		}
		for _, write := range writes {
			if write.Query == query {
				got = append(got, write)
			}
		}
		if len(got) != len(expected[i]) || admissions != 3*len(got) {
			c.t.Fatal("guard admissions versus completed Exec differs", query, admissions, got)
		}
		mutations += len(got)
		for j, want := range expected[i] {
			if !slices.Equal(got[j].Args, want.Args) || got[j].Affected != want.Affected {
				c.t.Fatal("original admin exact args/affected differ", got[j], want)
			}
		}
	}
	flags, visits := 0, 0
	for _, write := range writes {
		if write.Query == linkViewHTTPFlag && len(write.Args) == 4 && write.Args[0] == "ADMPASS," {
			flags++
			if !slices.Equal(write.Args, []any{"ADMPASS,", "1000", "1000", "127.0.0.1"}) || write.Affected != 1 {
				c.t.Fatal("natural ADMPASS write differs", write)
			}
		}
		if write.Query == linkViewHTTPVisit && len(write.Args) == 7 && write.Args[3] == "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!" {
			visits++
		}
	}
	var flag string
	if err := c.h.fixture.QueryRowContext(c.h.ctx, "SELECT SubMoneyFlag FROM fcount WHERE fuserid=1000 AND userid=1000 AND fip='127.0.0.1'").Scan(&flag); err != nil || flag != "ADMPASS," || flags != 1 || visits != requests-2 || c.requests != requests || c.h.db.Stats().InUse != 0 {
		c.t.Fatal("natural admin Session/password/lease chain incomplete", flag, flags, visits, c.requests, err)
	}
	c.t.Log("LINK_ADMIN_PAGES_NATURAL_HTTP_WITNESS", c.kind, c.h.name, "requests", requests, "session", c.session, "password_visits", visits, "completed_mutations", mutations)
}

func TestIsolatedWAPLinkAdminDel00NaturalHTTP(t *testing.T) {
	c := newLinkAdminPagesHTTPCase(t, "del00")
	prepareLinkAddHTTPExtraTable(t, c.h)
	class, _ := seedLinkAddHTTP(t, c.h)
	c.exec("UPDATE `user` SET managerlvl='00' WHERE userid=1000")
	c.exec("UPDATE fcount SET ftime=?", guestbookChainNow.Format("2006-01-02 15:04:05"))
	c.exec("INSERT INTO wap_link (id,userid,book_classid,book_title,book_re,last_time) VALUES (9201,2000,?,'foreign target',10,'2000-01-01 00:00:00'),(9202,1000,?,'local sentinel',20,'2000-01-01 00:00:00'),(9203,3000,?,'foreign sentinel',30,'2000-01-01 00:00:00')", class, class, class)
	sentinelSQL := "SELECT * FROM wap_link WHERE id IN (9202,9203) ORDER BY id"
	before, err := albumHTTPNativeDigest(c.h.ctx, c.h.fixture, []string{sentinelSQL})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("natural-manager00-password-confirmation-id-only-foreign-and-zero", func(t *testing.T) {
		c.t = t
		entry := fmt.Sprintf("/link/admin_WAPdel00.aspx?siteid=1000&classid=%d&id=9201&tositeid=2000&page=3&sid=-2-0-1-0-320", class)
		post := c.loginAndPassword(entry, "/link/admin_wapdel00.aspx")
		var links []string
		for _, a := range albumHTTPElements(albumHTTPDocument(t, post.Body.String()), "a") {
			u, err := url.Parse(favoritesHTTPNativeAttr(a, "href"))
			if err == nil && u.Path == "/link/admin_WAPdel00.aspx" && u.Query().Get("action") == "godel" {
				if u.Scheme != "http" || u.Host != "127.0.0.1:8080" || u.Query().Get("id") != "9201" || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != strconv.FormatInt(class, 10) || u.Query().Get("tositeid") != "2000" || u.Query().Get("page") != "3" || u.Query().Get("sid") == "" {
					t.Fatal("original served godel link differs", u)
				}
				links = append(links, u.String())
			}
		}
		if len(links) != 1 {
			t.Fatal("expected one actual godel confirmation", links)
		}
		for _, label := range []string{"delete-get", "zero-get"} {
			get := c.request(label, "GET", links[0], nil)
			if !strings.Contains(get.Body.String(), "<b>\u522a\u9664\u6210\u529f\uff01</b>") {
				t.Fatal("original Delete00 success missing", label)
			}
			var target, total int
			if err := c.h.fixture.QueryRowContext(c.h.ctx, "SELECT COUNT(*) FROM wap_link WHERE id=9201").Scan(&target); err != nil || target != 0 {
				t.Fatal("id-only foreign-site target not absent", target, err)
			}
			if err := c.h.fixture.QueryRowContext(c.h.ctx, "SELECT COUNT(*) FROM wap_link").Scan(&total); err != nil || total != 2 {
				t.Fatal("Delete00 changed other rows", total, err)
			}
		}
		after, err := albumHTTPNativeDigest(c.h.ctx, c.h.fixture, []string{sentinelSQL})
		if err != nil || after != before {
			t.Fatal("local/foreign/null sentinels changed", before, after, err)
		}
		c.finish(6, []string{linkAdminPagesHTTPDelete}, [][]linkAddHTTPWrite{{
			{Args: []any{int64(9201)}, Affected: 1}, {Args: []any{int64(9201)}, Affected: 0},
		}})
		t.Log("LINK_DEL00_NATURAL_SENTINELS", after, "foreign_id", 9201, "request_site", 1000, "record_site", 2000)
	})
}

func linkAdminPagesHTTPConfigForm(t *testing.T, body string, class int64, want [8]string) linkAddHTTPForm {
	t.Helper()
	form := linkAddHTTPServedForm(t, body, "/link/classconfigall.aspx")
	if len(form.Values) != 16 || form.Values.Get("action") != "gomod" || form.Values.Get("classid") != strconv.FormatInt(class, 10) || form.Values.Get("siteid") != "1000" || form.Values.Get("page") != "3" || form.Values.Get("sid") == "" || form.Values.Get("chkall") != "no" {
		t.Fatal("original ClassConfigAll successful controls differ", form.Values)
	}
	for i, text := range want {
		name := "top" + strconv.Itoa(i)
		if len(form.Values[name]) != 1 || form.Values.Get(name) != text || i < 6 && len(form.Selects[name]) == 0 {
			t.Fatal("actual eight-slot control differs", name, form.Values[name], text)
		}
	}
	return form
}

func TestIsolatedWAPLinkClassConfigAllNaturalHTTP(t *testing.T) {
	c := newLinkAdminPagesHTTPCase(t, "configall")
	class, _ := seedLinkAddHTTP(t, c.h)
	c.exec("UPDATE `user` SET managerlvl='01' WHERE userid=1000")
	c.exec("UPDATE fcount SET ftime=?", guestbookChainNow.Format("2006-01-02 15:04:05"))
	var count, linkType int64
	if err := c.h.fixture.QueryRowContext(c.h.ctx, "SELECT COUNT(*),MIN(typeid) FROM systype WHERE typepath='link/index.aspx'").Scan(&count, &linkType); err != nil || count != 1 || linkType <= 0 || linkType > 1000000000 {
		t.Fatal("original unique unordered TOP1 fixture prerequisite differs", count, linkType, err)
	}
	second, foreign, other, otherType := class+1000000, class+1000001, class+1000002, linkType+1000000
	initial := [8]string{"1", "1", "1", "0", "", "0", "CFG-SECOND-BASE", "CFG-THIRD-BASE"}
	c.exec("DELETE FROM `class` WHERE classid<>?", class)
	c.exec("UPDATE `class` SET smallimg=? WHERE classid=?", strings.Join(initial[:], "|"), class)
	c.exec("INSERT INTO systype (typeid,typename,typepath,`type`,`rank`) VALUES (?,'Other','other/index.aspx',1,1)", otherType)
	c.exec("INSERT INTO `class` (classid,childid,userid,classname,typeid,smallimg,`rank`,total,HangBiaoShi) VALUES (?,0,1000,'CFG-LINK-TWO',?,?,2,0,0),(?,0,2000,'CFG-FOREIGN',?,'FOREIGN-NULL-SENTINEL',3,0,NULL),(?,0,1000,'CFG-OTHER',?,NULL,4,0,0)", second, linkType, strings.Join(initial[:], "|"), foreign, linkType, other, otherType)
	sentinelSQL := fmt.Sprintf("SELECT * FROM `class` WHERE classid IN (%d,%d) ORDER BY classid", foreign, other)
	before, err := albumHTTPNativeDigest(c.h.ctx, c.h.fixture, []string{sentinelSQL})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("natural-manager01-password-eight-slots-single-readback-and-all-sentinels", func(t *testing.T) {
		c.t = t
		entry := func(id int64) string {
			return fmt.Sprintf("/link/classconfigall.aspx?siteid=1000&classid=%d&page=3&sid=-2-0-1-0-320", id)
		}
		post := c.loginAndPassword(entry(class), "/link/classconfigall.aspx")
		form := linkAdminPagesHTTPConfigForm(t, post.Body.String(), class, initial)
		single := [8]string{"0", "0", "1", "1", "hot", "1", "CFG-SECOND-A", "CFG-THIRD-A"}
		all := [8]string{"1", "1", "0", "0", "new", "0", "CFG-SECOND-B", "CFG-THIRD-B"}
		set := func(values [8]string) {
			for i, value := range values {
				name := "top" + strconv.Itoa(i)
				if i < 6 && !slices.Contains(form.Selects[name], value) {
					t.Fatal("submitted value not in the actual served select", name, value)
				}
				form.Values.Set(name, value)
			}
		}
		row := func(id int64, want [8]string) {
			var text string
			if err := c.h.fixture.QueryRowContext(c.h.ctx, "SELECT smallimg FROM `class` WHERE classid=?", id).Scan(&text); err != nil || text != strings.Join(want[:], "|") {
				t.Fatal("durable eight-slot class row differs", id, text, err)
			}
		}
		success := func(w *httptest.ResponseRecorder) {
			if !strings.Contains(w.Body.String(), "<b>\u4fdd\u5b58\u6210\u529f\uff01</b>") {
				t.Fatal("original ClassConfigAll save success missing")
			}
		}
		set(single)
		post = c.request("single-post", "POST", form.Action, form.Values)
		success(post)
		row(class, single)
		row(second, initial)
		get := c.request("single-get", "GET", entry(class), nil)
		form = linkAdminPagesHTTPConfigForm(t, get.Body.String(), class, single)
		set(all)
		form.Values.Set("chkall", "yes")
		post = c.request("all-post", "POST", form.Action, form.Values)
		success(post)
		row(class, all)
		row(second, all)
		get = c.request("all-first-get", "GET", entry(class), nil)
		linkAdminPagesHTTPConfigForm(t, get.Body.String(), class, all)
		get = c.request("all-second-get", "GET", entry(second), nil)
		linkAdminPagesHTTPConfigForm(t, get.Body.String(), second, all)
		after, err := albumHTTPNativeDigest(c.h.ctx, c.h.fixture, []string{sentinelSQL})
		if err != nil || after != before {
			t.Fatal("foreign-site/non-link/null class sentinels changed", before, after, err)
		}
		var total int
		if err := c.h.fixture.QueryRowContext(c.h.ctx, "SELECT COUNT(*) FROM `class`").Scan(&total); err != nil || total != 4 {
			t.Fatal("ClassConfigAll inserted/deleted rows", total, err)
		}
		c.finish(9, []string{linkAdminPagesHTTPSingle, linkAdminPagesHTTPAll}, [][]linkAddHTTPWrite{
			{{Args: []any{strings.Join(single[:], "|"), "1000", strconv.FormatInt(class, 10)}, Affected: 1}},
			{{Args: []any{strings.Join(all[:], "|"), "1000"}, Affected: 2}},
		})
		t.Log("LINK_CONFIGALL_NATURAL_SENTINELS", after, "classes", class, second, "foreign", foreign, "other", other)
	})
}
