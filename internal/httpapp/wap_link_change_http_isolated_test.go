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

	"golang.org/x/net/html"
)

const linkChangeHTTPUpdate = "UPDATE `wap_link` SET `userid`=?,`book_classid`=?,`book_title`=?,`book_author`=?,`book_pub`=?,`book_content`=?,`book_re`=?,`book_click`=?,`book_date`=?,`book_good`=?,`book_top`=?,`ishidden`=?,`smalltype`=?,`makerid`=?,`HangBiaoShi`=? WHERE `id`=?"
const linkChangeHTTPWriteSession = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet"
const linkChangeHTTPClasses = "SELECT c.classid,c.classname,c.typeid,s.typename,s.typepath,c.`rank`,c.total FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid WHERE c.userid=? ORDER BY c.`rank` ASC"

type linkChangeHTTPPolicy struct {
	base     *albumHTTPNativeGuard
	mu       sync.Mutex
	admitted []string
	writes   []linkAddHTTPWrite
}

func linkChangeHTTPWriteAllowed(q string) bool {
	return q == linkChangeHTTPUpdate || q == signinHTTPPruneOnline || albumHTTPNativeSharedWrites[q]
}

func (g *linkChangeHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	extra := q == linkChangeHTTPUpdate || q == linkViewHTTPModel || q == linkListHTTPSession || q == linkChangeHTTPWriteSession || q == "SHOW CREATE TABLE `wap_link`" || q == "SELECT @@global.partial_revokes" || q == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_link'" || q == signinHTTPPruneOnline
	var err error
	if extra {
		err = g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	} else if albumHTTPNativeWrites[q] || !albumHTTPNativeCommandAllowed(q) {
		err = fmt.Errorf("outside new owned Change HTTP allowance: %s", q)
		g.base.failed(err)
	} else {
		err = g.base.check(ctx, c, q)
	}
	if err == nil {
		g.mu.Lock()
		g.admitted = append(g.admitted, q)
		g.mu.Unlock()
	}
	return err
}

func (g *linkChangeHTTPPolicy) observe(_ context.Context, _ driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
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
	// This metadata SET is not a business write and has no bound parameters.
	if q == "SET SESSION information_schema_stats_expiry=0" && len(args) == 0 {
		return
	}
	if !linkChangeHTTPWriteAllowed(q) {
		g.base.failed(fmt.Errorf("unexpected completed Change write: %s", q))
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
	defer g.mu.Unlock()
	g.writes = append(g.writes, linkAddHTTPWrite{Query: q, Args: values, Affected: n})
}

func (g *linkChangeHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }
func (g *linkChangeHTTPPolicy) trace() ([]string, []linkAddHTTPWrite) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.admitted), slices.Clone(g.writes)
}

// Unlike Add's absolute-only parser, this preserves repeated controls and
// resolves Change's relative action against the actual response URL.
func linkChangeHTTPServedForm(t *testing.T, body, responseURL, action, control string) linkAddHTTPForm {
	t.Helper()
	base, err := url.Parse(responseURL)
	if err != nil || base.Scheme != "http" || base.Host != "127.0.0.1:8080" {
		t.Fatal("invalid served Change response URL", responseURL, err)
	}
	var matched []*html.Node
	for _, form := range albumHTTPElements(albumHTTPDocument(t, body), "form") {
		if favoritesHTTPNativeAttr(form, "action") != action || !strings.EqualFold(favoritesHTTPNativeAttr(form, "method"), "post") {
			continue
		}
		for _, n := range albumHTTPElements(form, "input") {
			if favoritesHTTPNativeAttr(n, "name") == control {
				matched = append(matched, form)
				break
			}
		}
	}
	if len(matched) != 1 {
		t.Fatal("expected one original served Change/password form", action, control, len(matched))
	}
	relative, err := url.Parse(action)
	if err != nil {
		t.Fatal(err)
	}
	u := base.ResolveReference(relative)
	if u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil || !strings.EqualFold(u.Path, "/link/admin_WAPchange.aspx") {
		t.Fatal("served Change action outside owned origin", u)
	}
	out := linkAddHTTPForm{Action: u.String(), Values: url.Values{}, Selects: map[string][]string{}}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			name := favoritesHTTPNativeAttr(n, "name")
			if n.Data == "input" && name != "" {
				typ := strings.ToLower(favoritesHTTPNativeAttr(n, "type"))
				if typ != "submit" && typ != "button" {
					out.Values.Add(name, favoritesHTTPNativeAttr(n, "value"))
				}
			} else if n.Data == "select" && name != "" {
				options := albumHTTPElements(n, "option")
				if len(options) == 0 {
					t.Fatal("served Change select empty", name)
				}
				value := favoritesHTTPNativeAttr(options[0], "value")
				for _, option := range options {
					v := favoritesHTTPNativeAttr(option, "value")
					out.Selects[name] = append(out.Selects[name], v)
					for _, attr := range option.Attr {
						if attr.Key == "selected" {
							value = v
						}
					}
				}
				out.Values.Add(name, value)
				return
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(matched[0])
	return out
}

func TestIsolatedWAPLinkChangeNaturalHTTP(t *testing.T) {
	if os.Getenv("KELIN_LINK_CHANGE_HTTP_ISOLATED") != "1" {
		t.Skip("explicit new owned Change natural HTTP acceptance")
	}
	run := os.Getenv("KELIN_LINK_CHANGE_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-change-natural-retry-")
	_, nonceErr := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || len(nonce) != 32 || nonceErr != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("missing owned Change nonce evidence directory")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("owned Change evidence directory absent", err)
	}
	var policy *linkChangeHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_CHANGE_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		policy = &linkChangeHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}
		return policy
	})
	prepareLinkAddHTTPExtraTable(t, h)
	class, _ := seedLinkAddHTTP(t, h)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		if _, err := h.fixture.ExecContext(h.ctx, q, args...); err != nil {
			t.Fatal("owned Change fixture only", err)
		}
	}
	// No SID/Session/ADMPASS is seeded. Ordinary03 must submit its real password.
	exec("UPDATE `user` SET managerlvl='03' WHERE userid=1000")
	// A class-admin match returns before the inherited password operation.
	exec("UPDATE `class` SET adminusername='' WHERE userid=1000 AND classid=?", class)
	exec("UPDATE fcount SET ftime=?", guestbookChainNow.Format("2006-01-02 15:04:05"))
	const id int64 = 9310
	exec("INSERT INTO wap_link (id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,ishidden,last_time,smalltype,MakerID,HangBiaoShi,redirectURL,book_img,book_file) VALUES (?,1000,?,'CHANGE-TITLE','original author','http://fixture.invalid/path','CHANGE-CONTENT',5,7,'2000-01-01 00:00:00',1,2,1,'2000-01-01 00:00:00',3,777,4,'untouched redirect','untouched image','untouched file')", id, class+999)
	unchanged := "SELECT id,userid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,ishidden,last_time,smalltype,HangBiaoShi,redirectURL,book_img,book_file FROM wap_link WHERE id=9310"
	before, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{unchanged})
	if err != nil {
		t.Fatal(err)
	}
	classText := strconv.FormatInt(class, 10)
	expectedOptions := []string{classText}
	rows, err := h.fixture.QueryContext(h.ctx, "SELECT c.classid FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid WHERE c.userid=1000 AND s.typepath='link/index.aspx' ORDER BY c.`rank` ASC")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var option int64
		if err := rows.Scan(&option); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		expectedOptions = append(expectedOptions, strconv.FormatInt(option, 10))
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || len(expectedOptions) < 2 {
		t.Fatal("owned path/rank options prerequisite", expectedOptions, err)
	}
	t.Cleanup(func() {
		admitted, writes := policy.trace()
		b, err := json.Marshal(map[string]any{"admitted": admitted, "completed_writes": writes})
		if err == nil {
			err = os.WriteFile(filepath.Join(run, "change-native-trace.json"), b, 0600)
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
	requests := 0
	sessionID := ""
	request := func(label, method, path string, values url.Values) (*httptest.ResponseRecorder, string) {
		t.Helper()
		relative, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		u := origin.ResolveReference(relative)
		if u.Host != origin.Host || u.Scheme != origin.Scheme || u.User != nil {
			t.Fatal("outside owned Change origin", u)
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
		currentSession := ""
		for _, cookie := range jar.Cookies(u) {
			if cookie.Name == ASPNETSessionCookieName {
				currentSession = cookie.Value
			}
		}
		if currentSession == "" || sessionID != "" && currentSession != sessionID {
			t.Fatal("natural ASP.NET session changed or absent", label)
		}
		sessionID = currentSession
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
			t.Fatalf("Change %s status=%d failures=%v body=%s", label, w.Code, failures, w.Body.String())
		}
		if strings.EqualFold(u.Path, "/link/admin_WAPchange.aspx") {
			_, writes := policy.trace()
			visits := 0
			for _, write := range writes[len(beforeWrites):] {
				if write.Query == linkViewHTTPVisit {
					visits++
					if len(write.Args) != 7 || write.Args[0] != "1000" || write.Args[2] != strconv.FormatInt(class, 10) || write.Args[3] != "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!" || write.Args[4] != "1000" || write.Args[5] != "1000" || write.Args[6] != "127.0.0.1" || write.Affected != 1 {
						t.Fatal("original password Visit arguments differ", write)
					}
				}
			}
			if visits != 1 {
				t.Fatal("each Change request must reach exactly one password Visit", label, visits)
			}
		}
		admitted, writes := policy.trace()
		modelAdmissions, classAdmissions, updates, marks := 0, 0, 0, 0
		for _, q := range admitted {
			if q == linkViewHTTPModel {
				modelAdmissions++
			}
			if q == linkChangeHTTPClasses {
				classAdmissions++
			}
		}
		for _, write := range writes {
			if write.Query == linkChangeHTTPUpdate {
				updates++
			}
			if write.Query == linkViewHTTPFlag && len(write.Args) == 4 && write.Args[0] == "ADMPASS," {
				marks++
			}
		}
		// InterpolateParams=false: Query(ErrSkip), Prepare, then Stmt.Query
		// each acquire one guard admission. These are not SQL-execution counts.
		wantAdmissions, wantUpdates, wantMarks := 0, 0, 0
		if requests >= 4 {
			wantAdmissions, wantMarks = 3*(requests-3), 1
		}
		if requests == 5 {
			wantUpdates = 1
		}
		if modelAdmissions != wantAdmissions || classAdmissions != wantAdmissions || updates != wantUpdates || marks != wantMarks {
			t.Fatal("natural password/guard-admission/write phase differs", label, modelAdmissions, classAdmissions, updates, marks)
		}
		return w, u.String()
	}
	t.Run("natural-manager03-password-relative-form-whole-update", func(t *testing.T) {
		entry := fmt.Sprintf("/link/admin_WAPchange.aspx?siteid=1000&classid=%d&id=%d&page=3&sid=-2-0-1-0-320", class, id)
		login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320&backurl=" + url.QueryEscape(strings.TrimPrefix(entry, "/"))
		get, _ := request("login-get", "GET", login, nil)
		loginForm := linkAddHTTPServedForm(t, get.Body.String(), "/waplogin.aspx")
		if loginForm.Values.Get("action") != "login" || !slices.Contains(loginForm.Selects["savesid"], "1") {
			t.Fatal("served login contract differs")
		}
		loginForm.Values.Set("logname", "1000")
		loginForm.Values.Set("logpass", "guestbook-http-fixture")
		loginForm.Values.Set("savesid", "1")
		post, _ := request("login-post", "POST", loginForm.Action, loginForm.Values)
		if !strings.Contains(post.Body.String(), "\u767b\u5f55\u6210\u529f") {
			t.Fatal("natural login did not succeed")
		}
		get, responseURL := request("change-password-get", "GET", entry, nil)
		password := linkChangeHTTPServedForm(t, get.Body.String(), responseURL, "http://127.0.0.1:8080/link/admin_wapchange.aspx", "needpassword")
		password.Values.Set("needpassword", "guestbook-http-fixture")
		post, responseURL = request("change-password-post", "POST", password.Action, password.Values)
		served := linkChangeHTTPServedForm(t, post.Body.String(), responseURL, "admin_WAPchange.aspx", "id")
		if served.Values.Get("id") != "9310" || served.Values.Get("action") != "gomod" || served.Values.Get("page") != "3" || served.Values.Get("classid") != classText || !slices.Equal(served.Selects["toclassid"], expectedOptions) {
			t.Fatal("served original Change controls differ", served.Values, served.Selects)
		}
		served.Values.Set("toclassid", classText)
		post, _ = request("change-update-post", "POST", served.Action, served.Values)
		// SID selects Lang2; the original GetLang resource is Traditional Chinese.
		if !strings.Contains(post.Body.String(), "<b>\u8f49\u79fb\u6210\u529f\uff01</b>") {
			t.Fatal("original Change success not rendered")
		}
		var target, maker int64
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT book_classid,MakerID FROM wap_link WHERE id=?", id).Scan(&target, &maker); err != nil || target != class || maker != 1000 {
			t.Fatal("whole Update not durable", target, maker, err)
		}
		after, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{unchanged})
		if err != nil || after != before {
			t.Fatal("unmodified model17/tail fields changed", before, after, err)
		}
		_, writes := policy.trace()
		updates, flags := 0, 0
		for _, write := range writes {
			if write.Query == linkChangeHTTPUpdate {
				updates++
				want := []any{int64(1000), class, "CHANGE-TITLE", "original author", "http://fixture.invalid/path", "CHANGE-CONTENT", int64(5), int64(7), "2000-01-01 00:00:00", int64(1), int64(2), int64(1), int64(3), int64(1000), int64(4), id}
				if !slices.Equal(write.Args, want) || write.Affected != 1 {
					t.Fatal("original Update16 argument order differs", write)
				}
			}
			if write.Query == linkViewHTTPFlag && len(write.Args) == 4 && write.Args[0] == "ADMPASS," {
				flags++
				if !slices.Equal(write.Args, []any{"ADMPASS,", "1000", "1000", "127.0.0.1"}) || write.Affected != 1 {
					t.Fatal("native ADMPASS key/affected differs", write)
				}
			}
		}
		if updates != 1 || flags != 1 || requests != 5 || h.db.Stats().InUse != 0 {
			t.Fatal("natural Change chain not closed", updates, flags, requests, h.db.Stats())
		}
		var persistedFlag string
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT SubMoneyFlag FROM fcount WHERE fuserid=1000 AND userid=1000 AND fip='127.0.0.1'").Scan(&persistedFlag); err != nil || persistedFlag != "ADMPASS," {
			t.Fatal("natural ADMPASS not durable", persistedFlag, err)
		}
		t.Log("CHANGE_NATURAL_HTTP_WITNESS", h.name, "requests", requests, "updates", updates, "unchanged", after)
	})
}
