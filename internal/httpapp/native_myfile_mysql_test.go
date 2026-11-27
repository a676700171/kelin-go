package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Only site/class selection and presentation are test producers. SID merge,
// account identity, daily password gate, counters, bank writes and HTTP render
// use their real native Go implementations; no legacy Page/Session SID facade.
type nativeMyFileMySQLFixture struct {
	db         *sql.DB
	identity   auth.NativeMemberIdentityService
	counts     repository.NativeMyFileCountsRepository
	bank       auth.NativeMemberBankInterestService
	service    NativeMyFileService
	mu         sync.Mutex
	now        time.Time
	badView    bool
	trace      []string
	lastResult frontend.MyFileResult
	lastError  error
	lastCounts *repository.NativeMyFileCounts
	lastBank   *auth.NativeMemberBankResult
}

func (f *nativeMyFileMySQLFixture) clock() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.now }
func (f *nativeMyFileMySQLFixture) mark(stage string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trace = append(f.trace, stage)
}
func (f *nativeMyFileMySQLFixture) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trace = nil
	f.lastResult = frontend.MyFileResult{}
	f.lastError = nil
	f.lastCounts = nil
	f.lastBank = nil
}

func (f *nativeMyFileMySQLFixture) PrepareNativeMyFilePage(ctx context.Context, r *http.Request, values legacy.RequestValues, _ *ASPNETSession) (NativeMyFilePage, error) {
	f.mark("page")
	filter := legacy.NativeMemberInputFilter{HasSite: true}
	site, err := legacy.NativeMemberRequestValue(values, "siteid", filter)
	if err != nil {
		return NativeMyFilePage{}, err
	}
	class, err := legacy.NativeMemberRequestValue(values, "classid", filter)
	if err != nil {
		return NativeMyFilePage{}, err
	}
	if site.String() != "1000" || class.String() != "0" {
		return NativeMyFilePage{}, errors.New("test-only site/class selection unavailable")
	}
	requestSID, err := legacy.NativeMemberRequestValue(values, "sid", filter)
	if err != nil {
		return NativeMyFilePage{}, err
	}
	name := "sid" + strings.SplitN(r.Host, ".", 2)[0]
	var cookieSID legacy.Text
	if cookie, err := r.Cookie(name); err == nil {
		cookieSID, err = filter.ToHtm(legacy.TextFromString(cookie.Value))
		if err != nil {
			return NativeMyFilePage{}, err
		}
	}
	merged, err := auth.MergeNativeMemberSID(requestSID, cookieSID)
	if err != nil {
		return NativeMyFilePage{}, err
	}
	state := auth.SIDReadState{SIDTemp: merged.SID, SiteID: site, SID1: legacy.Text{}, Ver: legacy.TextFromString("5"), CS: legacy.TextFromString("0"), Lang: legacy.TextFromString("0"), MyUA: legacy.TextFromString("0"), Width: legacy.TextFromString("320"), UserID: legacy.TextFromString("0")}
	if err := auth.ReadNativeMemberSIDFields(&state); err != nil {
		return NativeMyFilePage{}, err
	}
	version := make([]string, 68)
	version[54] = "1"
	page := NativeMyFilePage{Context: frontend.PageContext{SiteID: site.String(), ClassID: class.String(), SID: merged.SID.String(), SiteName: "Owned MyFile fixture", Lang: state.Lang.String()},
		Site:   &auth.SiteInfo{UserID: 1000, SiteName: "Owned MyFile fixture", Nickname: "owned-site", Version: strings.Join(version, "|"), LvlRegular: "0|0|0|0|0|0|0|7"},
		Access: NativeMemberLoginAllowed, Filter: filter, ClientIP: "127.0.0.1"}
	if merged.WriteCookie {
		page.SetCookies = []string{(legacy.SIDCookie{Name: name, Value: merged.CookieValue.String()}).Header()}
	}
	verified, err := f.identity.Verify(ctx, 1000, state.SID1)
	if err != nil {
		return NativeMyFilePage{}, err
	}
	f.mark("identity:" + string(verified.Outcome))
	if verified.Outcome == auth.NativeMemberIdentityAnonymous {
		return page, nil
	}
	if verified.Outcome != auth.NativeMemberIdentityConfirmed {
		page.Access, page.DenialMessage = NativeMemberLoginDenied, string(verified.Outcome)
		return page, nil
	}
	page.Identity = verified.Member
	record := verified.Member.Record()
	u := &auth.UserInfo{SiteID: record.SiteID, UserID: record.UserID, LockUser: record.LockUser, Password: record.Password.String(), ManagerLevel: record.ManagerLevel.String(), SIDTimeOut: record.SIDTimeOut.String()}
	// This is a scoped test-only hydration query, not a full PageWap producer.
	if err := f.db.QueryRowContext(ctx, "SELECT `username`,`nickname`,`money`,`sex`,`myBankMoney`,DATEDIFF(CURRENT_DATE(),`myBankTime`) FROM `user` WHERE `siteid`=? AND `userid`=?", record.SiteID, record.UserID).Scan(&u.Username, &u.Nickname, &u.Money, &u.Sex, &u.MyBankMoney, &u.Days); err != nil {
		return NativeMyFilePage{}, err
	}
	f.mark("hydration")
	page.User = u
	return page, nil
}

func (f *nativeMyFileMySQLFixture) Load(ctx context.Context, site, user int64) (*repository.NativeMyFileCounts, error) {
	f.mark("counts")
	counts, err := f.counts.Load(ctx, site, user)
	if counts != nil {
		copy := *counts
		f.mu.Lock()
		f.lastCounts = &copy
		f.mu.Unlock()
	}
	return counts, err
}

func nativeMyFileOwnedLinks(keys ...string) []frontend.MyFileLink {
	var links []frontend.MyFileLink
	for _, key := range keys {
		links = append(links, frontend.MyFileLink{Key: key, Label: key, PendingReason: "test-only native target is not connected"})
	}
	return links
}

func (f *nativeMyFileMySQLFixture) PrepareNativeMyFileView(_ context.Context, p NativeMyFilePage, c repository.NativeMyFileCounts) (frontend.MyFileView, error) {
	f.mark("view")
	view := frontend.MyFileView{PageContext: p.Context, Outcome: frontend.MyFileReady,
		Member: frontend.MyFileMember{UserID: strconv.FormatInt(p.Identity.Record().UserID, 10), Username: p.User.Username, Nickname: p.User.Nickname, Sex: strconv.FormatInt(p.User.Sex, 10),
			Identity: "test member", Permission: "test-only allowed", MoneyName: "coins", Money: strconv.FormatInt(p.User.Money, 10), RMB: "0.00", Experience: "8", Level: "1", Title: "test title",
			MessageCount: strconv.FormatInt(int64(c.UnreadMessages), 10), PostCount: strconv.FormatInt(c.PostCount.Int64, 10), ReplyCount: strconv.FormatInt(c.ReplyCount.Int64, 10)},
		QuickLinks: nativeMyFileOwnedLinks("mail", "friends", "favorites", "space"), MoneyLinks: nativeMyFileOwnedLinks("money-detail", "money-buy", "money-transfer", "money-bank"), RMBLinks: nativeMyFileOwnedLinks("rmb-detail", "rmb-recharge"),
		ActivityLinks: nativeMyFileOwnedLinks("posts", "replies", "album", "friends-feed", "clan", "guestbook", "profile"),
		OtherLinks:    nativeMyFileOwnedLinks("pursuing", "pursuers", "dates", "blacklist", "referral", "money-rules", "level-rules", "identity-buy", "medal-rules", "online-time", "page-preferences"),
		IdentityLink:  nativeMyFileOwnedLinks("identity")[0], MedalManageLink: nativeMyFileOwnedLinks("medal-manage")[0], LogoutLink: nativeMyFileOwnedLinks("logout")[0]}
	f.mu.Lock()
	bad := f.badView
	f.mu.Unlock()
	if bad {
		view.LogoutLink.URL, view.LogoutLink.PendingReason = "/logout.aspx", ""
	}
	return view, nil
}

func (f *nativeMyFileMySQLFixture) Apply(ctx context.Context, i auth.NativeMemberBankInput) (auth.NativeMemberBankResult, error) {
	f.mark("bank")
	result, err := f.bank.Apply(ctx, i)
	f.mu.Lock()
	f.lastBank = &result
	f.mu.Unlock()
	return result, err
}
func (f *nativeMyFileMySQLFixture) LoadMyFilePage(ctx context.Context, r *http.Request) (frontend.MyFileResult, error) {
	result, err := f.service.LoadMyFilePage(ctx, r)
	f.mu.Lock()
	f.lastResult, f.lastError = result, err
	f.mu.Unlock()
	return result, err
}

type nativeMyFileOwnedHTTPReceipt struct {
	Case               string                         `json:"case"`
	Method             string                         `json:"method"`
	Status             int                            `json:"status"`
	Outcome            frontend.MyFileOutcome         `json:"outcome"`
	Stage              string                         `json:"failure_stage,omitempty"`
	BodySHA256         string                         `json:"body_sha256"`
	SetCookieNames     []string                       `json:"set_cookie_names"`
	Trace              []string                       `json:"trace"`
	Counts             *repository.NativeMyFileCounts `json:"pre_interest_counts,omitempty"`
	Bank               *auth.NativeMemberBankResult   `json:"bank,omitempty"`
	BankStateUnchanged bool                           `json:"bank_state_unchanged"`
}
type nativeMyFileOwnedReport struct {
	SourceMetadataOnly                    string            `json:"source_metadata_only"`
	SourceDDLBefore                       map[string]string `json:"source_ddl_before"`
	SourceDDLAfter                        map[string]string `json:"source_ddl_after"`
	OwnedDatabase                         string            `json:"owned_database"`
	Created, Dropped, Absent              bool
	HTTPServerClosed, DatabasePoolsClosed bool
	TestOnlySiteAndView                   bool `json:"test_only_site_and_view"`
	FullPageWap, Main, Published          bool
	Requests                              []nativeMyFileOwnedHTTPReceipt `json:"requests"`
}

func nativeMyFileOwnedDigest(value []byte) string { return fmt.Sprintf("%X", sha256.Sum256(value)) }
func nativeMyFileOwnedDDL(ctx context.Context, db *sql.DB, source string) (map[string]string, error) {
	result := map[string]string{}
	for _, table := range []string{"user", "wap_banklog", "wap_message", "wap_friends"} {
		var name, ddl string
		if err := db.QueryRowContext(ctx, "SHOW CREATE TABLE `"+source+"`.`"+table+"`").Scan(&name, &ddl); err != nil {
			return nil, err
		}
		if name != table {
			return nil, errors.New("source table identity mismatch")
		}
		ddl = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`).ReplaceAllString(ddl, "")
		result[table] = nativeMyFileOwnedDigest([]byte(ddl))
	}
	return result, nil
}

func nativeMyFileOwnedBankSnapshot(t *testing.T, ctx context.Context, db *sql.DB) string {
	t.Helper()
	var bank int64
	var when string
	if err := db.QueryRowContext(ctx, "SELECT `myBankMoney`,CAST(`myBankTime` AS CHAR) FROM `user` WHERE `siteid`=1000 AND `userid`=1003").Scan(&bank, &when); err != nil {
		t.Fatal(err)
	}
	var tables []any
	tables = append(tables, bank, when)
	for _, table := range []string{"wap_banklog", "wap_message"} {
		rows, err := db.QueryContext(ctx, "SELECT * FROM `"+table+"` ORDER BY `id`")
		if err != nil {
			t.Fatal(err)
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatal(err)
		}
		var cells [][]*string
		for rows.Next() {
			v := make([]sql.NullString, len(cols))
			dest := make([]any, len(v))
			for i := range v {
				dest[i] = &v[i]
			}
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			row := make([]*string, len(v))
			for i := range v {
				if v[i].Valid {
					s := v[i].String
					row[i] = &s
				}
			}
			cells = append(cells, row)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, cols, cells)
	}
	raw, err := json.Marshal(tables)
	if err != nil {
		t.Fatal(err)
	}
	return nativeMyFileOwnedDigest(raw)
}

func nativeMyFileOwnedForm(t *testing.T, body []byte) (string, url.Values) {
	t.Helper()
	root, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	var form *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" {
			if form != nil {
				t.Fatal("password response has duplicate forms")
			}
			form = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	if form == nil {
		t.Fatal("actual rendered password form missing")
	}
	action, method := "", ""
	for _, a := range form.Attr {
		if a.Key == "action" {
			action = a.Val
		}
		if a.Key == "method" {
			method = a.Val
		}
	}
	if action != "/myfile.html" || method != "post" {
		t.Fatalf("not a same-path native password form: %s %s", method, action)
	}
	values := url.Values{}
	var inputs func(*html.Node)
	inputs = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "input" {
			name, value, kind := "", "", ""
			for _, a := range n.Attr {
				switch a.Key {
				case "name":
					name = a.Val
				case "value":
					value = a.Val
				case "type":
					kind = a.Val
				}
			}
			if name != "" && (kind == "hidden" || kind == "submit") {
				values.Add(name, value)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			inputs(c)
		}
	}
	inputs(form)
	if values.Get("siteid") != "1000" || values.Get("classid") != "0" || values.Get("sid") == "" || len(values["sid"]) != 1 {
		t.Fatal("password form did not preserve real scoped SID fields")
	}
	return action, values
}

func nativeMyFileOwnedDOMCounts(t *testing.T, body []byte, want map[string]string) {
	t.Helper()
	root, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		for _, a := range n.Attr {
			expected, selected := want[a.Val]
			if a.Key != "data-myfile-link" || !selected {
				continue
			}
			seen[a.Val]++
			found := 0
			for sibling := n.Parent.FirstChild; sibling != nil; sibling = sibling.NextSibling {
				for _, attribute := range sibling.Attr {
					if attribute.Key == "class" && attribute.Val == "kl-myfile-count" {
						found++
						if sibling.FirstChild == nil || sibling.FirstChild.Type != html.TextNode || sibling.FirstChild.Data != expected || sibling.FirstChild.NextSibling != nil {
							t.Fatalf("actual rendered %s counter does not match real fixture count %s", a.Val, expected)
						}
					}
				}
			}
			if found != 1 {
				t.Fatalf("actual rendered %s counter missing or duplicated", a.Val)
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	for key := range want {
		if seen[key] != 1 {
			t.Fatalf("actual rendered %s link missing or duplicated", key)
		}
	}
}

func nativeMyFileOwnedCookie(t *testing.T, jar http.CookieJar, u *url.URL, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range jar.Cookies(u) {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("cookie %s missing from actual HTTP jar", name)
	return nil
}

func TestNativeMyFileOwnedMySQL(t *testing.T) {
	if os.Getenv("KELIN_NATIVE_MYFILE_MYSQL") != "1" {
		t.Skip("new owned MyFile HTTP/MySQL scope not requested")
	}
	password := os.Getenv("KELIN_NATIVE_MYFILE_ROOT_PASSWORD")
	if password == "" {
		t.Fatal("approved root credential unavailable")
	}
	const source = "kelin_runtime_work_a996309d38784182af838919cb9d3ae6"
	report := nativeMyFileOwnedReport{SourceMetadataOnly: source, TestOnlySiteAndView: true}
	defer func() {
		dir := os.Getenv("KELIN_NATIVE_MYFILE_REPORT_DIR")
		if dir == "" {
			return
		}
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Error(err)
			return
		}
		file, err := os.OpenFile(filepath.Join(dir, "http-mysql-receipt.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Error(err)
			return
		}
		_, writeErr := file.Write(raw)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			t.Error(err)
		}
	}()
	cfg := mysql.NewConfig()
	cfg.User = "root"
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = "127.0.0.1:13306"
	cfg.Timeout = 5 * time.Second
	cfg.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+08:00'", "sql_mode": "'STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION'", "autocommit": "1"}
	root, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("open approved root connection failed")
	}
	defer func() {
		if err := root.Close(); err != nil {
			report.DatabasePoolsClosed = false
			t.Error(err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var uuid, actor string
	var port int
	if err := root.QueryRowContext(ctx, "SELECT @@server_uuid,@@port,CURRENT_USER()").Scan(&uuid, &port, &actor); err != nil {
		t.Fatal("approved MySQL identity query failed")
	}
	if uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || port != 13306 || !strings.HasPrefix(actor, "root@") {
		t.Fatal("approved local MySQL identity mismatch")
	}
	report.SourceDDLBefore, err = nativeMyFileOwnedDDL(ctx, root, source)
	if err != nil {
		t.Fatal("required source table metadata missing or unreadable: " + err.Error())
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	owned := "native_myfile_" + hex.EncodeToString(random[:])
	quoted := "`" + owned + "`"
	report.OwnedDatabase = owned
	if _, err := root.ExecContext(ctx, "CREATE DATABASE "+quoted+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("create owned database failed")
	}
	report.Created = true
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		report.SourceDDLAfter, err = nativeMyFileOwnedDDL(cleanup, root, source)
		if err != nil {
			t.Error("source metadata closing witness failed")
		} else {
			a, _ := json.Marshal(report.SourceDDLBefore)
			b, _ := json.Marshal(report.SourceDDLAfter)
			if string(a) != string(b) {
				t.Error("source structural DDL changed concurrently; no source change performed by this test")
			}
		}
		if _, err := root.ExecContext(cleanup, "DROP DATABASE "+quoted); err != nil {
			t.Error("owned DROP failed")
			return
		}
		report.Dropped = true
		var count int
		if err := root.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", owned).Scan(&count); err != nil || count != 0 {
			t.Error("owned database absence not confirmed")
		} else {
			report.Absent = true
			t.Log("owned_database_absent=" + owned)
		}
	}()
	for _, table := range []string{"user", "wap_banklog", "wap_message", "wap_friends"} {
		if _, err := root.ExecContext(ctx, "CREATE TABLE "+quoted+".`"+table+"` LIKE `"+source+"`.`"+table+"`"); err != nil {
			t.Fatal("required owned clone failed: " + table)
		}
	}
	cfg.DBName = owned
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("open owned pool failed")
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		} else {
			report.DatabasePoolsClosed = true
		}
	}()
	digest, err := legacy.MD5Text(legacy.TextFromString("owned-sid-fixture"))
	if err != nil {
		t.Fatal(err)
	}
	userPassword, err := legacy.MD5Text(legacy.TextFromString("owned-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`managerlvl`,`LockUser`,`SidTimeOut`,`money`,`sex`,`myBankMoney`,`myBankTime`,`bbsCount`,`bbsReCount`) VALUES (1003,1000,'owned-member','owned-nick',?,'02',0,?,345,1,1000,TIMESTAMPADD(DAY,-61,CURRENT_TIMESTAMP(3)),8,9)", userPassword.String(), digest.String()); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		site, receiver int64
		state          any
	}{{1000, 1003, 1}, {1000, 1003, 0}, {1000, 1003, 2}, {1000, 1003, nil}, {1000, 1004, 1}, {9999, 1003, 1}} {
		if _, err := db.ExecContext(ctx, "INSERT INTO `wap_message` (`id`,`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`isnew`,`issystem`,`addtime`) VALUES (?,?,1000,'fixture','fixture','fixture',?,?,0,CURRENT_TIMESTAMP())", i+1, c.site, c.receiver, c.state); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range []struct{ site, user, kind int64 }{{1000, 1003, 0}, {9999, 1003, 0}, {1000, 1003, 1}, {1000, 1004, 0}} {
		if _, err := db.ExecContext(ctx, "INSERT INTO `wap_friends` (`id`,`siteid`,`userid`,`frienduserid`,`friendtype`) VALUES (?,?,?,1009,?)", i+1, c.site, c.user, c.kind); err != nil {
			t.Fatal(err)
		}
	}
	token, err := legacy.EncodeSIDPayload("1000_8_01003_0_" + digest.String())
	if err != nil {
		t.Fatal(err)
	}
	fullSID := token + "-5-0-0-0-320"
	f := &nativeMyFileMySQLFixture{db: db, now: time.Now().In(legacy.Shanghai()).Truncate(time.Second), identity: auth.NativeMemberIdentityService{Store: repository.NativeMemberIdentityRepository{ReadDB: db, Timeout: 30 * time.Second}}, counts: repository.NativeMyFileCountsRepository{DB: db}, bank: auth.NativeMemberBankInterestService{Store: repository.NativeMemberBankInterestRepository{DB: db}, Now: func() (time.Time, error) { return time.Now().In(legacy.Shanghai()), nil }}}
	sessions, err := NewASPNETSessionStore(20*time.Minute, f.clock, legacy.NewASPNETSessionID)
	if err != nil {
		t.Fatal(err)
	}
	f.service = NativeMyFileService{Pages: f, Counts: f, Views: f, Bank: f, Sessions: sessions, Gate: auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { return f.clock(), nil }, CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.Text{}}}
	front, err := frontend.NewMyFileFrontend(f)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := front.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(engine)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Transport: &http.Transport{}, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer func() { client.CloseIdleConnections(); server.Close(); report.HTTPServerClosed = true }()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	sidName := "sid" + strings.SplitN(base.Host, ".", 2)[0]
	getPath := frontend.MyFilePath + "?" + url.Values{"siteid": {"1000"}, "classid": {"0"}, "sid": {fullSID}}.Encode()
	request := func(t *testing.T, caseName, method, path string, form url.Values, c *http.Client, wantStatus int, wantOutcome frontend.MyFileOutcome, unchanged bool) ([]byte, *http.Response) {
		t.Helper()
		before := nativeMyFileOwnedBankSnapshot(t, ctx, db)
		f.reset()
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		r, err := http.NewRequestWithContext(ctx, method, server.URL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		if form != nil {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		response, err := c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		raw, readErr := io.ReadAll(response.Body)
		closeErr := response.Body.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			t.Fatal(err)
		}
		f.mu.Lock()
		result, callErr, trace, counts, bank := f.lastResult, f.lastError, slices.Clone(f.trace), f.lastCounts, f.lastBank
		f.mu.Unlock()
		stage := ""
		var progress *NativeMyFileError
		if errors.As(callErr, &progress) {
			stage = progress.Stage
		}
		var cookieNames []string
		for _, cookie := range response.Cookies() {
			cookieNames = append(cookieNames, cookie.Name)
		}
		same := before == nativeMyFileOwnedBankSnapshot(t, ctx, db)
		report.Requests = append(report.Requests, nativeMyFileOwnedHTTPReceipt{Case: caseName, Method: method, Status: response.StatusCode, Outcome: result.View.Outcome, Stage: stage, BodySHA256: nativeMyFileOwnedDigest(raw), SetCookieNames: cookieNames, Trace: trace, Counts: counts, Bank: bank, BankStateUnchanged: same})
		if response.StatusCode != wantStatus || result.View.Outcome != wantOutcome || same != unchanged {
			t.Fatalf("%s status=%d outcome=%s stage=%s bank_unchanged=%t", caseName, response.StatusCode, result.View.Outcome, stage, same)
		}
		if wantOutcome != frontend.MyFileReady && (strings.Contains(string(raw), "owned-member") || strings.Contains(string(raw), "owned-nick")) {
			t.Fatal("private member fields leaked before approval")
		}
		if wantOutcome == frontend.MyFilePasswordRequired || wantOutcome == frontend.MyFilePasswordRejected || wantStatus == 403 || wantStatus == 302 {
			if slices.Contains(trace, "counts") || slices.Contains(trace, "bank") {
				t.Fatal("prompt/identity denial reached counters or bank")
			}
		}
		if wantStatus == 503 && (len(cookieNames) != 0 || slices.Contains(trace, "bank")) {
			t.Fatal("prewrite error emitted planned cookies or called bank")
		}
		if wantOutcome == frontend.MyFileReady && (!slices.Equal(trace, []string{"page", "identity:CONFIRMED", "hydration", "counts", "view", "bank"}) || callErr != nil) {
			t.Fatalf("wrong native business order: %v %v", trace, callErr)
		}
		t.Logf("case=%s status=%d outcome=%s stage=%s bank_unchanged=%t", caseName, response.StatusCode, result.View.Outcome, stage, same)
		return raw, response
	}
	var form url.Values
	var action string
	var cookie *http.Cookie
	t.Run("password_required", func(t *testing.T) {
		raw, _ := request(t, "password_required", "GET", getPath, nil, client, 200, frontend.MyFilePasswordRequired, true)
		action, form = nativeMyFileOwnedForm(t, raw)
		if nativeMyFileOwnedCookie(t, jar, base, sidName).Value != fullSID {
			t.Fatal("actual SID merger cookie lost full context")
		}
	})
	if form == nil {
		t.Fatal("initial password form not obtained")
	}
	t.Run("wrong_form_beats_query", func(t *testing.T) {
		form.Set("needpassword", "wrong")
		request(t, "wrong_form_beats_query", "POST", action+"?needpassword=owned-secret", form, client, 200, frontend.MyFilePasswordRejected, true)
	})
	t.Run("correct_post_real_interest", func(t *testing.T) {
		form.Set("needpassword", "owned-secret")
		raw, res := request(t, "correct_post_real_interest", "POST", action+"?needpassword=wrong", form, client, 200, frontend.MyFileReady, false)
		if !strings.Contains(string(raw), "<dd>1003</dd>") {
			t.Fatal("ready response did not use canonical numeric userVo.userid")
		}
		nativeMyFileOwnedDOMCounts(t, raw, map[string]string{"mail": "1", "posts": "8", "replies": "9"})
		for _, c := range res.Cookies() {
			if c.Name == "GET01003" {
				cookie = c
			}
			if c.Name == "GET1003" {
				t.Fatal("canonical userid password Cookie emitted")
			}
		}
		if cookie == nil || len(cookie.Value) != 16 || !cookie.Expires.Equal(f.clock().Add(time.Hour)) {
			t.Fatal("actual daily Cookie absent or wrong expiry")
		}
		expected := legacy.TextFromString("01003" + strconv.Itoa(f.clock().Day()))
		for range 3 {
			expected, err = legacy.MD5Text(expected)
			if err != nil {
				t.Fatal(err)
			}
		}
		if cookie.Value != expected.String() {
			t.Fatal("daily Cookie digest does not use original userid/day")
		}
		f.mu.Lock()
		c := *f.lastCounts
		f.mu.Unlock()
		if c.UnreadMessages != 1 || c.TotalMessages != 2 || c.Friends != 2 || c.PostCount.Int64 != 8 || c.ReplyCount.Int64 != 9 {
			t.Fatalf("wrong pre-interest real counts: %+v", c)
		}
		var bank, days int64
		var logMoney, logCash, operator string
		if err := db.QueryRowContext(ctx, "SELECT `myBankMoney`,DATEDIFF(CURRENT_DATE(),`myBankTime`) FROM `user` WHERE `userid`=1003").Scan(&bank, &days); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, "SELECT `money`,`leftMoney`,`opera_nickname` FROM `wap_banklog`").Scan(&logMoney, &logCash, &operator); err != nil {
			t.Fatal(err)
		}
		if bank != 1140 || days != 1 || logMoney != "140" || logCash != "345" || operator != "\u7cfb\u7edf" {
			t.Fatal("real HTTP interest/cash log did not match latest business")
		}
		var newCount int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_message` WHERE `siteid`=1000 AND `touserid`=1003 AND `isnew`=1").Scan(&newCount); err != nil || newCount != 2 {
			t.Fatal("interest notification not committed after pre-count snapshot")
		}
	})
	if cookie == nil {
		t.Fatal("daily Cookie story did not complete")
	}
	plainPath := "/myfile.html?siteid=1000&classid=0"
	t.Run("cookie_sid_next_get", func(t *testing.T) {
		raw, _ := request(t, "cookie_sid_next_get", "GET", plainPath, nil, client, 200, frontend.MyFileReady, true)
		nativeMyFileOwnedDOMCounts(t, raw, map[string]string{"mail": "2", "posts": "8", "replies": "9"})
		f.mu.Lock()
		c := *f.lastCounts
		f.mu.Unlock()
		if c.UnreadMessages != 2 || c.TotalMessages != 3 {
			t.Fatal("next GET did not count new interest message")
		}
	})
	t.Run("wrong_password_cookie_fallback", func(t *testing.T) {
		form.Set("needpassword", "wrong")
		_, res := request(t, "wrong_password_cookie_fallback", "POST", action, form, client, 200, frontend.MyFileReady, true)
		for _, c := range res.Cookies() {
			if c.Name == cookie.Name {
				t.Fatal("wrong password renewed approval Cookie")
			}
		}
	})
	t.Run("form_sid_beats_query", func(t *testing.T) {
		request(t, "form_sid_beats_query", "POST", action+"?sid=broken", form, client, 200, frontend.MyFileReady, true)
	})
	t.Run("suffix_cookie_merge", func(t *testing.T) {
		suffix := "-4-0-0-0-360"
		request(t, "suffix_cookie_merge", "GET", plainPath+"&"+url.Values{"sid": {suffix}}.Encode(), nil, client, 200, frontend.MyFileReady, true)
		if nativeMyFileOwnedCookie(t, jar, base, sidName).Value != token+suffix {
			t.Fatal("suffix-only request lost real Cookie token")
		}
	})
	t.Run("bad_daily_cookie", func(t *testing.T) {
		bad := *cookie
		bad.Value = "invalid"
		jar.SetCookies(base, []*http.Cookie{&bad})
		request(t, "bad_daily_cookie", "GET", plainPath, nil, client, 200, frontend.MyFilePasswordRequired, true)
		jar.SetCookies(base, []*http.Cookie{cookie})
	})
	t.Run("previous_day_cookie", func(t *testing.T) {
		before := f.clock()
		f.mu.Lock()
		f.now = before.AddDate(0, 0, 1)
		f.mu.Unlock()
		defer func() { f.mu.Lock(); f.now = before; f.mu.Unlock() }()
		request(t, "previous_day_cookie", "GET", plainPath, nil, client, 200, frontend.MyFilePasswordRequired, true)
	})
	t.Run("locked_member", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, "UPDATE `user` SET `LockUser`=1 WHERE `userid`=1003"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := db.ExecContext(ctx, "UPDATE `user` SET `LockUser`=0 WHERE `userid`=1003"); err != nil {
				t.Error(err)
			}
		}()
		_, res := request(t, "locked_member", "GET", plainPath, nil, client, 403, frontend.MyFileDenied, true)
		if strings.Contains(res.Header.Get("Location"), "login") {
			t.Fatal("lock treated as anonymous")
		}
	})
	t.Run("wrong_sidtimeout", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, "UPDATE `user` SET `SidTimeOut`='different' WHERE `userid`=1003"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := db.ExecContext(ctx, "UPDATE `user` SET `SidTimeOut`=? WHERE `userid`=1003", digest.String()); err != nil {
				t.Error(err)
			}
		}()
		request(t, "wrong_sidtimeout", "GET", plainPath, nil, client, 403, frontend.MyFileDenied, true)
	})
	t.Run("invalid_explicit_sid", func(t *testing.T) {
		request(t, "invalid_explicit_sid", "GET", plainPath+"&sid=broken", nil, client, 403, frontend.MyFileDenied, true)
		jar.SetCookies(base, []*http.Cookie{{Name: sidName, Value: fullSID, Path: "/"}})
	})
	t.Run("session_sid1_not_identity", func(t *testing.T) {
		id := nativeMyFileOwnedCookie(t, jar, base, ASPNETSessionCookieName).Value
		s, _, err := sessions.Open(&id)
		if err != nil || !s.SetString("sid1", token) {
			t.Fatal("could not prime isolated old Session field")
		}
		isolatedJar, _ := cookiejar.New(nil)
		isolatedJar.SetCookies(base, []*http.Cookie{{Name: ASPNETSessionCookieName, Value: id, Path: "/"}})
		isolated := &http.Client{Jar: isolatedJar, Transport: &http.Transport{}, Timeout: 20 * time.Second, CheckRedirect: client.CheckRedirect}
		defer isolated.CloseIdleConnections()
		_, res := request(t, "session_sid1_not_identity", "GET", plainPath, nil, isolated, 302, "", true)
		location, err := url.Parse(res.Header.Get("Location"))
		if err != nil || location.Path != "/waplogin.html" || location.Query().Get("backurl") != "/myfile.html?siteid=1000" {
			t.Fatal("anonymous continuation not native scoped login")
		}
		if v, ok := s.GetString("sid1"); !ok || v != token {
			t.Fatal("latest verifier modified old Session field")
		}
	})
	t.Run("null_cache_before_bank", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, "UPDATE `user` SET `bbsCount`=NULL WHERE `userid`=1003"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := db.ExecContext(ctx, "UPDATE `user` SET `bbsCount`=8 WHERE `userid`=1003"); err != nil {
				t.Error(err)
			}
		}()
		request(t, "null_cache_before_bank", "GET", getPath, nil, client, 503, "", true)
	})
	t.Run("invalid_view_before_bank", func(t *testing.T) {
		f.mu.Lock()
		f.badView = true
		f.mu.Unlock()
		defer func() { f.mu.Lock(); f.badView = false; f.mu.Unlock() }()
		request(t, "invalid_view_before_bank", "GET", getPath, nil, client, 503, "", true)
	})
	t.Run("signed_class_before_bank", func(t *testing.T) {
		request(t, "signed_class_before_bank", "GET", "/myfile.html?"+url.Values{"siteid": {"1000"}, "classid": {"1,signed"}, "sid": {fullSID}}.Encode(), nil, client, 503, "", true)
	})
	t.Run("aspx_not_registered", func(t *testing.T) {
		request(t, "aspx_not_registered", "GET", "/myfile.aspx?siteid=1000", nil, client, 404, "", true)
	})
	t.Logf("owned_database=%s requests=%d source_rows_read=false source_dml=false source_ddl=false test_only_page_view=true full_pagewap=false main=false publication=false", owned, len(report.Requests))
}
