package httpapp

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Opt-in real development HTTP login. No fixture users, password resets,
// schema changes or direct DML: writes are the original login/Visit actions.
func TestWAPLoginLiveCommonFlows(t *testing.T) {
	if os.Getenv("KELIN_TEST_WAP_LOGIN_LIVE") != "1" {
		t.Skip("explicit live login replay required")
	}
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	password, ok := os.LookupEnv("KELIN_TEST_PREVIEW_PASSWORD")
	if !ok || path == "" {
		t.Fatal("live login prerequisites missing")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal("local configuration unavailable")
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" {
		t.Fatal("unexpected local development target")
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal("local read pool unavailable")
	}
	defer db.Close()
	users := repository.Users{DB: db, Timeout: 5 * time.Second}
	a, err := users.FindWAPByName(context.Background(), 1000, "wap")
	if err != nil || a == nil || a.UserID != 1000 || !legacy.WAPPasswordMatches(a.Password, password) {
		t.Fatal("existing preview account prerequisite failed")
	}
	digest, err := legacy.WAPSessionDigest(a.UserID, a.Password)
	if err != nil {
		t.Fatal("preview digest prerequisite failed")
	}
	for _, save := range []string{"0", "1"} {
		t.Run("savesid="+save, func(t *testing.T) {
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
			base := "http://127.0.0.1:8080"
			read := func(r *http.Response) string {
				defer r.Body.Close()
				body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
				if err != nil || r.StatusCode != 200 {
					t.Fatal("live response failed", r.StatusCode)
				}
				return string(body)
			}
			response, err := client.Get(base + "/WapLogin.aspx?siteid=1000&sid=-4-0-0-0-320")
			if err != nil {
				t.Fatal("live login GET unavailable")
			}
			get := read(response)
			if !strings.Contains(get, `name="logname"`) {
				t.Fatal("original login form missing")
			}
			response, err = client.PostForm(base+"/WapLogin.aspx?siteid=1000&sid=-4-0-0-0-320", url.Values{"action": {"login"}, "logname": {"wap"}, "logpass": {password}, "savesid": {save}, "backurl": {"wapindex.aspx?siteid=1000"}})
			if err != nil {
				t.Fatal("live login POST unavailable")
			}
			post := read(response)
			if !strings.Contains(post, "\u767b\u5f55\u6210\u529f") {
				t.Fatal("real login did not reach OK")
			}
			var saved string
			if err := db.QueryRow("SELECT SidTimeOut FROM `user` WHERE userid=1000 AND siteid=1000").Scan(&saved); err != nil || saved != digest {
				t.Fatal("real saved SID digest differs")
			}
			matches := regexp.MustCompile(`href="([^"]*wapindex\.aspx\?siteid=1000&amp;sid=[^"]+)"`).FindStringSubmatch(post)
			if len(matches) != 2 {
				t.Fatal("original successful return link missing")
			}
			link := html.UnescapeString(matches[1])
			parsed, err := url.Parse(link)
			if err != nil {
				t.Fatal("return link parse failed")
			}
			sid := parsed.Query().Get("sid")
			suffix := "-4-0-0-0-320"
			if !strings.HasSuffix(sid, suffix) {
				t.Fatal("original SID suffix differs")
			}
			cookieOK := false
			for _, c := range response.Cookies() {
				if save == "0" && c.Name == "sid127" && c.Value == sid && !c.Expires.IsZero() {
					cookieOK = true
				}
				if save == "1" && c.Name == "sid1000" && c.Value == "" && c.Expires.IsZero() {
					cookieOK = true
				}
			}
			if !cookieOK {
				t.Fatal("original cookie branch differs")
			}
			if save == "0" {
				payload, err := legacy.DecodeSIDPayload(strings.TrimSuffix(sid, suffix))
				parts := strings.Split(payload, "_")
				if err != nil || len(parts) != 5 || parts[0] != "1000" || parts[2] != "1000" || parts[3] != "0" || parts[4] != digest {
					t.Fatal("original SID token fields differ")
				}
			} else if sid != suffix {
				t.Fatal("secure mode exposed token in URL")
			}
			if !parsed.IsAbs() {
				link = base + "/" + strings.TrimPrefix(link, "/")
			}
			response, err = client.Get(link)
			if err != nil {
				t.Fatal("authenticated revisit unavailable")
			}
			revisit := read(response)
			if strings.Contains(revisit, "\u6e38\u5ba2") || !strings.Contains(revisit, "\u8d85\u7ea7\u7ba1\u7406\u5458") {
				t.Fatal("same-session homepage did not restore existing member identity")
			}
			t.Log("real GET/POST=200; saved digest, original cookie/token and same-session member revisit verified")
		})
	}
}
