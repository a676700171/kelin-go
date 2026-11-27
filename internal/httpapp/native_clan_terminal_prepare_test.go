package httpapp

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeClanPasswordContinuationKeepsExactOriginalSplitOrderAndSeparateSID(t *testing.T) {
	page := nativeMemberResolvedPage{display: auth.NativeMemberDisplay{Ver: legacy.TextFromString("2")}, context: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "current-sid"}, ip: "192.0.2.1", user: &auth.UserInfo{ManagerLevel: "00"}, filter: legacy.NativeMemberInputFilter{Manager01: true}}
	source := legacy.TextFromString("clan/user_out.html?go=query-go&sid=query-sid&value=a=b&value=ignored&Value=case-preserved&n=excluded&N=excluded&needpassword=excluded&passwd=excluded&action=godel&csrf=fixture-token")
	form, err := nativeClanPasswordContinuation(source, page, frontend.ClanQuit)
	if err != nil {
		t.Fatal(err)
	}
	want := []frontend.NativeHiddenField{{Name: "go", Value: "query-go"}, {Name: "sid", Value: "query-sid"}, {Name: "value", Value: "a"}, {Name: "Value", Value: "case-preserved"}, {Name: "action", Value: "godel"}, {Name: "csrf", Value: "fixture-token"}}
	if len(form.QueryFields) != len(want) || form.ActionURL != "/clan/user_out.html" || form.SID != "current-sid" || form.ClientIP != page.ip || !form.ShowDisableHint {
		t.Fatal(form)
	}
	for i := range want {
		if form.QueryFields[i] != want[i] {
			t.Fatal(i, form.QueryFields[i], want[i])
		}
	}
	page.display.Ver = legacy.TextFromString("1")
	compact, err := nativeClanPasswordContinuation(source, page, frontend.ClanQuit)
	if err != nil {
		t.Fatal(err)
	}
	if len(compact.QueryFields) != 0 || compact.ClientIP != "" || compact.ShowDisableHint || !strings.Contains(compact.ActionURL, "value=a=b&value=ignored&Value=case-preserved") || strings.Contains(compact.ActionURL, "excluded") {
		t.Fatal(compact)
	}
}

func TestNativeClanPasswordContinuationUsesReachedSiteFilterNotNewActionPolicy(t *testing.T) {
	page := nativeMemberResolvedPage{display: auth.NativeMemberDisplay{Ver: legacy.TextFromString("2")}, context: frontend.PageContext{SID: "current-sid"}, ip: "192.0.2.1"}
	form, err := nativeClanPasswordContinuation(legacy.TextFromString("clan/setclan.html?action=gomod&id=3&siteid=1000"), page, frontend.ClanSetup)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range form.QueryFields {
		if field.Name == "action" {
			t.Fatal("original ToHtm action= filter was bypassed")
		}
	}
	if _, err = nativeClanPasswordContinuation(nil, page, frontend.ClanSetup); !errors.Is(err, ErrNativeClanTerminalSource) {
		t.Fatal("unknown source became a request-URI fallback", err)
	}
}

func TestNativeClanOrdinaryLoginKeepsSourceRelativeBackAndActualEmptyBack(t *testing.T) {
	back, err := nativeClanLoginContinuation(legacy.TextFromString("clan/main.html?siteid=1000&classid=7&sid=excluded&SID=excluded&n=excluded&needpassword=excluded&go=original"))
	if err != nil {
		t.Fatal(err)
	}
	if back != "clan/main.html?siteid=1000&classid=7&go=original" {
		t.Fatal(back)
	}
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "7", SID: "must-not-reflect"}}
	for _, target := range []string{back, ""} {
		out, err := nativeClanOriginalLoginResult(frontend.ClanPageResult{View: frontend.ClanPageView{Kind: frontend.ClanQuit}, Terminal: &frontend.ClanTerminalView{}}, page, target)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := url.Parse(out.LoginRedirect.URL)
		if err != nil {
			t.Fatal(err)
		}
		q := parsed.Query()
		if out.Status != http.StatusFound || out.View.Kind != "" || out.Terminal != nil || out.IndexRedirect != nil || len(q) != 3 || len(q["backurl"]) != 1 || q.Get("backurl") != target || strings.Contains(out.LoginRedirect.URL, "must-not-reflect") {
			t.Fatal(out)
		}
	}
}

func TestNativeClanConcreteFrontendBuilderAndBackendSingleClaimRenderDirectTip(t *testing.T) {
	s := &NativeClanService{}
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/setclan.html?siteid=1000&classid=7&id=3", nil)
	v := frontend.ClanTerminalView{PageContext: frontend.PageContext{SiteID: "1000", ClassID: "7", SID: "fixture-sid", Lang: "0"}, Page: frontend.ClanSetup, Kind: frontend.ClanTerminalTip, SourceVersion: "2", Title: "\u63d0\u793a\u4fe1\u606f", Content: &frontend.HomepageContent{Template: "original safe tip"}, Home: frontend.ClanLink{URL: "/wapindex.html?siteid=1000", Bound: true}, Back: frontend.ClanLink{URL: "/clan/my.html?siteid=1000&classid=7&id=3", Bound: true}, Source: &frontend.ClanTerminalSource{Mode: frontend.ClanTipDirect, SourceConfirmed: true, RawInput: "source-owned original direct assembly"}, TerminalConfirmed: true, OriginalPresentationConfirmed: true}
	expected, err := frontend.PrepareClanTerminalDefaultDocument(v, "")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := frontend.PrepareClanTerminalDefaultDocument(v, "")
	if err != nil {
		t.Fatal(err)
	}
	v.Source.ExpectedDocument = expected
	if err = s.bindClanTerminalDocument(r, v, actual); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err = frontend.RenderClanTerminal(&output, r, s, v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "original safe tip") || !strings.Contains(output.String(), `data-clan-terminal="SHOW_TIP_INFO"`) {
		t.Fatal("original terminal absent")
	}
	if err = frontend.RenderClanTerminal(&bytes.Buffer{}, r, s, v); err == nil {
		t.Fatal("complete source document claimed twice")
	}
}

func TestNativeClanAdminSourceKindsHavePublicDispatchButNoNilRuntimeSuccess(t *testing.T) {
	for _, kind := range []frontend.ClanPageKind{frontend.ClanSetup, frontend.ClanDeleteMember, frontend.ClanQuit, frontend.ClanDissolve} {
		if !nativeClanSourceKindImplemented(kind) {
			t.Fatal("private-only kind", kind)
		}
		r := httptest.NewRequest(http.MethodPost, "http://fixture.test"+nativeClanPath(kind), nil)
		if result, err := (&NativeClanService{}).ResolveClanPage(r.Context(), r, kind); err == nil || result.Status != 0 {
			t.Fatal("missing runtime was published", kind, result, err)
		}
	}
}
