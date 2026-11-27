package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

func runtimeWAPRender(t *testing.T) LegacyFlow {
	t.Helper()
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private NLS resource; no culture fallback")
	}
	culture, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := map[string]*string{}
	for key, value := range map[string]string{"InstanceName": "kelinkWAP_Check", "KL_OpenCache": "0", "KL_OpenCacheTime": "1", "KL_Kill_None": "0", "KL_OrderByNew": "100"} {
		v := value
		s[key] = &v
	}
	settings, err := legacy.NewAppSettings(s)
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2000, 1, 2, 3, 4, 5, 123000000, legacy.Shanghai()) }
	cache := &auth.WAPCacheRuntime{Config: settings.GetAppString, Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock: func() (time.Time, error) { return now(), nil }, IndexOf: auth.NewWAPCultureSteps(culture).IndexOf}
	if err := cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	return LegacyFlow{Culture: culture, WAPSettings: settings, WAPCache: cache, Now: now, TickCount: func() (int32, error) { return 42, nil }}
}

func TestWAPRenderOriginalCombination(t *testing.T) {
	f := runtimeWAPRender(t)
	raw, err := os.ReadFile("testdata/csharp_wap_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "B7B77C00F5E957A5407F910E171D8FA43C0913C6DDAFF18AE9DF1E5F31BA5520" {
		t.Fatal("composed original evidence changed", err)
	}
	var fixture struct {
		Assembly string `json:"assembly_sha256"`
		Cases    []struct {
			Method                   string
			Source, Ver, CSS, Result legacy.Text
			Profile, Clocks, Randoms int
			Exception                *string
			Stages                   []string
			VerAfter                 legacy.Text `json:"ver_after"`
			NicknameAfter            legacy.Text `json:"nickname_after"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 1440 || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("incomplete composed original evidence", err)
	}
	for n, c := range fixture.Cases {
		text := legacy.TextFromString
		owner := auth.NewWAPUserModel()
		owner.UserID, owner.Nickname, owner.SiteName, owner.SessionTimeout, owner.IDName, owner.SiteVIP = 1000, append(text("owner<&"), 0xd800), text("site<&"), 2, text("member"), text("1")
		column := auth.NewWAPClassModel()
		column.Name = text("column<&")
		w := &auth.WAPWMLContext{Ver: c.Ver, CSS: c.CSS, SID: text("token"), SID1: text("sid1"), SID2: text("sid2"), SiteID: text("1000"), ClassID: text("7"), ParentID: text("6"), UserID: text("123"),
			HTTPStart: text("http://site.test/"), URL: text("http://site.test/wapindex.aspx"), Nickname: text("nick&name"), Title: text("context-title"), Lang: text("0"), DefaultLang: text("1"),
			CS: text("cs"), MyUA: text("ua"), Width: text("240"), IP: text("127.0.0.1"), SiteUsername: text("site-user"), Money: 123, Experience: 100, ID: 9, GlobalTop: c.Source, GlobalDown: c.Source, Site: owner, User: owner, Class: column}
		if c.Profile == 1 {
			w.Site, w.User, w.Class = nil, nil, nil
		}
		if c.Profile == 2 {
			w.Lang, w.DefaultLang = text("1"), text("0")
		}
		clocks, randoms := 0, 0
		flow := f
		flow.Now = func() time.Time { clocks++; return f.Now() }
		flow.TickCount = func() (int32, error) { randoms++; return 42, nil }
		p := flow.wapRendering(context.Background())
		stages := []string{}
		p.Observe = func(name string) { stages = append(stages, name) }
		var got legacy.Text
		var runErr error
		switch c.Method {
		case "ToWML":
			got, runErr = p.Convert(c.Source, w)
		case "showTop":
			got, runErr = p.Top(text("title<&"), w)
		case "showDown":
			got, runErr = p.Down(w)
		default:
			t.Fatal("unexpected original method")
		}
		var exception *string
		if runErr != nil {
			name := "unclassified:" + runErr.Error()
			if errors.Is(runErr, legacy.ErrCLRNullString) {
				name = "System.NullReferenceException"
			}
			exception = &name
		}
		if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(stages, c.Stages) || clocks != c.Clocks || randoms != c.Randoms || !reflect.DeepEqual(w.Ver, c.VerAfter) || !reflect.DeepEqual(owner.Nickname, c.NicknameAfter) {
			t.Fatalf("original composition %d/%s profile=%d ver=%v source=%v differs: err=%v/%v clocks=%d/%d randoms=%d/%d stages=%v/%v result=%v/%v nickname=%v/%v", n, c.Method, c.Profile, c.Ver, c.Source, exception, c.Exception, clocks, c.Clocks, randoms, c.Randoms, stages, c.Stages, got, c.Result, owner.Nickname, c.NicknameAfter)
		}
	}
	t.Log("1440 original composed states matched real runtime culture, full models, clocks, Random, Lunar, UBB and language conversion; no dynamic data/HTTP claim")
}

func TestWAPRenderHomepageBundleAndReachedPending(t *testing.T) {
	f := runtimeWAPRender(t)
	bound := f.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	text := legacy.TextFromString
	w := &auth.WAPWMLContext{Ver: text("4"), Lang: text("0"), DefaultLang: text("0"), CSS: text(""), HTTPStart: text("http://site.test/"), SID: text("token")}
	out, err := bound.Page.Convert(text(" [b]body[/b][sid]"), w)
	if err != nil || out.String() != " <b>body</b>token" {
		t.Fatal("homepage is not using the actual combination", out, err)
	}
	for _, c := range []struct {
		Source, Name string
		Pending      error
	}{
		{"[nv]", "GetNavigation", auth.ErrWAPExtendPending}, {"[wml=1]", "GetTitle", auth.ErrWAPMidPending},
		{" [msg]x[/msg]", "GetMessage", auth.ErrWAPUBBPending}, {"[code]1[/code]", "GetCode_WEB", auth.ErrWAPToWMLPending},
	} {
		out, err := bound.Page.Convert(text(c.Source), w)
		if out != nil || !errors.Is(err, c.Pending) || !strings.Contains(err.Error(), c.Name) {
			t.Fatal("reached missing edge was disguised as content success", c, out, err)
		}
	}
	if bound.Page.Visit != nil || bound.Page.Charge != nil || bound.Completion.Tail.CheckView != nil {
		t.Fatal("rendering assembly invented business authorization or side effects")
	}
	filter := "https:"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_URL_FILTER": &filter})
	if err != nil {
		t.Fatal(err)
	}
	f.WAPSettings = settings
	out, err = f.wapRendering(context.Background()).Convert(text(" [url]https://site.test/[/url]"), w)
	if out != nil || !errors.Is(err, auth.ErrWAPStartInterceptPending) {
		t.Fatal("nonempty filter became an identity converter", out, err)
	}
}
