package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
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
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
)

var signinHTTPExtraTables = []string{"wap_qiandao", "wap_qiandao_config", "wap_qiandao_total"}

const signinHTTPReset = "UPDATE `wap_qiandao_total` SET `Total`=0,`LastSigninTime`=? WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
const signinHTTPDelete = "DELETE FROM `wap_qiandao` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `ID`=CAST(? AS DECIMAL(38,0))"

// The original classid=0 PageWap tail reaches this site-filtered DelOnline.
// Do not disable the lifecycle timer or broaden the old shared allowance.
const signinHTTPPruneOnline = "DELETE FROM `fcount` WHERE TIMESTAMPDIFF(MINUTE,DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:00'),TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=59999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00')))>? AND `fuserid`=?"

func signinHTTPInsert() string {
	cols := []string{"coin", "experience", "face", "SigninCap", "SigninFloor", "CoinIncrease", "ExperienceIncrease", "NewSigninTop", "StarSigninTop", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience", "ALLCoinIncrease", "Greetings", "Sitename", "siteid"}
	var names, values []string
	for _, c := range cols {
		names = append(names, "`"+c+"`")
		switch c {
		case "face", "CoinIncrease", "ExperienceIncrease", "Greetings", "Sitename":
			values = append(values, "?")
		default:
			values = append(values, "CAST(? AS DECIMAL(38,0))")
		}
	}
	return "INSERT INTO `wap_qiandao_config` (" + strings.Join(names, ",") + ") VALUES(" + strings.Join(values, ",") + ")"
}

func signinHTTPWrite(q string) bool {
	return q == signinHTTPInsert() || q == signinHTTPReset || q == signinHTTPDelete || q == signinHTTPPruneOnline
}

func signinHTTPNewRead(q string) bool {
	for _, table := range signinHTTPExtraTables {
		if q == "SHOW CREATE TABLE `"+table+"`" {
			return true
		}
	}
	tokens, ok := albumHTTPNativeTokens(q)
	if !ok || len(tokens) == 0 || tokens[0].text != "SELECT" {
		return false
	}
	var skeleton []string
	found := false
	for _, token := range tokens {
		v := token.text
		for _, table := range signinHTTPExtraTables {
			if (token.kind == 'w' || token.kind == 'q') && v == strings.ToUpper(table) {
				v, found = "USER", true
			}
		}
		if token.kind == 'q' {
			v = "`" + v + "`"
		}
		if token.kind == 's' {
			v = "''"
		}
		skeleton = append(skeleton, v)
	}
	// Reuse the finite structural SELECT policy, never its Album write policy.
	// Only default-database table tokens are admitted; qualified app SQL fails.
	return found && albumHTTPNativeReadAllowed(strings.Join(skeleton, " "))
}

type signinHTTPPolicy struct{ base *albumHTTPNativeGuard }

func (g *signinHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	if signinHTTPWrite(q) || signinHTTPNewRead(q) {
		return g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	}
	if albumHTTPNativeWrites[q] || !albumHTTPNativeCommandAllowed(q) {
		err := fmt.Errorf("outside isolated Signin command allowance: %s", q)
		g.base.failed(err)
		return err
	}
	return g.base.check(ctx, c, q)
}

func (g *signinHTTPPolicy) observe(ctx context.Context, c driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
	g.base.observe(ctx, c, q, args, result, err)
	if err != nil || result == nil || !signinHTTPWrite(q) {
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		g.base.failed(err)
		return
	}
	g.base.mu.Lock()
	defer g.base.mu.Unlock()
	g.base.writes = append(g.base.writes, fmt.Sprintf("%s; affected=%d", q, n))
}

func (g *signinHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }

func signinHTTPSourceWitness(ctx context.Context, c *sql.Conn) (string, error) {
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var queries []string
	for _, table := range signinHTTPExtraTables {
		queries = append(queries, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`"+table+"`", "SELECT * FROM `"+guestbookChainSource+"`.`"+table+"`")
	}
	queries = append(queries, "SELECT * FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='"+guestbookChainSource+"' AND EVENT_OBJECT_TABLE IN ('wap_qiandao','wap_qiandao_config','wap_qiandao_total')")
	digest, err := albumHTTPNativeDigest(ctx, tx, queries)
	if err != nil {
		return "", err
	}
	return digest, tx.Rollback()
}

func prepareSigninHTTPExtraTables(t *testing.T, h *albumHTTPNativeHarness) {
	t.Helper()
	if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
		t.Fatal(err)
	}
	before, err := signinHTTPSourceWitness(h.ctx, h.fixture)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("signin-extra-source-before", before)
	grants, err := albumHTTPNativeDigest(h.ctx, h.fixture, albumHTTPNativeGrantQueries())
	if err != nil {
		t.Fatal(err)
	}
	ddls := map[string]string{}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := albumHTTPNativeVerify(ctx, h.fixture, h.name); err != nil {
			t.Error(err)
			return
		}
		after, err := signinHTTPSourceWitness(ctx, h.fixture)
		if err != nil || before != after {
			t.Error("source Signin rows/DDL/NULL changed", before, after, err)
			return
		}
		t.Log("signin-extra-source-after-unchanged", after)
		currentGrants, err := albumHTTPNativeDigest(ctx, h.fixture, albumHTTPNativeGrantQueries())
		if err != nil || currentGrants != grants {
			t.Error("grants changed; leave extras untouched", err)
			return
		}
		for _, object := range []struct{ table, column string }{
			{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"}, {"information_schema.ROUTINES", "ROUTINE_SCHEMA"},
			{"information_schema.EVENTS", "EVENT_SCHEMA"}, {"information_schema.SCHEMA_PRIVILEGES", "TABLE_SCHEMA"},
			{"information_schema.TABLE_PRIVILEGES", "TABLE_SCHEMA"}, {"information_schema.COLUMN_PRIVILEGES", "TABLE_SCHEMA"},
			{"mysql.db", "Db"}, {"mysql.tables_priv", "Db"}, {"mysql.columns_priv", "Db"}, {"mysql.procs_priv", "Db"},
		} {
			var n int
			if err := h.fixture.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+object.table+" WHERE "+object.column+"=?", h.name).Scan(&n); err != nil || n != 0 {
				t.Error("unexpected owned metadata", object.table, n, err)
				return
			}
		}
		rows, err := h.fixture.QueryContext(ctx, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", h.name)
		if err != nil {
			t.Error(err)
			return
		}
		var extras []string
		count := 0
		for rows.Next() {
			var name, kind string
			if err := rows.Scan(&name, &kind); err != nil {
				rows.Close()
				t.Error(err)
				return
			}
			count++
			if kind != "BASE TABLE" {
				rows.Close()
				t.Error("unexpected owned view")
				return
			}
			if albumHTTPNativeTable(name) {
				continue
			}
			if ddls[name] == "" {
				rows.Close()
				t.Error("unproved extra table", name)
				return
			}
			extras = append(extras, name)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil || count != len(albumHTTPNativeTables)+len(ddls) || len(extras) != len(ddls) {
			t.Error("owned membership changed", err)
			return
		}
		for _, table := range extras {
			var name, ddl string
			if err := h.fixture.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table || albumHTTPNativeDDL(ddl) != ddls[table] {
				t.Error("owned Signin DDL changed", err)
				return
			}
		}
		for _, table := range extras {
			if err := albumHTTPNativeVerify(ctx, h.fixture, h.name); err != nil {
				t.Error(err)
				return
			}
			if _, err := h.fixture.ExecContext(ctx, "DROP TABLE `"+table+"`"); err != nil {
				t.Error(err)
				return
			}
		}
		t.Log("SIGNIN_EXTRAS_DROPPED", len(extras))
	})
	for _, table := range signinHTTPExtraTables {
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		var sourceName, sourceDDL string
		if err := h.fixture.QueryRowContext(h.ctx, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`"+table+"`").Scan(&sourceName, &sourceDDL); err != nil || sourceName != table {
			t.Fatal("source DDL", err)
		}
		if _, err := h.fixture.ExecContext(h.ctx, "CREATE TABLE `"+table+"` LIKE `"+guestbookChainSource+"`.`"+table+"`"); err != nil {
			t.Fatal("new isolated Signin clone", err)
		}
		// Intent is recorded before materialization: a failed read cannot grant
		// permission to delete an unknown table or hide an interrupted CREATE.
		ddls[table] = albumHTTPNativeDDL(sourceDDL)
		var got, ddl string
		if err := h.fixture.QueryRowContext(h.ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&got, &ddl); err != nil || got != table || albumHTTPNativeDDL(ddl) != ddls[table] {
			t.Fatal("clone differs", err)
		}
	}
}

func TestIsolatedSigninNaturalHTTP(t *testing.T) {
	if os.Getenv("KELIN_SIGNIN_HTTP_ISOLATED") != "1" {
		t.Skip("explicit isolated Signin HTTP acceptance")
	}
	run := os.Getenv("KELIN_SIGNIN_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-signin-natural-http-")
	_, nonceErr := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || len(nonce) != 32 || nonceErr != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("missing nonce evidence directory")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("evidence directory not present", err)
	}
	var inputNull *auth.WAPSigninRegexInputNullError
	if _, err := auth.WAPSigninImgUBB(nil); !errors.As(err, &inputNull) || inputNull.CLRType() != "System.ArgumentNullException" || inputNull.ParamName() != "input" {
		t.Fatal("Regex input null is not a null receiver", err)
	}
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_SIGNIN_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		return &signinHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}
	})
	prepareSigninHTTPExtraTables(t, h)
	seedAlbumAuthenticatedHTTP(t, h)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		if _, err := h.fixture.ExecContext(h.ctx, q, args...); err != nil {
			t.Fatal("isolated Signin fixture", err)
		}
	}
	// These records exist exclusively in the nonce database. Config is left
	// absent so the real HTTP prefix must INSERT and reload it itself.
	exec("INSERT INTO wap_qiandao (ID,userid,siteid,Content,`date`) VALUES (31,1001,1000,'[img]/Signin/face/1.gif[/img]first',?),(32,1002,1000,'second',?),(32,1002,2000,'other site',?)", guestbookChainNow, guestbookChainNow, guestbookChainNow)
	exec("INSERT INTO wap_qiandao_total (ID,userid,siteid,Total,LastSigninTime) VALUES (1,1001,1000,2,?),(2,1002,1000,1,?)", guestbookChainNow, guestbookChainNow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	requests := 0
	request := func(t *testing.T, label, method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		u := origin.ResolveReference(&url.URL{Path: "/"})
		relative, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		u = origin.ResolveReference(relative)
		if u.Host != origin.Host || u.Scheme != origin.Scheme {
			t.Fatal("outside owned origin")
		}
		r := httptest.NewRequest(method, u.String(), strings.NewReader(body))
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
		jar.SetCookies(u, w.Result().Cookies())
		requests++
		failures, _ := h.guard.snapshot()
		t.Logf("SIGNIN_HTTP %s %s status=%d bytes=%d sha256=%x", label, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
		if err := os.WriteFile(filepath.Join(run, label+".body"), w.Body.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		headers, err := json.Marshal(w.Result().Header)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(run, label+".headers.json"), headers, 0600); err != nil {
			t.Fatal(err)
		}
		if w.Code != want || len(failures) != 0 || strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "Operation failed.") {
			t.Fatalf("%s status=%d failures=%v body=%s", label, w.Code, failures, w.Body.String())
		}
		return w
	}
	entry := "/Signin/Signin.aspx?Action=Page&Mod=New&siteid=1000&sid=-2-0-1-0-320"
	t.Run("guest-new-real-prefix", func(t *testing.T) {
		w := request(t, "guest-new", "GET", entry, "", 200)
		if !strings.Contains(w.Body.String(), "fixture1001") || !strings.Contains(w.Body.String(), `<img src="/Signin/face/1.gif" alt="."/>`) || strings.Contains(w.Body.String(), "Mod2=del") {
			t.Fatal("original ordinary row differs", w.Body.String())
		}
		var n int
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM wap_qiandao_config WHERE siteid=1000").Scan(&n); err != nil || n != 1 {
			t.Fatal("prefix did not INSERT/reload", err)
		}
	})
	t.Run("natural-login-post-feng", func(t *testing.T) {
		login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320"
		request(t, "login-get", "GET", login, "", 200)
		form := url.Values{"action": {"login"}, "logname": {"1001"}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"Signin/Signin.aspx?Action=Page&Mod=FengYun&siteid=1000"}}
		w := request(t, "login-post", "POST", login, form.Encode(), 200)
		if !strings.Contains(w.Body.String(), "\u767b\u5f55\u6210\u529f") {
			t.Fatal("real Session login failed", w.Body.String())
		}
		w = request(t, "post-feng", "POST", "/sIgNiN/sIgNiN.AsPx?Action=Page&Mod=FengYun&siteid=1000&sid=-2-0-1-0-320&page=2", "page=1", 200)
		if !strings.Contains(w.Body.String(), "Top1.") || !strings.Contains(w.Body.String(), "fixture1001") {
			t.Fatal("real Feng/POST override missing", w.Body.String())
		}
	})
	t.Run("guest-delete-before-pagination", func(t *testing.T) {
		jar, _ = cookiejar.New(nil)
		w := request(t, "guest-delete", "GET", entry+"&Mod2=del&id=32", "", 200)
		if strings.Contains(w.Body.String(), "second") {
			t.Fatal("delete did not precede row producer")
		}
		var same, other int
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT SUM(siteid=1000),SUM(siteid=2000) FROM wap_qiandao WHERE ID=32").Scan(&same, &other); err != nil || same != 0 || other != 1 {
			t.Fatal("original site predicate differs", same, other, err)
		}
	})
	t.Run("daystar-failure-retains-written-header", func(t *testing.T) {
		exec("INSERT INTO wap_qiandao (ID,userid,siteid,Content,`date`) VALUES (1,9999,1000,'missing daystar',?)", guestbookChainNow)
		w := request(t, "late-daystar-error", "GET", "/Signin/Signin.aspx?Action=Page&Mod=FengYun&siteid=1000&sid=-2-0-1-0-320", "", 200)
		if !strings.Contains(w.Body.String(), "\u7b7e\u5230 - ") || strings.Contains(w.Body.String(), "Top1.") {
			t.Fatal("showTop/Duser/body order changed", w.Body.String())
		}
	})
	if requests != 6 {
		t.Fatal("unexpected HTTP count", requests)
	}
	_, writes := h.guard.snapshot()
	insert, deleted := 0, 0
	for _, w := range writes {
		if strings.HasPrefix(w, signinHTTPInsert()+";") {
			insert++
		}
		if strings.HasPrefix(w, signinHTTPDelete+";") {
			deleted++
		}
	}
	if insert != 1 || deleted != 1 {
		t.Fatal("original writes missing or duplicated", writes)
	}
	t.Log("SIGNIN_HTTP_WITNESS", h.name, "requests", requests, "default-insert", insert, "delete", deleted)
}
