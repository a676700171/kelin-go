package frontend

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func waBaoPasswordTestView(page WaBaoPage) WaBaoManagementPasswordView {
	return WaBaoManagementPasswordView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "test-only", Lang: "0"},
		Page: page, SourceVersion: "2", Prompt: WaBaoManagementPasswordRequired,
		FormActionURL: waBaoPath(page), QueryFields: []NativeHiddenField{{"siteid", "1000"}, {"classid", "0"}, {"type", "2"}},
		HomeURL: "/wapindex.html?siteid=1000", ClientIP: "192.0.2.1", OriginalPromptConfirmed: true, TerminalConfirmed: true}
}

func TestWaBaoManagementPasswordOriginalModernStructure(t *testing.T) {
	for _, page := range []WaBaoPage{WaBaoRebate, WaBaoRanking} {
		v := waBaoPasswordTestView(page)
		var out bytes.Buffer
		if err := RenderWaBaoManagementPassword(&out, v); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		last := -1
		for _, marker := range []string{`class="subtitle"`, `class="tip"`, `class="content"`, `form name="go"`, `type="password" name="needpassword" class="txt" value=""`, `name="siteid"`, `name="classid"`, `name="type" value="2"`, `name="sid"`, `type="submit" name="go" class="btn"`, `class="ipline"`, `class="btBox"`, `class="bt1"`, `href="/wapindex.html?siteid=1000"`, `data-native-slot="footer"`} {
			at := strings.Index(body, marker)
			if at <= last {
				t.Fatalf("original challenge order changed at %s", marker)
			}
			last = at
		}
		if strings.Contains(body, `class="title"`) || strings.Contains(body, `class="mylink"`) || strings.Contains(body, `name="per"`) || strings.Contains(body, `name="num"`) || strings.Contains(body, `name="message"`) || strings.Contains(body, ".aspx") {
			t.Fatal("old helper chrome or ordinary business form was restored")
		}
	}
}

func TestWaBaoManagementPasswordRejectedAndLiteralFormLabels(t *testing.T) {
	v := waBaoPasswordTestView(WaBaoRanking)
	v.Prompt, v.Lang, v.ShowDisableHint = WaBaoManagementPasswordRejected, "2", true
	var out bytes.Buffer
	if err := RenderWaBaoManagementPassword(&out, v); err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"show my password", ">Tips:</div>", ">back Index</a>", `<b>&#23494;&#30721;&#38169;&#35823;&#65281;</b><br/>`, `value="&#30830;&#23450;"`, "192.0.2.1", "KL_WAPAdmin_NeedPassWord"} {
		if !strings.Contains(out.String(), marker) {
			t.Fatalf("original rejected/lang/IP label lost: %s", marker)
		}
	}
}

func TestWaBaoManagementPasswordQueryFieldsAndAdditionalSID(t *testing.T) {
	v := waBaoPasswordTestView(WaBaoRanking)
	v.QueryFields = append(v.QueryFields, NativeHiddenField{"n", "source-replaced-value"}, NativeHiddenField{"go", "source-submit-label"}, NativeHiddenField{"sid", ""})
	var out bytes.Buffer
	if err := RenderWaBaoManagementPassword(&out, v); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), `name="sid" value=""`) != 2 {
		t.Fatal("original query SID plus additional SID emission was normalized away")
	}
	if !strings.Contains(out.String(), `type="hidden" name="n" value="source-replaced-value"`) || !strings.Contains(out.String(), `type="hidden" name="go" value="source-submit-label"`) {
		t.Fatal("original merged POST fields were erased from challenge projection")
	}
	v.QueryFields = append(v.QueryFields, NativeHiddenField{"siteid", "1000"})
	out.Reset()
	if err := RenderWaBaoManagementPassword(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("duplicate query emissions violate latest first-name deduplication")
	}
}

func TestWaBaoManagementTerminalResultMutualExclusionAndStatus(t *testing.T) {
	v := waBaoPasswordTestView(WaBaoRanking)
	r := WaBaoResult{Status: 200, PasswordChallenge: &v}
	if err := ValidateWaBaoManagementPasswordResult(r, WaBaoRanking); err != nil {
		t.Fatal(err)
	}
	r.View = WaBaoView{Page: WaBaoRanking}
	if err := ValidateWaBaoManagementPasswordResult(r, WaBaoRanking); err == nil {
		t.Fatal("terminal password body mixed ordinary ranking state")
	}
	r.View = WaBaoView{}
	r.Status = 403
	if err := ValidateWaBaoManagementPasswordResult(r, WaBaoRanking); err == nil {
		t.Fatal("password challenge converted into denied status")
	}
	r.Status = 200
	if err := ValidateWaBaoManagementPasswordResult(r, WaBaoRebate); err == nil {
		t.Fatal("password result published on another page")
	}
}

func TestWaBaoManagementDeniedNeverRendersPasswordOrOrdinaryForm(t *testing.T) {
	for _, c := range []struct {
		outcome WaBaoManagementPasswordPrompt
		status  int
	}{{WaBaoManagementLoginRequired, 401}, {WaBaoManagementRoleForbidden, 403}} {
		v := WaBaoManagementPasswordView{PageContext: PageContext{SiteID: "1000", SiteName: "test-only", Lang: "0"}, Page: WaBaoRebate, SourceVersion: "2", Prompt: c.outcome,
			DenialHomeURL: "/wapindex.html?siteid=1000",
			DenialTitle:   "actual denial title", Denial: &HomepageContent{Template: `{{index .Values "message"}}`, Values: map[string]string{"message": "actual denied"}}, OriginalPromptConfirmed: true, TerminalConfirmed: true}
		if err := ValidateWaBaoManagementPasswordResult(WaBaoResult{Status: c.status, PasswordChallenge: &v}, WaBaoRebate); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := RenderWaBaoManagementPassword(&out, v); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "<form") || !strings.Contains(out.String(), "actual denied") {
			t.Fatal("denied manager entered ordinary or password form")
		}
	}
}

func TestWaBaoManagementPasswordCustomResponseEndAndImmutability(t *testing.T) {
	v := waBaoPasswordTestView(WaBaoRebate)
	v.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native kl-native-reference">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
	before := v
	before.QueryFields = append([]NativeHiddenField(nil), v.QueryFields...)
	for i := 0; i < 2; i++ {
		var out bytes.Buffer
		if err := RenderWaBaoManagementPassword(&out, v); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), `data-original-response-end="true"></div>`) {
			t.Fatal("custom challenge restored skipped original showDown")
		}
	}
	if !reflect.DeepEqual(v, before) {
		t.Fatal("password renderer mutated backend-owned context")
	}
}

func TestWaBaoManagementPasswordInvalidDTOHasNoOutput(t *testing.T) {
	for _, mutate := range []func(*WaBaoManagementPasswordView){
		func(v *WaBaoManagementPasswordView) { v.TerminalConfirmed = false }, func(v *WaBaoManagementPasswordView) { v.OriginalPromptConfirmed = false },
		func(v *WaBaoManagementPasswordView) { v.SourceVersion = "1" }, func(v *WaBaoManagementPasswordView) { v.HomeURL += "&sid=not-original" },
		func(v *WaBaoManagementPasswordView) { v.FormActionURL += "?siteid=1000" }, func(v *WaBaoManagementPasswordView) {
			v.QueryFields = append(v.QueryFields, NativeHiddenField{"needpassword", ""})
		},
		func(v *WaBaoManagementPasswordView) {
			v.QueryFields = append(v.QueryFields, NativeHiddenField{"password", "non-original-field"})
		},
	} {
		v := waBaoPasswordTestView(WaBaoRebate)
		mutate(&v)
		var out bytes.Buffer
		if err := RenderWaBaoManagementPassword(&out, v); err == nil || out.Len() != 0 {
			t.Fatal("invalid terminal projection escaped preflight")
		}
	}
}

type waBaoPasswordTestService struct {
	seen *http.Request
	page WaBaoPage
}

func (s *waBaoPasswordTestService) SubmitWaBaoManagementPassword(_ context.Context, r *http.Request, page WaBaoPage) (WaBaoResult, error) {
	s.seen, s.page = r, page
	v := waBaoPasswordTestView(page)
	return WaBaoResult{Status: 200, PasswordChallenge: &v}, nil
}

var _ WaBaoManagementPasswordPageService = (*waBaoPasswordTestService)(nil)

func TestWaBaoManagementPasswordPOSTABIForwardsRequestWithoutCommand(t *testing.T) {
	s := &waBaoPasswordTestService{}
	r := &http.Request{Method: http.MethodPost, Body: io.NopCloser(strings.NewReader("needpassword=&go=submit-only-test"))}
	out, err := s.SubmitWaBaoManagementPassword(context.Background(), r, WaBaoRanking)
	if err != nil || s.seen != r || s.page != WaBaoRanking || out.PasswordChallenge.Prompt != WaBaoManagementPasswordRequired || !reflect.DeepEqual(out.View, WaBaoView{}) {
		t.Fatal("same-page rank password ABI normalized request or invented ordinary success")
	}
}
