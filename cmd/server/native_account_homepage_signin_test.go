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

type homepageSigninMainTestService struct{ calls *int }

func (s homepageSigninMainTestService) ResolveSigninPage(context.Context, *http.Request) (frontend.SigninResult, error) {
	(*s.calls)++
	return frontend.SigninResult{}, errors.New("actual page service must not run during target lookup")
}

func homepageSigninMainTestRegistrar(t *testing.T, calls *int) *nativeAccountHomepageSigninRegistrar {
	t.Helper()
	front, err := frontend.NewSigninFrontend(homepageSigninMainTestService{calls: calls})
	if err != nil {
		t.Fatal(err)
	}
	r, err := newNativeAccountHomepageSigninRegistrar(front)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNativeHomepageSigninMainRequiresActualFrontendAndMountedOwner(t *testing.T) {
	if _, err := newNativeAccountHomepageSigninRegistrar(nil); err == nil {
		t.Fatal("nil actual frontend accepted")
	}
	calls := 0
	r := homepageSigninMainTestRegistrar(t, &calls)
	page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
	if got, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "Signin/Signin.aspx", page); err == nil || got != "" {
		t.Fatal("unmounted signin capability active")
	}
	combined := nativeAccountCombinedHomepageTargets{Signin: &r}
	if got, err := combined.ResolveNativeHomepageModuleTarget(context.Background(), "Signin/Signin.aspx", page); err == nil || got != "" {
		t.Fatal("composite bypassed owner admission")
	}
	if err := r.RegisterNativeRoutes(nil); err == nil || r.active() {
		t.Fatal("nil engine accepted")
	}
	if calls != 0 {
		t.Fatal("target lookup executed actual signin page")
	}
}

func TestNativeHomepageSigninMainRegistersStandaloneAndSharedExactPair(t *testing.T) {
	for _, shared := range []bool{false, true} {
		calls := 0
		r := homepageSigninMainTestRegistrar(t, &calls)
		engine := rankRulesMainTestEngine()
		if shared {
			rank := rankRulesMainTestRegistrar(t)
			if err := rank.RegisterNativeRoutes(engine); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
		if !r.active() || !nativeAccountHomepageSigninPair(engine) {
			t.Fatal("actual signin GET/POST pair missing")
		}
		before := len(engine.Routes())
		if err := r.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != before {
			t.Fatal("registrar replay committed routes")
		}
		page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
		if got, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "Signin/Signin.aspx?Action=index", page); err != nil || got == "" {
			t.Fatal("mounted capability unavailable")
		}
		if calls != 0 {
			t.Fatal("registration/menu lookup performed signup/signin business")
		}
	}
}

func TestNativeHomepageSigninMainRejectsPartialForeignAndCollidingOwners(t *testing.T) {
	noop := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	for _, fixture := range []string{"partial", "foreign", "asset-post", "signin-get", "signin-post", "signin-put", "wildcard"} {
		calls := 0
		r := homepageSigninMainTestRegistrar(t, &calls)
		engine := gin.New()
		switch fixture {
		case "partial":
			engine.GET(frontend.StylesheetPath, noop)
		case "foreign":
			for _, path := range []string{frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath} {
				engine.GET(path, noop)
			}
		case "asset-post":
			engine.POST(frontend.StylesheetPath, noop)
		case "signin-get":
			engine.GET(frontend.SigninPath, noop)
		case "signin-post":
			engine.POST(frontend.SigninPath, noop)
		case "signin-put":
			engine.PUT(frontend.SigninPath, noop)
		case "wildcard":
			engine.GET("/signin/*rest", noop)
		}
		before := len(engine.Routes())
		if err := r.RegisterNativeRoutes(engine); err == nil || r.active() || len(engine.Routes()) != before {
			t.Fatalf("rejected fixture committed fallback: %s", fixture)
		}
		if calls != 0 {
			t.Fatal("registration called page service")
		}
	}
}

func TestNativeHomepageSigninMainPreservesCasedDispatchAndRawValues(t *testing.T) {
	calls := 0
	r := homepageSigninMainTestRegistrar(t, &calls)
	if err := r.RegisterNativeRoutes(gin.New()); err != nil {
		t.Fatal(err)
	}
	page := frontend.PageContext{SiteID: "1000", ClassID: "7"}
	raw := "Signin/Signin.aspx?Action=Page&Mod=New&Mod2=del&id=00042&page=0&getTotal=-1"
	got, err := r.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil || u.Path != frontend.SigninPath {
		t.Fatal("stored signin path did not become native HTML")
	}
	for key, expected := range map[string]string{"siteid": "1000", "classid": "7", "Action": "Page", "Mod": "New", "Mod2": "del", "id": "00042", "page": "0", "getTotal": "-1"} {
		if u.Query().Get(key) != expected {
			t.Fatalf("dispatch/numeric spelling changed: %s", key)
		}
	}
	if u.Query().Has("sid") {
		t.Fatal("missing SID invented")
	}
	for _, pair := range [][2]string{{"index", "Signin"}, {"Rules", ""}, {"Admin", "InfoSet"}, {"Admin", "CoinSet"}, {"Admin", "OtherSet"}, {"Page", "FengYun"}, {"INDEX", "new"}} {
		query := url.Values{"Action": {pair[0]}, "Mod": {pair[1]}}
		target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "signin/signin.html?"+query.Encode(), page)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := url.Parse(target)
		if err != nil || parsed.Query().Get("Action") != pair[0] || parsed.Query().Get("Mod") != pair[1] {
			t.Fatal("menu layer normalized or dispatched actual action")
		}
	}
	for _, raw := range []string{"signin/signin.aspx?classid=8", "signin/signin.aspx?action=index", "signin/signin.aspx?mod=New"} {
		if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), raw, page); err != nil || target == "" {
			t.Fatal("original explicit destination/case-insensitive input refused", raw, err)
		}
	}
	for _, raw := range []string{
		"https://foreign.invalid/signin/signin.html", "//foreign.invalid/signin/signin.html",
		"signin/signin.aspx#other", "signin/%73ignin.html", "signin/signin.aspx?siteid=999",
		"signin/signin.aspx?classid=-8", "signin/signin.aspx?siteid=1000&siteid=1000",
		"signin/signin.aspx?Action=index&action=index", "signin/signin.aspx?Mod=New&mod=New", "signin/signin.aspx?Mod2=del&password=private",
		"signin/signin.aspx?backurl=" + url.QueryEscape("/myfile.html?siteid=999"),
		"signin/signin.aspx?backurl=" + url.QueryEscape("/signin/signin.html?siteid=1000&Action=index&backurl=/"),
		"signin/signin.aspx?backurl=" + url.QueryEscape("/bbs/book_list.html?siteid=1000"),
	} {
		if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), raw, page); err == nil || target != "" {
			t.Fatal("foreign/unowned scoped target accepted")
		}
	}
	if calls != 0 {
		t.Fatal("link resolution performed signin/delete transaction")
	}
}

func TestNativeHomepageSigninMainRequiresConfirmedMemberOnlyWhenSIDExists(t *testing.T) {
	calls := 0
	r := homepageSigninMainTestRegistrar(t, &calls)
	if err := r.RegisterNativeRoutes(gin.New()); err != nil {
		t.Fatal(err)
	}
	member := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "private-test-sid", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember}}
	for _, raw := range []string{
		"signin/signin.aspx?sid=private-test-sid&Action=index",
		"signin/signin.aspx?backurl=" + url.QueryEscape("/myfile.html?siteid=1000&sid=private-test-sid"),
		"signin/signin.aspx?backurl=" + url.QueryEscape("/signin/signin.html?siteid=1000&sid=private-test-sid&Action=Admin&Mod=CoinSet"),
	} {
		if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), raw, member); err != nil || target == "" {
			t.Fatal("exact confirmed member SID refused")
		}
	}
	for _, page := range []frontend.PageContext{
		{SiteID: "1000", ClassID: "0", SID: "-2-guest-marker", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountGuest}},
		{SiteID: "1000", ClassID: "0", SID: "private-test-sid"},
		{SiteID: "1000", ClassID: "0", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember}},
	} {
		for _, raw := range []string{
			"signin/signin.aspx?sid=" + url.QueryEscape(page.SID),
			"signin/signin.aspx?backurl=" + url.QueryEscape("/myfile.html?siteid=1000&sid="+url.QueryEscape(page.SID)),
		} {
			target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
			if page.SID == "" {
				if err != nil || target == "" {
					t.Fatal("noncredential empty direct or back SID refused", err)
				}
			} else if err == nil || target != "" {
				t.Fatal("guest/unknown nonempty direct or back SID accepted")
			}
		}
		got, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "signin/signin.aspx?Action=index", page)
		if err != nil || got == "" {
			t.Fatal("SID-absent link acquired member-only dependency")
		}
		u, err := url.Parse(got)
		if err != nil || u.Query().Has("sid") {
			t.Fatal("absent SID inserted")
		}
	}
	if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "signin/signin.aspx?sid=other", member); err == nil || target != "" {
		t.Fatal("nonmatching member SID accepted")
	}
	if calls != 0 {
		t.Fatal("SID link validation ran page business")
	}
}

func TestNativeHomepageSigninMainCompositeKeepsFinalRankAndOtherChildrenPending(t *testing.T) {
	calls := 0
	signin := homepageSigninMainTestRegistrar(t, &calls)
	rank := rankRulesMainTestRegistrar(t)
	engine := rankRulesMainTestEngine()
	if err := signin.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if err := rank.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	combined := nativeAccountCombinedHomepageTargets{RankRules: rank, Signin: &signin}
	page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
	for _, raw := range []string{"bbs/book_list_rank.aspx?stype=00&getTotal=-1&page=0", "bbs/tomoneyinfo.aspx?siteid=1000"} {
		want, wantErr := rank.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
		got, err := combined.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
		if err != nil || wantErr != nil || got != want {
			t.Fatal("composite changed GET/SID winner")
		}
	}
	for _, raw := range []string{"bbs/toXunZhangInfo.aspx", "chinabank_wap/RMBtoMoney.aspx", "money/bank.aspx", "register.aspx", "signin/unknown.aspx"} {
		if target, err := combined.ResolveNativeHomepageModuleTarget(context.Background(), raw, page); err == nil || target != "" {
			t.Fatal("third purpose widened into unrelated child")
		}
	}
	empty := nativeAccountCombinedHomepageTargets{}
	if target, err := empty.ResolveNativeHomepageModuleTarget(context.Background(), "bbs/tomoneyinfo.aspx", page); err == nil || target != "" {
		t.Fatal("nil rank dependency fell back")
	}
	if target, err := empty.ResolveNativeHomepageModuleTarget(context.Background(), "signin/signin.aspx", page); err == nil || target != "" {
		t.Fatal("nil signin dependency fell back")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if target, err := combined.ResolveNativeHomepageModuleTarget(ctx, "signin/signin.aspx", page); !errors.Is(err, context.Canceled) || target != "" {
		t.Fatal("canceled lookup accepted")
	}
	if target, err := combined.ResolveNativeHomepageModuleTarget(nil, "signin/signin.aspx", page); !errors.Is(err, httpapp.ErrNativeHomepagePending) || target != "" {
		t.Fatal("nil context accepted")
	}
	if calls != 0 {
		t.Fatal("composite performed business side effects")
	}
}
