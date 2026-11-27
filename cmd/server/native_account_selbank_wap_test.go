package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

// Test-local registrar ownership witnesses are never used by main. No test
// invokes HTTP, SQL, merchant loading or the payment provider.
type nativeSelBankWAPMainTestService struct{}

func (nativeSelBankWAPMainTestService) ResolveNativeSelBankWAP(context.Context, *http.Request) (frontend.NativeSelBankWAPResult, error) {
	return frontend.NativeSelBankWAPResult{}, errors.New("test does not execute page requests")
}

type nativeSelBankWAPMainTestChild struct {
	engine *gin.Engine
	path   string
}

func (s nativeSelBankWAPMainTestChild) nativeSelBankWAPOwns(engine *gin.Engine, path string) bool {
	return engine == s.engine && path == s.path
}

func nativeSelBankWAPMainTestRegistrar(t *testing.T) (*nativeAccountSelBankWAPRegistrar, *gin.Engine) {
	t.Helper()
	front, err := frontend.NewNativeSelBankWAPFrontend(nativeSelBankWAPMainTestService{})
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	for _, path := range []string{frontend.LoginPath, frontend.MyFilePath} {
		engine.GET(path, func(*gin.Context) {})
		engine.POST(path, func(*gin.Context) {})
	}
	return &nativeAccountSelBankWAPRegistrar{front: front}, engine
}

func TestNativeSelBankWAPMainMountsGETPOSTAndCSSOnce(t *testing.T) {
	r, engine := nativeSelBankWAPMainTestRegistrar(t)
	if r.active() {
		t.Fatal("unmounted selector advertised")
	}
	if err := r.RegisterNativeRoutes(engine); err != nil || !r.active() || r.engine != engine || !nativeAccountMessageRoutePair(engine, frontend.NativeSelBankWAPPath) || !nativeAccountRankRulesGET(engine, frontend.NativeSelBankWAPStylesheetPath) {
		t.Fatalf("selector family did not mount: %v", err)
	}
	before := len(engine.Routes())
	if err := r.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != before {
		t.Fatal("re-register changed the engine")
	}
	for _, route := range engine.Routes() {
		if route.Path == "/chinabank_wap/selbank_wap.aspx" {
			t.Fatal("ASPX compatibility route registered")
		}
	}
}

func TestNativeSelBankWAPMainDummyRouteAloneIsNotChildOwner(t *testing.T) {
	r, engine := nativeSelBankWAPMainTestRegistrar(t)
	engine.GET("/chinabank_wap/alipay_wap_web.html", func(*gin.Context) {})
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/chinabank_wap/alipay_wap_web.html", "/chinabank_wap/alipay_wap.html", "/chinabank_wap/myinfo.html", "/chinabank_wap/selfpay_wap.html"} {
		got, err := r.NativeSelBankWAPChildMounted(context.Background(), path)
		if err != nil || got {
			t.Fatalf("route without real composition owner admitted: %s %v", path, err)
		}
	}
}

func TestNativeSelBankWAPMainOwnersAreExactPathAndFinalEngine(t *testing.T) {
	r, engine := nativeSelBankWAPMainTestRegistrar(t)
	web, wap, yeepay := "/chinabank_wap/alipay_wap_web.html", "/chinabank_wap/alipay_wap.html", "/chinabank_wap/myinfo.html"
	engine.GET(web, func(*gin.Context) {})
	engine.GET(wap, func(*gin.Context) {})
	engine.POST(yeepay, func(*gin.Context) {})
	r.children = []nativeAccountSelBankWAPChildOwner{
		nativeSelBankWAPMainTestChild{engine: engine, path: web},
		nativeSelBankWAPMainTestChild{engine: gin.New(), path: wap},
		nativeSelBankWAPMainTestChild{engine: engine, path: yeepay},
	}
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path string
		want bool
	}{{web, true}, {wap, false}, {yeepay, false}, {"/chinabank_wap/selfpay_wap.html", false}} {
		got, err := r.NativeSelBankWAPChildMounted(context.Background(), test.path)
		if err != nil || got != test.want {
			t.Fatalf("owner path=%s got=%v err=%v", test.path, got, err)
		}
	}
}

type nativeSelBankWAPMainTestUpstream struct {
	myfileKeys []string
	homePaths  []string
}

func (s *nativeSelBankWAPMainTestUpstream) ResolveNativeMyFileTarget(_ context.Context, r httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	s.myfileKeys = append(s.myfileKeys, r.Key)
	return httpapp.NativeMyFileResolvedTarget{URL: "/upstream.html?siteid=1000"}, nil
}

func (s *nativeSelBankWAPMainTestUpstream) ResolveNativeHomepageModuleTarget(_ context.Context, raw string, _ frontend.PageContext) (string, error) {
	s.homePaths = append(s.homePaths, raw)
	return "/upstream.html?siteid=1000", nil
}

func TestNativeSelBankWAPMainMyFilePreservesEveryUpstreamAndCanonicalSite(t *testing.T) {
	upstream := &nativeSelBankWAPMainTestUpstream{}
	var r *nativeAccountSelBankWAPRegistrar
	targets := nativeAccountSelBankWAPMyFileTargets{Owner: &r, Upstream: upstream}
	request := httpapp.NativeMyFileTargetRequest{Key: "rmb-recharge", SiteID: 1000, UserID: 1001, Parameters: url.Values{"siteid": {"1000"}}}
	got, err := targets.ResolveNativeMyFileTarget(context.Background(), request)
	if err != nil || got.URL != "" || got.PendingReason == "" {
		t.Fatal("unmounted selector became a clickable target")
	}
	var engine *gin.Engine
	r, engine = nativeSelBankWAPMainTestRegistrar(t)
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	got, err = targets.ResolveNativeMyFileTarget(context.Background(), request)
	if err != nil || got.URL != "/chinabank_wap/selbank_wap.html?siteid=1000" || got.PendingReason != "" {
		t.Fatalf("real selector target missing: %v", err)
	}
	for _, key := range []string{"identity-buy", "profile", "album", "mail", "level-rules", "money-buy"} {
		request.Key = key
		got, err = targets.ResolveNativeMyFileTarget(context.Background(), request)
		if err != nil || got.URL != "/upstream.html?siteid=1000" || upstream.myfileKeys[len(upstream.myfileKeys)-1] != key {
			t.Fatal("selector wrapper dropped an upstream family")
		}
	}
	request.Key = "rmb-recharge"
	for _, parameters := range []url.Values{{"siteid": {"1000", "1000"}}, {"siteid": {"9999"}}, {"siteid": {"1000"}, "sid": {"secret"}}, {"siteid": {"1000"}, "classid": {"0"}}} {
		request.Parameters = parameters
		if _, err := targets.ResolveNativeMyFileTarget(context.Background(), request); err == nil {
			t.Fatal("selector accepted non-source context")
		}
	}
}

func TestNativeSelBankWAPMainHomepageMigrationRetainsUpstream(t *testing.T) {
	r, engine := nativeSelBankWAPMainTestRegistrar(t)
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	upstream := &nativeSelBankWAPMainTestUpstream{}
	targets := nativeAccountSelBankWAPHomepageTargets{Owner: &r, Upstream: upstream}
	page := frontend.PageContext{SiteID: "1000"}
	for _, raw := range []string{"chinabank_WAP/SelBank_WAP.aspx", "/chinabank_wap/selbank_wap.html?siteid=1000"} {
		got, err := targets.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
		if err != nil || got != "/chinabank_wap/selbank_wap.html?siteid=1000" {
			t.Fatalf("source navigation migration=%q err=%v", raw, err)
		}
	}
	for _, raw := range []string{"/games/index.html?siteid=1000", "/bbs/togroupbuy.html?siteid=1000", "/member/top.html?siteid=1000"} {
		got, err := targets.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
		if err != nil || got != "/upstream.html?siteid=1000" || upstream.homePaths[len(upstream.homePaths)-1] != raw {
			t.Fatal("homepage upstream chain replaced")
		}
	}
	for _, raw := range []string{"/chinabank_wap/selbank_wap.html?siteid=9999", "/chinabank_wap/selbank_wap.html?siteid=1000&sid=secret", "/chinabank_wap/selbank_wap.html?siteid=1000&siteid=1000", "https://example.test/chinabank_wap/selbank_wap.html"} {
		if _, err := targets.ResolveNativeHomepageModuleTarget(context.Background(), raw, page); err == nil {
			t.Fatal("non-source selector navigation admitted")
		}
	}
}
