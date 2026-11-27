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
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"kelin-go/internal/legacy"
)

var signinSubmitHTTPWrites = []string{
	"INSERT INTO `wap_qiandao` (`userid`,`content`,`date`,`siteid`) VALUES(CAST(? AS DECIMAL(38,0)),?,?,CAST(? AS DECIMAL(38,0)))",
	"UPDATE `user` SET `moneyname`=? WHERE `userid`=CAST(? AS DECIMAL(38,0))",
	"INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`,`addtime`) VALUES(CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),?,?,?,CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=29999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00')))",
	"INSERT INTO `wap_qiandao_total` (`userid`,`Total`,`LastSigninTime`,`siteid`) VALUES(CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),?,CAST(? AS DECIMAL(38,0)))",
	"UPDATE `wap_qiandao_total` SET `Total`=CAST(`Total` AS DECIMAL(38,0))+1,`LastSigninTime`=? WHERE `userid`=CAST(? AS DECIMAL(38,0))",
	"UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))",
}

type signinSubmitHTTPPolicy struct {
	base     *signinHTTPPolicy
	commands []string
}

type signinSubmitObservedFlow struct {
	*LegacySiteRuntime
	lastError error
}

func (f *signinSubmitObservedFlow) ServeWAPSignin(c *gin.Context) error {
	err := f.LegacySiteRuntime.ServeWAPSignin(c)
	f.lastError = err
	return err
}

func signinSubmitHTTPWrite(q string) bool {
	for _, allowed := range signinSubmitHTTPWrites {
		if q == allowed {
			return true
		}
	}
	return false
}

func (g *signinSubmitHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	if signinSubmitHTTPWrite(q) {
		return g.base.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	}
	return g.base.check(ctx, c, q)
}

func (g *signinSubmitHTTPPolicy) observe(ctx context.Context, c driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
	g.base.observe(ctx, c, q, args, result, err)
	if err == nil && result != nil && signinSubmitHTTPWrite(q) {
		g.base.base.mu.Lock()
		defer g.base.base.mu.Unlock()
		g.commands = append(g.commands, q)
	}
}

func (g *signinSubmitHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }

func (g *signinSubmitHTTPPolicy) submittedCommands() []string {
	g.base.base.mu.Lock()
	defer g.base.base.mu.Unlock()
	return append([]string{}, g.commands...)
}

func TestIsolatedSigninSubmitHTTP(t *testing.T) {
	if os.Getenv("KELIN_SIGNIN_SUBMIT_HTTP_ISOLATED") != "1" {
		t.Skip("explicit isolated Signin submit HTTP acceptance")
	}
	run := os.Getenv("KELIN_SIGNIN_SUBMIT_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-signin-submit-http-")
	_, err := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || len(nonce) != 32 || err != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("owned evidence directory differs")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("evidence directory absent", err)
	}
	var guard *signinSubmitHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_SIGNIN_SUBMIT_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		guard = &signinSubmitHTTPPolicy{base: &signinHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}}
		return guard
	})
	prepareSigninHTTPExtraTables(t, h)
	seedAlbumAuthenticatedHTTP(t, h)
	observed := &signinSubmitObservedFlow{LegacySiteRuntime: h.runtime}
	h.handler = Router(observed, PendingAuthenticator{}, h.flow)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		if _, err := h.fixture.ExecContext(h.ctx, q, args...); err != nil {
			t.Fatal("owned submit fixture", err)
		}
	}
	// Seed only owned Config. No replay of the CLOSED default-insertion gate.
	exec("INSERT INTO wap_qiandao_config (coin,experience,face,SigninCap,SigninFloor,CoinIncrease,ExperienceIncrease,NewSigninTop,StarSigninTop,FirstSigninCoin,FirstSigninExperience,ALLFirstSigninCoin,ALLFirstSigninExperience,ALLCoinIncrease,Greetings,Sitename,siteid) VALUES (101,203,'',60,1,'bad','bad',10,3,4,5,2,3,3,'owned greeting','owned signin',1000)")
	exec("UPDATE `user` SET moneyname='' WHERE userid=1001")
	type state struct {
		Records, Total, Money, Experience, Messages int64
		Medal                                       string
	}
	read := func(t *testing.T) state {
		t.Helper()
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		var s state
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT (SELECT COUNT(*) FROM wap_qiandao WHERE userid=1001),(SELECT COALESCE(MAX(Total),0) FROM wap_qiandao_total WHERE userid=1001),money,expR,moneyname,(SELECT COUNT(*) FROM wap_message WHERE touserid=1001) FROM `user` WHERE userid=1001").Scan(&s.Records, &s.Total, &s.Money, &s.Experience, &s.Medal, &s.Messages); err != nil {
			t.Fatal(err)
		}
		return s
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	requests := 0
	request := func(t *testing.T, label, method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		u, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		u = origin.ResolveReference(u)
		if u.Host != origin.Host || u.Scheme != origin.Scheme {
			t.Fatal("outside owned origin")
		}
		r := httptest.NewRequest(method, u.String(), strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:30000"
		r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
		if method == "POST" {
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
		t.Logf("SIGNIN_SUBMIT_HTTP %s %s status=%d bytes=%d sha256=%x", label, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
		if err := os.WriteFile(filepath.Join(run, label+".body"), w.Body.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(w.Result().Header)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(run, label+".headers.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		failures, _ := guard.snapshot()
		if w.Code != status || len(failures) != 0 {
			t.Fatal(label, w.Code, status, failures, "original-error", observed.lastError, "reached-submit-commands", guard.submittedCommands(), w.Body.String())
		}
		if status == 200 && (strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "Operation failed.")) {
			t.Fatal(label, w.Body.String())
		}
		return w
	}
	contains := func(t *testing.T, body string, values ...string) {
		t.Helper()
		for _, v := range values {
			if !strings.Contains(body, v) {
				t.Fatal("missing original submit fragment", v, body)
			}
		}
	}
	checkCommands := func(t *testing.T, before int, indices ...int) {
		t.Helper()
		var want []string
		for _, i := range indices {
			want = append(want, signinSubmitHTTPWrites[i])
		}
		actual := guard.submittedCommands()[before:]
		if len(actual) == 0 && len(want) == 0 {
			return
		}
		if !reflect.DeepEqual(actual, want) {
			t.Fatal("submit write order", actual, want)
		}
	}
	entry := "/Signin/Signin.aspx?Action=index&Mod=Signin&siteid=1000&sid=-2-0-1-0-320"
	formTarget := ""
	secondRatioDelta := os.Getenv("KELIN_SIGNIN_SUBMIT_HTTP_SECOND_RATIO_DELTA") == "1"
	delta := os.Getenv("KELIN_SIGNIN_SUBMIT_HTTP_WRITE_DELTA") == "1" || secondRatioDelta
	if secondRatioDelta {
		// DATETIME fixtures use civil strings: the native connector's default
		// Loc is UTC even though its server session time_zone is +08:00.
		var parameterCivil string
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT DATE_FORMAT(CAST(? AS DATETIME),'%Y-%m-%d %H:%i:%s')", guestbookChainNow).Scan(&parameterCivil); err != nil || parameterCivil != "2026-11-09 04:34:12" {
			t.Fatal("fixture parameter timezone witness", parameterCivil, err)
		}
		t.Log("SIGNIN_FIXTURE_TIME_PARAMETER", parameterCivil, "civil baseline 2026-11-09 12:34:12")
		exec("INSERT INTO wap_qiandao (userid,content,`date`,siteid) VALUES (1001,'owned yesterday','2026-11-08 12:34:12',1000),(1002,'other today','2026-11-09 12:34:12',1000)")
		exec("INSERT INTO wap_qiandao_total (userid,Total,LastSigninTime,siteid) VALUES (1001,8,'2026-11-08 12:34:12',1000),(1002,2,'2026-11-09 12:34:12',1000)")
		exec("UPDATE wap_qiandao_config SET CoinIncrease='1.50',ExperienceIncrease='bad' WHERE siteid=1000")
		var today int
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM wap_qiandao WHERE userid=1001 AND `date`>='2026-11-09 00:00:00' AND `date`<'2026-11-10 00:00:00'").Scan(&today); err != nil || today != 0 {
			t.Fatal("remaining-leaf clean today baseline", today, err)
		}
	}
	if delta {
		// Fresh login is a required fixture control, not a repeat of the CLOSED
		// guest/empty-submit leaves. Initial receipt supplies the form proof.
		login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320"
		request(t, "delta-login-get", "GET", login, "", 200)
		form := url.Values{"action": {"login"}, "logname": {"1001"}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"Signin/Signin.aspx?Action=index&siteid=1000"}}
		contains(t, request(t, "delta-login-post", "POST", login, form.Encode(), 200).Body.String(), "\u767b\u5f55\u6210\u529f")
		formTarget = entry
	}
	if !delta {
		if !t.Run("guest-get-original-redirect", func(t *testing.T) {
			before := read(t)
			w := request(t, "guest-submit", "GET", entry, "", 302)
			location, err := url.Parse(w.Header().Get("Location"))
			if err != nil || location.Path != "/WapLogin.aspx" || location.Query().Get("siteid") != "1000" || location.Query().Get("classid") != "0" || location.Query().Get("sid") == "" {
				t.Fatal("original Redirect target", location, err)
			}
			if after := read(t); after != before || len(guard.submittedCommands()) != 0 {
				t.Fatal(before, after)
			}
		}) {
			return
		}
		if !t.Run("natural-login-empty-content-keeps-home", func(t *testing.T) {
			login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320"
			request(t, "login-get", "GET", login, "", 200)
			form := url.Values{"action": {"login"}, "logname": {"1001"}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"Signin/Signin.aspx?Action=index&siteid=1000"}}
			contains(t, request(t, "login-post", "POST", login, form.Encode(), 200).Body.String(), "\u767b\u5f55\u6210\u529f")
			before := read(t)
			w := request(t, "empty-submit", "POST", entry, "content=&FaceSelect=", 200)
			contains(t, w.Body.String(), "\u4eb2\uff0c\u60a8\u8fd8\u6ca1\u6709\u5206\u4eab\u5fc3\u60c5\u54e6", "\u60a8\u7684\u7b7e\u5230\u6b21\u6570\uff1a0\u6b21")
			for _, form := range albumHTTPElements(albumHTTPDocument(t, w.Body.String()), "form") {
				if favoritesHTTPNativeAttr(form, "name") != "f" {
					continue
				}
				u, err := url.Parse(favoritesHTTPNativeAttr(form, "action"))
				if err != nil {
					t.Fatal(err)
				}
				base, _ := url.Parse(origin.String() + strings.TrimPrefix(entry, "/"))
				u = base.ResolveReference(u)
				if u.Path != "/Signin/Signin.aspx" || u.Query().Get("Action") != "index" || u.Query().Get("Mod") != "Signin" || u.Query().Get("siteid") != "1000" || u.Query().Get("sid") == "" {
					t.Fatal("served original form target", u)
				}
				formTarget = u.String()
			}
			if formTarget == "" || read(t) != before || len(guard.submittedCommands()) != 0 {
				t.Fatal("rejected form/state differs", formTarget)
			}
		}) {
			return
		}
	}
	if !secondRatioDelta {
		if !t.Run("newcomer-bad-ratios-five-autocommit-writes", func(t *testing.T) {
			start := len(guard.submittedCommands())
			body := url.Values{"content": {"owned submit"}, "FaceSelect": {"1.gif"}}.Encode()
			w := request(t, "newcomer-submit", "POST", formTarget, body, 200)
			checkCommands(t, start, 0, 1, 2, 3, 5)
			want := state{Records: 1, Total: 1, Money: 818, Experience: 3065, Medal: "43.gif", Messages: 1}
			if got := read(t); got != want {
				t.Fatal(got, want)
			}
			var stored string
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT content FROM wap_qiandao WHERE userid=1001").Scan(&stored); err != nil || stored != "[img]/Signin/face/1.gif[/img]owned submit" {
				t.Fatal(stored, err)
			}
			var stamp string
			var nickname sql.NullString
			var order sql.NullInt64
			var isnew, issystem int
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT DATE_FORMAT(addtime,'%Y-%m-%d %H:%i:%s'),tonickname,HangBiaoShi,isnew,issystem FROM wap_message WHERE touserid=1001").Scan(&stamp, &nickname, &order, &isnew, &issystem); err != nil || stamp != "2026-11-09 12:34:00" || nickname.Valid || order.Valid || isnew != 1 || issystem != 0 {
				t.Fatal("original message SMALLDATETIME/default/NULL fields", stamp, nickname, order, isnew, issystem, err)
			}
			contains(t, w.Body.String(), "808\u4e2a\u5e01\u30013045\u70b9\u7ecf\u9a8c", "\u60a8\u7684\u7b7e\u5230\u6b21\u6570\uff1a1\u6b21", "\u60a8\u5df2\u8fde\u7eed\u7b7e\u5230\uff1a1\u5929")
		}) {
			return
		}
		if !t.Run("today-same-user-other-site-is-duplicate", func(t *testing.T) {
			exec("UPDATE wap_qiandao SET siteid=2000 WHERE userid=1001")
			before := read(t)
			start := len(guard.submittedCommands())
			w := request(t, "cross-site-duplicate", "GET", formTarget, "", 200)
			checkCommands(t, start)
			if read(t) != before {
				t.Fatal("duplicate changed business data")
			}
			contains(t, w.Body.String(), "\u4e00\u5929\u53ea\u80fd\u7b7e\u5230\u4e00\u6b21\u54e6\uff0c\u4eb2\uff01", "\u4eca\u65e5\u4e4b\u661f\u8fd8\u672a\u4ea7\u751f")
		}) {
			return
		}
		if !t.Run("old-streak-cap-both-rewards-use-coin-ratio", func(t *testing.T) {
			exec("UPDATE wap_qiandao SET siteid=1000,`date`=? WHERE userid=1001", guestbookChainNow.AddDate(0, 0, -1))
			exec("INSERT INTO wap_qiandao (userid,content,`date`,siteid) VALUES (1002,'other today',?,1000)", guestbookChainNow)
			exec("INSERT INTO wap_qiandao_total (userid,Total,LastSigninTime,siteid) VALUES (1002,2,?,1000)", guestbookChainNow)
			exec("UPDATE wap_qiandao_total SET Total=8,LastSigninTime=? WHERE userid=1001", guestbookChainNow.AddDate(0, 0, -1))
			exec("UPDATE wap_qiandao_config SET CoinIncrease='1.50',ExperienceIncrease='2.00' WHERE siteid=1000")
			start := len(guard.submittedCommands())
			w := request(t, "old-submit", "POST", formTarget, "content=owned-old&FaceSelect=", 200)
			checkCommands(t, start, 0, 4, 5)
			want := state{Records: 2, Total: 9, Money: 1045, Experience: 3521, Medal: "43.gif", Messages: 1}
			if got := read(t); got != want {
				t.Fatal(got, want)
			}
			contains(t, w.Body.String(), "227\u4e2a\u5e01\u3001456\u70b9\u7ecf\u9a8c", "\u60a8\u7684\u7b7e\u5230\u6b21\u6570\uff1a2\u6b21", "\u60a8\u5df2\u8fde\u7eed\u7b7e\u5230\uff1a9\u5929")
		}) {
			return
		}
	}
	if !t.Run("unused-second-ratio-fails-after-two-commits", func(t *testing.T) {
		if !secondRatioDelta {
			exec("DELETE FROM wap_qiandao WHERE userid=1001 AND `date`='2026-11-09 12:34:12'")
			exec("UPDATE wap_qiandao_total SET Total=8,LastSigninTime='2026-11-08 12:34:12' WHERE userid=1001")
			exec("UPDATE wap_qiandao_config SET ExperienceIncrease='bad' WHERE siteid=1000")
		}
		before := read(t)
		start := len(guard.submittedCommands())
		// This qualifies the reached state, NOT original ASP.NET error-page bytes.
		request(t, "bad-second-ratio", "POST", formTarget, "content=owned-failed&FaceSelect=", 503)
		if !errors.Is(observed.lastError, legacy.ErrCLRFormat) {
			t.Fatal("original second ratio format error", observed.lastError)
		}
		checkCommands(t, start, 0, 4)
		want := before
		want.Records++
		want.Total++
		if got := read(t); got != want {
			t.Fatal("failed conversion rolled back or rewarded", got, want)
		}
		var stamp, lastSignin string
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT DATE_FORMAT(`date`,'%Y-%m-%d %H:%i:%s') FROM wap_qiandao WHERE userid=1001 AND content='owned-failed'").Scan(&stamp); err != nil || stamp != "2026-11-09 12:34:12" {
			t.Fatal("first committed civil timestamp", stamp, err)
		}
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT DATE_FORMAT(LastSigninTime,'%Y-%m-%d %H:%i:%s') FROM wap_qiandao_total WHERE userid=1001").Scan(&lastSignin); err != nil || lastSignin != stamp {
			t.Fatal("second committed civil timestamp", lastSignin, stamp, err)
		}
		t.Log("SIGNIN_SECOND_RATIO_PARTIAL_COMMITS", "ErrCLRFormat", "writes", 2, "no reward or rollback", stamp)
	}) {
		return
	}
	wantRequests := 8
	if delta {
		wantRequests = 6
	}
	if secondRatioDelta {
		wantRequests = 3
	}
	if requests != wantRequests {
		t.Fatal("unexpected fresh HTTP count", requests)
	}
	data, err := json.Marshal(struct {
		Database string
		Requests int
		Commands []string
		Final    state
	}{h.name, requests, guard.submittedCommands(), read(t)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "submit-observations.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("SIGNIN_SUBMIT_HTTP_WITNESS", h.name, "requests", requests, "commands", len(guard.submittedCommands()), fmt.Sprintf("%x", sha256.Sum256(data)))
}
