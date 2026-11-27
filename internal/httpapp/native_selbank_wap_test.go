package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Ordinary local fixtures only; no fixture owner is installed in the app.
type nativeSelBankWAPTestChildren struct {
	mounted map[string]bool
	paths   []string
	err     error
}

func (s *nativeSelBankWAPTestChildren) NativeSelBankWAPChildMounted(_ context.Context, path string) (bool, error) {
	s.paths = append(s.paths, path)
	return s.mounted[path], s.err
}

func nativeSelBankWAPTestDecimal(t *testing.T, raw string) legacy.Decimal {
	t.Helper()
	value, err := legacy.ParseDecimal(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func nativeSelBankWAPTestRequest(t *testing.T, member bool, query, method, body string) *http.Request {
	t.Helper()
	r, _ := nativePageRequest(t, frontend.NativeSelBankWAPPath, member, query)
	r.Method = method
	if method == http.MethodPost {
		r.Body = io.NopCloser(strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return r
}

func TestNativeSelBankWAPRealMemberCLRBalanceGETAndPOST(t *testing.T) {
	for _, value := range []struct{ raw, want string }{
		{"0", "0.00"}, {"12.345", "12.35"}, {"-12.345", "-12.35"},
		{"-0.004", "0.00"}, {"79228162514264337593543950335", "79228162514264337593543950335.00"},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(value.raw+method, func(t *testing.T) {
				pages, fixture, sessions, _ := nativePageTestSource(t)
				fixture.profile.RMB = nativeSelBankWAPTestDecimal(t, value.raw)
				fixture.envelope.site.SiteMoneyName = " Original|Name "
				children := &nativeSelBankWAPTestChildren{mounted: map[string]bool{nativeSelBankWAPChildPaths[0]: true}}
				s := NativeSelBankWAPService{Pages: pages, Sessions: sessions, Children: children}
				r := nativeSelBankWAPTestRequest(t, true, "&RMB=999999&moneyname=forged&action=godel", method, "siteid=1000&RMB=123456&action=other")
				got, err := s.ResolveNativeSelBankWAP(context.Background(), r)
				if err != nil || got.Status != http.StatusOK || got.RedirectURL != "" || got.View.SiteID != "1000" || got.View.RMB != value.want || got.View.MoneyName != " Original|Name " {
					t.Fatalf("real member display: status=%d balance=%q name=%q err=%v", got.Status, got.View.RMB, got.View.MoneyName, err)
				}
				if fixture.profileReads != 1 || fixture.profile.RMB.String() != value.raw || got.View.Ver != "2" || !got.View.OriginalDisplayConfirmed || got.View.ERROR != nil || got.View.VersionSwitch != nil || got.View.VersionSwitchConfirmed {
					t.Fatal("original common/profile state was rewritten")
				}
				if !slices.Equal(children.paths, nativeSelBankWAPChildPaths[:]) || !got.View.Targets[0].Available || got.View.Targets[1].Available || got.View.Targets[2].Available || got.View.Targets[3].Available {
					t.Fatal("WEB admission promoted another child or changed menu order")
				}
				if len(got.SetCookies) == 0 || frontend.ValidateNativeSelBankWAPView(got.View) != nil {
					t.Fatal("session/common cookies or complete view missing")
				}
			})
		}
	}
}

func TestNativeSelBankWAPGuestIsOriginalZeroNotSelectorLoginGate(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		pages, fixture, sessions, _ := nativePageTestSource(t)
		fixture.profile.RMB = nativeSelBankWAPTestDecimal(t, "999")
		got, err := (NativeSelBankWAPService{Pages: pages, Sessions: sessions}).ResolveNativeSelBankWAP(context.Background(), nativeSelBankWAPTestRequest(t, false, "&RMB=888&userid=1001", method, "RMB=777&action=godel"))
		if err != nil || got.Status != http.StatusOK || got.RedirectURL != "" || got.View.RMB != "0.00" || fixture.profileReads != 0 || got.View.SID != "-2-0-0-0-0" {
			t.Fatalf("original guest display: status=%d balance=%q err=%v", got.Status, got.View.RMB, err)
		}
		for i, target := range got.View.Targets {
			if target.Key != nativeSelBankWAPChildKeys[i] || target.Available || target.URL != "" || target.PendingReason != frontend.NativeSelBankWAPChildNotRegistered {
				t.Fatal("unimplemented children became links or disappeared")
			}
		}
	}
}

func TestNativeSelBankWAPCommonFormFirstThenEmptyFormFallsBackToQuery(t *testing.T) {
	for _, test := range []struct {
		query, body string
		ok          bool
	}{
		{"siteid=not-a-number&action=other", "siteid=1000&action=godel", true},
		{"siteid=1000&action=godel", "siteid=&action=", true},
		{"siteid=1000&action=godel", "siteid=not-a-number&action=other", false},
	} {
		pages, fixture, sessions, _ := nativePageTestSource(t)
		r := nativeSelBankWAPTestRequest(t, false, "", http.MethodPost, test.body)
		r.URL.RawQuery = test.query
		got, err := (NativeSelBankWAPService{Pages: pages, Sessions: sessions}).ResolveNativeSelBankWAP(context.Background(), r)
		if test.ok {
			if err != nil || got.Status != http.StatusOK || got.View.SiteID != "1000" || got.View.RMB != "0.00" || fixture.profileReads != 0 {
				t.Fatalf("common form/query precedence changed: %v", err)
			}
		} else if err == nil || !reflect.DeepEqual(got, frontend.NativeSelBankWAPResult{}) {
			t.Fatal("nonempty invalid form was replaced by query/default site")
		}
	}
}

func TestNativeSelBankWAPSiteMoneyNameOriginalLanguageFallback(t *testing.T) {
	for _, test := range []struct{ lang, name, want string }{
		{"0", "", "\u79ef\u5206"}, {"1", "", "\u7a4d\u5206"}, {"2", "", "Integral"},
		{"9", "", "Integral"}, {"1", " ", " "}, {"2", "a|b|c", "a|b|c"},
	} {
		pages, fixture, sessions, _ := nativePageTestSource(t)
		parts := strings.Split(fixture.envelope.site.Version, "|")
		parts[1] = test.lang
		fixture.envelope.site.Version = strings.Join(parts, "|")
		fixture.envelope.site.SiteMoneyName = test.name
		got, err := (NativeSelBankWAPService{Pages: pages, Sessions: sessions}).ResolveNativeSelBankWAP(context.Background(), nativeSelBankWAPTestRequest(t, false, "", http.MethodGet, ""))
		if err != nil || got.View.Lang != test.lang || got.View.MoneyName != test.want {
			t.Fatalf("name fallback lang=%q got=%q err=%v", test.lang, got.View.MoneyName, err)
		}
	}
}

func TestNativeSelBankWAPGodelHasOnlyCommonEffects(t *testing.T) {
	var baseline []string
	var display frontend.NativeSelBankWAPView
	for i, method := range []string{http.MethodGet, http.MethodPost} {
		pages, fixture, sessions, _ := nativePageTestSource(t)
		store := &nativeCommonTestStore{}
		pages.Prelude = nativeCommonTestPrelude(store)
		fixture.profile.RMB = nativeSelBankWAPTestDecimal(t, "22.56")
		query, body := "&action=other", ""
		if i == 1 {
			query, body = "", "action=godel"
		}
		got, err := (NativeSelBankWAPService{Pages: pages, Sessions: sessions}).ResolveNativeSelBankWAP(context.Background(), nativeSelBankWAPTestRequest(t, true, query, method, body))
		if err != nil || got.Status != http.StatusOK || fixture.profile.RMB.String() != "22.56" {
			t.Fatalf("godel display: %v", err)
		}
		if i == 0 {
			baseline, display = slices.Clone(store.stages), got.View
		} else if !slices.Equal(baseline, store.stages) || !reflect.DeepEqual(display, got.View) {
			t.Fatal("godel added mutation/INFO or skipped common effects")
		}
	}
}

func TestNativeSelBankWAPCommonDenialHasZeroPrivateView(t *testing.T) {
	for _, reason := range []string{"site", "locked", "expired", "mandatory", "class"} {
		t.Run(reason, func(t *testing.T) {
			pages, fixture, sessions, _ := nativePageTestSource(t)
			query := ""
			switch reason {
			case "site":
				fixture.envelope.site.IsValid = -1
				fixture.domain = &auth.WAPAdminDomainModel{ID: 1, InfoClose: legacy.TextFromString("Closed")}
			case "locked":
				fixture.envelope.member.LockUser = 1
			case "expired":
				fixture.envelope.member.SIDTimeOut = legacy.Text{}
			case "mandatory":
				pages.Settings = nativePageTestSettings(t, map[string]string{"KL_Mast_Login_INFO": "Sign in first"})
			case "class":
				query = "&classid=9"
			}
			children := &nativeSelBankWAPTestChildren{}
			got, err := (NativeSelBankWAPService{Pages: pages, Sessions: sessions, Children: children}).ResolveNativeSelBankWAP(context.Background(), nativeSelBankWAPTestRequest(t, reason != "mandatory", query, http.MethodGet, ""))
			if err != nil || got.Status != http.StatusForbidden || !reflect.DeepEqual(got.View, frontend.NativeSelBankWAPView{}) || got.RedirectURL != "" || len(children.paths) != 0 {
				t.Fatalf("common denial=%s status=%d err=%v", reason, got.Status, err)
			}
			if (reason == "site" || reason == "locked" || reason == "expired" || reason == "mandatory") && fixture.profileReads != 0 {
				t.Fatal("denial consulted private profile")
			}
		})
	}
}

func TestNativeSelBankWAPProfileRaceFailsWithoutCookieOrViewCommit(t *testing.T) {
	for _, field := range []string{"password", "site", "sid", "level", "read"} {
		pages, fixture, sessions, _ := nativePageTestSource(t)
		switch field {
		case "password":
			fixture.profile.Password = "changed"
		case "site":
			fixture.profile.SiteID = 9999
		case "sid":
			fixture.profile.SIDTimeOut = "changed"
		case "level":
			fixture.profile.ManagerLevel = "00"
		case "read":
			fixture.readError = errors.New("fixture unavailable")
		}
		children := &nativeSelBankWAPTestChildren{}
		got, err := (NativeSelBankWAPService{Pages: pages, Sessions: sessions, Children: children}).ResolveNativeSelBankWAP(context.Background(), nativeSelBankWAPTestRequest(t, true, "", http.MethodGet, ""))
		if err == nil || !reflect.DeepEqual(got, frontend.NativeSelBankWAPResult{}) || len(children.paths) != 0 {
			t.Fatalf("profile race did not fail closed: field=%s err=%v", field, err)
		}
	}
}

func TestNativeSelBankWAPFourExactTargetsAndCommonSID(t *testing.T) {
	pages, _, sessions, _ := nativePageTestSource(t)
	children := &nativeSelBankWAPTestChildren{mounted: map[string]bool{}}
	for _, path := range nativeSelBankWAPChildPaths {
		children.mounted[path] = true
	}
	got, err := (NativeSelBankWAPService{Pages: pages, Sessions: sessions, Children: children}).ResolveNativeSelBankWAP(context.Background(), nativeSelBankWAPTestRequest(t, true, "&classid=0", http.MethodPost, ""))
	if err != nil || got.Status != http.StatusOK || !strings.HasPrefix(got.View.SID, nativeEnvelopeToken(t, "1000")+"-") {
		t.Fatalf("common target context unresolved: %v", err)
	}
	for i, target := range got.View.Targets {
		u, err := url.Parse(target.URL)
		if err != nil || !target.Available || target.Key != nativeSelBankWAPChildKeys[i] || u.Path != nativeSelBankWAPChildPaths[i] || u.Query().Get("siteid") != "1000" || target.PendingReason != "" {
			t.Fatal("fixed target changed")
		}
		wantKeys := 1
		if i == 2 {
			wantKeys = 2
			if len(u.Query()["sid"]) != 1 || u.Query().Get("sid") != got.View.SID {
				t.Fatal("yeepay omitted or replaced original SID")
			}
		}
		if len(u.Query()) != wantKeys {
			t.Fatal("child received extra class/user/credential parameters")
		}
	}
	if got.View.ReturnURL != "/myfile.html?siteid=1000" {
		t.Fatal("return has non-source query keys")
	}
}

func TestNativeSelBankWAPProjectionKeepsActualCompactAndNoncompactBranch(t *testing.T) {
	pages, _, _, session := nativePageTestSource(t)
	r, values := nativePageRequest(t, frontend.NativeSelBankWAPPath, false, "")
	page, err := pages.resolve(context.Background(), r, values, session, NativeMemberLayoutView)
	if err != nil {
		t.Fatal(err)
	}
	// Test the isolated producer branch, not a runtime override of common Ver.
	for _, ver := range []string{"1", "2", "3"} {
		page.display.Ver = legacy.TextFromString(ver)
		page.context.SID = "-" + ver + "-0-0-0-0"
		view, err := nativeSelBankWAPSourceView(context.Background(), page, nil)
		if err != nil || view.Ver != ver || view.VersionSwitch != nil || view.VersionSwitchConfirmed != (ver == "1") || view.CustomLayout != nil {
			t.Fatalf("actual Ver projection=%q err=%v", ver, err)
		}
	}
	children := &nativeSelBankWAPTestChildren{mounted: map[string]bool{nativeSelBankWAPChildPaths[2]: true}}
	page.context.SID = ""
	view, err := nativeSelBankWAPSourceView(context.Background(), page, children)
	if err != nil || !strings.Contains(view.Targets[2].URL, "sid=") {
		t.Fatalf("empty original SID omitted from yeepay query: %v", err)
	}
}

func TestNativeSelBankWAPUsesActualMigratedCustomLayout(t *testing.T) {
	pages, fixture, sessions, _ := nativePageTestSource(t)
	parts := strings.Split(fixture.envelope.site.Version, "|")
	parts[0] = "4"
	fixture.envelope.site.Version = strings.Join(parts, "|")
	pages.Settings = nativePageTestSettings(t, map[string]string{"KL_Open_Web": "1"})
	fixture.template = &auth.WAPWebTemplateModel{SiteID: 1000, ClassID: 0, HTML4View: legacy.TextFromString("<div class=\"stored-shell\">[view]</div>"), Config4View: legacy.Text{}}
	got, err := (NativeSelBankWAPService{Pages: pages, Sessions: sessions}).ResolveNativeSelBankWAP(context.Background(), nativeSelBankWAPTestRequest(t, false, "", http.MethodGet, ""))
	if err != nil || got.View.Ver != "4" || got.View.CustomLayout == nil || fixture.templateReads != 1 || got.View.VersionSwitchConfirmed {
		t.Fatalf("actual custom layout absent: %v", err)
	}
	fixture.template.HTML4View = legacy.TextFromString("[unknown][view]")
	got, err = (NativeSelBankWAPService{Pages: pages, Sessions: sessions}).ResolveNativeSelBankWAP(context.Background(), nativeSelBankWAPTestRequest(t, false, "", http.MethodGet, ""))
	if err == nil || !reflect.DeepEqual(got, frontend.NativeSelBankWAPResult{}) {
		t.Fatal("unsupported source layout became a default success")
	}
}

func TestNativeSelBankWAPInputBoundsAndChildFailureRemainUncommitted(t *testing.T) {
	for _, failure := range []string{"method", "path", "body", "cancel", "child"} {
		pages, _, sessions, _ := nativePageTestSource(t)
		r := nativeSelBankWAPTestRequest(t, false, "", http.MethodGet, "")
		ctx := context.Background()
		children := &nativeSelBankWAPTestChildren{}
		switch failure {
		case "method":
			r.Method = http.MethodDelete
		case "path":
			r.URL.Path = "/chinabank_wap/selbank_wap.aspx"
		case "body":
			r.Method, r.Body = http.MethodPost, io.NopCloser(strings.NewReader(strings.Repeat("x", maxLegacyFormSize+1)))
		case "cancel":
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
		case "child":
			children.err = errors.New("owner unavailable")
		}
		got, err := (NativeSelBankWAPService{Pages: pages, Sessions: sessions, Children: children}).ResolveNativeSelBankWAP(ctx, r)
		if err == nil || !reflect.DeepEqual(got, frontend.NativeSelBankWAPResult{}) {
			t.Fatalf("failure committed state: %s err=%v", failure, err)
		}
	}
}

func TestNativeSelBankWAPHomepageClassifierReachesActualOwnerChain(t *testing.T) {
	for _, raw := range []string{"chinabank_WAP/SelBank_WAP.aspx", "/chinabank_wap/selbank_wap.html?siteid=1000"} {
		path, owned := nativeHomepageModulePath(raw)
		if !owned || path != frontend.NativeSelBankWAPPath {
			t.Fatal("selector owner chain is unreachable from homepage source navigation")
		}
	}
	if _, owned := nativeHomepageModulePath("https://example.test/chinabank_wap/selbank_wap.html"); owned {
		t.Fatal("external-shaped navigation became local selector ownership")
	}
}
