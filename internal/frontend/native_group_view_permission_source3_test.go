package frontend

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGroupViewPermissionSource3KeepsCompleteModernBody(t *testing.T) {
	v2 := groupViewPermissionFixture("2")
	v3 := groupViewPermissionFixture("3")
	body2 := groupViewPermissionHTML(t, v2)
	body3 := groupViewPermissionHTML(t, v3)
	if !strings.Contains(body3, `data-group-view-version="3"`) ||
		strings.Replace(body3, `data-group-view-version="3"`, `data-group-view-version="2"`, 1) != body2 {
		t.Fatal("source3 changed the complete modern body or normalized its version")
	}
	if strings.Count(body3, `<option value="102">`) != 3 || strings.Count(body3, `name="csrf"`) != 1 ||
		!strings.Contains(body3, `method="post"`) || !strings.Contains(body3, `name="action" value="search"`) {
		t.Fatal("source3 lost current/duplicate options or the original POST search")
	}
	if v2.SourceVersion != "2" || v3.SourceVersion != "3" {
		t.Fatal("render mutated the producer-owned source version")
	}
}

func TestGroupViewPermissionSource3PreservesRemainingGuards(t *testing.T) {
	cases := []func(*GroupViewPermissionView){
		func(v *GroupViewPermissionView) { v.OriginalDisplayConfirmed = false },
		func(v *GroupViewPermissionView) { v.List.Search.Method = http.MethodGet },
		func(v *GroupViewPermissionView) { v.List.Search.HiddenFields[0].Value = "class" },
		func(v *GroupViewPermissionView) { v.List.Search.HiddenFields[3].Value = "" },
		func(v *GroupViewPermissionView) { v.List.Search.HiddenFields[3].Name = "sid" },
		func(v *GroupViewPermissionView) { v.List.VersionSwitchConfirmed = true },
		func(v *GroupViewPermissionView) { v.List.Search.ActionURL = GroupViewPermissionPath + "?siteid=2000" },
		func(v *GroupViewPermissionView) { v.List.Rows[0].Name = nil },
	}
	for _, mutate := range cases {
		v := groupViewPermissionFixture("3")
		mutate(&v)
		var out bytes.Buffer
		if err := RenderGroupViewPermissionPage(&out, v); err == nil || out.Len() != 0 {
			t.Fatal("source3 bypassed a remaining original context, form or data guard")
		}
	}
}

func TestGroupViewPermissionSource3DenialRemainsPublicOnly(t *testing.T) {
	v := GroupViewPermissionView{PageContext: groupViewPermissionFixture("3").PageContext,
		SourceVersion: "3", Outcome: GroupViewPermissionDenied, OriginalDisplayConfirmed: true,
		Message: "actual-source3-denial<&>"}
	body := groupViewPermissionHTML(t, v)
	if !strings.Contains(body, "actual-source3-denial&lt;&amp;&gt;") || strings.Contains(body, "<form") {
		t.Fatal("source3 denial disappeared or exposed a private form")
	}
	v.List = groupViewPermissionFixture("3").List
	var out bytes.Buffer
	if err := RenderGroupViewPermissionPage(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("source3 denial accepted private list data")
	}
}

func TestGroupViewPermissionSource3CustomEndPreservesReturns(t *testing.T) {
	v := groupViewPermissionFixture("3")
	v.Error = &HomepageContent{Template: `<a href="/legacy.aspx">must-not-be-evaluated</a>`}
	v.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
	body := groupViewPermissionHTML(t, v)
	groupViewPermissionOrder(t, body, "actual-column-one", "actual-linkURL",
		`href="/bbs/togroupinfo.html?siteid=1000"`, `href="/wapindex.html?siteid=1000&amp;classid=0"`)
	if !strings.Contains(body, `data-original-response-end="true"`) || strings.Contains(body, "must-not-be-evaluated") {
		t.Fatal("source3 lost custom End or evaluated the unreachable outer ERROR")
	}
}

func TestGroupViewPermissionSource3PreservesZeroAndNullLists(t *testing.T) {
	v := groupViewPermissionFixture("3")
	v.List.CurrentToID, v.List.CurrentToIDNameRaw = "0", ""
	v.List.CurrentIdentity = nil
	v.List.Definitions, v.List.Rows = nil, nil
	v.List.DefinitionsNull, v.List.RowsNull = true, true
	body := groupViewPermissionHTML(t, v)
	if strings.Count(body, `<option value="0">`) != 2 ||
		!strings.Contains(body, `<option value="">`) || !strings.Contains(body, `class="tip"`) {
		t.Fatal("source3 conflated zero/current options or original null-list placeholders")
	}
	v.List.Definitions = []GroupViewPermissionDefinition{}
	v.List.Rows = []GroupViewPermissionRow{}
	v.List.DefinitionsNull, v.List.RowsNull = false, false
	body = groupViewPermissionHTML(t, v)
	if strings.Contains(body, `<option value="">`) || strings.Contains(body, `<div class="tip">`) {
		t.Fatal("source3 turned nonnull empty lists into source null branches")
	}
}

func TestGroupViewPermissionSource3EffectiveActionKeepsActualQuery(t *testing.T) {
	target := GroupViewPermissionPath + "?siteid=1000&classid=0&toid=102&toid=104"
	s := &groupViewPermissionServiceFixture{result: groupViewPermissionRouteResult("3", target)}
	r := groupViewPermissionRouter(t, s)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	if w.Code != http.StatusOK || s.loads != 1 || !strings.Contains(w.Body.String(), `data-group-view-version="3"`) {
		t.Fatal("source3 rejected its actual modern current URL")
	}
	s.result.View.List.Search.ActionURL = GroupViewPermissionPath + "?siteid=1000&classid=0&toid=102"
	s.result.SetCookies = []string{"must-not-escape=fixture; Path=/"}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" ||
		w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "<form") {
		t.Fatal("source3 bypassed the aciont effective-target guard or leaked side effects")
	}
}

func TestGroupViewPermissionSource3POSTPassesRawBodyOnce(t *testing.T) {
	target := GroupViewPermissionPath + "?siteid=1000&classid=0&action=class&toid=104"
	raw := "toid=102&toid=105&action=search&siteid=1000&classid=0&csrf=FIXTURE&g=Search"
	s := &groupViewPermissionServiceFixture{result: groupViewPermissionRouteResult("3", target)}
	r := groupViewPermissionRouter(t, s)
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(raw))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || s.submits != 1 || s.loads != 0 || s.request != req ||
		s.rawBody != raw || s.rawQuery != req.URL.RawQuery {
		t.Fatal("source3 normalized original duplicate body/query fields or retried POST")
	}
}
