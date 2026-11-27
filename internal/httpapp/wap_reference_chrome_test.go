package httpapp

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func referenceChromeHTTPFlow(t *testing.T) LegacyFlow {
	t.Helper()
	f := runtimeWAPRender(t)
	f.WAPReferenceChrome = &wapReferenceChromeStaticOwner{}
	f.WAPApplication = &auth.WAPApplicationState{}
	if err := f.WAPApplication.Set(legacy.TextFromString("PM1000"), []*auth.WAPReferencePageModel{}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestWAPReferenceChromeBindingKeepsAccountStepsAndSiteIdentity(t *testing.T) {
	x := legacy.TextFromString
	f := referenceChromeHTTPFlow(t)
	s := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: x("1000")}}
	user := auth.NewWAPUserModel()
	user.Sex, user.Age, user.SiteName, user.Version = 1, 1, x("Site"), x(strings.Repeat("|", 58))
	w := &auth.WAPWMLContext{Site: user, Class: &auth.WAPClassModel{Name: x("Board")}, SiteID: x("1000"), Ver: x("2"), GlobalTop: x("header"), GlobalDown: x("footer"), CSS: x(""), URL: x("bbs/view.aspx"), HTTPStart: x("/"), ClassID: x("873")}
	s.WML = w
	before := *user
	oldCalls := 0
	base := auth.WAPHomepageSteps{}
	base.Page.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { oldCalls++; return x("old top"), nil }
	base.Page.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { oldCalls++; return x("old down"), nil }
	base.Page.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { oldCalls++; return v, nil }
	p := f.bindReferenceBookChrome(context.Background(), s, base)
	if oldCalls != 0 || f.WAPReferenceChrome.admin.Load() != nil {
		t.Fatal("eager bind")
	}
	top, err := p.Page.Top(x("Title"), w)
	if err != nil || !strings.Contains(top.String(), "<!DOCTYPE html><html>") || !strings.Contains(top.String(), "<title>Title_Board_Site</title>") || !strings.Contains(top.String(), `<meta name="keywords" content=""`) {
		t.Fatal(top.String(), err)
	}
	down, err := p.Page.Down(w)
	if err != nil || !strings.HasSuffix(down.String(), "\n</body>\n</html>") || oldCalls != 0 {
		t.Fatal(down, err, oldCalls)
	}
	if !reflect.DeepEqual(before, *user) || w.Site != user || s.WML != w {
		t.Fatal("model/context mutated")
	}
	if _, err := p.Page.Top(x("bad"), &auth.WAPWMLContext{}); !errors.Is(err, auth.ErrWAPReferenceChromePending) {
		t.Fatal(err)
	}
	if got, err := base.Page.Top(nil, w); err != nil || got.String() != "old top" || oldCalls != 1 {
		t.Fatal("old account steps replaced", got, err)
	}
}

func TestWAPReferenceChromeBindingRealNavigationAndConfiguration(t *testing.T) {
	x := legacy.TextFromString
	f := referenceChromeHTTPFlow(t)
	admin, rewrite := "private-admin", "1"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_Admin_Path": &admin, "ISAPI_Rewrite3_Open": &rewrite})
	if err != nil {
		t.Fatal(err)
	}
	f.WAPSettings = settings
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := repository.Users{DB: db, Timeout: time.Second}
	resolves := 0
	f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if instance.String() != "kelinkWAP_Check" {
			t.Fatal(instance)
		}
		return &repository.WAPBLLConnection{Users: users}, nil
	}}
	current := &wapNavigationRenderModel{ClassID: "873", Parent: "0", Name: x("Board"), Path: x("bbs")}
	mock.ExpectQuery("^SELECT .* FROM .* WHERE a.userid=\\? AND a.classid=\\? LIMIT 1$").WithArgs(int64(1000), int64(873)).WillReturnRows(navigationProductionRows(t, current, 1000))
	mock.ExpectQuery("^SELECT .* FROM .* WHERE a.userid=\\? AND a.classid=\\? LIMIT 1$").WithArgs(int64(1000), int64(0)).WillReturnRows(navigationProductionRows(t, nil, 1000))
	w := &auth.WAPWMLContext{Site: auth.NewWAPUserModel(), Class: &auth.WAPClassModel{}, Ver: x("2"), SiteID: x("1000"), ClassID: x("873"), HTTPStart: x("/"), Lang: x("0"), GlobalTop: x("[nv]"), GlobalDown: x(""), CSS: x(""), URL: x("bbs/view.aspx"), SID: x("SECRET")}
	s := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: x("1000")}, WML: w}
	p := f.bindReferenceBookChrome(context.Background(), s, auth.WAPHomepageSteps{})
	got, err := p.Page.Top(x("Title"), w)
	if err != nil || !strings.Contains(got.String(), "class='breadcrumb'") || !strings.Contains(got.String(), "/wapindex-1000-873.html") || strings.Contains(got.String(), "SECRET") || resolves != 2 {
		t.Fatal(got.String(), err, resolves)
	}
	if f.WAPReferenceChrome.admin.Load() == nil || f.WAPReferenceChrome.admin.Load().String() != "private-admin" {
		t.Fatal("configured admin lost")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceChromePageModeCacheAndPending(t *testing.T) {
	x := legacy.TextFromString
	f := referenceChromeHTTPFlow(t)
	ctx := context.Background()
	for _, value := range []any{[]*auth.WAPReferencePageModel{{Part: x("1")}}, "wrong"} {
		if err := f.WAPApplication.Set(x("PM1000"), value); err != nil {
			t.Fatal(err)
		}
		if err := f.referenceDefaultPageMode(ctx, x("1000")); !errors.Is(err, auth.ErrWAPReferenceChromePending) {
			t.Fatal(value, err)
		}
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		return &repository.WAPBLLConnection{CommandDB: db}, nil
	}}
	if err := f.WAPApplication.Set(x("PM1000"), nil); err != nil {
		t.Fatal(err)
	}
	query := "SELECT * FROM `wap_pagemodel` WHERE `siteid`=? AND `ishidden`=1 AND `issystem`=0 ORDER BY `rank` ASC"
	for n := 0; n < 2; n++ {
		mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"id"})).RowsWillBeClosed()
		if err := f.referenceDefaultPageMode(ctx, x("1000")); err != nil {
			t.Fatal(err)
		}
		v, found, err := f.WAPApplication.Get(x("PM1000"))
		if err != nil || !found || v != nil {
			t.Fatal("nil list was boxed", v, found, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := f.WAPApplication.Set(x("PM1000"), []*auth.WAPReferencePageModel{}); err != nil {
		t.Fatal(err)
	}
	f.WAPBLL = nil
	if err := f.referenceDefaultPageMode(ctx, x("1000")); err != nil {
		t.Fatal("empty cached list queried", err)
	}
}

func TestWAPReferenceChromeStaticLifetimeAndFailure(t *testing.T) {
	x := legacy.TextFromString
	f := referenceChromeHTTPFlow(t)
	empty, one := "", "1"
	f.WAPSettings, _ = legacy.NewAppSettings(map[string]*string{"KL_Admin_Path": &empty, "ISAPI_Rewrite3_Open": &one})
	if _, err := f.referenceNavigation(context.Background(), &auth.WAPWMLContext{Ver: x("2"), ClassID: x("0")}); err != nil {
		t.Fatal(err)
	}
	if f.WAPReferenceChrome.admin.Load().String() != "admin" {
		t.Fatal("empty default not persisted")
	}
	f.WAPSettings = nil
	if err := f.WAPReferenceChrome.ensure(f); err != nil || f.WAPReferenceChrome.rewrite.Load().String() != "1" {
		t.Fatal("static was reinitialized", err)
	}
	o := &wapReferenceChromeStaticOwner{}
	if err := o.ensure(f); !errors.Is(err, auth.ErrWAPReferenceChromePending) {
		t.Fatal(err)
	}
	f.WAPSettings, _ = legacy.NewAppSettings(map[string]*string{})
	if err := o.ensure(f); !errors.Is(err, auth.ErrWAPReferenceChromePending) {
		t.Fatal("failed static was retried", err)
	}
}
