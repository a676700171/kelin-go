package httpapp

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

type homepageVIPIndexTargetTestSource struct {
	calls int
	fail  bool
}

func (s *homepageVIPIndexTargetTestSource) ResolveNativeHomepageModuleTarget(_ context.Context, raw string, page frontend.PageContext) (string, error) {
	s.calls++
	if s.fail || raw != "/wapindex-1000-910.html" || page.SiteID != "1000" {
		return "", ErrNativeHomepagePending
	}
	return frontend.HomepagePath + "?classid=910&siteid=1000", nil
}

func TestNativeHomepageVIPStoredSEOReachesIndexCapability(t *testing.T) {
	page := nativeHomepageTestPage()
	class := auth.ClassInfo{ClassID: 0, UserID: 1000, Introduce: `<div class="index-nav"><a href="/wapindex-1000-910.html"><span class="vip-icon">V</span>VIP</a><a href="/sms.aspx">Authorization</a></div>`}
	service := NativeHomepageService{HTTPStart: "/"}
	content, err := service.content(page, class, nil)
	if err != nil {
		t.Fatal(err)
	}
	var before bytes.Buffer
	if err := frontend.RenderHomepage(&before, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "Original", Content: content}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(before.String(), `href="/wapindex.html?classid=910`) || !strings.Contains(before.String(), "VIP") {
		t.Fatal("absent capability hid the original label or admitted an active target")
	}
	owner := &homepageVIPIndexTargetTestSource{}
	service.ModuleTargets = owner
	content, err = service.content(page, class, nil)
	if err != nil {
		t.Fatal(err)
	}
	var after bytes.Buffer
	if err := frontend.RenderHomepage(&after, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "Original", Content: content}); err != nil {
		t.Fatal(err)
	}
	body := after.String()
	// Both known descriptors reach the owner; the VIP-only fixture still refuses SMS.
	if owner.calls != 2 || !strings.Contains(body, `href="/wapindex.html?classid=910&amp;siteid=1000"`) || !strings.Contains(body, `<span class="vip-icon">V</span>VIP</a>`) || !strings.Contains(body, "Authorization") || strings.Contains(body, `/sms.html`) || strings.Contains(body, `.aspx`) || strings.Contains(body, `href="/wapindex-1000-910.html"`) {
		t.Fatal("actual target changed source display/order or activated another pending service", body)
	}
}

func TestNativeHomepageVIPSEODecodingStaysExactAndPendingWithoutOwner(t *testing.T) {
	if path, owned := nativeHomepageModulePath("/wapindex-1000-910.html"); !owned || path != frontend.HomepagePath {
		t.Fatal("exact original SEO target did not reach the registered module seam")
	}
	for _, raw := range []string{"wapindex-1000-910.html", "/wapindex-01000-910.html", "/wapindex-1000-0910.html", "/wapindex-1000-911.html", "/wapindex-1001-910.html", "/WAPINDEX-1000-910.HTML", "/wapindex-%31%30%30%30-910.html", "/wapindex-1000-910.html?", "/wapindex-1000-910.html?sid=private", "/wapindex-1000-910.html#fragment", "https://foreign.invalid/wapindex-1000-910.html", " /wapindex-1000-910.html"} {
		if _, owned := nativeHomepageModulePath(raw); owned {
			t.Fatal("SEO descriptor widened", raw)
		}
	}
	// The context-free generic mapper must not approve an unverified class href.
	if _, err := nativeHomepageStoredNavigation("/wapindex-1000-910.html"); err == nil {
		t.Fatal("SEO decode bypassed selected-site class and real-owner checks")
	}
	page := nativeHomepageTestPage()
	owner := &homepageVIPIndexTargetTestSource{fail: true}
	service := NativeHomepageService{HTTPStart: "/", ModuleTargets: owner}
	content, err := service.content(page, auth.ClassInfo{ClassID: 0, UserID: 1000, Introduce: `<a href="/wapindex-1000-910.html">VIP</a>`}, nil)
	if err != nil || owner.calls != 1 || !strings.Contains(content.Template, "native-module-pending") {
		t.Fatal("rejected class capability was hidden or replaced with a clickable fallback", err)
	}
	for _, value := range content.Values {
		if strings.Contains(value, "classid=910") {
			t.Fatal("refused class target leaked into the display values", value)
		}
	}
}
