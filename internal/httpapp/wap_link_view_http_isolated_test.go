package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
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

	"github.com/gin-gonic/gin"
)

const linkViewHTTPModel = "SELECT `id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`last_time`,`smalltype`,`MakerID` AS `makerid`,`HangBiaoShi` FROM `wap_link` WHERE `id`=? LIMIT 1"
const linkViewHTTPClick = "UPDATE `wap_link` SET `book_click`=CAST(`book_click` AS DECIMAL(38,0))+1 WHERE `id`=CAST(? AS DECIMAL(38,0))"
const linkViewHTTPVote = "UPDATE `wap_link` SET `smalltype`=CAST(`smalltype` AS DECIMAL(38,0))+1 WHERE `id`=CAST(? AS DECIMAL(38,0))"
const linkViewHTTPSession = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet"
const linkViewHTTPFlag = "UPDATE `fcount` SET `SubMoneyFlag`=? WHERE CASE WHEN `fuserid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) THEN CASE WHEN `fip` IS NULL THEN 0 WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-zA-Z0-9._@ :]','c') THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY) ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END"
const linkViewHTTPVisit = "UPDATE `fcount` SET `userid`=CAST(? AS DECIMAL(38,0)),`nickname`=?,`classid`=CAST(? AS DECIMAL(38,0)),`classname`=?,`ftime`=TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=29999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00')) WHERE CASE WHEN `fuserid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) THEN CASE WHEN `fip` IS NULL THEN 0 WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-zA-Z0-9._@ :]','c') THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY) ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END"

var linkViewHTTPLeaves = []string{
	"view-original-served-form",
	"served-post-oldflag-vote-overwrites-click",
	"served-share-transfer-get-click-not-vote",
	"foreign-id-only-model17-null-defaults",
	"slotzero-view-redirect-before-visit",
	"served-location-g-raw-timer-page",
	"vote-post-transfer-retains-form-priority",
}

func linkViewHTTPWriteAllowed(q string) bool {
	return q == linkViewHTTPClick || q == linkViewHTTPVote || q == linkViewHTTPFlag || q == linkViewHTTPVisit || q == signinHTTPPruneOnline
}

type linkViewHTTPPolicy struct {
	base     *albumHTTPNativeGuard
	mu       sync.Mutex
	admitted []string
	writes   []linkAddHTTPWrite
	events   []linkReturnHTTPEvent
}

func (g *linkViewHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	extra := linkViewHTTPWriteAllowed(q) || q == linkViewHTTPModel || q == linkViewHTTPSession || q == linkListHTTPSession || q == "SHOW CREATE TABLE `wap_link`"
	var err error
	if extra {
		err = g.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	} else if albumHTTPNativeWrites[q] || albumHTTPNativeSharedWrites[q] || !albumHTTPNativeCommandAllowed(q) {
		err = fmt.Errorf("outside new View/Vote/g HTTP allowance: %s", q)
		g.base.failed(err)
	} else {
		err = g.base.check(ctx, c, q)
	}
	if err == nil {
		g.mu.Lock()
		g.admitted = append(g.admitted, q)
		g.events = append(g.events, linkReturnHTTPEvent{Kind: "guard_admission", Query: q})
		g.mu.Unlock()
	}
	return err
}

func (g *linkViewHTTPPolicy) observe(_ context.Context, _ driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
	if errors.Is(err, driver.ErrSkip) {
		return
	}
	if err != nil {
		g.base.failed(err)
		return
	}
	if result == nil {
		return
	}
	if !linkViewHTTPWriteAllowed(q) {
		g.base.failed(fmt.Errorf("unexpected completed write: %s", q))
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		g.base.failed(err)
		return
	}
	values := make([]any, len(args))
	for i, arg := range args {
		values[i] = arg.Value
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.writes = append(g.writes, linkAddHTTPWrite{Query: q, Args: values, Affected: n})
	g.events = append(g.events, linkReturnHTTPEvent{Kind: "exec_done", Query: q})
}
func (g *linkViewHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }
func (g *linkViewHTTPPolicy) trace() ([]string, []linkAddHTTPWrite, []linkReturnHTTPEvent) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.admitted), slices.Clone(g.writes), slices.Clone(g.events)
}

type linkViewHTTPRuntime struct {
	*LegacySiteRuntime
	errors []string
}

func (r *linkViewHTTPRuntime) record(err error) error {
	if err != nil {
		r.errors = append(r.errors, fmt.Sprintf("%T: %v", err, err))
	}
	return err
}
func (r *linkViewHTTPRuntime) ServeWAPLinkView(c *gin.Context) error {
	return r.record(r.LegacySiteRuntime.ServeWAPLinkView(c))
}
func (r *linkViewHTTPRuntime) ServeWAPLinkVote(c *gin.Context) error {
	return r.record(r.LegacySiteRuntime.ServeWAPLinkVote(c))
}
func (r *linkViewHTTPRuntime) ServeWAPLinkG(c *gin.Context) error {
	return r.record(r.LegacySiteRuntime.ServeWAPLinkG(c))
}

func linkViewHTTPForm(t *testing.T, body string) url.Values {
	t.Helper()
	values, names, matches := url.Values{}, []string{}, 0
	for _, f := range albumHTTPElements(albumHTTPDocument(t, body), "form") {
		if favoritesHTTPNativeAttr(f, "name") != "gt" {
			continue
		}
		matches++
		if favoritesHTTPNativeAttr(f, "action") != "http://127.0.0.1:8080/link/book_view.aspx" || favoritesHTTPNativeAttr(f, "method") != "post" {
			t.Fatal("original gt form contract differs")
		}
		for _, input := range albumHTTPElements(f, "input") {
			name := favoritesHTTPNativeAttr(input, "name")
			if favoritesHTTPNativeAttr(input, "type") == "submit" {
				if name != "" {
					t.Fatal("original submit has no name")
				}
				continue
			}
			if favoritesHTTPNativeAttr(input, "type") != "hidden" || name == "" {
				t.Fatal("unexpected gt input")
			}
			names = append(names, name)
			values.Add(name, favoritesHTTPNativeAttr(input, "value"))
		}
	}
	if matches != 1 || !slices.Equal(names, []string{"classid", "siteid", "lpage", "id", "vote", "action", "sid"}) || len(values) != 7 || values.Get("vote") != "yes" || values.Get("action") != "smalltype" {
		t.Fatal("original successful gt controls differ", matches, names, values)
	}
	return values
}

func linkViewHTTPShare(t *testing.T, body string) *url.URL {
	t.Helper()
	var result *url.URL
	for _, input := range albumHTTPElements(albumHTTPDocument(t, body), "input") {
		if favoritesHTTPNativeAttr(input, "type") != "text" || !strings.HasPrefix(favoritesHTTPNativeAttr(input, "name"), "v") {
			continue
		}
		value := favoritesHTTPNativeAttr(input, "value")
		start := strings.Index(value, "http://127.0.0.1:8080/link/vote.aspx?id=")
		if start < 0 {
			continue
		}
		if result != nil {
			t.Fatal("duplicate share input")
		}
		var err error
		result, err = url.Parse(value[start:])
		if err != nil {
			t.Fatal(err)
		}
		if strings.Index(body, "</form>") > strings.Index(body, "<input type=\"text\" name=\"v") {
			t.Fatal("share must be outside vote form")
		}
	}
	if result == nil {
		t.Fatal("actual share URL absent")
	}
	return result
}

func linkViewHTTPStableDigest(t *testing.T, h *albumHTTPNativeHarness) string {
	t.Helper()
	projection := func(table string) string {
		rows, err := h.fixture.QueryContext(h.ctx, "SELECT COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY ORDINAL_POSITION", h.name, table)
		if err != nil {
			t.Fatal(err)
		}
		var cols []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			if table == "wap_link" && (name == "book_click" || name == "smalltype") {
				cols = append(cols, "NULL AS `"+name+"`")
			} else if table == "fcount" && slices.Contains([]string{"SubMoneyFlag", "nickname", "classid", "classname", "ftime"}, name) {
				cols = append(cols, "CASE WHEN fid=1 THEN NULL ELSE `"+name+"` END AS `"+name+"`")
			} else {
				cols = append(cols, "`"+name+"`")
			}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
		return "SELECT " + strings.Join(cols, ",") + " FROM `" + table + "`"
	}
	digest, err := albumHTTPNativeDigest(h.ctx, h.fixture, []string{projection("wap_link"), "SELECT * FROM class", "SELECT * FROM user", projection("fcount"), "SELECT * FROM vcount"})
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestIsolatedWAPLinkViewVoteGNaturalHTTP(t *testing.T) {
	if os.Getenv("KELIN_LINK_VIEW_HTTP_ISOLATED") != "1" {
		t.Skip("explicit new owned View/Vote/g HTTP acceptance")
	}
	run := os.Getenv("KELIN_LINK_VIEW_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-view-http-")
	if filepath.Dir(run) != `D:\kelin-go-runtime` || filepath.Clean(run) != run || !albumHTTPNativeOwned(albumHTTPNativePrefix+nonce) {
		t.Fatal("new View evidence identity differs")
	}
	selected := os.Getenv("KELIN_LINK_VIEW_HTTP_LEAF")
	if selected != "" && !slices.Contains(linkViewHTTPLeaves, selected) {
		t.Fatal("unknown View leaf")
	}
	var policy *linkViewHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_VIEW_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		policy = &linkViewHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}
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
			t.Fatal("owned View fixture", err)
		}
	}
	var small, path, allow, password, need, sub string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COALESCE(c.smallimg,''),s.typepath,COALESCE(c.allowUser,''),COALESCE(c.password,''),COALESCE(c.needMoney,''),COALESCE(c.subMoney,'') FROM class c INNER JOIN systype s ON c.typeid=s.typeid WHERE c.userid=1000 AND c.classid=?", class).Scan(&small, &path, &allow, &password, &need, &sub); err != nil || path != "link/index.aspx" || allow != "" || password != "" || need != "" || sub != "" && sub != "0" {
		t.Fatal("natural free View prerequisites differ", path, allow, password, need, sub, err)
	}
	parts := strings.Split(small+"||||||||", "|")
	parts[0], parts[2], parts[3], parts[6], parts[7] = "1", "1", "0", "", ""
	exec("UPDATE class SET ismodel=2,smallimg=?,siteimg='NetImages/no.gif',introduce='',sitedowntip='' WHERE userid=1000 AND classid=?", strings.Join(parts, "|"), class)
	for i := 1; i <= 4; i++ {
		exec("INSERT INTO wap_link (id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,ishidden,last_time,smalltype,MakerID,HangBiaoShi,redirectURL,book_img) VALUES (?,1000,?,?,'author','fixture.invalid/path?a=1&amp;b=2%20raw','VIEW-CONTENT',5,0,'2000-01-01 00:00:00',0,0,0,'2000-01-01 00:00:00',0,0,0,'','')", 9200+i, class, fmt.Sprintf("VIEW-%d", 9200+i))
	}
	exec("UPDATE wap_link SET userid=2000,book_author=NULL,book_pub=NULL,book_content=NULL,book_re=NULL,book_click=NULL,book_date=NULL,book_good=NULL,book_top=NULL,ishidden=NULL,last_time=NULL,smalltype=NULL,MakerID=NULL,HangBiaoShi=NULL WHERE id=9203")
	exec("INSERT INTO sys_ad_show (id,siteid,systype,secondShowTop,secondShowDown,threeShowTop,threeShowDown,HangBiaoShi) VALUES (1,1000,'link','','','VIEW-THREE-TOP','VIEW-THREE-DOWN',0)")
	exec("UPDATE fcount SET SubMoneyFlag='OLD,' WHERE fid=1")
	observed := &linkViewHTTPRuntime{LegacySiteRuntime: h.runtime}
	h.handler = Router(observed, PendingAuthenticator{}, h.flow)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	classText := strconv.FormatInt(class, 10)
	bodies := map[string]string{}
	for _, leaf := range linkViewHTTPLeaves {
		if prior := os.Getenv("KELIN_LINK_VIEW_HTTP_PRIOR_" + strings.ToUpper(strings.ReplaceAll(leaf, "-", "_"))); prior != "" {
			data, err := os.ReadFile(prior)
			if err != nil {
				t.Fatal("hashed saved served prerequisite required", err)
			}
			bodies[leaf] = string(data)
		}
	}
	oldFlags := []string{"OLD,", "OLD,LINK9201,", "OLD,LINK9201,LKVT9202,", "OLD,LINK9201,LKVT9202,LINK9202,", "OLD,LINK9201,LKVT9202,LINK9202,LINK9203,", "OLD,LINK9201,LKVT9202,LINK9202,LINK9203,", "OLD,LINK9201,LKVT9202,LINK9202,LINK9203,"}
	wantFlags := slices.Clone(oldFlags)
	wantFlags[0] += "LINK9201,"
	wantFlags[1] += "LKVT9202,"
	wantFlags[2] += "LINK9202,"
	wantFlags[3] += "LINK9203,"
	wantFlags[6] += "LKVT9204,"
	observations := map[string]any{"owned_database": h.name, "class": class, "scope": "new same-Session View/Vote/g natural HTTP only; no List26/daily/native wrapper/exception/full SQL domain qualification"}
	save := func(t *testing.T) {
		t.Helper()
		data, err := json.MarshalIndent(observations, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(run, "view-http-observed.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	requests, session := 0, ""
	for i, leaf := range linkViewHTTPLeaves {
		if selected != "" && selected != leaf {
			continue
		}
		if selected != "" {
			// Reconstruct only the owned predecessor state; never reissue PASS HTTP.
			exec("UPDATE fcount SET SubMoneyFlag=? WHERE fid=1", oldFlags[i])
			if i >= 1 {
				exec("UPDATE wap_link SET book_click=1 WHERE id=9201")
			}
			if i >= 2 {
				exec("UPDATE wap_link SET book_click=?,smalltype=1 WHERE id=9202", 1)
			}
			if i >= 3 {
				exec("UPDATE wap_link SET book_click=2 WHERE id=9202")
			}
		}
		if !t.Run(leaf, func(t *testing.T) {
			method, path, query, form := "GET", "/link/BoOk_ViEw.AsPx", url.Values{"action": {"class"}, "siteid": {"1000"}, "classid": {classText}, "id": {"9201"}, "lpage": {"3"}, "sid": {"-2-0-0-0-320"}, "ver": {"2"}}, url.Values{}
			var u *url.URL
			if i == 1 {
				method, path, query, form = "POST", "/link/book_view.aspx", url.Values{}, linkViewHTTPForm(t, bodies[linkViewHTTPLeaves[0]])
				form.Set("id", "9202")
			} else if i == 2 {
				u = linkViewHTTPShare(t, bodies[linkViewHTTPLeaves[1]])
				if u.Query().Get("id") != "1000-"+classText+"-9202" || len(u.Query()) != 1 {
					t.Fatal("served Vote share contract differs", u)
				}
			} else if i == 3 {
				query.Set("id", "9203")
			} else if i == 4 || i == 5 {
				parts[0] = "0"
				exec("UPDATE class SET smallimg=? WHERE userid=1000 AND classid=?", strings.Join(parts, "|"), class)
				if i == 5 {
					location := os.Getenv("KELIN_LINK_VIEW_HTTP_PRIOR_LOCATION")
					if selected == "" {
						location = observations[linkViewHTTPLeaves[4]].(map[string]any)["location"].(string)
					}
					u, err = url.Parse(location)
					if err != nil || u == nil || u.Path != "/link/g.aspx" || location == "" {
						t.Fatal("hashed served redirect required", err)
					}
				}
			} else if i == 6 {
				parts[0] = "1"
				exec("UPDATE class SET smallimg=? WHERE userid=1000 AND classid=?", strings.Join(parts, "|"), class)
				method = "POST"
				u = linkViewHTTPShare(t, bodies[linkViewHTTPLeaves[1]])
				form = linkViewHTTPForm(t, bodies[linkViewHTTPLeaves[0]])
				form.Set("id", "9204")
				form.Set("action", "form-action")
				form.Set("lpage", "8")
			}
			if u == nil {
				u = origin.ResolveReference(&url.URL{Path: path, RawQuery: query.Encode()})
			}
			if form.Get("classid") != "" && form.Get("classid") != classText {
				t.Fatal("saved form differs from fresh owned class")
			}
			gFixtureClockBefore, gFixtureClock := "", ""
			if i == 5 {
				if err := h.fixture.QueryRowContext(h.ctx, "SELECT DATE_FORMAT(ftime,'%Y-%m-%d %H:%i:%s') FROM fcount WHERE fid=4").Scan(&gFixtureClockBefore); err != nil {
					t.Fatal("owned g predecessor clock", err)
				}
				// The shared seed binds time.Time through the driver's UTC Loc.
				// Keep this unrelated row live using the fixture's civil SQL clock.
				gFixtureClock = guestbookChainNow.Format("2006-01-02 15:04:05")
				exec("UPDATE fcount SET ftime=? WHERE fid=4", gFixtureClock)
				t.Log("G_OWNED_PREDECESSOR_CLOCK", gFixtureClockBefore, "civil", gFixtureClock)
			}
			stable := linkViewHTTPStableDigest(t, h)
			admissions, writes, events := policy.trace()
			a, w, e := len(admissions), len(writes), len(events)
			r := httptest.NewRequest(method, u.String(), strings.NewReader(form.Encode()))
			r.RemoteAddr = "127.0.0.1:30000"
			r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
			if method == "POST" {
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
			}
			for _, c := range jar.Cookies(u) {
				r.AddCookie(c)
			}
			r = r.WithContext(context.WithValue(h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
			response := httptest.NewRecorder()
			h.handler.ServeHTTP(response, r)
			requests++
			jar.SetCookies(u, response.Result().Cookies())
			admissions, writes, events = policy.trace()
			admissions, writes, events = admissions[a:], writes[w:], events[e:]
			for name, data := range map[string][]byte{"body": response.Body.Bytes(), "headers.json": nil} {
				if data == nil {
					data, err = json.Marshal(response.Result().Header)
					if err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(run, leaf+"."+name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("LINK_VIEW_HTTP %s %s status=%d bytes=%d sha256=%x", leaf, method, response.Code, response.Body.Len(), sha256.Sum256(response.Body.Bytes()))
			v := map[string]any{"status": response.Code, "method": method, "url": r.URL.String(), "location": response.Header().Get("Location"), "guard_admissions_only": admissions, "completed_exec_only": writes, "events": events, "pool_in_use_after": h.db.Stats().InUse, "actual_http_errors": slices.Clone(observed.errors)}
			observations[leaf] = v
			if i == 5 {
				v["owned_fid4_seed_clock_before"] = gFixtureClockBefore
				v["owned_fid4_predecessor_clock"] = gFixtureClock
			}
			save(t)
			failures, _ := policy.snapshot()
			wantStatus := 200
			if i == 4 {
				wantStatus = 302
			}
			if response.Code != wantStatus || len(observed.errors) != 0 || len(failures) != 0 || h.db.Stats().InUse != 0 {
				t.Fatal("new natural View chain failed", response.Code, observed.errors, failures)
			}
			for _, c := range jar.Cookies(u) {
				if c.Name == ASPNETSessionCookieName {
					if session != "" && session != c.Value {
						t.Fatal("same-Session chain changed")
					}
					session = c.Value
				}
			}
			if session == "" {
				t.Fatal("Session absent")
			}
			v["session"] = session
			var flag string
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT SubMoneyFlag FROM fcount WHERE fid=1").Scan(&flag); err != nil || flag != wantFlags[i] {
				t.Fatal("old flag overwrite differs", flag, wantFlags[i], err)
			}
			v["final_flag"] = flag
			var business, visits []linkAddHTTPWrite
			for _, write := range writes {
				if write.Query == signinHTTPPruneOnline {
					if write.Affected != 0 {
						t.Fatal("prune changed fixture rows")
					}
					continue
				}
				if write.Query == linkViewHTTPVisit {
					visits = append(visits, write)
					continue
				}
				business = append(business, write)
			}
			wantVisits := 1
			if i == 4 || i == 5 {
				wantVisits = 0
			}
			if len(visits) != wantVisits {
				t.Fatal("original online Visit count/redirect termination differs", visits, wantVisits)
			}
			if wantVisits == 1 {
				visit := visits[0]
				if visit.Affected != 1 || len(visit.Args) != 7 || fmt.Sprint(visit.Args[0]) != "0" || fmt.Sprint(visit.Args[2]) != classText || !strings.Contains(fmt.Sprint(visit.Args[3]), "book_view.aspx?action=") || fmt.Sprint(visit.Args[4]) != "1000" || fmt.Sprint(visit.Args[5]) != "0" || fmt.Sprint(visit.Args[6]) != "127.0.0.1" {
					t.Fatal("original Visit operands differ", visit)
				}
				var nickname, classname, clock string
				var savedClass int64
				if err := h.fixture.QueryRowContext(h.ctx, "SELECT nickname,classid,classname,DATE_FORMAT(ftime,'%Y-%m-%d %H:%i:%s') FROM fcount WHERE fid=1").Scan(&nickname, &savedClass, &classname, &clock); err != nil || nickname != fmt.Sprint(visit.Args[1]) || savedClass != class || classname != fmt.Sprint(visit.Args[3]) || clock != "2026-11-09 12:34:00" {
					t.Fatal("persisted online Visit differs", nickname, savedClass, classname, clock, err)
				}
			}
			v["visit_completed_count"] = len(visits)
			wantSQL := [][]string{{linkViewHTTPClick, linkViewHTTPFlag}, {linkViewHTTPClick, linkViewHTTPFlag, linkViewHTTPVote, linkViewHTTPFlag}, {linkViewHTTPClick, linkViewHTTPFlag}, {linkViewHTTPClick, linkViewHTTPFlag}, {}, {}, {linkViewHTTPClick, linkViewHTTPFlag, linkViewHTTPVote, linkViewHTTPFlag}}[i]
			if len(business) != len(wantSQL) {
				t.Fatal("completed statement membership differs", business, wantSQL)
			}
			for j, write := range business {
				if write.Query != wantSQL[j] || write.Affected != 1 {
					t.Fatal("completed autocommit order/affected differs", write, wantSQL[j])
				}
				if write.Query == linkViewHTTPFlag {
					marker := "LINK"
					if j == 3 {
						marker = "LKVT"
					}
					id := []string{"9201", "9202", "9202", "9203", "9201", "", "9204"}[i]
					if len(write.Args) != 4 || fmt.Sprint(write.Args[0]) != oldFlags[i]+marker+id+"," || fmt.Sprint(write.Args[1]) != "1000" || fmt.Sprint(write.Args[2]) != "0" || fmt.Sprint(write.Args[3]) != "127.0.0.1" {
						t.Fatal("exact oldFlag/IP/user operands differ", write.Args)
					}
				}
			}
			modelAt, adAt, flagAt := -1, -1, -1
			for j, q := range admissions {
				if q == linkViewHTTPModel && modelAt < 0 {
					modelAt = j
				}
				if q == linkListHTTPAd && adAt < 0 {
					adAt = j
				}
				if q == linkReturnHTTPFlagRead && flagAt < 0 {
					flagAt = j
				}
				if q == "SHOW CREATE TABLE `wap_vcount_everydate`" || strings.Contains(q, "AS `wap_link_view`") || strings.Contains(q, "FROM `wap_link` a LEFT JOIN") {
					t.Fatal("GetModel must not use List26/daily")
				}
			}
			body := response.Body.String()
			if i != 5 {
				if flagAt < 0 || modelAt <= flagAt || adAt <= modelAt {
					t.Fatal("flag -> GetModel17 -> ad order differs", flagAt, modelAt, adAt)
				}
				lastWrite, modelEvent := -1, -1
				for j, event := range events {
					if event.Kind == "exec_done" && event.Query != signinHTTPPruneOnline && event.Query != linkViewHTTPVisit {
						lastWrite = j
					}
					if event.Query == linkViewHTTPModel && modelEvent < 0 {
						modelEvent = j
					}
				}
				if lastWrite >= modelEvent {
					t.Fatal("model validation preceded counter commit")
				}
			} else if modelAt >= 0 || adAt >= 0 || flagAt >= 0 {
				t.Fatal("g must not repeat View flow")
			}
			if i == 4 {
				want := "http://127.0.0.1:8080/link/g.aspx?siteid=1000&url=http://fixture.invalid/path?a=1&b=2%20raw"
				if response.Header().Get("Location") != want || strings.Contains(body, "VIEW-THREE-TOP") {
					t.Fatal("original redirect/termination differs", response.Header().Get("Location"))
				}
			} else if i == 5 {
				want := "http://fixture.invalid/path?a=1&amp;b=2%20raw"
				if response.Header().Get("Location") != "" || !strings.Contains(body, "content=\"1;url="+want+"\"") || !strings.Contains(body, "<a href=\""+want+"\">") || !strings.Contains(body, "\u6b63\u5728\u8fdb\u5165") || strings.Contains(body, "VIEW-THREE-TOP") || strings.Contains(body, "name=\"gt\"") || strings.Contains(body, "%2520raw") {
					t.Fatal("g raw URL/timer/direct object wait page differs")
				}
			} else {
				id := []string{"9201", "9202", "9202", "9203", "", "", "9204"}[i]
				controls := linkViewHTTPForm(t, body)
				wantSID := "-2-0-0-0-320"
				if i == 2 {
					wantSID = "-3-0-0-0-0"
				}
				if controls.Get("sid") != wantSID {
					t.Fatal("natural no-SID Transfer/default version differs", controls.Get("sid"), wantSID)
				}
				if controls.Get("id") != id || controls.Get("siteid") != "1000" || controls.Get("classid") != classText || !strings.Contains(body, "<div class=\"title\">VIEW-"+id+"</div>") || !strings.Contains(body, "VIEW-THREE-TOP") || !strings.Contains(body, "VIEW-THREE-DOWN") {
					t.Fatal("actual View/model/ad/form differs", controls)
				}
				if linkViewHTTPShare(t, body).Query().Get("id") != "1000-"+classText+"-"+id {
					t.Fatal("actual share id differs")
				}
				if i == 6 && (controls.Get("lpage") != "8" || !strings.Contains(body, "book_list.aspx?action=form-action&amp;siteid=1000&amp;classid="+classText+"&amp;page=8")) {
					t.Fatal("Vote target did not preserve Form action/lpage")
				}
				if i == 3 && (!strings.Contains(body, "<b>\u7f51\u7ad9\u5730\u5740</b>:http://<br/>") || !strings.Contains(body, "<b>\u70b9\u51fb\u6b21\u6570</b>:0<br/>") || !strings.Contains(body, "<b>\u5f97\u7968\u6570</b>:0") || strings.Contains(body, "\u6b63\u5728\u5ba1\u6838\u4e2d")) {
					t.Fatal("DBNull17 must retain GetModel defaults, not List hidden=1")
				}
			}
			if i != 4 && (!strings.Contains(body, "<html") || !strings.Contains(body, "</html>")) {
				t.Fatal("complete natural HTML absent")
			}
			if i != 2 && i != 4 && i != 5 && !strings.Contains(body, "XHTML Mobile 1.0") {
				t.Fatal("new F pages must retain F ver2 chrome, not reference HTML chrome")
			}
			if (i == 2 || i == 5) && (!strings.Contains(body, "content=\"text/html;charset:utf-8\"") || strings.Contains(body, "XHTML Mobile 1.0")) {
				t.Fatal("natural no-SID F ver3 chrome differs")
			}
			var rowStates []map[string]any
			for k := 1; k <= 4; k++ {
				var click, vote sql.NullInt64
				if err := h.fixture.QueryRowContext(h.ctx, "SELECT book_click,smalltype FROM wap_link WHERE id=?", 9200+k).Scan(&click, &vote); err != nil {
					t.Fatal(err)
				}
				wantClick, wantVote := int64(0), int64(0)
				if k == 1 {
					wantClick = 1
				}
				if k == 2 && i >= 1 {
					wantClick, wantVote = 1, 1
					if i >= 2 {
						wantClick = 2
					}
				}
				if k == 4 && i == 6 {
					wantClick, wantVote = 1, 1
				}
				if k == 3 {
					if click.Valid || vote.Valid {
						t.Fatal("NULL arithmetic must remain NULL")
					}
				} else if !click.Valid || !vote.Valid || click.Int64 != wantClick || vote.Int64 != wantVote {
					t.Fatal("actual counter state differs", k, click, vote, wantClick, wantVote)
				}
				rowStates = append(rowStates, map[string]any{"id": 9200 + k, "click": click, "vote": vote})
			}
			v["rows"] = rowStates
			if after := linkViewHTTPStableDigest(t, h); after != stable {
				t.Fatal("unrelated owned full-column business rows changed", stable, after)
			}
			v["unrelated_rows_unchanged"] = stable
			bodies[leaf] = body
			save(t)
		}) {
			return
		}
	}
	want := len(linkViewHTTPLeaves)
	if selected != "" {
		want = 1
	}
	if requests != want {
		t.Fatal("new HTTP membership differs", requests, want)
	}
	t.Logf("LINK_VIEW_HTTP_COMPLETE requests=%d selected=%q source_writes=0 pool_in_use=%d", requests, selected, h.db.Stats().InUse)
}
