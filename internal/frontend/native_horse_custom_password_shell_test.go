package frontend

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Synthetic claim receipts test ownership/boundaries only, never real ToWML.
type horsePasswordShellTestService struct {
	horseTestService
	lease      context.Context
	page       HorsePageKind
	pageData   PageContext
	raw        string
	document   *HorsePasswordShellDocument
	claimCalls int
	wholeCalls int
	consumed   bool
	failure    error
}

func (s *horsePasswordShellTestService) ConvertHorseWholeBody(_ context.Context, _ HorsePageKind, _ PageContext, raw string) (*HomepageContent, error) {
	s.wholeCalls++
	return horseFixtureWholeHTML(raw), nil
}

func (s *horsePasswordShellTestService) ConvertHorseCustomPasswordShell(ctx context.Context, page HorsePageKind, data PageContext, raw string) (*HorsePasswordShellDocument, error) {
	s.claimCalls++
	if s.failure != nil {
		return nil, s.failure
	}
	if s.consumed || ctx != s.lease || page != s.page || !reflect.DeepEqual(data, s.pageData) || raw != s.raw {
		return nil, errors.New("fixture original lease/raw/kind/context claim mismatch")
	}
	s.consumed = true
	return CloneHorsePasswordShellDocument(s.document), nil
}

func horsePasswordShellTestView(version string) HorseTerminalView {
	v := horseTestTerminal(HorseTerminalPassword, version)
	v.CustomPasswordShell = &HorsePasswordShellSource{
		SourceConfirmed: true,
		RawInput:        "<html><head><title>original-shell</title></head><body>original-full-shell [b]raw-tip[/b]<form><input type=\"password\" name=\"needpassword\" value=\"\"/></form></body></html>",
	}
	return v
}

func horsePasswordShellTestDocument(v HorseTerminalView) *HorsePasswordShellDocument {
	esc := template.HTMLEscapeString
	var fields strings.Builder
	for _, field := range v.Password.QueryFields {
		fields.WriteString("<input type=\"hidden\" name=\"" + esc(field.Name) + "\" value=\"" + esc(field.Value) + "\"/>")
	}
	body := "<main id=\"main\" class=\"kl-native-main\" data-native-slot=\"body\" data-horse-terminal=\"SHOW_NEED_PASSWORD\"><div class=\"subtitle\">{{index .Values \"converted_shell\"}}</div><div class=\"tip\">{{index .Values \"converted_tip\"}}</div><div class=\"content\"><form name=\"go\" action=\"" + esc(v.Password.ActionURL) + "\" method=\"post\"><input type=\"password\" name=\"needpassword\" class=\"txt\" value=\"\"/>" + fields.String() + "<input type=\"hidden\" name=\"sid\" value=\"" + esc(v.SID) + "\"/><input type=\"submit\" name=\"go\" class=\"btn\" value=\"fixture-converted-submit\"/></form></div><div class=\"ipline\">" + esc(v.Password.ClientIP) + "</div><div class=\"btBox\"><a href=\"" + esc(v.Home.URL) + "\">fixture-converted-home</a></div></main>"
	return &HorsePasswordShellDocument{
		Template: "<!doctype html><html lang=\"{{.Layout.HTMLLang}}\" data-kelin-unified=\"1\"><head>{{template \"native-page-head\" .}}</head><body class=\"kl-native kl-native-reference\">{{template \"native-header\" .Layout}}<div class=\"converted-custom-shell\">" + body + "</div>{{template \"native-footer\" .Layout}}</body></html>",
		Values:   map[string]string{"converted_shell": "ACTUAL-FIXTURE-CONVERTED-SHELL", "converted_tip": "ACTUAL-FIXTURE-CONVERTED-TIP"},
		Lists:    map[string][]HomepageItem{"empty": {}},
	}
}

func horsePasswordShellTestProvider(ctx context.Context, v HorseTerminalView) *horsePasswordShellTestService {
	return &horsePasswordShellTestService{lease: ctx, page: v.Page, pageData: horseClonePageContext(v.PageContext), raw: v.CustomPasswordShell.RawInput, document: horsePasswordShellTestDocument(v)}
}

func TestHorseCustomPasswordShellCompleteDocumentUsesExactClaimOnce(t *testing.T) {
	for _, version := range []string{"3", "4"} {
		ctx := context.WithValue(context.Background(), struct{ version string }{version}, "synthetic-original-lease")
		v := horsePasswordShellTestView(version)
		s := horsePasswordShellTestProvider(ctx, v)
		var out bytes.Buffer
		if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		for _, want := range []string{"converted-custom-shell", "ACTUAL-FIXTURE-CONVERTED-SHELL", "ACTUAL-FIXTURE-CONVERTED-TIP", "fixture-converted-submit", "<!doctype html>"} {
			if !strings.Contains(strings.ToLower(body), strings.ToLower(want)) {
				t.Fatalf("complete converted shell omitted %q", want)
			}
		}
		if strings.Contains(body, "actual-terminal-content") || strings.Contains(body, "raw-tip") || strings.Contains(body, "original-full-shell") || s.claimCalls != 1 || s.wholeCalls != 0 {
			t.Fatal("raw/default fragment fallback or wrong callback")
		}
		if err := horseMainMarkers(out.Bytes(), 1); err != nil {
			t.Fatal(err)
		}
		var repeat bytes.Buffer
		if err := RenderHorseTerminalWithShell(&repeat, ctx, v, s); err == nil || repeat.Len() != 0 {
			t.Fatal("second original lease claim accepted/wrote")
		}
	}
}

func TestHorseCustomPasswordShellRejectsRawKindContextAndLeaseMismatch(t *testing.T) {
	ctx := context.WithValue(context.Background(), struct{}{}, "lease")
	v := horsePasswordShellTestView("3")
	cases := []struct {
		name string
		edit func(*HorseTerminalView)
		ctx  context.Context
	}{
		{"raw", func(v *HorseTerminalView) { v.CustomPasswordShell.RawInput += " " }, ctx},
		{"page", func(v *HorseTerminalView) { v.Page = HorseIndex; v.Password.ActionURL = horsePath(HorseIndex) }, ctx},
		{"context", func(v *HorseTerminalView) { v.SiteName += "changed" }, ctx},
		{"nil-empty-context-shape", func(v *HorseTerminalView) { v.Stylesheets = []string{} }, ctx},
		{"foreign-lease", func(*HorseTerminalView) {}, context.WithValue(context.Background(), struct{}{}, "foreign")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := horsePasswordShellTestProvider(ctx, v)
			changed := CloneHorseTerminalView(v)
			tc.edit(&changed)
			var out bytes.Buffer
			if err := RenderHorseTerminalWithShell(&out, tc.ctx, changed, s); err == nil || out.Len() != 0 || s.claimCalls != 1 {
				t.Fatal("mismatched claim did not fail closed")
			}
		})
	}
}

func TestHorseCustomPasswordShellRejectsMissingAndMixedSourcesBeforeClaim(t *testing.T) {
	for _, edit := range []func(*HorseTerminalView){
		func(v *HorseTerminalView) { v.Kind = HorseTerminalTip; v.Password = nil },
		func(v *HorseTerminalView) { v.SourceVersion = "1" },
		func(v *HorseTerminalView) { v.SourceVersion = "2" },
		func(v *HorseTerminalView) { v.SourceVersion = "5" },
		func(v *HorseTerminalView) { v.CustomPasswordShell.SourceConfirmed = false },
		func(v *HorseTerminalView) { v.CustomPasswordShell.RawInput = " " },
		func(v *HorseTerminalView) { v.CustomPasswordShell.RawInput = strings.Repeat("x", maxLayoutSource+1) },
		func(v *HorseTerminalView) { v.CustomLayout = &NativePageLayout{Template: "mixed"} },
		func(v *HorseTerminalView) { v.Password = nil },
	} {
		ctx := context.Background()
		v := horsePasswordShellTestView("3")
		s := horsePasswordShellTestProvider(ctx, v)
		edit(&v)
		var out bytes.Buffer
		if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 || s.claimCalls != 0 {
			t.Fatal("mixed/missing original custom branch accepted")
		}
	}
}

func TestHorseCustomPasswordShellRejectsMissingNilErrorAndCancellation(t *testing.T) {
	ctx := context.Background()
	v := horsePasswordShellTestView("3")
	var out bytes.Buffer
	if err := RenderHorseTerminal(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("contextless custom terminal accepted")
	}
	if err := RenderHorseTerminalWithShell(&out, ctx, v, &horseTestService{}); err == nil || out.Len() != 0 {
		t.Fatal("missing same-service capability accepted")
	}
	for _, edit := range []func(*horsePasswordShellTestService){
		func(s *horsePasswordShellTestService) { s.document = nil },
		func(s *horsePasswordShellTestService) { s.failure = errors.New("original conversion failed") },
	} {
		s := horsePasswordShellTestProvider(ctx, v)
		edit(s)
		if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 {
			t.Fatal("nil/failed complete projection accepted")
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	s := horsePasswordShellTestProvider(cancelled, v)
	if err := RenderHorseTerminalWithShell(&out, cancelled, v, s); err == nil || out.Len() != 0 || s.claimCalls != 0 {
		t.Fatal("cancelled original context consumed projection")
	}
}

func TestHorseCustomPasswordShellPreservesAllSharedGuards(t *testing.T) {
	for _, mutation := range []func(string) string{
		func(s string) string { return strings.Replace(s, "<!doctype html>", "", 1) },
		func(s string) string { return strings.Replace(s, "{{template \"native-page-head\" .}}", "", 1) },
		func(s string) string { return strings.Replace(s, "</head>", "<title>extra</title></head>", 1) },
		func(s string) string { return strings.Replace(s, "<head>", "<head><base href=\"/\">", 1) },
		func(s string) string {
			return strings.Replace(s, "lang=\"{{.Layout.HTMLLang}}\"", "lang=\"changed\"", 1)
		},
		func(s string) string {
			return strings.Replace(s, "<div class=\"converted-custom-shell\">", "<div class=\"converted-custom-shell\" hidden>", 1)
		},
		func(s string) string {
			return strings.Replace(s, "<div class=\"converted-custom-shell\">", "<div class=\"converted-custom-shell kl-native-main\">", 1)
		},
		func(s string) string {
			return strings.Replace(s, "</main>", "</main><main id=\"main\" class=\"kl-native-main\" data-native-slot=\"body\"></main>", 1)
		},
		func(s string) string {
			return strings.Replace(s, "fixture-converted-home", "<a href=\"/wapindex.aspx?siteid=1000\">legacy</a>", 1)
		},
		func(s string) string {
			return strings.Replace(s, "</main>", "<a href=\"https://fixture.invalid/\">external</a></main>", 1)
		},
		func(s string) string {
			return strings.Replace(s, "</main>", "<script runat=\"server\"></script></main>", 1)
		},
		func(s string) string {
			return strings.Replace(s, "<div class=\"ipline\">", "<div class=\"missing-ipline\">", 1)
		},
		func(s string) string { return strings.Replace(s, "127.0.0.1", "foreign-IP", 1) },
		func(s string) string {
			return strings.Replace(s, "href=\"/wapindex.html?siteid=1000\"", "href=\"/wapindex.html?siteid=1001\"", 1)
		},
		func(s string) string {
			return strings.Replace(s, "</main>", "</main><form action=\"/wapindex.html\" method=\"post\"></form>", 1)
		},
		func(s string) string {
			return strings.Replace(s, "{{template \"native-footer\" .Layout}}", "{{template \"native-footer\" .Layout}}{{template \"native-footer\" .Layout}}", 1)
		},
		func(s string) string {
			return strings.Replace(s, "converted-custom-shell", "converted-custom-shell\"><template", 1)
		},
	} {
		ctx := context.Background()
		v := horsePasswordShellTestView("3")
		s := horsePasswordShellTestProvider(ctx, v)
		s.document.Template = mutation(s.document.Template)
		var out bytes.Buffer
		if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 {
			t.Fatal("unsafe complete converted document accepted")
		}
	}
}

func TestHorseCustomPasswordShellControlsOrderSIDAndCredentialsFailClosed(t *testing.T) {
	for _, mutation := range []func(string) string{
		func(s string) string { return strings.Replace(s, "method=\"post\"", "method=\"get\"", 1) },
		func(s string) string {
			return strings.Replace(s, "action=\"/games/horse/classconfigall.html\"", "action=\"/games/horse/index.html\"", 1)
		},
		func(s string) string {
			return strings.Replace(s, "name=\"needpassword\" class=\"txt\" value=\"\"", "name=\"needpassword\" class=\"txt\" value=\"submitted\"", 1)
		},
		func(s string) string {
			return strings.Replace(s, "name=\"siteid\" value=\"1000\"", "name=\"classid\" value=\"42\"", 1)
		},
		func(s string) string {
			return strings.Replace(s, "name=\"sid\" value=\"synthetic-terminal-sid\"", "name=\"sid\" value=\"foreign\"", 1)
		},
		func(s string) string {
			return strings.Replace(s, "</form>", "<input type=\"hidden\" name=\"N\" value=\"secret\"/></form>", 1)
		},
		func(s string) string {
			return strings.Replace(s, "</form>", "<button formaction=\"/games/horse/index.html\">extra</button></form>", 1)
		},
		func(s string) string { return strings.Replace(s, "class=\"btn\"", "class=\"btn\" disabled", 1) },
		func(s string) string {
			return strings.Replace(s, "class=\"btn\"", "class=\"btn\" class=\"repeated\"", 1)
		},
		func(s string) string {
			return strings.Replace(s, "</main>", "<form name=\"extra\" action=\"/games/horse/index.html\" method=\"post\"></form></main>", 1)
		},
		func(s string) string {
			return strings.Replace(s, "href=\"/wapindex.html?siteid=1000\"", "href=\"/wapindex.html?siteid=1000&N=secret\"", 1)
		},
	} {
		ctx := context.Background()
		v := horsePasswordShellTestView("4")
		s := horsePasswordShellTestProvider(ctx, v)
		s.document.Template = mutation(s.document.Template)
		var out bytes.Buffer
		if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 {
			t.Fatal("changed password control authority accepted")
		}
	}
}

func TestHorseCustomPasswordShellRawCredentialsNAndCaseFailBeforeClaim(t *testing.T) {
	for _, raw := range []string{
		"<a href=\"/old.aspx?siteid=1000&n=secret\">raw</a>",
		"<a href=\"/old.aspx?siteid=1000&N=secret\">raw</a>",
		"<a href=\"/old.aspx?siteid=1000&backurl=%2Fold.aspx%3Fsiteid%3D1000%26N%3Dsecret\">raw</a>",
		"<input type=\"hidden\" name=\"N\" value=\"secret\"/>",
		"<input type=\"hidden\" name=\"password\" value=\"secret\"/>",
		"<input type=\"password\" name=\"needpassword\" value=\"secret\"/>",
		"<input type=\"password\" name=\"needpassword\" value=\"secret\" value=\"\"/>",
	} {
		ctx := context.Background()
		v := horsePasswordShellTestView("3")
		s := horsePasswordShellTestProvider(ctx, v)
		v.CustomPasswordShell.RawInput = raw
		var out bytes.Buffer
		if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 || s.claimCalls != 0 {
			t.Fatal("raw submitted credential reached claim")
		}
	}
}

func TestHorseCustomPasswordShellDeepOwnershipAndNullShape(t *testing.T) {
	v := horsePasswordShellTestView("3")
	clone := CloneHorseTerminalView(v)
	clone.CustomPasswordShell.RawInput += "changed"
	if clone.CustomPasswordShell == v.CustomPasswordShell || clone.CustomPasswordShell.RawInput == v.CustomPasswordShell.RawInput {
		t.Fatal("source slot aliases")
	}
	d := horsePasswordShellTestDocument(v)
	d.Lists["row"] = []HomepageItem{{Key: "row", Label: "owned-row"}}
	copy := CloneHorsePasswordShellDocument(d)
	copy.Values["converted_tip"] = "changed"
	copy.Lists["new"] = []HomepageItem{{Key: "x", Label: "x"}}
	copy.Lists["row"][0].Label = "changed"
	if d.Values["converted_tip"] == "changed" || d.Lists["new"] != nil || copy.Lists["empty"] == nil || d.Lists["row"][0].Label == "changed" {
		t.Fatal("document data aliases/loses empty list shape")
	}
	nilDoc := CloneHorsePasswordShellDocument(&HorsePasswordShellDocument{})
	if nilDoc.Values != nil || nilDoc.Lists != nil || CloneHorsePasswordShellDocument(nil) != nil {
		t.Fatal("document nil shape changed")
	}
}

func TestHorseCustomPasswordShellStrictMissingDataNoPartialOutput(t *testing.T) {
	ctx := context.Background()
	v := horsePasswordShellTestView("3")
	s := horsePasswordShellTestProvider(ctx, v)
	delete(s.document.Values, "converted_tip")
	var out bytes.Buffer
	if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 {
		t.Fatal("missing actual converted data silently rendered")
	}
}

func TestHorseDefaultAndTipNeverClaimCustomShell(t *testing.T) {
	for _, kind := range []HorseTerminalKind{HorseTerminalTip, HorseTerminalPassword} {
		for _, version := range []string{"1", "2", "3", "4"} {
			v := horseTestTerminal(kind, version)
			s := &horsePasswordShellTestService{}
			var out bytes.Buffer
			if err := RenderHorseTerminalWithShell(&out, context.Background(), v, s); err != nil {
				t.Fatal(err)
			}
			if s.claimCalls != 0 || s.wholeCalls != 0 || !strings.Contains(out.String(), "actual-terminal-content") {
				t.Fatal("default/tip acquired conversion callback or lost original content")
			}
		}
	}
}

func TestHorseCustomPasswordShellRouteForwardsOriginalRequestLease(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodGet, horsePath(HorseConfig)+"?siteid=1000&classid=42", nil)
	v := horsePasswordShellTestView("3")
	s := horsePasswordShellTestProvider(request.Context(), v)
	s.result = HorsePageResult{Status: 403, Terminal: &v}
	frontend, err := NewHorseFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := frontend.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 403 || s.request != request || s.ctx != request.Context() || s.calls != 1 || s.claimCalls != 1 || s.wholeCalls != 0 || !strings.Contains(response.Body.String(), "ACTUAL-FIXTURE-CONVERTED-SHELL") {
		t.Fatal("route lost fixed kind/original request or complete shell")
	}
}

func TestHorseOrdinaryWholeAndDirectNeverClaimPasswordShell(t *testing.T) {
	for _, kind := range horseKinds {
		v := horseTestView(kind, "2")
		s := &horsePasswordShellTestService{}
		var out bytes.Buffer
		if err := RenderHorsePageWithWhole(&out, context.Background(), v, s); err != nil {
			t.Fatal(err)
		}
		want := 0
		if horseWhole(kind) {
			want = 1
		}
		if s.claimCalls != 0 || s.wholeCalls != want {
			t.Fatal("ordinary/direct page acquired custom password branch")
		}
	}
}
