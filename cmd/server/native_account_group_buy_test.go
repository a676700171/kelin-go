package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

type groupBuyMainCountWitness struct{ calls *int }

func (f groupBuyMainCountWitness) ExecuteNativeMemberCount(context.Context, httpapp.NativeMemberVisitBinding, httpapp.NativeMemberCountFrame) (httpapp.NativeMemberVisitResult, error) {
	(*f.calls)++
	return httpapp.NativeMemberVisitResult{}, errors.New("target lookup must never execute Count")
}

type groupBuyMainOnlineWitness struct{ calls *int }

func (f groupBuyMainOnlineWitness) ExecuteNativeMemberOnline(context.Context, httpapp.NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (httpapp.NativeMemberVisitResult, error) {
	(*f.calls)++
	return httpapp.NativeMemberVisitResult{}, errors.New("target lookup must never execute online Visit")
}

func groupBuyMainFixture(t *testing.T, controls ...func(context.Context)) (*nativeAccountGroupBuyRegistrar, *nativeAccountGroupInfoRegistrar, *int) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	now := func() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC) }
	sessions, err := httpapp.NewASPNETSessionStore(time.Hour, now, func() (string, error) { return strings.Repeat("c", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	calls := new(int)
	visits, err := httpapp.NewNativeMemberVisitExecutor(httpapp.NativeMemberVisitBinding{ServerUUID: "fixture-server", Schema: "fixture-db", Actor: "fixture-actor"}, groupBuyMainCountWitness{calls}, groupBuyMainOnlineWitness{calls}, now)
	if err != nil {
		t.Fatal(err)
	}
	pool := repository.NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second, Binding: repository.NativeMemberCommonEffectsBinding{ServerUUID: "fixture-server", Schema: "fixture-db", Actor: "fixture-actor"}}
	pages := httpapp.NativeMemberPages{Application: &auth.WAPApplicationState{}}
	replies := &httpapp.NativeForumReplyService{Storage: repository.NativeForumReplyRepository{Pool: pool, Schema: map[string]string{"ordinary-test-only": "not used by target lookup"}}}
	info, err := nativeAccountGroupInfoRoutes(pages, sessions, pool, func(ctx context.Context, _ httpapp.NativeGroupInfoPageView) ([]byte, error) {
		(*calls)++
		for _, inspect := range controls {
			inspect(ctx)
		}
		return nil, errors.New("lookup must not render return page")
	})
	if err != nil {
		t.Fatal(err)
	}
	buy, err := nativeAccountGroupBuyRoutes(pages, sessions, visits, pool, replies, now, func(ctx context.Context, _ httpapp.NativeGroupBuyPageView) ([]byte, error) {
		(*calls)++
		for _, inspect := range controls {
			inspect(ctx)
		}
		return nil, errors.New("lookup must not render purchase page")
	})
	if err != nil {
		t.Fatal(err)
	}
	buy.returnPage = info
	info.purchasePage = buy
	return buy, info, calls
}

func groupBuyMainInstall(t *testing.T, buy *nativeAccountGroupBuyRegistrar, info *nativeAccountGroupInfoRegistrar, engine *gin.Engine) {
	t.Helper()
	if err := info.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if err := buy.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if !info.active() || !buy.active() {
		t.Fatal("real purchase and return pairs did not become active")
	}
}

func TestNativeGroupPurchaseMainRealPairsAndRendererRequiredBeforeTargets(t *testing.T) {
	buy, info, calls := groupBuyMainFixture(t)
	page := frontend.PageContext{SiteID: "1000", ClassID: "910"}
	raw := "/bbs/togroupbuy.aspx?siteid=1000&classid=0&toid=102"
	if _, err := buy.ResolveNativeHomepageModuleTarget(context.Background(), raw, page); !errors.Is(err, httpapp.ErrNativeHomepagePending) {
		t.Fatal("uninstalled purchase was published", err)
	}
	engine := gin.New()
	if err := buy.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 0 {
		t.Fatal("purchase installed without real return pair", err)
	}
	groupBuyMainInstall(t, buy, info, engine)
	if len(engine.Routes()) != 4 {
		t.Fatal("unexpected purchase/return route footprint", engine.Routes())
	}
	before := len(engine.Routes())
	if err := buy.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != before {
		t.Fatal("registrar replay mutated engine", err)
	}
	if err := info.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != before {
		t.Fatal("return registrar replay mutated engine", err)
	}
	if *calls != 0 {
		t.Fatal("registration or lookup executed business/rendering", *calls)
	}
	buy.routes.Render = nil
	if buy.active() {
		t.Fatal("missing actual purchase renderer retained capability")
	}
}

func TestNativeGroupPurchaseMainCapturedFourStoredURLsPreserveDestination(t *testing.T) {
	buy, info, calls := groupBuyMainFixture(t)
	groupBuyMainInstall(t, buy, info, gin.New())
	raw, err := os.ReadFile("../../internal/httpapp/testdata/native_homepage_vip_current_20261119.json")
	if err != nil {
		t.Fatal(err)
	}
	var capture struct {
		WML []struct {
			Content string `json:"book_content2"`
		} `json:"wml"`
	}
	if err := json.Unmarshal(raw, &capture); err != nil || len(capture.WML) != 1 {
		t.Fatal("captured WML311 fixture unavailable", err)
	}
	nodes, err := html.Parse(strings.NewReader(capture.WML[0].Content))
	if err != nil {
		t.Fatal(err)
	}
	var links []string
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			for _, attr := range node.Attr {
				if attr.Key == "href" {
					links = append(links, attr.Val)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(nodes)
	if len(links) != 4 {
		t.Fatal("captured original four purchases changed", links)
	}
	for _, state := range []frontend.NativeAccountState{frontend.NativeAccountGuest, frontend.NativeAccountMember} {
		page := frontend.PageContext{SiteID: "1000", ClassID: "910", SID: "", Navigation: &frontend.NativeAccountNavigation{State: state}}
		if state == frontend.NativeAccountMember {
			page.SID = "confirmed-fixture-sid"
		}
		for index, link := range links {
			target, err := buy.ResolveNativeHomepageModuleTarget(context.Background(), link, page)
			u, parseErr := url.Parse(target)
			if err != nil || parseErr != nil || u.Path != httpapp.NativeGroupBuyPath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "0" || u.Query().Get("toid") != []string{"102", "104", "105", "106"}[index] || u.Query().Has("sid") || strings.Contains(target, ".aspx") {
				t.Fatal("stored destination or absent SID changed", link, target, err)
			}
		}
	}
	if *calls != 0 {
		t.Fatal("side-effect-free target resolution ran a service", *calls)
	}
}

func TestNativeGroupPurchaseMainSIDUnknownAndUninstalledRemainPending(t *testing.T) {
	buy, info, _ := groupBuyMainFixture(t)
	groupBuyMainInstall(t, buy, info, gin.New())
	page := frontend.PageContext{SiteID: "1000", ClassID: "910", SID: "confirmed-fixture-sid", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember}}
	base := "/bbs/togroupbuy.aspx?siteid=1000&classid=0&toid=102"
	for _, bad := range []string{
		"/bbs/togroupbuy.aspx?siteid=1000&classid=0&toid=999", "/bbs/togroupbuy.aspx?siteid=1000&classid=0&toid=0102",
		"/bbs/togroupbuy.aspx?siteid=2000&classid=0&toid=102", "/bbs/togroupbuy.aspx?siteid=1000&toid=102",
		"/bbs/togroupbuy.aspx?classid=0&toid=102", base + "&toid=104", base + "&TOID=104", base + "&action=add", base + "&sid=other",
		base + "#fragment", "https://foreign.invalid" + base, "/bbs/%74ogroupbuy.aspx?siteid=1000&classid=0&toid=102", "/bbs/other.aspx?siteid=1000",
	} {
		if got, err := buy.ResolveNativeHomepageModuleTarget(context.Background(), bad, page); !errors.Is(err, httpapp.ErrNativeHomepagePending) || got != "" {
			t.Fatal("unknown or unqualified target admitted", bad, got, err)
		}
	}
	if got, err := buy.ResolveNativeHomepageModuleTarget(context.Background(), base+"&sid="+page.SID, page); err != nil || !strings.Contains(got, "sid=confirmed-fixture-sid") {
		t.Fatal("actual member SID not retained", got, err)
	}
	page.Navigation.State = frontend.NativeAccountGuest
	if _, err := buy.ResolveNativeHomepageModuleTarget(context.Background(), base+"&sid="+page.SID, page); !errors.Is(err, httpapp.ErrNativeHomepagePending) {
		t.Fatal("guest published a member SID", err)
	}
	got, err := buy.ResolveNativeHomepageModuleTarget(context.Background(), base+"&sid=", page)
	parsed, parseErr := url.Parse(got)
	if err != nil || parseErr != nil || parsed.Query().Has("sid") || parsed.Query().Get("classid") != "0" {
		t.Fatal("empty guest SID was not omitted independently of classid", got, err, parseErr)
	}
	info.routes.Render = nil
	if got, err := buy.ResolveNativeHomepageModuleTarget(context.Background(), base, page); !errors.Is(err, httpapp.ErrNativeHomepagePending) || got != "" {
		t.Fatal("missing return renderer still published purchase", got, err)
	}
}

func TestNativeGroupPurchaseMainPreflightIsAtomicForPartialAndWildcardOwners(t *testing.T) {
	noop := func(*gin.Context) {}
	for _, conflict := range []string{"get", "post", "put", "get-wildcard", "post-wildcard"} {
		t.Run(conflict, func(t *testing.T) {
			buy, _, _ := groupBuyMainFixture(t)
			engine := gin.New()
			switch conflict {
			case "get":
				engine.GET(httpapp.NativeGroupBuyPath, noop)
			case "post":
				engine.POST(httpapp.NativeGroupBuyPath, noop)
			case "put":
				engine.PUT(httpapp.NativeGroupBuyPath, noop)
			case "get-wildcard":
				engine.GET("/bbs/*rest", noop)
			case "post-wildcard":
				engine.POST("/bbs/*rest", noop)
			}
			before := engine.Routes()
			if _, err := nativeAccountGroupPurchasePreflight(engine, buy.routes, httpapp.NativeGroupBuyPath); err == nil || buy.active() {
				t.Fatal("conflicting preflight admitted ownership", err)
			}
			after := engine.Routes()
			if len(before) != len(after) {
				t.Fatal("failed preflight changed final route count")
			}
			for index, route := range before {
				got := after[index]
				if route.Path != got.Path || route.Method != got.Method || route.Handler != got.Handler || reflect.ValueOf(route.HandlerFunc).Pointer() != reflect.ValueOf(got.HandlerFunc).Pointer() {
					t.Fatal("failed preflight changed an existing handler")
				}
			}
		})
	}
}

func TestNativeGroupPurchaseMainWrapperDelegatesOldCombinedWithoutChanges(t *testing.T) {
	buy, info, _ := groupBuyMainFixture(t)
	engine := rankRulesMainTestEngine()
	index, _, _ := homepageVIPIndexTestOwner(t)
	if err := index.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	rank := rankRulesMainTestRegistrar(t)
	if err := rank.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	signinCalls := 0
	signin := homepageSigninMainTestRegistrar(t, &signinCalls)
	if err := signin.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	groupBuyMainInstall(t, buy, info, engine)
	old := nativeAccountCombinedHomepageTargets{RankRules: rank, Signin: &signin, Index: &index}
	combined := nativeAccountCombinedPurchaseHomepageTargets{Upstream: old, Purchase: buy}
	page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
	for _, raw := range []string{"Signin/Signin.aspx?siteid=1000&classid=0", "/wapindex-1000-910.html", "bbs/book_list_rank.aspx?siteid=1000&classid=0", "bbs/tomoneyinfo.aspx?siteid=1000&classid=0", "other/index.aspx"} {
		want, wantErr := old.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
		got, gotErr := combined.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
		if got != want || !errors.Is(gotErr, wantErr) {
			t.Fatal("existing Signin/Index/RankRules delegation changed", raw, got, want, gotErr, wantErr)
		}
	}
	if signinCalls != 0 {
		t.Fatal("target lookup executed signin")
	}
}

func TestNativeGroupPurchaseMainNilRenderersDoNotInstall(t *testing.T) {
	if buy, err := nativeAccountGroupBuyRoutes(httpapp.NativeMemberPages{}, nil, nil, repository.NativeAdminDirectPool{}, nil, nil, nil); err != nil || buy != nil {
		t.Fatal("nil purchase renderer created placeholder", buy, err)
	}
	if info, err := nativeAccountGroupInfoRoutes(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}, nil); err != nil || info != nil {
		t.Fatal("nil return renderer created placeholder", info, err)
	}
	buy, info, _ := groupBuyMainFixture(t)
	engine := gin.New()
	info.routes.Render = nil
	if err := info.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 0 {
		t.Fatal("missing return renderer installed routes", err)
	}
	if err := buy.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 0 {
		t.Fatal("missing return pair installed purchase routes", err)
	}
}

func TestNativeGroupPresentationControlsOnlyBindActualFinalEngineTargets(t *testing.T) {
	if nativeAccountGroupPresentationTargetInstalled(context.Background(), httpapp.NativeGroupBuyPath) {
		t.Fatal("unbound mapper context advertised a purchase target")
	}
	installed, rules := false, false
	inspections := 0
	buy, info, _ := groupBuyMainFixture(t, func(ctx context.Context) {
		inspections++
		if nativeAccountGroupPresentationTargetInstalled(ctx, httpapp.NativeGroupBuyPath) != installed || nativeAccountGroupPresentationTargetInstalled(ctx, httpapp.NativeGroupInfoPath) != installed {
			t.Fatal("purchase/return controls were not derived from actual registered pairs")
		}
		if nativeAccountGroupPresentationTargetInstalled(ctx, frontend.MoneyRulesPath) != rules {
			t.Fatal("rule controls were not derived from final GET owner")
		}
		for _, path := range []string{"/bbs/togroupview.html", "/bbs/totimeinfo.html", "/bbs/togroupbuy.aspx", httpapp.NativeGroupBuyPath + "?siteid=1000"} {
			if nativeAccountGroupPresentationTargetInstalled(ctx, path) {
				t.Fatal("uninstalled/non-native target was marked bound", path)
			}
		}
	})
	_, _ = buy.routes.Render(context.Background(), httpapp.NativeGroupBuyPageView{})
	engine := gin.New()
	groupBuyMainInstall(t, buy, info, engine)
	installed = true
	_, _ = buy.routes.Render(context.Background(), httpapp.NativeGroupBuyPageView{})
	_, _ = info.routes.Render(context.Background(), httpapp.NativeGroupInfoPageView{})
	engine.GET(frontend.MoneyRulesPath, func(*gin.Context) {})
	rules = true
	_, _ = info.routes.Render(context.Background(), httpapp.NativeGroupInfoPageView{})
	if inspections != 4 {
		t.Fatal("actual constructor renderer context binding was not exercised", inspections)
	}
}
