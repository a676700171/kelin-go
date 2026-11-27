package frontend

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestNativeHeaderInteractionKeepsVerifiedSearchScopeAndTarget(t *testing.T) {
	for _, submit := range []string{SearchPath, BookListPath} {
		view := fixtureLoginView()
		view.Presentation = LoginGeneral
		view.Header = fixtureNativeHeader()
		view.Header.Search = &NativeHeaderSearch{SubmitURL: submit}
		view.Header.GuestAccountLabels = &NativeHeaderGuestAccountLabels{Login: "Original login", Registration: "Original register"}
		view.Header.ThirdParty = []NativeHeaderThirdParty{{Provider: "qq", Label: "Original QQ", PendingReason: "Not migrated"}, {Provider: "weixin", Label: "Original WX", PendingReason: "Not migrated"}}
		view.Navigation = &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: "/waplogin.html?siteid=1000", RegistrationPendingReason: "Not migrated"}
		var out bytes.Buffer
		if err := RenderLogin(&out, view); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		for _, value := range []string{`action="` + submit + `" method="get"`, `name="siteid" value="` + view.SiteID + `"`, `name="classid" value="` + view.ClassID + `"`, `name="action" value="search"`, `name="type" value="title"`, `name="key"`, `data-header-mask`, `data-header-search-close`, `<span data-account-link="register" aria-disabled="true"`, `Original login`, `Original register`, `Original QQ`, `Original WX`, HeaderInteractionScriptPath + "?v=" + HeaderInteractionScriptVersion} {
			if !strings.Contains(body, value) {
				t.Fatalf("header lost %s", value)
			}
		}
		if strings.Count(body, `id="kl-header-panel"`) != 1 || strings.Count(body, HeaderInteractionScriptPath) != 1 || strings.Count(body, `class="kl-native-search"`) != 1 || strings.Contains(body, "javascript:") || strings.Contains(body, ".aspx") {
			t.Fatal("header duplicated protected content or restored legacy execution")
		}
	}
}

func TestNativeHeaderInteractionCloneAndDeniedFallback(t *testing.T) {
	page := fixtureLoginView().PageContext
	page.Header = fixtureNativeHeader()
	page.Header.Search = &NativeHeaderSearch{SubmitURL: SearchPath}
	page.Header.GuestAccountLabels = &NativeHeaderGuestAccountLabels{Login: "Login", Registration: "Register"}
	page.Header.ThirdParty = []NativeHeaderThirdParty{{Provider: "qq", Label: "QQ", PendingReason: "Pending"}}
	cloned := ClonePageContext(page)
	layout, err := newPageLayout(page, "Title")
	if err != nil {
		t.Fatal(err)
	}
	page.Header.Search.SubmitURL = BookListPath
	page.Header.GuestAccountLabels.Login = "changed"
	page.Header.ThirdParty[0].Label = "changed"
	for _, header := range []*NativeHeaderPresentation{cloned.Header, layout.Header} {
		if header.Search.SubmitURL != SearchPath || header.GuestAccountLabels.Login != "Login" || header.ThirdParty[0].Label != "QQ" {
			t.Fatal("producer storage escaped clone boundary")
		}
	}
	cloned.ClassID = ""
	if newNativeHeaderSearchForm(cloned) != nil {
		t.Fatal("denied scope synthesized a class search form")
	}
	cloned.Header = nil
	if newNativeHeaderSearchForm(cloned) != nil {
		t.Fatal("nil selected header synthesized a form")
	}
	cloned.SID = "confirmed-private"
	fallback, err := newPageLayout(cloned, "Denied")
	if err != nil {
		t.Fatal(err)
	}
	if fallback.SearchURL != pageURL(SearchPath, cloned, true) {
		t.Fatal("existing search fallback navigation was rewritten")
	}
}

func TestNativeHeaderInteractionPreservesConfiguredGlobalSearchScope(t *testing.T) {
	view := fixtureLoginView()
	view.ClassID = "12"
	view.Presentation = LoginGeneral
	view.Header = fixtureNativeHeader()
	view.Header.Search = &NativeHeaderSearch{SubmitURL: SearchPath, ClassID: "0"}
	layout, err := newPageLayout(view.PageContext, "Search")
	if err != nil || layout.HeaderSearchForm == nil || layout.HeaderSearchForm.ClassID != "0" || layout.HeaderClassID != "12" || layout.SearchURL != pageURL(SearchPath, view.PageContext, true) {
		t.Fatal("configured global search scope replaced navigation or was narrowed")
	}
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `data-header-search-form data-classid="0"`) || !strings.Contains(body.String(), `name="classid" value="0"`) {
		t.Fatal("configured search scope was lost from the real form")
	}
	for _, classID := range []string{"-1", "00", " 0", "1.0", "9223372036854775808"} {
		view.Header.Search.ClassID = classID
		body.Reset()
		if err := RenderLogin(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("invalid configured search scope rendered a partial document")
		}
	}
}

func TestNativeHeaderInteractionRejectsPrivateRecursivePublicTargets(t *testing.T) {
	for _, value := range []string{"/index.html?sid=", "/index.html?SiD=private", "/index.html?token=x", "/index.html?sessionid=x", "/index.html?siteid=1000&SITEID=1000", "/index.html?backurl=%2Fmyfile.html%3Fsid%3Dprivate", "/index.html?return=%2Findex.html%3Fsiteid%3D999", "/index.html?x=%ZZ"} {
		if validatePublicHeaderURL(value, "1000", 0) == nil {
			t.Fatalf("accepted private/cross-site target %s", value)
		}
	}
	for _, value := range []string{"/utility/ip.html", "/wapindex.html?siteid=1000", "/waplogin.html?siteid=1000&backurl=%2Fwapindex.html%3Fsiteid%3D1000"} {
		if err := validatePublicHeaderURL(value, "1000", 0); err != nil {
			t.Fatal(err)
		}
	}
	header := fixtureNativeHeader()
	header.Search = &NativeHeaderSearch{SubmitURL: SearchPath + "?classid=876"}
	if ValidateNativeHeaderPresentation(header) == nil {
		t.Fatal("search query duplicated typed scope")
	}
}

func TestNativeHeaderInteractionSharedAssetAtomicRegistration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := registerNativeRoutes(r, nil); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, HeaderInteractionScriptPath+"?v=test", nil))
	want, err := headerInteractionAssets.ReadFile("assets/header-interaction.js")
	if err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), want) || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("trusted script asset was not served exactly")
	}
	conflict := gin.New()
	conflict.GET(HeaderInteractionScriptPath, func(*gin.Context) {})
	if err := registerNativeRoutes(conflict, nil); err == nil || len(conflict.Routes()) != 1 {
		t.Fatal("header asset conflict caused a partial batch")
	}
}

func TestNativeHeaderInteractionCompactControlsDoNotShrinkMaskOrIcons(t *testing.T) {
	data, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	for _, rule := range []string{
		`html[data-kelin-unified="1"] .kl-native-header--interactive .kl-native-header__mask { width: auto !important; height: auto !important; padding: 0 !important; margin: 0 !important; border-radius: 0 !important; }`,
		`html[data-kelin-unified="1"] .kl-native-header--interactive .kl-native-header__search-form button { width: 30px !important; padding: 0 !important; margin: 0 !important; border-radius: 0 !important; }`,
		`html[data-kelin-unified="1"] .kl-native-header--interactive .kl-native-header__search-form input[type="text"] { margin: 0 !important; }`,
	} {
		if !strings.Contains(css, rule) {
			t.Fatal("header control lost its compact CSS isolation")
		}
	}
}

func TestNativeHeaderInteractionPreservesOriginalAsideSkinAndGeometry(t *testing.T) {
	view := fixtureLoginView()
	view.Presentation = LoginGeneral
	view.Header = fixtureNativeHeader()
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `class="aside kl-native-header__panel"`) {
		t.Fatal("selected original aside skin has no matching element")
	}
	css, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{`bottom: -200px`, `padding-bottom: 200px`, `width: calc(var(--kl-header-panel-width) + 2px)`} {
		if !strings.Contains(string(css), marker) {
			t.Fatal("original aside content/border geometry was lost")
		}
	}
	if strings.Contains(string(css), `background: #e8ebef`) {
		t.Fatal("native override erased the original selected-skin background image")
	}
}
