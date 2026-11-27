package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

// AUTHORED_NOTRUN. Real Go Authority (fixture-owned issued record), page-static
// constructor, actual shared WAPCacheRuntime and default Framework Random are
// exercised. The culture callbacks and models are explicitly test fixtures;
// this does not qualify SQL, HTTP, CLR culture or a production installation.
func nativeClanInitializationFixture(t *testing.T, active bool) (*NativeClanPresentationInitializer, *http.Request, nativeMemberResolvedPage, NativeMemberRulesFrame, *auth.WAPWMLContext) {
	t.Helper()
	x := legacy.TextFromString
	now := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	settingsInput := map[string]*string{}
	for key, value := range map[string]string{"InstanceName": "fixture", "KL_License": "opaque fixture, never an authorization proof", "KL_Kill_None": "0", "KL_PAGE_TOP": " raw global top ", "KL_PAGE_DOWN": " raw global down ", "KL_PAGE_NOTVIP_TOP": " non-vip top ", "KL_PAGE_NOTVIP_DOWN": " non-vip down ", "KL_CSS_DIV_SYSAD_Name": "content"} {
		copy := value
		settingsInput[key] = &copy
	}
	settings, err := legacy.NewAppSettings(settingsInput)
	if err != nil {
		t.Fatal(err)
	}
	authority, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "fixture-authority.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if active {
		_, code, err := authority.Issue(licensing.IssueInput{Domain: "fixture.invalid", SiteID: 1000, Version: "3", RequestID: strings.Repeat("a", 32)}, now)
		if err != nil {
			t.Fatal(err)
		}
		if err = authority.Activate(code, "fixture.invalid", 1000, now); err != nil {
			t.Fatal(err)
		}
	}
	pages := NativeMemberPages{Settings: settings, Matching: auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, StartsWith: func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil }}}
	pages.Requests.Deployments = NativeMemberDeploymentSource{Authority: authority, Settings: settings}
	cache := &auth.WAPCacheRuntime{Config: settings.GetAppString, Clock: func() (time.Time, error) { return now, nil }, IndexOf: pages.Matching.IndexOf, Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return &repository.WAPBLLConnection{}, nil }}
	initializer, err := newNativeClanPresentationInitializer(pages, cache, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	request := &http.Request{Method: http.MethodPost, Host: "fixture.invalid:8080", URL: &url.URL{Path: "/clan/setclan.html", RawQuery: "siteid=1000&classid=7&sid=fixture"}}
	values, err := legacy.ParseRequestValues(request.URL.RawQuery, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	version := make([]string, 18)
	version[10], version[11] = " site top ", " site down "
	site := auth.NewWAPUserModel()
	site.SiteID, site.UserID = 1000, 1000
	site.Version = x(strings.Join(version, "|"))
	site.SiteName = x("Original site")
	site.SiteVIP = x("0")
	site.Sex, site.Age = 72, 83
	user := auth.NewWAPUserModel()
	user.SiteID, user.UserID = 1000, 1000
	user.ManagerLevel = x("00")
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "7", SID: "fixture", Lang: "0"}, display: auth.NativeMemberDisplay{Ver: x("3"), Lang: x("0")}, envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{SiteID: 1000}, Deployment: auth.NativeMemberSiteDeployment{SiteID: "1000", Version: "3"}}, chrome: NativeMemberChromePlan{ClanOriginal: &NativeClanOriginalChrome{ModeTop: x(""), ModeDown: x(""), ConfigTop: x("raw config is not normal top"), ConfigDown: x("raw config is not normal down")}}, style: NativeHomepageStylePlan{OriginalSource: x(`<style>.original{color:#123}</style>`)}}
	frame := NativeMemberRulesFrame{Request: request, Values: values, Page: page.context, Site: site, Display: page.display}
	w := &auth.WAPWMLContext{Site: site, User: user, Class: &auth.WAPClassModel{Name: x("Original class")}, Title: x("independent caption"), Timer: x(""), Ver: x("3"), Lang: x("0"), GlobalTop: x("not initialized"), GlobalDown: x("not initialized")}
	return initializer, request, page, frame, w
}

func TestNativeClanInitializerUsesActualAuthorityStaticsAndModeFlags(t *testing.T) {
	i, r, page, frame, w := nativeClanInitializationFixture(t, true)
	result, err := i.prepare(context.Background(), r, page, frame, w, frontend.ClanTerminalPassword)
	if err != nil {
		t.Fatal(err)
	}
	if !result.authorization.Active || result.authorization.Claims.SiteID != 1000 || result.authorization.Claims.Version != "3" || result.random == nil {
		t.Fatal("actual authorization/random absent")
	}
	if w.Title.String() != "" || result.caption.String() != "independent caption" || w.CSS.String() != page.style.OriginalSource.String() {
		t.Fatal("caption/CSS was rebuilt from default layout")
	}
	site := w.Site.(*auth.WAPUserModel)
	if site == frame.Site || site.Sex != 0 || site.Age != 0 || frame.Site.Sex != 72 || frame.Site.Age != 83 {
		t.Fatal("mode flags were taken from account fields or persisted")
	}
	for _, want := range []string{"raw global top", "site top", "non-vip top"} {
		if !strings.Contains(result.normalTop.String(), want) {
			t.Fatal("normal original top lost", want)
		}
	}
	if strings.Contains(result.normalTop.String(), "raw config is not") {
		t.Fatal("config substituted for post-init globals")
	}
	if result.statics != i.statics.Common() && result.statics.PageTop.String() != i.statics.Common().PageTop.String() {
		t.Fatal("detached global source")
	}
}

func TestNativeClanInitializerUnknownLicenseUsesRealSharedFreeMutation(t *testing.T) {
	i, r, page, frame, w := nativeClanInitializationFixture(t, false)
	result, err := i.prepare(context.Background(), r, page, frame, w, frontend.ClanTerminalPassword)
	if err != nil {
		t.Fatal(err)
	}
	kill, err := i.cache.Text("killNone")
	if err != nil {
		t.Fatal(err)
	}
	configured, err := i.pages.Settings.GetAppString(legacy.TextFromString("KL_Kill_None"))
	if err != nil {
		t.Fatal(err)
	}
	if result.authorization.Active || !errors.Is(result.authorization.Reason, licensing.ErrSelfUnknown) || kill.String() != "1" || configured.String() != "0" {
		t.Fatal("free branch guessed licensing or changed configuration")
	}
}

func TestNativeClanTipResetsFromSameActualStaticOwnerThenModeOverride(t *testing.T) {
	i, r, page, frame, w := nativeClanInitializationFixture(t, true)
	x := legacy.TextFromString
	page.chrome.ClanOriginal.ModeTop = x(" custom mode top ")
	w.Money, w.Experience = 91, 92
	result, err := i.prepare(context.Background(), r, page, frame, w, frontend.ClanTerminalTip)
	if err != nil {
		t.Fatal(err)
	}
	if w.Money != 0 || w.Experience != 0 || w.DefaultLang.String() != "0" || w.ParentID.String() != "0" || w.GlobalTop.String() != " custom mode top " || w.GlobalDown.String() != result.statics.PageDown.String() || w.CSS.String() != "" {
		t.Fatal("Tip omitted post-init reset or used normal tail/static fallback")
	}
	if !strings.Contains(result.normalDown.String(), "site down") {
		t.Fatal("normal initialization disappeared before Tip reset")
	}
}

func TestNativeClanInitializerMissingStyleCannotInventCSS(t *testing.T) {
	i, r, page, frame, w := nativeClanInitializationFixture(t, true)
	page.style.OriginalSource = nil
	if _, err := i.prepare(context.Background(), r, page, frame, w, frontend.ClanTerminalPassword); !errors.Is(err, ErrNativeClanPresentationInitialization) {
		t.Fatal("missing selected original CSS guessed", err)
	}
}
