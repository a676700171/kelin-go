package httpapp

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestIsolatedAlbumCommentHTTP(t *testing.T) {
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_ALBUM_COMMENT_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		return &albumCommentHTTPNativeGuard{albumHTTPNativeGuard: albumHTTPNativeGuard{name: name}}
	})
	seedAlbumAuthenticatedHTTP(t, h)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	request := func(label, method, path string, values url.Values, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		base, _ := url.Parse("http://127.0.0.1:8080/")
		u, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		u = base.ResolveReference(u)
		if u.Scheme != "http" || u.Host != "127.0.0.1:8080" || u.User != nil {
			t.Fatal("external request forbidden", u)
		}
		r := httptest.NewRequest(method, u.String(), strings.NewReader(values.Encode()))
		r.RemoteAddr = "127.0.0.1:30000"
		r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
		if method == "POST" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		}
		for _, c := range jar.Cookies(u) {
			r.AddCookie(c)
		}
		r = r.WithContext(context.WithValue(h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
		w := httptest.NewRecorder()
		h.handler.ServeHTTP(w, r)
		jar.SetCookies(u, w.Result().Cookies())
		requests++
		failures, _ := h.guard.snapshot()
		t.Logf("HTTP %s %s status=%d bytes=%d sha256=%x", label, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
		if w.Code != wantStatus || len(failures) != 0 || wantStatus == 200 && (strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "Operation failed.")) {
			t.Fatalf("%s status=%d failures=%v body=%s", label, w.Code, failures, w.Body.String())
		}
		return w
	}
	number := func(query string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := h.fixture.QueryRowContext(h.ctx, query, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	assertState := func(rows, counter int64) {
		t.Helper()
		if a, b := number("SELECT COUNT(*) FROM wap_albumre"), number("SELECT book_re FROM wap_album WHERE id=3"); a != rows || b != counter {
			t.Fatal("comment rows/counter", a, b, "wanted", rows, counter)
		}
	}
	entry := "/album/book_re.aspx?siteid=1000&classid=886&id=3&action=class&sid=-2-0-1-0-320"
	get := request("guest-list", "GET", entry, nil, 200)
	for _, token := range []string{"native reply", "fixture1002", "/Template/unified/kelin-compat.css", "/Template/default/default.css", `id="header"`, `id="aside"`} {
		if !strings.Contains(get.Body.String(), token) {
			t.Fatal("original dynamic comment output missing", token)
		}
	}
	form := favoritesHTTPNativeForm(t, get.Body.String(), "/album/book_re.aspx", "re")
	for key, value := range map[string]string{"id": "3", "siteid": "1000", "classid": "886", "action": "add", "lpage": "1"} {
		if form.Get(key) != value {
			t.Fatal("original form field", key, form)
		}
	}
	back, err := url.QueryUnescape(form.Get("backurl"))
	if err != nil || !strings.Contains(back, "actoin=class") {
		t.Fatal("original backurl changed", form)
	}
	assertState(1, 1)
	request("query-add-is-list", "GET", strings.Replace(entry, "action=class", "action=add&content=ignored", 1), nil, 200)
	assertState(1, 1)
	form.Set("content", "guest-comment")
	guest := request("guest-post-login-redirect", "POST", "/album/book_re.aspx", form, 302)
	if !strings.Contains(guest.Header().Get("Location"), "waplogin.aspx?siteid=1000&backurl=") {
		t.Fatal(guest.Header())
	}
	assertState(1, 1)
	loginPath := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320"
	request("login-get", "GET", loginPath, nil, 200)
	logged := request("login-post", "POST", loginPath, url.Values{"action": {"login"}, "logname": {"1001"}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"album/book_re.aspx?siteid=1000&classid=886&id=3"}}, 200)
	if !strings.Contains(logged.Body.String(), "\u767b\u5f55\u6210\u529f") {
		t.Fatal("natural original login failed", logged.Body.String())
	}
	member := request("member-form", "GET", entry, nil, 200)
	form = favoritesHTTPNativeForm(t, member.Body.String(), "/album/book_re.aspx", "re")
	for _, tc := range []struct{ label, content, token string }{
		{"empty", " \t ", "\u5167\u5bb9\u4e0d\u80fd\u7232\u7a7a"},
		{"bad-format", "$(invalid)", "\u53d6\u5230\u975e\u6cd5\u503c"},
	} {
		form.Set("content", tc.content)
		w := request(tc.label, "POST", "/album/book_re.aspx", form, 200)
		if !strings.Contains(w.Body.String(), tc.token) {
			t.Fatal(tc.label, w.Body.String())
		}
		assertState(1, 1)
	}
	content := "native comment full body \u6d4b\u8bd5"
	form.Set("content", content)
	added := request("add-comment", "POST", "/album/book_re.aspx", form, 200)
	// This original SID selects traditional rendered text; stored input stays full.
	if !strings.Contains(added.Body.String(), "\u767c\u8868\u6210\u529f") || !strings.Contains(added.Body.String(), "native comment full body \u6e2c\u8a66") {
		t.Fatal("comment success/list output", added.Body.String())
	}
	assertState(2, 2)
	var site, nick, stored, date string
	var user, class, book, check, hang int64
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT devid,userid,nickname,classid,bookid,content,DATE_FORMAT(redate,'%Y-%m-%d %H:%i:%s'),ischeck,HangBiaoShi FROM wap_albumre WHERE id=2").Scan(&site, &user, &nick, &class, &book, &stored, &date, &check, &hang); err != nil {
		t.Fatal(err)
	}
	wantDate := guestbookChainNow.Format("2006-01-02 15:04:00")
	if site != "1000" || user != 1001 || nick != "fixture1001" || class != 886 || book != 3 || stored != content || date != wantDate || check != 0 || hang != 0 {
		t.Fatal("nine stored fields", site, user, nick, class, book, stored, date, check, hang)
	}
	var visit string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT classname FROM fcount WHERE fuserid=1000 AND userid=1001 LIMIT 1").Scan(&visit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(visit, "????:<a") || !strings.Contains(visit, "native com...") || strings.Contains(visit, "full body") {
		t.Fatal("original short Visit/full comment split", visit)
	}
	repeat := request("session-repeat", "POST", "/album/book_re.aspx", form, 200)
	if !strings.Contains(repeat.Body.String(), "\u8acb\u4e0d\u8981\u767c\u91cd\u5fa9\u5167\u5bb9") {
		t.Fatal(repeat.Body.String())
	}
	assertState(2, 2)

	// Original Add has no parent lookup: zero counter matches do not block INSERT.
	form.Set("id", "999")
	form.Set("content", "original missing-parent behavior")
	orphan := request("zero-counter-match", "POST", "/album/book_re.aspx", form, 200)
	if !strings.Contains(orphan.Body.String(), "\u767c\u8868\u6210\u529f") || number("SELECT COUNT(*) FROM wap_albumre WHERE bookid=999") != 1 {
		t.Fatal(orphan.Body.String())
	}
	assertState(3, 2)

	// The original INSERT commits before @@IDENTITY is converted to Int32.
	if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
		t.Fatal(err)
	}
	if _, err := h.fixture.ExecContext(h.ctx, "ALTER TABLE `wap_albumre` AUTO_INCREMENT=2147483648"); err != nil {
		t.Fatal(err)
	}
	form.Set("id", "3")
	form.Set("content", "committed before identity overflow")
	request("post-insert-identity-overflow", "POST", "/album/book_re.aspx", form, 503)
	assertState(4, 3)
	if number("SELECT COUNT(*) FROM wap_albumre WHERE id=2147483648 AND content=?", form.Get("content")) != 1 {
		t.Fatal("overflow INSERT was lost")
	}
	if n := number("SELECT book_click FROM wap_album WHERE id=3"); n != 9 {
		t.Fatal("comment unexpectedly clicked photo", n)
	}
	var head string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT headimg FROM user WHERE userid=1001").Scan(&head); err != nil || head != "old.gif" {
		t.Fatal("comment changed avatar", head, err)
	}
	failures, writes := h.guard.snapshot()
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	var mutations []string
	for _, write := range writes {
		if strings.HasPrefix(write, albumCommentHTTPCounter) || strings.HasPrefix(write, albumCommentHTTPInsert) {
			mutations = append(mutations, write)
		}
	}
	want := []string{albumCommentHTTPCounter + "; affected=1", albumCommentHTTPInsert + "; affected=1", albumCommentHTTPCounter + "; affected=0", albumCommentHTTPInsert + "; affected=1", albumCommentHTTPCounter + "; affected=1", albumCommentHTTPInsert + "; affected=1"}
	if fmt.Sprint(mutations) != fmt.Sprint(want) {
		t.Fatal("independent command order", mutations)
	}
	if legacy.TextFromString(content).String() != stored {
		t.Fatal("stored content changed")
	}
	t.Logf("NATIVE_ALBUM_COMMENT_HTTP_COMPLETE requests=%d counters=3 inserts=3 natural_login=1001 fixture_only=true", requests)
}
