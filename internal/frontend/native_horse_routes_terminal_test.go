package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type horseTestService struct {
	request *http.Request
	ctx     context.Context
	kind    HorsePageKind
	calls   int
	result  HorsePageResult
	err     error
}

func (s *horseTestService) ResolveHorsePage(ctx context.Context, r *http.Request, kind HorsePageKind) (HorsePageResult, error) {
	s.request, s.ctx, s.kind = r, ctx, kind
	s.calls++
	return s.result, s.err
}

func horseTestTerminal(kind HorseTerminalKind, version string) HorseTerminalView {
	v := HorseTerminalView{
		PageContext: PageContext{SiteID: "1000", ClassID: "42", Lang: "0", SiteName: "terminal fixture", SID: "synthetic-terminal-sid"},
		Page:        HorseConfig, Kind: kind, SourceVersion: version, Content: horseTestRich("actual-terminal-content"),
		TerminalConfirmed: true, OriginalPresentationConfirmed: true,
	}
	v.Home = horseTestLink("/wapindex.html", url.Values{"siteid": {v.SiteID}})
	if kind == HorseTerminalPassword {
		p := &HorsePasswordForm{ActionURL: horsePath(HorseConfig)}
		if version == "1" {
			p.ActionURL += "?" + url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}, "backtype": {"wap"}}.Encode()
		} else {
			p.ClientIP, p.ShowDisableHint = "127.0.0.1", true
			p.QueryFields = []NativeHiddenField{{Name: "siteid", Value: v.SiteID}, {Name: "classid", Value: v.ClassID}, {Name: "source_marker", Value: "safe-source-marker"}, {Name: "go", Value: "prior-source-submit"}, {Name: "sid", Value: v.SID}}
		}
		v.Password = p
	}
	return v
}

func TestHorseRoutesForwardUntouchedRequestAndFixedKindOnce(t *testing.T) {
	for _, kind := range horseKinds {
		methods := []string{http.MethodGet}
		if kind == HorseIndex || kind == HorseDoit || kind == HorseConfig {
			methods = append(methods, http.MethodPost)
		}
		for _, method := range methods {
			s := &horseTestService{result: HorsePageResult{Status: 200, View: horseTestView(kind, "2")}}
			f, err := NewHorseFrontend(s)
			if err != nil {
				t.Fatal(err)
			}
			router := gin.New()
			if err := f.RegisterNativeRoutes(router); err != nil {
				t.Fatal(err)
			}
			body := "action=gomod&classid=42&siteid=1000&id=99&myhorse=3&mymoney=001"
			r := httptest.NewRequest(method, horsePath(kind)+"?siteid=1000&classid=42&kind=ignored&action=del", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != 200 || s.calls != 1 || s.request != r || s.ctx != r.Context() || s.kind != kind || s.request.URL.Query().Get("kind") != "ignored" {
				t.Fatal("native route substituted or repeated original request/context/kind")
			}
		}
	}
}

func TestHorseRouteBatchExactMethodsAndConflictsAreAtomic(t *testing.T) {
	f, err := NewHorseFrontend(&horseTestService{})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := f.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, route := range router.Routes() {
		if !strings.HasPrefix(route.Path, "/games/horse/") {
			continue
		}
		count++
		if route.Method != http.MethodGet && !(route.Method == http.MethodPost && (route.Path == horsePath(HorseIndex) || route.Path == horsePath(HorseDoit) || route.Path == horsePath(HorseConfig))) {
			t.Fatal("unproven original command/password route was added")
		}
	}
	if count != 9 {
		t.Fatalf("got %d horse routes, want 6GET/3POST", count)
	}
	conflict := gin.New()
	conflict.GET(horsePath(HorseInfo), func(c *gin.Context) {
		c.String(http.StatusAccepted, "original horse info handler")
	})
	before := horseRouteComparableSnapshot(conflict.Routes())
	original := httptest.NewRecorder()
	conflict.ServeHTTP(original, httptest.NewRequest(http.MethodGet, horsePath(HorseInfo), nil))
	if original.Code != http.StatusAccepted || original.Body.String() != "original horse info handler" {
		t.Fatal("original conflict handler witness failed before registration")
	}
	if err := f.RegisterNativeRoutes(conflict); err == nil || !reflect.DeepEqual(before, horseRouteComparableSnapshot(conflict.Routes())) {
		t.Fatal("conflicting native registrar partially mutated Gin tree")
	}
	after := httptest.NewRecorder()
	conflict.ServeHTTP(after, httptest.NewRequest(http.MethodGet, horsePath(HorseInfo), nil))
	if after.Code != original.Code || after.Body.String() != original.Body.String() {
		t.Fatal("conflicting native registrar changed the existing handler response")
	}
	var typedNil *horseTestService
	if _, err := NewHorseFrontend(typedNil); err == nil {
		t.Fatal("typed nil provider was mounted")
	}
}

func TestHorseResultTerminalRedirectAndDenialAreExclusive(t *testing.T) {
	terminal := horseTestTerminal(HorseTerminalTip, "2")
	valid := HorsePageResult{Status: 403, Terminal: &terminal}
	if err := ValidateHorsePageResult(valid, HorseConfig); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*HorsePageResult){
		func(r *HorsePageResult) { r.View = horseTestView(HorseConfig, "2") },
		func(r *HorsePageResult) { r.Status = 500 },
		func(r *HorsePageResult) { r.RedirectURL = "/wapindex.html?siteid=1000" },
		func(r *HorsePageResult) { r.Terminal.Page = HorseInfo },
		func(r *HorsePageResult) { r.Terminal.TerminalConfirmed = false },
	} {
		copy := valid
		terminalCopy := CloneHorseTerminalView(terminal)
		copy.Terminal = &terminalCopy
		mutate(&copy)
		if err := ValidateHorsePageResult(copy, HorseConfig); err == nil {
			t.Fatal("mixed/wrong terminal result accepted")
		}
	}
	for _, target := range []string{"/wapindex.html?siteid=1000&sid=private", "/wapindex.aspx?siteid=1000", "/wapindex.html?siteid=1000&siteid=1000", "https://fixture.invalid/wapindex.html?siteid=1000"} {
		if err := ValidateHorsePageResult(HorsePageResult{Status: 302, RedirectURL: target}, HorseIndex); err == nil {
			t.Fatal("unsafe redirect accepted")
		}
	}
	if err := ValidateHorsePageResult(HorsePageResult{Status: 302, RedirectURL: "/wapindex.html?siteid=1000"}, HorseIndex); err != nil {
		t.Fatal(err)
	}
	if err := ValidateHorsePageResult(HorsePageResult{Status: 401}, HorseIndex); err != nil {
		t.Fatal("actual empty denial rejected", err)
	}
}

func TestHorsePasswordTerminalPreservesSourceVersionAndOrderedFields(t *testing.T) {
	for _, version := range []string{"1", "2", "4", "future-source"} {
		v := horseTestTerminal(HorseTerminalPassword, version)
		v.Lang = "2"
		before := CloneHorseTerminalView(v)
		var out bytes.Buffer
		if err := RenderHorseTerminal(&out, v); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, v) {
			t.Fatal("terminal renderer mutated actual source")
		}
		output := out.String()
		horseTestContains(t, output, "actual-terminal-content", `name="needpassword"`, `data-horse-terminal="SHOW_NEED_PASSWORD"`)
		for _, forbidden := range []string{`name="mymoney"`, `name="par0"`, "source-vs", "\u8d5b\u9a6c\u573a\u6e38\u620f", ".aspx", "<postfield"} {
			if strings.Contains(output, forbidden) {
				t.Fatal("terminal leaked ordinary game or compatibility controls", forbidden)
			}
		}
		if version == "1" {
			horseTestContains(t, output, `value="GO"`, `backtype=wap`)
			if strings.Contains(output, `class="ipline"`) || strings.Contains(output, `name="go"`) {
				t.Fatal("compact password gained modern control/IP emissions")
			}
		} else {
			horseTestContains(t, output, "Tips:", `class="ipline"`, "KL_WAPAdmin_NeedPassWord", "prior-source-submit", "safe-source-marker", `value="确定"`)
			var names []string
			for _, input := range horseTestFindAll(t, output, "input") {
				names = append(names, nodeAttr(input, "name"))
			}
			if !reflect.DeepEqual(names, []string{"needpassword", "siteid", "classid", "source_marker", "go", "sid", "sid", "go"}) {
				t.Fatal("actual ordered first emissions/extra SID/final go changed", names)
			}
		}
	}
}

func TestHorseTipTerminalHasNoPasswordFormOrGetVS(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		v := horseTestTerminal(HorseTerminalTip, version)
		v.Back = horseTestLink(horsePath(HorseIndex), url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}})
		var out bytes.Buffer
		if err := RenderHorseTerminal(&out, v); err != nil {
			t.Fatal(err)
		}
		if len(horseTestFindAll(t, out.String(), "form")) != 0 || strings.Contains(out.String(), "source-vs") {
			t.Fatal("ShowTipInfo acquired a password or ordinary version form")
		}
		horseTestContains(t, out.String(), "actual-terminal-content", "\u8fd4\u56de\u9996\u9875")
	}
}

func TestHorseTerminalAndCustomFailuresDoNotWritePartialData(t *testing.T) {
	for _, mutate := range []func(*HorseTerminalView){
		func(v *HorseTerminalView) { v.Content = nil },
		func(v *HorseTerminalView) { v.OriginalPresentationConfirmed = false },
		func(v *HorseTerminalView) {
			v.Password.QueryFields = append(v.Password.QueryFields, NativeHiddenField{Name: "siteid", Value: v.SiteID})
		},
		func(v *HorseTerminalView) {
			v.Password.QueryFields = append(v.Password.QueryFields, NativeHiddenField{Name: "needpassword", Value: "not-a-real-credential"})
		},
		func(v *HorseTerminalView) { v.Password.ActionURL += "?siteid=1000" },
		func(v *HorseTerminalView) { v.CustomLayout = &NativePageLayout{Template: `<div>incomplete</div>`} },
	} {
		v := horseTestTerminal(HorseTerminalPassword, "2")
		mutate(&v)
		var out bytes.Buffer
		if err := RenderHorseTerminal(&out, v); err == nil || out.Len() != 0 {
			t.Fatal("invalid terminal/custom wrote partial password page")
		}
	}
	ordinary := horseTestView(HorseInfo, "2")
	ordinary.CustomLayout = &NativePageLayout{Template: `<div>incomplete</div>`}
	var out bytes.Buffer
	lease := horseWholeTestLease(t, context.Background(), ordinary)
	if err := RenderHorsePageWithWhole(&out, lease.ctx, ordinary, lease); err == nil || out.Len() != 0 || lease.calls != 1 || lease.resolveCalls != 0 {
		t.Fatal("invalid ordinary custom layout leaked partial page")
	}
}

func TestHorseCustomLayoutPreservesCompleteProtectedBody(t *testing.T) {
	v := horseTestView(HorseInfo, "2")
	v.CustomLayout = horseNarrowValidCustomLayout()
	output := horseTestRender(t, v)
	horseTestContains(t, output, "0005", "0001-0010", "source-error", "owned-shell", `data-native-slot="body"`)
}

func TestHorseProviderFailureAndInvalidResultSetNoPrivateCookies(t *testing.T) {
	for _, s := range []*horseTestService{
		{err: errors.New("original provider unavailable")},
		{result: HorsePageResult{Status: 200, SetCookies: []string{"fixture-private=do-not-emit; Path=/"}}},
	} {
		f, err := NewHorseFrontend(s)
		if err != nil {
			t.Fatal(err)
		}
		router := gin.New()
		if err := f.RegisterNativeRoutes(router); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, horsePath(HorseIndex), nil))
		if w.Code != http.StatusServiceUnavailable || len(w.Result().Cookies()) != 0 || strings.Contains(w.Body.String(), "00012") {
			t.Fatal("provider error/invalid result leaked private page or cookies")
		}
	}
}

type horseRouteSnapshotEntry struct {
	Method, Path, Handler string
	HandlerPointer        uintptr
}

// RouteInfo includes a nonnil function, which reflect.DeepEqual always rejects.
// Keep every exported route field and the function's code pointer in the ledger.
func horseRouteComparableSnapshot(routes gin.RoutesInfo) []horseRouteSnapshotEntry {
	if routes == nil {
		return nil
	}
	snapshot := make([]horseRouteSnapshotEntry, len(routes))
	for i, route := range routes {
		var pointer uintptr
		if route.HandlerFunc != nil {
			pointer = reflect.ValueOf(route.HandlerFunc).Pointer()
		}
		snapshot[i] = horseRouteSnapshotEntry{route.Method, route.Path, route.Handler, pointer}
	}
	return snapshot
}

func TestHorseRouteSnapshotComparisonRetainsEveryRouteField(t *testing.T) {
	first := func(c *gin.Context) { c.String(http.StatusAccepted, "first handler") }
	second := func(c *gin.Context) { c.String(http.StatusCreated, "second handler") }
	baseline := gin.RoutesInfo{{Method: http.MethodGet, Path: horsePath(HorseInfo), Handler: "original-handler", HandlerFunc: first}}
	before := horseRouteComparableSnapshot(baseline)
	copy := append(gin.RoutesInfo(nil), baseline...)
	if !reflect.DeepEqual(before, horseRouteComparableSnapshot(copy)) {
		t.Fatal("identical nonnil-handler route snapshot was rejected")
	}
	for _, name := range []string{"method", "path", "handler", "function", "missing", "extra"} {
		t.Run(name, func(t *testing.T) {
			changed := append(gin.RoutesInfo(nil), baseline...)
			switch name {
			case "method":
				changed[0].Method = http.MethodPost
			case "path":
				changed[0].Path = horsePath(HorseIndex)
			case "handler":
				changed[0].Handler = "changed-handler"
			case "function":
				changed[0].HandlerFunc = second
			case "missing":
				changed = changed[:0]
			case "extra":
				changed = append(changed, baseline[0])
			}
			if reflect.DeepEqual(before, horseRouteComparableSnapshot(changed)) {
				t.Fatal("single route snapshot mutation was ignored")
			}
		})
	}
}
