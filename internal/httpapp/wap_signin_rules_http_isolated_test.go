package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsolatedSigninRulesHTTP(t *testing.T) {
	if os.Getenv("KELIN_SIGNIN_RULES_HTTP_ISOLATED") != "1" {
		t.Skip("explicit isolated Signin rules HTTP acceptance")
	}
	run := os.Getenv("KELIN_SIGNIN_RULES_HTTP_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-signin-rules-http-")
	_, nonceErr := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || len(nonce) != 32 || nonceErr != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("missing nonce evidence directory")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("evidence directory not present", err)
	}
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_SIGNIN_RULES_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		return &signinHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}
	})
	prepareSigninHTTPExtraTables(t, h)
	seedAlbumAuthenticatedHTTP(t, h)
	delta := os.Getenv("KELIN_SIGNIN_RULES_HTTP_DELTA") == "1"
	if delta {
		// Seed only this fresh owned Config: the successful default-rules HTTP
		// node is filtered out, not replayed to prepare the remaining branch.
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		if _, err := h.fixture.ExecContext(h.ctx, signinHTTPInsert(), 100, 100, "_", 60, 1, "1.05", "1.05", 10, 3, 2, 2, 2, 2, 30, "isolated rule greeting", "isolated rule site", 1000); err != nil {
			t.Fatal("owned delta Config baseline", err)
		}
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	requests := 0
	request := func(t *testing.T, label, path string) string {
		t.Helper()
		relative, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		u := origin.ResolveReference(relative)
		if u.Host != origin.Host || u.Scheme != origin.Scheme {
			t.Fatal("outside owned origin")
		}
		r := httptest.NewRequest("GET", u.String(), nil)
		r.RemoteAddr = "127.0.0.1:30000"
		r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
		for _, cookie := range jar.Cookies(u) {
			r.AddCookie(cookie)
		}
		r = r.WithContext(context.WithValue(h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
		w := httptest.NewRecorder()
		h.handler.ServeHTTP(w, r)
		jar.SetCookies(u, w.Result().Cookies())
		requests++
		t.Logf("SIGNIN_RULES_HTTP %s GET status=%d bytes=%d sha256=%x", label, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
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
		failures, _ := h.guard.snapshot()
		body := w.Body.String()
		if w.Code != 200 || len(failures) != 0 || strings.Contains(body, "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(body, "Operation failed.") {
			t.Fatalf("%s status=%d failures=%v body=%s", label, w.Code, failures, body)
		}
		return body
	}
	contains := func(t *testing.T, body string, fragments ...string) {
		t.Helper()
		for _, fragment := range fragments {
			if !strings.Contains(body, fragment) {
				t.Fatalf("missing original rules fragment %q: %s", fragment, body)
			}
		}
	}
	entry := "/Signin/Signin.aspx?Action=Rules&siteid=1000&sid=-2-0-1-0-320"
	t.Run("guest-default-rules-from-home-link", func(t *testing.T) {
		body := request(t, "default-rules", entry+"&Mod=Rules")
		contains(t, body, "<div class=\"title\">\u7b7e\u5230\u89c4\u5219.[<a href=\"Signin.aspx?Action=index&amp;siteid=1000&amp;sid=", "\u57fa\u7840\u503c\uff1a100\u5e01/100\u7ecf\u9a8c", "\u6bcf\u65e5\u9012\u589e\uff1a1.05\u500d\u5e01/1.05\u500d\u7ecf\u9a8c", "\u9012\u589e\u4e0a\u9650\uff1a30\u5929", "\u9996\u6b21\u7b7e\u5230\u5956\u52b1\uff1a2\u500d\u5e01/2\u500d\u7ecf\u9a8c", "\u500d\u7ecf\u9a8c+\u591c\u732b\u52cb\u7ae0\u4e00\u679a</div>", `<div class="mylink">`)
		if strings.Contains(body, `<textarea name="content"`) || strings.Contains(body, "\u9012\u589e\u4e0a\u9650\uff1a60\u5929") {
			t.Fatal("Rules substituted homepage or SigninCap")
		}
	})
	t.Run("rules-ignore-mod-and-preserve-ratio-text", func(t *testing.T) {
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		result, err := h.fixture.ExecContext(h.ctx, "UPDATE wap_qiandao_config SET coin=11,experience=13,SigninCap=37,CoinIncrease='.010',ExperienceIncrease='1.50',FirstSigninCoin=17,FirstSigninExperience=19,ALLFirstSigninCoin=23,ALLFirstSigninExperience=29,ALLCoinIncrease=31 WHERE siteid=1000")
		if err != nil {
			t.Fatal("owned Rules fixture", err)
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			t.Fatal("fixture Config membership differs", n, err)
		}
		body := request(t, "custom-rules", "/sIgNiN/sIgNiN.AsPx?Action=Rules&Mod=New&siteid=1000&sid=-2-0-1-0-320")
		contains(t, body, "\u57fa\u7840\u503c\uff1a11\u5e01/13\u7ecf\u9a8c", "\u6bcf\u65e5\u9012\u589e\uff1a.010\u500d\u5e01/1.50\u500d\u7ecf\u9a8c", "\u9012\u589e\u4e0a\u9650\uff1a31\u5929", "*\u9996\u6b21\u7b7e\u5230\u8d60\u9001\u9884\u8bbe\u768417\u500d\u5e01\uff0c19\u500d\u7ecf\u9a8c", "*\u6bcf\u65e5\u7b2c\u4e00\u4e2a\u7b7e\u5230\u8005\u5956\u52b123\u500d\u5e01\uff0c29\u500d\u7ecf\u9a8c", "\u9996\u6b21\u7b7e\u5230\u5956\u52b1\uff1a17\u500d\u5e01/19\u500d\u7ecf\u9a8c", "\u5168\u7ad9\u5f53\u5929\u9996\u4e2a\u7b7e\u5230\u5956\u52b1\uff1a<br/>23\u500d\u5e01/29\u500d\u7ecf\u9a8c", `<div class="mylink">`)
		if strings.Contains(body, "\u9012\u589e\u4e0a\u9650\uff1a37\u5929") || strings.Contains(body, "Top1.") || strings.Contains(body, `<textarea name="content"`) {
			t.Fatal("Rules Mod=New reached Page/home or wrong cap")
		}
	})
	_, writes := h.guard.snapshot()
	insert := 0
	for _, write := range writes {
		if strings.HasPrefix(write, signinHTTPInsert()+";") {
			insert++
		}
		if strings.HasPrefix(write, signinHTTPReset+";") || strings.HasPrefix(write, signinHTTPDelete+";") {
			t.Fatal("Rules unexpectedly reached reset/Page delete", writes)
		}
	}
	wantRequests, wantInsert := 2, 1
	if delta {
		wantRequests, wantInsert = 1, 0
	}
	if requests != wantRequests || insert != wantInsert {
		t.Fatal("Rules request/default Config counts differ", requests, insert)
	}
	t.Log("SIGNIN_RULES_HTTP_WITNESS", h.name, "requests", requests, "default-insert", insert)
}
