package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type wapCodeQuery struct {
	Connection, SQL legacy.Text
	Command         string
}

type wapCodeRenderCase struct {
	Method                   string
	Source, Ver, CSS, Result legacy.Text
	Site                     legacy.Text
	Profile, Clocks, Randoms int
	NullWML                  bool `json:"null_wml"`
	Exception                *string
	Stages                   []string
	VerAfter                 legacy.Text `json:"ver_after"`
	NicknameAfter            legacy.Text `json:"nickname_after"`
	Queries                  []wapCodeQuery
	Replacements             []legacy.Text
}

type wapCodeConnection func(context.Context, legacy.Text) (*auth.WAPTitleDataset, error)

func (f wapCodeConnection) QueryCodeWEB(ctx context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
	return f(ctx, sql)
}

type wapRenderObserved struct {
	Text, Ver, Nickname legacy.Text
	Err                 error
	Stages              []string
	Clocks, Randoms     int
}

func observeRenderCase(t *testing.T, f LegacyFlow, c wapCodeRenderCase, configure ...func(*auth.WAPRenderSteps)) wapRenderObserved {
	observed, _ := observeWMLRenderCase(t, f, c, nil, configure...)
	return observed
}

func observeWMLRenderCase(t *testing.T, f LegacyFlow, c wapCodeRenderCase, initialize func(*auth.WAPWMLContext), configure ...func(*auth.WAPRenderSteps)) (wapRenderObserved, *auth.WAPWMLContext) {
	t.Helper()
	text := legacy.TextFromString
	owner := auth.NewWAPUserModel()
	owner.UserID, owner.Nickname, owner.SiteName, owner.SessionTimeout, owner.IDName, owner.SiteVIP = 1000, append(text("owner<&"), 0xd800), text("site<&"), 2, text("member"), text("1")
	column := auth.NewWAPClassModel()
	column.Name = text("column<&")
	w := &auth.WAPWMLContext{Ver: c.Ver, CSS: c.CSS, SID: text("token"), SID1: text("sid1"), SID2: text("sid2"), SiteID: text("1000"), ClassID: text("7"), ParentID: text("6"), UserID: text("123"),
		HTTPStart: text("http://site.test/"), URL: text("http://site.test/wapindex.aspx"), Nickname: text("nick&name"), Title: text("context-title"), Lang: text("0"), DefaultLang: text("1"),
		CS: text("cs"), MyUA: text("ua"), Width: text("240"), IP: text("127.0.0.1"), SiteUsername: text("site-user"), Money: 123, Experience: 100, ID: 9, GlobalTop: c.Source, GlobalDown: c.Source, Site: owner, User: owner, Class: column}
	if c.Site != nil {
		w.SiteID = c.Site
	}
	if c.Profile == 1 {
		w.Site, w.User, w.Class = nil, nil, nil
	}
	if c.Profile == 2 {
		w.Lang, w.DefaultLang = text("1"), text("0")
	}
	if initialize != nil {
		initialize(w)
	}
	clocks, randoms := 0, 0
	now := f.Now
	f.Now = func() time.Time { clocks++; return now() }
	f.TickCount = func() (int32, error) { randoms++; return 42, nil }
	p := f.wapRendering(context.Background())
	stages := []string{}
	p.Observe = func(name string) { stages = append(stages, name) }
	for _, configure := range configure {
		configure(&p)
	}
	argument := w
	if c.NullWML {
		argument = nil
	}
	var got legacy.Text
	var err error
	switch c.Method {
	case "ToWML":
		got, err = p.Convert(c.Source, argument)
	case "showTop":
		got, err = p.Top(text("title<&"), argument)
	case "showDown":
		got, err = p.Down(argument)
	default:
		t.Fatal("unexpected code WEB render method", c.Method)
	}
	return wapRenderObserved{got, w.Ver, owner.Nickname, err, stages, clocks, randoms}, w
}

func checkRenderCase(t *testing.T, c wapCodeRenderCase, observed wapRenderObserved) {
	t.Helper()
	got, err := observed.Text, observed.Err
	var exception *string
	if err != nil {
		name := "unclassified:" + err.Error()
		var clr interface{ CLRType() string }
		if errors.As(err, &clr) {
			name = clr.CLRType()
		}
		if errors.Is(err, legacy.ErrCLRNullString) {
			name = "System.NullReferenceException"
		}
		exception = &name
	}
	if !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(observed.Stages, c.Stages) || observed.Clocks != c.Clocks || observed.Randoms != c.Randoms || !reflect.DeepEqual(observed.Ver, c.VerAfter) || !reflect.DeepEqual(observed.Nickname, c.NicknameAfter) {
		t.Fatalf("original combination %s/ver=%v/source=%v differs: result=%v/%v err=%v/%v stages=%v/%v clocks=%d/%d randoms=%d/%d", c.Method, c.Ver, c.Source, got, c.Result, exception, c.Exception, observed.Stages, c.Stages, observed.Clocks, c.Clocks, observed.Randoms, c.Randoms)
	}
}

func runCodeRenderCase(t *testing.T, f LegacyFlow, c wapCodeRenderCase) {
	t.Helper()
	checkRenderCase(t, c, observeRenderCase(t, f, c))
}

func TestWAPCodeWEBOriginalCombination(t *testing.T) {
	f := runtimeWAPRender(t)
	raw, err := os.ReadFile("../auth/testdata/csharp_wap_code_web.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "CDE33EE2C125DA03A3046CC7C8F7B74BB66764E33B1272565517C1A45E703545" {
		t.Fatal("original code WEB evidence changed", err)
	}
	var fixture struct{ Composed []wapCodeRenderCase }
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Composed) != 924 {
		t.Fatal("incomplete original code combination", err)
	}
	for _, c := range fixture.Composed {
		queries := []wapCodeQuery{}
		connection := wapCodeConnection(func(_ context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
			at := len(queries)
			queries = append(queries, wapCodeQuery{legacy.TextFromString("initial:"), sql, "Text"})
			value := c.Replacements[at%len(c.Replacements)]
			if value == nil {
				return nil, errors.New("bounded dataset failure")
			}
			return &auth.WAPTitleDataset{Tables: [][]map[string]legacy.Text{{{"htmlcontent": value}}}}, nil
		})
		if err := f.WAPCache.SetConnectionHandle(connection); err != nil {
			t.Fatal(err)
		}
		runCodeRenderCase(t, f, c)
		if !reflect.DeepEqual(queries, c.Queries) {
			t.Fatal("code query order/arguments differ", queries, c.Queries)
		}
	}
}

func TestWAPCodeWEBStaticConnectionIsNotMutableInstanceOrFlowUsers(t *testing.T) {
	f := runtimeWAPRender(t)
	dbA, a, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer dbA.Close()
	dbB, b, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer dbB.Close()
	initial := &repository.WAPBLLConnection{Users: repository.Users{DB: dbA, Timeout: time.Second}}
	alternate := &repository.WAPBLLConnection{Users: repository.Users{DB: dbB, Timeout: time.Second}}
	resolves := 0
	bll := &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if name.String() == "changed" {
			return alternate, nil
		}
		return initial, nil
	}}
	f.WAPBLL, f.WAPCache = bll, NewWAPCacheRuntime(f.WAPSettings, bll, f.Now, f.Culture)
	// f.Users remains a deliberately unusable zero value.
	if resolves != 0 {
		t.Fatal("assembly initialized WapTool eagerly")
	}
	text := legacy.TextFromString
	w := &auth.WAPWMLContext{SiteID: text("1000")}
	query := "select htmlcontent from `wap3_ModelFunc` where id =1 and siteid=1000"
	a.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"htmlcontent"}).AddRow("initial"))
	got, err := f.WAPCache.GetCodeWEB(context.Background(), text("1"), w)
	if err != nil || got.String() != "initial" || resolves != 1 {
		t.Fatal("initial static connection was discarded", got, err, resolves)
	}
	if err := f.WAPCache.SetInstanceName(text("changed")); err != nil {
		t.Fatal(err)
	}
	a.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"htmlcontent"}).AddRow("still initial"))
	got, err = f.WAPCache.GetCodeWEB(context.Background(), text("1"), w)
	if err != nil || got.String() != "still initial" || resolves != 1 {
		t.Fatal("GetCode_WEB incorrectly followed mutable InstanceName", got, err, resolves)
	}
	steps := f.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	b.ExpectQuery("SELECT style FROM wap2_style WHERE siteid=? AND style_type=1 AND issystem<>1 LIMIT 1").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"style"}).AddRow("alternate CSS"))
	css, err := steps.Body.LookupCSS(text("1000"), text("0"))
	if err != nil || css.Text.String() != "alternate CSS" || resolves != 2 {
		t.Fatal("CSS must independently follow mutable InstanceName", css, err, resolves)
	}
	if err := f.WAPCache.SetConnectionHandle(alternate); err != nil {
		t.Fatal(err)
	}
	b.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"htmlcontent"}).AddRow("explicit replacement"))
	got, err = f.WAPCache.GetCodeWEB(context.Background(), text("1"), w)
	if err != nil || got.String() != "explicit replacement" || resolves != 2 {
		t.Fatal("explicit _ConnStr replacement did not take effect", got, err, resolves)
	}
	for _, m := range []sqlmock.Sqlmock{a, b} {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
