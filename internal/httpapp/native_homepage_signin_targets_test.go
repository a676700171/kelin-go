package httpapp

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type homepageCombinedTargetTestSource struct {
	calls   *int
	fail    bool
	classID *string
	raws    *[]string
}

func (s homepageCombinedTargetTestSource) ResolveNativeHomepageModuleTarget(_ context.Context, raw string, page frontend.PageContext) (string, error) {
	(*s.calls)++
	if s.raws != nil {
		*s.raws = append(*s.raws, raw)
	}
	if s.classID != nil {
		*s.classID = page.ClassID
	}
	if s.fail {
		return "", ErrNativeHomepagePending
	}
	path, owned := nativeHomepageModulePath(raw)
	if !owned || path != frontend.BookRankPath && path != frontend.MoneyRulesPath && path != frontend.SigninPath {
		return "", ErrNativeHomepagePending
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set("siteid", page.SiteID)
	query.Set("classid", page.ClassID)
	return path + "?" + query.Encode(), nil
}

func TestNativeHomepageSigninOptionalCapabilityIsOnlyThirdPurpose(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
	s := NativeHomepageService{}
	if got, _, err := s.moduleTarget("Signin/Signin.aspx", page); err == nil || got != "" {
		t.Fatal("absent signin capability active")
	}
	calls := 0
	s.ModuleTargets = homepageCombinedTargetTestSource{calls: &calls}
	got, external, err := s.moduleTarget("Signin/Signin.aspx?Action=Page&Mod=New&id=00042", page)
	if err != nil || external != "" || calls != 1 {
		t.Fatal("actual third purpose capability not reached")
	}
	u, err := url.Parse(got)
	if err != nil || u.Path != frontend.SigninPath || u.Query().Get("Action") != "Page" || u.Query().Get("Mod") != "New" || u.Query().Get("id") != "00042" {
		t.Fatal("signin display query changed")
	}
	for _, raw := range []string{"signin/other.aspx", "register.aspx", "money/bank.aspx", "https://foreign.invalid/signin/signin.html"} {
		if _, owned := nativeHomepageModulePath(raw); owned {
			t.Fatal("optional third purpose owns unrelated target")
		}
	}
	if path, owned := nativeHomepageModulePath("bbs/toXunZhangInfo.aspx"); !owned || path != frontend.MemberMedalRulesPath {
		t.Fatal("installed general medal descriptor lost")
	}
	if got, external, err := s.moduleTarget("bbs/toXunZhangInfo.aspx", page); !errors.Is(err, ErrNativeHomepagePending) || got != "" || external != "" || calls != 2 {
		t.Fatal("narrow signin fixture activated separately owned medal target")
	}
	s.ModuleTargets = homepageCombinedTargetTestSource{calls: &calls, fail: true}
	if got, _, err := s.moduleTarget("Signin/Signin.aspx", page); !errors.Is(err, ErrNativeHomepagePending) || got != "" {
		t.Fatal("refused signin target fell back")
	}
}

func TestNativeHomepageSigninTypedChildUsesSelectedClassWithoutNewMenu(t *testing.T) {
	page := nativeHomepageTestPage()
	row := auth.NewWAPClassModel()
	row.ClassID, row.Name, row.TypePath = 8, legacy.TextFromString("Actual signin column"), legacy.TextFromString("Signin/Signin.aspx?Action=index")
	s := NativeHomepageService{HTTPStart: "/"}
	class := auth.ClassInfo{ClassID: 0, UserID: 1000, Name: "Actual homepage"}
	content, err := s.content(page, class, []*auth.WAPClassModel{row})
	if err != nil {
		t.Fatal(err)
	}
	items := content.Lists["children"]
	if len(items) != 1 || items[0].URL != "" || items[0].PendingReason == "" {
		t.Fatal("unregistered typed child activated")
	}
	calls, selected := 0, ""
	s.ModuleTargets = homepageCombinedTargetTestSource{calls: &calls, classID: &selected}
	content, err = s.content(page, class, []*auth.WAPClassModel{row})
	if err != nil {
		t.Fatal(err)
	}
	items = content.Lists["children"]
	if calls != 1 || selected != "8" || len(items) != 1 || items[0].Label != "Actual signin column" {
		t.Fatal("typed original child rewritten")
	}
	u, err := url.Parse(items[0].URL)
	if err != nil || u.Path != frontend.SigninPath || u.Query().Get("classid") != "8" || u.Query().Get("Action") != "index" {
		t.Fatal("typed child scope lost")
	}
	if len(content.Lists["member"]) != 0 {
		t.Fatal("new account menu invented")
	}
	s.ModuleTargets = homepageCombinedTargetTestSource{calls: &calls, fail: true}
	if content, err = s.content(page, class, []*auth.WAPClassModel{row}); err == nil || content != nil {
		t.Fatal("rejected typed child silently fell back")
	}
}

func TestNativeHomepageSigninStoredAnchorsDoNotDispatchFormsOrOtherChildren(t *testing.T) {
	page := nativeHomepageTestPage()
	class := auth.ClassInfo{ClassID: 0, UserID: 1000, Introduce: `<a href="bbs/Book_List_Rank.aspx">Rank</a><a href="bbs/toMoneyInfo.aspx">Rules</a><a href="Signin/Signin.aspx?Action=Page&amp;Mod=New&amp;Mod2=del&amp;id=00042">Signin</a><form action="Signin/Signin.aspx"><button type="submit">Submit</button></form><a href="bbs/toXunZhangInfo.aspx">Medal</a>`}
	calls := 0
	var raws []string
	s := NativeHomepageService{HTTPStart: "/", ModuleTargets: homepageCombinedTargetTestSource{calls: &calls, raws: &raws}}
	content, err := s.content(page, class, nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 4 || len(raws) != 4 || !strings.Contains(content.Template, `disabled="disabled"`) {
		t.Fatal("anchors widened into stored form execution")
	}
	wantRaws := []string{"bbs/Book_List_Rank.aspx", "bbs/toMoneyInfo.aspx", "Signin/Signin.aspx?Action=Page&Mod=New&Mod2=del&id=00042", "bbs/toXunZhangInfo.aspx"}
	for i := range wantRaws {
		if raws[i] != wantRaws[i] {
			t.Fatalf("stored anchor resolver order changed: %q", raws)
		}
	}
	found := false
	for _, value := range content.Values {
		if strings.HasPrefix(value, frontend.SigninPath+"?") {
			u, err := url.Parse(value)
			if err != nil || u.Query().Get("Action") != "Page" || u.Query().Get("Mod") != "New" || u.Query().Get("Mod2") != "del" || u.Query().Get("id") != "00042" {
				t.Fatal("stored anchor cased inputs changed")
			}
			found = true
		}
		if strings.Contains(value, "toXunZhangInfo.html") {
			t.Fatal("child not owned by fixture activated")
		}
	}
	if !found {
		t.Fatal("actual signin stored anchor not mapped")
	}
	s.ModuleTargets = nil
	content, err = s.content(page, class, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range content.Values {
		if strings.HasPrefix(value, frontend.SigninPath+"?") {
			t.Fatal("absent optional capability activated stored signin")
		}
	}
}
