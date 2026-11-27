package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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
)

const linkAdvertiseHTTPInsert = "INSERT INTO `sys_ad_show` (`siteid`,`systype`,`secondShowTop`,`secondShowDown`,`threeShowTop`,`threeShowDown`,`HangBiaoShi`,`makerID`) VALUES (?,?,?,?,?,?,?,?)"
const linkAdvertiseHTTPUpdate = "UPDATE `sys_ad_show` SET `siteid`=?,`systype`=?,`secondShowTop`=?,`secondShowDown`=?,`threeShowTop`=?,`threeShowDown`=?,`HangBiaoShi`=?,`makerid`=? WHERE `id`=?"
const linkAdvertiseHTTPModel = "SELECT `id` AS `id`,`siteid` AS `siteid`,`systype` AS `systype`,`secondShowTop` AS `secondShowTop`,`secondShowDown` AS `secondShowDown`,`threeShowTop` AS `threeShowTop`,`threeShowDown` AS `threeShowDown`,`HangBiaoShi` AS `HangBiaoShi` FROM `sys_ad_show` WHERE `siteid`=?"

type linkAdvertiseHTTPAdmission struct {
	Query        string
	ConnectionID uint64
}

type linkAdvertiseHTTPPolicy struct {
	base     *albumHTTPNativeGuard
	mu       sync.Mutex
	admitted []linkAdvertiseHTTPAdmission
	writes   []linkAddHTTPWrite
}

func linkAdvertiseHTTPExtraCommand(q string) bool {
	switch q {
	case linkAdvertiseHTTPInsert, linkAdvertiseHTTPUpdate, linkAdvertiseHTTPModel,
		linkAddHTTPSession, "SHOW CREATE TABLE `sys_ad_show`", "SHOW GRANTS",
		"SELECT LAST_INSERT_ID()", "SELECT @@global.partial_revokes",
		"SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='sys_ad_show'",
		"SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='sys_ad_show' AND TABLE_TYPE='BASE TABLE'",
		"SET SESSION information_schema_stats_expiry=0", signinHTTPPruneOnline:
		return true
	}
	return false
}

func (g *linkAdvertiseHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	var err error
	if linkAdvertiseHTTPExtraCommand(q) {
		err = g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	} else if albumHTTPNativeWrites[q] || !albumHTTPNativeCommandAllowed(q) {
		err = fmt.Errorf("outside new owned Advertise allowance: %s", q)
		g.base.failed(err)
	} else {
		err = g.base.check(ctx, c, q)
	}
	if err != nil {
		return err
	}
	// Read only the currently held driver connection; do not acquire a pool lease.
	rows, err := homepageChargeRawRows(ctx, c, "SELECT CONNECTION_ID()")
	if err != nil || len(rows.Rows) != 1 || len(rows.Columns) != 1 || !rows.Rows[0][0].Valid {
		err = fmt.Errorf("Advertise admission connection witness: %v", err)
		g.base.failed(err)
		return err
	}
	id, err := strconv.ParseUint(rows.Rows[0][0].String, 10, 64)
	if err != nil || id == 0 {
		err = fmt.Errorf("Advertise admission invalid connection id: %v", err)
		g.base.failed(err)
		return err
	}
	g.mu.Lock()
	g.admitted = append(g.admitted, linkAdvertiseHTTPAdmission{Query: q, ConnectionID: id})
	g.mu.Unlock()
	return nil
}

func (g *linkAdvertiseHTTPPolicy) observe(_ context.Context, _ driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
	if errors.Is(err, driver.ErrSkip) {
		return
	}
	if err != nil {
		g.base.failed(err)
		return
	}
	if result == nil || q == "SET SESSION information_schema_stats_expiry=0" && len(args) == 0 {
		return
	}
	if q != linkAdvertiseHTTPInsert && q != linkAdvertiseHTTPUpdate && q != signinHTTPPruneOnline && !albumHTTPNativeSharedWrites[q] {
		g.base.failed(fmt.Errorf("unexpected completed Advertise write: %s", q))
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		g.base.failed(err)
		return
	}
	values := make([]any, len(args))
	for i, arg := range args {
		if b, ok := arg.Value.([]byte); ok {
			values[i] = string(b)
		} else {
			values[i] = arg.Value
		}
	}
	g.mu.Lock()
	g.writes = append(g.writes, linkAddHTTPWrite{Query: q, Args: values, Affected: n})
	g.mu.Unlock()
}

func (g *linkAdvertiseHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }
func (g *linkAdvertiseHTTPPolicy) trace() ([]linkAdvertiseHTTPAdmission, []linkAddHTTPWrite) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.admitted), slices.Clone(g.writes)
}

func TestIsolatedWAPLinkAdvertiseNaturalHTTP(t *testing.T) {
	if os.Getenv("KELIN_LINK_ADVERTISE_HTTP_ISOLATED") != "1" {
		t.Skip("explicit new owned Advertise natural HTTP acceptance")
	}
	run := os.Getenv("KELIN_LINK_ADVERTISE_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-advertise-natural-retry-")
	_, nonceErr := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || len(nonce) != 32 || nonceErr != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("missing owned Advertise nonce evidence directory")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("owned Advertise evidence directory absent", err)
	}
	var policy *linkAdvertiseHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_ADVERTISE_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		policy = &linkAdvertiseHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}
		return policy
	})
	// sys_ad_show is already in the closed twenty-table harness. No extra table.
	class, _ := seedLinkAddHTTP(t, h)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		if _, err := h.fixture.ExecContext(h.ctx, q, args...); err != nil {
			t.Fatal("owned Advertise fixture only", err)
		}
	}
	// Natural login/password alone establish Session and ADMPASS; no state seed.
	exec("UPDATE `user` SET managerlvl='01' WHERE userid=1000")
	exec("UPDATE fcount SET ftime=?", guestbookChainNow.Format("2006-01-02 15:04:05"))
	var initial int
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM sys_ad_show").Scan(&initial); err != nil || initial != 0 {
		t.Fatal("owned advertisement table not initially empty", initial, err)
	}
	exec("INSERT INTO sys_ad_show (id,siteid,systype,secondShowTop,secondShowDown,threeShowTop,threeShowDown,makerID,HangBiaoShi) VALUES (9000,2000,'link','foreign',NULL,'foreign-three','',NULL,NULL),(9001,1000,'album','other-type','',NULL,'other-down',777,8)")
	sentinels := "SELECT id,siteid,systype,secondShowTop,secondShowDown,threeShowTop,threeShowDown,makerID,HangBiaoShi FROM sys_ad_show WHERE id IN (9000,9001) ORDER BY id"
	before, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{sentinels})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		admitted, writes := policy.trace()
		b, err := json.Marshal(map[string]any{"guard_admissions": admitted, "completed_exec": writes})
		if err == nil {
			err = os.WriteFile(filepath.Join(run, "advertise-native-trace.json"), b, 0600)
		}
		if err != nil {
			t.Error(err)
		}
	})
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	requests, sessionID := 0, ""
	request := func(label, method, path string, values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		relative, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		u := origin.ResolveReference(relative)
		if u.Host != origin.Host || u.Scheme != origin.Scheme || u.User != nil {
			t.Fatal("outside owned Advertise origin", u)
		}
		r := httptest.NewRequest(method, u.String(), strings.NewReader(values.Encode()))
		r.RemoteAddr = "127.0.0.1:30000"
		r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
		if method == http.MethodPost {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		}
		for _, cookie := range jar.Cookies(u) {
			r.AddCookie(cookie)
		}
		r = r.WithContext(context.WithValue(h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
		_, beforeWrites := policy.trace()
		w := httptest.NewRecorder()
		h.handler.ServeHTTP(w, r)
		jar.SetCookies(u, w.Result().Cookies())
		current := ""
		for _, cookie := range jar.Cookies(u) {
			if cookie.Name == ASPNETSessionCookieName {
				current = cookie.Value
			}
		}
		if current == "" || sessionID != "" && current != sessionID {
			t.Fatal("natural Session changed or absent", label)
		}
		sessionID = current
		requests++
		b, err := json.Marshal(map[string]any{"method": method, "url": u.String(), "form": values, "request_headers": r.Header, "response_headers": w.Result().Header, "status": w.Code, "session": sessionID, "body_sha256": fmt.Sprintf("%x", sha256.Sum256(w.Body.Bytes()))})
		if err == nil {
			err = os.WriteFile(filepath.Join(run, label+".json"), b, 0600)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(run, label+".body"), w.Body.Bytes(), 0600)
		}
		if err != nil {
			t.Fatal(err)
		}
		failures, _ := policy.snapshot()
		if w.Code != 200 || len(failures) != 0 || strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "Operation failed.") {
			t.Fatalf("Advertise %s status=%d failures=%v body=%s", label, w.Code, failures, w.Body.String())
		}
		admitted, writes := policy.trace()
		if strings.EqualFold(u.Path, "/link/admin_WAPadvertise.aspx") {
			visits := 0
			for _, write := range writes[len(beforeWrites):] {
				if write.Query == linkViewHTTPVisit {
					visits++
					if len(write.Args) != 7 || write.Args[0] != "1000" || write.Args[2] != strconv.FormatInt(class, 10) || write.Args[3] != "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!" || write.Args[4] != "1000" || write.Args[5] != "1000" || write.Args[6] != "127.0.0.1" || write.Affected != 1 {
						t.Fatal("original Advertise password Visit differs", write)
					}
				}
			}
			if visits != 1 {
				t.Fatal("expected one original password Visit per Advertise request", label, visits)
			}
		}
		modelAdmissions, identityAdmissions, inserts, updates, flags := 0, 0, 0, 0, 0
		for _, admission := range admitted {
			if admission.Query == linkAdvertiseHTTPModel {
				modelAdmissions++
			}
			if admission.Query == "SELECT LAST_INSERT_ID()" {
				identityAdmissions++
			}
		}
		for _, write := range writes {
			switch write.Query {
			case linkAdvertiseHTTPInsert:
				inserts++
			case linkAdvertiseHTTPUpdate:
				updates++
			case linkViewHTTPFlag:
				if len(write.Args) == 4 && write.Args[0] == "ADMPASS," {
					flags++
				}
			}
		}
		wantModel, wantInsert, wantUpdate, wantFlag := 0, 0, 0, 0
		if requests >= 4 {
			// Query ErrSkip, Prepare and Stmt.Query are three guard admissions.
			wantModel, wantFlag = 3*(requests-3), 1
		}
		if requests >= 5 {
			wantInsert = 1
		}
		if requests == 6 {
			wantUpdate = 1
		}
		if modelAdmissions != wantModel || identityAdmissions != wantInsert || inserts != wantInsert || updates != wantUpdate || flags != wantFlag {
			t.Fatal("natural Advertise phase differs", label, modelAdmissions, identityAdmissions, inserts, updates, flags)
		}
		return w
	}
	t.Run("natural-manager01-password-served-textareas-add-then-update", func(t *testing.T) {
		entry := fmt.Sprintf("/link/admin_WAPadvertise.aspx?siteid=1000&classid=%d&page=3&sid=-2-0-1-0-320", class)
		login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320&backurl=" + url.QueryEscape(strings.TrimPrefix(entry, "/"))
		get := request("login-get", "GET", login, nil)
		form := linkAddHTTPServedForm(t, get.Body.String(), "/waplogin.aspx")
		if form.Values.Get("action") != "login" || !slices.Contains(form.Selects["savesid"], "1") {
			t.Fatal("original served login controls differ")
		}
		form.Values.Set("logname", "1000")
		form.Values.Set("logpass", "guestbook-http-fixture")
		form.Values.Set("savesid", "1")
		post := request("login-post", "POST", form.Action, form.Values)
		if !strings.Contains(post.Body.String(), "\u767b\u5f55\u6210\u529f") {
			t.Fatal("natural login did not succeed")
		}
		get = request("advertise-password-get", "GET", entry, nil)
		password := linkAddHTTPServedForm(t, get.Body.String(), "/link/admin_wapadvertise.aspx")
		password.Values.Set("needpassword", "guestbook-http-fixture")
		post = request("advertise-password-post", "POST", password.Action, password.Values)
		fields := []string{"secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown"}
		texts := []string{"ADS-TOP-TWO", "ADS-DOWN-TWO", "ADS-TOP-THREE", "ADS-DOWN-THREE"}
		served := func(body string, want []string) linkAddHTTPForm {
			t.Helper()
			form := linkAddHTTPServedForm(t, body, "/link/admin_WAPadvertise.aspx")
			if len(form.Values) != 9 || form.Values.Get("action") != "gomod" || form.Values.Get("classid") != strconv.FormatInt(class, 10) || form.Values.Get("siteid") != "1000" || form.Values.Get("page") != "3" || form.Values.Get("sid") == "" {
				t.Fatal("original advertisement hidden controls differ", form.Values)
			}
			for i, name := range fields {
				if len(form.Values[name]) != 1 || form.Values.Get(name) != want[i] {
					t.Fatal("actual served textarea differs", name, form.Values[name], want[i])
				}
			}
			return form
		}
		form = served(post.Body.String(), []string{"", "", "", ""})
		for i, name := range fields {
			form.Values.Set(name, texts[i])
		}
		post = request("advertise-add-post", "POST", form.Action, form.Values)
		if !strings.Contains(post.Body.String(), "<b>\u4fdd\u5b58\u6210\u529f\uff01</b>") {
			t.Fatal("original Add success missing")
		}
		var id int64
		row := func(want []string) {
			t.Helper()
			var gotID, site, maker, hang int64
			var typ, a, b, c, d string
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT id,siteid,systype,secondShowTop,secondShowDown,threeShowTop,threeShowDown,makerID,HangBiaoShi FROM sys_ad_show WHERE siteid=1000 AND systype='link'").Scan(&gotID, &site, &typ, &a, &b, &c, &d, &maker, &hang); err != nil || gotID <= 0 || gotID > math.MaxInt32 || site != 1000 || typ != "link" || maker != 1000 || hang != 0 || !slices.Equal([]string{a, b, c, d}, want) || id != 0 && gotID != id {
				t.Fatal("complete durable advertisement row differs", gotID, site, typ, maker, hang, err)
			}
			id = gotID
			var count int
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM sys_ad_show").Scan(&count); err != nil || count != 3 {
				t.Fatal("advertisement Add/Update row count differs", count, err)
			}
		}
		row(texts)
		form = served(post.Body.String(), texts)
		texts[0] = "ADS-UPDATED-TOP-TWO"
		form.Values.Set(fields[0], texts[0])
		post = request("advertise-update-post", "POST", form.Action, form.Values)
		// The original configured ToHtm filter replaces "update" in this input.
		texts[0] = "ADS-*D-TOP-TWO"
		if !strings.Contains(post.Body.String(), "<b>\u4fdd\u5b58\u6210\u529f\uff01</b>") {
			t.Fatal("original Update success missing")
		}
		served(post.Body.String(), texts)
		row(texts)
		after, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{sentinels})
		if err != nil || after != before {
			t.Fatal("foreign site/other systype/null sentinels changed", before, after, err)
		}
		admitted, writes := policy.trace()
		for _, write := range writes {
			var want []any
			switch write.Query {
			case linkAdvertiseHTTPInsert:
				want = []any{int64(1000), "link", "ADS-TOP-TWO", texts[1], texts[2], texts[3], int64(0), int64(1000)}
			case linkAdvertiseHTTPUpdate:
				want = []any{int64(1000), "link", texts[0], texts[1], texts[2], texts[3], int64(0), int64(1000), id}
			case linkViewHTTPFlag:
				if len(write.Args) == 4 && write.Args[0] == "ADMPASS," {
					want = []any{"ADMPASS,", "1000", "1000", "127.0.0.1"}
				}
			}
			if want != nil && (!slices.Equal(write.Args, want) || write.Affected != 1) {
				t.Fatal("original write arguments/affected differ", write, want)
			}
		}
		var insertConnection uint64
		for _, admission := range admitted {
			if admission.Query == linkAdvertiseHTTPInsert {
				if insertConnection != 0 && insertConnection != admission.ConnectionID {
					t.Fatal("INSERT changed held connection", admitted)
				}
				insertConnection = admission.ConnectionID
			}
			if admission.Query == "SELECT LAST_INSERT_ID()" && (insertConnection == 0 || admission.ConnectionID != insertConnection) {
				t.Fatal("identity did not use INSERT held connection", admitted)
			}
		}
		var flag string
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT SubMoneyFlag FROM fcount WHERE fuserid=1000 AND userid=1000 AND fip='127.0.0.1'").Scan(&flag); err != nil || flag != "ADMPASS," {
			t.Fatal("natural ADMPASS not durable", flag, err)
		}
		if requests != 6 || insertConnection == 0 || h.db.Stats().InUse != 0 {
			t.Fatal("natural advertisement chain not closed", requests, insertConnection, h.db.Stats())
		}
		t.Log("ADVERTISE_NATURAL_HTTP_WITNESS", h.name, "requests", requests, "id", id, "sentinels", after, "insert_connection", insertConnection)
	})
}
