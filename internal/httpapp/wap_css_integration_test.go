package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestMySQLWAPCSSHelpersAgainstOriginalSource(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires managed development MySQL and private original CSS helper source evidence")
	}
	root := filepath.Dir(filepath.Dir(path))
	raw, err := os.ReadFile(filepath.Join(root, ".tools", "legacy-db", "css-helper-source-20261030.json"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "BAFEBB4E7446B0BA6DB35199F2A2FB93A0F2E2732B11FC4B4F4BDA0D28C33FB4" {
		t.Fatal("original CSS source evidence missing or changed", err)
	}
	var evidence struct {
		ClassHash string `json:"class_sha256"`
		WWWHash   string `json:"www_sha256"`
		UserHash  string `json:"user_data_sha256"`
		WebHash   string `json:"web_data_sha256"`
		Cases     []struct {
			Web               bool
			Site, CSS, Result legacy.Text
			Exception         *string
		}
	}
	if err := json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 261 || evidence.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || evidence.WWWHash != "8C5700A731FBE72B7C82BEFD566988D209CE93DC4C5D690964B2826727E409C9" || evidence.UserHash != "234BD62752A69C5BE8D720F1D389A9CE59CAF88F9ACA5F24063ECAFCE0C78C06" || evidence.WebHash != "F16AD614E257B289D752689BA87DE2DB7E069CAB0EAAE59FFA257AAB450E17E9" {
		t.Fatal("original CSS source evidence incomplete", err)
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed development MySQL", err)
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
	provider := bll.Resolve
	resolutions, clocks := 0, 0
	bll.Resolve = func(name legacy.Text) (*repository.WAPBLLConnection, error) { resolutions++; return provider(name) }
	owner := NewWAPCacheRuntime(settings, bll, func() time.Time { clocks++; return time.Now() }, nil)
	flow := LegacyFlow{WAPSettings: settings, WAPBLL: bll, WAPCache: owner, Users: users}
	ctx := context.Background()
	assemble := func() auth.WAPHomepageSteps {
		return flow.homepageSteps(ctx, auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	}
	steps := assemble()
	if resolutions != 0 || clocks != 0 {
		t.Fatal("HTTP assembly eagerly initialized CSS helper")
	}
	usersCount, webCount, nonempty, failures := 0, 0, 0, 0
	for i, c := range evidence.Cases {
		// Every call uses a freshly assembled page and the same process owner.
		steps = assemble()
		var got legacy.Text
		var err error
		if c.Web {
			webCount++
			got, err = steps.Page.WebTemplate.Template.CSS(c.Site, c.CSS)
		} else {
			usersCount++
			var buffer *auth.WAPCSSBuffer
			buffer, err = steps.Body.LookupCSS(c.Site, c.CSS)
			if buffer != nil {
				got = buffer.Text
			}
		}
		if c.Exception != nil {
			failures++
			if *c.Exception != "System.NullReferenceException" || !errors.Is(err, legacy.ErrCLRNullString) || got != nil {
				t.Fatal("original CSS null/exception differs", i, err)
			}
		} else if err != nil || !reflect.DeepEqual(got, c.Result) {
			t.Fatal("real MySQL CSS helper output differs from original helper/source", i, err)
		}
		if len(got) != 0 {
			nonempty++
		}
	}
	if usersCount != 244 || webCount != 17 || failures != 2 || nonempty == 0 || resolutions != 262 || clocks != 2 {
		t.Fatal("CSS helper source coverage, independent DAL construction or shared initialization differs", usersCount, webCount, failures, nonempty, resolutions, clocks)
	}
	// Drive the real WAP/user helper through response preparation. It must not
	// select the web table or mutate the next request's independent buffer.
	text := legacy.TextFromString
	first, err := steps.Body.LookupCSS(text("1000"), text("10"))
	if err != nil || first == nil || len(first.Text) == 0 {
		t.Fatal("original system CSS ID lookup was incorrectly filtered", err)
	}
	before := slices.Clone(first.Text)
	state := auth.NewWAPHomepageState()
	state.SiteID, state.CS, state.Ver, state.Width = text("1000"), text("10"), text("3"), text("0")
	prepare := auth.WAPResponsePrepare{LookupCSS: steps.Body.LookupCSS, Now: time.Now, Set: func(auth.WAPResponseProperty) error { return nil }}
	if err := prepare.Prepare(state); err != nil || state.CSS == nil || state.CSS == first || state.CSS.Text.String() != strings.ReplaceAll(before.String(), "[width]", "100%") || !slices.Equal(first.Text, before) {
		t.Fatal("real helper/response width replacement or buffer ownership differs", err)
	}
	for _, table := range []struct {
		name       string
		rows, next int
	}{{"wap2_style", 55, 209}, {"wap3_style", 2, 12}} {
		var rows, next int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + table.name).Scan(&rows); err != nil || rows != table.rows {
			t.Fatal("CSS source rows changed", table.name, err)
		}
		if _, err := db.Exec("SET SESSION information_schema_stats_expiry=0"); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow("SELECT AUTO_INCREMENT FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", table.name).Scan(&next); err != nil || next != table.next {
			t.Fatal("CSS identity changed", table.name, err)
		}
	}
	t.Logf("261 real original-source CSS helper states: 244 WAP/user, 17 WEB, %d nonempty, 2 null-CSS exceptions; actual HTTP assembly/providers/MySQL, independent response buffers, 55/2 rows and 209/12 identities unchanged. No full HTTP/rendering proof.", nonempty)
}
