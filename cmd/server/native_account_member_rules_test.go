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

type memberRulesMainFixture struct{}

func (memberRulesMainFixture) LoadMemberTimeRulesPage(context.Context, *http.Request) (frontend.MemberTimeRulesResult, error) {
	return frontend.MemberTimeRulesResult{}, errors.New("fixture is not an account service")
}
func (memberRulesMainFixture) LoadMemberLevelRulesPage(context.Context, *http.Request) (frontend.MemberLevelRulesResult, error) {
	return frontend.MemberLevelRulesResult{}, errors.New("fixture is not an account service")
}
func (memberRulesMainFixture) LoadMemberMedalRulesPage(context.Context, *http.Request) (frontend.MemberMedalRulesResult, error) {
	return frontend.MemberMedalRulesResult{}, errors.New("fixture is not an account service")
}

func memberRulesMainRegistered(t *testing.T) *nativeAccountMemberRulesRegistrar {
	t.Helper()
	f, err := frontend.NewMemberRulesFrontend(memberRulesMainFixture{}, memberRulesMainFixture{}, memberRulesMainFixture{})
	if err != nil {
		t.Fatal(err)
	}
	r := &nativeAccountMemberRulesRegistrar{front: f}
	e := gin.New()
	e.GET(frontend.MyFilePath, func(*gin.Context) {})
	e.GET("/bbs/togroupinfo.html", func(*gin.Context) {})
	if err := r.RegisterNativeRoutes(e); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNativeAccountMemberRulesCapabilitiesRequireActualRegisteredOwners(t *testing.T) {
	r := memberRulesMainRegistered(t)
	for _, path := range nativeAccountMemberRulesPaths {
		ok, err := r.NativeMemberRulesTargetInstalled(context.Background(), path)
		if err != nil || !ok {
			t.Fatal(path, ok, err)
		}
	}
	if ok, _ := r.NativeMemberRulesTargetInstalled(context.Background(), "/bbs/tolvlinfo.aspx"); ok {
		t.Fatal("legacy alias registered")
	}
	if err := r.RegisterNativeRoutes(r.engine); err == nil {
		t.Fatal("same registrar reused")
	}
	r.engine.POST(frontend.MemberLevelRulesPath, func(*gin.Context) {})
	if r.active() {
		t.Fatal("unexpected method retained capability")
	}
}

func TestNativeAccountMemberRulesMyFileKeepsOriginalSiteOnlyParameters(t *testing.T) {
	r := memberRulesMainRegistered(t)
	targets := nativeAccountMemberRulesMyFileTargets{Rules: &r}
	for key, path := range map[string]string{"level-rules": frontend.MemberLevelRulesPath, "medal-rules": frontend.MemberMedalRulesPath, "online-time": frontend.MemberTimeRulesPath} {
		request := httpapp.NativeMyFileTargetRequest{Key: key, SiteID: 1000, UserID: 1001, Parameters: url.Values{"siteid": {"1000"}}}
		got, err := targets.ResolveNativeMyFileTarget(context.Background(), request)
		if err != nil || got.URL != path+"?siteid=1000" || got.PendingReason != "" {
			t.Fatal(got, err)
		}
		request.Parameters.Set("sid", "fixture-token")
		if _, err := targets.ResolveNativeMyFileTarget(context.Background(), request); err == nil {
			t.Fatal("invented identity query accepted")
		}
	}
}

func TestNativeAccountMemberRulesHomepageMappingIsNarrowAndDoesNotInventIdentity(t *testing.T) {
	r := memberRulesMainRegistered(t)
	s := nativeAccountMemberRulesHomepageTargets{Rules: &r}
	page := frontend.PageContext{SiteID: "1000", ClassID: "9", Lang: "0"}
	got, err := s.ResolveNativeHomepageModuleTarget(context.Background(), "/bbs/toXunZhangInfo.aspx?siteid=1000", page)
	if err != nil || got != frontend.MemberMedalRulesPath+"?siteid=1000" {
		t.Fatal(got, err)
	}
	for _, raw := range []string{"https://elsewhere.test/bbs/totimeinfo.aspx", "/bbs/totimeinfo.aspx?siteid=9999", "/bbs/totimeinfo.aspx?siteid=1000&sid=unverified", "/bbs/totimeinfo.aspx?siteid=1000&siteid=1000"} {
		if _, err := s.ResolveNativeHomepageModuleTarget(context.Background(), raw, page); err == nil {
			t.Fatal(raw)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.ResolveNativeHomepageModuleTarget(ctx, "/bbs/totimeinfo.aspx", page); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNativeAccountMemberRulesUninstalledOwnerDoesNotPublishTargets(t *testing.T) {
	r := &nativeAccountMemberRulesRegistrar{}
	got, err := (nativeAccountMemberRulesMyFileTargets{Rules: &r}).ResolveNativeMyFileTarget(context.Background(), httpapp.NativeMyFileTargetRequest{Key: "online-time", SiteID: 1000, UserID: 1001, Parameters: url.Values{"siteid": {"1000"}}})
	if err != nil || got.URL != "" || got.PendingReason == "" {
		t.Fatal(got, err)
	}
	if ok, err := r.NativeMemberRulesTargetInstalled(context.Background(), frontend.MemberTimeRulesPath); err != nil || ok {
		t.Fatal(ok, err)
	}
}
