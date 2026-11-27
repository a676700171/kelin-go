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
	"regexp"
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

const guestbookHTTPNativePrefix = "kelin_guestbook_http_"

var guestbookHTTPNativeTables = []string{
	"user", "fcount", "vcount", "class", "systype", "domainname", "wap2_style",
	"wap3_htmlcontent", "wap_pagemodel", "wap2_smallType", "wap2_mobile_UA", "wap_log",
	"wap2_userguessbook", "wap_message", "wap_action", "wap_banklog", "user_lock",
}

func guestbookHTTPNativeWitness(ctx context.Context, c *sql.Conn) (string, error) {
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	h := sha256.New()
	queries := []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'"}
	for _, table := range guestbookHTTPNativeTables {
		queries = append(queries, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`"+table+"`", "SELECT * FROM `"+guestbookChainSource+"`.`"+table+"`")
	}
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
			values, targets := make([]sql.NullString, len(cols)), make([]any, len(cols))
			for i := range values {
				targets[i] = &values[i]
			}
			if err := rows.Scan(targets...); err != nil {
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

type guestbookHTTPNativeGuard struct {
	name     string
	writes   []string
	failures []string
}

var guestbookHTTPNativeWriteSQL = map[string]bool{
	"INSERT INTO `wap_log` (`siteid`,`oper_userid`,`oper_nickname`,`oper_type`,`log_info`,`oper_ip`,`oper_time`) VALUES(CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),?,CAST(? AS DECIMAL(38,0)),?,?,TIMESTAMPADD(MICROSECOND,FLOOR((FLOOR((FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)*3+5)/10)*1000+150)/300)*1000,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s')))":                                                                                                                                                                                                                                                                                                   true,
	"UPDATE `user` SET `lastlogintime`=TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=29999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00')),`logintimes`=CAST(`logintimes` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expr`=CAST(`expr` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))":                                                                                                                                                                                                                                                                                           true,
	"UPDATE `fcount` SET `userid`=CAST(? AS DECIMAL(38,0)),`nickname`=?,`classid`=CAST(? AS DECIMAL(38,0)),`classname`=?,`ftime`=TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=29999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00')) WHERE CASE WHEN `fuserid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) THEN CASE WHEN `fip` IS NULL THEN 0 WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-zA-Z0-9._@ :]','c') THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY) ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END": true,
	"UPDATE `wap_action` SET `state`=CASE WHEN `numFinish`+1>=`num` THEN 1 ELSE 0 END,`numFinish`=`numFinish`+1 WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=?":                                                                                                                                                                                                                                         true,
	"UPDATE `fcount` SET `SubMoneyFlag`=? WHERE CASE WHEN `fuserid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) THEN CASE WHEN `fip` IS NULL THEN 0 WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-zA-Z0-9._@ :]','c') THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY) ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END": true,
	"UPDATE `user` SET SidTimeOut = ? WHERE siteid = ? AND userid = ?":                                                                       true,
	"INSERT INTO `wap2_userguessbook` (`siteid`,`userid`,`fromuserid`,`fromnickname`,`content`,`addtime`,`ischeck`) VALUES (?,?,?,?,?,?,?)":  true,
	"UPDATE `wap2_userguessbook` SET `siteid`=?,`userid`=?,`fromuserid`=?,`fromnickname`=?,`content`=?,`addtime`=?,`ischeck`=? WHERE `id`=?": true,
	"DELETE FROM `wap2_userguessbook` WHERE `siteid`=? AND `id`=? AND `userid`=?":                                                            true,
}

const guestbookHTTPNativePageSQL = "WITH sourceRows AS (SELECT `id`,`siteid`,`userid`,`fromuserid`,`fromnickname`,`content`,`addtime`,`ischeck` FROM `wap2_userguessbook` WHERE `ischeck`=0 AND `siteid`=? AND `userid`=? ORDER BY `id` DESC LIMIT ?), pagedRows AS (SELECT ROW_NUMBER() OVER(ORDER BY `id` DESC) AS rn,`id`,`siteid`,`userid`,`fromuserid`,`fromnickname`,`content`,`addtime`,`ischeck` FROM sourceRows) SELECT `id`,`siteid`,`userid`,`fromuserid`,`fromnickname`,`content`,`addtime`,`ischeck` FROM pagedRows WHERE rn BETWEEN ? AND ? ORDER BY rn"

var guestbookHTTPNativeReadTable = regexp.MustCompile("(?i)\\b(?:FROM|JOIN)\\s+(`?[a-zA-Z_][a-zA-Z0-9_]*`?(?:\\s*\\.\\s*`?[a-zA-Z_][a-zA-Z0-9_]*`?)?)")
var guestbookHTTPNativeStrings = regexp.MustCompile(`'(?:''|\\.|[^'\\])*'|"(?:""|\\.|[^"\\])*"`)
var guestbookHTTPNativeTokens = regexp.MustCompile("`[^`]*`|[a-zA-Z_][a-zA-Z0-9_]*|[(),]")

// The fixed readers use explicit JOINs. Reject comma table lists at each query
// depth, without confusing SELECT lists, function arguments or IN values.
func guestbookHTTPNativeCommaTables(query string) bool {
	depth := 0
	from := map[int]bool{}
	for _, token := range guestbookHTTPNativeTokens.FindAllString(query, -1) {
		switch strings.ToUpper(token) {
		case "(":
			depth++
		case ")":
			delete(from, depth)
			depth--
			if depth < 0 {
				return true
			}
		case "FROM":
			from[depth] = true
		case "WHERE", "GROUP", "ORDER", "HAVING", "LIMIT", "UNION", "EXCEPT", "INTERSECT":
			from[depth] = false
		case ",":
			if from[depth] {
				return true
			}
		}
	}
	return depth != 0
}

// This is a deliberately restricted executor for these fixed application
// queries, not a general SQL sandbox. Unknown writes must be reviewed first.
func guestbookHTTPNativeCommandAllowed(query string) bool {
	if query == "" || query == "SET SESSION information_schema_stats_expiry=0" {
		return true
	}
	if guestbookHTTPNativeWriteSQL[query] || query == guestbookHTTPNativePageSQL {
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
	for _, table := range guestbookHTTPNativeTables {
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
		table := strings.ReplaceAll(strings.ToLower(match[1]), "`", "")
		table = strings.Join(strings.Fields(table), "")
		if strings.HasPrefix(table, "information_schema.") {
			continue
		}
		if !slices.ContainsFunc(guestbookHTTPNativeTables, func(name string) bool { return strings.EqualFold(name, table) }) {
			return false
		}
	}
	return true
}

func TestGuestbookHTTPNativeCommandBoundary(t *testing.T) {
	for q := range guestbookHTTPNativeWriteSQL {
		if !guestbookHTTPNativeCommandAllowed(q) {
			t.Fatal("original fixed write refused")
		}
	}
	for _, q := range []string{
		guestbookHTTPNativePageSQL,
		"SELECT userid,nickname FROM user WHERE userid IN (?,?)",
		"SELECT CONCAT(u.userid,',from,') FROM user u JOIN fcount f ON f.userid=u.userid",
		"SELECT * FROM (SELECT userid,nickname FROM user WHERE userid IN (?,?)) u",
	} {
		if !guestbookHTTPNativeCommandAllowed(q) {
			t.Fatal("fixed reader shape refused", q)
		}
	}
	for _, q := range []string{
		strings.Replace(guestbookHTTPNativePageSQL, "FROM `wap2_userguessbook`", "FROM kelin.`wap2_userguessbook`", 1),
		"UPDATE `user` u JOIN kelin.user p ON p.userid=u.userid SET p.money=0",
		"UPDATE `user` SET money=0", "DROP DATABASE kelin", "GRANT ALL ON *.* TO 'x'",
		"SELECT * FROM kelin.user", "SELECT * FROM `kelin`.`user`", "SELECT 1 INTO OUTFILE '/tmp/x'",
		"SELECT 1; DELETE FROM user", "SELECT /* hidden */ 1", "SELECT LOAD_FILE('/tmp/x')",
		"SELECT u.userid FROM user u, kelin.user p",
		"SELECT u.userid FROM `user` u, `kelin`.`user` p",
		"SELECT * FROM user u, unknown_table p",
		"SELECT * FROM (SELECT u.userid FROM user u, kelin.user p) s",
		"SELECT * FROM (SELECT userid FROM user) u, kelin.user p",
		"SELECT * FROM user WHERE userid IN (SELECT u.userid FROM user u, kelin.user p)",
		"SELECT * FROM user u JOIN kelin\t.\tuser p ON p.userid=u.userid",
	} {
		if guestbookHTTPNativeCommandAllowed(q) {
			t.Fatal("unexpected command accepted", q)
		}
	}
}

type guestbookHTTPNativeObservedRuntime struct {
	*LegacySiteRuntime
	last error
}

func (r *guestbookHTTPNativeObservedRuntime) ServeWAPLogin(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPLogin(c)
	return r.last
}

func (r *guestbookHTTPNativeObservedRuntime) ServeWAPReferenceGuestbook(c *gin.Context) error {
	r.last = r.LegacySiteRuntime.ServeWAPReferenceGuestbook(c)
	return r.last
}

func (g *guestbookHTTPNativeGuard) check(ctx context.Context, c driver.Conn, query string) (err error) {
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
	if err := guestbookChainIdentity(ctx, c, g.name); err != nil {
		return err
	}
	if !guestbookHTTPNativeCommandAllowed(query) {
		return fmt.Errorf("unreviewed HTTP acceptance command: %s", query)
	}
	return nil
}

func (g *guestbookHTTPNativeGuard) observe(_ context.Context, _ driver.Conn, query string, _ []driver.NamedValue, result driver.Result, err error) {
	if err != nil {
		g.failures = append(g.failures, err.Error())
	}
	u := strings.ToUpper(strings.TrimSpace(query))
	if strings.HasPrefix(u, "INSERT ") || strings.HasPrefix(u, "UPDATE ") || strings.HasPrefix(u, "DELETE ") {
		if err == nil && result != nil {
			n, e := result.RowsAffected()
			if e != nil {
				g.failures = append(g.failures, e.Error())
			}
			g.writes = append(g.writes, fmt.Sprintf("%s; affected=%d", query, n))
		}
	}
}

// All request bodies/cookies go through the actual router. No Session values,
// page models, login success, action tokens or lifecycle hooks are injected.
// In-process HTTP avoids opening another listener; native SQL uses root only
// in the owned fixture schema, not the restored business actor's privileges.
func TestIsolatedReferenceGuestbookAuthenticatedHTTP(t *testing.T) {
	if os.Getenv("KELIN_GUESTBOOK_HTTP_ISOLATED") != "1" {
		t.Skip("explicit owned guestbook authenticated HTTP acceptance")
	}
	if os.Getenv("KELIN_GUESTBOOK_ACCEPT_ROOT_PASSWORD") == "" {
		t.Fatal("missing isolated credential")
	}
	const configPath = `D:\kelin-go-runtime\layout-runtime-unified-20261109.yaml`
	raw, err := os.ReadFile(configPath)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "746CD0ED2749544657F62E3D0F7419A869877D2EE160FE8CA5F04972192766E1" {
		t.Fatal("runtime config differs")
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	dc := database.LegacyCommandDriverConfig(guestbookChainConfig(""), os.Getenv("KELIN_GUESTBOOK_ACCEPT_ROOT_PASSWORD"))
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
	before, err := guestbookHTTPNativeWitness(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		t.Fatal(err)
	}
	name := guestbookHTTPNativePrefix + hex.EncodeToString(entropy[:])
	var count int
	if err := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&count); err != nil || count != 0 {
		t.Fatal("owned name not absent", err)
	}
	t.Log("CREATE_INTENT", name, "protected-before", before)
	guestbookChainExec(t, ctx, c, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci")
	t.Log("CREATED", name)
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 45*time.Second)
		defer done()
		if err := guestbookChainVerify(cleanup, c, ""); err != nil {
			t.Error("cleanup identity", err)
			return
		}
		if !strings.HasPrefix(name, guestbookHTTPNativePrefix) || len(name) != len(guestbookHTTPNativePrefix)+32 || name == guestbookChainSource {
			t.Error("unsafe cleanup name")
			return
		}
		if _, err := c.ExecContext(cleanup, "DROP DATABASE `"+name+"`"); err != nil {
			t.Error(err)
			return
		}
		if err := c.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&count); err != nil || count != 0 {
			t.Error("owned absence", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
		after, err := guestbookHTTPNativeWitness(cleanup, c)
		if err != nil || after != before {
			t.Error("protected full rows/DDL/grants changed", err, before, after)
			return
		}
		t.Log("protected-after-unchanged", after)
	}()
	for _, table := range guestbookHTTPNativeTables {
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
	g := &guestbookHTTPNativeGuard{name: name}
	db, err := database.OpenGuardedLegacyCommandPool(guestbookChainConfig(name), g.check, g.observe)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	defer func() {
		for _, write := range g.writes {
			t.Log("native-write", write)
		}
		if len(g.failures) > 0 {
			t.Error("native failures", g.failures)
		}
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
	observed := &guestbookHTTPNativeObservedRuntime{LegacySiteRuntime: runtime}
	router := Router(observed, PendingAuthenticator{}, flow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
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
		jar.SetCookies(r.URL, w.Result().Cookies())
		t.Logf("HTTP %s %s status=%d bytes=%d sha256=%x", label, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
		if w.Code != http.StatusOK {
			t.Fatalf("%s status=%d returned_error=%v body=%s", label, w.Code, observed.last, w.Body.String())
		}
		return w
	}
	login := func(member string) {
		t.Helper()
		loginPath := "/waplogin.aspx?siteid=1000&sid=-2-0-0-0-320"
		get := request("login-get-"+member, http.MethodGet, loginPath, nil)
		if !strings.Contains(get.Body.String(), `name="logname"`) {
			t.Fatal("original login form absent", get.Body.String())
		}
		post := request("login-post-"+member, http.MethodPost, loginPath, url.Values{"action": {"login"}, "logname": {member}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"bbs/userguessbook.aspx?siteid=1000&classid=0&touserid=1001"}})
		if !strings.Contains(post.Body.String(), "\u767b\u5f55\u6210\u529f") {
			t.Fatal("real login not successful", post.Body.String())
		}
	}
	login("1001")
	cloneForm := func(values url.Values) url.Values {
		result, err := url.ParseQuery(values.Encode())
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	// Read every owned guestbook row independently before/after each rejected
	// HTTP request; also reject any successful runtime write during that request.
	stock := func() string {
		t.Helper()
		rows, err := fc.QueryContext(ctx, "SELECT JSON_ARRAY(id,siteid,userid,fromuserid,fromnickname,content,addtime,ischeck) FROM wap2_userguessbook ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var records []string
		for rows.Next() {
			var value string
			if err := rows.Scan(&value); err != nil {
				t.Fatal(err)
			}
			records = append(records, value)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return strings.Join(records, "\n")
	}
	reject := func(label, path string, values url.Values, marker string) {
		t.Helper()
		before, writes := stock(), len(g.writes)
		response := request(label, http.MethodPost, path, values)
		if !strings.Contains(response.Body.String(), marker) || stock() != before || len(g.writes) != writes {
			t.Fatal("rejection response/native immutability differs", label, response.Body.String())
		}
		t.Log("REJECTED_UNCHANGED", label)
	}
	mainPath := "/bbs/userguessbook.aspx?siteid=1000&classid=0&touserid=1001"
	form := guestbookHTTPNativeForm(t, request("main-get", http.MethodGet, mainPath, nil).Body.String(), "/bbs/userguessbook.aspx")
	if form.Get("actiontoken") == "" {
		t.Fatal("rendered main token absent")
	}
	if form.Get("face") != "face" {
		t.Fatal("unexpected default face", form.Get("face"))
	}
	form.Set("content", "owned HTTP message")
	missing := cloneForm(form)
	missing.Del("actiontoken")
	reject("main-missing-token", "/bbs/userguessbook.aspx", missing, "Invalid action request.")
	request("main-add", http.MethodPost, "/bbs/userguessbook.aspx", form)
	var id, target, from int64
	var content string
	wantMain := `<a href="http://127.0.0.1:8080/bbs/userinfo.aspx?siteid=1000&amp;touserid=1001">fixture1001</a> <span class="right">11-09 12:34</span><br/>owned HTTP message`
	if err := fc.QueryRowContext(ctx, "SELECT id,userid,fromuserid,content FROM wap2_userguessbook").Scan(&id, &target, &from, &content); err != nil || target != 1001 || from != 1001 || content != wantMain {
		t.Fatal("native main insert differs", id, target, from, content, err)
	}
	reject("main-token-replay", "/bbs/userguessbook.aspx", form, "Invalid action request.")
	replyPath := fmt.Sprintf("/bbs/userguessbook_re.aspx?siteid=1000&classid=0&touserid=1001&reid=%d", id)
	reply := guestbookHTTPNativeForm(t, request("reply-get", http.MethodGet, replyPath, nil).Body.String(), "/bbs/userguessbook_re.aspx")
	reply.Set("content", "owned HTTP reply")
	missing = cloneForm(reply)
	missing.Del("actiontoken")
	reject("reply-missing-token", "/bbs/userguessbook_re.aspx", missing, "Invalid action request.")
	delPath := fmt.Sprintf("/bbs/userguessbook_del.aspx?siteid=1000&classid=0&touserid=1001&reid=%d", id)
	del := guestbookHTTPNativeForm(t, request("delete-get", http.MethodGet, delPath, nil).Body.String(), "/bbs/userguessbook_del.aspx")
	ownerJar := jar
	jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	login("1002")
	cookieID := func(j *cookiejar.Jar) string {
		u, err := url.Parse("http://127.0.0.1:8080/")
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range j.Cookies(u) {
			if c.Name == ASPNETSessionCookieName {
				return c.Value
			}
		}
		return ""
	}
	if cookieID(ownerJar) == "" || cookieID(jar) == "" || cookieID(ownerJar) == cookieID(jar) {
		t.Fatal("natural logins did not produce independent Session cookies")
	}
	// Use the owner's still-live token, then prove that it remains usable in
	// the owning Session. A consumed token alone cannot prove Session binding.
	reject("reply-other-session", "/bbs/userguessbook_re.aspx", reply, "Invalid action request.")
	reject("delete-nonowner", "/bbs/userguessbook_del.aspx", del, "\u60a8\u6ca1\u6709\u6743\u9650")
	jar = ownerJar
	request("reply-post", http.MethodPost, "/bbs/userguessbook_re.aspx", reply)
	wantReply := wantMain + `<br/>?????:owned HTTP reply <span class="right">11-09 12:34</span>`
	if err := fc.QueryRowContext(ctx, "SELECT content FROM wap2_userguessbook WHERE id=?", id).Scan(&content); err != nil || content != wantReply {
		t.Fatal("native reply differs", content, err)
	}
	reject("reply-token-replay", "/bbs/userguessbook_re.aspx", reply, "Invalid action request.")
	missing = cloneForm(del)
	missing.Del("actiontoken")
	reject("delete-missing-token", "/bbs/userguessbook_del.aspx", missing, "Invalid action request.")
	request("delete-post", http.MethodPost, "/bbs/userguessbook_del.aspx", del)
	if err := fc.QueryRowContext(ctx, "SELECT COUNT(*) FROM wap2_userguessbook").Scan(&count); err != nil || count != 0 {
		t.Fatal("native delete differs", count, err)
	}
	reject("delete-replay-absent-row", "/bbs/userguessbook_del.aspx", del, "Invalid request.")
	t.Log("actual Router/login/cookie/Session/forms/tokens/native add-reply-delete completed; no listener or business fixtures")
}

func guestbookHTTPNativeSeed(t *testing.T, ctx context.Context, c *sql.Conn) {
	t.Helper()
	version := strings.TrimSuffix(strings.Repeat("0|", 70), "|")
	for _, id := range []int{1000, 1001, 1002} {
		_, err := c.ExecContext(ctx, "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`managerlvl`,`money`,`expR`,`LoginTimes`,`LastLoginTime`,`RegTime`,`LockUser`,`SiteListFlag`,`sitetype`,`MaxFileSize`,`sitelist`,`MaxPerpage_default`,`MaxPerpage_content`,`SiteRight`,`moneyregular`,`lvlRegular`,`version`,`endTime`,`sitevip`,`isCheck`,`actionstate`,`actiontime`,`SessionTimeout`,`MailServerUserName`) VALUES (?,1000,?,? ,?,'02',10,20,10,'2026-11-09 12:32:00','2026-01-01 00:00:00',0,0,0,1000,0,10,100,'0','0',?,?, '2030-01-01 00:00:00','1',0,1,'2026-11-09 00:00:00',0,'0')", id, fmt.Sprint(id), fmt.Sprintf("fixture%d", id), legacy.MD5("guestbook-http-fixture"), version, version)
		if err != nil {
			t.Fatal("owned user fixture", err)
		}
	}
	guestbookChainExec(t, ctx, c, "UPDATE `user` SET managerlvl='00' WHERE userid=1000")
	for i, id := range []int{0, 1001, 1002} {
		_, err := c.ExecContext(ctx, "INSERT INTO fcount (fid,fuserid,userid,fip,ftime,nickname,classid,classname,fuser,fsystem,fwindows,furl,SubMoneyFlag,HangBiaoShi) VALUES (?,1000,?,'127.0.0.1','2026-11-09 12:32:00','fixture',0,'before','1000','agent','os','','',0)", i+1, id)
		if err != nil {
			t.Fatal("owned online fixture", err)
		}
	}
}

func guestbookHTTPNativeForm(t *testing.T, body, path string) url.Values {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	values := url.Values{}
	matches := 0
	attr := func(n *html.Node, key string) string {
		for _, a := range n.Attr {
			if a.Key == key {
				return a.Val
			}
		}
		return ""
	}
	var visit func(*html.Node, bool)
	visit = func(n *html.Node, inside bool) {
		if n.Type == html.ElementNode && n.Data == "form" {
			u, e := url.Parse(attr(n, "action"))
			inside = e == nil && u.Path == path
			if inside {
				if u.String() != "http://127.0.0.1:8080"+path || !strings.EqualFold(attr(n, "method"), "post") {
					t.Fatal("original form origin/query/method differs", attr(n, "action"), attr(n, "method"))
				}
				matches++
			}
		}
		if inside && n.Type == html.ElementNode && n.Data == "input" && strings.EqualFold(attr(n, "type"), "hidden") {
			values.Add(attr(n, "name"), attr(n, "value"))
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child, inside)
		}
	}
	visit(doc, false)
	if matches != 1 || values.Get("actiontoken") == "" {
		t.Fatal("expected exactly one original token-bearing form", path, matches, body)
	}
	return values
}
