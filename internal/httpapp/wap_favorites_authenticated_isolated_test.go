package httpapp

import (
	"context"
	"crypto/rand"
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
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"golang.org/x/net/html"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

const favoritesHTTPNativePrefix = "kelin_favorites_http_"

var favoritesHTTPNativeTables = []string{
	"user", "fcount", "vcount", "class", "systype", "domainname", "wap2_style",
	"wap3_htmlcontent", "wap_pagemodel", "wap2_smallType", "wap2_mobile_UA", "wap_log",
	"wap_message", "wap_action", "wap_banklog", "user_lock", "favdetail", "favsubject",
}

var favoritesHTTPNativeWrites = map[string]bool{
	"INSERT INTO `favdetail` (`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?)":                           true,
	"INSERT INTO `favsubject` (`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`HangBiaoShi`) VALUES (?,?,?,?,?,?)":                       true,
	"UPDATE `favdetail` SET `siteid`=?,`userid`=?,`favtypeid`=?,`title`=?,`url`=?,`adddate`=?,`HangBiaoShi`=? WHERE `id`=?":                          true,
	"UPDATE `favsubject` SET `siteid`=?,`userid`=?,`subjectname`=?,`subjectlognum`=?,`ordernum`=?,`HangBiaoShi`=? WHERE `id`=?":                      true,
	"DELETE FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))":        true,
	"DELETE FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) AND `favtypeid`=CAST(? AS DECIMAL(38,0))": true,
	"DELETE FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))":                                          true,
	"DELETE FROM `favsubject` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))":       true,
	"DELETE FROM `favsubject` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))":                                         true,
}

func favoritesHTTPNativeCommandAllowed(query string) bool {
	if query == "" || query == "SET SESSION information_schema_stats_expiry=0" || favoritesHTTPNativeWrites[query] {
		return true
	}
	// Reuse only already reviewed login/Visit commands, never guestbook writes.
	if guestbookHTTPNativeWriteSQL[query] && !strings.Contains(query, "`wap2_userguessbook`") {
		return true
	}
	u := strings.ToUpper(strings.TrimSpace(query))
	for _, forbidden := range []string{";", "/*", "--", "#", " INTO ", " FOR UPDATE", " LOCK ", "OUTFILE", "DUMPFILE", "LOAD_FILE", "GET_LOCK", "RELEASE_LOCK"} {
		if strings.Contains(u, forbidden) {
			return false
		}
	}
	if u == "SHOW GRANTS" || u == "SHOW GRANTS FOR CURRENT_USER" || u == "SHOW GRANTS FOR CURRENT_USER()" {
		return true
	}
	for _, table := range favoritesHTTPNativeTables {
		if strings.EqualFold(query, "SHOW CREATE TABLE `"+table+"`") {
			return true
		}
	}
	if !strings.HasPrefix(u, "SELECT ") {
		return false
	}
	read := guestbookHTTPNativeStrings.ReplaceAllString(query, "''")
	if guestbookHTTPNativeCommaTables(read) {
		return false
	}
	for _, match := range guestbookHTTPNativeReadTable.FindAllStringSubmatch(read, -1) {
		table := strings.Join(strings.Fields(strings.ReplaceAll(strings.ToLower(match[1]), "`", "")), "")
		if strings.HasPrefix(table, "information_schema.") {
			continue
		}
		if !slices.ContainsFunc(favoritesHTTPNativeTables, func(name string) bool { return strings.EqualFold(name, table) }) {
			return false
		}
	}
	return true
}

func favoritesSearchHTTPCommandAllowed(query string) bool {
	return !favoritesHTTPNativeWrites[query] && favoritesHTTPNativeCommandAllowed(query)
}

type favoritesHTTPNativeGuard struct {
	guestbookHTTPNativeGuard
	favoriteWrites int
	searchOnly     bool
	queries        []string
}

func (g *favoritesHTTPNativeGuard) check(ctx context.Context, c driver.Conn, query string) (err error) {
	defer func() {
		if err != nil {
			g.failures = append(g.failures, err.Error())
		}
	}()
	if query == "" {
		for _, q := range []string{"SET SESSION time_zone='+08:00'", "SET SESSION sql_mode='" + guestbookChainStrict + "'", fmt.Sprintf("SET SESSION timestamp=%d", guestbookChainNow.Unix())} {
			if _, err := c.(driver.ExecerContext).ExecContext(ctx, q, nil); err != nil {
				return err
			}
		}
	}
	if !strings.HasPrefix(g.name, favoritesHTTPNativePrefix) || len(g.name) != len(favoritesHTTPNativePrefix)+32 {
		return errors.New("invalid owned favorites database")
	}
	if err := guestbookChainIdentity(ctx, c, g.name); err != nil {
		return err
	}
	if !favoritesHTTPNativeCommandAllowed(query) {
		return fmt.Errorf("unreviewed favorites HTTP command: %s", query)
	}
	if g.searchOnly && !favoritesSearchHTTPCommandAllowed(query) {
		return errors.New("favorites DML forbidden in search-only HTTP acceptance")
	}
	if g.searchOnly {
		g.queries = append(g.queries, query)
	}
	return nil
}

func (g *favoritesHTTPNativeGuard) observe(ctx context.Context, c driver.Conn, query string, args []driver.NamedValue, result driver.Result, err error) {
	g.guestbookHTTPNativeGuard.observe(ctx, c, query, args, result, err)
	if err == nil && result != nil && favoritesHTTPNativeWrites[query] {
		g.favoriteWrites++
	}
}

func TestFavoritesHTTPNativeCommandBoundary(t *testing.T) {
	for query := range favoritesHTTPNativeWrites {
		if !favoritesHTTPNativeCommandAllowed(query) {
			t.Fatal("reviewed writer rejected", query)
		}
	}
	for _, query := range []string{
		"DELETE FROM favdetail", "DELETE FROM `favdetail` WHERE `id`=?", "UPDATE user SET money=0",
		"DROP DATABASE anything", "CREATE TABLE example (id int)", "GRANT ALL ON *.* TO root",
		"SELECT * FROM `" + guestbookChainSource + "`.`favdetail`", "SELECT * FROM mysql.user",
		"SELECT * FROM favdetail, mysql.user", "SELECT * FROM favsubject JOIN other.user ON 1=1",
		"SELECT * FROM favdetail; DELETE FROM favdetail", "SELECT * FROM favdetail INTO OUTFILE 'x'",
		"SELECT * FROM wap2_userguessbook", "DELETE FROM `wap2_userguessbook` WHERE `siteid`=? AND `id`=? AND `userid`=?",
	} {
		if favoritesHTTPNativeCommandAllowed(query) {
			t.Fatal("unreviewed command admitted", query)
		}
	}
}

func favoritesHTTPNativeWitness(ctx context.Context, c *sql.Conn) (string, error) {
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	h := sha256.New()
	queries := []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'"}
	for _, table := range favoritesHTTPNativeTables {
		queries = append(queries, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`"+table+"`", "SELECT * FROM `"+guestbookChainSource+"`.`"+table+"`")
	}
	queries = append(queries, "SELECT EVENT_OBJECT_TABLE,COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='"+guestbookChainSource+"' AND EVENT_OBJECT_TABLE IN ('favdetail','favsubject') GROUP BY EVENT_OBJECT_TABLE")
	for _, query := range queries {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return "", err
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return "", err
		}
		var records []string
		for rows.Next() {
			values, dest := make([]sql.NullString, len(cols)), make([]any, len(cols))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				return "", err
			}
			b, err := json.Marshal(values)
			if err != nil {
				rows.Close()
				return "", err
			}
			records = append(records, fmt.Sprintf("%x", sha256.Sum256(b)))
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return "", err
		}
		slices.Sort(records)
		b, err := json.Marshal([]any{query, cols, records})
		if err != nil {
			return "", err
		}
		h.Write(b)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), tx.Rollback()
}

type favoritesHTTPNativeRuntime struct {
	*LegacySiteRuntime
	last error
}

func (r *favoritesHTTPNativeRuntime) ServeWAPLogin(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPLogin(c)
	return r.last
}
func (r *favoritesHTTPNativeRuntime) ServeWAPMyFavorites(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPMyFavorites(c)
	return r.last
}
func (r *favoritesHTTPNativeRuntime) ServeWAPFavoritesList(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPFavoritesList(c)
	return r.last
}
func (r *favoritesHTTPNativeRuntime) ServeWAPFavoritesAdd(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPFavoritesAdd(c)
	return r.last
}
func (r *favoritesHTTPNativeRuntime) ServeWAPFavoritesChange(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPFavoritesChange(c)
	return r.last
}
func (r *favoritesHTTPNativeRuntime) ServeWAPFavoritesDelete(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPFavoritesDelete(c)
	return r.last
}
func (r *favoritesHTTPNativeRuntime) ServeWAPFavoritesAdmin(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPFavoritesAdmin(c)
	return r.last
}
func (r *favoritesHTTPNativeRuntime) ServeWAPFavoritesAdminMod(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPFavoritesAdminMod(c)
	return r.last
}
func (r *favoritesHTTPNativeRuntime) ServeWAPFavoritesSubjectDelete(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPFavoritesSubjectDelete(c)
	return r.last
}

func favoritesHTTPNativeAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func favoritesHTTPNativeForm(t *testing.T, body, path string, formName ...string) url.Values {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	values, matches := url.Values{}, 0
	var visit func(*html.Node, bool)
	visit = func(n *html.Node, inside bool) {
		if n.Type == html.ElementNode && n.Data == "form" {
			u, err := url.Parse(favoritesHTTPNativeAttr(n, "action"))
			inside = err == nil && u.Path == path && (len(formName) == 0 || favoritesHTTPNativeAttr(n, "name") == formName[0])
			if inside {
				if u.String() != "http://127.0.0.1:8080"+path || !strings.EqualFold(favoritesHTTPNativeAttr(n, "method"), "post") {
					t.Fatal("form target/method differs", u, favoritesHTTPNativeAttr(n, "method"), favoritesHTTPNativeAttr(n, "name"))
				}
				matches++
			}
		}
		if inside && n.Type == html.ElementNode && n.Data == "input" && strings.EqualFold(favoritesHTTPNativeAttr(n, "type"), "hidden") {
			values.Add(favoritesHTTPNativeAttr(n, "name"), favoritesHTTPNativeAttr(n, "value"))
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child, inside)
		}
	}
	visit(doc, false)
	if matches != 1 || values.Get("action") == "" || values.Get("sid") == "" || values.Has("actiontoken") {
		t.Fatal("original favorites form fields differ", path, matches, values, body)
	}
	return values
}

func favoritesHTTPNativeLink(t *testing.T, body, path, action string) string {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var links []string
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			u, err := url.Parse(favoritesHTTPNativeAttr(n, "href"))
			if err == nil && u.Path == path && u.Query().Get("action") == action {
				if u.Scheme != "http" || u.Host != "127.0.0.1:8080" || u.Query().Get("sid") == "" {
					t.Fatal("confirmation origin/SID differs", u)
				}
				links = append(links, u.RequestURI())
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	if len(links) != 1 {
		t.Fatal("expected one original confirmation", path, action, links, body)
	}
	return links[0]
}

// Natural login, real router/controllers/renderers and owned native SQL only.
// No injected Session, page hooks, fake success or additional network listener.
func TestIsolatedFavoritesAuthenticatedHTTP(t *testing.T) {
	if os.Getenv("KELIN_FAVORITES_HTTP_ISOLATED") != "1" {
		t.Skip("explicit owned favorites HTTP acceptance")
	}
	runFavoritesAuthenticatedHTTP(t, false)
}

func TestIsolatedFavoritesSearchHTTP(t *testing.T) {
	if os.Getenv("KELIN_FAVORITES_SEARCH_HTTP_ISOLATED") != "1" {
		t.Skip("explicit owned favorites search HTTP acceptance")
	}
	runFavoritesAuthenticatedHTTP(t, true)
}

func runFavoritesAuthenticatedHTTP(t *testing.T, searchOnly bool) {
	if os.Getenv("KELIN_FAVORITES_ACCEPT_ROOT_PASSWORD") == "" {
		t.Fatal("missing isolated credential")
	}
	const configPath = `D:\kelin-go-runtime\layout-runtime-unified-20261109.yaml`
	raw, err := os.ReadFile(configPath)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "746CD0ED2749544657F62E3D0F7419A869877D2EE160FE8CA5F04972192766E1" {
		t.Fatal("runtime config differs", err)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	ownedConfig := func(name string) config.MySQL {
		c := guestbookChainConfig(name)
		c.PasswordEnv = "KELIN_FAVORITES_ACCEPT_ROOT_PASSWORD"
		return c
	}
	dc := database.LegacyCommandDriverConfig(ownedConfig(""), os.Getenv("KELIN_FAVORITES_ACCEPT_ROOT_PASSWORD"))
	dc.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'" + guestbookChainStrict + "'"}
	connector, err := mysql.NewConnector(dc)
	if err != nil {
		t.Fatal(err)
	}
	control := sql.OpenDB(connector)
	defer control.Close()
	c, err := control.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := guestbookChainVerify(ctx, c, ""); err != nil {
		t.Fatal(err)
	}
	before, err := favoritesHTTPNativeWitness(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		t.Fatal(err)
	}
	name := favoritesHTTPNativePrefix + hex.EncodeToString(entropy[:])
	var count int
	if err := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&count); err != nil || count != 0 {
		t.Fatal("owned name not absent", err)
	}
	t.Log("CREATE_INTENT", name, "protected-before", before)
	var createErr error
	// Register before CREATE: a committed DDL may lose its acknowledgement.
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 45*time.Second)
		defer done()
		cc, err := control.Conn(cleanup)
		if err != nil {
			t.Error("cleanup connection", err)
			return
		}
		defer cc.Close()
		if err := guestbookChainVerify(cleanup, cc, ""); err != nil {
			t.Error("cleanup identity", err)
			return
		}
		if !strings.HasPrefix(name, favoritesHTTPNativePrefix) || len(name) != len(favoritesHTTPNativePrefix)+32 || name == guestbookChainSource {
			t.Error("unsafe owned cleanup")
			return
		}
		if err := cc.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&count); err != nil {
			t.Error("cleanup presence", err)
			return
		}
		if count != 0 {
			var serverError *mysql.MySQLError
			if errors.As(createErr, &serverError) {
				// An explicit server rejection is not evidence that we created it.
				t.Error("CREATE rejected but nonce exists; ownership unproved, left untouched", name, createErr)
				return
			}
			if _, err := cc.ExecContext(cleanup, "DROP DATABASE `"+name+"`"); err != nil {
				t.Error(err)
				return
			}
		}
		if err := cc.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&count); err != nil || count != 0 {
			t.Error("owned absence", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
		after, err := favoritesHTTPNativeWitness(cleanup, cc)
		if err != nil || after != before {
			t.Error("protected rows/DDL/grants/triggers changed", before, after, err)
			return
		}
		t.Log("protected-after-unchanged", after)
	}()
	_, createErr = c.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci")
	if createErr != nil {
		t.Fatal("CREATE failed; registered cleanup will resolve owned presence", createErr)
	}
	t.Log("CREATED", name)
	for _, table := range favoritesHTTPNativeTables {
		guestbookChainExec(t, ctx, c, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+guestbookChainSource+"`.`"+table+"`")
	}
	odc := dc.Clone()
	odc.DBName = name
	oc, err := mysql.NewConnector(odc)
	if err != nil {
		t.Fatal(err)
	}
	fixture := sql.OpenDB(oc)
	defer fixture.Close()
	fc, err := fixture.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer fc.Close()
	if err := guestbookChainVerify(ctx, fc, name); err != nil {
		t.Fatal(err)
	}
	guestbookHTTPNativeSeed(t, ctx, fc)
	if searchOnly {
		// Match the captured native caller's two-digit owner, in this owned DB only.
		guestbookChainExec(t, ctx, fc, "UPDATE `user` SET userid=42,username='42',nickname='fixture42' WHERE userid=1001")
		guestbookChainExec(t, ctx, fc, "UPDATE fcount SET userid=42 WHERE userid=1001")
	}
	g := &favoritesHTTPNativeGuard{guestbookHTTPNativeGuard: guestbookHTTPNativeGuard{name: name}, searchOnly: searchOnly}
	db, err := database.OpenGuardedLegacyCommandPool(ownedConfig(name), g.check, g.observe)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if searchOnly {
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
	}
	defer func() {
		for _, write := range g.writes {
			t.Log("native-write", write)
		}
		if len(g.failures) > 0 {
			t.Error("native failures", g.failures)
		}
		t.Log("completed-favorites-DML", g.favoriteWrites)
	}()
	culture, err := clrculture.LoadFile(cfg.Legacy.CultureResource)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal(err)
	}
	statics, err := NewWAPPageStatics(settings)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	licensePath := cfg.SelfLicense.StateFile
	if !filepath.IsAbs(licensePath) {
		licensePath = filepath.Join(filepath.Dir(configPath), licensePath)
	}
	licenses, err := licensing.OpenAuthority(licensePath, cfg.SelfLicense.TrustedPublicKey, false)
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return guestbookChainNow }
	users := repository.Users{DB: db, Timeout: 20 * time.Second}
	bll := repository.NewWAPBLLRuntimeWithCommands(users, db, now)
	flow := LegacyFlow{Users: users, MobileUAs: repository.MobileUAs{DB: db, Timeout: 20 * time.Second}, WAPSettings: settings, WAPStatics: statics, WAPBLL: bll, Culture: culture, Sessions: sessions, Now: now, TickCount: legacy.EnvironmentTickCount, SelfLicenses: licenses, OfficialDomain: cfg.Branding.OfficialDomain, LatestLayoutOnly: true, LayoutVersion: cfg.Server.LayoutVersion, ReferencePostTemplate: true, UnifiedPageStyle: cfg.Server.UnifiedPageStyle}
	flow.WAPCache = NewWAPCacheRuntime(settings, bll, now, culture)
	runtime, err := NewLegacySiteRuntime(flow)
	if err != nil {
		t.Fatal(err)
	}
	observed := &favoritesHTTPNativeRuntime{LegacySiteRuntime: runtime}
	router := Router(observed, PendingAuthenticator{}, flow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	lastSearchBody := ""
	t.Cleanup(func() {
		if searchOnly && t.Failed() && lastSearchBody != "" {
			t.Log("FAILED_SEARCH_LAST_RESPONSE", lastSearchBody)
		}
	})
	request := func(label, method, path string, values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(values.Encode()))
		r.RemoteAddr = "127.0.0.1:30000"
		r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
		if method == http.MethodPost {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		}
		for _, cookie := range jar.Cookies(r.URL) {
			r.AddCookie(cookie)
		}
		r = r.WithContext(context.WithValue(ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
		w := httptest.NewRecorder()
		observed.last = nil
		router.ServeHTTP(w, r)
		if searchOnly {
			lastSearchBody = w.Body.String()
		}
		jar.SetCookies(r.URL, w.Result().Cookies())
		requests++
		t.Logf("HTTP %s %s status=%d bytes=%d sha256=%x", label, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
		if w.Code != 200 || observed.last != nil || len(g.failures) != 0 {
			t.Fatalf("%s status=%d error=%v native=%v body=%s", label, w.Code, observed.last, g.failures, w.Body.String())
		}
		return w
	}
	login := func(member string) {
		path := "/waplogin.aspx?siteid=1000&sid=-2-0-0-0-320"
		if searchOnly {
			path = "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320"
		}
		get := request("login-get-"+member, http.MethodGet, path, nil)
		if !strings.Contains(get.Body.String(), `name="logname"`) {
			t.Fatal("original login form absent")
		}
		post := request("login-post-"+member, http.MethodPost, path, url.Values{"action": {"login"}, "logname": {member}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"bbs/myfav.aspx?siteid=1000&classid=0"}})
		if !strings.Contains(post.Body.String(), "\u767b\u5f55\u6210\u529f") {
			t.Fatal("natural login not successful", post.Body.String())
		}
	}
	if searchOnly {
		favoritesSearchHTTPScenario(t, ctx, fc, db, g, request, login)
		t.Log("NATIVE_SEARCH_HTTP_COMPLETE", requests, "requests; search-only favorites, natural login and production pool; no business mutation or listener")
		return
	}
	entry := func(path string) string { return path + "?siteid=1000&classid=0" }
	createSubject := func(member int64, title string, order int) int64 {
		path := "/bbs/myfav_admin.aspx"
		form := favoritesHTTPNativeForm(t, request("subject-form", http.MethodGet, entry(path), nil).Body.String(), path)
		form.Set("subjectname", title)
		form.Set("ordernum", fmt.Sprint(order))
		post := request("subject-add", http.MethodPost, path, form)
		if !strings.Contains(post.Body.String(), title) || !strings.Contains(post.Body.String(), "\u6dfb\u52a0\u6210\u529f\uff01") {
			t.Fatal("new category not rendered", post.Body.String())
		}
		favoritesHTTPNativeForm(t, post.Body.String(), path)
		var id, gotOrder, logs, hang int64
		if err := fc.QueryRowContext(ctx, "SELECT id,ordernum,subjectlognum,HangBiaoShi FROM favsubject WHERE siteid=1000 AND userid=? AND subjectname=?", member, title).Scan(&id, &gotOrder, &logs, &hang); err != nil || gotOrder != int64(order) || logs != 0 || hang != 0 {
			t.Fatal("category native row differs", err, id, gotOrder, logs, hang)
		}
		return id
	}
	createDetail := func(member, category int64, title, storedTitle string) int64 {
		path := "/bbs/favlist_add.aspx"
		form := favoritesHTTPNativeForm(t, request("detail-form", http.MethodGet, entry(path)+"&favtypeid="+fmt.Sprint(category), nil).Body.String(), path)
		form.Set("title", title)
		form.Set("url", "bbs/book_view.aspx?siteid=1000&id=568")
		form.Set("favtypeid", fmt.Sprint(category))
		post := request("detail-add", http.MethodPost, path, form)
		if !strings.Contains(post.Body.String(), "\u6dfb\u52a0\u6210\u529f\uff01") || strings.Contains(post.Body.String(), `action="http://127.0.0.1:8080`+path+`"`) {
			t.Fatal("Add success/form visibility differs", post.Body.String())
		}
		var id, cat, hang int64
		var link, date string
		if err := fc.QueryRowContext(ctx, "SELECT id,favtypeid,url,DATE_FORMAT(adddate,'%Y-%m-%d %H:%i:%s'),HangBiaoShi FROM favdetail WHERE siteid=1000 AND userid=? AND title=?", member, storedTitle).Scan(&id, &cat, &link, &date, &hang); err != nil || cat != category || link != "bbs/book_view.aspx?siteid=1000&amp;id=568" || date != "2026-11-09 12:34:00" || hang != 0 {
			t.Fatal("detail native row differs", err, id, cat, link, date, hang)
		}
		return id
	}
	stock := func(tables ...string) string {
		var records []string
		if len(tables) == 0 {
			tables = []string{"favdetail", "favsubject"}
		}
		for _, table := range tables {
			rows, err := fc.QueryContext(ctx, "SELECT * FROM `"+table+"` ORDER BY id")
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
				records = append(records, table+":"+string(b))
			}
			if err := errors.Join(rows.Err(), rows.Close()); err != nil {
				t.Fatal(err)
			}
		}
		return strings.Join(records, "\n")
	}
	assertCount := func(table string, member int64, want int) {
		if err := fc.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"` WHERE siteid=1000 AND userid=?", member).Scan(&count); err != nil || count != want {
			t.Fatal(table, member, count, want, err)
		}
	}
	deleteConfirm := func(path, action string, id, category int64) {
		get := request("delete-confirm", http.MethodGet, entry(path)+fmt.Sprintf("&action=%s&id=%d&favtypeid=%d&page=1", action, id, category), nil)
		link := favoritesHTTPNativeLink(t, get.Body.String(), path, "go"+action)
		post := request("delete-action", http.MethodGet, link, nil)
		if !strings.Contains(post.Body.String(), "\u5220\u9664\u6210\u529f") {
			t.Fatal("delete result differs", post.Body.String())
		}
	}
	login("1001")
	request("home-empty", http.MethodGet, entry("/bbs/myfav.aspx"), nil)
	first, second := createSubject(1001, "owned one", 7), createSubject(1001, "owned two", 3)
	modPath := "/bbs/myfav_admin_mod.aspx"
	form := favoritesHTTPNativeForm(t, request("subject-mod-form", http.MethodGet, entry(modPath)+fmt.Sprintf("&action=mod&id=%d", first), nil).Body.String(), modPath)
	form.Set("subjectname", "owned renamed")
	form.Set("ordernum", "2")
	modResult := request("subject-mod", http.MethodPost, modPath, form)
	if !strings.Contains(modResult.Body.String(), "\u4fee\u6539\u6210\u529f\uff01") || strings.Contains(modResult.Body.String(), `action="http://127.0.0.1:8080`+modPath+`"`) {
		t.Fatal("AdminMod success/form visibility differs", modResult.Body.String())
	}
	var title string
	var number int64
	if err := fc.QueryRowContext(ctx, "SELECT subjectname,ordernum FROM favsubject WHERE id=?", first).Scan(&title, &number); err != nil || title != "owned renamed" || number != 2 {
		t.Fatal(title, number, err)
	}
	id := createDetail(1001, first, "owned first", "owned first")
	for _, path := range []string{entry("/bbs/myfav.aspx"), entry("/bbs/favlist.aspx") + fmt.Sprintf("&favtypeid=%d", first)} {
		body := request("populated-list", http.MethodGet, path, nil).Body.String()
		if !strings.Contains(body, "owned first") {
			t.Fatal("native row absent from rendered list", body)
		}
	}
	changePath := "/bbs/favlist_change.aspx"
	change := favoritesHTTPNativeForm(t, request("transfer-form", http.MethodGet, entry(changePath)+fmt.Sprintf("&action=mod&id=%d&favtypeid=%d&page=3", id, first), nil).Body.String(), changePath)
	change.Set("tofavtypeid", fmt.Sprint(second))
	changed := request("transfer", http.MethodPost, changePath, change)
	favoritesHTTPNativeForm(t, changed.Body.String(), changePath)
	if !strings.Contains(changed.Body.String(), "\u8f6c\u79fb\u6210\u529f\uff01") || !strings.Contains(changed.Body.String(), fmt.Sprintf("favtypeid=%d&amp;page=3&amp;sid=", first)) || !strings.Contains(changed.Body.String(), fmt.Sprintf("favtypeid=%d&amp;page=1&amp;sid=", second)) {
		t.Fatal("Change success/form/return pages differ", changed.Body.String())
	}
	if err := fc.QueryRowContext(ctx, "SELECT favtypeid FROM favdetail WHERE id=?", id).Scan(&number); err != nil || number != second {
		t.Fatal("transfer", number, err)
	}
	detailsBeforeCategoryDelete := stock("favdetail")
	deleteConfirm("/bbs/myfav_admin_del.aspx", "del", second, 0)
	if err := fc.QueryRowContext(ctx, "SELECT COUNT(*) FROM favsubject WHERE id=?", second).Scan(&count); err != nil || count != 0 || stock("favdetail") != detailsBeforeCategoryDelete {
		t.Fatal("category delete effect/no-cascade differs", count, err)
	}
	assertCount("favdetail", 1001, 1)
	if err := fc.QueryRowContext(ctx, "SELECT favtypeid FROM favdetail WHERE id=?", id).Scan(&number); err != nil || number != second {
		t.Fatal("category delete cascaded/recounted", err, number)
	}
	request("all-with-orphan-category", http.MethodGet, entry("/bbs/favlist.aspx")+"&favtypeid=0", nil)
	deleteConfirm("/bbs/favlist_del.aspx", "del", id, 0)
	assertCount("favdetail", 1001, 0)
	// Original KL_In includes delete and the captured regex replacement is '*'.
	removedID := createDetail(1001, first, "owned category delete", "owned category *")
	keptID := createDetail(1001, 0, "owned keep until clear", "owned keep until clear")
	deleteConfirm("/bbs/favlist_del.aspx", "delall", 0, first)
	assertCount("favdetail", 1001, 1)
	if err := fc.QueryRowContext(ctx, "SELECT COUNT(*) FROM favdetail WHERE id=?", removedID).Scan(&count); err != nil || count != 0 {
		t.Fatal("category-filtered delete retained target", count, err)
	}
	if err := fc.QueryRowContext(ctx, "SELECT title,favtypeid FROM favdetail WHERE id=? AND userid=1001", keptID).Scan(&title, &number); err != nil || title != "owned keep until clear" || number != 0 {
		t.Fatal("category-filtered delete changed survivor", title, number, err)
	}
	deleteConfirm("/bbs/favlist_del.aspx", "delall", 0, 0)
	assertCount("favdetail", 1001, 0)
	ownerJar := jar
	jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	login("1002")
	urlOrigin, err := url.Parse("http://127.0.0.1:8080/")
	if err != nil {
		t.Fatal(err)
	}
	cookieID := func(j *cookiejar.Jar) string {
		for _, c := range j.Cookies(urlOrigin) {
			if c.Name == ASPNETSessionCookieName {
				return c.Value
			}
		}
		return ""
	}
	if cookieID(ownerJar) == "" || cookieID(jar) == "" || cookieID(ownerJar) == cookieID(jar) {
		t.Fatal("natural logins lack distinct sessions")
	}
	otherSubject := createSubject(1002, "owned other member", 1)
	otherDetail := createDetail(1002, otherSubject, "owned other detail", "owned other detail")
	jar = ownerJar
	beforeReject, writes := stock(), g.favoriteWrites
	denied := request("nonowner-subject-mod", http.MethodPost, entry(modPath)+fmt.Sprintf("&id=%d", otherSubject), url.Values{"action": {"gomod"}, "subjectname": {"must not save"}, "ordernum": {"9"}})
	if stock() != beforeReject || g.favoriteWrites != writes || strings.Contains(denied.Body.String(), `name="subjectname"`) {
		t.Fatal("AdminMod owner End failed")
	}
	deleteConfirm("/bbs/favlist_del.aspx", "del", otherDetail, 0)
	if stock() != beforeReject || g.favoriteWrites != writes+1 {
		t.Fatal("scoped nonowner delete mutated rows or skipped original command")
	}
	deleteConfirm("/bbs/myfav_admin_del.aspx", "delall", 0, 0)
	assertCount("favsubject", 1001, 0)
	assertCount("favsubject", 1002, 1)
	assertCount("favdetail", 1002, 1)
	t.Log("NATIVE_HTTP_COMPLETE", requests, "requests; all eight favorites pages, natural login/forms and owned native writes; no business mutation or listener")
}
