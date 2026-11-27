package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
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
)

const linkReturnHTTPCounter = "UPDATE `wap_link` SET `book_re`=CAST(`book_re` AS DECIMAL(38,0))+1,`last_time`=TIMESTAMPADD(MICROSECOND,FLOOR((FLOOR((FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)*3+5)/10)*1000+150)/300)*1000,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s')) WHERE `id`=CAST(? AS DECIMAL(38,0))"
const linkReturnHTTPClass = "SELECT `classid`,`smallimg` FROM `class` WHERE `classid`=(SELECT `book_classid` FROM `wap_link` WHERE `id`=CAST(? AS DECIMAL(38,0)) LIMIT 1)"
const linkReturnHTTPSession = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet"
const linkReturnHTTPFlagRead = "SELECT `fip`,`SubMoneyFlag` FROM `fcount` WHERE `fuserid`=? AND `userid`=?"

func linkReturnHTTPWriteAllowed(q string) bool {
	return q == linkReturnHTTPCounter || q == signinHTTPPruneOnline || albumHTTPNativeSharedWrites[q] && (strings.HasPrefix(q, "UPDATE `fcount` SET `SubMoneyFlag`=") || strings.HasPrefix(q, "UPDATE `fcount` SET `userid`="))
}

type linkReturnHTTPPolicy struct {
	base   *albumHTTPNativeGuard
	mu     sync.Mutex
	writes []linkAddHTTPWrite
	events []linkReturnHTTPEvent
}

type linkReturnHTTPEvent struct{ Kind, Query string }

func (g *linkReturnHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	var err error
	if q == "" {
		err = g.base.check(ctx, c, q)
	} else if linkReturnHTTPWriteAllowed(q) || q == linkReturnHTTPClass || q == linkReturnHTTPSession || q == "SHOW CREATE TABLE `wap_link`" {
		err = g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	} else if albumHTTPNativeWrites[q] || albumHTTPNativeSharedWrites[q] || !albumHTTPNativeCommandAllowed(q) {
		err = fmt.Errorf("outside isolated Return HTTP allowance: %s", q)
		g.base.failed(err)
	} else {
		err = g.base.check(ctx, c, q)
	}
	if err == nil {
		g.mu.Lock()
		g.events = append(g.events, linkReturnHTTPEvent{Kind: "guard_checked", Query: q})
		g.mu.Unlock()
	}
	return err
}

func (g *linkReturnHTTPPolicy) observe(ctx context.Context, c driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
	g.base.observe(ctx, c, q, args, result, err)
	if err != nil || result == nil || !linkReturnHTTPWriteAllowed(q) {
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		g.base.failed(err)
		return
	}
	values := make([]any, len(args))
	for i, arg := range args {
		values[i] = arg.Value
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.writes = append(g.writes, linkAddHTTPWrite{Query: q, Args: values, Affected: n})
	g.events = append(g.events, linkReturnHTTPEvent{Kind: "exec_done", Query: q})
}

func (g *linkReturnHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }
func (g *linkReturnHTTPPolicy) ledger() []linkAddHTTPWrite {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.writes)
}

func (g *linkReturnHTTPPolicy) trace() []linkReturnHTTPEvent {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.events)
}

type linkReturnHTTPRuntime struct {
	*LegacySiteRuntime
	t      *testing.T
	policy *linkReturnHTTPPolicy
}

func (r linkReturnHTTPRuntime) ServeWAPLinkReturn(c *gin.Context) error {
	err := r.LegacySiteRuntime.ServeWAPLinkReturn(c)
	if err != nil {
		r.t.Logf("LINK_RETURN_SOURCE_ERROR %T: %v", err, err)
		r.policy.base.failed(fmt.Errorf("Return runtime propagated error: %w", err))
	}
	return err
}

type linkReturnHTTPBody struct {
	io.Reader
	first func()
	read  bool
}

func (r *linkReturnHTTPBody) Read(p []byte) (int, error) {
	if !r.read {
		r.read = true
		r.first()
	}
	return r.Reader.Read(p)
}

func TestIsolatedWAPLinkReturnHomepageHTTP(t *testing.T) {
	if os.Getenv("KELIN_LINK_RETURN_HTTP_ISOLATED") != "1" {
		t.Skip("explicit owned Return HTTP acceptance")
	}
	run := os.Getenv("KELIN_LINK_RETURN_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-return-http-")
	if filepath.Dir(run) != `D:\kelin-go-runtime` || filepath.Clean(run) != run || !albumHTTPNativeOwned(albumHTTPNativePrefix+nonce) {
		t.Fatal("Return evidence directory differs")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("Return evidence directory missing", err)
	}
	selected := os.Getenv("KELIN_LINK_RETURN_HTTP_LEAF")
	leaves := []string{"first-return-full-homepage", "repeat-flag-full-homepage", "post-query-id-before-form-full-homepage"}
	if selected != "" && !slices.Contains(leaves, selected) {
		t.Fatal("unknown Return HTTP leaf")
	}
	var policy *linkReturnHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_RETURN_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		policy = &linkReturnHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}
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
			t.Fatal("Return owned fixture", err)
		}
	}
	var small string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COALESCE(smallimg,'') FROM class WHERE classid=?", class).Scan(&small); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(small+"||||||", "|")
	parts[5] = "0"
	exec("UPDATE class SET smallimg=? WHERE classid=?", strings.Join(parts, "|"), class)
	exec("INSERT INTO wap_link (id,userid,book_classid,book_title,book_re,last_time) VALUES (7101,2000,?,'first',10,'2000-01-01 00:00:00'),(7102,1000,?,'repeat',20,'2000-01-01 00:00:00'),(7103,1000,?,'post',30,'2000-01-01 00:00:00'),(7199,3000,?,'sentinel',99,'2000-01-01 00:00:00')", class, class, class, class)
	h.handler = Router(linkReturnHTTPRuntime{LegacySiteRuntime: h.runtime, t: t, policy: policy}, PendingAuthenticator{}, h.flow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	requests := 0
	sessionID := ""
	observations := map[string]any{}
	for i, leaf := range leaves {
		if selected != "" && selected != leaf {
			continue
		}
		if !t.Run(leaf, func(t *testing.T) {
			id := int64(7101 + i)
			flag := "OLD,"
			wantCounter := int64(11 + i*10)
			if i == 1 {
				flag = "OLD,LINKBACK7102,"
				wantCounter = 20
			}
			exec("UPDATE fcount SET SubMoneyFlag=? WHERE fid=1", flag)
			start := len(policy.ledger())
			traceStart := len(policy.trace())
			method := http.MethodGet
			values := url.Values{}
			if i == 2 {
				method = http.MethodPost
				values = url.Values{"id": {"1000_7199"}, "siteid": {"1000"}, "classid": {"0"}, "sid": {"-2-0-1-0-320"}}
			}
			beforeRead := []linkAddHTTPWrite(nil)
			body := &linkReturnHTTPBody{Reader: strings.NewReader(values.Encode()), first: func() { beforeRead = policy.ledger()[start:] }}
			u := origin.ResolveReference(&url.URL{Path: "/link/gourl.aspx", RawQuery: "id=1000_" + strconv.FormatInt(id, 10)})
			r := httptest.NewRequest(method, u.String(), body)
			r.RemoteAddr = "127.0.0.1:30000"
			r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
			if method == http.MethodPost {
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
			t.Logf("LINK_RETURN_HTTP %s %s status=%d bytes=%d sha256=%x", leaf, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
			if err := os.WriteFile(filepath.Join(run, leaf+".body"), w.Body.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			headers, _ := json.Marshal(w.Result().Header)
			if err := os.WriteFile(filepath.Join(run, leaf+".headers.json"), headers, 0600); err != nil {
				t.Fatal(err)
			}
			failures, _ := policy.snapshot()
			if w.Code != 200 || len(failures) != 0 || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "Operation failed.") {
				t.Fatal("full Return request failed", w.Code, failures)
			}
			lower := strings.ToLower(w.Body.String())
			if !strings.Contains(lower, "<html") || !strings.Contains(lower, "<body") || !strings.Contains(lower, "</html>") || !strings.Contains(w.Body.String(), "siteid=1000") {
				t.Fatal("not a complete homepage HTML response")
			}
			cleared := false
			for _, cookie := range w.Result().Cookies() {
				if cookie.Name == "sid127" && cookie.Value == "" {
					cleared = true
				}
				if cookie.Name == ASPNETSessionCookieName {
					if sessionID != "" {
						t.Fatal("target reissued the shared Session cookie")
					}
					sessionID = cookie.Value
				}
			}
			if !cleared || sessionID == "" {
				t.Fatal("Return cookie clear/shared Session missing")
			}
			for _, cookie := range jar.Cookies(u) {
				if cookie.Name == ASPNETSessionCookieName && cookie.Value != sessionID {
					t.Fatal("Session identity changed")
				}
			}
			writes := policy.ledger()[start:]
			counter, flags, visits := 0, 0, 0
			for j, write := range writes {
				switch {
				case write.Query == linkReturnHTTPCounter:
					counter++
					if j != 0 || write.Affected != 1 || len(write.Args) != 1 || write.Args[0] != strconv.FormatInt(id, 10) {
						t.Fatal("Return counter input/order", write)
					}
				case strings.HasPrefix(write.Query, "UPDATE `fcount` SET `SubMoneyFlag`="):
					flags++
					if counter != 1 || write.Affected != 1 || len(write.Args) != 4 || write.Args[0] != flag+"LINKBACK"+strconv.FormatInt(id, 10)+"," || write.Args[1] != "1000" || write.Args[2] != "0" || write.Args[3] != "127.0.0.1" {
						t.Fatal("Return full old flag/site/user/IP order", write)
					}
				case strings.HasPrefix(write.Query, "UPDATE `fcount` SET `userid`="):
					visits++
					if len(write.Args) != 7 || write.Args[0] != "0" || write.Args[2] != "0" || write.Args[4] != "1000" || write.Args[5] != "0" || !strings.Contains(fmt.Sprint(write.Args[3]), "link/gourl.aspx?") || !strings.Contains(fmt.Sprint(write.Args[3]), "siteid=1000") {
						t.Fatal("homepage Visit transport/input", write)
					}
				}
			}
			wantWrites := 1
			if i == 1 {
				wantWrites = 0
			}
			if counter != wantWrites || flags != wantWrites || visits != 1 {
				t.Fatal("actual Return/Homepage writes differ", counter, flags, visits, writes)
			}
			trace := policy.trace()[traceStart:]
			counterDone, flagDone, flagCheck, classCheck, visitDone := -1, -1, -1, -1, -1
			for j, event := range trace {
				if event.Kind == "exec_done" && event.Query == linkReturnHTTPCounter {
					counterDone = j
				}
				if event.Kind == "exec_done" && strings.HasPrefix(event.Query, "UPDATE `fcount` SET `SubMoneyFlag`=") {
					flagDone = j
				}
				if event.Kind == "guard_checked" && event.Query == linkReturnHTTPFlagRead && flagCheck < 0 {
					flagCheck = j
				}
				if event.Kind == "guard_checked" && event.Query == linkReturnHTTPClass && classCheck < 0 {
					classCheck = j
				}
				if event.Kind == "exec_done" && strings.HasPrefix(event.Query, "UPDATE `fcount` SET `userid`=") {
					visitDone = j
				}
			}
			if flagCheck < 0 || classCheck < 0 || visitDone <= classCheck || wantWrites == 1 && (counterDone <= flagCheck || flagDone <= counterDone || classCheck <= flagDone) {
				t.Fatal("source Exec/class checked-query/target Visit order differs", trace)
			}
			if i == 2 && (!body.read || len(beforeRead) != 2 || beforeRead[0].Query != linkReturnHTTPCounter || !strings.HasPrefix(beforeRead[1].Query, "UPDATE `fcount` SET `SubMoneyFlag`=")) {
				t.Fatal("Form was consumed before actual source writes", body.read, beforeRead)
			}
			var saved int64
			var date string
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT book_re,last_time FROM wap_link WHERE id=?", id).Scan(&saved, &date); err != nil || saved != wantCounter {
				t.Fatal("Return counter not persisted", saved, wantCounter, err)
			}
			if i != 1 && date == "2000-01-01 00:00:00" {
				t.Fatal("Return clock not persisted")
			}
			var savedFlag string
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT SubMoneyFlag FROM fcount WHERE fid=1").Scan(&savedFlag); err != nil || !strings.Contains(savedFlag, "LINKBACK"+strconv.FormatInt(id, 10)+",") {
				t.Fatal("Return flag not persisted", savedFlag, err)
			}
			observations[leaf] = map[string]any{"method": method, "public_url": r.URL.String(), "session": sessionID, "counter": saved, "date": date, "flag": savedFlag, "writes": writes, "guard_checked_exec_trace": trace, "body_first_read_writes": beforeRead}
		}) {
			return
		}
	}
	var sentinel int64
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT book_re FROM wap_link WHERE id=7199").Scan(&sentinel); err != nil || sentinel != 99 {
		t.Fatal("Form id redirected Return write", sentinel, err)
	}
	wantRequests := 3
	if selected != "" {
		wantRequests = 1
	}
	if requests != wantRequests {
		t.Fatal("Return HTTP membership differs", requests, wantRequests)
	}
	data, err := json.MarshalIndent(observations, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "return-http-observed.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("RETURN_HTTP_COMPLETE requests=%d selected=%q", requests, selected)
}
