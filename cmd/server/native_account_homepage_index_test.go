package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

type homepageVIPIndexTestPages struct{ calls int }

func (s *homepageVIPIndexTestPages) LoadHomepagePage(context.Context, *http.Request) (frontend.HomepageResult, error) {
	s.calls++
	return frontend.HomepageResult{}, errors.New("page must not run during target resolution")
}
func (s *homepageVIPIndexTestPages) LoadLoginPage(context.Context, *http.Request) (frontend.LoginResult, error) {
	s.calls++
	return frontend.LoginResult{}, errors.New("page must not run during target resolution")
}
func (s *homepageVIPIndexTestPages) LoadMyFilePage(context.Context, *http.Request) (frontend.MyFileResult, error) {
	s.calls++
	return frontend.MyFileResult{}, errors.New("page must not run during target resolution")
}
func (s *homepageVIPIndexTestPages) LoadLogoutPage(context.Context, *http.Request) (frontend.LogoutResult, error) {
	s.calls++
	return frontend.LogoutResult{}, errors.New("page must not run during target resolution")
}

type homepageVIPIndexTestClasses struct {
	row   *auth.ClassInfo
	err   error
	calls int
}

func (s *homepageVIPIndexTestClasses) GetClassInfo(ctx context.Context, site, class int64) (*auth.ClassInfo, error) {
	s.calls++
	if ctx == nil || site != 1000 || class != 910 {
		return nil, errors.New("selected site/class lookup changed")
	}
	return s.row, s.err
}

func homepageVIPIndexTestOwner(t *testing.T) (*nativeAccountHomepageIndexRegistrar, *homepageVIPIndexTestClasses, *homepageVIPIndexTestPages) {
	t.Helper()
	pages := &homepageVIPIndexTestPages{}
	front, err := frontend.NewSiteFrontend(pages, pages, pages, pages, nil)
	if err != nil {
		t.Fatal(err)
	}
	classes := &homepageVIPIndexTestClasses{row: &auth.ClassInfo{ClassID: 910, UserID: 1000, TypeID: 25, TypePath: "null/index.aspx", IsHidden: 1, Password: "original gate", NeedMoney: "original fee"}}
	owner, err := newNativeAccountHomepageIndexRegistrar(front, classes)
	if err != nil {
		t.Fatal(err)
	}
	return owner, classes, pages
}

func TestNativeHomepageVIPExistingIndexOwnerAndSameSiteClass(t *testing.T) {
	owner, classes, pages := homepageVIPIndexTestOwner(t)
	if _, err := newNativeAccountHomepageIndexRegistrar(nil, classes); err == nil {
		t.Fatal("missing existing frontend accepted")
	}
	if _, err := newNativeAccountHomepageIndexRegistrar(owner.front, nil); err == nil {
		t.Fatal("missing actual class source accepted")
	}
	combined := nativeAccountCombinedHomepageTargets{Index: &owner}
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "private identity remains absent"}
	if target, err := combined.ResolveNativeHomepageModuleTarget(context.Background(), "/wapindex-1000-910.html", page); target != "" || !errors.Is(err, httpapp.ErrNativeHomepagePending) || classes.calls != 0 {
		t.Fatal("unregistered generic index became a capability", target, err)
	}
	engine := rankRulesMainTestEngine()
	if err := owner.RegisterNativeRoutes(engine); err != nil || !nativeAccountHomepageIndexPair(engine) {
		t.Fatal("existing actual site frontend was not registered", err)
	}
	for _, route := range engine.Routes() {
		if strings.Contains(route.Path, ".aspx") || route.Path == "/wapindex-1000-910.html" {
			t.Fatal("new legacy or SEO serving route added", route.Path)
		}
	}
	before := *classes.row
	target, err := combined.ResolveNativeHomepageModuleTarget(context.Background(), "/wapindex-1000-910.html", page)
	u, parseErr := url.Parse(target)
	if err != nil || parseErr != nil || u.Path != frontend.HomepagePath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "910" || len(u.Query()) != 2 || classes.calls != 1 || pages.calls != 0 || *classes.row != before {
		t.Fatal("SEO target did not retain exact site/class and original admission state", target, err)
	}
	count := len(engine.Routes())
	if err := owner.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != count {
		t.Fatal("registration replay changed the existing route graph")
	}
}

func TestNativeHomepageVIPRejectsUnownedOrAlteredIndexTargets(t *testing.T) {
	owner, classes, pages := homepageVIPIndexTestOwner(t)
	engine := rankRulesMainTestEngine()
	if err := owner.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
	for _, raw := range []string{"wapindex-1000-910.html", "/wapindex-01000-910.html", "/wapindex-1000-0910.html", "/wapindex-1000-911.html", "/wapindex-1001-910.html", "/WAPINDEX-1000-910.HTML", "/wapindex-%31%30%30%30-910.html", "/wapindex-1000-910.html?", "/wapindex-1000-910.html?siteid=1001", "/wapindex-1000-910.html?sid=private", "/wapindex-1000-910.html#fragment", "https://foreign.invalid/wapindex-1000-910.html", "//foreign.invalid/wapindex-1000-910.html", " /wapindex-1000-910.html", "/wapindex-1000-910.html\n"} {
		if target, err := owner.ResolveNativeHomepageModuleTarget(context.Background(), raw, page); target != "" || err == nil || classes.calls != 0 {
			t.Fatal("altered SEO target reached the class source", raw, target, err)
		}
	}
	for _, altered := range []frontend.PageContext{{SiteID: "1001", ClassID: "0"}, {SiteID: "01000", ClassID: "0"}, {SiteID: "1000", ClassID: "00"}, {SiteID: "1000", ClassID: "-1"}, {SiteID: "1000", ClassID: ""}} {
		if target, err := owner.ResolveNativeHomepageModuleTarget(context.Background(), "/wapindex-1000-910.html", altered); target != "" || err == nil || classes.calls != 0 {
			t.Fatal("noncanonical or different selected scope reached the class source", altered, target, err)
		}
	}
	for _, row := range []*auth.ClassInfo{nil, {ClassID: 910, UserID: 1001, TypeID: 25, TypePath: "null/index.aspx"}, {ClassID: 911, UserID: 1000, TypeID: 25, TypePath: "null/index.aspx"}, {ClassID: 910, UserID: 1000, TypeID: 16, TypePath: "null/index.aspx"}, {ClassID: 910, UserID: 1000, TypeID: 25, TypePath: "bbs/index.aspx"}, {ClassID: 910, UserID: 1000, TypeID: 25, TypePath: "Signin/index.aspx"}} {
		classes.row = row
		if target, err := owner.ResolveNativeHomepageModuleTarget(context.Background(), "/wapindex-1000-910.html", page); target != "" || !errors.Is(err, httpapp.ErrNativeHomepagePending) {
			t.Fatal("missing, foreign or noncontainer actual class was admitted", row, target, err)
		}
	}
	sentinel := errors.New("actual class source failed")
	classes.err = sentinel
	if target, err := owner.ResolveNativeHomepageModuleTarget(context.Background(), "/wapindex-1000-910.html", page); target != "" || !errors.Is(err, sentinel) {
		t.Fatal("actual class failure was replaced with success", target, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := classes.calls
	if target, err := owner.ResolveNativeHomepageModuleTarget(ctx, "/wapindex-1000-910.html", page); target != "" || !errors.Is(err, context.Canceled) || classes.calls != before {
		t.Fatal("canceled target resolution reached storage", target, err)
	}
	engine.PUT(frontend.HomepagePath, func(*gin.Context) {})
	if target, err := owner.ResolveNativeHomepageModuleTarget(context.Background(), "/wapindex-1000-910.html", page); target != "" || err == nil || classes.calls != before || pages.calls != 0 {
		t.Fatal("changed actual owner or metadata lookup executed a page", target, err)
	}
}
