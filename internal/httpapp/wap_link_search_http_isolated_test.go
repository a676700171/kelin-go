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
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

type linkSearchHTTPCase struct {
	name, kind, key string
	total           int
	ids             []string
}

var linkSearchHTTPCases = []linkSearchHTTPCase{
	{name: "entry-original-served-get-form", kind: "entry"},
	{name: "title-literal-percent-before-top", kind: "title", key: "%", total: 3, ids: []string{"9103", "9102"}},
	{name: "served-pager-reescapes-with-stale-total", kind: "pager", total: 3},
	{name: "author-ci-narrow-count", kind: "author", key: "WRITER", total: 2, ids: []string{"9102", "9101"}},
	{name: "days-zero-includes-future-days", kind: "days", key: "0", total: 3, ids: []string{"9109", "9108"}},
	{name: "days-one-uses-calendar-day", kind: "days", key: "1", total: 4, ids: []string{"9109", "9108"}},
	{name: "days-nonnumeric-normalizes-after-title", kind: "days", key: "notnumeric", total: 3, ids: []string{"9109", "9108"}},
}

func linkSearchHTTPDaysProjection() string {
	clock := "TIMESTAMPADD(MICROSECOND,FLOOR((FLOOR((FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)*3+5)/10)*1000+150)/300)*1000,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s'))"
	return "DATEDIFF(" + clock + ",`book_date`) AS `_link_days`,DATE_FORMAT(" + clock + ",'%Y-%m-%d %H:%i:%s.%f') AS `_link_clock`"
}

func linkSearchHTTPCount(kind string) string {
	projection := "`book_title`"
	if kind == "author" {
		projection = "`book_author`"
	} else if kind == "days" {
		projection = "`book_date`," + linkSearchHTTPDaysProjection()
	}
	return "SELECT " + projection + " FROM `wap_link` WHERE " + linkNumericHTTPWhere(false, false)
}

// Extract the fixed common inner view literal, not any production query.
func linkSearchHTTPCandidates(days bool) string {
	q := linkListHTTPWindow(2)
	start := strings.Index(q, "SELECT `id`")
	end := strings.Index(q, " LIMIT 2) AS `link_first`")
	q = q[start:end]
	q = strings.ReplaceAll(q, "`ishidden`=0 AND `userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0))", linkNumericHTTPWhere(false, false))
	q = strings.ReplaceAll(q, "`book_top` DESC,`last_time` DESC,`HangBiaoShi` ASC", "`id` DESC,`HangBiaoShi` ASC")
	if days {
		q = strings.Replace(q, " FROM (SELECT a.`id`", ","+linkSearchHTTPDaysProjection()+" FROM (SELECT a.`id`", 1)
	}
	return q
}

type linkSearchHTTPPolicy struct {
	*linkListHTTPPolicy
	mu       sync.Mutex
	admitted []string
}

func (g *linkSearchHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	extra := q == linkSearchHTTPCount("title") || q == linkSearchHTTPCount("author") || q == linkSearchHTTPCount("days") || q == linkSearchHTTPCandidates(false) || q == linkSearchHTTPCandidates(true)
	var err error
	if extra {
		err = g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	} else if q == linkListHTTPCount || q == linkListHTTPWindow(0) || q == linkListHTTPWindow(2) || q == linkListHTTPWindow(4) {
		err = fmt.Errorf("closed class SQL outside new search HTTP scope: %s", q)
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

func (g *linkSearchHTTPPolicy) admissions() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.admitted)
}

type linkSearchHTTPRuntime struct{ *linkListHTTPRuntime }

func (r *linkSearchHTTPRuntime) ServeWAPLinkSearch(c *gin.Context) error {
	err := r.LegacySiteRuntime.ServeWAPLinkSearch(c)
	if err != nil {
		r.errors = append(r.errors, fmt.Sprintf("%T: %v", err, err))
	}
	return err
}

func linkSearchHTTPForm(t *testing.T, body string) url.Values {
	t.Helper()
	values := url.Values{}
	matches := 0
	for _, form := range albumHTTPElements(albumHTTPDocument(t, body), "form") {
		if favoritesHTTPNativeAttr(form, "id") != "form1" {
			continue
		}
		matches++
		if favoritesHTTPNativeAttr(form, "action") != "http://127.0.0.1:8080/link/book_list.aspx" || favoritesHTTPNativeAttr(form, "method") != "get" {
			t.Fatal("original Link Search form action/method differs")
		}
		for _, input := range albumHTTPElements(form, "input") {
			name := favoritesHTTPNativeAttr(input, "name")
			if name != "" {
				values.Add(name, favoritesHTTPNativeAttr(input, "value"))
			}
		}
		var options []string
		for _, selectNode := range albumHTTPElements(form, "select") {
			if favoritesHTTPNativeAttr(selectNode, "name") != "type" {
				t.Fatal("unexpected original Search select")
			}
			for _, option := range albumHTTPElements(selectNode, "option") {
				options = append(options, favoritesHTTPNativeAttr(option, "value"))
			}
		}
		if !slices.Equal(options, []string{"title", "author", "days"}) {
			t.Fatal("original three Search options differ", options)
		}
		values.Add("type", options[0])
	}
	if matches != 1 || len(values) != 6 || values.Get("action") != "search" || values.Get("key") != "" || values.Get("siteid") != "1000" || values.Get("sid") != "-2-0-0-0-320" {
		t.Fatal("original Search successful controls differ", matches, values)
	}
	return values
}

func TestIsolatedWAPLinkSearchNaturalHTTP(t *testing.T) {
	if os.Getenv("KELIN_LINK_SEARCH_HTTP_ISOLATED") != "1" {
		t.Skip("explicit new owned Link Search HTTP acceptance")
	}
	run := os.Getenv("KELIN_LINK_SEARCH_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-search-http-")
	if filepath.Dir(run) != `D:\kelin-go-runtime` || filepath.Clean(run) != run || !albumHTTPNativeOwned(albumHTTPNativePrefix+nonce) {
		t.Fatal("search evidence directory differs")
	}
	selected := os.Getenv("KELIN_LINK_SEARCH_HTTP_LEAF")
	if selected != "" && !slices.ContainsFunc(linkSearchHTTPCases, func(c linkSearchHTTPCase) bool { return c.name == selected }) {
		t.Fatal("unknown Search HTTP leaf")
	}
	var policy *linkSearchHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_SEARCH_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		policy = &linkSearchHTTPPolicy{linkListHTTPPolicy: &linkListHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}}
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
			t.Fatal("owned Search fixture", err)
		}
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
		id            int64
		title, author any
		date          string
	}{
		{9101, "Alpha%", "writer", "2000-01-01 00:00:00"},
		{9102, "Beta%", "WRITER", "2000-01-01 00:00:00"},
		{9103, "Gamma%", "someone", "2026-11-09 23:59:00"},
		{9104, "Noise", "noise", "2090-01-01 00:00:00"},
		{9105, nil, nil, "2090-01-01 00:00:00"},
		{9107, "Future-One", "future", "2026-11-10 00:00:00"},
		{9108, "Future-Two", "future", "2026-11-11 00:00:00"},
		{9109, "Future-Three", "future", "2026-11-12 00:00:00"},
	} {
		exec("INSERT INTO wap_link (id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_good,book_top,book_click,book_date,ishidden,HangBiaoShi,last_time,smalltype,MakerID,redirectURL,book_img) VALUES (?,1000,?,?,?,'pub','content',0,0,0,0,?,0,0,'2000-01-01 00:00:00',0,0,'','')", row.id, class, row.title, row.author, row.date)
	}
	exec("INSERT INTO sys_ad_show (id,siteid,systype,secondShowTop,secondShowDown,threeShowTop,threeShowDown,HangBiaoShi) VALUES (1,1000,'link','SEARCH-AD-TOP','SEARCH-AD-DOWN','','',0)")
	observed := &linkSearchHTTPRuntime{linkListHTTPRuntime: &linkListHTTPRuntime{LegacySiteRuntime: h.runtime}}
	h.handler = Router(observed, PendingAuthenticator{}, h.flow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	classText := strconv.FormatInt(class, 10)
	entryBody, titleBody := "", ""
	if selected != "" && selected != linkSearchHTTPCases[0].name {
		data, err := os.ReadFile(os.Getenv("KELIN_LINK_SEARCH_HTTP_PRIOR_ENTRY"))
		if err != nil {
			t.Fatal("saved successful entry required; no replay", err)
		}
		entryBody = string(data)
		if selected == linkSearchHTTPCases[2].name {
			data, err := os.ReadFile(os.Getenv("KELIN_LINK_SEARCH_HTTP_PRIOR_TITLE"))
			if err != nil {
				t.Fatal("saved successful title pager required; no replay", err)
			}
			titleBody = string(data)
		}
	}
	observations := map[string]any{"owned_database": h.name, "class": class, "scope": "new served Search/title/author/days only; no native wrapper/literal or complete SQL domain claim"}
	save := func(t *testing.T) {
		t.Helper()
		data, err := json.MarshalIndent(observations, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(run, "search-http-observed.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	session, preparedDays, requests := "", false, 0
	for _, spec := range linkSearchHTTPCases {
		if selected != "" && selected != spec.name {
			continue
		}
		if !t.Run(spec.name, func(t *testing.T) {
			path, query := "/link/Book_Search.aspx", url.Values{"siteid": {"1000"}, "classid": {classText}, "sid": {"-2-0-0-0-320"}, "ver": {"2"}}
			if spec.kind != "entry" {
				path, query = "/link/book_list.aspx", linkSearchHTTPForm(t, entryBody)
				if query.Get("classid") != classText {
					t.Fatal("served class control differs from fresh fixture")
				}
				query.Set("type", spec.kind)
				query.Set("key", spec.key)
			}
			if spec.kind == "pager" {
				var pager *url.URL
				for _, a := range albumHTTPElements(albumHTTPDocument(t, titleBody), "a") {
					u, err := url.Parse(favoritesHTTPNativeAttr(a, "href"))
					if err == nil && u.Path == "/link/book_list.aspx" && u.Query().Get("page") == "2" && u.Query().Get("getTotal") == "3" && u.Query().Get("key") == "[%]" {
						pager = u
						break
					}
				}
				if pager == nil {
					t.Fatal("actual escaped-key/stale-total pager missing")
				}
				query = pager.Query()
				if query.Get("type") != "title" || query.Get("action") != "search" || query.Get("siteid") != "1000" || query.Get("classid") != classText || query.Get("sid") != "-2-0-0-0-320" {
					t.Fatal("served Search pager controls differ", query)
				}
			}
			if spec.kind == "days" && !preparedDays {
				// Only the date column changes for the independent days fixtures.
				// It must be read for DATEDIFF; unlike LIKE it is not unrelated.
				exec("UPDATE wap_link SET book_date='2000-01-01 00:00:00' WHERE id=9104")
				exec("UPDATE wap_link SET book_date=NULL WHERE id=9105")
				preparedDays = true
			}
			before, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{"SELECT * FROM wap_link", "SELECT * FROM class", "SELECT * FROM user", "SELECT * FROM fcount", "SELECT * FROM wap_vcount_everydate"})
			if err != nil {
				t.Fatal(err)
			}
			u := origin.ResolveReference(&url.URL{Path: path, RawQuery: query.Encode()})
			r := httptest.NewRequest("GET", u.String(), nil)
			r.RemoteAddr = "127.0.0.1:30000"
			r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
			for _, cookie := range jar.Cookies(u) {
				r.AddCookie(cookie)
			}
			r = r.WithContext(context.WithValue(h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
			start := len(policy.admissions())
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
			t.Logf("LINK_SEARCH_HTTP %s GET status=%d bytes=%d", spec.name, w.Code, w.Body.Len())
			checked := policy.admissions()[start:]
			_, writes := policy.trace()
			writes = writes[len(oldWrites):]
			observations[spec.name] = map[string]any{"status": w.Code, "url": r.URL.String(), "guard_admissions_only": checked, "completed_exec_only": writes, "actual_http_errors": observed.errors, "pool_in_use_after": h.db.Stats().InUse}
			save(t)
			failures, _ := policy.snapshot()
			if w.Code != 200 || len(observed.errors) != 0 || len(failures) != 0 || h.db.Stats().InUse != 0 {
				t.Fatal("natural Search chain failed", w.Code, observed.errors, failures)
			}
			for _, cookie := range jar.Cookies(u) {
				if cookie.Name == ASPNETSessionCookieName {
					if session != "" && session != cookie.Value {
						t.Fatal("Search shared Session changed")
					}
					session = cookie.Value
				}
			}
			if session == "" {
				t.Fatal("natural Search Session absent")
			}
			for _, write := range writes {
				if write != signinHTTPPruneOnline+"; affected=0" {
					t.Fatal("unexpected completed Search write", write)
				}
			}
			countAt, listAt, adAt := -1, -1, -1
			// Guard callbacks are admissions, including repeated prepare/query
			// paths. Compare distinct commands, not alleged execution counts.
			allCounts, allLists := map[string]bool{}, map[string]bool{}
			for j, q := range checked {
				if q == linkSearchHTTPCount("title") || q == linkSearchHTTPCount("author") || q == linkSearchHTTPCount("days") {
					allCounts[q] = true
				}
				if q == linkSearchHTTPCandidates(false) || q == linkSearchHTTPCandidates(true) {
					allLists[q] = true
				}
				if q == linkSearchHTTPCount(spec.kind) && countAt < 0 {
					countAt = j
				}
				if q == linkSearchHTTPCandidates(spec.kind == "days") && listAt < 0 {
					listAt = j
				}
				if q == linkListHTTPAd && adAt < 0 {
					adAt = j
				}
			}
			body := w.Body.String()
			wantCounts, wantLists := 1, 1
			if spec.kind == "entry" {
				wantCounts, wantLists = 0, 0
			} else if spec.kind == "pager" {
				wantCounts = 0
			}
			if len(allCounts) != wantCounts || len(allLists) != wantLists {
				t.Fatal("Search distinct narrow Count/candidate admission membership differs", len(allCounts), len(allLists), wantCounts, wantLists)
			}
			if !strings.Contains(body, "<html") || !strings.Contains(body, "</html>") {
				t.Fatal("complete natural Search HTML absent")
			}
			if countAt >= 0 {
				for _, q := range checked[:countAt] {
					if strings.Contains(q, "SHOW CREATE TABLE `wap_vcount_everydate`") {
						t.Fatal("narrow Search Count must not prove daily view")
					}
				}
			}
			var ids []string
			for _, a := range albumHTTPElements(albumHTTPDocument(t, body), "a") {
				u, err := url.Parse(favoritesHTTPNativeAttr(a, "href"))
				if err == nil && u.Path == "/link/book_view.aspx" {
					if u.Query().Get("action") != "search" || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != classText || u.Query().Get("sid") != query.Get("sid") {
						t.Fatal("actual search row URL differs", u)
					}
					ids = append(ids, u.Query().Get("id"))
				}
			}
			if spec.kind == "entry" {
				values := linkSearchHTTPForm(t, body)
				if values.Get("classid") != classText || countAt >= 0 || listAt >= 0 || adAt >= 0 || len(ids) != 0 || !strings.Contains(body, "<div class=\"title\">") || strings.Contains(body, "btBox") {
					t.Fatal("original Search empty Page_Load/form-only flow differs")
				}
				entryBody = body
			} else {
				if !slices.Equal(ids, spec.ids) || listAt < 0 || adAt <= listAt || spec.kind == "pager" && countAt >= 0 || spec.kind != "pager" && (countAt < 0 || countAt >= listAt) || !strings.Contains(body, "SEARCH-AD-TOP") || !strings.Contains(body, "SEARCH-AD-DOWN") || !strings.Contains(body, "\u5171 "+strconv.Itoa(spec.total)+" \u6761") {
					t.Fatal("actual narrow Count/SQL80 filter/TOP/days output differs", ids, spec.ids, countAt, listAt, adAt)
				}
				if spec.kind == "pager" && !strings.Contains(body, "\u6682\u65e0\u8bb0\u5f55\uff01") {
					t.Fatal("reescaped pager should preserve stale total with empty Vo")
				}
				if spec.key == "notnumeric" {
					var title string
					for _, node := range albumHTTPElements(albumHTTPDocument(t, body), "title") {
						title += linkAddHTTPText(node)
					}
					if !strings.Contains(title, "notnumeric") {
						t.Fatal("days title must precede invalid-key normalization", title)
					}
					found := false
					for _, a := range albumHTTPElements(albumHTTPDocument(t, body), "a") {
						u, err := url.Parse(favoritesHTTPNativeAttr(a, "href"))
						found = found || err == nil && u.Path == "/link/book_list.aspx" && u.Query().Get("type") == "days" && u.Query().Get("key") == "0"
					}
					if !found {
						t.Fatal("served days pager must use normalized zero key")
					}
				}
				if spec.kind == "title" {
					titleBody = body
				}
			}
			after, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{"SELECT * FROM wap_link", "SELECT * FROM class", "SELECT * FROM user", "SELECT * FROM fcount", "SELECT * FROM wap_vcount_everydate"})
			if err != nil || before != after {
				t.Fatal("Search request mutated owned business rows", before, after, err)
			}
			observations[spec.name] = map[string]any{"status": w.Code, "url": r.URL.String(), "ids": ids, "session": session, "guard_admissions_only": checked, "completed_exec_only": writes, "pool_in_use_after": h.db.Stats().InUse, "owned_rows_unchanged": before}
			save(t)
		}) {
			return
		}
	}
	want := len(linkSearchHTTPCases)
	if selected != "" {
		want = 1
	}
	if requests != want {
		t.Fatal("new Search membership differs", requests, want)
	}
	t.Logf("LINK_SEARCH_HTTP_COMPLETE requests=%d selected=%q source_writes=0 pool_in_use=%d", requests, selected, h.db.Stats().InUse)
}
