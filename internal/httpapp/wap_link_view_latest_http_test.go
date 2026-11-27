package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const viewLatestHTTPReadSQL = "SELECT `id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`last_time`,`smalltype`,`MakerID` AS `makerid`,`HangBiaoShi`,`book_img`,`book_file`,`redirectURL` FROM `wap_link` WHERE `id`=? LIMIT 1"

func viewLatestHTTPContext() *WAPHomepageHTTP {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/link/book_view.html?id=73&buju2=1", nil)
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
}

func TestWAPLinkViewLatestHTTPBinderSelectsSavedTwentyColumnModel(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	x := legacy.TextFromString
	resolves := 0
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if name.String() != "saved" {
			t.Fatal("wrong saved connection", name)
		}
		return &repository.WAPBLLConnection{CommandDB: db, Identity: name}, nil
	}}}
	s := auth.NewWAPLinkViewState(x("saved"))
	p := f.bindLinkViewLatestPage(context.Background(), s, viewLatestHTTPContext(), auth.WAPHomepageSteps{})
	if resolves != 0 || p.GetLatestModel == nil {
		t.Fatal("binding eagerly resolved or omitted latest model")
	}
	owner, err := p.NewLink(x("saved"))
	if err != nil {
		t.Fatal(err)
	}
	ddl, err := os.ReadFile(filepath.Join("testdata", "link_view_latest_link_ddl.sql"))
	if err != nil {
		t.Fatal(err)
	}
	const guard = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),CURRENT_TIMESTAMP(6)"
	mock.ExpectQuery(regexp.QuoteMeta(guard)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "clock"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE", "2026-11-26 12:00:00.000000"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", strings.TrimRight(strings.ReplaceAll(string(ddl), "\r\n", "\n"), "\n")))
	columns := []string{"id", "userid", "book_classid", "book_title", "book_author", "book_pub", "book_content", "book_re", "book_click", "book_date", "book_good", "book_top", "ishidden", "last_time", "smalltype", "makerid", "HangBiaoShi", "book_img", "book_file", "redirectURL"}
	mock.ExpectQuery(regexp.QuoteMeta(viewLatestHTTPReadSQL)).WithArgs(int64(73)).WillReturnRows(sqlmock.NewRows(columns).AddRow(int64(73), int64(1000), int64(8), "title", "author", "https://site.test", "body", int64(0), int64(4), nil, int64(1), int64(2), int64(0), nil, int64(0), int64(9), int64(3), "logo.png", "one.png|two.png", "/link/book_list.html")).RowsWillBeClosed()
	book, err := p.GetLatestModel(owner, 73)
	if err != nil || book == nil {
		t.Fatal(book, err)
	}
	if resolves != 1 || book.Image.String() != "logo.png" || book.File.String() != "one.png|two.png" || book.RedirectURL.String() != "/link/book_list.html" {
		t.Fatal(book, resolves)
	}
	if _, err := p.GetLatestModel(&struct{}{}, 73); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPLinkViewLatestHTTPConfigUsesCapturedSlotAndClones(t *testing.T) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkViewState(x("saved"))
	s.ClassID, s.LatestBuju2 = x("8"), x("0")
	s.Class = &auth.WAPClassModel{SmallImg: x("1|||||||||||1")}
	f := LegacyFlow{}
	p := f.bindLinkViewLatestRender(context.Background(), s, viewLatestHTTPContext(), auth.WAPHomepageSteps{})
	config, err := p.LatestConfig(x("8"))
	if err != nil || !p.LatestHTML || config.Buju2.String() != "0" {
		t.Fatal(config, err)
	}
	config.Buju2[0] = '1'
	if s.LatestBuju2.String() != "0" {
		t.Fatal("config aliases page state")
	}
	if _, err := p.LatestConfig(x("9")); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal(err)
	}
	legacyRender := f.bindLinkViewRender(context.Background(), s, viewLatestHTTPContext(), auth.WAPHomepageSteps{})
	if legacyRender.LatestHTML || legacyRender.LatestConfig != nil {
		t.Fatal("legacy binder opted in")
	}
}

func TestWAPLinkViewLatestHTTPRedirectUsesActualTerminalTransport(t *testing.T) {
	h := viewLatestHTTPContext()
	s := auth.NewWAPLinkViewState(legacy.TextFromString("saved"))
	p := (LegacyFlow{}).bindLinkViewLatestPage(context.Background(), s, h, auth.WAPHomepageSteps{})
	err := p.Redirect(legacy.TextFromString("https://site.test/?a=1&b=2"))
	if !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || !p.IsTerminal(err) {
		t.Fatal(err, h.ended)
	}
	if h.context.Writer.Status() != http.StatusFound || h.context.Writer.Header().Get("Location") != "https://site.test/?a=1&b=2" {
		t.Fatal(h.context.Writer.Status(), h.context.Writer.Header())
	}
}

func TestWAPLinkViewLatestHTTPCharReplaceUsesActualApplicationRules(t *testing.T) {
	x := legacy.TextFromString
	instance := "saved"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance})
	if err != nil {
		t.Fatal(err)
	}
	cache := &auth.WAPCacheRuntime{Config: settings.GetAppString, Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil }, Clock: func() (time.Time, error) { return time.Now(), nil }}
	if err := cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	application := &auth.WAPApplicationState{}
	if err := application.Set(x("CharReplaceToChar1000"), []*auth.WAPAdShowModel{{SecondShowTop: x("a"), SecondShowDown: x("b")}, {SecondShowTop: x("b"), SecondShowDown: x("c")}}); err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPCache: cache, WAPApplication: application, WAPBLL: &repository.WAPBLLRuntime{}}
	p := f.bindLinkViewLatestPage(context.Background(), auth.NewWAPLinkViewState(x("saved")), viewLatestHTTPContext(), auth.WAPHomepageSteps{})
	content, err := p.CharReplace(x("1000"), x("a"))
	if err != nil || content.String() != "c" {
		t.Fatal(content, err)
	}
}

func TestWAPLinkViewLatestHTTPConstructorRequiresExplicitNativeOwners(t *testing.T) {
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{WAPSettings: settings, WAPStatics: &WAPPageStatics{}, WAPApplication: &auth.WAPApplicationState{}, WAPCache: &auth.WAPCacheRuntime{}, Culture: &clrculture.Engine{}, Sessions: store, Now: time.Now,
		WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			t.Fatal("constructor resolved BLL")
			return nil, nil
		}},
		WAPLinkPaths: auth.WAPLinkPagePaths{View: "/link/book_view.html", Go: "/link/g.html", List: "/link/book_list.html", Home: "/", Vote: "/link/vote.html"}}
	site := &LegacySiteRuntime{WAPHomepageRuntime: WAPHomepageRuntime{LegacyFlow: flow}}
	engine := gin.New()
	before := slices.Clone(engine.Routes())
	runtime, err := NewWAPLinkViewLatestRuntime(site)
	if err != nil || runtime == nil || !runtime.configured || len(engine.Routes()) != len(before) {
		t.Fatal(runtime, err)
	}
	site.WAPLinkPaths.View = "/changed.html"
	if runtime.WAPLinkPaths.View != flow.WAPLinkPaths.View {
		t.Fatal("constructor did not capture path configuration")
	}
	for _, path := range []string{"", "link/book_view.html", "/link/book_view.aspx", "/link/book_view.aspx.html", "/link/../view.html", "https://site.test/view.html", "//site.test/view.html", "/view.html?x=1", "/view.html#x", "/view%2ehtml", "/view.html\n"} {
		if wapLinkViewLatestNativePath(path) {
			t.Fatal("invalid native path admitted", path)
		}
	}
	for _, remove := range []func(*LegacyFlow){func(f *LegacyFlow) { f.WAPSettings = nil }, func(f *LegacyFlow) { f.WAPBLL = nil }, func(f *LegacyFlow) { f.WAPCache = nil }, func(f *LegacyFlow) { f.WAPApplication = nil }, func(f *LegacyFlow) { f.Culture = nil }, func(f *LegacyFlow) { f.Sessions = nil }, func(f *LegacyFlow) { f.WAPStatics = nil }, func(f *LegacyFlow) { f.Now = nil }, func(f *LegacyFlow) { f.WAPLinkPaths.Vote = "" }} {
		bad := flow
		remove(&bad)
		if _, err := NewWAPLinkViewLatestRuntime(&LegacySiteRuntime{WAPHomepageRuntime: WAPHomepageRuntime{LegacyFlow: bad}}); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(err)
		}
	}
	var unset *WAPLinkViewLatestRuntime
	if err := unset.ServeWAPLinkViewLatest(nil); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal(err)
	}
}
