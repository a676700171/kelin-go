package httpapp

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPNavigationCallbackRootDoesNotReadStaticOwner(t *testing.T) {
	for _, column := range []string{"", "0"} {
		got, err := (LegacyFlow{}).wapNavigation(context.Background(), &auth.WAPWMLContext{ClassID: legacy.TextFromString(column)})
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal("root read unreachable cache/provider", column, err)
		}
	}
}

func TestWAPNavigationCallbackUsesCurrentInstanceAndSavedDAL(t *testing.T) {
	f := runtimeWAPRender(t)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := repository.Users{DB: db, Timeout: time.Second}
	instances := []string{}
	f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		instances = append(instances, instance.String())
		if len(instances) == 1 {
			if err := f.WAPCache.SetInstanceName(legacy.TextFromString("second-owner")); err != nil {
				t.Fatal(err)
			}
		}
		return &repository.WAPBLLConnection{Users: users, Identity: instance}, nil
	}}
	if err := f.WAPCache.SetInstanceName(legacy.TextFromString("first-owner")); err != nil {
		t.Fatal(err)
	}
	columns := make([]string, 29)
	for n := range columns {
		columns[n] = "column" + strconv.Itoa(n)
	}
	rows := sqlmock.NewRows(columns).AddRow(int64(100), int64(101), int64(1000), "current", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "kind", "P", int64(0))
	mock.ExpectQuery("SELECT ").WithArgs(int64(1000), int64(100)).WillReturnRows(rows)
	mock.ExpectQuery("SELECT ").WithArgs(int64(1000), int64(101)).WillReturnRows(sqlmock.NewRows(columns))
	text := legacy.TextFromString
	w := &auth.WAPWMLContext{Ver: text("2"), ClassID: text("100"), SiteID: text("1000"), HTTPStart: text("/"), SID: text("token"), Lang: text("2")}
	got, err := f.wapNavigation(context.Background(), w)
	if err != nil || !reflect.DeepEqual(instances, []string{"first-owner", "second-owner"}) || !strings.Contains(got.String(), "classid=100&amp;sid=token&amp;path=P\">current</a>&gt;&gt;local") {
		t.Fatal("actual callback lost named constructor/ancestor flow", got, err, instances)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// Never inserts a class. Empty recovered class data proves only the missing
// model path; existing chains are tested only when they actually exist.
func TestMySQLWAPNavigationReadOnly(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires explicit managed MySQL config")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not managed development MySQL", err)
	}
	resource := cfg.Legacy.CultureResource
	if resource == "" {
		t.Fatal("actual configured culture resource missing")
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
	f := LegacyFlow{Users: users, WAPBLL: bll, WAPSettings: settings, Culture: culture, Now: time.Now}
	f.WAPCache = NewWAPCacheRuntime(settings, bll, time.Now, culture)
	ctx := context.Background()
	counts := func() [2]int64 {
		var result [2]int64
		for n, table := range []string{"class", "systype"} {
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&result[n]); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	before := counts()
	var missing int64
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(classid),0) FROM `class`").Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing == 9223372036854775807 {
		t.Fatal("cannot select proven missing class ID without scanning broader domain")
	}
	missing++
	text := legacy.TextFromString
	w := &auth.WAPWMLContext{Ver: text("2"), ClassID: text(strconv.FormatInt(missing, 10)), SiteID: text("1000"), HTTPStart: text("/"), SID: text("readonly"), Lang: text("2")}
	got, err := f.wapNavigation(ctx, w)
	if err != nil || got.String() != "<a href=\"/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=readonly\">Index</a><br/>" {
		t.Fatal("real absent-model navigation differs", got, err)
	}
	rows, err := db.QueryContext(ctx, "SELECT c.userid,c.classid FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid ORDER BY c.userid,c.classid LIMIT 32")
	if err != nil {
		t.Fatal(err)
	}
	pairs := [][2]int64{}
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
	ancestors := 0
	for _, pair := range pairs {
		w.SiteID, w.ClassID = text(strconv.FormatInt(pair[0], 10)), text(strconv.FormatInt(pair[1], 10))
		model, err := bll.WAPNavigationClassInfo(ctx, f.WAPCache.InstanceName, w.SiteID, w.ClassID)
		if err != nil || model == nil {
			t.Fatal("joined live class missing full model", pair, err)
		}
		got, err := f.wapNavigation(ctx, w)
		if err != nil || !strings.Contains(got.String(), "classid="+strconv.FormatInt(model.ClassID, 10)+"&amp;sid=readonly&amp;path="+model.TypePath.String()+"\">"+model.Name.String()+"</a>&gt;&gt;local") {
			t.Fatal("real existing class navigation differs", pair, err)
		}
		parent := model
		for level := 0; level < 4; level++ {
			parent, err = bll.WAPNavigationClassInfo(ctx, f.WAPCache.InstanceName, w.SiteID, text(strconv.FormatInt(parent.ParentID, 10)))
			if err != nil {
				t.Fatal(err)
			}
			if parent == nil {
				break
			}
			ancestors++
			if !strings.Contains(got.String(), "classid="+strconv.FormatInt(parent.ClassID, 10)+"&amp;sid=readonly&amp;path="+model.TypePath.String()+"\">"+parent.Name.String()+"</a>") {
				t.Fatal("real ancestor links lost current typePath", pair)
			}
		}
	}
	if counts() != before {
		t.Fatal("read-only navigation changed class/source data")
	}
	t.Logf("real named provider/GetModel/navigation: missing ID %d; existing classes=%d ancestor links=%d; class/systype counts unchanged. No fixture insertion or original HTTP claim.", missing, len(pairs), ancestors)
	if len(pairs) == 0 {
		t.Log("existing/ancestor acceptance remains unproven: recovered class table currently has no usable rows; no rows fabricated")
	}
}
