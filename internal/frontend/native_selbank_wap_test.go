package frontend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

// Authored ordinary tests, NOTRUN. No listening socket, store or provider.
func selBankWAPFixture(ver string) NativeSelBankWAPView {
	v := NativeSelBankWAPView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "fixture-site", Lang: "0"},
		Ver:         ver, OriginalDisplayConfirmed: true, RMB: "12.34", MoneyName: "actual-money",
		ERROR:     &HomepageContent{Template: "<span>actual-error</span>"},
		ReturnURL: "/myfile.html?siteid=1000",
	}
	keys := [4]string{"alipay-web", "alipay-wap", "yeepay", "selfpay"}
	paths := [4]string{"/chinabank_wap/alipay_wap_web.html", "/chinabank_wap/alipay_wap.html", "/chinabank_wap/myinfo.html", "/chinabank_wap/selfpay_wap.html"}
	for i, key := range keys {
		query := url.Values{"siteid": {"1000"}}
		if i == 2 {
			query["sid"] = []string{v.SID}
		}
		v.Targets[i] = NativeSelBankWAPTarget{Key: key, Available: true, URL: paths[i] + "?" + query.Encode()}
	}
	if ver == "1" {
		v.VersionSwitchConfirmed = true
		v.VersionSwitch = &HomepageContent{Template: "<span>actual-getvs</span>"}
	}
	return v
}

func selBankWAPHTML(t *testing.T, v NativeSelBankWAPView) string {
	t.Helper()
	var out bytes.Buffer
	if err := RenderNativeSelBankWAPPage(&out, v); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func selBankWAPBody(t *testing.T, output string) string {
	t.Helper()
	start, end := strings.Index(output, "<main id=\"main\""), strings.Index(output, "</main>")
	if start < 0 || end < start {
		t.Fatal("complete original body missing")
	}
	return output[start : end+len("</main>")]
}

func selBankWAPOrder(t *testing.T, body string, parts ...string) {
	t.Helper()
	at := 0
	for _, part := range parts {
		next := strings.Index(body[at:], part)
		if next < 0 {
			t.Fatalf("original order missing %q", part)
		}
		at += next + len(part)
	}
}

func selBankWAPTargets(t *testing.T, body string) []*html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var found []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && nodeAttr(n, "data-selbank-target") != "" {
			found = append(found, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	if len(found) != 4 {
		t.Fatalf("wanted four fixed options, got %d", len(found))
	}
	return found
}

func TestNativeSelBankWAPVer3WholeOriginalModernBody(t *testing.T) {
	body := selBankWAPBody(t, selBankWAPHTML(t, selBankWAPFixture("3")))
	selBankWAPOrder(t, body, "data-selbank-wap-version=\"3\"", "class=\"subtitle\"", "actual-error", "class=\"content\"", "class=\"line\"", "\u6211\u5f53\u524d\u7684RMB:\uffe512.34", "class=\"bt1\"", "data-selbank-target=\"alipay-web\"", "</a> ", "data-selbank-target=\"alipay-wap\"", "</a> ", "data-selbank-target=\"yeepay\"", "</a> ", "data-selbank-target=\"selfpay\"", "</a><br/>", "class=\"tip\"", "actual-money", "data-selbank-return")
	nodes := selBankWAPTargets(t, body)
	for i, n := range nodes {
		want := ""
		if i == 0 {
			want = "_blank"
		}
		if n.Data != "a" || nodeAttr(n, "target") != want {
			t.Fatal("only first original child may open a new window")
		}
	}
	if strings.Count(body, "<a ") != 5 || strings.Count(body, "<br/>") != 1 {
		t.Fatal("modern navigation or original spacing changed")
	}
	for _, forbidden := range []string{"<form", "<input", "banktype", "godel", "INFO", "actual-getvs", ".aspx", "alipay_wap_bank", "payment-success"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("invented selector operation: %s", forbidden)
		}
	}
}

func TestNativeSelBankWAPCompactParagraphAndActualOrEmptyGetVS(t *testing.T) {
	v := selBankWAPFixture("1")
	output := selBankWAPHTML(t, v)
	body := selBankWAPBody(t, output)
	selBankWAPOrder(t, body, "<p>", "actual-error", "\u6211\u5f53\u524d\u7684RMB:\uffe512.34<br/>", "data-selbank-target=\"alipay-web\"", "</a><br/>", "data-selbank-target=\"alipay-wap\"", "</a><br/>", "data-selbank-target=\"yeepay\"", "</a><br/>", "data-selbank-target=\"selfpay\"", "</a><br/>", "actual-money\u201d<br/><br/>", "data-selbank-return", "actual-getvs", "</p>")
	if strings.Count(body, "<br/>") != 7 || strings.Contains(body, "class=\"subtitle\"") || strings.Contains(body, "class=\"content\"") || !strings.Contains(output, "<footer ") {
		t.Fatal("compact paragraph or normal footer changed")
	}
	v.VersionSwitch, v.ERROR = nil, nil
	body = selBankWAPBody(t, selBankWAPHTML(t, v))
	if strings.Contains(body, "actual-getvs") || strings.Contains(body, "actual-error") {
		t.Fatal("actual empty GetVS/ERROR gained synthetic output")
	}
	v.VersionSwitchConfirmed = false
	if err := ValidateNativeSelBankWAPView(v); err == nil {
		t.Fatal("unresolved compact GetVS admitted")
	}
	v.VersionSwitchConfirmed = true
	v.ERROR = &HomepageContent{Template: ""}
	if err := ValidateNativeSelBankWAPView(v); err == nil {
		t.Fatal("non-nil invalid fragment was silently treated as empty")
	}
}

func TestNativeSelBankWAPAllTwelveOriginalLanguageCalls(t *testing.T) {
	want := [12]string{
		"\u9009\u62e9\u652f\u4ed8\u65b9\u5f0f|\u8ad6\u58c7\u56de\u8907|select bank",
		"\u652f\u4ed8\u5b9d\u201c\u7535\u8111\u7248\u201d\u652f\u4ed8|\u652f\u4ed8\u5b9d\u201c\u7535\u8111\u7248\u201d\u652f\u4ed8|alipay web",
		"WAP\u652f\u4ed8\u5b9d|WAP\u652f\u4ed8\u4ed8\u5b9d|Back to list",
		"\u6613\u5b9d\u652f\u4ed8\uff08\u5404\u7c7b\u5361\u5145\u503c\uff09|\u6613\u5b9d\u652f\u4ed8\uff08\u5404\u7c7b\u5361\u5145\u503c\uff09|Back to list",
		"\u624b\u5de5\u8f6c\u5e10\u6c47\u6b3e\u652f\u4ed8|\u624b\u5de5\u8f6c\u5e10\u6c47\u6b3e\u652f\u4ed8|Back to list",
		"\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to list",
		"\u9009\u62e9\u652f\u4ed8\u65b9\u5f0f|\u9009\u62e9\u652f\u4ed8\u65b9\u5f0f|select bank",
		"\u652f\u4ed8\u5b9d\u201c\u7535\u8111\u7248\u201d\u652f\u4ed8|\u652f\u4ed8\u5b9d\u201c\u7535\u8111\u7248\u201d\u652f\u4ed8|alipay web",
		"\u652f\u4ed8\u5b9d\u201c\u624b\u673a\u7248\u201d\u652f\u4ed8|\u652f\u4ed8\u5b9d\u201c\u624b\u673a\u7248\u201d\u652f\u4ed8|alipay wap",
		"\u6613\u5b9d\u652f\u4ed8\uff08\u5404\u7c7b\u5361\u5145\u503c\uff09|\u6613\u5b9d\u652f\u4ed8\uff08\u5404\u7c7b\u5361\u5145\u503c\uff09|Back to list",
		"\u624b\u5de5\u8f6c\u5e10\u6c47\u6b3e\u652f\u4ed8|\u624b\u5de5\u8f6c\u5e10\u6c47\u6b3e\u652f\u4ed8|Back to list",
		"\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to list",
	}
	if nativeSelBankWAPLanguageSources != want {
		t.Fatal("source typo or branch-specific GetLang was changed")
	}
	for lang := 0; lang < 3; lang++ {
		for _, ver := range []string{"1", "3"} {
			v := selBankWAPFixture(ver)
			v.Lang = strconv.Itoa(lang)
			output := selBankWAPHTML(t, v)
			header := strings.Split(want[0], "|")[lang]
			if !strings.Contains(output, "<title>"+header+" - fixture-site</title>") {
				t.Fatal("original selected-language header changed")
			}
			body := selBankWAPBody(t, output)
			first, ret := 7, 11
			if ver == "1" {
				first, ret = 1, 5
			} else if !strings.Contains(body, "class=\"subtitle\">"+strings.Split(want[6], "|")[lang]) {
				t.Fatal("modern subtitle typo handling changed")
			}
			for i := 0; i < 4; i++ {
				if !strings.Contains(body, strconv.Itoa(i+1)+"."+strings.Split(want[first+i], "|")[lang]) {
					t.Fatal("numbered original translation missing")
				}
			}
			if !strings.Contains(body, "data-selbank-return>"+strings.Split(want[ret], "|")[lang]) {
				t.Fatal("original return label missing")
			}
		}
	}
}

func TestNativeSelBankWAPMissingChildrenKeepFourTypedUnavailableLabels(t *testing.T) {
	for _, ver := range []string{"1", "3"} {
		v := selBankWAPFixture(ver)
		for i := range v.Targets {
			v.Targets[i].Available = false
			v.Targets[i].URL = ""
			v.Targets[i].PendingReason = NativeSelBankWAPChildNotRegistered
		}
		body := selBankWAPBody(t, selBankWAPHTML(t, v))
		for i, n := range selBankWAPTargets(t, body) {
			if n.Data != "span" || nodeAttr(n, "href") != "" || nodeAttr(n, "aria-disabled") != "true" || nodeAttr(n, "data-native-dependency") != "CHILD_NOT_REGISTERED" || nodeAttr(n, "data-selbank-target") != v.Targets[i].Key {
				t.Fatal("missing owner became clickable, omitted, or reordered")
			}
		}
		if strings.Count(body, "<a ") != 1 || strings.Contains(body, "<form") || !strings.Contains(body, "href=\"/myfile.html?siteid=1000\"") {
			t.Fatal("unavailable menu lost actual return or gained financial controls")
		}
	}
}

func TestNativeSelBankWAPExactChildQueriesAndOriginalSID(t *testing.T) {
	v := selBankWAPFixture("3")
	v.SID = "fixture-original-sid"
	v.Targets[2].URL = "/chinabank_wap/myinfo.html?siteid=1000&sid=fixture-original-sid"
	if err := ValidateNativeSelBankWAPView(v); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativeSelBankWAPView(selBankWAPFixture("3")); err != nil {
		t.Fatal("original empty SID was discarded", err)
	}
	for _, mutate := range []func(*NativeSelBankWAPView){
		func(v *NativeSelBankWAPView) { v.Targets[0].URL += "&banktype=1" },
		func(v *NativeSelBankWAPView) { v.Targets[1].URL += "&sid=" },
		func(v *NativeSelBankWAPView) { v.Targets[2].URL = "/chinabank_wap/myinfo.html?siteid=1000" },
		func(v *NativeSelBankWAPView) { v.Targets[2].URL = "/chinabank_wap/myinfo.html?siteid=1000&sid=other" },
		func(v *NativeSelBankWAPView) { v.Targets[0].URL = "/chinabank_wap/alipay_wap.html?siteid=1000" },
		func(v *NativeSelBankWAPView) { v.Targets[0].URL = "/chinabank_wap/alipay_wap_web.html?siteid=1001" },
		func(v *NativeSelBankWAPView) { v.Targets[0].URL += "&siteid=1000" },
		func(v *NativeSelBankWAPView) { v.Targets[1].Key = v.Targets[0].Key },
		func(v *NativeSelBankWAPView) { v.Targets[0], v.Targets[1] = v.Targets[1], v.Targets[0] },
		func(v *NativeSelBankWAPView) { v.Targets[0].Available = false },
		func(v *NativeSelBankWAPView) { v.Targets[0].PendingReason = NativeSelBankWAPChildNotRegistered },
		func(v *NativeSelBankWAPView) {
			v.Targets[0].Available = false
			v.Targets[0].URL = ""
			v.Targets[0].PendingReason = "OTHER"
		},
		func(v *NativeSelBankWAPView) { v.ReturnURL += "&classid=0" },
		func(v *NativeSelBankWAPView) { v.ReturnURL += "&userid=1000&sid=" },
	} {
		bad := selBankWAPFixture("3")
		mutate(&bad)
		if err := ValidateNativeSelBankWAPView(bad); err == nil {
			t.Fatal("changed fixed role/query/availability was admitted")
		}
	}
}

func TestNativeSelBankWAPConfirmedElseVersionsAndPreformattedMoney(t *testing.T) {
	for _, ver := range []string{"2", "3", "4", "confirmed-else"} {
		v := selBankWAPFixture(ver)
		v.RMB = "-0.01"
		v.MoneyName = "actual<&>money"
		body := selBankWAPBody(t, selBankWAPHTML(t, v))
		if !strings.Contains(body, "data-selbank-wap-version=\""+ver+"\"") || !strings.Contains(body, "\uffe5-0.01") || !strings.Contains(body, "actual&lt;&amp;&gt;money") || strings.Contains(body, "<p>") {
			t.Fatal("actual else version or producer's f2/currency was rewritten")
		}
	}
	for _, mutate := range []func(*NativeSelBankWAPView){
		func(v *NativeSelBankWAPView) { v.Ver = "" },
		func(v *NativeSelBankWAPView) { v.Ver = "3\n" },
		func(v *NativeSelBankWAPView) { v.Ver = "3\t" },
		func(v *NativeSelBankWAPView) { v.Ver = string([]byte{0xff}) },
		func(v *NativeSelBankWAPView) { v.OriginalDisplayConfirmed = false },
		func(v *NativeSelBankWAPView) { v.RMB = "-.00" },
		func(v *NativeSelBankWAPView) { v.RMB = "1.2" },
		func(v *NativeSelBankWAPView) { v.RMB = "1,000.00" },
		func(v *NativeSelBankWAPView) { v.VersionSwitchConfirmed = true },
	} {
		v := selBankWAPFixture("3")
		mutate(&v)
		if err := ValidateNativeSelBankWAPView(v); err == nil {
			t.Fatal("unresolved original branch/f2 admitted")
		}
	}
}

func TestNativeSelBankWAPCustomVer3KeepsBodyAndResponseEndWithoutMutation(t *testing.T) {
	v := selBankWAPFixture("3")
	v.Stylesheets = []string{"/fixture/site.css"}
	v.CustomLayout = &NativePageLayout{Template: "<!doctype html><html lang=\"{{.Layout.HTMLLang}}\" data-kelin-unified=\"1\"><head>{{template \"native-page-head\" .}}</head><body class=\"kl-native\"><section class=\"actual-selected-layout\">{{template \"native-header\" .Layout}}{{template \"native-page-body\" .Page}}{{template \"native-footer\" .Layout}}</section></body></html>"}
	beforePage, beforeLayout := ClonePageContext(v.PageContext), *v.CustomLayout
	beforeError := *v.ERROR
	for i := 0; i < 2; i++ {
		output := selBankWAPHTML(t, v)
		selBankWAPTargets(t, selBankWAPBody(t, output))
		if !strings.Contains(output, "actual-selected-layout") || strings.Contains(output, "<footer ") || strings.Count(output, "data-original-response-end=\"true\"") != 1 || strings.Count(output, "<main ") != 1 {
			t.Fatal("selected layout dropped body or stacked default showDown")
		}
	}
	if !reflect.DeepEqual(v.PageContext, beforePage) || *v.CustomLayout != beforeLayout || !reflect.DeepEqual(v.ERROR, &beforeError) {
		t.Fatal("render changed producer-owned display data")
	}
	v.Ver, v.VersionSwitchConfirmed = "1", true
	if err := ValidateNativeSelBankWAPView(v); err == nil {
		t.Fatal("compact source invented selected custom layout")
	}
}

type selBankWAPServiceFixture struct {
	result            NativeSelBankWAPResult
	err               error
	calls             int
	request           *http.Request
	ctx               context.Context
	rawQuery, rawBody string
}

func (s *selBankWAPServiceFixture) ResolveNativeSelBankWAP(ctx context.Context, r *http.Request) (NativeSelBankWAPResult, error) {
	s.calls++
	s.request, s.ctx, s.rawQuery = r, ctx, r.URL.RawQuery
	if r.Body != nil {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return NativeSelBankWAPResult{}, err
		}
		s.rawBody = string(body)
	}
	return s.result, s.err
}

func selBankWAPRouter(t *testing.T, service *selBankWAPServiceFixture) *gin.Engine {
	t.Helper()
	f, err := NewNativeSelBankWAPFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNativeSelBankWAPGETPOSTPassSameOriginalRequestOnceAndOwnCSS(t *testing.T) {
	type marker struct{}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		s := &selBankWAPServiceFixture{result: NativeSelBankWAPResult{Status: 200, View: selBankWAPFixture("3")}}
		r := selBankWAPRouter(t, s)
		ctx := context.WithValue(context.Background(), marker{}, "fixture-context")
		raw := "action=godel&action=other&RMB=999.99"
		req := httptest.NewRequest(method, NativeSelBankWAPPath+"?siteid=1000&action=godel&action=other&RMB=999.99", strings.NewReader(raw)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 200 || s.calls != 1 || s.request != req || s.ctx != ctx || s.rawQuery != req.URL.RawQuery || s.rawBody != raw {
			t.Fatal("frontend parsed, replaced, or retried provider input")
		}
		body := selBankWAPBody(t, w.Body.String())
		if strings.Contains(body, "999.99") || strings.Contains(body, "godel") || !strings.Contains(body, "12.34") {
			t.Fatal("query action/RMB became selector state")
		}
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, NativeSelBankWAPStylesheetPath, nil))
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/css") || !strings.Contains(w.Body.String(), "overflow-wrap:anywhere") || s.calls != 1 {
			t.Fatal("own CSS route reached provider or missing")
		}
	}
}

func TestNativeSelBankWAPMissingServiceAndWholeBatchCollisionAreAtomic(t *testing.T) {
	var nilService *selBankWAPServiceFixture
	for _, service := range []NativeSelBankWAPPageService{nil, nilService} {
		if f, err := NewNativeSelBankWAPFrontend(service); err == nil || f != nil {
			t.Fatal("nil or typed nil service admitted")
		}
	}
	var missing *NativeSelBankWAPFrontend
	if err := missing.RegisterNativeRoutes(gin.New()); err == nil {
		t.Fatal("nil frontend registered")
	}
	f, _ := NewNativeSelBankWAPFrontend(&selBankWAPServiceFixture{})
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil engine admitted")
	}
	for _, item := range []struct{ method, path string }{
		{"GET", StylesheetPath}, {"GET", NativeSelBankWAPPath}, {"GET", "/chinabank_wap/*path"},
		{"POST", "/chinabank_wap/:page"}, {"GET", "/Template/*path"}, {"GET", NativeSelBankWAPStylesheetPath},
	} {
		r := gin.New()
		r.Handle(item.method, item.path, func(c *gin.Context) { c.Status(204) })
		before := r.Routes()
		if err := f.RegisterNativeRoutes(r); err == nil || len(before) != len(r.Routes()) {
			t.Fatal("conflicting batch partially mutated engine")
		}
		for i, route := range r.Routes() {
			if route.Method != before[i].Method || route.Path != before[i].Path || route.Handler != before[i].Handler {
				t.Fatal("conflicting registration changed an existing handler")
			}
		}
	}
	r := gin.New()
	if err := registerNativeRoutes(r, nil); err != nil {
		t.Fatal(err)
	}
	before := len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err != nil || len(r.Routes()) != before+3 {
		t.Fatal("complete existing common assets not reused", err)
	}
	before = len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != before {
		t.Fatal("duplicate registration mutated engine")
	}
}

func TestNativeSelBankWAPAtomicRejectedResultsAndActualRedirectDenial(t *testing.T) {
	for _, mutate := range []func(*NativeSelBankWAPResult){
		func(r *NativeSelBankWAPResult) { r.View.Targets[3].URL += "&banktype=3" },
		func(r *NativeSelBankWAPResult) { r.SetCookies = append(r.SetCookies, "broken\r\ncookie") },
		func(r *NativeSelBankWAPResult) { r.Status = 204 },
		func(r *NativeSelBankWAPResult) { r.Status = 303; r.RedirectURL = "/login.html?siteid=1000" },
		func(r *NativeSelBankWAPResult) {
			r.Status = 303
			r.View = NativeSelBankWAPView{}
			r.RedirectURL = "/login.html?siteid=01000"
		},
		func(r *NativeSelBankWAPResult) {
			r.Status = 303
			r.View = NativeSelBankWAPView{}
			r.RedirectURL = "/login.html?siteid=1000&sid=fixture"
		},
		func(r *NativeSelBankWAPResult) {
			r.View.CustomLayout = &NativePageLayout{Template: "invalid-later-layout"}
		},
	} {
		result := NativeSelBankWAPResult{Status: 200, SetCookies: []string{"fixture=one; Path=/"}, View: selBankWAPFixture("3")}
		mutate(&result)
		s := &selBankWAPServiceFixture{result: result}
		r := selBankWAPRouter(t, s)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", NativeSelBankWAPPath, nil))
		if w.Code != 503 || s.calls != 1 || len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "12.34") {
			t.Fatal("invalid late result leaked private body, cookies, Location, or retried")
		}
	}
	for _, status := range []int{302, 303, 401, 403} {
		result := NativeSelBankWAPResult{Status: status, SetCookies: []string{"fixture=one; Path=/"}}
		if status < 400 {
			result.RedirectURL = "/login.html?siteid=1000"
		}
		s := &selBankWAPServiceFixture{result: result}
		r := selBankWAPRouter(t, s)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", NativeSelBankWAPPath, nil))
		if w.Code != status || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 1 || w.Header().Get("Location") != result.RedirectURL {
			t.Fatal("actual zero-view redirect/empty denial was fabricated as selector READY")
		}
	}
	s := &selBankWAPServiceFixture{err: errors.New("actual-provider-failure")}
	w := httptest.NewRecorder()
	selBankWAPRouter(t, s).ServeHTTP(w, httptest.NewRequest("GET", NativeSelBankWAPPath, nil))
	if w.Code != 503 || s.calls != 1 {
		t.Fatal("provider failure gained fallback or retry")
	}
	v := selBankWAPFixture("3")
	if body, err := RenderNativeSelBankWAPHTML(nil, v); err == nil || body != nil {
		t.Fatal("nil render context admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if body, err := RenderNativeSelBankWAPHTML(ctx, v); !errors.Is(err, context.Canceled) || body != nil {
		t.Fatal("canceled render context admitted")
	}
}
