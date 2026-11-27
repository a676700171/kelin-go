package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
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
)

var signinAdminHTTPWrites = []string{
	"UPDATE `wap_qiandao_config` SET `Sitename`=?,`face`=?,`Greetings`=?,`DLLKEY`=? WHERE `siteid`=CAST(? AS DECIMAL(38,0))",
	"UPDATE `wap_qiandao_config` SET `coin`=CAST(? AS DECIMAL(38,0)),`experience`=CAST(? AS DECIMAL(38,0)),`CoinIncrease`=?,`ExperienceIncrease`=?,`ALLCoinIncrease`=CAST(? AS DECIMAL(38,0)),`FirstSigninCoin`=CAST(? AS DECIMAL(38,0)),`FirstSigninExperience`=CAST(? AS DECIMAL(38,0)),`ALLFirstSigninCoin`=CAST(? AS DECIMAL(38,0)),`ALLFirstSigninExperience`=CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0))",
	"UPDATE `wap_qiandao_config` SET `SigninCap`=CAST(? AS DECIMAL(38,0)),`SigninFloor`=CAST(? AS DECIMAL(38,0)),`NewSigninTop`=CAST(? AS DECIMAL(38,0)),`StarSigninTop`=CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0))",
}

type signinAdminHTTPPolicy struct {
	base     *signinHTTPPolicy
	commands []string
}

func signinAdminHTTPWrite(q string) bool {
	for _, allowed := range signinAdminHTTPWrites {
		if q == allowed {
			return true
		}
	}
	return false
}
func (g *signinAdminHTTPPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	if signinAdminHTTPWrite(q) {
		return g.base.base.check(ctx, c, albumHTTPNativeIdentitySQL)
	}
	return g.base.check(ctx, c, q)
}
func (g *signinAdminHTTPPolicy) observe(ctx context.Context, c driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
	g.base.observe(ctx, c, q, args, result, err)
	if err == nil && result != nil && signinAdminHTTPWrite(q) {
		g.base.base.mu.Lock()
		defer g.base.base.mu.Unlock()
		g.commands = append(g.commands, q)
	}
}
func (g *signinAdminHTTPPolicy) snapshot() ([]string, []string) { return g.base.snapshot() }
func (g *signinAdminHTTPPolicy) writes() []string {
	g.base.base.mu.Lock()
	defer g.base.base.mu.Unlock()
	return append([]string{}, g.commands...)
}

func TestIsolatedSigninAdminHTTP(t *testing.T) {
	if os.Getenv("KELIN_SIGNIN_ADMIN_HTTP_ISOLATED") != "1" {
		t.Skip("explicit owned Signin Admin HTTP acceptance")
	}
	run := os.Getenv("KELIN_SIGNIN_ADMIN_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-signin-admin-http-")
	_, err := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || len(nonce) != 32 || err != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("owned Admin evidence directory differs")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("owned evidence absent", err)
	}
	var guard *signinAdminHTTPPolicy
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_SIGNIN_ADMIN_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		guard = &signinAdminHTTPPolicy{base: &signinHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}}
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
			t.Fatal("owned Admin fixture", err)
		}
	}
	exec("UPDATE `user` SET managerlvl='00' WHERE userid=1001")
	exec("INSERT INTO wap_qiandao_config (coin,experience,face,SigninCap,SigninFloor,CoinIncrease,ExperienceIncrease,NewSigninTop,StarSigninTop,FirstSigninCoin,FirstSigninExperience,ALLFirstSigninCoin,ALLFirstSigninExperience,ALLCoinIncrease,Greetings,Sitename,DLLKEY,siteid) VALUES (101,203,'',60,1,'1.05','1.05',10,3,4,5,2,3,3,'old greeting','owned Admin','old-key',1000),(901,903,'',60,1,'1.05','1.05',10,3,4,5,2,3,3,'sentinel greeting','sentinel','sentinel-key',2000)")
	configState := func() string {
		t.Helper()
		var state string
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT CONCAT_WS('|',coin,experience,face,SigninCap,SigninFloor,CoinIncrease,ExperienceIncrease,NewSigninTop,StarSigninTop,FirstSigninCoin,FirstSigninExperience,ALLFirstSigninCoin,ALLFirstSigninExperience,ALLCoinIncrease,Greetings,Sitename,DLLKEY) FROM wap_qiandao_config WHERE siteid=1000").Scan(&state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	var sentinelBefore string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT CONCAT_WS('|',coin,experience,Greetings,Sitename,DLLKEY) FROM wap_qiandao_config WHERE siteid=2000").Scan(&sentinelBefore); err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	requests := 0
	request := func(t *testing.T, label, method, path, body string) *httptest.ResponseRecorder {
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
		t.Logf("SIGNIN_ADMIN_HTTP %s %s status=%d bytes=%d sha256=%x", label, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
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
		if w.Code != 200 || observed.lastError != nil || len(failures) != 0 || strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") {
			t.Fatal(label, w.Code, observed.lastError, failures, w.Body.String())
		}
		return w
	}
	contains := func(t *testing.T, body string, parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(body, part) {
				t.Fatal("missing original Admin fragment", part, body)
			}
		}
	}
	entry := "/Signin/Signin.aspx?Action=Admin&siteid=1000&sid=-2-0-1-0-320"
	delta := os.Getenv("KELIN_SIGNIN_ADMIN_HTTP_REFUSED_DELTA") == "1"
	formTarget := func(t *testing.T, body, mod string) string {
		t.Helper()
		for _, form := range albumHTTPElements(albumHTTPDocument(t, body), "form") {
			if favoritesHTTPNativeAttr(form, "name") != "f" {
				continue
			}
			u, err := url.Parse(favoritesHTTPNativeAttr(form, "action"))
			if err != nil {
				t.Fatal(err)
			}
			base, _ := url.Parse(origin.String() + "Signin/Signin.aspx")
			u = base.ResolveReference(u)
			if u.Path != "/Signin/Signin.aspx" || u.Query().Get("Action") != "Admin" || u.Query().Get("Mod") != mod || u.Query().Get("siteid") != "1000" || u.Query().Get("sid") == "" {
				t.Fatal("served Admin form target", u)
			}
			return u.String()
		}
		t.Fatal("served Admin form absent", mod, body)
		return ""
	}
	infoTarget := ""
	if !delta {
		if !t.Run("guest-admin-no-form-no-write", func(t *testing.T) {
			before := configState()
			w := request(t, "guest-admin", "GET", entry+"&Mod=InfoSet", "")
			if strings.Contains(w.Body.String(), "name=\"Sitename\"") || len(guard.writes()) != 0 || configState() != before {
				t.Fatal("guest reached Admin", w.Body.String())
			}
		}) {
			return
		}
		if !t.Run("natural-admin-info-raw-display-then-reload", func(t *testing.T) {
			login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320"
			request(t, "admin-login-get", "GET", login, "")
			form := url.Values{"action": {"login"}, "logname": {"1001"}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"Signin/Signin.aspx?Action=Admin&siteid=1000"}}
			contains(t, request(t, "admin-login-post", "POST", login, form.Encode()).Body.String(), "\u767b\u5f55\u6210\u529f")
			w := request(t, "admin-info-get", "GET", entry+"&Mod=InfoSet", "")
			infoTarget = formTarget(t, w.Body.String(), "InfoSet")
			contains(t, w.Body.String(), "name=\"DLLKEY\" value=\"888\"", "name=\"Greetings\" value=\"old greeting\"")
			form = url.Values{"Mod": {"InfoSet"}, "Sitename": {"new Admin"}, "face": {"a_1.gif"}, "Greetings": {"new greeting"}, "DLLKEY": {"posted-key"}, "password": {"guestbook-http-fixture"}}
			w = request(t, "admin-info-post", "POST", infoTarget, form.Encode())
			contains(t, w.Body.String(), "\u66f4\u65b0\u6210\u529f\uff01", "name=\"Sitename\" value=\"new Admin\"", "name=\"Greetings\" value=\"old greeting\"")
			if !reflect.DeepEqual(guard.writes(), signinAdminHTTPWrites[:1]) {
				t.Fatal(guard.writes())
			}
			var name, face, greeting, key string
			if err := h.fixture.QueryRowContext(h.ctx, "SELECT Sitename,face,Greetings,DLLKEY FROM wap_qiandao_config WHERE siteid=1000").Scan(&name, &face, &greeting, &key); err != nil || name != "new Admin" || face != "a_1.gif" || greeting != "new greeting" || key != "posted-key" {
				t.Fatal(name, face, greeting, key, err)
			}
			contains(t, request(t, "admin-info-reload", "GET", infoTarget, "").Body.String(), "name=\"Greetings\" value=\"new greeting\"")
		}) {
			return
		}
		if !t.Run("coin-served-form-nine-fields-site-only", func(t *testing.T) {
			w := request(t, "admin-coin-get", "GET", entry+"&Mod=CoinSet", "")
			target := formTarget(t, w.Body.String(), "CoinSet")
			form := url.Values{"Mod": {"CoinSet"}, "coin": {"11"}, "experience": {"22"}, "CoinIncrease": {"1.50"}, "ExperienceIncrease": {"2.00"}, "ALLCoinIncrease": {"3"}, "FirstSigninCoin": {"4"}, "FirstSigninExperience": {"5"}, "ALLFirstSigninCoin": {"6"}, "ALLFirstSigninExperience": {"7"}, "password": {"guestbook-http-fixture"}}
			w = request(t, "admin-coin-post", "POST", target, form.Encode())
			contains(t, w.Body.String(), "\u66f4\u65b0\u6210\u529f\uff01", "name=\"coin\" value=\"11\"", "name=\"ExperienceIncrease\" value=\"2.00\"")
			if !reflect.DeepEqual(guard.writes(), signinAdminHTTPWrites[:2]) {
				t.Fatal(guard.writes())
			}
			if got := configState(); got != "11|22|a_1.gif|60|1|1.50|2.00|10|3|4|5|6|7|3|new greeting|new Admin|posted-key" {
				t.Fatal(got)
			}
		}) {
			return
		}
		if !t.Run("other-served-form-four-fields-no-range-normalization", func(t *testing.T) {
			w := request(t, "admin-other-get", "GET", entry+"&Mod=OtherSet", "")
			target := formTarget(t, w.Body.String(), "OtherSet")
			form := url.Values{"Mod": {"OtherSet"}, "SigninCap": {"-1"}, "SigninFloor": {"2"}, "NewSigninTop": {"9"}, "StarSigninTop": {"10"}, "password": {"guestbook-http-fixture"}}
			w = request(t, "admin-other-post", "POST", target, form.Encode())
			contains(t, w.Body.String(), "\u66f4\u65b0\u6210\u529f\uff01", "name=\"SigninCap\" value=\"-1\"")
			if !reflect.DeepEqual(guard.writes(), signinAdminHTTPWrites) {
				t.Fatal(guard.writes())
			}
			if got := configState(); got != "11|22|a_1.gif|-1|2|1.50|2.00|9|10|4|5|6|7|3|new greeting|new Admin|posted-key" {
				t.Fatal(got)
			}
		}) {
			return
		}
	} else {
		// Fresh login is an owned fixture control. The earlier PASS receipt
		// supplies the actual InfoSet form action, not a replay of its GET/save.
		login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320"
		request(t, "delta-login-get", "GET", login, "")
		form := url.Values{"action": {"login"}, "logname": {"1001"}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"Signin/Signin.aspx?Action=Admin&siteid=1000"}}
		contains(t, request(t, "delta-login-post", "POST", login, form.Encode()).Body.String(), "\u767b\u5f55\u6210\u529f")
		infoTarget = entry + "&Mod=InfoSet"
	}
	if !t.Run("raw-mod-mismatch-and-wrong-password-zero-writes", func(t *testing.T) {
		before := configState()
		// Empty Form Mod makes GetRequestValue fall back to query InfoSet,
		// while the independently read raw Form Mod remains empty and refuses.
		form := url.Values{"Mod": {""}, "Sitename": {"refused"}, "face": {"b_2.gif"}, "Greetings": {"refused"}, "DLLKEY": {"refused"}, "password": {"guestbook-http-fixture"}}
		request(t, "admin-mod-mismatch", "POST", infoTarget, form.Encode())
		form.Set("Mod", "InfoSet")
		form.Set("password", "wrong")
		contains(t, request(t, "admin-wrong-password", "POST", infoTarget, form.Encode()).Body.String(), "\u9519\u8bef\uff1a\u5bc6\u7801\u9519\u8bef")
		want := signinAdminHTTPWrites
		if delta {
			want = []string{}
		}
		if configState() != before || !reflect.DeepEqual(guard.writes(), want) {
			t.Fatal("refused Admin changed data", guard.writes())
		}
	}) {
		return
	}
	var sentinelAfter string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT CONCAT_WS('|',coin,experience,Greetings,Sitename,DLLKEY) FROM wap_qiandao_config WHERE siteid=2000").Scan(&sentinelAfter); err != nil || sentinelAfter != sentinelBefore {
		t.Fatal("other site changed", sentinelAfter, sentinelBefore, err)
	}
	var money, experience int64
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT money,expR FROM `user` WHERE userid=1001").Scan(&money, &experience); err != nil || money != 10 || experience != 20 {
		t.Fatal("Admin changed user rewards", money, experience, err)
	}
	wantRequests := 12
	if delta {
		wantRequests = 4
	}
	if requests != wantRequests {
		t.Fatal("fresh Admin request count", requests)
	}
	data, err := json.Marshal(struct {
		Database         string
		Requests         int
		Commands         []string
		Config, Sentinel string
	}{h.name, requests, guard.writes(), configState(), sentinelAfter})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "admin-observations.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("SIGNIN_ADMIN_HTTP_WITNESS %s requests=%d writes=%d sha256=%x", h.name, requests, len(guard.writes()), sha256.Sum256(data))
}
