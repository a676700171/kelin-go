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
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"golang.org/x/net/html"
	"kelin-go/internal/legacy"
)

const linkAddHTTPInsert = "INSERT INTO `wap_link` (`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
const linkAddHTTPSession = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset"

type linkAddHTTPObservedRuntime struct {
	*LegacySiteRuntime
	t *testing.T
}

func (r linkAddHTTPObservedRuntime) ServeWAPLinkAdd(c *gin.Context) error {
	err := r.LegacySiteRuntime.ServeWAPLinkAdd(c)
	if err != nil {
		r.t.Logf("LINK_ADD_SOURCE_ERROR %T: %v", err, err)
	}
	return err
}

func linkAddHTTPNewCommand(q string) bool {
	switch q {
	case linkAddHTTPInsert, linkAddHTTPSession, "SHOW CREATE TABLE `wap_link`", "SELECT LAST_INSERT_ID()",
		"SELECT @@global.partial_revokes",
		"SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_link'",
		"SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_link' AND TABLE_TYPE='BASE TABLE'",
		signinHTTPPruneOnline:
		return true
	}
	return false
}

type linkAddHTTPWrite struct {
	Query    string
	Args     []any
	Affected int64
}

type linkAddHTTPPolicy struct {
	base   *albumHTTPNativeGuard
	mu     sync.Mutex
	writes []linkAddHTTPWrite
}

func (g *linkAddHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	if linkAddHTTPNewCommand(q) {
		return g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	}
	if albumHTTPNativeWrites[q] || !albumHTTPNativeCommandAllowed(q) {
		err := fmt.Errorf("outside isolated Link Add HTTP allowance: %s", q)
		g.base.failed(err)
		return err
	}
	return g.base.check(ctx, c, q)
}

func (g *linkAddHTTPPolicy) observe(ctx context.Context, c driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
	g.base.observe(ctx, c, q, args, result, err)
	if err != nil || result == nil || q != linkAddHTTPInsert && q != signinHTTPPruneOnline && !albumHTTPNativeSharedWrites[q] {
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

func (g *linkAddHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }
func (g *linkAddHTTPPolicy) ledger() []linkAddHTTPWrite {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.writes)
}

func linkAddHTTPSourceWitness(ctx context.Context, c *sql.Conn) (string, error) {
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	digest, err := albumHTTPNativeDigest(ctx, tx, []string{
		"SHOW CREATE TABLE `" + guestbookChainSource + "`.`wap_link`",
		"SELECT * FROM `" + guestbookChainSource + "`.`wap_link`",
		"SELECT * FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='" + guestbookChainSource + "' AND EVENT_OBJECT_TABLE='wap_link'",
	})
	if err != nil {
		return "", err
	}
	return digest, tx.Rollback()
}

// The existing 20-table harness remains closed. Register the extra table's
// ownership intent before CREATE, then remove it before the shared cleanup.
func prepareLinkAddHTTPExtraTable(t *testing.T, h *albumHTTPNativeHarness) {
	t.Helper()
	if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
		t.Fatal(err)
	}
	before, err := linkAddHTTPSourceWitness(h.ctx, h.fixture)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("link-add-extra-source-before", before)
	grants, err := albumHTTPNativeDigest(h.ctx, h.fixture, albumHTTPNativeGrantQueries())
	if err != nil {
		t.Fatal(err)
	}
	var expectedDDL string
	var createErr error
	attempted := false
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := albumHTTPNativeVerify(ctx, h.fixture, h.name); err != nil {
			t.Error("link extra cleanup identity", err)
			return
		}
		after, err := linkAddHTTPSourceWitness(ctx, h.fixture)
		if err != nil || after != before {
			t.Error("protected Link source rows/DDL/NULL/trigger changed", before, after, err)
			return
		}
		t.Log("link-add-extra-source-after-unchanged", after)
		var charset, collation string
		if err := h.fixture.QueryRowContext(ctx, "SELECT DEFAULT_CHARACTER_SET_NAME,DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", h.name).Scan(&charset, &collation); err != nil || charset != "utf8mb4" || collation != "utf8mb4_general_ci" {
			t.Error("extra schema defaults changed; left untouched", err)
			return
		}
		currentGrants, err := albumHTTPNativeDigest(ctx, h.fixture, albumHTTPNativeGrantQueries())
		if err != nil || currentGrants != grants {
			t.Error("extra grants changed; left untouched", err)
			return
		}
		rows, err := h.fixture.QueryContext(ctx, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", h.name)
		if err != nil {
			t.Error(err)
			return
		}
		seen := map[string]bool{}
		for rows.Next() {
			var name, kind string
			if err := rows.Scan(&name, &kind); err != nil {
				rows.Close()
				t.Error(err)
				return
			}
			name = strings.ToLower(name)
			if kind != "BASE TABLE" || seen[name] || !albumHTTPNativeTable(name) && name != "wap_link" {
				rows.Close()
				t.Error("unknown extra/view/duplicate; left untouched", name)
				return
			}
			seen[name] = true
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Error(err)
			return
		}
		for _, table := range albumHTTPNativeTables {
			if !seen[strings.ToLower(table)] {
				t.Error("base table membership changed; left untouched", table)
				return
			}
		}
		for _, object := range []struct{ table, column string }{
			{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"}, {"information_schema.ROUTINES", "ROUTINE_SCHEMA"}, {"information_schema.EVENTS", "EVENT_SCHEMA"},
			{"information_schema.SCHEMA_PRIVILEGES", "TABLE_SCHEMA"}, {"information_schema.TABLE_PRIVILEGES", "TABLE_SCHEMA"}, {"information_schema.COLUMN_PRIVILEGES", "TABLE_SCHEMA"},
			{"mysql.db", "Db"}, {"mysql.tables_priv", "Db"}, {"mysql.columns_priv", "Db"}, {"mysql.procs_priv", "Db"},
		} {
			var n int
			query := "SELECT COUNT(*) FROM " + object.table + " WHERE " + object.column + "=?"
			args := []any{h.name}
			if object.table == "mysql.db" {
				query += " OR " + object.column + "=?"
				args = append(args, strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(h.name))
			}
			if err := h.fixture.QueryRowContext(ctx, query, args...).Scan(&n); err != nil || n != 0 {
				t.Error("unexpected extra metadata; left untouched", object.table, n, err)
				return
			}
		}
		if !seen["wap_link"] {
			t.Log("LINK_ADD_EXTRA_ABSENT", h.name)
			return
		}
		var rejected *mysql.MySQLError
		if !attempted || expectedDDL == "" || errors.As(createErr, &rejected) {
			t.Error("extra CREATE ownership unproved; left untouched", createErr)
			return
		}
		var name, ddl string
		if err := h.fixture.QueryRowContext(ctx, "SHOW CREATE TABLE `"+h.name+"`.`wap_link`").Scan(&name, &ddl); err != nil || name != "wap_link" || albumHTTPNativeDDL(ddl) != expectedDDL {
			t.Error("extra full DDL changed; left untouched", err)
			return
		}
		if err := albumHTTPNativeVerify(ctx, h.fixture, h.name); err != nil {
			t.Error(err)
			return
		}
		if _, err := h.fixture.ExecContext(ctx, "DROP TABLE `"+h.name+"`.`wap_link`"); err != nil {
			t.Error(err)
			return
		}
		var present int
		if err := h.fixture.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='wap_link'", h.name).Scan(&present); err != nil || present != 0 {
			t.Error("extra DROP absence failed", present, err)
			return
		}
		t.Log("LINK_ADD_EXTRA_DROPPED_ABSENT", h.name)
	})
	var present int
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='wap_link'", h.name).Scan(&present); err != nil || present != 0 {
		t.Fatal("extra was not absent", present, err)
	}
	var name, ddl string
	if err := h.fixture.QueryRowContext(h.ctx, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`wap_link`").Scan(&name, &ddl); err != nil || name != "wap_link" {
		t.Fatal("source Link DDL", err)
	}
	expectedDDL = albumHTTPNativeDDL(ddl)
	t.Log("LINK_ADD_EXTRA_CREATE_INTENT", h.name)
	attempted = true
	_, createErr = h.fixture.ExecContext(h.ctx, "CREATE TABLE `"+h.name+"`.`wap_link` LIKE `"+guestbookChainSource+"`.`wap_link`")
	if createErr != nil {
		t.Fatal("extra CREATE failed; registered cleanup resolves ownership", createErr)
	}
	if err := h.fixture.QueryRowContext(h.ctx, "SHOW CREATE TABLE `"+h.name+"`.`wap_link`").Scan(&name, &ddl); err != nil || name != "wap_link" || albumHTTPNativeDDL(ddl) != expectedDDL {
		t.Fatal("extra clone DDL differs", err)
	}
}

func seedLinkAddHTTP(t *testing.T, h *albumHTTPNativeHarness) (int64, int64) {
	t.Helper()
	guestbookHTTPNativeSeed(t, h.ctx, h.fixture)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		if _, err := h.fixture.ExecContext(h.ctx, q, args...); err != nil {
			t.Fatal("owned Link HTTP fixture", err)
		}
	}
	for _, copy := range []struct{ table, predicate string }{
		{"class", "userid=1000 AND typeid IN (SELECT typeid FROM `" + guestbookChainSource + "`.`systype` WHERE typepath='link/index.aspx')"},
		{"systype", "typepath='link/index.aspx'"},
		{"wap2_style", "siteid=1000"},
		{"wap_wml", "id IN (267,299,301,305,313)"},
	} {
		exec("INSERT INTO `" + h.name + "`.`" + copy.table + "` SELECT * FROM `" + guestbookChainSource + "`.`" + copy.table + "` WHERE " + copy.predicate)
	}
	// Only presentation fields are copied; authentication remains the synthetic
	// account created above and must enter through the real served login form.
	exec("UPDATE `" + h.name + "`.`user` AS d JOIN `" + guestbookChainSource + "`.`user` AS s ON s.userid=1000 SET d.sitename=s.sitename,d.siteimg=s.siteimg,d.siteuptip=s.siteuptip,d.sitedowntip=s.sitedowntip,d.siteposition=s.siteposition,d.siterowremark=s.siterowremark WHERE d.userid=1000")
	var sourceVersion, ownedVersion string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT version FROM `"+guestbookChainSource+"`.`user` WHERE userid=1000").Scan(&sourceVersion); err != nil {
		t.Fatal(err)
	}
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT version FROM `user` WHERE userid=1000").Scan(&ownedVersion); err != nil {
		t.Fatal(err)
	}
	source, owned := strings.Split(sourceVersion, "|"), strings.Split(ownedVersion, "|")
	if len(source) < 12 || len(owned) < 12 || source[10] != "[getwml=267]" || source[11] != "[getwml=313]" {
		t.Fatal("original top/footer selectors changed")
	}
	owned[10], owned[11] = source[10], source[11]
	exec("UPDATE `user` SET version=? WHERE userid=1000", strings.Join(owned, "|"))
	exec("INSERT INTO fcount (fid,fuserid,userid,fip,ftime,nickname,classid,classname,fuser,fsystem,fwindows,furl,SubMoneyFlag,HangBiaoShi) VALUES (4,1000,1000,'127.0.0.1',?,'fixture1000',0,'before','1000','agent','os','','',0)", guestbookChainNow)
	var active int
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM `"+guestbookChainSource+"`.`wap_pagemodel` WHERE siteid=1000 AND ishidden=1 AND issystem=0").Scan(&active); err != nil || active != 0 {
		t.Fatal("original active PageModel set changed", active, err)
	}
	var class int64
	var smallImg sql.NullString
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT classid,smallimg FROM `class` WHERE userid=1000 ORDER BY `rank` ASC LIMIT 1").Scan(&class, &smallImg); err != nil {
		t.Fatal("original Link column prerequisite missing", err)
	}
	parts := strings.Split(smallImg.String+"||||||", "|")
	auto := parts[1]
	if auto == "" {
		auto = "1"
	}
	hidden, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(auto))
	if err != nil {
		t.Fatal("source column autoCheck outside admitted Add fixture", err)
	}
	return class, hidden
}

type linkAddHTTPForm struct {
	Action  string
	Values  url.Values
	Selects map[string][]string
}

func linkAddHTTPText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var out strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out.WriteString(linkAddHTTPText(c))
	}
	return out.String()
}

// Parse successful controls from the actual response. In particular, Add has
// neither a hidden id nor actiontoken; the token-bearing guestbook helper is
// deliberately not used for this older form contract.
func linkAddHTTPServedForm(t *testing.T, body, path string) linkAddHTTPForm {
	t.Helper()
	var matched []*html.Node
	for _, form := range albumHTTPElements(albumHTTPDocument(t, body), "form") {
		u, err := url.Parse(favoritesHTTPNativeAttr(form, "action"))
		if err == nil && u.Path == path {
			if u.String() != "http://127.0.0.1:8080"+path || !strings.EqualFold(favoritesHTTPNativeAttr(form, "method"), "post") {
				t.Fatal("original form action/method differs", u)
			}
			matched = append(matched, form)
		}
	}
	if len(matched) != 1 {
		t.Fatal("expected exactly one served form", path, len(matched))
	}
	out := linkAddHTTPForm{Action: favoritesHTTPNativeAttr(matched[0], "action"), Values: url.Values{}, Selects: map[string][]string{}}
	for _, tag := range []string{"input", "textarea", "select"} {
		for _, n := range albumHTTPElements(matched[0], tag) {
			name := favoritesHTTPNativeAttr(n, "name")
			if name == "" {
				continue
			}
			value := favoritesHTTPNativeAttr(n, "value")
			switch tag {
			case "input":
				typ := strings.ToLower(favoritesHTTPNativeAttr(n, "type"))
				if typ == "submit" || typ == "button" {
					continue
				}
			case "textarea":
				value = linkAddHTTPText(n)
			case "select":
				options := albumHTTPElements(n, "option")
				if len(options) == 0 {
					t.Fatal("served select has no option", name)
				}
				value = favoritesHTTPNativeAttr(options[0], "value")
				for _, option := range options {
					v := favoritesHTTPNativeAttr(option, "value")
					out.Selects[name] = append(out.Selects[name], v)
					for _, attr := range option.Attr {
						if attr.Key == "selected" {
							value = v
						}
					}
				}
			}
			if _, exists := out.Values[name]; exists {
				t.Fatal("duplicate served control", name)
			}
			out.Values.Add(name, value)
		}
	}
	return out
}

func TestIsolatedWAPLinkAddNaturalHTTP(t *testing.T) {
	if os.Getenv("KELIN_LINK_ADD_HTTP_ISOLATED") != "1" {
		t.Skip("explicit isolated Link Add natural HTTP acceptance")
	}
	run := os.Getenv("KELIN_LINK_ADD_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-add-natural-http-")
	_, nonceErr := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || len(nonce) != 32 || nonceErr != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("missing nonce Link Add evidence directory")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("Link Add evidence directory not present", err)
	}
	var policy *linkAddHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_ADD_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		policy = &linkAddHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}
		return policy
	})
	prepareLinkAddHTTPExtraTable(t, h)
	class, hidden := seedLinkAddHTTP(t, h)
	h.handler = Router(linkAddHTTPObservedRuntime{LegacySiteRuntime: h.runtime, t: t}, PendingAuthenticator{}, h.flow)
	writeDelta := os.Getenv("KELIN_LINK_ADD_HTTP_WRITE_DELTA") == "1"
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	requests := 0
	request := func(t *testing.T, label, method, path string, values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		relative, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		u := origin.ResolveReference(relative)
		if u.Scheme != origin.Scheme || u.Host != origin.Host || u.User != nil {
			t.Fatal("outside isolated origin", u)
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
		h.handler.ServeHTTP(w, r)
		jar.SetCookies(u, w.Result().Cookies())
		requests++
		t.Logf("LINK_ADD_HTTP %s %s status=%d bytes=%d sha256=%x", label, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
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
		failures, _ := policy.snapshot()
		if w.Code != http.StatusOK || len(failures) != 0 || strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "Operation failed.") {
			t.Fatalf("%s status=%d failures=%v body=%s", label, w.Code, failures, w.Body.String())
		}
		return w
	}
	insertCount := func() int {
		n := 0
		for _, write := range policy.ledger() {
			if write.Query == linkAddHTTPInsert {
				n++
			}
		}
		return n
	}
	visit := func(t *testing.T, start int, user int64, added int64) {
		t.Helper()
		n := 0
		for _, write := range policy.ledger()[start:] {
			if strings.HasPrefix(write.Query, "UPDATE `fcount` SET `userid`=") && strings.Contains(write.Query, "`classname`=?") {
				n++
				if len(write.Args) != 7 || write.Args[0] != strconv.FormatInt(user, 10) || write.Args[2] != strconv.FormatInt(class, 10) || write.Args[4] != "1000" || write.Args[5] != strconv.FormatInt(user, 10) || write.Args[6] != "127.0.0.1" || !strings.Contains(fmt.Sprint(write.Args[3]), "link/book_view.aspx?") {
					t.Fatal("native Visit input differs", write)
				}
			}
		}
		if n != 1 {
			t.Fatal("each Add request must reach exactly one original Visit", n)
		}
		var action string
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT classname FROM fcount WHERE fuserid=1000 AND userid=? AND fip='127.0.0.1'", user).Scan(&action); err != nil || !strings.Contains(action, "link/book_view.aspx?") || !strings.Contains(action, "&amp;id="+strconv.FormatInt(added, 10)+"&amp;") {
			t.Fatal("native Visit action not persisted", action, err)
		}
	}
	entry := fmt.Sprintf("/link/admin_WAPadd.aspx?siteid=1000&classid=%d&page=1&sid=-2-0-1-0-320", class)
	checkForm := func(t *testing.T, body string) linkAddHTTPForm {
		t.Helper()
		form := linkAddHTTPServedForm(t, body, "/link/admin_WAPadd.aspx")
		var names []string
		for name := range form.Values {
			names = append(names, name)
		}
		slices.Sort(names)
		if !slices.Equal(names, []string{"action", "book_content", "book_pub", "book_title", "classid", "page", "sid", "siteid", "toclassid"}) || form.Values.Get("action") != "gomod" || form.Values.Get("siteid") != "1000" || form.Values.Get("classid") != strconv.FormatInt(class, 10) {
			t.Fatal("original Add control contract differs", names, form.Values)
		}
		want := []string{strconv.FormatInt(class, 10)}
		rows, err := h.fixture.QueryContext(h.ctx, "SELECT c.classid FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid WHERE c.userid=1000 AND s.typepath='link/index.aspx' ORDER BY c.`rank` ASC")
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			want = append(want, strconv.FormatInt(id, 10))
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil || !slices.Equal(want, form.Selects["toclassid"]) || len(want) < 2 {
			t.Fatal("original path/rank/default-first options differ", want, form.Selects, err)
		}
		return form
	}
	if !writeDelta {
		t.Run("guest-original-form-and-visit", func(t *testing.T) {
			start := len(policy.ledger())
			w := request(t, "guest-add-get", http.MethodGet, entry, nil)
			checkForm(t, w.Body.String())
			visit(t, start, 0, 0)
			if insertCount() != 0 {
				t.Fatal("guest GET inserted Link")
			}
		})
	}
	if t.Failed() {
		return
	}
	var served linkAddHTTPForm
	var added int64
	const title = "\u53cb\u94fe\u9a8c\u6536\U0001f642"
	const content = "\u539f\u8868\u5355\u81ea\u7136\u63d0\u4ea4 body"
	t.Run("natural-admin-served-form-add", func(t *testing.T) {
		login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320&backurl=" + url.QueryEscape(strings.TrimPrefix(entry, "/"))
		get := request(t, "admin-login-get", http.MethodGet, login, nil)
		form := linkAddHTTPServedForm(t, get.Body.String(), "/waplogin.aspx")
		if _, name := form.Values["logname"]; !name {
			t.Fatal("served login account control absent")
		}
		if _, password := form.Values["logpass"]; !password || !slices.Contains(form.Selects["savesid"], "1") || form.Values.Get("action") != "login" {
			t.Fatal("served login controls differ")
		}
		form.Values.Set("logname", "1000")
		form.Values.Set("logpass", "guestbook-http-fixture")
		form.Values.Set("savesid", "1")
		post := request(t, "admin-login-post", http.MethodPost, form.Action, form.Values)
		if !strings.Contains(post.Body.String(), "\u767b\u5f55\u6210\u529f") {
			t.Fatal("natural administrator login failed", post.Body.String())
		}
		start := len(policy.ledger())
		get = request(t, "admin-add-get", http.MethodGet, entry, nil)
		served = checkForm(t, get.Body.String())
		visit(t, start, 1000, 0)
		served.Values.Set("book_title", title)
		served.Values.Set("book_content", content)
		served.Values.Set("book_pub", "fixture.test/path")
		start = len(policy.ledger())
		post = request(t, "admin-add-post", http.MethodPost, served.Action, served.Values)
		addForms := 0
		for _, form := range albumHTTPElements(albumHTTPDocument(t, post.Body.String()), "form") {
			u, err := url.Parse(favoritesHTTPNativeAttr(form, "action"))
			if err == nil && u.Path == "/link/admin_WAPadd.aspx" {
				addForms++
			}
		}
		if !strings.Contains(post.Body.String(), "\u52a0\u5165\u6210\u529f") || addForms != 0 || insertCount() != 1 {
			t.Fatal("real Add did not complete once", post.Body.String())
		}
		var site, target, maker, savedHidden int64
		var savedTitle, author, pub, savedContent string
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT id,userid,book_classid,book_title,book_author,book_pub,book_content,ishidden,makerid FROM wap_link").Scan(&added, &site, &target, &savedTitle, &author, &pub, &savedContent, &savedHidden, &maker); err != nil || added <= 0 || site != 1000 || target != class || maker != 1000 || savedHidden != hidden || savedTitle != title || author != "fixture1000" || pub != "http://fixture.test/path" || savedContent != content {
			t.Fatal("served form/native Add row differs", added, site, target, savedTitle, author, pub, savedContent, savedHidden, maker, err)
		}
		if !strings.Contains(post.Body.String(), fmt.Sprintf("http://127.0.0.1:8080/link/gourl.aspx?id=1000_%d", added)) {
			t.Fatal("original host/site/identity return URL absent")
		}
		visit(t, start, 1000, added)
	})
	if t.Failed() {
		return
	}
	t.Run("same-session-title-repeat-no-insert", func(t *testing.T) {
		start := len(policy.ledger())
		served.Values.Set("book_content", "different content, same exact title")
		w := request(t, "same-title-repeat", http.MethodPost, served.Action, served.Values)
		if !strings.Contains(w.Body.String(), "\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9") || insertCount() != 1 {
			t.Fatal("Session must compare title, not body", w.Body.String())
		}
		served = checkForm(t, w.Body.String())
		visit(t, start, 1000, 0)
	})
	if t.Failed() {
		return
	}
	t.Run("empty-title-null-still-visit", func(t *testing.T) {
		start := len(policy.ledger())
		served.Values.Set("book_title", "")
		served.Values.Set("book_content", "valid content")
		w := request(t, "empty-title-null", http.MethodPost, served.Action, served.Values)
		if !strings.Contains(w.Body.String(), "\u6807\u9898\u548c\u5185\u5bb9\u4e0d\u80fd\u5c0f\u4e8e2\u4e2a\u5b57\u7b26") || insertCount() != 1 {
			t.Fatal("invalid title did not reject before insertion", w.Body.String())
		}
		checkForm(t, w.Body.String())
		visit(t, start, 1000, 0)
	})
	var count int
	wantRequests := 7
	if writeDelta {
		wantRequests = 6
	}
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM wap_link").Scan(&count); err != nil || count != 1 || requests != wantRequests {
		t.Fatal("natural Add HTTP request/row closure differs", requests, count, err)
	}
	ledger, err := json.Marshal(policy.ledger())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "native-write-ledger.json"), ledger, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("LINK_ADD_HTTP_WITNESS", h.name, "requests", requests, "insert", insertCount(), "native-id", added)
}
