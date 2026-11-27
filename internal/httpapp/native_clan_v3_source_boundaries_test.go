package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"

	golanghtml "golang.org/x/net/html"
)

func TestNativeClanInitializerNonVIPRequiresExactSourceZero(t *testing.T) {
	for _, vip := range []string{"", "0", "1", "00", " 0 "} {
		t.Run(vip, func(t *testing.T) {
			i, r, page, frame, w := nativeClanInitializationFixture(t, true)
			frame.Site.SiteVIP = legacy.TextFromString(vip)
			result, err := i.prepare(context.Background(), r, page, frame, w, frontend.ClanTerminalPassword)
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{result.normalTop.String(), result.normalDown.String()} {
				if strings.Contains(text, "non-vip") != (vip == "0") {
					t.Fatal("original exact siteVIP gate changed", vip, text)
				}
			}
		})
	}
}

func TestNativeClanTerminalURLValidatesOriginalWAPSeparatorsAndSecrets(t *testing.T) {
	for _, test := range []struct {
		url  string
		want bool
	}{
		{"clan/my.html?siteid=1000&amp;classid=0&amp;id=raw", true},
		{"clan/my.html?siteid=1000&amp;amp;classid=0&amp;amp;id=raw", true},
		{"/clan/my.html?siteid=1000&classid=0&id=raw", true},
		{"/clan/my.html?siteid=1000&amp;changePW=secret", false},
		{"/clan/my.html?siteid=1000&amp;PASSWORD=secret", false},
		{"/clan/my.html?siteid=1000&amp;amp;PASSWORD=secret", false},
		{"/clan/my.html?siteid=1000;classid=0", false},
		{"//foreign.test/clan/my.html?siteid=1000", false},
		{"https://foreign.test/clan/my.html?siteid=1000", false},
		{"/clan/my.aspx?siteid=1000&amp;classid=0", false},
		{"/clan/../my.html?siteid=1000", false},
	} {
		_, err := nativeClanNavigationFromWAP(test.url)
		if got := err == nil; got != test.want {
			t.Fatal(test.url, got, test.want)
		}
	}
	for _, key := range []string{"backurl", "return"} {
		for _, secret := range []bool{false, true} {
			inner := "/clan/my.html?siteid=1000&amp;classid=0"
			if secret {
				inner += "&amp;needpassword=secret"
			}
			// Nested backurl is decoded by ParseQuery after the outer source
			// projection, so it must already contain raw navigation.
			inner = strings.ReplaceAll(inner, "&amp;", "&")
			outer := "/clan/my.html?siteid=1000&amp;" + key + "=" + url.QueryEscape(inner)
			_, err := nativeClanNavigationFromWAP(outer)
			if (err == nil) == secret {
				t.Fatal("nested markup URL credential check", key, secret)
			}
		}
	}
	if nativeClanTerminalSecretFreeURL("/clan/my.html?siteid=1000&amp;classid=0", 0) {
		t.Fatal("strict raw-navigation guard admitted WAP source directly")
	}
}

func TestNativeClanBuyPowerGuestPreservesRawBackURLBeforeSQL(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/buypower.html", nil)
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0"}, filter: legacy.NativeMemberInputFilter{Manager01: true}}
	calls := []string{}
	read := func(name string) (legacy.Text, error) {
		calls = append(calls, name)
		if name == "id" {
			return legacy.TextFromString("not-a-clan-number"), nil
		}
		return legacy.Text{}, nil
	}
	open := func(bool) (*repository.NativeClanLease, error) { t.Fatal("guest reached SQL"); return nil, nil }
	var receipts []repository.NativeClanReceipt
	step, _, err := (&NativeClanService{}).purchasePage(r.Context(), r, frontend.ClanPageView{PageContext: page.context, Kind: frontend.ClanBuyPower}, page, nil, legacy.RequestValues{}, read, open, &receipts)
	if err != nil || step.Terminal != nativeClanAdminLogin || len(receipts) != 0 || strings.Join(calls, ",") != "action,tomoney,changePW,id" || step.BackURL != "/clan/my.html?classid=0&id=not-a-clan-number&siteid=1000" {
		t.Fatal(step, err, calls)
	}
}

func TestNativeClanBuyPowerGuestFullLoginRedirectKeepsAllRawParameters(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/buypower.html", nil)
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "7"}, filter: legacy.NativeMemberInputFilter{Manager01: true}}
	read := func(name string) (legacy.Text, error) {
		if name == "id" {
			return legacy.TextFromString("not-a-number"), nil
		}
		return legacy.Text{}, nil
	}
	var receipts []repository.NativeClanReceipt
	s := &NativeClanService{}
	result, err := s.resolveRemainingClanPage(r.Context(), r, frontend.ClanPageResult{}, frontend.ClanPageView{PageContext: page.context, Kind: frontend.ClanBuyPower}, page, auth.ClassInfo{}, nil, legacy.RequestValues{}, read, &receipts)
	if err != nil || result.Status != http.StatusFound || result.LoginRedirect == nil || len(receipts) != 0 {
		t.Fatal(result, err)
	}
	redirect, err := url.Parse(result.LoginRedirect.URL)
	if err != nil {
		t.Fatal(err)
	}
	back, err := url.Parse(redirect.Query().Get("backurl"))
	if err != nil {
		t.Fatal(err)
	}
	query, err := url.ParseQuery(back.RawQuery)
	if err != nil || len(query) != 3 || query.Get("siteid") != "1000" || query.Get("classid") != "7" || query.Get("id") != "not-a-number" {
		t.Fatal("full original guest branch lost return parameters", query, err)
	}
	if _, err = nativeClanDescriptorKey(http.MethodGet, back.String()); err != nil {
		t.Fatal("raw return cannot be descriptor-bound", err)
	}
}

type nativeClanRoundTripCapture struct {
	body string
}

var errNativeClanRoundTripCapture = errors.New("body captured before terminal conversion")

func (*nativeClanRoundTripCapture) ResolveClanPage(context.Context, *http.Request, frontend.ClanPageKind) (frontend.ClanPageResult, error) {
	return frontend.ClanPageResult{}, errNativeClanRoundTripCapture
}

func (c *nativeClanRoundTripCapture) ConvertClanBody(_ context.Context, _ *http.Request, in frontend.ClanBodyInput) (*frontend.HomepageContent, error) {
	c.body = in.Body
	return nil, errNativeClanRoundTripCapture
}

func nativeClanRoundTripAttribute(t *testing.T, source, tag, key, name string) string {
	t.Helper()
	doc, err := golanghtml.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	var found string
	var walk func(*golanghtml.Node)
	walk = func(n *golanghtml.Node) {
		if n.Type == golanghtml.ElementNode && n.Data == tag {
			attrs := map[string]string{}
			for _, a := range n.Attr {
				attrs[a.Key] = a.Val
			}
			if name == "" || attrs["name"] == name {
				if value, ok := attrs[key]; ok && found == "" {
					found = value
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if found == "" {
		t.Fatal("missing rendered attribute", tag, key, name, source)
	}
	return found
}

func TestNativeClanPurchaseRawBackCrossesActualHiddenReturnAndSourceSinks(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "7", Lang: "0"}, display: auth.NativeMemberDisplay{Lang: legacy.TextFromString("0")}, filter: legacy.NativeMemberInputFilter{Manager01: true}}
	s := &NativeClanService{}
	back, err := s.purchaseBack(legacy.RequestValues{}, page, "3", frontend.ClanBuyPower)
	if err != nil {
		t.Fatal(err)
	}
	v := frontend.ClanPageView{PageContext: page.context, Kind: frontend.ClanBuyPower, SourceVersion: "3", ID: "3", AdmissionConfirmed: true, DisplayConfirmed: true, PermissionConfirmed: true}
	v.BuyPower = &frontend.ClanPurchasePage{BackURL: back, Form: frontend.ClanFormBinding{URL: "/clan/buypower.html", CSRF: "fixture", Bound: true}, Return: frontend.ClanLink{URL: back, Bound: true}, Home: frontend.ClanLink{URL: "/wapindex.html?siteid=1000", Bound: true}}
	capture := &nativeClanRoundTripCapture{}
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/buypower.html", nil)
	_, err = frontend.RenderClanHTML(r.Context(), r, capture, v)
	if !errors.Is(err, errNativeClanRoundTripCapture) || capture.body == "" {
		t.Fatal("actual frontend purchase body did not reach capture", err)
	}
	hidden := nativeClanRoundTripAttribute(t, capture.body, "input", "value", "backurl")
	link := nativeClanRoundTripAttribute(t, capture.body, "a", "href", "")
	if hidden != back || link != back {
		t.Fatal("DOM retained WAP spelling or lost a parameter", hidden, link, back)
	}
	body, err := nativeClanTerminalBodySource(frontend.ClanTerminalView{Kind: frontend.ClanTerminalTip, SourceVersion: "3", Back: v.BuyPower.Return, Home: v.BuyPower.Home}, "source tip", page)
	if err != nil || nativeClanRoundTripAttribute(t, body, "a", "href", "") != back || !strings.Contains(body, "&amp;") || strings.Contains(body, "&amp;amp;") {
		t.Fatal("original source sink did not escape raw navigation once", body, err)
	}
}

func TestNativeClanCompactCannotBorrowChangedBoundPath(t *testing.T) {
	r, request, frame, _ := nativeClanRuntimeStageFixtureForKind(t, frontend.ClanBuyPower)
	request.URL.Path = nativeClanPath(frontend.ClanBuyMembers)
	got, err := r.CompactPurchaseTarget(context.Background(), request, frontend.ClanBuyPower, frame.Page)
	if got != nil || !errors.Is(err, ErrNativeClanRuntime) {
		t.Fatal("changed bound path accepted", got, err)
	}
}
