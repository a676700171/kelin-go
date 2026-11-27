package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

// One explicitly requested development login, not the closed live acceptance
// matrix. Hooks observe and call the real callbacks; normal login/Visit writes
// are not replaced. Credentials, SID and response contents are never logged.
func TestWAPLoginDevelopmentDiagnoseOnce(t *testing.T) {
	if os.Getenv("KELIN_TEST_WAP_LOGIN_DIAGNOSE") != "1" {
		t.Skip("explicit single development login diagnosis required")
	}
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	password, ok := os.LookupEnv("KELIN_TEST_PREVIEW_PASSWORD")
	if path == "" || !ok {
		t.Fatal("existing development login prerequisites missing")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" {
		t.Fatal("unexpected development configuration")
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal("read pool unavailable")
	}
	defer db.Close()
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	a, err := users.FindWAPByName(context.Background(), 1000, "wap")
	if err != nil || a == nil || a.UserID != 1000 || !legacy.WAPPasswordMatches(a.Password, password) {
		t.Fatal("existing account prerequisite failed; no login submitted")
	}
	commands, err := database.OpenLegacyCommandPool(cfg.MySQL)
	if err != nil {
		t.Fatal("command pool unavailable")
	}
	defer commands.Close()
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal("settings unavailable")
	}
	statics, err := NewWAPPageStatics(settings)
	if err != nil {
		t.Fatal("page statics unavailable")
	}
	resource := cfg.Legacy.CultureResource
	if !filepath.IsAbs(resource) {
		resource = filepath.Join(filepath.Dir(path), resource)
	}
	culture, err := clrculture.LoadFile(resource)
	if err != nil {
		t.Fatal("configured culture unavailable")
	}
	selfFile := cfg.SelfLicense.StateFile
	if !filepath.IsAbs(selfFile) {
		selfFile = filepath.Join(filepath.Dir(path), selfFile)
	}
	licenses, err := licensing.OpenAuthority(selfFile, cfg.SelfLicense.TrustedPublicKey, cfg.SelfLicense.CanIssue)
	if err != nil {
		t.Fatal("existing license authority unavailable")
	}
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal("session store unavailable")
	}
	bll := repository.NewWAPBLLRuntimeWithCommands(users, commands, time.Now)
	f := LegacyFlow{Users: users, MobileUAs: repository.MobileUAs{DB: db, Timeout: cfg.MySQL.QueryTimeout},
		WAPSettings: settings, WAPStatics: statics, WAPBLL: bll, Culture: culture,
		Sessions: sessions, Now: time.Now, TickCount: legacy.EnvironmentTickCount,
		CheckIPTime: cfg.Legacy.CheckIPTime, SelfLicenses: licenses, OfficialDomain: cfg.Branding.OfficialDomain}
	f.WAPCache = NewWAPCacheRuntime(settings, bll, time.Now, culture)
	runtime, err := NewLegacySiteRuntime(f)
	if err != nil {
		t.Fatal("site runtime unavailable")
	}
	s, err := auth.NewWAPLoginState(settings.GetAppString)
	if err != nil {
		t.Fatal("login constructor unavailable")
	}
	saveSID := os.Getenv("KELIN_TEST_LOGIN_SAVE_SID")
	if saveSID == "" {
		saveSID = "0"
	}
	if saveSID != "0" && saveSID != "1" {
		t.Fatal("unexpected login mode")
	}
	form := url.Values{"action": {"login"}, "logname": {"wap"}, "logpass": {password}, "savesid": {saveSID}, "backurl": {"wapindex.aspx?siteid=1000"}}
	target := "http://127.0.0.1:8080/WapLogin.aspx?siteid=1000&sid=-3-0-0-0-240"
	if os.Getenv("KELIN_TEST_LOGIN_FORM_ONLY") == "1" {
		target = "http://127.0.0.1:8080/waplogin.aspx"
		form.Set("siteid", "1000")
		form.Set("classid", "0")
		form.Set("sid", "-3-0-0-0-240")
	}
	native := os.Getenv("KELIN_TEST_LOGIN_NATIVE_REQUEST") == "1"
	if native {
		form.Set("backurl", "")
		form.Set("g", "\u767b \u5f55")
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	c.Request.RemoteAddr = "127.0.0.1:45678"
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if os.Getenv("KELIN_TEST_LOGIN_BROWSER_UA") == "1" || native {
		c.Request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/192.0.2.61 Safari/537.36 Edg/192.0.2.61")
	}
	if native {
		get := httptest.NewRecorder()
		gc, _ := gin.CreateTestContext(get)
		gc.Request = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/WapLogin.aspx?siteid=1000&sid=-3-0-0-0-240", nil)
		gc.Request.RemoteAddr = c.Request.RemoteAddr
		gc.Request.Header.Set("User-Agent", c.Request.UserAgent())
		if err := runtime.ServeWAPLogin(gc); err != nil || get.Code != http.StatusOK {
			t.Fatal("native session GET prerequisite failed")
		}
		for _, cookie := range get.Result().Cookies() {
			c.Request.AddCookie(cookie)
		}
		c.Request.Header.Set("Referer", gc.Request.URL.String())
		c.Request.Header.Set("Origin", "http://127.0.0.1:8080")
	}
	var stages []string
	err = runtime.loadLoginHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, &wapLoginHTTPHooks{
		Load: func(s *auth.WAPLoginState, base auth.WAPHomepageSteps, page auth.WAPLoginPageSteps) error {
			flag, update, find, check, visit := page.FcountFlag, page.UpdateSQL, page.FindByName, page.CheckUser, page.Visit
			page.FcountFlag = func(site, user, ip legacy.Text) (legacy.Text, error) {
				stages = append(stages, "FcountFlag:enter")
				v, err := flag(site, user, ip)
				if err == nil {
					stages = append(stages, "FcountFlag:ok")
				}
				return v, err
			}
			page.UpdateSQL = func(saved any, source legacy.Text) (int64, error) {
				stages = append(stages, "UpdateSQL:enter")
				v, err := update(saved, source)
				if err == nil {
					stages = append(stages, "UpdateSQL:ok")
				}
				return v, err
			}
			page.FindByName = func(saved any, site int64, name legacy.Text) (*auth.Account, error) {
				stages = append(stages, "FindByName:enter")
				v, err := find(saved, site, name)
				if err == nil {
					stages = append(stages, "FindByName:ok")
				}
				return v, err
			}
			page.CheckUser = func(s *auth.WAPLoginState) error {
				stages = append(stages, "CheckUser:enter")
				err := check(s)
				if err == nil {
					stages = append(stages, "CheckUser:ok")
				}
				return err
			}
			page.Visit = func(message legacy.Text) error {
				stages = append(stages, "Visit:enter")
				err := visit(message)
				if err == nil {
					stages = append(stages, "Visit:ok")
				}
				return err
			}
			return auth.LoadWAPLogin(s, base, page)
		},
	})
	t.Log("reached stages:", stages)
	if err != nil {
		safe := strings.ReplaceAll(strings.ReplaceAll(err.Error(), password, "[redacted]"), a.Password, "[redacted]")
		t.Fatal("single diagnosed login failed:", safe)
	}
	if s.INFO.String() != "OK" || w.Code != http.StatusOK {
		t.Fatal("login did not reach original OK/200")
	}
	t.Log("single original login reached OK/200; response and credentials withheld")
}
