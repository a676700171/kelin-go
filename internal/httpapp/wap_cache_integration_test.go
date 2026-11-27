package httpapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestMySQLWAPCacheHomepageNullScope(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires the managed development MySQL and private runtime culture resource")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed development MySQL", err)
	}
	resource := cfg.Legacy.CultureResource
	if resource == "" {
		t.Fatal("actual CLR culture resource is missing")
	}
	if !filepath.IsAbs(resource) {
		resource = filepath.Join(filepath.Dir(path), resource)
	}
	engine, err := clrculture.LoadFile(resource)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM class").Scan(&count); err != nil || count != 0 {
		t.Fatal("original empty-scope precondition changed; do not seed/alter evidence", err)
	}
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal(err)
	}
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntime(users, time.Now)
	runtime := NewWAPCacheRuntime(settings, bll, time.Now, engine)
	flow := LegacyFlow{WAPSettings: settings, WAPBLL: bll, WAPCache: runtime, Users: users, Culture: engine}
	ctx := context.Background()
	text := legacy.TextFromString
	instance, err := settings.GetAppString(text("InstanceName"))
	if err != nil {
		t.Fatal(err)
	}
	memberBLL, err := bll.NewUserBLL(instance)
	if err != nil {
		t.Fatal(err)
	}
	site, err := memberBLL.GetSiteInfo(ctx, text("1000"))
	if err != nil || site == nil {
		t.Fatal("real original site model is unavailable", err)
	}
	stop := errors.New("bounded exit after shared child cache stage")
	web := auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return nil, stop }}
	queries := 0
	request := func() {
		p := flow.homepageSteps(ctx, auth.WAPHomepageSteps{}, web)
		// LoadWAPHomepage assigns these same accessors after base Load. This
		// read-only test starts at Page_Load, not at an invented HTTP entry.
		p.Page.Model = p.Body.User
		child := p.Page.Children
		p.Page.Children = func(site, column int64) (*auth.WAPClassList, error) { queries++; return child(site, column) }
		s := auth.NewWAPHomepageState()
		s.SiteID, s.ClassID, s.Ver, s.Site = text("1000"), text("0"), text("3"), site
		if err := auth.LoadWAPLiveIndex(s, p.Page); !errors.Is(err, stop) || s.Children != nil {
			t.Fatal("actual null child query/cache stage differs", err)
		}
	}
	if runtime.Classes.Load() != nil {
		t.Fatal("assembly/real user BLL initialized WapTool eagerly")
	}
	request()
	if queries != 1 || runtime.Classes.Load().Count() != 0 {
		t.Fatal("deployed disabled cache acquired entries")
	}
	if err := runtime.Fields().SetText("enabled", text("1")); err != nil {
		t.Fatal(err)
	}
	request()
	request()
	owner := runtime.Classes.Load()
	value, found, err := owner.TryGet(text("10000"))
	if err != nil || !found || value != nil || owner.Count() != 1 || queries != 3 {
		t.Fatal("original null List must be stored but remain a miss on the next request", err)
	}
	if err := runtime.ClearText(auth.SIDCacheClass, text("1000")); err != nil || owner.Count() != 0 {
		t.Fatal("actual culture clear did not remove original site substring", err)
	}
	request()
	if queries != 4 || runtime.Classes.Load() != owner || owner.Count() != 1 {
		t.Fatal("clearing replaced the Dictionary or suppressed the next query")
	}
	if err := runtime.Clear(auth.SIDCacheClass, "0"); err != nil {
		t.Fatal(err)
	}
	request()
	if queries != 5 || owner.Count() != 1 {
		t.Fatal("clear-all failed to requery actual null scope")
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM class").Scan(&count); err != nil || count != 0 {
		t.Fatal("read-only test changed the stored scope", err)
	}
	t.Log("1 real empty site scope, 5 actual child queries through HTTP assembly, same cache owner, null requery/duplicate Add/culture clear/clear-all preserved; no business writes or nonempty stored-menu proof")
}
