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
	"kelin-go/internal/repository"
)

type rankRulesMainTestService struct{}

func (rankRulesMainTestService) LoadBookRankPage(context.Context, *http.Request) (frontend.BookRankResult, error) {
	return frontend.BookRankResult{}, errors.New("test service not loaded")
}
func (rankRulesMainTestService) LoadMoneyRulesPage(context.Context, *http.Request) (frontend.MoneyRulesResult, error) {
	return frontend.MoneyRulesResult{}, errors.New("test service not loaded")
}
func rankRulesMainTestEngine() *gin.Engine {
	r := gin.New()
	r.GET(frontend.MemberUserInfoPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	r.POST(frontend.MemberUserInfoPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	// The frozen real BookList frontend is GET-only, not a fabricated POST pair.
	r.GET(frontend.BookListPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	return r
}
func rankRulesMainTestRegistrar(t *testing.T) *nativeAccountHomepageRankRulesRegistrar {
	t.Helper()
	r, err := newNativeAccountHomepageRankRulesRegistrar(rankRulesMainTestService{}, rankRulesMainTestService{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNativeRankRulesMainRequiresConfiguredFactoryInputs(t *testing.T) {
	if _, err := nativeAccountHomepageRankRulesRoutes(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}); err == nil {
		t.Fatal("missing real inputs accepted")
	}
	if _, err := newNativeAccountHomepageRankRulesRegistrar(nil, rankRulesMainTestService{}); err == nil {
		t.Fatal("missing ranking service accepted")
	}
	if _, err := newNativeAccountHomepageRankRulesRegistrar(rankRulesMainTestService{}, nil); err == nil {
		t.Fatal("missing rules service accepted")
	}
}

func TestNativeRankRulesMainPublishesOnlyTwoRealGETRegistrations(t *testing.T) {
	r := rankRulesMainTestRegistrar(t)
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "private-test-sid"}
	if _, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "bbs/Book_List_Rank.aspx", page); err == nil {
		t.Fatal("unmounted capability active")
	}
	engine := rankRulesMainTestEngine()
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if !r.active() || !nativeAccountRankRulesGET(engine, frontend.BookRankPath) || !nativeAccountRankRulesGET(engine, frontend.MoneyRulesPath) {
		t.Fatal("GET family not installed")
	}
	if err := r.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("registration replay accepted")
	}
	for _, route := range engine.Routes() {
		if (route.Path == frontend.BookRankPath || route.Path == frontend.MoneyRulesPath) && route.Method != http.MethodGet {
			t.Fatal("new mutation method")
		}
	}
}

func TestNativeRankRulesMainRejectsMissingPairsAndPartialSharedAssets(t *testing.T) {
	r := rankRulesMainTestRegistrar(t)
	if err := r.RegisterNativeRoutes(gin.New()); err == nil || r.active() {
		t.Fatal("missing profile/posts pairs accepted")
	}
	missingGET := gin.New()
	missingGET.GET(frontend.MemberUserInfoPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	missingGET.POST(frontend.MemberUserInfoPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	missingGET.POST(frontend.BookListPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	if err := r.RegisterNativeRoutes(missingGET); err == nil || r.active() {
		t.Fatal("posts POST-only shape accepted")
	}
	foreignMethod := rankRulesMainTestEngine()
	foreignMethod.POST(frontend.BookListPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	if err := r.RegisterNativeRoutes(foreignMethod); err == nil || r.active() {
		t.Fatal("foreign posts method accepted")
	}
	engine := rankRulesMainTestEngine()
	engine.GET(frontend.StylesheetPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	if err := r.RegisterNativeRoutes(engine); err == nil || r.active() {
		t.Fatal("partial/foreign shared assets accepted")
	}
	if nativeAccountRankRulesGET(engine, frontend.BookRankPath) || nativeAccountRankRulesGET(engine, frontend.MoneyRulesPath) {
		t.Fatal("fallback installed rejected routes")
	}
}

func TestNativeRankRulesMainPreservesRawQueryAndConfirmedScope(t *testing.T) {
	r := rankRulesMainTestRegistrar(t)
	if err := r.RegisterNativeRoutes(rankRulesMainTestEngine()); err != nil {
		t.Fatal(err)
	}
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "private-test-sid"}
	got, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "bbs/Book_List_Rank.aspx?stype=00&getTotal=-1&page=0", page)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil || u.Path != frontend.BookRankPath || u.Query().Get("stype") != "00" || u.Query().Get("getTotal") != "-1" || u.Query().Get("page") != "0" || u.Query().Has("sid") {
		t.Fatal("source spelling or absent SID rewritten")
	}
	for _, raw := range []string{
		"https://foreign.invalid/bbs/book_list_rank.html", "//foreign.invalid/bbs/book_list_rank.html",
		"bbs/book_list_rank.aspx?siteid=999", "bbs/book_list_rank.aspx?siteid=1000&siteid=1000",
		"bbs/book_list_rank.aspx?sid=foreign", "bbs/book_list_rank.aspx?password=private",
		"bbs/book_list_rank.aspx?backurl=%2Fmyfile.html%3Fsiteid%3D999",
		"bbs/tomoneyinfo.aspx?stype=0", "bbs/book_list_rank.aspx#foreign",
		"bbs/toXunZhangInfo.aspx", "chinabank_wap/RMBtoMoney.aspx",
	} {
		if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), raw, page); err == nil || target != "" {
			t.Fatal("foreign/unimplemented target accepted")
		}
	}
}

type rankRulesMainTestUpstream struct {
	request *httpapp.NativeMyFileTargetRequest
}

func (s rankRulesMainTestUpstream) ResolveNativeMyFileTarget(_ context.Context, request httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	*s.request = request
	return httpapp.NativeMyFileResolvedTarget{PendingReason: "unimplemented upstream child"}, nil
}

func TestNativeRankRulesMainOnlyActivatesOriginalMoneyRulesMenu(t *testing.T) {
	r := rankRulesMainTestRegistrar(t)
	var seen httpapp.NativeMyFileTargetRequest
	targets := nativeAccountHomepageRankRulesTargets{Owner: &r, Upstream: rankRulesMainTestUpstream{request: &seen}}
	request := httpapp.NativeMyFileTargetRequest{Key: "money-rules", SiteID: 1000, UserID: 123, Parameters: url.Values{"siteid": {"1000"}}}
	if target, err := targets.ResolveNativeMyFileTarget(context.Background(), request); err != nil || target.URL != "" || target.PendingReason == "" {
		t.Fatal("unmounted menu active")
	}
	if err := r.RegisterNativeRoutes(rankRulesMainTestEngine()); err != nil {
		t.Fatal(err)
	}
	target, err := targets.ResolveNativeMyFileTarget(context.Background(), request)
	if err != nil || target.URL != frontend.MoneyRulesPath+"?siteid=1000" {
		t.Fatal("original site-only rules target changed")
	}
	for _, key := range []string{"signin", "money-buy", "money-transfer", "money-bank", "level-rules", "medal-rules"} {
		request.Key = key
		target, err := targets.ResolveNativeMyFileTarget(context.Background(), request)
		if err != nil || target.URL != "" || seen.Key != key || seen.Parameters.Get("siteid") != "1000" {
			t.Fatal("unrelated upstream changed")
		}
	}
}

func TestNativeRankRulesMainRequiresMemberForAnySID(t *testing.T) {
	r := rankRulesMainTestRegistrar(t)
	if err := r.RegisterNativeRoutes(rankRulesMainTestEngine()); err != nil {
		t.Fatal(err)
	}
	member := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "private-test-sid", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember}}
	for _, raw := range []string{
		"bbs/book_list_rank.aspx?sid=private-test-sid",
		"bbs/tomoneyinfo.aspx?backurl=%2Fmyfile.html%3Fsiteid%3D1000%26sid%3Dprivate-test-sid",
	} {
		if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), raw, member); err != nil || target == "" {
			t.Fatal("confirmed member SID refused")
		}
	}
	for _, page := range []frontend.PageContext{
		{SiteID: "1000", ClassID: "0", SID: "-2-guest-marker", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountGuest}},
		{SiteID: "1000", ClassID: "0", SID: "-2-guest-marker"},
		{SiteID: "1000", ClassID: "0", SID: "", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember}},
	} {
		for _, raw := range []string{
			"bbs/book_list_rank.aspx?sid=" + url.QueryEscape(page.SID),
			"bbs/tomoneyinfo.aspx?backurl=" + url.QueryEscape("/myfile.html?siteid=1000&sid="+url.QueryEscape(page.SID)),
		} {
			if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), raw, page); err == nil || target != "" {
				t.Fatal("guest/absent/empty SID admitted")
			}
		}
		if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "bbs/book_list_rank.aspx?stype=00", page); err != nil || target == "" {
			t.Fatal("public route acquired invented SID dependency")
		}
	}
}
