package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	"kelin-go/internal/repository"
)

// This is a live read-only input smoke test, not an original HTTP-output oracle.
func TestMySQLWAPRenderCurrentInputs(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires explicit managed MySQL configuration and culture resource")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed development MySQL", err)
	}
	resource := cfg.Legacy.CultureResource
	if resource == "" {
		t.Fatal("real rendering requires the actual configured culture resource")
	}
	if !filepath.IsAbs(resource) {
		resource = filepath.Join(filepath.Dir(path), resource)
	}
	culture, err := clrculture.LoadFile(resource)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal(err)
	}
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntime(users, time.Now)
	cache := NewWAPCacheRuntime(settings, bll, time.Now, culture)
	flow := LegacyFlow{Users: users, WAPBLL: bll, WAPCache: cache, WAPSettings: settings, Culture: culture, Now: time.Now}
	flow.WAPStatics, err = NewWAPPageStatics(settings)
	if err != nil {
		t.Fatal("actual PageWap static settings", err)
	}
	ctx := context.Background()
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(path)), ".tools", "legacy-db", "wap-sum-original-20261030.json"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "D3F911B28C8DEF57E3B2E5DF59E027F37D18A87D7279EBD8AEBBC8E0F4746B98" {
		t.Fatal("independent original SUM evidence changed", err)
	}
	var sumSource struct {
		Cases []struct {
			Name   string
			Tables []struct {
				Rows [][]struct{ Type, Invariant string }
			}
		}
	}
	if err := json.Unmarshal(raw, &sumSource); err != nil || len(sumSource.Cases) != 24 || sumSource.Cases[0].Name != "current-vcount" || len(sumSource.Cases[0].Tables) != 1 || len(sumSource.Cases[0].Tables[0].Rows) != 1 || len(sumSource.Cases[0].Tables[0].Rows[0]) != 1 || sumSource.Cases[0].Tables[0].Rows[0][0].Type != "System.Int64" {
		t.Fatal("incomplete original SUM current-input evidence", err)
	}
	wantAllCount := sumSource.Cases[0].Tables[0].Rows[0][0].Invariant
	wantCounts := map[string]legacy.Text{}
	if source := os.Getenv("KELIN_TEST_COUNT_SOURCE"); source != "" {
		raw, err := os.ReadFile(source)
		if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapCountSourceHash {
			t.Fatal("original GetCount source smoke evidence changed", err)
		}
		var captured struct {
			Cases []struct{ Kind, Site, Result legacy.Text }
		}
		if err := json.Unmarshal(raw, &captured); err != nil {
			t.Fatal(err)
		}
		for _, c := range captured.Cases {
			if c.Site.String() == "wap" && c.Kind != nil {
				wantCounts[c.Kind.String()] = c.Result
			}
		}
	}
	counts := func() [5]int64 {
		var result [5]int64
		for n, table := range []string{"user", "class", "wap2_style", "wap3_style", "vcount"} {
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&result[n]); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	before := counts()
	text := legacy.TextFromString
	steps := flow.homepageSteps(ctx, auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	b, err := steps.Bootstrap.NewBLL(text("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	model, err := steps.Defaults.LookupSite(b, text("1000"))
	if err != nil || model == nil {
		t.Fatal("real complete site model missing", err)
	}
	if _, ok := model.(*auth.WAPUserModel); !ok {
		t.Fatal("renderer received a shortened site projection")
	}
	nonempty := 0
	containsGreeting := func(value string) bool {
		for _, greeting := range []string{"\u65e9\u4e0a\u597d\uff01", "\u4e0a\u5348\u597d\uff01", "\u4e2d\u5348\u597d\uff01", "\u4e0b\u5348\u597d\uff01", "\u665a\u4e0a\u597d\uff01", "\u5348\u591c\u597d\uff01"} {
			if strings.Contains(value, greeting) {
				return true
			}
		}
		return false
	}
	for _, ver := range []string{"2", "4"} {
		var css legacy.Text
		if ver == "2" {
			buffer, err := steps.Body.LookupCSS(text("1000"), text("0"))
			if err != nil || buffer == nil {
				t.Fatal("real WAP CSS helper failed", err)
			}
			css = buffer.Text
		} else {
			var err error
			css, err = steps.Page.WebTemplate.Template.CSS(text("1000"), text("0"))
			if err != nil {
				t.Fatal("real WEB CSS helper failed", err)
			}
		}
		if len(css) != 0 {
			nonempty++
		}
		w := &auth.WAPWMLContext{Site: model, User: auth.NewWAPUserModel(), Class: auth.NewWAPClassModel(), CSS: css, Ver: text(ver), Width: text("240"), Lang: text("0"), DefaultLang: text("0"),
			SiteID: text("1000"), UserID: text("0"), ClassID: text("0"), HTTPStart: text("http://site.test/"), URL: text("http://site.test/wapindex.aspx"),
			SID: text("input-smoke"), SID1: text("input-smoke"), CS: text("0"), MyUA: text("0"), ShowLink: text(""), ManagerLevel: text("02"),
			GlobalTop: text("[hello]|[vs]|[siteid]"), GlobalDown: text("[hello]|[vs]|[siteid]"), Title: text("input-smoke")}
		top, err := steps.Page.Top(text("input-smoke"), w)
		if err != nil || !strings.Contains(top.String(), "<title>input-smoke</title>") || !strings.Contains(top.String(), "1000") || !containsGreeting(top.String()) {
			t.Fatal("real inputs did not reach actual Top/ToWML", ver, err)
		}
		body, err := steps.Page.Convert(text(" [b][siteid][/b]|[userid]|[domain]"), w)
		if err != nil || body.String() != " <b>1000</b>|0|site.test" {
			t.Fatal("actual bundle transformed current model context incorrectly", ver, body, err)
		}
		hello, err := steps.Page.Convert(text("[hello]|[hello]|[siteid]"), w)
		parts := strings.Split(hello.String(), "|")
		if err != nil || len(parts) != 3 || parts[0] != parts[1] || parts[2] != "1000" || !containsGreeting(parts[0]) {
			t.Fatal("real clock/config/model Hello chain failed or duplicate token was evaluated twice", ver, hello, err)
		}
		// Guest WML inputs remain controlled. Actual site/CSS/provider/renderer
		// execution does not establish real HTTP permissions or administrator access.
		vs, err := steps.Page.Convert(text("[vs]|[vs]"), w)
		links := strings.Split(vs.String(), "|")
		if err != nil || len(links) != 2 || links[0] != links[1] || w.ShowLink.String() != "1" ||
			!strings.Contains(links[0], "wapstyle/skin.aspx?siteid=1000") || strings.Contains(links[0], "admin/loginwap.aspx") {
			t.Fatal("real rendering assembly lost GetVS replacement/mutation or changed the controlled guest link branch", ver, vs, err)
		}
		allCount, err := steps.Page.Convert(text("[valltotal]|[valltotal]"), w)
		if err != nil || allCount.String() != wantAllCount+"|"+wantAllCount {
			t.Fatal("real saved connection SUM/boxed ToString/renderer differs from original source", ver, err)
		}
		if len(wantCounts) != 0 {
			w.SiteUsername = model.(*auth.WAPUserModel).Username
			if w.SiteUsername.String() != "wap" {
				t.Fatal("GetCount source smoke requires the same site username baseline")
			}
			wanted := make([]string, 0, 5)
			for _, kind := range []string{"vtoday", "vyestaday", "vtotal", "vmonth", "vweek"} {
				value, exists := wantCounts[kind]
				if !exists {
					t.Fatal("missing original Count smoke token", kind)
				}
				wanted = append(wanted, value.String())
			}
			count, err := steps.Page.Convert(text("[vtoday]|[vyestaday]|[vtotal]|[vmonth]|[vweek]"), w)
			if err != nil || count.String() != strings.Join(wanted, "|") {
				t.Fatal("real configured site/provider/GetCount/renderer differs from original source", ver, err)
			}
			check, err := steps.Body.CheckSite(model, text("127.0.0.1|smoke-agent"), text("1000"))
			if err != nil || check == nil || len(check) != 0 {
				t.Fatal("real complete site did not reach original claimed-owner exemption", ver, err)
			}
		}
		down, err := steps.Page.Down(w)
		if err != nil || !strings.Contains(down.String(), "1000") || !strings.Contains(down.String(), "</html>") || !containsGreeting(down.String()) {
			t.Fatal("real inputs did not reach Down/ToWML", ver, err)
		}
		t.Run("ShowTipHTTP-"+ver, func(t *testing.T) {
			s := auth.NewWAPHomepageState()
			s.Site, s.Ver, s.Lang, s.SiteID, s.ClassID = model, text(ver), text("0"), text("1000"), text("0")
			s.HTTPStart, s.SID, s.SID1, s.SID2 = text("http://site.test/"), text("input-smoke"), text("input-smoke"), text("")
			s.GlobalTop, s.GlobalDown = flow.WAPStatics.PageTop, flow.WAPStatics.PageDown
			s.CSS = &auth.WAPCSSBuffer{Text: css}
			w := s.WML
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodGet, "http://site.test/wapindex.aspx?siteid=1000&sid=input-smoke", nil)
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			p := flow.bindHomepageRequest(steps, s, h, nil)
			if h.committed || h.encoding != "" {
				t.Fatal("actual message binding performed eager HTTP I/O")
			}
			if err := p.Body.ShowTip(text(" [b][siteid][/b]|[userid]|[domain]"), text("wapindex.aspx?siteid=1000")); !errors.Is(err, ErrWAPHomepageResponseEnded) {
				t.Fatal("actual config/model/styles/template/render/HTTP message chain", err)
			}
			if !h.ended || !c.IsAborted() || s.WML != w || len(h.buffer) != 0 || recorder.Code != 200 || !strings.Contains(recorder.Body.String(), " <b>1000</b>|0|site.test") || !strings.Contains(recorder.Body.String(), "</html>") {
				t.Fatal("actual ShowTip lost shared WML, transformed body or terminal output", recorder.Body.String())
			}
		})
	}
	if nonempty == 0 || counts() != before {
		t.Fatal("input smoke lacked CSS data or changed source tables")
	}
	t.Logf("real config/provider/full site and both CSS helpers -> Top/ToWML/Down including live-clock Hello, controlled guest GetVS, actual SUM/boxed AllCount and duplicate-token replacement, plus ShowTip/base template/HTTP End WAP+WEB, %d nonempty styles, five table counts unchanged; current-input smoke only, no original HTTP/permission proof", nonempty)
}
