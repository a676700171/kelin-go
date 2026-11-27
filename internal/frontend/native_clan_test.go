package frontend

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func clanTestSource(s string) ClanSourceText { return ClanSourceText{Value: &s} }

func clanTestView(k ClanPageKind, version string) ClanPageView {
	v := ClanPageView{
		PageContext: PageContext{SiteID: "1000", ClassID: "2", SiteName: "fixture", Lang: "0"},
		Kind:        k, SourceVersion: version, ID: "3", PageNumber: "1", BackType: "gamesadmin",
		AdmissionConfirmed: true, DisplayConfirmed: true, PermissionConfirmed: true,
		Error: clanTestSource("<i>ERROR</i>"), GetVS: clanTestSource("<u>GETVS</u>"),
	}
	if version == "1" {
		x := "actual-resolved"
		v.Text = &ClanTextDisplay{Position: "left", VariableSuffix: "17", ConfigChkAll: &x, PurchaseToUserID: &x}
	}
	f := ClanFormBinding{URL: clanPath(k), CSRF: "fixture-csrf", Bound: true}
	l := ClanLink{URL: "/clan/main.html?siteid=1000&classid=2", Bound: true}
	switch k {
	case ClanMain:
		v.Main = &ClanMainPage{HotNull: true, MineNull: true, Return: l, Home: l}
	case ClanList:
		v.List = &ClanListPage{Type: "0", ListNull: true, Return: l, Home: l}
	case ClanHome:
		v.Home = &ClanHomePage{Name: "fixture clan", Return: l, Home: l}
	case ClanProfile:
		v.Profile = &ClanProfilePage{ListNull: true, Return: l, Home: l}
	case ClanRule:
		v.Rule = &ClanSimplePage{Return: l, Home: l}
	case ClanApp:
		v.App = &ClanAppPage{Return: l, Home: l}
	case ClanCreate:
		v.Create = &ClanCreatePage{Form: f, Return: l}
	case ClanJoin:
		v.Join = &ClanJoinPage{Form: f, Return: l}
	case ClanSetup:
		v.Setup = &ClanSetupPage{Form: f, Return: l, OpenJoinValue: "True"}
	case ClanConfig:
		v.Config = &ClanConfigPage{Form: f, Return: l}
	case ClanDeleteMember:
		v.DeleteMember = &ClanConfirmationPage{Confirm: l, Return: l}
	case ClanQuit:
		v.Quit = &ClanConfirmationPage{Confirm: l, Return: l}
	case ClanDeleteChat:
		v.DeleteChat = &ClanConfirmationPage{Confirm: l, Return: l}
	case ClanDissolve:
		v.Dissolve = &ClanDissolvePage{Transfer: f, Dissolve: f, Return: l}
	case ClanAttack:
		v.Attack = &ClanSimplePage{Return: l}
	case ClanBuyMembers:
		v.BuyMembers = &ClanPurchasePage{Form: f, Return: l, Home: l, BackURL: "clan/my.html?siteid=1000&classid=2&id=3"}
	case ClanBuyPower:
		v.BuyPower = &ClanPurchasePage{Form: f, Return: l, Home: l, BackURL: "clan/my.html?siteid=1000&classid=2&id=3"}
	case ClanBuyAdminPower:
		v.BuyAdminPower = &ClanPurchasePage{Form: f, Return: l, Home: l, BackURL: "clan/my.html?siteid=1000&classid=2&id=3"}
	case ClanAdmins:
		v.Admins = &ClanAdministratorsPage{Return: l, Home: l}
	case ClanMembers:
		v.Members = &ClanMembersPage{Title: "fixture members", Return: l, Home: l}
	case ClanRequests:
		v.Requests = &ClanRequestsPage{Return: l, Home: l}
	case ClanArena:
		v.Arena = &ClanArenaPage{Return: l, Home: l}
	case ClanArenaChat:
		v.ArenaChat = &ClanConversationPage{Title: "fixture arena", Return: l, Home: l}
	case ClanChat:
		v.Chat = &ClanConversationPage{Title: "fixture chat", Return: l, Home: l}
	case ClanPrivateChat:
		v.PrivateChat = &ClanPrivateChatPage{Return: l, Home: l}
	}
	return v
}

func clanTestBody(t *testing.T, v ClanPageView) string {
	t.Helper()
	var out bytes.Buffer
	if err := ValidateClanPageView(v); err != nil {
		t.Fatal(err)
	}
	if err := renderClanBody(&out, v); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestClanCompleteFixedKindsAndOriginalPostInventory(t *testing.T) {
	if len(clanKinds) != 27 {
		t.Fatal("original family inventory changed")
	}
	seen := map[ClanPageKind]bool{}
	posts := 0
	for _, k := range clanKinds {
		if seen[k] || clanPath(k) == "" {
			t.Fatalf("duplicate or missing kind %s", k)
		}
		seen[k] = true
		if clanHasPost(k) {
			posts++
		}
	}
	if posts != 13 || clanHasPost(ClanArena) || clanHasPost(ClanAttack) || clanHasPost(ClanDeleteChat) {
		t.Fatal("original GET-write/self POST inventory changed")
	}
	if clanPath("unknown") != "" {
		t.Fatal("invented wildcard page")
	}
}

func TestClanOtherEighteenBodiesAllOriginalSourceVersions(t *testing.T) {
	kinds := []ClanPageKind{ClanMain, ClanList, ClanHome, ClanProfile, ClanRule, ClanApp, ClanCreate, ClanJoin, ClanSetup, ClanConfig, ClanDeleteMember, ClanDissolve, ClanQuit, ClanDeleteChat, ClanAttack, ClanBuyMembers, ClanBuyPower, ClanBuyAdminPower}
	for _, k := range kinds {
		for _, version := range []string{"1", "2", "3", "4"} {
			t.Run(string(k)+"/"+version, func(t *testing.T) {
				v := clanTestView(k, version)
				got := clanTestBody(t, v)
				if strings.Contains(strings.ToLower(got), ".aspx") {
					t.Fatal("active legacy navigation")
				}
				if version == "1" && (!strings.HasPrefix(got, "<p") || !strings.HasSuffix(got, "</p>")) {
					t.Fatal("compact original shell missing")
				}
				if version != "1" && strings.Contains(got, `<p align=`) {
					t.Fatal("source else collapsed to compact")
				}
			})
		}
	}
}

func TestClanBodyTerminalModesAndAfterErrorPlacement(t *testing.T) {
	for _, k := range clanKinds {
		if k == ClanIndex || k == ClanInfo {
			continue
		}
		v := clanTestView(k, "1")
		expected := ClanBodyWhole
		switch k {
		case ClanCreate, ClanJoin, ClanSetup, ClanConfig, ClanDeleteMember, ClanDissolve, ClanQuit, ClanDeleteChat, ClanAttack, ClanAdmins:
			expected = ClanBodyDirect
		case ClanBuyMembers, ClanBuyPower, ClanBuyAdminPower:
			expected = ClanBodyPurchase
		}
		if clanBodyMode(v) != expected {
			t.Fatalf("%s original terminal mode changed", k)
		}
		after := clanAfterBody(v).Value
		hasAfter := k == ClanMain || k == ClanHome || k == ClanProfile || k == ClanRule || k == ClanApp || k == ClanAdmins
		if hasAfter != (after != nil) {
			t.Fatalf("%s after-body ERROR classification", k)
		}
		if hasAfter && strings.Contains(clanTestBody(t, v), "ERROR") {
			t.Fatalf("%s ERROR moved into terminal input", k)
		}
	}
	for _, k := range []ClanPageKind{ClanBuyMembers, ClanBuyPower, ClanBuyAdminPower} {
		v := clanTestView(k, "3")
		clanPurchase(v).WebTemplate = clanTestSource("wrapper[view][view]")
		if clanBodyMode(v) != ClanBodyPurchaseWeb {
			t.Fatal("web shell not classified")
		}
		v.SourceVersion = "1"
		if clanBodyMode(v) != ClanBodyPurchase {
			t.Fatal("web override applied to compact")
		}
	}
}

func TestClanSourceSuccessNeedsActualCommittedOutcome(t *testing.T) {
	for _, info := range []string{"OK", "CHANGOK", "DELOK"} {
		v := clanTestView(ClanDissolve, "2")
		v.Info = info
		v.InfoConfirmed = true
		if ValidateClanPageView(v) == nil {
			t.Fatal("uncommitted source success accepted")
		}
		v.MutationCommitted = true
		if err := ValidateClanPageView(v); err != nil {
			t.Fatal(err)
		}
	}
	v := clanTestView(ClanCreate, "2")
	v.Info = "NOMONEY"
	if ValidateClanPageView(v) == nil {
		t.Fatal("unconfirmed INFO accepted")
	}
}

func TestClanNullAndNonemptySourceFactsNotNormalised(t *testing.T) {
	v := clanTestView(ClanList, "3")
	v.List.ListNull = false
	if strings.Contains(clanTestBody(t, v), "暂无记录") {
		t.Fatal("empty list changed to null list")
	}
	v.List.ListNull = true
	if !strings.Contains(clanTestBody(t, v), "暂无记录") {
		t.Fatal("null-list branch omitted")
	}
	v = clanTestView(ClanProfile, "3")
	v.Profile.ListNull = false
	if ValidateClanPageView(v) == nil {
		t.Fatal("original [0] fact silently repaired")
	}
	v = clanTestView(ClanRule, "1")
	if !strings.Contains(clanTestBody(t, v), "游戏5秒") {
		t.Fatal("compact rules changed")
	}
	v = clanTestView(ClanRule, "4")
	if !strings.Contains(clanTestBody(t, v), "游戏10秒") {
		t.Fatal("else rules changed")
	}
}

func TestClanCompactFormDefectsAndActualBindings(t *testing.T) {
	v := clanTestView(ClanSetup, "1")
	got := clanTestBody(t, v)
	if strings.Contains(got, `name="clan_join"`) || !strings.Contains(got, `data-original-variable="clan_join17"`) {
		t.Fatal("compact displayed-only clan_join repaired")
	}
	v = clanTestView(ClanSetup, "4")
	if !strings.Contains(clanTestBody(t, v), `name="clan_join"`) {
		t.Fatal("modern clan_join omitted")
	}
	v = clanTestView(ClanConfig, "1")
	v.Text.ConfigChkAll = nil
	var b bytes.Buffer
	if renderClanBody(&b, v) == nil || b.Len() != 0 {
		t.Fatal("invented missing chkall binding")
	}
	v = clanTestView(ClanBuyPower, "1")
	v.Text.PurchaseToUserID = nil
	b.Reset()
	if renderClanBody(&b, v) == nil || b.Len() != 0 {
		t.Fatal("invented missing touserid binding")
	}
	v = clanTestView(ClanBuyPower, "2")
	got = clanTestBody(t, v)
	if !strings.Contains(got, `type="text" name="changePW" value=""`) || strings.Contains(got, `name="classid"`) || strings.Contains(got, `name="touserid"`) {
		t.Fatal("original purchase field/password shape changed")
	}
}

func TestClanElseWaitingAndUnknownStillRenderOriginalPurchaseForm(t *testing.T) {
	for _, info := range []string{"WAITING", "UNKNOWN", "PWERR", "NUM"} {
		v := clanTestView(ClanBuyMembers, "4")
		v.Info = info
		v.InfoConfirmed = true
		got := clanTestBody(t, v)
		if !strings.Contains(got, "<form") || strings.Contains(got, "请再过") {
			t.Fatal("else status/form branch changed")
		}
	}
	v := clanTestView(ClanBuyMembers, "1")
	v.Info = "WAITING"
	v.InfoConfirmed = true
	v.WaitingSeconds = "17"
	if !strings.Contains(clanTestBody(t, v), "请再过17秒") {
		t.Fatal("compact WAITING omitted")
	}
}

func TestClanIndexFiveOriginalRedirectClasses(t *testing.T) {
	for _, action := range []string{"webAdmin", "webAdmin00", "wapAdmin", "wapAdmin00", "other"} {
		r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/index.html?siteid=1000&classid=2&sid=&action="+action, nil)
		target := "http://fixture.test/clan/main.html?siteid=1000&classid=2&sid="
		if action == "webAdmin" || action == "webAdmin00" {
			target = "info.html?classid=2"
		}
		if action == "wapAdmin" || action == "wapAdmin00" {
			target = "http://fixture.test/clan/info.html?siteid=1000&classid=2&sid="
		}
		if err := clanIndexTarget(r, target); err != nil {
			t.Fatal(err)
		}
		if clanIndexTarget(r, strings.Replace(target, ".html", ".aspx", 1)) == nil {
			t.Fatal("legacy index redirect accepted")
		}
		if clanIndexTarget(r, "https://fixture.test/clan/main.html?siteid=1000&classid=2") == nil {
			t.Fatal("host/scheme/query omissions normalised")
		}
	}
}

type clanTestService struct {
	view      ClanPageView
	request   *http.Request
	input     ClanBodyInput
	converted bool
}

func (s *clanTestService) ResolveClanPage(_ context.Context, r *http.Request, k ClanPageKind) (ClanPageResult, error) {
	s.request = r
	return ClanPageResult{Status: 200, View: s.view}, nil
}
func (s *clanTestService) ConvertClanBody(_ context.Context, r *http.Request, in ClanBodyInput) (*HomepageContent, error) {
	s.request, s.input, s.converted = r, in, true
	return &HomepageContent{Template: `<p>{{index .Values "marker"}}</p>`, Values: map[string]string{"marker": "MOCK-TERMINAL-NATIVE-DOM"}}, nil
}

func TestClanSameActualRequestBodyAndAfterSlotsToConverter(t *testing.T) {
	v := clanTestView(ClanMain, "3")
	s := &clanTestService{view: v}
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/main.html?siteid=1000&classid=2", nil)
	var b bytes.Buffer
	if err := RenderClanPage(&b, r, s, v); err != nil {
		t.Fatal(err)
	}
	if !s.converted || s.request != r || s.input.Mode != ClanBodyWhole || s.input.AfterBody.Value == nil || strings.Contains(s.input.Body, "ERROR") || !strings.Contains(b.String(), "MOCK-TERMINAL-NATIVE-DOM") {
		t.Fatal("same-request terminal ownership changed")
	}
}

func TestClanStandaloneInfoNeverConvertsOrRendersGameChrome(t *testing.T) {
	v := clanTestView(ClanInfo, "3")
	s := &clanTestService{}
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/info.html", nil)
	var b bytes.Buffer
	if err := RenderClanPage(&b, r, s, v); err != nil {
		t.Fatal(err)
	}
	if s.converted || strings.Contains(b.String(), "gb2312") || strings.Contains(b.String(), "native-header") || !strings.Contains(b.String(), "本家族WEB后台管理即将升级，请等待。") {
		t.Fatal("info incorrectly became game/admin page")
	}
	v.Denied = &ClanTerminalPage{Title: "not-an-original-info-gate", Content: &HomepageContent{Template: "<p>denied</p>"}}
	b.Reset()
	if RenderClanPage(&b, r, s, v) == nil || b.Len() != 0 {
		t.Fatal("fabricated info denial was replaced with a successful notice")
	}
}

func TestClanIndexOriginalCollectionAndRawConcatenationBoundaries(t *testing.T) {
	for _, tc := range []struct{ query, target string }{
		{"SITEID=1&ClassID=2&SID=s&Action=wapAdmin", "http://example.test/clan/info.html?siteid=1&classid=2&sid=s"},
		{"siteid=1&SITEID=2&classid=3&CLASSID=4&sid=a&SID=b&action=wapAdmin", "http://example.test/clan/info.html?siteid=1,2&classid=3,4&sid=a,b"},
		{"action=webAdmin&ACTION=webAdmin&classid=2", "http://example.test/clan/main.html?siteid=&classid=2&sid="},
		{"action=WebAdmin&classid=2", "http://example.test/clan/main.html?siteid=&classid=2&sid="},
		{"action=wapAdmin%20&classid=2", "http://example.test/clan/main.html?siteid=&classid=2&sid="},
		{"action=wapAdmin&siteid=1%26extra%3D2&classid=%E6%B5%8B%E8%AF%95&sid=a%2Bb", "http://example.test/clan/info.html?siteid=1&extra=2&classid=测试&sid=a+b"},
		{"action=webAdmin&classid=1%26extra%3D2%2Bx", "info.html?classid=1&extra=2+x"},
		{"action=wapAdmin&siteid=&classid=&sid=", "http://example.test/clan/info.html?siteid=&classid=&sid="},
	} {
		r := httptest.NewRequest(http.MethodGet, "http://example.test/clan/index.html?"+tc.query, nil)
		if err := clanIndexTarget(r, tc.target); err != nil {
			t.Fatal("original raw target rejected", tc.query, err)
		}
	}
}

func TestClanInvalidBindingsFailBeforeAnyPublicOutput(t *testing.T) {
	v := clanTestView(ClanCreate, "2")
	v.Create.Form.URL = "/clan/addclan.aspx"
	s := &clanTestService{}
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/addclan.html", nil)
	var b bytes.Buffer
	if RenderClanPage(&b, r, s, v) == nil || b.Len() != 0 || s.converted {
		t.Fatal("legacy source binding reached terminal output")
	}
	v = clanTestView(ClanCreate, "2")
	v.Join = &ClanJoinPage{}
	if ValidateClanPageView(v) == nil {
		t.Fatal("foreign union data accepted")
	}
	if _, err := NewClanFrontend((*clanTestService)(nil)); err == nil {
		t.Fatal("typed-nil service accepted")
	}
	for _, target := range []string{"/wapreg.html", "/clan/addclan.html?action=changed"} {
		v = clanTestView(ClanCreate, "2")
		v.Create.Form.URL = target
		if ValidateClanPageView(v) == nil {
			t.Fatal("original fixed form target/precedence changed")
		}
	}
}

func TestClanRoutePlanOnlyKnownNativePagesAndAtomicConflicts(t *testing.T) {
	s := &clanTestService{}
	f, err := NewClanFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range f.nativeRoutes() {
		if strings.Contains(r.path, ".aspx") || strings.Contains(r.path, "*") {
			t.Fatal("legacy/wildcard route added")
		}
	}
	r := gin.New()
	r.GET("/clan/my.html", func(c *gin.Context) {})
	before := len(r.Routes())
	if f.RegisterNativeRoutes(r) == nil || len(r.Routes()) != before {
		t.Fatal("route conflict was not atomic")
	}
}

var _ ClanPageService = (*clanTestService)(nil)
var _ io.Writer = (*bytes.Buffer)(nil)
