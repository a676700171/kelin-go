package httpapp

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPHomepageCultureHTTPAssemblyIsLazy(t *testing.T) {
	text := legacy.TextFromString
	called, charges, writes, ends := 0, 0, 0, 0
	staleIndex := func(legacy.Text, legacy.Text) (int, error) { t.Fatal("stale fixture culture survived"); return 0, nil }
	stalePrefix := func(legacy.Text, legacy.Text) (bool, error) {
		t.Fatal("stale ordinal culture survived")
		return false, nil
	}
	steps := auth.WAPHomepageSteps{
		Bootstrap: auth.WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) { called++; return text("closed"), nil }},
		Input:     auth.WAPLoadInputSteps{Source: auth.WAPLoadSourceSteps{IndexOf: staleIndex}},
		Body: auth.WAPLoadBodySteps{StartsWith: stalePrefix, Response: func() (*auth.WAPPageResponse, error) {
			return &auth.WAPPageResponse{Set: func(auth.WAPResponseProperty) error { return nil },
				Write: func(v legacy.Text) error { writes++; return nil }, End: func() error { ends++; return nil }}, nil
		}},
		Class:      auth.WAPLoadClassSteps{IndexOf: staleIndex},
		Completion: auth.WAPLoadCompletionSteps{Tail: auth.WAPLoadTailSteps{IndexOf: staleIndex, StartsWith: stalePrefix}},
		Page:       auth.WAPLiveIndexSteps{StartsWith: stalePrefix, Charge: func(legacy.Text, legacy.Text, legacy.Text) error { charges++; return nil }},
	}
	web := auth.WAPLiveIndexWebSteps{Template: auth.WAPWebTemplateSteps{IndexOf: staleIndex}}
	cache := &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) {
		t.Fatal("closed Load initialized WapTool cache")
		return nil, nil
	}}
	bound := (LegacyFlow{WAPCache: cache, TickCount: func() (int32, error) { t.Fatal("closed Load read TickCount before original state170"); return 0, nil }}).homepageSteps(context.Background(), steps, web)
	if called != 0 || bound.Page.Children == nil || bound.Page.WebTemplate == nil || bound.Page.WebTemplate.Template.Lookup == nil || bound.Page.WebTemplate.Template.CSS == nil {
		t.Fatal("assembly executed callbacks or omitted existing MySQL dependencies")
	}
	if bound.Input.Source.IndexOf != nil || bound.Body.StartsWith != nil || bound.Class.IndexOf != nil || bound.Completion.Tail.IndexOf != nil || bound.Completion.Tail.StartsWith != nil || bound.Page.StartsWith != nil || bound.Page.WebTemplate.Template.IndexOf != nil {
		t.Fatal("HTTP assembly invented runtime culture without a resource")
	}
	if err := bound.Page.Charge(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := bound.Page.WebTemplate.Charge(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if charges != 2 || bound.Body.User.UserText == nil || bound.Body.User.LookupUser != nil || bound.Body.User.GetLang != nil || bound.Completion.Tail.CheckView != nil || bound.Page.Convert == nil || bound.Page.Top == nil || bound.Page.Down == nil || bound.Page.Visit != nil {
		t.Fatal("assembly bypassed missing permissions/output or collapsed separate charges")
	}
	// Missing culture/DAL/deployment must not suppress the earlier close-page
	// branch. Its successful End still must not enter the derived Page_Load.
	if err := bound.Load(&auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{}}); err != nil || called != 2 || writes != 1 || ends != 1 || charges != 2 {
		t.Fatal("assembly prechecked unreachable dependencies or continued after closed Load", err)
	}
	model := auth.NewWAPUserModel()
	if err := bound.Body.User.SetText(model, "nickname", text("shared&name")); err != nil {
		t.Fatal(err)
	}
	value, err := bound.Defaults.Model.UserText(model, "nickname")
	if err != nil || value.String() != "shared\uff06name" || &value[0] != &model.Nickname[0] {
		t.Fatal("HTTP assembly did not bind the same complete model", err)
	}
}

func TestWAPCSSHomepageAssemblySeparatesHelpersAndProviders(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	raw := map[string]*string{}
	for key, value := range map[string]string{"InstanceName": "kelinkWAP_Check", "KL_OpenCache": "0", "KL_OpenCacheTime": "1", "KL_Kill_None": "0", "KL_OrderByNew": "100"} {
		raw[key] = &value
	}
	settings, err := legacy.NewAppSettings(raw)
	if err != nil {
		t.Fatal(err)
	}
	users := repository.Users{DB: db, Timeout: time.Second}
	bll := repository.NewWAPBLLRuntime(users, time.Now)
	provider := bll.Resolve
	resolutions, clocks := 0, 0
	bll.Resolve = func(name legacy.Text) (*repository.WAPBLLConnection, error) { resolutions++; return provider(name) }
	owner := NewWAPCacheRuntime(settings, bll, func() time.Time { clocks++; return time.Now() }, nil)
	flow := LegacyFlow{WAPSettings: settings, WAPBLL: bll, WAPCache: owner, Users: users}
	stale := func(legacy.Text, legacy.Text) (legacy.Text, error) {
		t.Fatal("bare CSS callback survived original helper assembly")
		return nil, nil
	}
	steps := flow.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{Template: auth.WAPWebTemplateSteps{CSS: stale}})
	if resolutions != 0 || clocks != 0 || steps.Body.LookupCSS == nil {
		t.Fatal("CSS assembly eagerly resolved providers or omitted WAP helper")
	}
	text := legacy.TextFromString
	mock.ExpectQuery("SELECT style FROM wap2_style WHERE siteid=? AND style_type=1 AND issystem<>1 LIMIT 1").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"style"}).AddRow("user:[width]"))
	user, err := steps.Body.LookupCSS(text("1000"), text(" 0\t"))
	if err != nil || user == nil || user.Text.String() != "user:[width]" || resolutions != 2 || clocks != 2 {
		t.Fatal("WAP/user CSS did not execute its own helper/DAL/default query", err)
	}
	mock.ExpectQuery("SELECT style FROM wap3_style WHERE siteid=? AND id=? LIMIT 1").WithArgs(int64(1000), int64(10)).WillReturnRows(sqlmock.NewRows([]string{"style"}).AddRow("web:independent"))
	web, err := steps.Page.WebTemplate.Template.CSS(text("1000"), text(" +010 "))
	if err != nil || web.String() != "web:independent" || user.Text.String() != "user:[width]" || resolutions != 3 || clocks != 2 {
		t.Fatal("WEB CSS did not use independent helper/DAL/ID query and shared cctor", err)
	}
	if err := owner.SetInstanceName(nil); err != nil {
		t.Fatal(err)
	}
	_, err = steps.Body.LookupCSS(text("1000"), nil)
	if !errors.Is(err, auth.ErrWAPBootstrapPending) || errors.Is(err, legacy.ErrCLRNullString) || resolutions != 4 || clocks != 2 {
		t.Fatal("CSS helper reloaded static config or trimmed null before its provider constructor", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPCacheHomepageHTTPAssemblySharesAndInvalidates(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	raw := map[string]*string{}
	for key, value := range map[string]string{"InstanceName": "kelinkWAP_Check", "KL_OpenCache": "0", "KL_OpenCacheTime": "1", "KL_Kill_None": "0", "KL_OrderByNew": "100"} {
		raw[key] = &value
	}
	settings, err := legacy.NewAppSettings(raw)
	if err != nil {
		t.Fatal(err)
	}
	users := repository.Users{DB: db, Timeout: time.Second}
	bll := repository.NewWAPBLLRuntime(users, time.Now)
	provider := bll.Resolve
	resolutions, clocks := 0, 0
	bll.Resolve = func(name legacy.Text) (*repository.WAPBLLConnection, error) { resolutions++; return provider(name) }
	runtime := NewWAPCacheRuntime(settings, bll, func() time.Time { clocks++; return time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai()) }, nil)
	flow := LegacyFlow{WAPSettings: settings, WAPBLL: bll, WAPCache: runtime, Users: users}
	stop := errors.New("bounded stop at ShowWEB_index after child cache stage")
	web := auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return nil, stop }}
	assemble := func() auth.WAPHomepageSteps {
		return flow.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, web)
	}
	if p := assemble(); resolutions != 0 || clocks != 0 || runtime.Classes.Load() != nil || p.Page.Cache == nil {
		t.Fatal("HTTP assembly initialized or omitted cache")
	}
	expectQuery := func() {
		mock.ExpectQuery("SELECT a.classid").WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "typeid", "siterowremark", "ishidden", "smallimg", "rank", "typename", "typepath"}).AddRow(8, "observed", 4, "", 0, "", 1, "bbs", "bbs/index.aspx"))
	}
	request := func() *auth.WAPClassList {
		s := auth.NewWAPHomepageState()
		s.SiteID, s.ClassID, s.Ver = legacy.TextFromString("1000"), legacy.TextFromString("7"), legacy.TextFromString("3")
		if err := auth.LoadWAPLiveIndex(s, assemble().Page); !errors.Is(err, stop) {
			t.Fatal("did not reach bounded cache-stage exit", err)
		}
		if s.Children == nil || len(s.Children.Rows) != 1 {
			t.Fatal("real mapper returned wrong List")
		}
		return s.Children
	}
	// The deployed setting is off: two requests must issue two queries.
	expectQuery()
	first := request()
	expectQuery()
	second := request()
	if first == second || runtime.Classes.Load().Count() != 0 || resolutions != 1 || clocks != 2 {
		t.Fatal("disabled cache was populated, copied or reinitialized")
	}
	if err := runtime.Fields().SetText("enabled", legacy.TextFromString("1")); err != nil {
		t.Fatal(err)
	}
	expectQuery()
	cached := request()
	if request() != cached || runtime.Classes.Load().Count() != 1 {
		t.Fatal("freshly assembled request did not hit shared owner")
	}
	if err := runtime.Clear(auth.SIDCacheClass, "0"); err != nil {
		t.Fatal(err)
	}
	expectQuery()
	refreshed := request()
	if refreshed == cached || request() != refreshed || resolutions != 1 || clocks != 2 {
		t.Fatal("clear failed to invalidate query result or reran cctor")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPRuntimeCultureHTTPAssembly(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private runtime culture resource")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p := (LegacyFlow{Culture: engine}).homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	source, needle := legacy.TextFromString("\u00adhttp://site.test/"), legacy.TextFromString("http://")
	for _, index := range []auth.WAPCultureIndexOf{p.Input.Source.IndexOf, p.Class.IndexOf, p.Completion.Tail.IndexOf, p.Page.WebTemplate.Template.IndexOf} {
		if got, err := index(source, needle); err != nil || got != 1 {
			t.Fatal("HTTP assembler did not bind actual CLR IndexOf", got, err)
		}
	}
	for _, prefix := range []auth.WAPCultureStartsWith{p.Body.StartsWith, p.Completion.Tail.StartsWith, p.Page.StartsWith} {
		if got, err := prefix(source, needle); err != nil || !got {
			t.Fatal("HTTP assembler used ordinal or IndexOf==0 prefix", got, err)
		}
	}
}
