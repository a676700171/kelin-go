package frontend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Authored only; NOTRUN. These are test fixtures, never a production service.
func nativeGamesDirectoryTestView() NativeGamesDirectoryView {
	v := NativeGamesDirectoryView{
		PageContext: PageContext{SiteID: "1000", ClassID: "882", SiteName: "test-site", Lang: "0",
			Navigation: &NativeAccountNavigation{State: NativeAccountGuest,
				LoginURL: LoginPath + "?siteid=1000", RegistrationURL: "/wapreg.html?siteid=1000"}},
		Outcome: NativeGamesDirectoryReady, SourceVersion: "2", ClassName: "\u6e38\u620f", ParentClassID: "0", UserID: "0", MoneyName: "\u91d1\u5e01",
		ClassConfirmed: true, IdentityConfirmed: true, MetricsConfirmed: true, ResourcesConfirmed: true, ManagerConfirmed: true,
		ReturnParent: NativeGamesDirectoryLink{URL: "/wapindex.html?siteid=1000&classid=0", Registered: true},
		ReturnHome:   NativeGamesDirectoryLink{URL: "/wapindex.html?siteid=1000&classid=0", Registered: true},
	}
	for i, d := range nativeGamesDirectoryDefinitions {
		row := NativeGamesDirectoryRow{Key: d.key, ImageURL: d.image,
			Primary: NativeGamesDirectoryLink{URL: d.path + "?siteid=1000&classid=882", Registered: true}}
		if d.key != "clan" {
			row.Count, row.Amount = fmt.Sprintf("00%d", i+1), fmt.Sprintf("00%d.050", i+1)
		}
		for j, path := range d.extraPaths {
			q := url.Values{"siteid": {"1000"}, "classid": {"882"}}
			if d.key == "touzi" {
				q.Set("touserid", "0")
			}
			if d.key == "war" && j == 1 {
				q.Set("id", "war")
				q.Set("type", "0")
				q.Set("sid", "")
			}
			row.Extra = append(row.Extra, NativeGamesDirectoryLink{URL: path + "?" + q.Encode(), Registered: true})
		}
		v.Rows = append(v.Rows, row)
	}
	return v
}

func nativeGamesDirectoryTestHTML(t *testing.T, v NativeGamesDirectoryView) string {
	t.Helper()
	var b bytes.Buffer
	if err := RenderNativeGamesDirectory(&b, v); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestNativeGamesDirectoryOriginalModules(t *testing.T) {
	v := nativeGamesDirectoryTestView()
	body := nativeGamesDirectoryTestHTML(t, v)
	keys := []string{"waBao", "happyTen", "stone", "touzi", "apple", "quankun", "chuiniu", "war", "lucky28", "shoot", "horse", "egg", "clan"}
	classes := []string{"line1", "line2", "line2", "line1", "line2", "line1", "line2", "line1", "line2", "line1", "line2", "line1", "line2"}
	images := []string{"/games/waBao/wabao.gif", "/games/happyTen/10.gif", "/games/stone/st.gif", "/games/touzi/sz.gif", "/games/apple/apple.gif", "/games/quankun/qkb.gif", "/games/chuiNiu/dh.gif", "/games/war/jt.gif", "/games/lucky28/luck28.gif", "/games/shoot/ball.gif", "/games/horse/2.gif", "/games/egg/egg.gif", "/NetImages/jz.gif"}
	labels := []string{"\u6316\u5b9d\u7adf\u731c", "\u5feb\u4e50\u5341\u5206", "\u75af\u72c2\u77f3\u5934", "\u6fc0\u60c5\u9ab0\u5b50", "\u82f9\u679c\u673a", "\u4e7e\u5764\u5b9d", "\u75af\u72c2\u5439\u725b", "\u63a0\u593a\u519b\u56e2", "\u5e78\u8fd028\uff01", "\u75af\u72c2\u5c04\u95e8", "\u8d5b\u9a6c\u573a", "\u7838\u91d1\u86cb", "\u5bb6\u65cf\u4e89\u9738"}
	last := -1
	for i, key := range keys {
		marker := fmt.Sprintf("<div class=\"%s\" data-game-key=\"%s\">", classes[i], key)
		position := strings.Index(body, marker)
		if position <= last || strings.Count(body, "data-game-key=\""+key+"\"") != 1 {
			t.Fatalf("module order/striping differs at %s", key)
		}
		end := strings.Index(body[position:], "</div>")
		row := body[position : position+end]
		if !strings.Contains(row, "src=\""+images[i]+"\" alt=\"PIC\"") || !strings.Contains(row, labels[i]) {
			t.Fatalf("original image or label differs at %s", key)
		}
		if i < 12 && (!strings.Contains(row, v.Rows[i].Count) || !strings.Contains(row, v.Rows[i].Amount+v.MoneyName)) {
			t.Fatalf("backend metric strings were changed at %s", key)
		}
		if i == 12 && (strings.Contains(row, "\u4eca\u65e5") || strings.Contains(row, v.MoneyName)) {
			t.Fatal("clan must not receive invented metrics")
		}
		last = position
	}
	if strings.Count(body, "data-game-key=") != 13 || strings.Contains(strings.ToLower(body), ".aspx") ||
		strings.Contains(body, "ballLottery") || strings.Contains(body, "nongchang") || strings.Contains(body, "\u5f00\u5fc3\u519c\u573a") || strings.Contains(body, "\u7403\u5f69\u7adf\u731c") {
		t.Fatal("legacy navigation or commented hidden modules were restored")
	}
	for _, label := range []string{"\u5386\u53f2\u5f00\u5956", "\u516c\u5f00\u53eb\u677f", "\u6fc0\u60c5\u7684\u5c81\u6708", "\u73a9\u6cd5", "\u89c4\u5219", "\u653e\u72e0\u8bdd", "\u5175\u6cd5", "\u7cbe\u82f1", "\u8fd4\u56de\u4e0a\u7ea7", "\u8fd4\u56de\u9996\u9875"} {
		if !strings.Contains(body, label) {
			t.Fatalf("original control disappeared: %s", label)
		}
	}
	for _, original := range []string{
		"\u4eca\u65e5\u4e0b\u6ce8\u603b\u6570:001\u6b21 <br/>", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u91cf:001.050\u91d1\u5e01<br/>",
		"\u4eca\u65e5\u4e0b\u6ce8\u603b\u6570:002\u6b21 <br/>", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u91cf:002.050\u91d1\u5e01<br/>",
		"\u4eca\u65e5\u75af\u72c2\u603b\u6570:003\u6b21 <br/>", "\u4eca\u65e5\u77f3\u5934\u603b\u91cf:003.050\u91d1\u5e01<br/>",
		"\u4eca\u65e5\u63b7\u9ab0\u603b\u6b21\u6570:004\u6b21 <br/>", "\u4eca\u65e5\u63b7\u9ab0\u603b\u91d1\u989d:004.050\u91d1\u5e01 <br/>",
		"\u4eca\u65e5\u6295\u6ce8\u603b\u6b21\u6570:005\u6b21 <br/>", "\u4eca\u65e5\u6295\u6ce8\u603b\u91d1\u989d:005.050\u91d1\u5e01  <br/>",
		"\u4eca\u65e5\u538b\u6ce8\u603b\u6b21\u6570:006 \u6b21 <br/>", "\u4eca\u65e5\u538b\u6ce8\u603b\u91d1\u989d:006.050\u91d1\u5e01  <br/>",
		"\u4eca\u65e5\u4f20\u64ad\u5927\u8bdd\u603b\u6570:007 \u6b21 <br/>", "\u4eca\u65e5\u4f20\u64ad\u5927\u8bdd\u91d1\u989d:007.050\u91d1\u5e01  <br/>",
		"\u4eca\u65e5\u5c06\u519b\u603b\u51fa\u5f81:008 \u6b21 <br/>", "\u4eca\u65e5\u5c06\u519b\u603b\u7f34\u83b7:008.050\u91d1\u5e01  <br/>",
		"\u4eca\u65e5\u6295\u6ce8\u603b\u6b21\u6570:009 \u6b21 <br/>", "\u4eca\u65e5\u6295\u6ce8\u603b\u91d1\u989d:009.050\u91d1\u5e01 <br/>",
		"\u4eca\u65e5\u75af\u72c2\u5c04\u95e8\u603b\u6b21\u6570:0010 \u6b21 <br/>", "\u4eca\u65e5\u75af\u72c2\u5c04\u95e8\u603b\u91d1\u989d:0010.050\u91d1\u5e01  <br/>",
		"\u4eca\u65e5\u6295\u6ce8\u603b\u6b21\u6570:0011 \u6b21 <br/>", "\u4eca\u65e5\u6295\u6ce8\u603b\u91d1\u989d:0011.050\u91d1\u5e01 <br/>",
		"\u4eca\u65e5\u73a9\u5bb6\u603b\u6b21\u6570:0012 \u6b21 <br/>", "\u4eca\u65e5\u7838\u91d1\u603b\u91d1\u989d:0012.050\u91d1\u5e01 <br/>",
	} {
		if !strings.Contains(body, original) {
			t.Fatalf("original measurement spelling or spacing changed: %s", original)
		}
	}
}

func TestNativeGamesDirectoryFragmentsAndManagerOrder(t *testing.T) {
	v := nativeGamesDirectoryTestView()
	v.UserID, v.SID = "42", "test-member"
	v.Navigation.State = NativeAccountMember
	v.Navigation.MyFileURL = MyFilePath + "?siteid=1000&sid=test-member"
	v.Navigation.LogoutURL = LogoutPath + "?siteid=1000&sid=test-member"
	v.Rows[3].Extra[0].URL = "/games/touzi/book_list.html?siteid=1000&classid=882&touserid=42"
	v.Rows[7].Extra[1].URL = "/games/rank/book_list.html?id=war&type=0&classid=882&siteid=1000&sid=test-member"
	v.ShowManagerTip = true
	v.LogoSourcePath, v.LogoURL = "UploadFiles/test.gif", "/UploadFiles/test.gif"
	v.Introduce = &HomepageContent{Template: "<div>original-intro</div>"}
	v.AdTop = &HomepageContent{Template: "<div>original-top-ad</div>"}
	v.AdDown = &HomepageContent{Template: "<div>original-down-ad</div>"}
	v.DownTip = &HomepageContent{Template: "<div>original-down-tip</div>"}
	v.OriginalError = &HomepageContent{Template: "<div>{{index .Values \"error\"}}</div>", Values: map[string]string{"error": "original-error<&>"}}
	body := nativeGamesDirectoryTestHTML(t, v)
	last := -1
	for _, marker := range []string{"alt=\"LOGO\"", "original-intro", "original-top-ad", "data-game-key=\"waBao\"", "data-game-key=\"clan\"", "original-down-ad", "class=\"btBox\"", "original-down-tip", "\u63d0\u793a:\u5728WEB/WAP", "original-error&lt;&amp;&gt;", "data-native-slot=\"footer\""} {
		position := strings.Index(body, marker)
		if position <= last {
			t.Fatalf("original optional fragment order changed: %s", marker)
		}
		last = position
	}
	if !strings.Contains(body, "touserid=42") || !strings.Contains(body, "sid=test-member") {
		t.Fatal("original contextual game controls disappeared")
	}
}

func TestNativeGamesDirectoryPendingControlsAndEscaping(t *testing.T) {
	v := nativeGamesDirectoryTestView()
	v.Rows[0].Primary = NativeGamesDirectoryLink{PendingReason: "dependency-unimplemented<&>"}
	v.ClassName, v.MoneyName = "title<&>", "currency<&>"
	v.Introduce = &HomepageContent{Template: "<div>{{index .Values \"text\"}}</div>", Values: map[string]string{"text": "intro<script>"}}
	body := nativeGamesDirectoryTestHTML(t, v)
	if strings.Contains(body, "href=\"/games/waBao/index.html") || !strings.Contains(body, "dependency-unimplemented&lt;&amp;&gt;") ||
		!strings.Contains(body, "title&lt;&amp;&gt;") || !strings.Contains(body, "currency&lt;&amp;&gt;") || !strings.Contains(body, "intro&lt;script&gt;") || strings.Contains(body, "<script>") {
		t.Fatal("pending control became active or dynamic text was not escaped")
	}
	if strings.Contains(body, "\u63d0\u793a:\u5728WEB/WAP") {
		t.Fatal("manager tip was inferred without permission")
	}
}

func TestNativeGamesDirectoryOriginalDisplayStringsAndGuestSID(t *testing.T) {
	v := nativeGamesDirectoryTestView()
	v.SID = "confirmed-guest-style"
	v.Rows[7].Extra[1].URL = "/games/rank/book_list.html?id=war&type=0&classid=882&siteid=1000&sid=confirmed-guest-style"
	v.Rows[0].Count, v.Rows[0].Amount = "", " -1,234.050 "
	v.Rows[1].Count, v.Rows[1].Amount = "-1", "1e2"
	v.Rows[2].Count, v.Rows[2].Amount = "count<&>", ""
	body := nativeGamesDirectoryTestHTML(t, v)
	for _, original := range []string{
		"\u4eca\u65e5\u4e0b\u6ce8\u603b\u6570:\u6b21 <br/>",
		"\u4eca\u65e5\u4e0b\u6ce8\u603b\u91cf: -1,234.050 \u91d1\u5e01<br/>",
		"\u4eca\u65e5\u4e0b\u6ce8\u603b\u6570:-1\u6b21 <br/>",
		"\u4eca\u65e5\u4e0b\u6ce8\u603b\u91cf:1e2\u91d1\u5e01<br/>",
		"\u4eca\u65e5\u75af\u72c2\u603b\u6570:count&lt;&amp;&gt;\u6b21 <br/>",
		"\u4eca\u65e5\u77f3\u5934\u603b\u91cf:\u91d1\u5e01<br/>",
		"sid=confirmed-guest-style",
	} {
		if !strings.Contains(body, original) {
			t.Fatalf("actual display string or guest-style SID was changed: %s", original)
		}
	}
	if strings.Contains(body, "data-account-link=\"myfile\"") || strings.Contains(body, "data-account-link=\"logout\"") {
		t.Fatal("SID text was treated as member authentication")
	}
	v.SID = ""
	v.UserID = "42"
	v.Navigation.State = NativeAccountMember
	v.Navigation.MyFileURL = MyFilePath + "?siteid=1000"
	v.Navigation.LogoutURL = LogoutPath + "?siteid=1000"
	v.Rows[3].Extra[0].URL = "/games/touzi/book_list.html?siteid=1000&classid=882&touserid=42"
	v.Rows[7].Extra[1].URL = "/games/rank/book_list.html?id=war&type=0&classid=882&siteid=1000&sid="
	body = nativeGamesDirectoryTestHTML(t, v)
	if !strings.Contains(body, "data-account-link=\"myfile\"") {
		t.Fatal("confirmed member navigation was inferred from nonempty SID instead of backend state")
	}
}

func TestNativeGamesDirectoryInvalidInputNoPartialOutput(t *testing.T) {
	cases := map[string]func(*NativeGamesDirectoryView){
		"version1":              func(v *NativeGamesDirectoryView) { v.SourceVersion = "1" },
		"missing-class":         func(v *NativeGamesDirectoryView) { v.ClassConfirmed = false },
		"missing-identity":      func(v *NativeGamesDirectoryView) { v.IdentityConfirmed = false },
		"missing-metrics":       func(v *NativeGamesDirectoryView) { v.MetricsConfirmed = false },
		"missing-resources":     func(v *NativeGamesDirectoryView) { v.ResourcesConfirmed = false },
		"missing-manager-check": func(v *NativeGamesDirectoryView) { v.ManagerConfirmed = false },
		"missing-userid":        func(v *NativeGamesDirectoryView) { v.UserID = "" },
		"invalid-sid":           func(v *NativeGamesDirectoryView) { v.SID = "bad\n" },
		"invalid-id":            func(v *NativeGamesDirectoryView) { v.ClassID = "0882" },
		"missing-money":         func(v *NativeGamesDirectoryView) { v.MoneyName = "" },
		"control-money":         func(v *NativeGamesDirectoryView) { v.MoneyName = "money\n" },
		"control-count":         func(v *NativeGamesDirectoryView) { v.Rows[0].Count = "1\n" },
		"invalid-utf8-amount":   func(v *NativeGamesDirectoryView) { v.Rows[0].Amount = string([]byte{0xff}) },
		"overlong-amount":       func(v *NativeGamesDirectoryView) { v.Rows[0].Amount = strings.Repeat("1", 4097) },
		"clan-metrics":          func(v *NativeGamesDirectoryView) { v.Rows[12].Count = "0" },
		"wrong-order":           func(v *NativeGamesDirectoryView) { v.Rows[0], v.Rows[1] = v.Rows[1], v.Rows[0] },
		"wrong-count":           func(v *NativeGamesDirectoryView) { v.Rows = v.Rows[:12] },
		"extra-control":         func(v *NativeGamesDirectoryView) { v.Rows[12].Extra = []NativeGamesDirectoryLink{{PendingReason: "x"}} },
		"wrong-image":           func(v *NativeGamesDirectoryView) { v.Rows[0].ImageURL = "/games/egg/egg.gif" },
		"image-query":           func(v *NativeGamesDirectoryView) { v.Rows[0].ImageURL += "?sid=private" },
		"image-traversal":       func(v *NativeGamesDirectoryView) { v.Rows[0].ImageURL = "/games/../games/waBao/wabao.gif" },
		"placeholder-logo": func(v *NativeGamesDirectoryView) {
			v.LogoSourcePath = "NetImages/no.gif"
			v.LogoURL = "/NetImages/no.gif"
		},
		"foreign-logo": func(v *NativeGamesDirectoryView) {
			v.LogoSourcePath = "UploadFiles/a.gif"
			v.LogoURL = "https://other/a.gif"
		},
		"unconfirmed-target": func(v *NativeGamesDirectoryView) { v.Rows[0].Primary.Registered = false },
		"mixed-pending":      func(v *NativeGamesDirectoryView) { v.Rows[0].Primary.PendingReason = "not-ready" },
		"empty-pending":      func(v *NativeGamesDirectoryView) { v.Rows[0].Primary = NativeGamesDirectoryLink{} },
		"pending-registered": func(v *NativeGamesDirectoryView) {
			v.Rows[0].Primary = NativeGamesDirectoryLink{Registered: true, PendingReason: "x"}
		},
		"aspx-target": func(v *NativeGamesDirectoryView) {
			v.Rows[0].Primary.URL = "/games/waBao/index.aspx?siteid=1000&classid=882"
		},
		"encoded-path": func(v *NativeGamesDirectoryView) {
			v.Rows[0].Primary.URL = "/games/waBao/%69ndex.html?siteid=1000&classid=882"
		},
		"external-target": func(v *NativeGamesDirectoryView) {
			v.Rows[0].Primary.URL = "https://other/games/waBao/index.html?siteid=1000&classid=882"
		},
		"wrong-game": func(v *NativeGamesDirectoryView) { v.Rows[0].Primary.URL = "/games/index.html?siteid=1000&classid=882" },
		"wrong-site": func(v *NativeGamesDirectoryView) {
			v.Rows[0].Primary.URL = "/games/waBao/index.html?siteid=999&classid=882"
		},
		"wrong-class": func(v *NativeGamesDirectoryView) {
			v.Rows[0].Primary.URL = "/games/waBao/index.html?siteid=1000&classid=1"
		},
		"duplicate-query": func(v *NativeGamesDirectoryView) { v.Rows[0].Primary.URL += "&siteid=1000" },
		"unknown-query":   func(v *NativeGamesDirectoryView) { v.Rows[0].Primary.URL += "&next=/hidden.aspx" },
		"primary-sid":     func(v *NativeGamesDirectoryView) { v.Rows[0].Primary.URL += "&sid=" },
		"fragment":        func(v *NativeGamesDirectoryView) { v.Rows[0].Primary.URL += "#secret" },
		"wrong-touserid": func(v *NativeGamesDirectoryView) {
			v.Rows[3].Extra[0].URL = "/games/touzi/book_list.html?siteid=1000&classid=882&touserid=42"
		},
		"wrong-elite-sid": func(v *NativeGamesDirectoryView) {
			v.Rows[7].Extra[1].URL = "/games/rank/book_list.html?id=war&type=0&classid=882&siteid=1000&sid=private"
		},
		"missing-elite-sid": func(v *NativeGamesDirectoryView) {
			v.Rows[7].Extra[1].URL = "/games/rank/book_list.html?id=war&type=0&classid=882&siteid=1000"
		},
		"wrong-elite-id": func(v *NativeGamesDirectoryView) {
			v.Rows[7].Extra[1].URL = "/games/rank/book_list.html?id=egg&type=0&classid=882&siteid=1000&sid="
		},
		"wrong-elite-type": func(v *NativeGamesDirectoryView) {
			v.Rows[7].Extra[1].URL = "/games/rank/book_list.html?id=war&type=1&classid=882&siteid=1000&sid="
		},
		"wrong-parent": func(v *NativeGamesDirectoryView) { v.ReturnParent.URL = "/wapindex.html?siteid=1000&classid=882" },
		"home-sid":     func(v *NativeGamesDirectoryView) { v.ReturnHome.URL += "&sid=" },
		"unmigrated-fragment": func(v *NativeGamesDirectoryView) {
			v.Introduce = &HomepageContent{Template: "<a href=\"/old.aspx\">old</a>"}
		},
		"metadata-fragment": func(v *NativeGamesDirectoryView) { v.AdDown = &HomepageContent{Template: "<meta charset=\"utf-8\">"} },
		"missing-fragment-value": func(v *NativeGamesDirectoryView) {
			v.OriginalError = &HomepageContent{Template: "{{index .Values \"required\"}}"}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			v := nativeGamesDirectoryTestView()
			mutate(&v)
			var b bytes.Buffer
			if err := RenderNativeGamesDirectory(&b, v); err == nil || b.Len() != 0 {
				t.Fatalf("invalid input accepted or partial body emitted: %v, %d bytes", err, b.Len())
			}
		})
	}
}

func TestNativeGamesDirectoryNonReady(t *testing.T) {
	for _, outcome := range []NativeGamesDirectoryOutcome{NativeGamesDirectoryDenied, NativeGamesDirectoryPending} {
		v := NativeGamesDirectoryView{PageContext: PageContext{SiteID: "1000", Lang: "0"}, Outcome: outcome, Message: "actual-backend-outcome<&>",
			OriginalError: &HomepageContent{Template: "<div>original-error</div>"}}
		body := nativeGamesDirectoryTestHTML(t, v)
		if strings.Contains(body, "data-game-key=") || !strings.Contains(body, "actual-backend-outcome&lt;&amp;&gt;") || !strings.Contains(body, "original-error") {
			t.Fatal("non-ready page implies a ready directory")
		}
		v.Rows = nativeGamesDirectoryTestView().Rows
		if err := ValidateNativeGamesDirectoryView(v); err == nil {
			t.Fatal("non-ready page accepted ready payload")
		}
	}
}

type nativeGamesDirectoryTestService struct {
	result  NativeGamesDirectoryResult
	err     error
	calls   int
	request *http.Request
}

func (s *nativeGamesDirectoryTestService) LoadNativeGamesDirectoryPage(_ context.Context, request *http.Request) (NativeGamesDirectoryResult, error) {
	s.calls++
	s.request = request
	return s.result, s.err
}

func TestNativeGamesDirectoryGETOnlyAndDuplicatePreflight(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var typedNil *nativeGamesDirectoryTestService
	if _, err := NewNativeGamesDirectoryFrontend(typedNil); err == nil {
		t.Fatal("typed nil service accepted")
	}
	s := &nativeGamesDirectoryTestService{result: NativeGamesDirectoryResult{View: nativeGamesDirectoryTestView(), Status: http.StatusOK}}
	f, err := NewNativeGamesDirectoryFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil engine accepted")
	}
	r := gin.New()
	r.GET(StylesheetPath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	if err := f.RegisterNativeRoutes(r); err != nil || len(r.Routes()) != 2 {
		t.Fatalf("page registrar duplicated common assets: %v", err)
	}
	before := len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != before {
		t.Fatal("duplicate registration changed the engine")
	}
	request := httptest.NewRequest(http.MethodGet, NativeGamesDirectoryPath+"?siteid=1000&classid=882", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, request)
	if w.Code != http.StatusOK || s.calls != 1 || s.request != request || !strings.Contains(w.Body.String(), "data-game-key=\"clan\"") {
		t.Fatal("handler failed to use only the real admission result")
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, NativeGamesDirectoryPath, nil))
	if w.Code != http.StatusNotFound || s.calls != 1 {
		t.Fatal("POST exposed a game mutation route")
	}
}

func TestNativeGamesDirectoryFailuresNeverEmitSuccessCookies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name   string
		result NativeGamesDirectoryResult
		err    error
	}{
		{"service-error", NativeGamesDirectoryResult{View: nativeGamesDirectoryTestView(), Status: 200, SetCookies: []string{"ok=yes; Path=/"}}, errors.New("dependency missing")},
		{"redirect-status", NativeGamesDirectoryResult{View: nativeGamesDirectoryTestView(), Status: 302, SetCookies: []string{"ok=yes; Path=/"}}, nil},
		{"mismatched-status", NativeGamesDirectoryResult{View: nativeGamesDirectoryTestView(), Status: 403, SetCookies: []string{"ok=yes; Path=/"}}, nil},
		{"bad-cookie", NativeGamesDirectoryResult{View: nativeGamesDirectoryTestView(), Status: 200, SetCookies: []string{"ok=yes\r\nInjected: yes"}}, nil},
		{"bad-view", NativeGamesDirectoryResult{View: NativeGamesDirectoryView{PageContext: PageContext{SiteID: "1000"}, Outcome: NativeGamesDirectoryReady}, Status: 200, SetCookies: []string{"ok=yes; Path=/"}}, nil},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			s := &nativeGamesDirectoryTestService{result: test.result, err: test.err}
			f, err := NewNativeGamesDirectoryFrontend(s)
			if err != nil {
				t.Fatal(err)
			}
			r := gin.New()
			if err := f.RegisterNativeRoutes(r); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, NativeGamesDirectoryPath, nil))
			if w.Code != http.StatusServiceUnavailable || len(w.Header().Values("Set-Cookie")) != 0 || strings.Contains(w.Body.String(), "data-game-key=") || w.Header().Get("Location") != "" {
				t.Fatal("failed preflight exposed body, cookie or redirect")
			}
		})
	}
}
