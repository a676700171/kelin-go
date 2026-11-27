package httpapp

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"kelin-go/internal/licensing"
)

const linkNumericHTTPChild = "`book_classid` IN (SELECT `classid` FROM `class` WHERE `childid`=CAST(? AS DECIMAL(38,0)) UNION SELECT CAST(? AS DECIMAL(38,0)))"

func linkNumericHTTPWhere(checking, good bool) string {
	hidden := "0"
	if checking {
		hidden = "1"
	}
	where := "`ishidden`=" + hidden + " AND `userid`=CAST(? AS DECIMAL(38,0)) AND " + linkNumericHTTPChild
	if good {
		where += " AND `book_good`=1"
	}
	return where
}

// Reuse only the closed fixture's common 26-column view literal, replacing
// exact reviewed predicate/order tokens. Never use the production planner.
func linkNumericHTTPWindow(field string, checking, good bool, last int) string {
	q := linkListHTTPWindow(2)
	q = strings.ReplaceAll(q, "`ishidden`=0 AND `userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0))", linkNumericHTTPWhere(checking, good))
	q = strings.ReplaceAll(q, "`book_top` DESC,`last_time` DESC,`HangBiaoShi` ASC", "`"+field+"` DESC,`HangBiaoShi` ASC")
	q = strings.ReplaceAll(q, "`book_top` DESC,`last_time` ASC,`HangBiaoShi` DESC", "`"+field+"` ASC,`HangBiaoShi` DESC")
	return strings.Replace(q, " AS `link_first` ORDER BY `"+field+"` ASC,`HangBiaoShi` DESC LIMIT 2", " AS `link_first` ORDER BY `"+field+"` ASC,`HangBiaoShi` DESC LIMIT "+strconv.Itoa(last), 1)
}

type linkNumericHTTPCase struct {
	name, action, field string
	checking, good      bool
	providedTotal       string
	last, total         int
	ids                 []string
}

var linkNumericHTTPCases = []linkNumericHTTPCase{
	{name: "hot-direct-child-no-lin-grant", action: "hot", field: "book_click", last: 2, total: 2, ids: []string{"8202", "8201"}},
	{name: "back-original-re-order", action: "back", field: "book_re", last: 2, total: 2, ids: []string{"8201", "8202"}},
	{name: "support-original-vote-order", action: "smalltype", field: "smalltype", last: 2, total: 2, ids: []string{"8202", "8201"}},
	{name: "good-only-one-exact-flag", action: "good", field: "id", good: true, last: 1, total: 1, ids: []string{"8202"}},
	{name: "checking-base-count-and-view-window", action: "checking", field: "id", checking: true, last: 1, total: 1, ids: []string{"8205"}},
	{name: "checking-caller-total-null-view", action: "checking", field: "id", checking: true, providedTotal: "2", last: 2, total: 2, ids: []string{"8206", "8205"}},
}

type linkNumericHTTPPolicy struct {
	*linkListHTTPPolicy
	mu       sync.Mutex
	admitted []string
}

func (g *linkNumericHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	extra := false
	for _, spec := range linkNumericHTTPCases {
		extra = extra || q == "SELECT COUNT(*) FROM `wap_link` WHERE "+linkNumericHTTPWhere(spec.checking, spec.good) || q == linkNumericHTTPWindow(spec.field, spec.checking, spec.good, spec.last)
	}
	var err error
	if extra {
		err = g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	} else if q == linkListHTTPCount || q == linkListHTTPWindow(0) || q == linkListHTTPWindow(2) || q == linkListHTTPWindow(4) {
		err = fmt.Errorf("class List command outside new numeric HTTP scope: %s", q)
		g.base.failed(err)
	} else {
		err = g.linkListHTTPPolicy.check(ctx, c, q)
	}
	if err == nil {
		g.mu.Lock()
		g.admitted = append(g.admitted, q)
		g.mu.Unlock()
	}
	return err
}

func (g *linkNumericHTTPPolicy) admissions() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.admitted)
}

func TestIsolatedWAPLinkNumericNaturalHTTP(t *testing.T) {
	if os.Getenv("KELIN_LINK_NUMERIC_HTTP_ISOLATED") != "1" {
		t.Skip("explicit new numeric Link natural HTTP")
	}
	run := os.Getenv("KELIN_LINK_NUMERIC_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-numeric-http-")
	if filepath.Dir(run) != `D:\kelin-go-runtime` || filepath.Clean(run) != run || !albumHTTPNativeOwned(albumHTTPNativePrefix+nonce) {
		t.Fatal("numeric evidence directory differs")
	}
	selected := os.Getenv("KELIN_LINK_NUMERIC_HTTP_LEAF")
	if selected != "" && !slices.ContainsFunc(linkNumericHTTPCases, func(c linkNumericHTTPCase) bool { return c.name == selected }) {
		t.Fatal("unknown numeric HTTP leaf")
	}
	var policy *linkNumericHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_NUMERIC_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		policy = &linkNumericHTTPPolicy{linkListHTTPPolicy: &linkListHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}}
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
			t.Fatal("owned numeric fixture", err)
		}
	}
	var count int
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM class WHERE classid IN (88001,88002)").Scan(&count); err != nil || count != 0 {
		t.Fatal("owned child IDs already present", err)
	}
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM class WHERE classid=? AND userid=1000", class).Scan(&count); err != nil || count != 1 {
		t.Fatal("owned class full-row source is ambiguous", count, err)
	}
	columns, err := h.fixture.QueryContext(h.ctx, "SELECT COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME='class' ORDER BY ORDINAL_POSITION", h.name)
	if err != nil {
		t.Fatal(err)
	}
	var names, projection []string
	var replaced []string
	for columns.Next() {
		var name string
		if err := columns.Scan(&name); err != nil || !regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`).MatchString(name) {
			columns.Close()
			t.Fatal("unproved clone column identifier", name, err)
		}
		names = append(names, "`"+name+"`")
		switch strings.ToLower(name) {
		case "classid", "childid", "userid":
			projection = append(projection, "?")
			replaced = append(replaced, strings.ToLower(name))
		default:
			projection = append(projection, "`"+name+"`")
		}
	}
	if err := columns.Err(); err != nil {
		columns.Close()
		t.Fatal(err)
	}
	if err := columns.Close(); err != nil || len(replaced) != 3 || len(names) == 0 {
		t.Fatal("full clone column shape", err)
	}
	for _, child := range []struct{ id, parent int64 }{{88001, class}, {88002, 88001}} {
		values := map[string]int64{"classid": child.id, "childid": child.parent, "userid": 2000}
		var args []any
		for _, name := range replaced {
			args = append(args, values[name])
		}
		args = append(args, class)
		exec("INSERT INTO class ("+strings.Join(names, ",")+") SELECT "+strings.Join(projection, ",")+" FROM class WHERE classid=? AND userid=1000", args...)
	}
	var small string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COALESCE(smallimg,'') FROM class WHERE classid=? AND userid=1000", class).Scan(&small); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(small+"||||||", "|")
	parts[6] = ""
	exec("UPDATE class SET smallimg=?,siteimg='NetImages/no.gif',introduce='',sitedowntip='' WHERE classid=? AND userid=1000", strings.Join(parts, "|"), class)
	exec("UPDATE user SET MaxPerpage_default=2 WHERE userid=1000")
	for _, row := range []struct {
		id, site, class, click, re, vote, good int64
		hidden                                 any
		title                                  string
	}{
		{8201, 1000, class, 10, 20, 1, 2, 0, "Num-Parent"},
		{8202, 1000, 88001, 30, 10, 5, 1, 0, "Num-Child"},
		{8203, 1000, 88002, 100, 100, 100, 1, 0, "Num-Grandchild"},
		{8204, 2000, class, 200, 200, 200, 1, 0, "Num-ForeignSite"},
		{8205, 1000, class, 50, 50, 50, 0, 1, "Num-Hidden"},
		{8206, 1000, class, 60, 60, 60, 0, nil, "Num-NullHidden"},
	} {
		exec("INSERT INTO wap_link (id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_good,book_top,book_click,book_date,ishidden,HangBiaoShi,last_time,smalltype,MakerID,redirectURL,book_img) VALUES (?,?,?,?, 'author','pub','content',?,?,0,?,'2000-01-01 00:00:00',?,0,'2000-01-01 00:00:00',?,0,'','')", row.id, row.site, row.class, row.title, row.re, row.good, row.click, row.hidden, row.vote)
	}
	exec("INSERT INTO sys_ad_show (id,siteid,systype,secondShowTop,secondShowDown,threeShowTop,threeShowDown,HangBiaoShi) VALUES (1,1000,'link','NUMERIC-AD-TOP','NUMERIC-AD-DOWN','','',0)")
	authority, err := licensing.OpenAuthority(filepath.Join(run, "owned-self-license.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	claims, code, err := authority.Issue(licensing.IssueInput{Domain: "127.0.0.1", SiteID: 1000, Version: "3", Features: []string{"website"}, RequestID: nonce, Note: "owned nonclass numeric HTTP; no lin grant"}, h.flow.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := authority.Activate(code, "127.0.0.1", 1000, h.flow.Now()); err != nil {
		t.Fatal(err)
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
	observations := map[string]any{"owned_database": h.name, "signed_claims_without_lin": claims, "class": class}
	session := ""
	requests := 0
	save := func(t *testing.T) {
		t.Helper()
		data, err := json.MarshalIndent(observations, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(run, "numeric-http-observed.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, spec := range linkNumericHTTPCases {
		if selected != "" && selected != spec.name {
			continue
		}
		if !t.Run(spec.name, func(t *testing.T) {
			beforeRows, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{"SELECT * FROM wap_link", "SELECT * FROM class", "SELECT * FROM user", "SELECT * FROM fcount", "SELECT * FROM wap_vcount_everydate"})
			if err != nil {
				t.Fatal(err)
			}
			query := url.Values{"siteid": {"1000"}, "classid": {classText}, "action": {spec.action}, "page": {"1"}, "sid": {"-2-0-0-0-320"}, "ver": {"2"}}
			if spec.providedTotal != "" {
				query.Set("getTotal", spec.providedTotal)
			}
			u := origin.ResolveReference(&url.URL{Path: "/link/book_list.aspx", RawQuery: query.Encode()})
			r := httptest.NewRequest("GET", u.String(), nil)
			r.RemoteAddr = "127.0.0.1:30000"
			r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
			for _, cookie := range jar.Cookies(u) {
				r.AddCookie(cookie)
			}
			r = r.WithContext(context.WithValue(h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
			traceStart := len(policy.admissions())
			_, oldWrites := policy.trace()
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
				if err := os.WriteFile(filepath.Join(run, spec.name+"."+name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("LINK_NUMERIC_HTTP %s GET status=%d bytes=%d", spec.name, w.Code, w.Body.Len())
			checked := policy.admissions()[traceStart:]
			_, writes := policy.trace()
			writes = writes[len(oldWrites):]
			observations[spec.name] = map[string]any{"status": w.Code, "url": r.URL.String(), "guard_admissions_only": checked, "completed_exec_only": writes, "actual_http_errors": observed.errors, "pool_in_use_after": h.db.Stats().InUse}
			save(t)
			failures, _ := policy.snapshot()
			if w.Code != 200 || len(observed.errors) != 0 || len(failures) != 0 || h.db.Stats().InUse != 0 {
				t.Fatal("natural nonclass chain failed", w.Code, observed.errors, failures)
			}
			for _, cookie := range jar.Cookies(u) {
				if cookie.Name == ASPNETSessionCookieName {
					if session != "" && cookie.Value != session {
						t.Fatal("numeric shared Session changed")
					}
					session = cookie.Value
				}
			}
			if session == "" {
				t.Fatal("natural Session absent")
			}
			countAt, listAt, adAt, countSession, countClass, dailyAt := -1, -1, -1, -1, -1, -1
			for j, q := range checked {
				if q == linkListHTTPSession && countSession < 0 {
					countSession = j
				}
				if q == "SHOW CREATE TABLE `class`" && countSession >= 0 && countAt < 0 {
					countClass = j
				}
				if q == "SHOW CREATE TABLE `wap_vcount_everydate`" && dailyAt < 0 {
					dailyAt = j
				}
				if q == "SELECT COUNT(*) FROM `wap_link` WHERE "+linkNumericHTTPWhere(spec.checking, spec.good) && countAt < 0 {
					countAt = j
				}
				if q == linkNumericHTTPWindow(spec.field, spec.checking, spec.good, spec.last) && listAt < 0 {
					listAt = j
				}
				if q == linkListHTTPAd && adAt < 0 {
					adAt = j
				}
			}
			if listAt < 0 || adAt <= listAt || spec.providedTotal != "" && countAt >= 0 || spec.providedTotal == "" && (countAt < 0 || countClass <= countSession || countClass >= countAt || countAt >= listAt || dailyAt <= countAt) {
				t.Fatal("Count base+class only/list full view/F-ad admission order differs", countSession, countClass, countAt, dailyAt, listAt, adAt)
			}
			for _, write := range writes {
				if write != signinHTTPPruneOnline+"; affected=0" {
					t.Fatal("unexpected completed numeric write", write)
				}
			}
			body := w.Body.String()
			var ids []string
			for _, a := range albumHTTPElements(albumHTTPDocument(t, body), "a") {
				u, err := url.Parse(favoritesHTTPNativeAttr(a, "href"))
				if err != nil || u.Path != "/link/book_view.aspx" {
					continue
				}
				id := u.Query().Get("id")
				wantClass := classText
				if id == "8202" {
					wantClass = "88001"
				}
				if u.Query().Get("action") != spec.action || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != wantClass || u.Query().Get("lpage") != "1" || u.Query().Get("sid") != query.Get("sid") {
					t.Fatal("actual nonclass row URL differs", u)
				}
				ids = append(ids, id)
			}
			if !slices.Equal(ids, spec.ids) || !strings.Contains(body, "NUMERIC-AD-TOP") || !strings.Contains(body, "NUMERIC-AD-DOWN") || !strings.Contains(body, "\u5171 "+strconv.Itoa(spec.total)+" \u6761") || !strings.Contains(body, "</html>") {
				t.Fatal("actual nonclass numeric/child/hidden/filter/window output differs", ids, spec.ids)
			}
			afterRows, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{"SELECT * FROM wap_link", "SELECT * FROM class", "SELECT * FROM user", "SELECT * FROM fcount", "SELECT * FROM wap_vcount_everydate"})
			if err != nil || afterRows != beforeRows {
				t.Fatal("numeric request mutated owned business rows", beforeRows, afterRows, err)
			}
			observations[spec.name] = map[string]any{"status": w.Code, "url": r.URL.String(), "ids": ids, "session": session, "guard_admissions_only": checked, "completed_exec_only": writes, "pool_in_use_after": h.db.Stats().InUse, "owned_rows_unchanged": beforeRows}
			save(t)
		}) {
			return
		}
	}
	want := len(linkNumericHTTPCases)
	if selected != "" {
		want = 1
	}
	if requests != want {
		t.Fatal("numeric request membership differs", requests, want)
	}
	t.Logf("LINK_NUMERIC_HTTP_COMPLETE requests=%d selected=%q source_writes=0 pool_in_use=%d", requests, selected, h.db.Stats().InUse)
}
