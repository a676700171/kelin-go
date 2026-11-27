package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/restoredassets"
)

// The restored layout rows are copied, not rewritten as a static test page.
// Account secrets and member rows stay synthetic in the owned database.
func seedAlbumAuthenticatedHTTP(t *testing.T, h *albumHTTPNativeHarness) {
	t.Helper()
	if err := guestbookChainVerify(h.ctx, h.fixture, h.name); err != nil {
		t.Fatal(err)
	}
	guestbookHTTPNativeSeed(t, h.ctx, h.fixture)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := h.fixture.ExecContext(h.ctx, query, args...); err != nil {
			t.Fatal("owned album seed", err)
		}
	}
	for _, copy := range []struct {
		table, predicate string
		count            int64
	}{
		{"class", "`userid`=1000 AND `classid`=886", 1},
		{"systype", "`typeid`=106", 1},
		{"wap2_style", "`siteid`=1000 AND `ID`=266", 1},
		{"wap_wml", "`id` IN (267,299,301,305,313)", 5},
		{"wap_album", "`userid`=1000 AND `id` IN (2,3)", 2},
	} {
		r, err := h.fixture.ExecContext(h.ctx, "INSERT INTO `"+h.name+"`.`"+copy.table+"` SELECT * FROM `"+guestbookChainSource+"`.`"+copy.table+"` WHERE "+copy.predicate)
		if err != nil {
			t.Fatal("copy original presentation", copy.table, err)
		}
		n, err := r.RowsAffected()
		if err != nil || n != copy.count {
			t.Fatal("original presentation count changed", copy.table, n, err)
		}
	}
	// Transfer the original presentation properties without copying password,
	// sessions, contacts or other production account data into a test identity.
	exec("UPDATE `" + h.name + "`.`user` AS d JOIN `" + guestbookChainSource + "`.`user` AS s ON s.userid=1000 SET d.sitename=s.sitename,d.siteimg=s.siteimg,d.siteuptip=s.siteuptip,d.sitedowntip=s.sitedowntip,d.siteposition=s.siteposition,d.siterowremark=s.siterowremark WHERE d.userid=1000")
	var sourceVersion, fixtureVersion string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT version FROM `"+guestbookChainSource+"`.`user` WHERE userid=1000").Scan(&sourceVersion); err != nil {
		t.Fatal(err)
	}
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT version FROM `user` WHERE userid=1000").Scan(&fixtureVersion); err != nil {
		t.Fatal(err)
	}
	original, owned := strings.Split(sourceVersion, "|"), strings.Split(fixtureVersion, "|")
	if len(original) < 12 || len(owned) < 12 || original[10] != "[getwml=267]" || original[11] != "[getwml=313]" {
		t.Fatal("original top/footer selectors changed")
	}
	owned[10], owned[11] = original[10], original[11]
	exec("UPDATE `user` SET version=? WHERE userid=1000", strings.Join(owned, "|"))
	exec("UPDATE `user` SET headimg='old.gif' WHERE userid IN (1001,1002)")
	exec("UPDATE `wap_album` SET makerid=1001,book_author='fixture1001',book_click=9,book_re=1,book_content='[b]album native[/b]' WHERE id IN (2,3)")
	exec("INSERT INTO `wap_album` (`id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_ext`,`book_size`,`book_img`,`book_file`,`book_content`,`book_re`,`book_click`,`book_date`,`ischeck`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`) SELECT 4,userid,book_classid,'next photo',book_author,book_ext,book_size,book_img,book_file,'next body',0,9,book_date,0,0,smalltype,makerid,0 FROM `wap_album` WHERE id=3")
	exec("INSERT INTO `wap_albumre` (`id`,`devid`,`userid`,`nickname`,`classid`,`bookid`,`content`,`redate`,`ischeck`,`HangBiaoShi`) VALUES (1,'1000',1002,'fixture1002',886,3,'native reply','2024-11-14 17:46:00',0,0)")
	// The original active PageModel set is currently empty, not an invented
	// empty replacement for a nonempty source layout.
	var active int
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM `"+guestbookChainSource+"`.`wap_pagemodel` WHERE siteid=1000 AND ishidden=1 AND issystem=0").Scan(&active); err != nil || active != 0 {
		t.Fatal("original active PageModel set changed", active, err)
	}
}

func albumHTTPDocument(t *testing.T, body string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func albumHTTPElements(doc *html.Node, tag string) []*html.Node {
	var out []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == tag {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	return out
}

func albumHTTPLink(t *testing.T, body, path, action string) string {
	t.Helper()
	for _, a := range albumHTTPElements(albumHTTPDocument(t, body), "a") {
		raw := favoritesHTTPNativeAttr(a, "href")
		u, err := url.Parse(raw)
		if err == nil && strings.EqualFold(u.Path, path) && u.Query().Get("action") == action {
			return raw
		}
	}
	t.Fatal("missing original photo link", path, action)
	return ""
}

func TestIsolatedAlbumAuthenticatedHTTP(t *testing.T) {
	h := newAlbumHTTPNativeHarness(t)
	seedAlbumAuthenticatedHTTP(t, h)
	manifestBytes, err := os.ReadFile(`D:\kelin-go-runtime\layout-assets-albumlist-20261110.json`)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(manifestBytes)) != "D29DDFA596D3DD5C1B7288EDE8E22510301073BAD5642DF93C65CC125103E60D" {
		t.Fatal("audited asset manifest changed", err)
	}
	var manifest struct {
		Assets []struct {
			Path        string `json:"path"`
			Bytes       int    `json:"bytes"`
			SHA256      string `json:"sha256"`
			ContentType string `json:"content_type"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatal(err)
	}
	handler, err := restoredassets.NewHandler(`D:\kelin-go-runtime\layout-assets-albumlist-20261110.json`, `D:\kelin-go\reference\kelin-cyou-resources-20261108`, h.handler)
	if err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	request := func(t *testing.T, label, method, path string, values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		u, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		base, _ := url.Parse("http://127.0.0.1:8080/")
		u = base.ResolveReference(u)
		if u.Scheme != "http" || u.Host != "127.0.0.1:8080" || u.User != nil {
			t.Fatal("external target forbidden", u)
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
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		jar.SetCookies(u, w.Result().Cookies())
		requests++
		failures, _ := h.guard.snapshot()
		t.Logf("HTTP %s %s status=%d bytes=%d sha256=%x", label, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
		if w.Code != http.StatusOK || len(failures) != 0 || strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "Operation failed.") {
			t.Fatalf("%s status=%d native=%v body=%s", label, w.Code, failures, w.Body.String())
		}
		return w
	}
	resource := func(t *testing.T, path string) {
		t.Helper()
		u, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		w := request(t, "original-resource", http.MethodGet, path, nil)
		wantHash, wantMIME, wantBytes := "", "", 0
		for _, a := range manifest.Assets {
			if strings.EqualFold("/"+a.Path, u.Path) {
				wantHash, wantMIME, wantBytes = a.SHA256, a.ContentType, a.Bytes
				break
			}
		}
		if u.Path == "/Template/unified/kelin-compat.css" {
			b, err := os.ReadFile(`D:\kelin-go\internal\staticassets\files\Template\unified\kelin-compat.css`)
			if err != nil {
				t.Fatal(err)
			}
			wantHash, wantMIME, wantBytes = fmt.Sprintf("%X", sha256.Sum256(b)), "text/css", len(b)
		}
		gotType, _, e1 := mime.ParseMediaType(w.Header().Get("Content-Type"))
		expectedType, _, e2 := mime.ParseMediaType(wantMIME)
		if wantHash == "" || wantBytes == 0 || w.Body.Len() != wantBytes || fmt.Sprintf("%X", sha256.Sum256(w.Body.Bytes())) != wantHash || e1 != nil || e2 != nil || gotType != expectedType {
			t.Fatal("original resource hash/length/type mismatch", u.Path, w.Body.Len(), w.Header().Get("Content-Type"))
		}
	}
	click := func(t *testing.T, id int) int64 {
		t.Helper()
		var n int64
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT book_click FROM wap_album WHERE id=?", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	head := func(t *testing.T, id int) string {
		t.Helper()
		var n sql.NullString
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT headimg FROM user WHERE userid=?", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n.String
	}
	page := func(t *testing.T, body string, owner bool) {
		t.Helper()
		for _, token := range []string{"album native", "native reply", "fixture1001", "/album/book_re.aspx", "/Template/unified/kelin-compat.css", "/Template/default/default.css", `id="header"`, `id="aside"`} {
			if !strings.Contains(body, token) {
				t.Fatal("dynamic original page output absent", token)
			}
		}
		if strings.Contains(body, "[getwml=") || strings.Contains(body, "[b]album native[/b]") || strings.Contains(body, "[ui]") {
			t.Fatal("unexpanded original layout or content UBB")
		}
		if strings.Contains(body, "action=addhead") != owner {
			t.Fatal("owner avatar control differs", owner)
		}
		form := favoritesHTTPNativeForm(t, body, "/album/book_re.aspx", "re")
		for k, v := range map[string]string{"id": "3", "siteid": "1000", "classid": "886", "action": "add"} {
			if form.Get(k) != v {
				t.Fatal("original reply form field", k, form)
			}
		}
	}
	login := func(t *testing.T, member string) {
		t.Helper()
		path := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320"
		get := request(t, "login-get-"+member, http.MethodGet, path, nil)
		if !strings.Contains(get.Body.String(), `name="logname"`) {
			t.Fatal("original login form missing")
		}
		post := request(t, "login-post-"+member, http.MethodPost, path, url.Values{"action": {"login"}, "logname": {member}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"album/book_view.aspx?siteid=1000&classid=886&id=3"}})
		if !strings.Contains(post.Body.String(), "\u767b\u5f55\u6210\u529f") {
			t.Fatal("natural login failed", post.Body.String())
		}
	}
	entry := "/album/book_view.aspx?siteid=1000&classid=886&id=3&sid=-2-0-1-0-320"
	t.Run("restored-class-skin-guest", func(t *testing.T) {
		before := click(t, 3)
		w := request(t, "guest-direct", http.MethodGet, entry, nil)
		page(t, w.Body.String(), false)
		if click(t, 3) != before+1 || head(t, 1001) != "old.gif" {
			t.Fatal("guest click or avatar write")
		}
	})
	if t.Failed() {
		return
	}
	login(t, "1001")
	var ownerBody string
	t.Run("natural-owner-and-short-alias", func(t *testing.T) {
		before := click(t, 3)
		w := request(t, "owner-alias", http.MethodGet, "/album-3.html", nil)
		ownerBody = w.Body.String()
		page(t, ownerBody, true)
		if click(t, 3) != before+1 {
			t.Fatal("alias must execute one page-one click")
		}
		var online string
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT classname FROM fcount WHERE fuserid=1000 AND userid=1001 LIMIT 1").Scan(&online); err != nil || !strings.Contains(online, "album-") {
			t.Fatal("real Visit not saved", online, err)
		}
	})
	if t.Failed() {
		return
	}
	t.Run("rendered-avatar-link-real-write", func(t *testing.T) {
		link := albumHTTPLink(t, ownerBody, "/album/book_view.aspx", "addhead")
		before := click(t, 3)
		w := request(t, "avatar-rendered-link", http.MethodGet, link, nil)
		page(t, w.Body.String(), true)
		var thumb string
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT book_img FROM wap_album WHERE id=3").Scan(&thumb); err != nil {
			t.Fatal(err)
		}
		if head(t, 1001) != "album/"+thumb || head(t, 1002) != "old.gif" || click(t, 3) != before+1 {
			t.Fatal("stored original thumbnail/avatar owner differs")
		}
	})
	t.Run("POST-wrapper-uses-form-not-query", func(t *testing.T) {
		before3, before2 := click(t, 3), click(t, 2)
		w := request(t, "wrapper-post", http.MethodPost, "/album/view.aspx?id=2&siteid=9999&classid=0", url.Values{"id": {"3"}, "siteid": {"1000"}, "classid": {"886"}, "vpage": {"2"}})
		page(t, w.Body.String(), true)
		if click(t, 3) != before3 || click(t, 2) != before2 {
			t.Fatal("later-page POST changed a click")
		}
	})
	t.Run("original-image-and-style-resources", func(t *testing.T) {
		photo := false
		for _, img := range albumHTTPElements(albumHTTPDocument(t, ownerBody), "img") {
			src := favoritesHTTPNativeAttr(img, "src")
			u, err := url.Parse(src)
			if err != nil || !strings.HasPrefix(u.Path, "/album/upload/") {
				continue
			}
			resource(t, src)
			photo = true
		}
		if !photo {
			t.Fatal("no original restored photo resource")
		}
		for _, path := range []string{"/Template/default/default.css", "/Template/unified/kelin-compat.css", "/Template/default/img/menu-btn.png"} {
			resource(t, path)
		}
	})
	if t.Failed() {
		return
	}
	jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	login(t, "1002")
	t.Run("natural-other-user-cannot-set-avatar", func(t *testing.T) {
		before, ownerHead := click(t, 3), head(t, 1001)
		w := request(t, "other-user-head-attempt", http.MethodPost, "/album/book_view.aspx", url.Values{"siteid": {"1000"}, "classid": {"886"}, "id": {"3"}, "action": {"addhead"}})
		page(t, w.Body.String(), false)
		if click(t, 3) != before+1 || head(t, 1001) != ownerHead || head(t, 1002) != "old.gif" {
			t.Fatal("nonowner action wrote avatar")
		}
	})
	t.Run("hidden-permission-count-order", func(t *testing.T) {
		if _, err := h.fixture.ExecContext(h.ctx, "UPDATE wap_album SET ishidden=1 WHERE id=3"); err != nil {
			t.Fatal(err)
		}
		before, ownerHead, otherHead := click(t, 3), head(t, 1001), head(t, 1002)
		w := request(t, "hidden-photo", http.MethodGet, "/album-3.html", nil)
		back, err := url.Parse(albumHTTPLink(t, w.Body.String(), "/album/book_list.aspx", ""))
		if err != nil || back.Query().Get("siteid") != "1000" || back.Query().Get("classid") != "886" {
			t.Fatal("original hidden-photo return link", back, err)
		}
		if click(t, 3) != before+1 || !strings.Contains(w.Body.String(), "????!") || strings.Contains(w.Body.String(), "album native") || strings.Contains(w.Body.String(), "action=addhead") || head(t, 1001) != ownerHead || head(t, 1002) != otherHead {
			t.Fatal("hidden permission or original click order")
		}
	})
	_, writes := h.guard.snapshot()
	var clicks, avatars int
	for _, q := range writes {
		if strings.HasPrefix(q, "UPDATE `wap_album` SET `book_click`") {
			clicks++
		}
		if strings.HasPrefix(q, "UPDATE `user` SET `headimg`") {
			avatars++
		}
	}
	if clicks != 5 || avatars != 1 {
		t.Fatal("completed album HTTP write counts", clicks, avatars)
	}
	t.Log("NATIVE_ALBUM_HTTP_COMPLETE", requests, "requests; original login and original restored class/skin, real Page_Load/Session/renderer/storage; no listener/publication")
	t.Log("completed-album-writes", fmt.Sprintf("click=%d avatar=%d", clicks, avatars))
}
