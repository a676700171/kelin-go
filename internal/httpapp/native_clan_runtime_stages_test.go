package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// AUTHORED_NOTRUN. ASCII fixtures test actual source/runtime method order;
// they do not qualify culture, SQL, browser output or runtime installation.
func nativeClanRuntimeStageFixture(t *testing.T) (*NativeClanRuntime, *http.Request, NativeMemberRulesFrame, *auth.WAPWMLContext) {
	t.Helper()
	return nativeClanRuntimeStageFixtureForKind(t, frontend.ClanMain)
}

func nativeClanRuntimeStageFixtureForKind(t *testing.T, kind frontend.ClanPageKind) (*NativeClanRuntime, *http.Request, NativeMemberRulesFrame, *auth.WAPWMLContext) {
	t.Helper()
	x := legacy.TextFromString
	service := &NativeClanService{Pages: NativeMemberPages{Matching: auth.WAPCultureSteps{
		IndexOf:    func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		StartsWith: func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil },
	}}}
	runtime := &NativeClanRuntime{service: service}
	service.Runtime = runtime
	request := &http.Request{Method: http.MethodGet, Host: "fixture:8080", URL: &url.URL{Path: nativeClanPath(kind), RawQuery: "siteid=1000&classid=0&sid=filtered"}}
	values, err := legacy.ParseRequestValues(request.URL.RawQuery, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: ""}, envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{SiteID: 1000}}, display: auth.NativeMemberDisplay{Ver: x("1")}, chrome: NativeMemberChromePlan{ClanOriginal: &NativeClanOriginalChrome{ModeTop: x(""), ModeDown: x(""), ConfigTop: x(""), ConfigDown: x(""), PageStatics: &auth.WAPPageStaticValues{PageTop: x(""), PageDown: x("")}}}}
	if err = runtime.bindRequest(context.Background(), request, page, values, auth.ClassInfo{}, &ASPNETSession{}, kind); err != nil {
		t.Fatal(err)
	}
	site := &auth.WAPUserModel{Version: x("1"), Sex: 77, Age: 88}
	frame := NativeMemberRulesFrame{Request: request, Page: page.context, Site: site}
	w := &auth.WAPWMLContext{Site: site, Class: &auth.WAPClassModel{}, Ver: x("1"), Title: x("tip"), Timer: x("5"), URL: x("must-be-replaced"), GlobalTop: x(""), GlobalDown: x("")}
	return runtime, request, frame, w
}

func TestNativeClanRuntimeTipWithoutInitializerCannotPretendTop(t *testing.T) {
	r, request, frame, w := nativeClanRuntimeStageFixture(t)
	if _, _, err := r.SelectWEB(context.Background(), request, frame, w, frontend.ClanTerminalTip); !errors.Is(err, ErrNativeClanRuntime) {
		t.Fatal("future WEB admitted", err)
	}
	source, err := r.Capture(context.Background(), request, frame, w, frontend.ClanTerminalTip)
	if !errors.Is(err, ErrNativeClanPresentationInitialization) || source.Top != nil || source.InheritedRefresh != nil {
		t.Fatalf("uninitialized actual top: %+v %v", source, err)
	}
	if _, _, err = r.SelectWEB(context.Background(), request, frame, w, frontend.ClanTerminalTip); !errors.Is(err, ErrNativeClanRuntime) {
		t.Fatal("failed initialization allowed later WEB", err)
	}
}

func TestNativeClanRuntimeOriginalFlagsNotAccountSexAge(t *testing.T) {
	x := legacy.TextFromString
	site := &auth.WAPUserModel{Sex: 72, Age: 83}
	w := &auth.WAPWMLContext{Site: site}
	c := &NativeClanOriginalChrome{ModeTop: x("custom"), ModeDown: x(""), ConfigTop: x(" config is not final "), ConfigDown: x(" config is not final "), PageStatics: &auth.WAPPageStaticValues{PageTop: x(" global raw "), PageDown: x(" down raw ")}}
	if err := c.bind(w, true); err != nil {
		t.Fatal(err)
	}
	bound := w.Site.(*auth.WAPUserModel)
	if bound == site || bound.Sex != 1 || bound.Age != 0 || site.Sex != 72 || site.Age != 83 || w.GlobalTop.String() != "custom" || w.GlobalDown.String() != " down raw " {
		t.Fatal("flags/global source was guessed or persisted", bound, site)
	}
}

func TestNativeClanRuntimeMissingNormalAssemblyStopsPassword(t *testing.T) {
	r, request, frame, w := nativeClanRuntimeStageFixture(t)
	got, err := r.Capture(context.Background(), request, frame, w, frontend.ClanTerminalPassword)
	if !errors.Is(err, ErrNativeClanPresentationInitialization) || got.Top != nil || got.InheritedRefresh != nil {
		t.Fatalf("normal globals faked: %+v %v", got, err)
	}
	if _, _, err = r.SelectWEB(context.Background(), request, frame, w, frontend.ClanTerminalPassword); !errors.Is(err, ErrNativeClanRuntime) {
		t.Fatal("source failure allowed future stage", err)
	}
}

func TestNativeClanRuntimeRequestCannotBeReboundOrBorrowed(t *testing.T) {
	r, request, frame, _ := nativeClanRuntimeStageFixture(t)
	s, err := r.request(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.bindRequest(context.Background(), request, s.page, s.values, s.class, s.session, s.kind); !errors.Is(err, ErrNativeClanRuntime) {
		t.Fatal("repeated admission bind", err)
	}
	borrowed := request.Clone(request.Context())
	if _, err = r.LoginContinuation(context.Background(), borrowed, s.kind, frame.Page); !errors.Is(err, ErrNativeClanRuntime) {
		t.Fatal("request-local source borrowed", err)
	}
}

func TestNativeClanRuntimeRefreshReadsFieldsNotMarkup(t *testing.T) {
	x := legacy.TextFromString
	w := &auth.WAPWMLContext{Timer: x("12"), URL: x("httpsx:literal"), HTTPStart: x("https://wrong/"), SID: x("not-appended")}
	got, err := nativeClanRuntimeRefresh(w, func(a, b legacy.Text) (bool, error) {
		if b.String() != "http" {
			t.Fatal("old prefix")
		}
		return strings.HasPrefix(a.String(), b.String()), nil
	})
	if err != nil || got.String() != "12;url=httpsx:literal" {
		t.Fatal("source refresh", got.String(), err)
	}
	w.Timer = nil
	got, err = nativeClanRuntimeRefresh(w, nil)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("empty inherited Timer queried future URL", got, err)
	}
}

func TestNativeClanRuntimeSourceSiteDefaultPreservesUTF16And38Pipes(t *testing.T) {
	text := legacy.Text{0xd800}
	got, err := nativeClanSourceSiteDefault(text, 0)
	if err != nil || len(got) != 1 || got[0] != 0xd800 {
		t.Fatal("source UTF16 changed", got, err)
	}
	got, err = nativeClanSourceSiteDefault(nil, 38)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("38-pipe empty tail", got, err)
	}
	got, err = nativeClanSourceSiteDefault(nil, 39)
	if err != nil || got.String() != "0" {
		t.Fatal("original bounds catch", got, err)
	}
}

func TestNativeClanRuntimeUnknownExceptionDoesNotLeakAndCompactDoesNotGuess(t *testing.T) {
	r, request, _, _ := nativeClanRuntimeStageFixtureForKind(t, frontend.ClanBuyPower)
	secret := errors.New("private SQL/password/absolute path")
	got, err := r.ExceptionText(context.Background(), request, secret)
	if got != nil || !errors.Is(err, ErrNativeClanRuntime) {
		t.Fatal("unproven CLR diagnostics", got, err)
	}
	s, _ := r.request(context.Background(), request)
	got, err = r.CompactPurchaseTarget(context.Background(), request, s.kind, s.page.context)
	if got != nil || !errors.Is(err, ErrNativeClanCompactSource) {
		t.Fatal("compact field guessed", got, err)
	}
}

func TestNativeClanRuntimeConstructorMissingCaptureCannotQualify(t *testing.T) {
	got, err := NewNativeClanServiceWithRuntime(NativeClanRuntimeConfig{})
	if got != nil || !errors.Is(err, ErrNativeClanRuntime) {
		t.Fatal("uncaptured runtime qualified", got, err)
	}
}

func TestNativeClanRemainingClosedVisitReturnsBeforeFrameOrExecutor(t *testing.T) {
	closed := "1"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_VisiteCount_Close": &closed})
	if err != nil {
		t.Fatal(err)
	}
	service := &NativeClanService{Pages: NativeMemberPages{Settings: settings}}
	if err = service.remainingVisit(context.Background(), nil, nativeMemberResolvedPage{}, nil, legacy.RequestValues{}, "actual Clan action"); err != nil {
		t.Fatal("closed Visit entered unavailable frame/executor", err)
	}
}

func TestNativeClanRemainingOpenVisitDoesNotInventExecutor(t *testing.T) {
	open := "0"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_VisiteCount_Close": &open})
	if err != nil {
		t.Fatal(err)
	}
	service := &NativeClanService{Pages: NativeMemberPages{Settings: settings}}
	if err = service.remainingVisit(context.Background(), nil, nativeMemberResolvedPage{}, nil, legacy.RequestValues{}, "actual Clan action"); !errors.Is(err, ErrNativeMemberVisitUnavailable) {
		t.Fatal("open Visit was substituted with success", err)
	}
}

func TestNativeClanRuntimeRawConfigCannotStandInForPostInitializationStatics(t *testing.T) {
	x := legacy.TextFromString
	c := &NativeClanOriginalChrome{ModeTop: x(""), ModeDown: x(""), ConfigTop: x("raw config"), ConfigDown: x("")}
	w := &auth.WAPWMLContext{Site: &auth.WAPUserModel{}}
	if err := c.bind(w, true); !errors.Is(err, ErrNativeClanOriginalGlobals) {
		t.Fatal("post-licensing page static owner guessed", err)
	}
}
