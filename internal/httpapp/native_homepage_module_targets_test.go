package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

type homepageRankRulesTargetTestSource struct {
	calls *int
	fail  bool
}

func (s homepageRankRulesTargetTestSource) ResolveNativeHomepageModuleTarget(_ context.Context, raw string, page frontend.PageContext) (string, error) {
	*s.calls++
	if s.fail {
		return "", errors.New("actual capability refused")
	}
	path, owned := nativeHomepageRankRulesModulePath(raw)
	// This fixture owns only ranking and money. The separately installed
	// member-rule family must still be refused by this narrower test owner.
	if !owned || path != frontend.BookRankPath && path != frontend.MoneyRulesPath {
		return "", ErrNativeHomepagePending
	}
	return path + "?siteid=" + page.SiteID + "&classid=" + page.ClassID, nil
}

func TestNativeHomepageRankRulesModuleCapabilityIsOptionalAndNarrow(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
	s := NativeHomepageService{}
	if _, _, err := s.moduleTarget("bbs/Book_List_Rank.aspx", page); err == nil {
		t.Fatal("absent capability activated ranking")
	}
	calls := 0
	s.ModuleTargets = homepageRankRulesTargetTestSource{calls: &calls}
	got, external, err := s.moduleTarget("bbs/Book_List_Rank.aspx", page)
	if err != nil || external != "" || !strings.HasPrefix(got, frontend.BookRankPath+"?") || calls != 1 {
		t.Fatal("real target source not reached")
	}
	if _, _, err := s.moduleTarget("bbs/toXunZhangInfo.aspx", page); err == nil || calls != 2 {
		t.Fatal("child capability widened")
	}
	s.ModuleTargets = homepageRankRulesTargetTestSource{calls: &calls, fail: true}
	if got, _, err := s.moduleTarget("bbs/toMoneyInfo.aspx", page); err == nil || got != "" {
		t.Fatal("refused capability fell back")
	}
}

func TestNativeHomepageRankRulesStoredAnchorUsesOnlyActualCapability(t *testing.T) {
	page := nativeHomepageTestPage()
	calls := 0
	s := NativeHomepageService{HTTPStart: "/", ModuleTargets: homepageRankRulesTargetTestSource{calls: &calls}}
	class := auth.ClassInfo{ClassID: 0, UserID: 1000, Introduce: `<a href="bbs/Book_List_Rank.aspx">Rank</a><a href="bbs/toMoneyInfo.aspx">Rules</a><a href="bbs/toXunZhangInfo.aspx">Medal</a>`}
	content, err := s.content(page, class, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "Actual", Content: content}); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	if calls != 3 || !strings.Contains(body, "Rank") || !strings.Contains(body, "Rules") {
		t.Fatal("rank/rules source anchors not reached")
	}
	if !strings.Contains(body, frontend.BookRankPath+"?") || !strings.Contains(body, frontend.MoneyRulesPath+"?") {
		t.Fatal("actual rank/rules HTML targets missing from display")
	}
	if strings.Contains(body, "toXunZhangInfo.html") {
		t.Fatal("unimplemented medal child active")
	}
	if !strings.Contains(body, "Medal") || strings.Contains(body, ".aspx") {
		t.Fatal("unknown original child label lost or old route leaked")
	}
	if _, owned := nativeHomepageRankRulesModulePath("https://foreign.invalid/bbs/book_list_rank.html"); owned {
		t.Fatal("foreign source owned")
	}
}

type homepageAuthorizationTargetTestSource struct {
	calls *int
	fail  bool
}

func (s homepageAuthorizationTargetTestSource) ResolveNativeHomepageModuleTarget(_ context.Context, raw string, _ frontend.PageContext) (string, error) {
	*s.calls++
	path, owned := nativeHomepageModulePath(raw)
	if s.fail || !owned || path != frontend.LicenseGeneratorPath {
		return "", ErrNativeHomepagePending
	}
	u, _ := url.Parse(raw)
	u.Path = path
	return u.String(), nil
}

func TestNativeHomepageAuthorizationDescriptorIsNarrowAndOwnerDependent(t *testing.T) {
	for _, raw := range []string{"sms.aspx", "/SMS.aspx", "/sms.html?siteid=1000&sid="} {
		if path, owned := nativeHomepageModulePath(raw); !owned || path != frontend.LicenseGeneratorPath {
			t.Fatal("original standalone descriptor missed the owner seam", raw)
		}
	}
	for _, raw := range []string{"https://foreign.invalid/sms.aspx", "//foreign.invalid/sms.html", "/%73ms.aspx", "/sms.html#fragment", "/admin/sms.html", "/sms_close.aspx"} {
		if _, owned := nativeHomepageModulePath(raw); owned {
			t.Fatal("standalone license descriptor captured another scope", raw)
		}
	}
	if target, _, err := (NativeHomepageService{}).moduleTarget("/sms.aspx", frontend.PageContext{SiteID: "1000"}); target != "" || err == nil {
		t.Fatal("descriptor alone invented an installed owner", target, err)
	}
}

func TestNativeHomepageAuthorizationStoredMenuKeepsDisplayAndRefusedOwnerPending(t *testing.T) {
	page := nativeHomepageTestPage()
	class := auth.ClassInfo{ClassID: 0, UserID: 1000, Introduce: `<div class="index-nav"><a href="/sms.aspx?siteid=1000&amp;sid="><span class="authorization-icon">A</span>Authorization</a><span>after-label</span></div>`}
	calls := 0
	for _, active := range []bool{false, true} {
		service := NativeHomepageService{HTTPStart: "/", ModuleTargets: homepageAuthorizationTargetTestSource{calls: &calls, fail: !active}}
		content, err := service.content(page, class, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "Original", Content: content}); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		if !strings.Contains(body, `class="index-nav"`) || !strings.Contains(body, `<span class="authorization-icon">A</span>Authorization`) || !strings.Contains(body, "after-label") || strings.Contains(body, ".aspx") {
			t.Fatal("owner wiring changed original source display or leaked ASPX", body)
		}
		if active != strings.Contains(body, `href="/sms.html?siteid=1000&amp;sid="`) || active == strings.Contains(body, "native-module-pending") {
			t.Fatal("refused owner became active or real owner stayed pending", body)
		}
	}
	if calls != 2 {
		t.Fatal("stored original anchor bypassed the actual owner seam", calls)
	}
}
