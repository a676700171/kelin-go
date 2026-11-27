package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

// Authored only. These display/service doubles do not prove real RMB, merchant
// configuration, orders, redirects, payment settlement or installed routing.
func alipayWAPEntryTestView() NativeAlipayWAPEntry {
	return NativeAlipayWAPEntry{PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "test", Lang: "0"},
		IsClose: "1", UserID: "1000", RMB: "12.34", R: "opaque&value"}
}

func alipayWAPEntryTestTarget(t *testing.T) *NativeAlipayWAPPaymentTarget {
	t.Helper()
	// Two seconds is a test-supplied conversion, not a production timer claim.
	p, err := NewNativeAlipayWAPTargetPolicy("https://payments.test/gateway.do", 2)
	if err != nil {
		t.Fatal(err)
	}
	v, err := NewNativeAlipayWAPPaymentTarget("https://payments.test/gateway.do?order=example&sign=example", "1000", "1000", p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func alipayWAPEntryTestRender(t *testing.T, v NativeAlipayWAPEntry) string {
	t.Helper()
	var b bytes.Buffer
	if err := RenderNativeAlipayWAPEntry(&b, v); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestNativeAlipayWAPEntryOriginalGETControls(t *testing.T) {
	v := alipayWAPEntryTestView()
	body := alipayWAPEntryTestRender(t, v)
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var form *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Data == "form" && nodeAttr(n, "name") == "f" {
			if form != nil {
				t.Fatal("duplicate original form")
			}
			form = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if form == nil || nodeAttr(form, "method") != "get" || nodeAttr(form, "action") != NativeAlipayWAPProcessingPath {
		t.Fatal("original GET form missing")
	}
	var names []string
	for c := form.FirstChild; c != nil; c = c.NextSibling {
		if c.Data == "input" {
			names = append(names, nodeAttr(c, "name"))
			if nodeAttr(c, "name") == "total_fee" && (nodeAttr(c, "type") != "text" || nodeAttr(c, "value") != "" || nodeAttr(c, "min") != "" || nodeAttr(c, "pattern") != "") {
				t.Fatal("frontend invented amount defaults/rules")
			}
			if nodeAttr(c, "name") == "r" && nodeAttr(c, "value") != v.R {
				t.Fatal("r value changed")
			}
		}
	}
	if strings.Join(names, "|") != "total_fee|action|siteid|userid|r|g" {
		t.Fatalf("wrong original field order: %v", names)
	}
	if !strings.Contains(body, "12.34") || strings.Contains(body, "name=\"sid\"") {
		t.Fatal("real supplied RMB or no-SID protocol lost")
	}
}

func TestNativeAlipayWAPEntryIndependentHeadAndBodyBranches(t *testing.T) {
	for _, state := range []struct {
		name, closed, action string
		form, goBranch       bool
	}{
		{"closed", "0", "go", false, false}, {"form", "1", "", true, false},
		{"go", "1", "go", false, true}, {"unknown", "1", "other", false, false},
	} {
		t.Run(state.name, func(t *testing.T) {
			v := alipayWAPEntryTestView()
			v.IsClose, v.Action, v.INFO, v.ERROR, v.Token = state.closed, state.action, "OK", "source-error", "source-token:"
			v.PaymentTarget = alipayWAPEntryTestTarget(t)
			body := alipayWAPEntryTestRender(t, v)
			if !strings.Contains(body, "http-equiv=\"refresh\"") {
				t.Fatal("INFO=OK timer was wrongly coupled to body branch")
			}
			if strings.Contains(body, "name=\"total_fee\"") != state.form {
				t.Fatal("form branch precedence changed")
			}
			if strings.Contains(body, "source-token:source-error") != state.goBranch || strings.Contains(body, "data-alipay-wap-entry-action=\"payment\"") != state.goBranch || strings.Contains(body, "data-alipay-wap-entry-action=\"back\"") != state.goBranch {
				t.Fatal("independent go feedback/back branches changed")
			}
			if !strings.Contains(body, "data-alipay-wap-entry-action=\"parent\"") {
				t.Fatal("common parent return lost")
			}
		})
	}
}

func TestNativeAlipayWAPEntryErrorDoesNotRequireOrImplyOK(t *testing.T) {
	v := alipayWAPEntryTestView()
	v.Action, v.ERROR, v.Token = "go", "<script>error</script>", "prefix:"
	body := alipayWAPEntryTestRender(t, v)
	if !strings.Contains(body, "prefix:&lt;script&gt;error&lt;/script&gt;") || strings.Contains(body, "http-equiv=\"refresh\"") {
		t.Fatal("error escaping or independent INFO condition changed")
	}
}

func TestNativeAlipayWAPEntryRemarkOriginalMarkupAndCustomLayout(t *testing.T) {
	v := alipayWAPEntryTestView()
	v.Action, v.INFO, v.PaymentTarget = "go", "OK", alipayWAPEntryTestTarget(t)
	v.Remark = &HomepageContent{Template: `<b>{{index .Values "remark"}}</b><br><a href="https://merchant.test/help">help</a>`, Values: map[string]string{"remark": "original <text>"}}
	v.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native kl-native-reference"><section class="original-shell">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</section></body></html>`}
	body := alipayWAPEntryTestRender(t, v)
	if !strings.Contains(body, `<b>original &lt;text&gt;</b>`) || !strings.Contains(body, `href="https://merchant.test/help"`) || !strings.Contains(body, `original-shell`) || !strings.Contains(body, `gateway.do?order=example`) {
		t.Fatal("typed remark, original shell or bound payment target lost")
	}
	v.Remark = &HomepageContent{Template: `<meta http-equiv="refresh" content="0;url=https://evil.test">`}
	var out bytes.Buffer
	if RenderNativeAlipayWAPEntry(&out, v) == nil || out.Len() != 0 {
		t.Fatal("remark metadata override was emitted")
	}
}

func TestNativeAlipayWAPEntryPaymentTargetPolicy(t *testing.T) {
	p, err := NewNativeAlipayWAPTargetPolicy("https://payments.test/gateway.do", 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"https://evil.test/gateway.do", "https://payments.test/other", "https://payments.test@gateway.test/gateway.do", "javascript:alert(1)", "https://payments.test/gateway.do#fragment", "https://payments.test/gateway.do?return=%2Flegacy.aspx"} {
		if _, err := NewNativeAlipayWAPPaymentTarget(target, "1000", "1000", p); err == nil {
			t.Fatalf("untrusted target accepted: %s", target)
		}
	}
	v := alipayWAPEntryTestView()
	v.INFO = "OK"
	var out bytes.Buffer
	if RenderNativeAlipayWAPEntry(&out, v) == nil || out.Len() != 0 {
		t.Fatal("INFO=OK without a real target capability emitted")
	}
	v.PaymentTarget = alipayWAPEntryTestTarget(t)
	v.UserID = "1001"
	if RenderNativeAlipayWAPEntry(&out, v) == nil {
		t.Fatal("payment target crossed actor")
	}
}

type alipayWAPEntryTestService struct {
	calls   int
	request *http.Request
	result  NativeAlipayWAPEntryResult
	err     error
}

func (s *alipayWAPEntryTestService) ResolveNativeAlipayWAPEntry(_ context.Context, r *http.Request) (NativeAlipayWAPEntryResult, error) {
	s.calls++
	s.request = r
	return s.result, s.err
}

func TestNativeAlipayWAPEntryGETRegistrarAndSingleRealResolver(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &alipayWAPEntryTestService{result: NativeAlipayWAPEntryResult{Status: 200, View: alipayWAPEntryTestView()}}
	f, err := NewNativeAlipayWAPEntryFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, NativeAlipayWAPEntryPath+"?siteid=1000&r=a%26b", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, request)
	if w.Code != 200 || s.calls != 1 || s.request != request || s.request.URL.RawQuery != "siteid=1000&r=a%26b" {
		t.Fatal("original request was rebuilt, duplicated or lost")
	}
	for _, target := range []struct{ method, path string }{{"POST", NativeAlipayWAPEntryPath}, {"GET", NativeAlipayWAPProcessingPath}, {"GET", "/chinabank_wap/alipay_wap_web.aspx"}} {
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(target.method, target.path, nil))
		if w.Code == 200 || s.calls != 1 {
			t.Fatal("unimplemented processing/POST/ASPX route falsely served")
		}
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", NativeAlipayWAPEntryStylesheetPath, nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "text/css") || !strings.Contains(w.Body.String(), "32px") || s.calls != 1 {
		t.Fatal("stylesheet is not independently served")
	}
	if err := f.RegisterNativeRoutes(r); err == nil {
		t.Fatal("duplicate registrar did not fail")
	}
}

func TestNativeAlipayWAPEntryUnavailableAndAdmissionRedirect(t *testing.T) {
	if _, err := NewNativeAlipayWAPEntryFrontend(nil); err == nil {
		t.Fatal("missing real service accepted")
	}
	var typedNil *alipayWAPEntryTestService
	if _, err := NewNativeAlipayWAPEntryFrontend(typedNil); err == nil {
		t.Fatal("typed nil real service accepted")
	}
	for _, target := range []string{"https://evil.test/", "//evil.test/", NativeAlipayWAPEntryPath + "?toURL=https%3A%2F%2Fevil.test", "/waplogin.aspx?siteid=1000"} {
		if nativeAlipayWAPAdmissionRedirect(target) {
			t.Fatal("arbitrary redirect accepted")
		}
	}
	s := &alipayWAPEntryTestService{err: errors.New("private diagnostic must not escape")}
	f, _ := NewNativeAlipayWAPEntryFrontend(s)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", NativeAlipayWAPEntryPath, nil))
	if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "private diagnostic") {
		t.Fatal("service error was exposed or forged as success")
	}
}
