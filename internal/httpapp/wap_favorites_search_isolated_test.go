package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/database"
)

func TestFavoritesSearchHTTPCommandBoundary(t *testing.T) {
	t.Run("select-search-form-not-pager", func(t *testing.T) {
		body := `<form name="f" method="post" action="http://127.0.0.1:8080/bbs/favlist.aspx"><input type="hidden" name="action" value="class"/><input type="hidden" name="sid" value="-2-0-1-0-320"/></form><form name="go" method="get" action="http://127.0.0.1:8080/bbs/favlist.aspx"><input type="hidden" name="getTotal" value="27"/></form>`
		form := favoritesHTTPNativeForm(t, body, "/bbs/favlist.aspx", "f")
		if form.Has("getTotal") || form.Get("action") != "class" {
			t.Fatal("search form mixed with pagination form")
		}
	})
	for query := range favoritesHTTPNativeWrites {
		if favoritesSearchHTTPCommandAllowed(query) {
			t.Fatal("search guard admitted favorites DML", query)
		}
	}
	for _, query := range []string{"DELETE FROM favdetail", "UPDATE `favsubject` SET subjectname='x'", "SELECT * FROM mysql.user", "SELECT * FROM `favdetail`; DELETE FROM favdetail", "DROP DATABASE x", "GRANT ALL ON *.* TO x"} {
		if favoritesSearchHTTPCommandAllowed(query) {
			t.Fatal("search guard admitted unsafe statement", query)
		}
	}
	for _, query := range []string{"", "SELECT `title` FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", "SELECT `id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi` FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) ORDER BY `id` DESC,`HangBiaoShi` ASC"} {
		if !favoritesSearchHTTPCommandAllowed(query) {
			t.Fatal("search guard rejected reviewed read", query)
		}
	}
}

func favoritesSearchHTTPStock(t *testing.T, ctx context.Context, c *sql.Conn) string {
	t.Helper()
	h := sha256.New()
	for _, table := range []string{"favdetail", "favsubject"} {
		rows, err := c.QueryContext(ctx, "SELECT * FROM `"+table+"` ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatal(err)
		}
		for rows.Next() {
			v, d := make([]sql.NullString, len(cols)), make([]any, len(cols))
			for i := range v {
				d[i] = &v[i]
			}
			if err := rows.Scan(d...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			b, err := json.Marshal(v)
			if err != nil {
				rows.Close()
				t.Fatal(err)
			}
			h.Write([]byte(table))
			h.Write(b)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// All requests use the real Router and natural login from the shared harness.
// Fixtures and ordinary login/Visit writes live only in the owned database.
func favoritesSearchHTTPScenario(t *testing.T, ctx context.Context, fixture *sql.Conn, db *sql.DB, guard *favoritesHTTPNativeGuard,
	request func(string, string, string, url.Values) *httptest.ResponseRecorder, login func(string)) {
	t.Helper()
	if !guard.searchOnly {
		t.Fatal("search acceptance requires the write-denying guard")
	}
	const insert = "INSERT INTO favdetail (id,siteid,userid,favtypeid,title,url,adddate,HangBiaoShi) VALUES (?,?,?,?,?,?,'2026-11-09 12:34:00',0)"
	for i := 1; i <= 29; i++ {
		site, user, category := 1000, 42, 0
		var title any = fmt.Sprintf("other %02d", i)
		if i <= 12 {
			title = fmt.Sprintf("needle %02d", i)
		}
		if i <= 6 {
			category = 7
		}
		switch i {
		case 26:
			title = "\u4e2d\u6587\u8d44\u6e90"
		case 27:
			title = nil
		case 28:
			user = 1002
			title = "needle other owner"
		case 29:
			site = 2000
			title = "needle other site"
		}
		if _, err := fixture.ExecContext(ctx, insert, i, site, user, category, title, fmt.Sprintf("bbs/book_view.aspx?siteid=1000&id=%d", i)); err != nil {
			t.Fatal("owned search row", err)
		}
	}
	if _, err := fixture.ExecContext(ctx, "INSERT INTO favsubject (id,siteid,userid,subjectname,subjectlognum,ordernum,HangBiaoShi) VALUES (7,1000,42,'owned category',0,1,0)"); err != nil {
		t.Fatal(err)
	}
	before := favoritesSearchHTTPStock(t, ctx, fixture)
	identity := func() string {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		id, err := database.LegacyClientConnectionID(conn)
		closeErr := conn.Close()
		if err != nil || closeErr != nil || id == "" {
			t.Fatal("actual production-pool identity", err, closeErr)
		}
		return id
	}
	login("42")
	firstID := identity()
	const path = "/bbs/favlist.aspx"
	entry := path + "?siteid=1000&classid=0&sid=-2-0-1-0-320"
	idsEqual := func(body string, want []int64) {
		if got := favoritesSearchHTTPIDs(t, body); !slices.Equal(got, want) {
			t.Fatalf("rendered native IDs=%v want=%v", got, want)
		}
	}
	// With bound arguments the MySQL driver returns ErrSkip, so the existing
	// guard admits QueryContext, PrepareContext, then Stmt.QueryContext. These
	// are admissions, not three completed queries.
	queryCounts := func() (count, list int) {
		for _, q := range guard.queries {
			if strings.HasPrefix(q, "SELECT `title` FROM `favdetail`") {
				count++
			}
			if strings.HasPrefix(q, "SELECT `id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi` FROM `favdetail`") {
				list++
			}
		}
		return
	}
	form := favoritesHTTPNativeForm(t, request("search-form", http.MethodGet, entry, nil).Body.String(), path, "f")
	parts := strings.Split(form.Get("sid"), "-")
	if len(parts) < 6 || parts[1] != "2" || parts[3] != "1" {
		t.Fatal("rendered search form is not native ver2/lang1", form.Get("sid"))
	}
	form.Set("key", "needle")
	c0, l0 := queryCounts()
	first := request("search-post", http.MethodPost, path, form).Body.String()
	idsEqual(first, []int64{12, 11, 10, 9, 8, 7, 6, 5, 4, 3})
	if c, l := queryCounts(); c != c0+3 || l != l0+3 {
		t.Fatal("Count/List prepared-query admission sequence differs", c-c0, l-l0)
	}
	if !strings.Contains(first, "\u7b2c 1/2 \u9875,\u5171 12 \u6761") {
		t.Fatal("real search total/pager differs")
	}
	next := favoritesSearchHTTPNext(t, first, 2)
	u, err := url.Parse(next)
	if err != nil || u.Query().Get("key") != "needle" || u.Query().Get("getTotal") != "12" {
		t.Fatal("actual next link lost search/total", next, err)
	}
	c0, l0 = queryCounts()
	second := request("search-next-link", http.MethodGet, next, nil).Body.String()
	idsEqual(second, []int64{2, 1})
	if c, l := queryCounts(); c != c0 || l != l0+3 {
		t.Fatal("supplied total did not bypass Count admissions", c-c0, l-l0)
	}
	for _, tc := range []struct {
		name, key, extra string
		want             []int64
		pager            string
	}{
		{"empty", "absent-key", "", nil, ""},
		{"unicode", "\u4e2d\u6587", "", []int64{26}, "\u5171 1 \u6761"},
		{"category", "needle", "&favtypeid=7", []int64{6, 5, 4, 3, 2, 1}, "\u5171 6 \u6761"},
		{"stale-total", "needle", "&getTotal=1", []int64{3}, "\u5171 1 \u6761"},
		{"clamped-page", "needle", "&getTotal=12&page=99", []int64{2, 1}, "\u7b2c 2/2 \u9875"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := request(tc.name, http.MethodGet, entry+"&key="+url.QueryEscape(tc.key)+tc.extra, nil).Body.String()
			idsEqual(body, tc.want)
			if tc.pager != "" && !strings.Contains(body, tc.pager) {
				t.Fatal("pager differs", tc.name)
			}
			if len(tc.want) == 0 && !strings.Contains(body, "\u6ca1\u6709\u8bb0\u5f55") {
				t.Fatal("empty result message absent")
			}
		})
	}
	for _, c := range favoritesSQLCallerHTTPCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			c0, l0 := queryCounts()
			body := request(c.ID, http.MethodGet, entry+"&"+c.Query, nil).Body.String()
			favoritesSearchHTTPNativeError(t, body, c.ID, firstID)
			idsEqual(body, nil)
			if c, l := queryCounts(); c != c0 || l != l0 {
				t.Fatal("invalid truncated literal executed Count/List", c-c0, l-l0)
			}
			if got := identity(); got != firstID {
				t.Fatal("pooled physical identity changed", got, firstID)
			}
		})
	}
	// Close only idle pool connections, then prove a new physical owner supplies
	// the next request's diagnostic ID. No active lease spans a request.
	db.SetMaxIdleConns(0)
	db.SetMaxIdleConns(1)
	secondID := identity()
	if secondID == firstID {
		t.Fatal("physical reconnect reused diagnostic identity")
	}
	c := favoritesSQLCallerHTTPCases(t)[0]
	body := request("search-reconnect-error", http.MethodGet, entry+"&"+c.Query, nil).Body.String()
	favoritesSearchHTTPNativeError(t, body, c.ID, secondID)
	if after := favoritesSearchHTTPStock(t, ctx, fixture); after != before || guard.favoriteWrites != 0 {
		t.Fatal("search changed owned favorite rows", before, after, guard.favoriteWrites)
	}
	t.Log("SEARCH_OWNED_ROWS_UNCHANGED", before, "physical-IDs", firstID, secondID)
}

func favoritesSearchHTTPNext(t *testing.T, body string, page int) string {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	next := ""
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			href := favoritesHTTPNativeAttr(n, "href")
			u, e := url.Parse(href)
			if e == nil && u.Scheme == "http" && u.Host == "127.0.0.1:8080" && u.Path == "/bbs/favlist.aspx" && u.Query().Get("page") == fmt.Sprint(page) && next == "" {
				next = u.RequestURI()
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	if next == "" {
		t.Fatal("real next-page link missing")
	}
	return next
}
