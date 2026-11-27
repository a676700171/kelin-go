package httpapp

import (
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeHomepageSigninActualStoredIndexClassReachesCapability(t *testing.T) {
	page := nativeHomepageTestPage()
	row := auth.NewWAPClassModel()
	row.ClassID = 885
	row.Name = legacy.TextFromString("Original signin system")
	row.TypePath = legacy.TextFromString("Signin/index.aspx")
	class := auth.ClassInfo{ClassID: 0, UserID: 1000}
	service := NativeHomepageService{HTTPStart: "/"}
	content, err := service.content(page, class, []*auth.WAPClassModel{row})
	if err != nil || len(content.Lists["children"]) != 1 || content.Lists["children"][0].URL != "" {
		t.Fatal("unmounted index target became active")
	}
	calls, selected := 0, ""
	service.ModuleTargets = homepageCombinedTargetTestSource{calls: &calls, classID: &selected}
	content, err = service.content(page, class, []*auth.WAPClassModel{row})
	if err != nil || calls != 1 || selected != "885" {
		t.Fatalf("actual stored index missed capability: %v", err)
	}
	item := content.Lists["children"][0]
	u, err := url.Parse(item.URL)
	if err != nil || u.Path != frontend.SigninPath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "885" ||
		item.Label != row.Name.String() || item.PendingReason != "" || strings.Contains(item.URL, ".aspx") {
		t.Fatal("stored index did not preserve the original column and native target")
	}
}

func TestNativeHomepageSigninIndexDescriptorsRemainNarrow(t *testing.T) {
	for _, raw := range []string{"Signin/index.aspx", "/SIGNIN/INDEX.ASPX", "signin/index.html"} {
		path, owned := nativeHomepageModulePath(raw)
		if !owned || path != frontend.SigninPath {
			t.Fatalf("known index descriptor not mapped: %s", raw)
		}
	}
	for _, raw := range []string{"signin/other.aspx", "other/index.aspx", "signin/%69ndex.aspx", "signin/index.aspx#fragment", "https://foreign.invalid/signin/index.aspx"} {
		if _, owned := nativeHomepageModulePath(raw); owned {
			t.Fatalf("unrelated descriptor mapped: %s", raw)
		}
	}
}
