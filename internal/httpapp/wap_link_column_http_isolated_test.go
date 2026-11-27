package httpapp

import (
	"context"
	"encoding/json"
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
	"testing"
)

func TestIsolatedWAPLinkReturnColumnIndexHTTP(t *testing.T) {
	if os.Getenv("KELIN_LINK_COLUMN_HTTP_ISOLATED") != "1" {
		t.Skip("explicit owned column-index HTTP acceptance")
	}
	run := os.Getenv("KELIN_LINK_COLUMN_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-column-http-")
	if filepath.Dir(run) != `D:\kelin-go-runtime` || filepath.Clean(run) != run || !albumHTTPNativeOwned(albumHTTPNativePrefix+nonce) {
		t.Fatal("column-index evidence directory differs")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("owned evidence directory missing", err)
	}
	leaves := []string{"first-column-index-redirect", "repeat-column-index-redirect", "post-column-index-redirect"}
	selected := os.Getenv("KELIN_LINK_COLUMN_HTTP_LEAF")
	if selected != "" && !slices.Contains(leaves, selected) {
		t.Fatal("unknown column HTTP leaf")
	}
	var policy *linkReturnHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_COLUMN_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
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
			t.Fatal("owned column fixture", err)
		}
	}
	var typePath, small, allow, password, need, sub string
	var hits int64
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT s.typepath,COALESCE(c.smallimg,''),COALESCE(c.allowUser,''),COALESCE(c.password,''),COALESCE(c.needMoney,''),COALESCE(c.subMoney,''),c.hits FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid WHERE c.userid=1000 AND c.classid=?", class).Scan(&typePath, &small, &allow, &password, &need, &sub, &hits); err != nil || class == 0 || typePath != "link/index.aspx" || allow != "" || password != "" || need != "" || sub != "" && sub != "0" {
		t.Fatal("original Link class/permission prerequisite differs", class, typePath, allow, password, need, sub, err)
	}
	var children, models, guests, siteRight int
	for _, query := range []struct {
		q    string
		args []any
		out  *int
	}{
		{"SELECT COUNT(*) FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid WHERE c.userid=1000 AND c.childid=?", []any{class}, &children},
		{"SELECT COUNT(*) FROM wap_pagemodel WHERE siteid=1000 AND ishidden=1 AND issystem=0", nil, &models},
		{"SELECT COUNT(*) FROM fcount WHERE fuserid=1000 AND userid=0 AND fip='127.0.0.1'", nil, &guests},
		{"SELECT SiteRight FROM `user` WHERE userid=1000", nil, &siteRight},
	} {
		if err := h.fixture.QueryRowContext(h.ctx, query.q, query.args...).Scan(query.out); err != nil {
			t.Fatal("owned column precondition", err)
		}
	}
	if children != 0 || models != 0 || guests != 1 || siteRight != 0 {
		t.Fatal("cannot naturally reach free leaf getPath", children, models, guests, siteRight)
	}
	parts := strings.Split(small+"||||||", "|")
	parts[5] = "1"
	exec("UPDATE class SET smallimg=? WHERE classid=?", strings.Join(parts, "|"), class)
	exec("INSERT INTO wap_link (id,userid,book_classid,book_title,book_re,last_time) VALUES (7201,2000,?,'column-first',10,'2000-01-01 00:00:00'),(7202,1000,?,'column-repeat',20,'2000-01-01 00:00:00'),(7203,1000,?,'column-post',30,'2000-01-01 00:00:00'),(7299,3000,?,'column-sentinel',99,'2000-01-01 00:00:00')", class, class, class, class)
	h.handler = Router(linkReturnHTTPRuntime{LegacySiteRuntime: h.runtime, t: t, policy: policy}, PendingAuthenticator{}, h.flow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	sessionID, requests := "", 0
	observations := map[string]any{}
	for i, leaf := range leaves {
		if selected != "" && selected != leaf {
			continue
		}
		if !t.Run(leaf, func(t *testing.T) {
			id := int64(7201 + i)
			flag, wantCounter, wantWrites := "COLUMN,", int64(11+i*10), 1
			if i == 1 {
				flag, wantCounter, wantWrites = "COLUMN,LINKBACK7202,", 20, 0
			}
			exec("UPDATE fcount SET SubMoneyFlag=? WHERE fid=1", flag)
			start, traceStart := len(policy.ledger()), len(policy.trace())
			method, form := "GET", url.Values{}
			if i == 2 {
				method = "POST"
				form = url.Values{"id": {"1000_7299"}, "siteid": {"1000"}, "classid": {strconv.FormatInt(class, 10)}, "sid": {"-2-0-1-0-320"}, "action": {"webAdmin00"}}
			}
			var firstReadWrites []linkAddHTTPWrite
			body := &linkReturnHTTPBody{Reader: strings.NewReader(form.Encode()), first: func() { firstReadWrites = policy.ledger()[start:] }}
			u := origin.ResolveReference(&url.URL{Path: "/link/gourl.aspx", RawQuery: "id=1000_" + strconv.FormatInt(id, 10)})
			r := httptest.NewRequest(method, u.String(), body)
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
			t.Logf("LINK_COLUMN_HTTP %s %s status=%d bytes=%d", leaf, method, w.Code, w.Body.Len())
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
			failures, _ := policy.snapshot()
			wantLocation := origin.String() + "link/book_list.aspx?go=first&action=class&siteid=1000&classid=" + strconv.FormatInt(class, 10) + "&sid="
			wantBody := "<html><head><title>Object moved</title></head><body>\r\n<h2>Object moved to <a href=\"" + strings.ReplaceAll(wantLocation, "&", "&amp;") + "\">here</a>.</h2>\r\n</body></html>\r\n"
			if w.Code != 302 || w.Header().Get("Location") != wantLocation || w.Body.String() != wantBody || len(failures) != 0 {
				t.Fatal("full column Return/getPath/index terminal differs", w.Code, w.Header(), failures)
			}
			cleared := false
			for _, cookie := range w.Result().Cookies() {
				if cookie.Name == "sid127" && cookie.Value == "" {
					cleared = true
				}
				if cookie.Name == ASPNETSessionCookieName {
					if sessionID != "" {
						t.Fatal("nested target reissued Session")
					}
					sessionID = cookie.Value
				}
			}
			if !cleared || sessionID == "" {
				t.Fatal("source Cookie clear/shared Session absent")
			}
			for _, cookie := range jar.Cookies(u) {
				if cookie.Name == ASPNETSessionCookieName && cookie.Value != sessionID {
					t.Fatal("Session identity changed")
				}
			}
			writes, trace := policy.ledger()[start:], policy.trace()[traceStart:]
			counters, flags, visits := 0, 0, 0
			for j, write := range writes {
				switch {
				case write.Query == linkReturnHTTPCounter:
					counters++
					if j != 0 || write.Affected != 1 || !slices.Equal(write.Args, []any{strconv.FormatInt(id, 10)}) {
						t.Fatal("source counter id/order", write)
					}
				case strings.HasPrefix(write.Query, "UPDATE `fcount` SET `SubMoneyFlag`="):
					flags++
					if counters != 1 || write.Affected != 1 || len(write.Args) != 4 || write.Args[0] != flag+"LINKBACK"+strconv.FormatInt(id, 10)+"," {
						t.Fatal("source flag/order", write)
					}
				case strings.HasPrefix(write.Query, "UPDATE `fcount` SET `userid`="):
					visits++
				case write.Query != signinHTTPPruneOnline:
					t.Fatal("unexpected completed business write", write)
				}
			}
			if counters != wantWrites || flags != wantWrites || visits != 0 {
				t.Fatal("Transfer continued source homepage Visit", counters, flags, visits, writes)
			}
			classChecked, childChecked := -1, -1
			for j, event := range trace {
				if event.Kind == "guard_checked" && event.Query == linkReturnHTTPClass && classChecked < 0 {
					classChecked = j
				}
				if event.Kind == "guard_checked" && strings.Contains(event.Query, " AS a WHERE a.userid=? AND a.childid=? ORDER BY a.`rank` ASC") {
					childChecked = j
				}
			}
			if classChecked < 0 || childChecked <= classChecked {
				t.Fatal("real class dataset/child DAL getPath prefix not reached", trace)
			}
			if i == 2 && (!body.read || len(firstReadWrites) != 2 || firstReadWrites[0].Query != linkReturnHTTPCounter || !strings.HasPrefix(firstReadWrites[1].Query, "UPDATE `fcount` SET `SubMoneyFlag`=")) {
				t.Fatal("source writes did not precede Form", body.read, firstReadWrites)
			}
			var count int64
			var savedFlag string
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT book_re FROM wap_link WHERE id=?", id).Scan(&count); err != nil || count != wantCounter {
				t.Fatal("counter not persisted", count, err)
			}
			wantFlag := flag
			if wantWrites == 1 {
				wantFlag += "LINKBACK" + strconv.FormatInt(id, 10) + ","
			}
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT SubMoneyFlag FROM fcount WHERE fid=1").Scan(&savedFlag); err != nil || savedFlag != wantFlag {
				t.Fatal("flag/CLASS charge changed", savedFlag, err)
			}
			observations[leaf] = map[string]any{"method": method, "public_url": r.URL.String(), "session": sessionID, "class": class, "location": wantLocation, "counter": count, "writes": writes, "guard_checked_exec_trace": trace, "first_form_read_writes": firstReadWrites}
		}) {
			return
		}
	}
	var finalHits, sentinel int64
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT hits FROM class WHERE classid=?", class).Scan(&finalHits); err != nil || finalHits != hits {
		t.Fatal("Go source Path_Info unexpectedly counted class hits", hits, finalHits, err)
	}
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT book_re FROM wap_link WHERE id=7299").Scan(&sentinel); err != nil || sentinel != 99 {
		t.Fatal("Form id changed source counter", sentinel, err)
	}
	wantRequests := 3
	if selected != "" {
		wantRequests = 1
	}
	if requests != wantRequests {
		t.Fatal("column HTTP membership differs", requests, wantRequests)
	}
	data, err := json.MarshalIndent(observations, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "column-http-observed.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("LINK_COLUMN_HTTP_COMPLETE requests=%d selected=%q class=%d child_rows=0 active_models=0", requests, selected, class)
	// Source Path_Info is still the public gourl path in this Go transport.
	// Native hosted Transfer URL properties and original class-hit behavior
	// are separate pending evidence, not inferred from this zero-hit fixture.
}
