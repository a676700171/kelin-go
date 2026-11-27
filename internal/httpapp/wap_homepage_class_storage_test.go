package httpapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Actual inputs and named DAL are exercised read-only. This is not an IIS
// lifecycle, authenticated homepage, or a substitute for original row drift.
func TestMySQLWAPHomepageClassReadOnly(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires explicit managed MySQL configuration")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed development MySQL", err)
	}
	resource := cfg.Legacy.CultureResource
	if resource == "" {
		t.Fatal("actual culture resource is absent")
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
	now := func() time.Time { return time.Now().In(legacy.Shanghai()) }
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntime(users, now)
	f := LegacyFlow{Users: users, WAPBLL: bll, WAPCache: NewWAPCacheRuntime(settings, bll, now, culture),
		WAPSettings: settings, Culture: culture, Now: now}
	ctx := context.Background()
	counts := func() [3]int64 {
		var result [3]int64
		for n, table := range []string{"class", "systype", "user"} {
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&result[n]); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	before := counts()
	text := legacy.TextFromString
	steps := f.homepageSteps(ctx, auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	pageBLL, err := steps.Bootstrap.NewBLL(text("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	site, err := steps.Defaults.LookupSite(pageBLL, text("1000"))
	if err != nil || site == nil {
		t.Fatal("actual site is unavailable; no substitute was created", err)
	}
	s := auth.NewWAPHomepageState()
	s.SiteID, s.ClassID, s.Site, s.BLL = text("1000"), text("0"), site, pageBLL
	class := steps.Class
	class.Site = steps.Body.User
	if err := auth.LoadWAPClass(s, class); err != nil || s.Class == nil || s.Class.ClassID != 0 {
		t.Fatal("actual full site did not reach original root class branch", err)
	}
	for _, field := range []struct {
		name string
		got  legacy.Text
	}{
		{"sitename", s.Class.Name}, {"siteposition", s.Class.Position}, {"siteimg", s.Class.SiteImg},
		{"siteuptip", s.Class.Introduce}, {"sitedowntip", s.Class.DownTip}, {"siterowremark", s.Class.RowRemark},
	} {
		want, err := steps.Body.User.UserText(site, field.name)
		if err != nil || !reflect.DeepEqual(field.got, want) {
			t.Fatal("live root class differs from actual site field", field.name, err)
		}
	}
	if err := f.bindHomepageClassCount(ctx, steps, s).Completion.Tail.ClassCount(); err != nil {
		t.Fatal("original zero-model count required a write or transport", err)
	}
	var missing int64
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(classid),0) FROM `class`").Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing == 9223372036854775807 {
		t.Fatal("no bounded missing ID can be selected")
	}
	missing++
	var zeroRows int64
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid WHERE c.userid=? AND c.classid=0", int64(1000)).Scan(&zeroRows); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"00", "+0", "-0", strconv.FormatInt(missing, 10)} {
		s.ClassID = text(column)
		wantMissing := column == strconv.FormatInt(missing, 10) || zeroRows == 0
		if model, err := class.Lookup(s.SiteID, s.ClassID); err != nil || (model == nil) != wantMissing {
			t.Fatal("class alias lookup disagrees with actual joined-row existence", column, err)
		}
	}
	stop := errors.New("bounded missing-class ShowTip")
	s.ClassID = text(strconv.FormatInt(missing, 10))
	class.Request = func() (*auth.WAPLoadInputRequest, error) {
		return &auth.WAPLoadInputRequest{ServerVariables: func() (*auth.WAPLoadInputVariables, error) {
			return &auth.WAPLoadInputVariables{Get: func(legacy.Text) (legacy.Text, error) { return text("/wapindex.aspx"), nil }}, nil
		}}, nil
	}
	class.ShowTip = func(legacy.Text, legacy.Text) error { return stop }
	if err := auth.LoadWAPClass(s, class); !errors.Is(err, stop) || s.Class != nil {
		t.Fatal("actual missing query did not preserve terminal tip and null model", err)
	}
	rows, err := db.QueryContext(ctx, "SELECT c.userid,c.classid FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid ORDER BY c.userid,c.classid LIMIT 32")
	if err != nil {
		t.Fatal(err)
	}
	var pairs [][2]int64
	for rows.Next() {
		var pair [2]int64
		if err := rows.Scan(&pair[0], &pair[1]); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		pairs = append(pairs, pair)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range pairs {
		s.SiteID, s.ClassID = text(strconv.FormatInt(pair[0], 10)), text(strconv.FormatInt(pair[1], 10))
		if err := auth.LoadWAPClass(s, class); err != nil || s.Class == nil || s.Class.ClassID != pair[1] || s.Class.UserID != pair[0] {
			t.Fatal("actual joined class did not reach complete live assignment", pair, err)
		}
	}
	if counts() != before {
		t.Fatal("read-only class acceptance changed recovered data")
	}
	t.Logf("actual full site/root ClassCount, named class_DAL missing/alias paths and %d existing joined rows verified read-only", len(pairs))
	if len(pairs) == 0 {
		t.Log("existing-class acceptance remains unproven: no joined rows exist; no fixture row inserted")
	}
}
