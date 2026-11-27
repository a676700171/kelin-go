package frontend

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

// These are trusted synthetic fixtures, not genuine ToWML, password values,
// account evidence or a production request-lease implementation.
func horseNarrowValidCustomLayout() *NativePageLayout {
	return &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native kl-native-reference"><aside>owned-shell</aside>{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
}

type horseNarrowService struct {
	result                   HorsePageResult
	converted                *HomepageContent
	resolveCalls, wholeCalls int
}

func (s *horseNarrowService) ResolveHorsePage(context.Context, *http.Request, HorsePageKind) (HorsePageResult, error) {
	s.resolveCalls++
	return s.result, nil
}
func (s *horseNarrowService) ConvertHorseWholeBody(_ context.Context, _ HorsePageKind, _ PageContext, raw string) (*HomepageContent, error) {
	s.wholeCalls++
	if s.converted != nil {
		return horseCloneContent(s.converted), nil
	}
	return horseFixtureWholeHTML(raw), nil
}
func TestHorseNarrowTopAdNilEmptyNonemptyBothOriginalVersions(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, shape := range []string{"nil", "empty", "nonempty"} {
			v := horseTestView(HorseIndex, ver)
			rawAd := ""
			if shape == "nil" {
				v.Index.AdTop = nil
				v.WholeSource.Index.AdTop = nil
			} else {
				v.Index.AdTop = horseTestRich("native-ledger-top-not-raw")
				if shape == "nonempty" {
					rawAd = "<b>actual-raw-top</b>"
				}
				v.WholeSource.Index.AdTop = &rawAd
			}
			before := CloneHorsePageView(v)
			raw, err := HorseWholeBodySource(v)
			if err != nil {
				t.Fatal(err)
			}
			title := "<b>\u8d5b\u9a6c\u573a\u6e38\u620f</b>"
			if ver != "1" {
				title = "<div class=\"subtitle\">\u8d5b\u9a6c\u573a\u6e38\u620f</div>"
			}
			i := strings.Index(raw, title)
			if i < 0 {
				t.Fatal("original index title missing")
			}
			prefix := raw[:i]
			wantBreak := 0
			if shape == "nonempty" && ver == "1" {
				wantBreak = 1
			}
			if strings.Count(prefix, "<br/>") != wantBreak || strings.Contains(prefix, "actual-raw-top") != (shape == "nonempty") {
				t.Fatalf("original top-ad branch differs version=%s shape=%s", ver, shape)
			}
			if strings.Contains(raw, "native-ledger-top-not-raw") {
				t.Fatal("native fragment used as raw ad")
			}
			ctx := context.Background()
			lease := horseWholeTestLease(t, ctx, v)
			lease.result = &HomepageContent{Template: "<article>prepared-whole-only</article>"}
			var out bytes.Buffer
			if err := RenderHorsePageWithWhole(&out, ctx, v, lease); err != nil {
				t.Fatal(err)
			}
			if lease.calls != 1 || lease.resolveCalls != 0 || !reflect.DeepEqual(v, before) {
				t.Fatal("top-ad fix changed lease or source ownership")
			}
			horseTestContains(t, out.String(), "prepared-whole-only", "source-error")
			if strings.Contains(out.String(), "actual-raw-top") || strings.Contains(out.String(), "native-ledger-top-not-raw") {
				t.Fatal("final whole result re-renders ad")
			}
		}
	}
}
func TestHorseNarrowMissingCustomSlotsRejectAfterOnePreparedClaim(t *testing.T) {
	good := horseNarrowValidCustomLayout().Template
	slots := []string{
		`{{template "native-page-head" .}}`,
		`{{template "native-header" .Layout}}`,
		`{{template "native-page-body" .Page}}`,
		`{{template "native-footer" .Layout}}`,
	}
	for _, slot := range slots {
		v := horseTestView(HorseInfo, "2")
		v.CustomLayout = &NativePageLayout{Template: strings.Replace(good, slot, "", 1)}
		ctx := context.Background()
		lease := horseWholeTestLease(t, ctx, v)
		var out bytes.Buffer
		if RenderHorsePageWithWhole(&out, ctx, v, lease) == nil || out.Len() != 0 {
			t.Fatal("missing protected slot emitted")
		}
		if lease.calls != 1 || lease.resolveCalls != 0 {
			t.Fatal("missing-slot fixture failed before prepared claim")
		}
	}
}
func TestHorseNarrowValidCustomWholeDirectTerminalSucceeds(t *testing.T) {
	ctx := context.Background()
	for _, kind := range []HorsePageKind{HorseIndex, HorseDoit} {
		v := horseTestView(kind, "2")
		v.CustomLayout = horseNarrowValidCustomLayout()
		var out bytes.Buffer
		if horseWhole(kind) {
			lease := horseWholeTestLease(t, ctx, v)
			if err := RenderHorsePageWithWhole(&out, ctx, v, lease); err != nil {
				t.Fatal(err)
			}
			if lease.calls != 1 || lease.resolveCalls != 0 {
				t.Fatal("valid custom whole did not claim once")
			}
		} else {
			service := &horseNarrowService{}
			if err := RenderHorsePageWithWhole(&out, ctx, v, service); err != nil {
				t.Fatal(err)
			}
			if service.wholeCalls != 0 || service.resolveCalls != 0 {
				t.Fatal("valid direct page executes whole/business")
			}
		}
		horseTestContains(t, out.String(), "owned-shell", `data-kelin-unified="1"`, `class="kl-native kl-native-reference"`)
		if err := horseMainMarkers(out.Bytes(), 1); err != nil {
			t.Fatal(err)
		}
	}
	terminal := horseTestTerminal(HorseTerminalPassword, "2")
	terminal.CustomLayout = horseNarrowValidCustomLayout()
	var out bytes.Buffer
	if err := RenderHorseTerminal(&out, terminal); err != nil {
		t.Fatal(err)
	}
	horseTestContains(t, out.String(), "owned-shell", "actual-terminal-content", `name="needpassword"`)
	if err := horseMainMarkers(out.Bytes(), 1); err != nil {
		t.Fatal(err)
	}
}
func TestHorseNarrowWholeConvertedProtectedMainRejectsDefaultCustomNoCommit(t *testing.T) {
	for _, kind := range []HorsePageKind{HorseIndex, HorseHistory, HorseBets, HorseInfo} {
		for _, custom := range []bool{false, true} {
			v := horseTestView(kind, "2")
			if custom {
				v.CustomLayout = horseNarrowValidCustomLayout()
			}
			ctx := context.Background()
			lease := horseWholeTestLease(t, ctx, v)
			lease.result = &HomepageContent{Template: `<div class="kl-native-main">untrusted-extra-main</div>`}
			var out bytes.Buffer
			if RenderHorsePageWithWhole(&out, ctx, v, lease) == nil || out.Len() != 0 {
				t.Fatal("converted protected marker committed")
			}
			if lease.calls != 1 || lease.resolveCalls != 0 {
				t.Fatal("converted marker fixture did not reach one claim")
			}
		}
	}
}
func TestHorseNarrowDirectAndTerminalRichProtectedMainNoCommit(t *testing.T) {
	for _, custom := range []bool{false, true} {
		v := horseTestView(HorseDoit, "2")
		v.Error = &HomepageContent{Template: `<div class="kl-native-main">untrusted-extra-main</div>`}
		if custom {
			v.CustomLayout = horseNarrowValidCustomLayout()
		}
		service := &horseNarrowService{}
		var out bytes.Buffer
		if RenderHorsePageWithWhole(&out, context.Background(), v, service) == nil || out.Len() != 0 || service.wholeCalls != 0 || service.resolveCalls != 0 {
			t.Fatal("direct rich protected marker committed")
		}
		terminal := horseTestTerminal(HorseTerminalPassword, "2")
		terminal.Content = v.Error
		if custom {
			terminal.CustomLayout = horseNarrowValidCustomLayout()
		}
		out.Reset()
		if RenderHorseTerminal(&out, terminal) == nil || out.Len() != 0 {
			t.Fatal("terminal rich protected marker committed")
		}
	}
}
func TestHorseNarrowCompletedShellProtectedMainUniqueness(t *testing.T) {
	good := `<main id="main" class="kl-native-main" data-native-slot="body"></main>`
	if horseMainMarkers([]byte(good), 1) != nil {
		t.Fatal("one exact protected main rejected")
	}
	for _, bad := range []string{
		"", good + good,
		`<div id="main" class="kl-native-main" data-native-slot="body"></div>`,
		`<main id="wrong" class="kl-native-main" data-native-slot="body"></main>`,
		`<main id="main" class="kl-native-main kl-native-main" data-native-slot="body"></main>`,
		`<DIV CLASS="x kl-native-main">extra</DIV>`,
	} {
		if horseMainMarkers([]byte(bad), 1) == nil {
			t.Fatal("completed shell protected marker count admitted")
		}
	}
	if horseMainMarkers([]byte(good), 0) == nil {
		t.Fatal("rich fragment admitted protected main")
	}
}
func TestHorseNarrowCustomExtraMainWholeDirectTerminalNoCommit(t *testing.T) {
	bad := horseNarrowValidCustomLayout().Template
	bad = strings.Replace(bad, "<aside>owned-shell</aside>", `<div class="kl-native-main">extra-main</div>`, 1)
	for _, kind := range []HorsePageKind{HorseIndex, HorseDoit} {
		v := horseTestView(kind, "2")
		v.CustomLayout = &NativePageLayout{Template: bad}
		service := &horseNarrowService{}
		var out bytes.Buffer
		if RenderHorsePageWithWhole(&out, context.Background(), v, service) == nil || out.Len() != 0 {
			t.Fatal("custom extra main committed")
		}
		want := 0
		if horseWhole(kind) {
			want = 1
		}
		if service.wholeCalls != want || service.resolveCalls != 0 {
			t.Fatal("custom extra-main rejection used wrong boundary")
		}
	}
	terminal := horseTestTerminal(HorseTerminalPassword, "2")
	terminal.CustomLayout = &NativePageLayout{Template: bad}
	var out bytes.Buffer
	if RenderHorseTerminal(&out, terminal) == nil || out.Len() != 0 {
		t.Fatal("terminal custom extra main committed")
	}
}
func TestHorseNarrowPasswordNCaseInsensitiveModernAndCompactNoCommit(t *testing.T) {
	for _, name := range []string{"n", "N"} {
		for _, ver := range []string{"1", "2"} {
			terminal := horseTestTerminal(HorseTerminalPassword, ver)
			if ver == "1" {
				terminal.Password.ActionURL += "&" + name + "=fixture-n-value"
			} else {
				terminal.Password.QueryFields = append(terminal.Password.QueryFields, NativeHiddenField{Name: name, Value: "fixture-n-value"})
			}
			var out bytes.Buffer
			if ValidateHorseTerminalView(terminal) == nil || RenderHorseTerminal(&out, terminal) == nil || out.Len() != 0 {
				t.Fatal("renamed credential projection admitted")
			}
		}
		if horseRedirect("/wapindex.html?siteid=1000&"+name+"=fixture-n-value", 0) == nil {
			t.Fatal("renamed credential redirect admitted")
		}
	}
}
func TestHorseNarrowPasswordRequiredOrderedFieldsRemainUnchanged(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		terminal := horseTestTerminal(HorseTerminalPassword, ver)
		before := horseTestTerminal(HorseTerminalPassword, ver)
		var out bytes.Buffer
		if err := RenderHorseTerminal(&out, terminal); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(terminal, before) {
			t.Fatal("password field shape or action changed")
		}
		if !horseNarrowPasswordOrderedControlsMatch(t, out.String(), terminal) {
			t.Fatal("original ordered query fields changed")
		}
		if err := horseMainMarkers(out.Bytes(), 1); err != nil {
			t.Fatal(err)
		}
	}
}
func TestHorseNarrowRouteProtectedMainFailureDropsCookiesAndBody(t *testing.T) {
	for _, terminalResult := range []bool{false, true} {
		service := &horseNarrowService{}
		service.result = HorsePageResult{Status: 200, SetCookies: []string{"qa=fixture; Path=/"}}
		kind := HorseIndex
		if terminalResult {
			terminal := horseTestTerminal(HorseTerminalPassword, "2")
			terminal.Content = &HomepageContent{Template: `<div class="kl-native-main">untrusted-extra-main</div>`}
			kind = terminal.Page
			service.result.Terminal = &terminal
		} else {
			service.result.View = horseTestView(kind, "2")
			service.converted = &HomepageContent{Template: `<div class="kl-native-main">untrusted-extra-main</div>`}
		}
		f, err := NewHorseFrontend(service)
		if err != nil {
			t.Fatal(err)
		}
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, horsePath(kind), nil))
		if w.Code == 200 || strings.Contains(w.Body.String(), "untrusted-extra-main") || len(w.Header().Values("Set-Cookie")) != 0 || service.resolveCalls != 1 {
			t.Fatal("marker failure committed response envelope")
		}
		want := 1
		if terminalResult {
			want = 0
		}
		if service.wholeCalls != want {
			t.Fatal("marker failure retried or used incorrect whole boundary")
		}
	}
}
func TestHorseNarrowRoutePasswordNFailureDropsCookiesAndBody(t *testing.T) {
	for _, name := range []string{"n", "N"} {
		terminal := horseTestTerminal(HorseTerminalPassword, "2")
		terminal.Password.QueryFields = append(terminal.Password.QueryFields, NativeHiddenField{Name: name, Value: "fixture-n-value"})
		service := &horseNarrowService{result: HorsePageResult{Status: 200, SetCookies: []string{"qa=fixture; Path=/"}, Terminal: &terminal}}
		f, err := NewHorseFrontend(service)
		if err != nil {
			t.Fatal(err)
		}
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, horsePath(terminal.Page), nil))
		if w.Code == 200 || strings.Contains(w.Body.String(), "fixture-n-value") || len(w.Header().Values("Set-Cookie")) != 0 || service.resolveCalls != 1 || service.wholeCalls != 0 {
			t.Fatal("renamed credential rejection committed response or retried")
		}
	}
}

func horseNarrowPasswordInputNodes(form *html.Node) []*html.Node {
	var inputs []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "input" {
			inputs = append(inputs, n)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(form)
	return inputs
}

// A form name="go" is not a query input. Query-owned go/sid fields and the
// separately appended SID/final submit are different ordered controls.
func horseNarrowPasswordOrderedControlsMatch(t *testing.T, output string, terminal HorseTerminalView) bool {
	t.Helper()
	forms := horseTestFindAll(t, output, "form")
	if terminal.Password == nil || len(forms) != 1 || nodeAttr(forms[0], "action") != terminal.Password.ActionURL || nodeAttr(forms[0], "method") != "post" {
		return false
	}
	modern := terminal.SourceVersion != "1"
	if modern && nodeAttr(forms[0], "name") != "go" || !modern && nodeAttr(forms[0], "name") != "" {
		return false
	}
	inputs := horseNarrowPasswordInputNodes(forms[0])
	expected := append([]NativeHiddenField(nil), terminal.Password.QueryFields...)
	expected = append(expected, NativeHiddenField{Name: "sid", Value: terminal.SID})
	if len(inputs) != len(expected)+2 {
		return false
	}
	first, last := inputs[0], inputs[len(inputs)-1]
	if nodeAttr(first, "type") != "password" || nodeAttr(first, "name") != "needpassword" || nodeAttr(first, "value") != "" || modern && nodeAttr(first, "class") != "txt" {
		return false
	}
	submitLabel := "\u786e\u5b9a"
	if !modern {
		submitLabel = horseLang(terminal.Lang, "\u786e\u5b9a", "GO")
	}
	if nodeAttr(last, "type") != "submit" || modern && (nodeAttr(last, "name") != "go" || nodeAttr(last, "class") != "btn") || !modern && nodeAttr(last, "name") != "" || nodeAttr(last, "value") != submitLabel {
		return false
	}
	for i, field := range expected {
		input := inputs[i+1]
		if nodeAttr(input, "type") != "hidden" || nodeAttr(input, "name") != field.Name || nodeAttr(input, "value") != field.Value {
			return false
		}
	}
	return true
}

func TestHorseNarrowPasswordOrderedDOMComparisonRejectsSingleControlMutation(t *testing.T) {
	terminal := horseTestTerminal(HorseTerminalPassword, "2")
	var out bytes.Buffer
	if err := RenderHorseTerminal(&out, terminal); err != nil {
		t.Fatal(err)
	}
	if !horseNarrowPasswordOrderedControlsMatch(t, out.String(), terminal) {
		t.Fatal("legal ordered query/go/sid baseline rejected")
	}
	for _, name := range []string{"order", "name", "value", "type", "missing"} {
		t.Run(name, func(t *testing.T) {
			forms := horseTestFindAll(t, out.String(), "form")
			inputs := horseNarrowPasswordInputNodes(forms[0])
			input := inputs[1]
			switch name {
			case "order":
				parent, next := input.Parent, inputs[2]
				parent.RemoveChild(input)
				parent.InsertBefore(input, next.NextSibling)
			case "missing":
				input.Parent.RemoveChild(input)
			default:
				for i := range input.Attr {
					if input.Attr[i].Key == name {
						input.Attr[i].Val = "changed"
					}
				}
			}
			if horseNarrowPasswordOrderedControlsMatch(t, renderHTMLNode(forms[0]), terminal) {
				t.Fatal("single original ordered-control mutation was ignored")
			}
		})
	}
}
