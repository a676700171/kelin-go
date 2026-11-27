package frontend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func clanTerminalFixture(t *testing.T, kind ClanTerminalKind, version string, mode ClanTerminalMode) ClanTerminalView {
	t.Helper()
	v := ClanTerminalView{
		PageContext: PageContext{SiteID: "1", ClassID: "7", SID: "fixture-sid", Lang: "0"},
		Page:        ClanSetup, Kind: kind, SourceVersion: version,
		Content:           &HomepageContent{Template: "original safe tip"},
		Home:              ClanLink{URL: "/wapindex.html?siteid=1", Bound: true},
		TerminalConfirmed: true, OriginalPresentationConfirmed: true,
		Source: &ClanTerminalSource{Mode: mode, SourceConfirmed: true, RawInput: `<html><head></head><body><div class="subtitle">original source</div></body></html>`},
	}
	if kind == ClanTerminalPassword {
		v.Title = "\u8bf7\u8f93\u5165\u5bc6\u7801"
		v.Password = &ClanPasswordForm{Outcome: ClanPasswordRequired, ActionURL: "/clan/setclan.html", SID: v.SID}
		if version == "1" {
			v.Password.ActionURL += "?action=gomod&id=3&siteid=1&classid=7"
		} else {
			v.Password.ClientIP = "192.0.2.1"
			v.Password.QueryFields = []NativeHiddenField{{Name: "action", Value: "gomod"}, {Name: "id", Value: "3"}, {Name: "siteid", Value: "1"}, {Name: "classid", Value: "7"}}
		}
	} else {
		v.Title = "\u63d0\u793a\u4fe1\u606f"
		v.Back = ClanLink{URL: "/clan/my.html?siteid=1&classid=7&id=3", Bound: true}
	}
	var err error
	if mode == ClanTipDirect || mode == ClanPasswordDirect {
		v.Source.ExpectedDocument, err = PrepareClanTerminalDefaultDocument(v, "")
	} else {
		// Source-owned fixture document is fixed BEFORE Claim, not from output DOM.
		template := strings.Replace(clanTerminalDefaultTemplate, "<head>", `<head><meta name="source-shell" content="original">`, 1)
		v.Source.ExpectedDocument, err = PrepareClanTerminalDocument(v, ClanTerminalDocument{Template: template, Values: map[string]string{"terminalKind": string(v.Kind)}})
	}
	if err != nil {
		t.Fatal(err)
	}
	return v
}

type clanTerminalMock struct {
	v                     ClanTerminalView
	result                *ClanPageResult
	r                     *http.Request
	method, target        string
	claimCalls, bodyCalls int
	hook                  func(*ClanTerminalDocument) (*ClanTerminalDocument, error)
}

func (s *clanTerminalMock) ResolveClanPage(ctx context.Context, r *http.Request, kind ClanPageKind) (ClanPageResult, error) {
	s.r, s.method, s.target = r, r.Method, r.URL.String()
	if s.result != nil {
		return *s.result, nil
	}
	return ClanPageResult{Status: 200, Terminal: &s.v}, nil
}

func (s *clanTerminalMock) ConvertClanBody(context.Context, *http.Request, ClanBodyInput) (*HomepageContent, error) {
	s.bodyCalls++
	return nil, errors.New("ordinary body must not execute for terminal")
}

func (s *clanTerminalMock) ClaimClanTerminalDocument(ctx context.Context, r *http.Request, v ClanTerminalView) (*ClanTerminalDocument, error) {
	s.claimCalls++
	if r != s.r || ctx != r.Context() || r.Method != s.method || r.URL.String() != s.target || !reflect.DeepEqual(v, CloneClanTerminalView(s.v)) || s.claimCalls != 1 {
		return nil, errors.New("stale or repeated prepared request lease")
	}
	d := CloneClanTerminalDocument(s.v.Source.ExpectedDocument)
	if s.hook != nil {
		return s.hook(d)
	}
	return d, nil
}

func clanTerminalRender(t *testing.T, s *clanTerminalMock) (string, error) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, clanPath(s.v.Page), nil)
	if _, err := s.ResolveClanPage(r.Context(), r, s.v.Page); err != nil {
		return "", err
	}
	var out bytes.Buffer
	err := RenderClanTerminal(&out, r, s, s.v)
	return out.String(), err
}

func TestClanTerminalFourSourceModesAndVersions(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		for _, kind := range []ClanTerminalKind{ClanTerminalTip, ClanTerminalPassword} {
			modes := []ClanTerminalMode{ClanTipDirect}
			if kind == ClanTerminalPassword {
				modes = []ClanTerminalMode{ClanPasswordDirect}
			}
			if version != "1" {
				if kind == ClanTerminalTip {
					// Conditional-mode fixture only: captured ShowWEB_list returns empty.
					modes = append(modes, ClanTipWebList)
				} else if version == "3" || version == "4" {
					modes = append(modes, ClanPasswordWebView)
				}
			}
			for _, mode := range modes {
				s := &clanTerminalMock{v: clanTerminalFixture(t, kind, version, mode)}
				body, err := clanTerminalRender(t, s)
				if err != nil || s.claimCalls != 1 || s.bodyCalls != 0 || !strings.Contains(body, "original safe tip") || strings.Count(body, `data-native-slot="footer"`) != 1 {
					t.Fatalf("%s/%s/%s: err=%v claim=%d body=%d", kind, version, mode, err, s.claimCalls, s.bodyCalls)
				}
			}
		}
	}
}

func TestClanTerminalPasswordFourProducersOnly(t *testing.T) {
	for _, page := range clanKinds {
		v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
		v.Page, v.Password.ActionURL = page, clanPath(page)
		err := ValidateClanTerminalView(v)
		want := page == ClanSetup || page == ClanDeleteMember || page == ClanDissolve || page == ClanQuit
		if (err == nil) != want {
			t.Fatalf("password producer %s: %v", page, err)
		}
	}
}

func TestClanTerminalExactQueryFieldsAndDuplicateSID(t *testing.T) {
	v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
	v.Password.QueryFields = []NativeHiddenField{{Name: "sid", Value: "query-sid"}, {Name: "go", Value: "query-owned"}, {Name: "SID", Value: "case-distinct"}, {Name: "id", Value: "a=b"}}
	s := &clanTerminalMock{v: v}
	body, err := clanTerminalRender(t, s)
	if err != nil {
		t.Fatal(err)
	}
	previous := -1
	for _, token := range []string{`name="needpassword"`, `name="sid" value="query-sid"`, `name="go" value="query-owned"`, `name="SID" value="case-distinct"`, `name="id" value="a=b"`, `name="sid" value="fixture-sid"`, `type="submit" name="go"`} {
		at := strings.Index(body, token)
		if at <= previous {
			t.Fatalf("lost exact order %s", token)
		}
		previous = at
	}
	v.Password.QueryFields = append(v.Password.QueryFields, v.Password.QueryFields[0])
	if ValidateClanTerminalView(v) == nil {
		t.Fatal("exact name duplicate accepted")
	}
}

func TestClanTerminalCredentialFieldsRejectedCaseInsensitively(t *testing.T) {
	for _, name := range []string{"n", "N", "needpassword", "PASSWORD", "passwd", "logpass"} {
		v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
		v.Password.QueryFields = []NativeHiddenField{{Name: name, Value: "fixture-secret"}}
		if ValidateClanTerminalView(v) == nil {
			t.Fatal("hidden credential accepted", name)
		}
		if clanTerminalURL("/clan/setclan.html?"+name+"=fixture-secret", 0) == nil {
			t.Fatal("URL credential accepted", name)
		}
		if inspectClanTerminalSource(`<input type="hidden" name="`+name+`" value="fixture-secret">`) == nil {
			t.Fatal("raw credential accepted", name)
		}
	}
	if clanTerminalURL("/clan/setclan.html?backurl=%2Fclan%2Fmy.html%3FN%3Dfixture-secret", 0) == nil {
		t.Fatal("nested credential accepted")
	}
}

func TestClanTerminalRequiredRejectedAndOriginalLabels(t *testing.T) {
	for _, outcome := range []ClanPasswordOutcome{ClanPasswordRequired, ClanPasswordRejected} {
		for _, version := range []string{"1", "2", "3", "4"} {
			v := clanTerminalFixture(t, ClanTerminalPassword, version, ClanPasswordDirect)
			v.Lang, v.Title, v.Password.Outcome = "2", "show my password", outcome
			body, err := clanTerminalRender(t, &clanTerminalMock{v: v})
			if err != nil || !strings.Contains(body, "show my password") || !strings.Contains(body, "back Index") {
				t.Fatal(err)
			}
			if version == "1" && (!strings.Contains(body, ">GO</button>") || strings.Contains(body, "ipline")) {
				t.Fatal("compact label/IP branch changed")
			}
			if version != "1" && (!strings.Contains(body, "Tips:") || !strings.Contains(body, "\u786e\u5b9a") || !strings.Contains(body, "\u5f53\u524dIP:")) {
				t.Fatal("modern original labels changed")
			}
		}
	}
}

func TestClanTerminalInheritedTimerExactAndNoInventedTimer(t *testing.T) {
	v := clanTerminalFixture(t, ClanTerminalPassword, "3", ClanPasswordWebView)
	v.Source.ExpectedDocument.RefreshContent = "7;url=/clan/my.html?siteid=1&sid=fixture-sid"
	body, err := clanTerminalRender(t, &clanTerminalMock{v: v})
	if err != nil || strings.Count(body, `http-equiv="refresh"`) != 1 || !strings.Contains(body, "7;url=") {
		t.Fatal(err)
	}
	v.Source.ExpectedDocument.RefreshContent = ""
	body, err = clanTerminalRender(t, &clanTerminalMock{v: v})
	if err != nil || strings.Contains(body, `http-equiv="refresh"`) {
		t.Fatal("default timer fabricated", err)
	}
	s := &clanTerminalMock{v: v, hook: func(d *ClanTerminalDocument) (*ClanTerminalDocument, error) {
		d.RefreshContent = "2;url=/clan/my.html?siteid=1"
		return d, nil
	}}
	if body, err := clanTerminalRender(t, s); err == nil || body != "" {
		t.Fatal("changed actual Timer accepted")
	}
}

func TestClanTerminalCompactWEBFailureAndNoShellFallback(t *testing.T) {
	for _, kind := range []ClanTerminalKind{ClanTerminalTip, ClanTerminalPassword} {
		mode := ClanTipDirect
		if kind == ClanTerminalPassword {
			mode = ClanPasswordDirect
		}
		v := clanTerminalFixture(t, kind, "1", mode)
		if kind == ClanTerminalTip {
			v.Source.Mode = ClanTipWebList
		} else {
			v.Source.Mode = ClanPasswordWebView
		}
		if ValidateClanTerminalView(v) == nil {
			t.Fatal("original compact substring failure fell back")
		}
		if _, err := PrepareClanTerminalDefaultDocument(v, ""); err == nil {
			t.Fatal("default builder replaced WEB source")
		}
	}
}

func TestClanTerminalSourceExpectedValidatedBeforeClaim(t *testing.T) {
	v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
	v.Source.ExpectedDocument.Template = strings.Replace(v.Source.ExpectedDocument.Template, "{{.Body}}", `{{.Body}}<input type="hidden" name="extra" value="fake">`, 1)
	s := &clanTerminalMock{v: v}
	if body, err := clanTerminalRender(t, s); err == nil || body != "" || s.claimCalls != 0 {
		t.Fatal("invalid source expectation reached actual claim")
	}
}

func TestClanTerminalActualDOMCannotAuthorizeItself(t *testing.T) {
	v := clanTerminalFixture(t, ClanTerminalPassword, "3", ClanPasswordWebView)
	s := &clanTerminalMock{v: v, hook: func(d *ClanTerminalDocument) (*ClanTerminalDocument, error) {
		d.Template = strings.Replace(d.Template, `content="original"`, `content="actual-mutated"`, 1)
		return d, nil
	}}
	if body, err := clanTerminalRender(t, s); err == nil || body != "" || s.claimCalls != 1 {
		t.Fatal("actual DOM was used as source expectation")
	}
}

func TestClanTerminalNilAndErrorFailWithoutRawFallback(t *testing.T) {
	for _, hook := range []func(*ClanTerminalDocument) (*ClanTerminalDocument, error){func(*ClanTerminalDocument) (*ClanTerminalDocument, error) { return nil, nil }, func(*ClanTerminalDocument) (*ClanTerminalDocument, error) {
		return nil, errors.New("original conversion failed")
	}} {
		s := &clanTerminalMock{v: clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect), hook: hook}
		if body, err := clanTerminalRender(t, s); err == nil || body != "" || s.bodyCalls != 0 {
			t.Fatal("terminal converter fell back")
		}
	}
}

type clanNormalOnlyMock struct{ v ClanTerminalView }

func (s clanNormalOnlyMock) ResolveClanPage(context.Context, *http.Request, ClanPageKind) (ClanPageResult, error) {
	return ClanPageResult{Status: 200, Terminal: &s.v}, nil
}
func (s clanNormalOnlyMock) ConvertClanBody(context.Context, *http.Request, ClanBodyInput) (*HomepageContent, error) {
	return nil, errors.New("must not run")
}

func TestClanTerminalOptionalServiceAndCancellation(t *testing.T) {
	v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
	r := httptest.NewRequest(http.MethodGet, clanPath(v.Page), nil)
	if err := RenderClanTerminal(io.Discard, r, clanNormalOnlyMock{v: v}, v); err == nil {
		t.Fatal("missing optional seam fell back")
	}
	ctx, cancel := context.WithCancel(r.Context())
	cancel()
	s := &clanTerminalMock{v: v}
	if err := RenderClanTerminal(io.Discard, r.WithContext(ctx), s, v); err == nil || s.claimCalls != 0 {
		t.Fatal("cancelled request claimed document")
	}
}

func TestClanTerminalPreparedRequestLeaseRejectsOtherRequest(t *testing.T) {
	s := &clanTerminalMock{v: clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)}
	r := httptest.NewRequest(http.MethodPost, clanPath(s.v.Page), nil)
	s.ResolveClanPage(r.Context(), r, s.v.Page)
	if err := RenderClanTerminal(io.Discard, r.Clone(r.Context()), s, s.v); err == nil {
		t.Fatal("different request pointer passed prepared lease")
	}
}

func TestClanTerminalClonesSourceAndDocument(t *testing.T) {
	v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
	c := CloneClanTerminalView(v)
	c.Password.QueryFields[0].Value = "mutated"
	c.Source.ExpectedDocument.Values["terminalKind"] = "mutated"
	if v.Password.QueryFields[0].Value == "mutated" || v.Source.ExpectedDocument.Values["terminalKind"] == "mutated" {
		t.Fatal("provider objects aliased")
	}
}

func TestClanTerminalClonePreservesNilEmptyAndNonemptyShapes(t *testing.T) {
	for _, fields := range [][]NativeHiddenField{nil, {}, {{Name: "go", Value: "source"}}} {
		v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
		v.Password.QueryFields = fields
		c := CloneClanTerminalView(v)
		if !reflect.DeepEqual(v, c) || (fields == nil) != (c.Password.QueryFields == nil) {
			t.Fatal("query field source shape changed")
		}
		if len(fields) != 0 {
			c.Password.QueryFields[0].Value = "changed"
			if fields[0].Value != "source" {
				t.Fatal("query fields aliased")
			}
		}
	}
	for _, d := range []*ClanTerminalDocument{
		{Template: "source"},
		{Template: "source", Values: map[string]string{}, Lists: map[string][]HomepageItem{}},
		{Template: "source", Values: map[string]string{"key": "value"}, Lists: map[string][]HomepageItem{"nil": nil, "empty": {}, "row": {{Key: "1", Label: "source"}}}},
	} {
		c := CloneClanTerminalDocument(d)
		if !reflect.DeepEqual(d, c) {
			t.Fatal("document map/list source shape changed")
		}
		if len(c.Lists["row"]) != 0 {
			c.Lists["row"][0].Label = "changed"
			if d.Lists["row"][0].Label != "source" {
				t.Fatal("document list aliased")
			}
		}
	}
}

func TestClanTerminalNilWriterRejectedBeforeClaim(t *testing.T) {
	v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
	s := &clanTerminalMock{v: v}
	r := httptest.NewRequest(http.MethodPost, clanPath(v.Page), nil)
	var typedNil *bytes.Buffer
	for _, writer := range []io.Writer{nil, typedNil} {
		if err := RenderClanTerminal(writer, r, s, v); err == nil || s.claimCalls != 0 {
			t.Fatal("nil writer accepted or claimed")
		}
	}
}

func TestClanTerminalTimerMoveAndExtraAttributeRejected(t *testing.T) {
	v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
	v.Source.ExpectedDocument.RefreshContent = "7;url=/clan/my.html?siteid=1"
	for _, mutate := range []func(string) string{
		func(source string) string {
			timer := `{{if .RefreshContent}}<meta http-equiv="refresh" content="{{.RefreshContent}}">{{end}}`
			without := strings.Replace(source, timer, "", 1)
			return strings.Replace(without, `{{template "native-page-head" .}}`, timer+`{{template "native-page-head" .}}`, 1)
		},
		func(source string) string {
			return strings.Replace(source, `http-equiv="refresh" content=`, `http-equiv="refresh" class="extra" content=`, 1)
		},
	} {
		s := &clanTerminalMock{v: v, hook: func(d *ClanTerminalDocument) (*ClanTerminalDocument, error) {
			d.Template = mutate(d.Template)
			return d, nil
		}}
		if body, err := clanTerminalRender(t, s); err == nil || body != "" || s.claimCalls != 1 {
			t.Fatal("actual Timer move/extra attribute accepted")
		}
		badExpected := CloneClanTerminalView(v)
		badExpected.Source.ExpectedDocument.Template = mutate(badExpected.Source.ExpectedDocument.Template)
		s = &clanTerminalMock{v: badExpected}
		if body, err := clanTerminalRender(t, s); err == nil || body != "" || s.claimCalls != 0 {
			t.Fatal("invalid source Timer reached Claim")
		}
	}
}

func TestClanTerminalPasswordWEBRejectsVersion2(t *testing.T) {
	v := clanTerminalFixture(t, ClanTerminalPassword, "3", ClanPasswordWebView)
	v.SourceVersion = "2"
	s := &clanTerminalMock{v: v}
	if body, err := clanTerminalRender(t, s); err == nil || body != "" || s.claimCalls != 0 {
		t.Fatal("version2 invented a reachable ShowWEB_view shell")
	}
}

func TestClanTerminalSourceOwnedTimerTextIsNotParsed(t *testing.T) {
	for _, seconds := range []string{"7.5", "\u4e03"} {
		v := clanTerminalFixture(t, ClanTerminalPassword, "3", ClanPasswordWebView)
		v.Source.ExpectedDocument.RefreshContent = seconds + ";url=/clan/my.html?siteid=1"
		body, err := clanTerminalRender(t, &clanTerminalMock{v: v})
		if err != nil || !strings.Contains(body, seconds+";url=") {
			t.Fatal("source Timer was parsed/normalized", err)
		}
	}
}

func TestClanTerminalMissingSourceAndPrefilledPasswordRejected(t *testing.T) {
	for _, mutate := range []func(*ClanTerminalView){
		func(v *ClanTerminalView) { v.Source.SourceConfirmed = false },
		func(v *ClanTerminalView) { v.Source.ExpectedDocument = nil },
		func(v *ClanTerminalView) {
			v.Source.RawInput = `<input type="password" name="needpassword" value="fixture-secret">`
		},
		func(v *ClanTerminalView) { v.Password.SID = "other-request" },
		func(v *ClanTerminalView) { v.Home.URL = "/wapindex.html?siteid=1&sid=fixture-sid" },
		func(v *ClanTerminalView) { v.Source.Mode = "UNKNOWN" },
	} {
		v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
		mutate(&v)
		if ValidateClanTerminalView(v) == nil {
			t.Fatal("missing/foreign source projection accepted")
		}
	}
}

func TestClanTerminalLoginRejectsPrivateFieldsAndExternalTarget(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/clan/user_out.html", nil)
	for _, target := range []string{
		"/waplogin.html?siteid=1&classid=7&backurl=%2Fclan%2Fmy.html&sid=fixture-sid",
		"/waplogin.html?siteid=1&classid=7&backurl=%2Fclan%2Fmy.html%3Fsid%3Dfixture-sid",
		"https://other.invalid/waplogin.html?siteid=1&classid=7&backurl=%2Fclan%2Fmy.html",
		"/waplogin.html?siteid=1&classid=7&backurl=%2Fclan%2Fmy.html%3Fn%3Dfixture-secret",
	} {
		if clanLoginTarget(r, &ClanLoginRedirect{URL: target, SourceConfirmed: true}) == nil {
			t.Fatal("unsafe login target accepted", target)
		}
	}
}

func TestClanTerminalAddsOnlyTwoContinuationPOSTKinds(t *testing.T) {
	for _, page := range clanKinds {
		old := page == ClanCreate || page == ClanJoin || page == ClanSetup || page == ClanDissolve || page == ClanArenaChat || page == ClanChat || page == ClanPrivateChat || page == ClanBuyMembers || page == ClanBuyPower || page == ClanBuyAdminPower || page == ClanConfig
		want := old || page == ClanDeleteMember || page == ClanQuit
		if clanHasPost(page) != want {
			t.Fatal("POST scope changed", page)
		}
	}
}

func TestClanTerminalRouteStatusLoginAndMixedOutcome(t *testing.T) {
	gin.SetMode(gin.TestMode)
	login := &ClanLoginRedirect{URL: "/waplogin.html?siteid=1&classid=7&backurl=%2Fclan%2Fmy.html%3Fsiteid%3D1%26id%3D3", SourceConfirmed: true}
	for _, status := range []int{200, 302, 403} {
		s := &clanTerminalMock{result: &ClanPageResult{Status: status, LoginRedirect: login}}
		f, err := NewClanFrontend(s)
		if err != nil {
			t.Fatal(err)
		}
		router := gin.New()
		if err := f.RegisterNativeRoutes(router); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/clan/user_out.html", nil))
		if status == 302 {
			if w.Code != 302 || w.Header().Get("Location") != login.URL || w.Body.Len() != 0 || s.claimCalls != 0 {
				t.Fatal("real login redirect changed")
			}
		} else if w.Code == status {
			t.Fatal("invalid login status accepted", status)
		}
	}
	v := clanTerminalFixture(t, ClanTerminalPassword, "2", ClanPasswordDirect)
	for _, result := range []ClanPageResult{{Status: 200, View: ClanPageView{Kind: ClanSetup}, Terminal: &v}, {Status: 403, Terminal: &v}, {Status: 200, Terminal: &v, LoginRedirect: login}, {Status: 302, IndexRedirect: &ClanIndexRedirect{Resolved: true}, Terminal: &v}} {
		s := &clanTerminalMock{result: &result}
		f, _ := NewClanFrontend(s)
		router := gin.New()
		f.RegisterNativeRoutes(router)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/clan/setclan.html", nil))
		if w.Code == 200 || w.Code == 302 || s.claimCalls != 0 {
			t.Fatal("mixed terminal/private page accepted")
		}
	}
}

func TestClanTerminalRouteOriginal200AndContinuationPOST(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, page := range []ClanPageKind{ClanDeleteMember, ClanQuit} {
		for _, kind := range []ClanTerminalKind{ClanTerminalTip, ClanTerminalPassword} {
			mode := ClanTipDirect
			if kind == ClanTerminalPassword {
				mode = ClanPasswordDirect
			}
			v := clanTerminalFixture(t, kind, "2", mode)
			v.Page = page
			if v.Password != nil {
				v.Password.ActionURL = clanPath(page)
				v.Password.QueryFields[0].Value = "godel"
			}
			s := &clanTerminalMock{v: v}
			f, err := NewClanFrontend(s)
			if err != nil {
				t.Fatal(err)
			}
			router := gin.New()
			if err := f.RegisterNativeRoutes(router); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, clanPath(page), nil))
			if w.Code != 200 || s.claimCalls != 1 || s.bodyCalls != 0 || !strings.Contains(w.Body.String(), "original safe tip") {
				t.Fatalf("original200 POST %s/%s code=%d claim=%d ordinary=%d", page, kind, w.Code, s.claimCalls, s.bodyCalls)
			}
		}
	}
}

func TestClanOriginalPasswordGateLoginEmptyBackurl302(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, page := range []ClanPageKind{ClanSetup, ClanDeleteMember} {
		target := "/waplogin.html?siteid=1&classid=7&backurl="
		s := &clanTerminalMock{result: &ClanPageResult{Status: http.StatusFound, LoginRedirect: &ClanLoginRedirect{URL: target, SourceConfirmed: true}}}
		f, err := NewClanFrontend(s)
		if err != nil {
			t.Fatal(err)
		}
		router := gin.New()
		if err := f.RegisterNativeRoutes(router); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, clanPath(page), nil))
		if w.Code != http.StatusFound || w.Header().Get("Location") != target || w.Body.Len() != 0 || s.claimCalls != 0 || s.bodyCalls != 0 {
			t.Fatalf("original gate IsLogin %s: code=%d location=%q body=%d claim=%d ordinary=%d", page, w.Code, w.Header().Get("Location"), w.Body.Len(), s.claimCalls, s.bodyCalls)
		}
	}
}

func TestClanLoginEmptyBackurlStillRequiresExactThreeFields(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/clan/setclan.html", nil)
	for _, tc := range []struct {
		target string
		valid  bool
	}{
		{"/waplogin.html?siteid=1&classid=7&backurl=", true},
		{"/waplogin.html?siteid=1&classid=7", false},
		{"/waplogin.html?siteid=1&classid=7&backurl=&backurl=", false},
		{"/waplogin.html?siteid=1&classid=7&backurl=&sid=fixture-sid", false},
		{"/waplogin.html?siteid=1&classid=7&backurl=&extra=value", false},
		{"https://other.invalid/waplogin.html?siteid=1&classid=7&backurl=", false},
	} {
		err := clanLoginTarget(r, &ClanLoginRedirect{URL: tc.target, SourceConfirmed: true})
		if (err == nil) != tc.valid {
			t.Fatalf("empty vs absent/repeated/foreign %q: %v", tc.target, err)
		}
	}
	if clanLoginTarget(r, &ClanLoginRedirect{URL: "/waplogin.html?siteid=1&classid=7&backurl="}) == nil {
		t.Fatal("unconfirmed source accepted")
	}
}

func TestClanLoginNonemptyBackurlSafetyUnchanged(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/clan/user_del.html", nil)
	for _, tc := range []struct {
		backurl string
		valid   bool
	}{
		{"%2Fclan%2Fmy.html%3Fsiteid%3D1%26classid%3D7%26id%3D3", true},
		{"%2Fclan%2Fmy.aspx%3Fsiteid%3D1", false},
		{"%2Fclan%2Fmy.html%3FSID%3Dfixture-sid", false},
		{"%2Fclan%2Fmy.html%3FN%3Dfixture-secret", false},
		{"%2Fclan%2Fmy.html%3Fpassword%3Dfixture-secret", false},
	} {
		target := "/waplogin.html?siteid=1&classid=7&backurl=" + tc.backurl
		err := clanLoginTarget(r, &ClanLoginRedirect{URL: target, SourceConfirmed: true})
		if (err == nil) != tc.valid {
			t.Fatalf("nonempty policy changed %q: %v", tc.backurl, err)
		}
	}
}
