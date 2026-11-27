package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func registrationActivationFixture(outcome RegistrationOutcome) RegistrationView {
	a := &RegistrationActivationDisplay{Login: BookListLink{Key: "login", Label: "\u70b9\u51fb\u6b64\u767b\u5f55", URL: "/waplogin.html?siteid=1000"}}
	if outcome == RegistrationActivationSucceeded {
		a.Nickname, a.UserID = "actual nickname", "1001"
	}
	return RegistrationView{PageContext: PageContext{SiteID: "1000", ClassID: "0", Lang: "0"}, Outcome: outcome, Activation: a}
}

func registrationActivationRender(t *testing.T, view RegistrationView) string {
	t.Helper()
	var output bytes.Buffer
	if err := RenderRegistration(&output, view); err != nil {
		t.Fatal(err)
	}
	return output.String()
}

func registrationActivationNode(t *testing.T, body, attribute, value string) *html.Node {
	t.Helper()
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return registrationActivationDocumentNode(t, document, attribute, value)
}

func registrationActivationDocumentNode(t *testing.T, document *html.Node, attribute, value string) *html.Node {
	t.Helper()
	var found []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			for _, attr := range node.Attr {
				if attr.Key == attribute && attr.Val == value {
					found = append(found, node)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)
	if len(found) != 1 {
		t.Fatalf("expected one %s=%s, got %d", attribute, value, len(found))
	}
	return found[0]
}

func registrationActivationText(node *html.Node) string {
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			text.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return text.String()
}

func registrationActivationPublicDocument(document *html.Node) error {
	var check func(*html.Node) error
	check = func(node *html.Node) error {
		if node.Type == html.ElementNode {
			if strings.EqualFold(nodeAttr(node, "name"), "sid") {
				return errors.New("activation document carries a SID field")
			}
			for _, attr := range node.Attr {
				if attr.Key != "href" && attr.Key != "action" && attr.Key != "src" {
					continue
				}
				target, err := url.Parse(attr.Val)
				if err != nil {
					return errors.New("activation document has an invalid URL attribute")
				}
				query, err := url.ParseQuery(target.RawQuery)
				if err != nil {
					return errors.New("activation document has an invalid URL query")
				}
				for key := range query {
					if strings.EqualFold(key, "sid") {
						return errors.New("activation document URL carries a SID query key")
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := check(child); err != nil {
				return err
			}
		}
		return nil
	}
	return check(document)
}

func TestRegistrationActivationOriginalShowTipAndBtBoxPosition(t *testing.T) {
	// Inspect decoded query keys, not the "sid=" suffix inside legitimate classid.
	cases := []struct {
		name, markup string
		wantError    bool
	}{
		{"classid-navigation", `<a href="/wapindex.html?classid=0&amp;siteid=1000">home</a>`, false},
		{"classid-action-src", `<form action="/wapreg.html?classid=0"><img src="/captcha.gif?classid=0"></form>`, false},
		{"empty-sid", `<a href="/wapindex.html?sid=">home</a>`, true},
		{"nonempty-sid", `<a href="/wapindex.html?sid=private">home</a>`, true},
		{"casefold-sid", `<a href="/wapindex.html?SID=private">home</a>`, true},
		{"encoded-sid-key", `<a href="/wapindex.html?%73id=private">home</a>`, true},
		{"encoded-casefold-key", `<a href="/wapindex.html?%53%49%44=">home</a>`, true},
		{"duplicate-sid", `<a href="/wapindex.html?sid=&amp;sid=private">home</a>`, true},
		{"encoded-duplicate-sid", `<a href="/wapindex.html?sid=&amp;%73id=private">home</a>`, true},
		{"action-sid", `<form action="/wapreg.html?sid="></form>`, true},
		{"src-sid", `<img src="/captcha.gif?sid=private">`, true},
		{"hidden-sid", `<input type="hidden" name="sid" value="">`, true},
		{"hidden-casefold-sid", `<input type="hidden" name="SID" value="private">`, true},
		{"bad-query-escape", `<a href="/wapindex.html?%ZZ=value">home</a>`, true},
		{"bad-url-escape", `<img src="/%ZZ">`, true},
	}
	for _, test := range cases {
		t.Run("privacy/"+test.name, func(t *testing.T) {
			document, err := html.Parse(strings.NewReader(test.markup))
			if err != nil {
				t.Fatal(err)
			}
			if err := registrationActivationPublicDocument(document); (err != nil) != test.wantError {
				t.Fatalf("SID document gate mismatch: got error %v, want error %v", err, test.wantError)
			}
		})
	}
	for _, outcome := range []RegistrationOutcome{RegistrationActivationSucceeded, RegistrationActivationFailed} {
		view := registrationActivationFixture(outcome)
		body := registrationActivationRender(t, view)
		document, err := html.Parse(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if err := registrationActivationPublicDocument(document); err != nil {
			t.Fatal(err)
		}
		tip := registrationActivationDocumentNode(t, document, "data-registration-slot", "activation-terminal")
		login := registrationActivationDocumentNode(t, document, "data-registration-link", "login")
		if nodeAttr(tip, "class") != "tip" || tip.Parent.Data != "main" || login.Data != "a" ||
			nodeAttr(login.Parent, "class") != "bt1" || nodeAttr(login.Parent.Parent, "class") != "btBox" || login.Parent.Parent.Parent != tip ||
			nodeAttr(login, "href") != "/waplogin.html?siteid=1000" || strings.TrimSpace(registrationActivationText(login)) != "点击此登录" {
			t.Fatal("original terminal placement or btBox/bt1/login hierarchy changed")
		}
		want := "恭喜您，会员昵称：actual nickname(ID:1001)帐号激活成功。"
		if outcome == RegistrationActivationFailed {
			want = "抱歉，帐号激活失败，原因:可能已激活，或校验码对不上，或会员不存在。"
		}
		if !strings.HasPrefix(strings.TrimSpace(registrationActivationText(tip)), want) {
			t.Fatal("original fixed activation text changed")
		}
		for _, forbidden := range []string{`id="registration-title"`, `class="kl-registration"`, `data-registration-slot="form"`,
			`data-registration-slot="sms"`, `data-registration-slot="receipt"`, `data-registration-slot="return"`, "topassword", "Mail result", `name="sid"`, "http-equiv=\"refresh\""} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("activation became a creation/card/credential/redirect page: %s", forbidden)
			}
		}
		if outcome == RegistrationActivationFailed && strings.Contains(body, "(ID:") {
			t.Fatal("failed activation exposed an identity")
		}
	}
}

func TestRegistrationActivationNicknameEscapedAndOriginalStringsInAllLanguages(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		view := registrationActivationFixture(RegistrationActivationSucceeded)
		view.Lang, view.Activation.Nickname = lang, `<script>alert("nickname")</script>&`
		body := registrationActivationRender(t, view)
		if strings.Contains(body, `<script>alert("nickname")</script>`) || !strings.Contains(body, "&lt;script&gt;") {
			t.Fatal("nickname became trusted raw HTML")
		}
		tip := registrationActivationNode(t, body, "data-registration-slot", "activation-terminal")
		if !strings.HasPrefix(strings.TrimSpace(registrationActivationText(tip)), "恭喜您，会员昵称："+view.Activation.Nickname+"(ID:1001)帐号激活成功。") {
			t.Fatal("plain actual nickname or original Chinese terminal text changed")
		}
		failed := registrationActivationFixture(RegistrationActivationFailed)
		failed.Lang = lang
		if !strings.Contains(registrationActivationRender(t, failed), "抱歉，帐号激活失败，原因:") {
			t.Fatal("original failure text was replaced by a language-specific invention")
		}
	}
}

func TestRegistrationActivationValidatesActualIdentityAndExclusiveStates(t *testing.T) {
	// Original checkuser dispatch precedes registration mode checks.
	for _, mode := range []string{"", "2", "5"} {
		view := registrationActivationFixture(RegistrationActivationSucceeded)
		view.Mode = mode
		if err := ValidateRegistrationView(view); err != nil {
			t.Fatalf("activation was gated by registration mode %q: %v", mode, err)
		}
	}
	changes := []func(*RegistrationView){
		func(v *RegistrationView) { v.Activation = nil },
		func(v *RegistrationView) { v.Activation.UserID = "0" },
		func(v *RegistrationView) { v.Activation.UserID = "01001" },
		func(v *RegistrationView) { v.Form = &RegistrationManualForm{} },
		func(v *RegistrationView) { v.SMS = &RegistrationSMSDisplay{} },
		func(v *RegistrationView) { v.Receipt = &RegistrationReceipt{} },
		func(v *RegistrationView) { v.Message = "raw activation error/code must not be shown" },
		func(v *RegistrationView) { v.Remark = "extra creation panel" },
		func(v *RegistrationView) { v.ReturnLinks = []BookListLink{v.Activation.Login} },
		func(v *RegistrationView) { v.SID = "private SID" },
		func(v *RegistrationView) { v.SiteID = "0" },
	}
	for _, change := range changes {
		view := registrationActivationFixture(RegistrationActivationSucceeded)
		change(&view)
		if err := ValidateRegistrationView(view); err == nil {
			t.Fatal("invalid or mixed activation state accepted")
		}
	}
	for _, field := range []string{"nickname", "id"} {
		view := registrationActivationFixture(RegistrationActivationFailed)
		if field == "nickname" {
			view.Activation.Nickname = "not-for-failure"
		} else {
			view.Activation.UserID = "1001"
		}
		if err := ValidateRegistrationView(view); err == nil {
			t.Fatal("failure with identity accepted")
		}
	}
	for _, outcome := range []RegistrationOutcome{RegistrationForm, RegistrationCreated, RegistrationPending, RegistrationReviewRequired} {
		view := registrationActivationFixture(RegistrationActivationSucceeded)
		view.Outcome = outcome
		if err := ValidateRegistrationView(view); err == nil {
			t.Fatal("activation data allowed on another outcome")
		}
	}
}

func TestRegistrationActivationRequiresExactNativeSiteLoginWithoutPrivateQuery(t *testing.T) {
	for _, raw := range []string{"", "/waplogin.html?siteid=2000", "/waplogin.html?siteid=1000&siteid=1000",
		"/waplogin.html?siteid=1000&sid=", "/waplogin.html?siteid=1000&sid=secret", "/waplogin.html?siteid=1000&classid=0",
		"/waplogin.html?siteid=1000&checkcode=secret", "/waplogin.aspx?siteid=1000", "/admin/login.html?siteid=1000",
		"https://site.example.invalid/waplogin.html?siteid=1000", "//site.example.invalid/waplogin.html?siteid=1000"} {
		view := registrationActivationFixture(RegistrationActivationSucceeded)
		view.Activation.Login.URL = raw
		if err := ValidateRegistrationView(view); err == nil {
			t.Fatalf("unsafe/private/wrong-site login accepted: %s", raw)
		}
	}
	for _, field := range []string{"key", "label"} {
		view := registrationActivationFixture(RegistrationActivationFailed)
		if field == "key" {
			view.Activation.Login.Key = "auto-login"
		} else {
			view.Activation.Login.Label = "continue account creation"
		}
		if err := ValidateRegistrationView(view); err == nil {
			t.Fatal("original mandatory login capability changed")
		}
	}
}

func TestRegistrationActivationCloneAndSharedOriginalCustomLayout(t *testing.T) {
	view := registrationActivationFixture(RegistrationActivationSucceeded)
	view.Stylesheets = []string{"/css/real-site.css"}
	view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native"><div class="original-wrapper">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</div></body></html>`}
	copy := cloneRegistrationView(view)
	copy.Activation.Nickname, copy.Activation.Login.URL = "changed", "/waplogin.html?siteid=2000"
	copy.Stylesheets[0] = "/css/changed.css"
	copy.CustomLayout.Template = "changed"
	if view.Activation.Nickname != "actual nickname" || view.Activation.Login.URL != "/waplogin.html?siteid=1000" ||
		view.Stylesheets[0] != "/css/real-site.css" || view.CustomLayout.Template == "changed" {
		t.Fatal("activation or shared provider buffers were not deeply cloned")
	}
	body := registrationActivationRender(t, view)
	if !strings.Contains(body, "original-wrapper") || !strings.Contains(body, "/css/real-site.css") ||
		!strings.Contains(body, "data-registration-slot=\"activation-terminal\"") || len(view.Stylesheets) != 1 {
		t.Fatal("real original/custom common layout or provider buffers were changed")
	}
}

type registrationActivationServiceFixture struct {
	result  RegistrationResult
	err     error
	calls   int
	request *http.Request
	parsed  bool
}

func (s *registrationActivationServiceFixture) LoadRegistrationPage(_ context.Context, r *http.Request) (RegistrationResult, error) {
	s.calls++
	s.request, s.parsed = r, r.Form != nil || r.PostForm != nil
	return s.result, s.err
}

func registrationActivationEngine(t *testing.T, service *registrationActivationServiceFixture) *gin.Engine {
	t.Helper()
	f, err := NewRegistrationFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRegistrationActivationActualRegistrarStillDelegatesOriginalGETOnce(t *testing.T) {
	for _, outcome := range []RegistrationOutcome{RegistrationActivationSucceeded, RegistrationActivationFailed} {
		service := &registrationActivationServiceFixture{result: RegistrationResult{Status: http.StatusOK, View: registrationActivationFixture(outcome), SetCookies: []string{"native-session=header-only; Path=/; HttpOnly"}}}
		r := registrationActivationEngine(t, service)
		request := httptest.NewRequest(http.MethodGet, RegistrationPath+"?action=checkuser&siteid=1000&touserid=1001&checkcode=private-check-code", nil)
		out := httptest.NewRecorder()
		r.ServeHTTP(out, request)
		if out.Code != http.StatusOK || service.calls != 1 || service.request != request || service.parsed ||
			out.Header().Get("Location") != "" || out.Header().Get("Cache-Control") != "no-store" || out.Header().Get("Set-Cookie") == "" {
			t.Fatal("activation GET was parsed, redirected, logged in or not delegated once")
		}
		for _, forbidden := range []string{"private-check-code", "header-only", "checkcode", "touserid", ".aspx", "topassword"} {
			if strings.Contains(out.Body.String(), forbidden) {
				t.Fatal("submitted activation code/private context was reflected")
			}
		}
	}
}

func TestRegistrationActivationRegistrarRequiresHTTP200AndNeverFakeFailureAfterError(t *testing.T) {
	for _, outcome := range []RegistrationOutcome{RegistrationActivationSucceeded, RegistrationActivationFailed} {
		if !registrationStatusMatches(outcome, http.StatusOK) || registrationStatusMatches(outcome, http.StatusForbidden) || registrationStatusMatches(outcome, http.StatusSeeOther) {
			t.Fatal("activation terminal status is not exactly HTTP 200")
		}
		for _, result := range []RegistrationResult{
			{Status: http.StatusForbidden, View: registrationActivationFixture(outcome)},
			{Status: http.StatusSeeOther, View: registrationActivationFixture(outcome), RedirectURL: "/waplogin.html?siteid=1000"},
		} {
			service := &registrationActivationServiceFixture{result: result}
			out := httptest.NewRecorder()
			registrationActivationEngine(t, service).ServeHTTP(out, httptest.NewRequest(http.MethodGet, RegistrationPath, nil))
			if out.Code != http.StatusServiceUnavailable || strings.Contains(out.Body.String(), "activation-terminal") || out.Header().Get("Location") != "" {
				t.Fatal("inconsistent/redirect terminal became successful or failed activation")
			}
		}
	}
	service := &registrationActivationServiceFixture{result: RegistrationResult{Status: http.StatusOK, View: registrationActivationFixture(RegistrationActivationFailed)}, err: errors.New("uncertain mutation private SQL/error/code")}
	out := httptest.NewRecorder()
	registrationActivationEngine(t, service).ServeHTTP(out, httptest.NewRequest(http.MethodGet, RegistrationPath, nil))
	if out.Code != http.StatusServiceUnavailable || out.Body.String() != "FUNCTION_UNAVAILABLE\n" {
		t.Fatal("uncertain mutation was mapped to a fake activation failure or raw error")
	}
}
