package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

// This is a navigation-only fixture, not a constructed identity service or DB proof.
func nativeSettingsIdentityUnitModule(s *NativeAdminSite, engine *gin.Engine) *NativeIdentityDefinitionsModule {
	return &NativeIdentityDefinitionsModule{engine: engine,
		definitions: &frontend.IdentityDefinitionsFrontend{}, groupView: &frontend.GroupViewPermissionFrontend{},
		options: NativeIdentityDefinitionsModuleOptions{
			Definitions: NativeIdentityDefinitionsService{Sessions: s.dependencies.Sessions},
			GroupView:   NativeGroupViewPermissionService{Sessions: s.dependencies.Sessions},
		}}
}

func nativeSettingsIdentityUnitRoutes(engine *gin.Engine, get, post bool) {
	if get {
		engine.GET(frontend.IdentityDefinitionsPath, func(*gin.Context) {})
	}
	if post {
		engine.POST(frontend.IdentityDefinitionsPath, func(*gin.Context) {})
	}
}

func nativeSettingsIdentityTestAnchor(t *testing.T, body string) *url.URL {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var target *url.URL
	count := 0
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		key, href := "", ""
		for _, attribute := range node.Attr {
			if attribute.Key == "data-settings-key" {
				key = attribute.Val
			}
			if attribute.Key == "href" {
				href = attribute.Val
			}
		}
		if key == "identities" && node.Type == html.ElementNode && node.Data == "a" {
			count++
			target, err = url.Parse(href)
			if err != nil {
				t.Fatal(err)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	if count > 1 {
		t.Fatal("identity menu was duplicated", count)
	}
	return target
}

func TestNativeAdminSettingsIdentitiesCapabilityRequiresSameRegisteredOwner(t *testing.T) {
	for _, scenario := range []string{"ready", "absent", "unregistered", "other engine", "other session", "other group session", "missing GET", "missing POST", "missing definition frontend", "missing group frontend", "bad site"} {
		t.Run(scenario, func(t *testing.T) {
			sessions, err := NewDefaultASPNETSessionStore()
			if err != nil {
				t.Fatal(err)
			}
			engine := gin.New()
			s := &NativeAdminSite{registeredEngine: engine, dependencies: NativeAdminSiteDependencies{Sessions: sessions}}
			module := nativeSettingsIdentityUnitModule(s, engine)
			s.dependencies.IdentityDefinitions = module
			nativeSettingsIdentityUnitRoutes(engine, scenario != "missing GET", scenario != "missing POST")
			siteID := int64(7)
			switch scenario {
			case "absent":
				s.dependencies.IdentityDefinitions = nil
			case "unregistered":
				module.engine = nil
			case "other engine":
				module.engine = gin.New()
			case "other session", "other group session":
				other, err := NewDefaultASPNETSessionStore()
				if err != nil {
					t.Fatal(err)
				}
				if scenario == "other session" {
					module.options.Definitions.Sessions = other
				} else {
					module.options.GroupView.Sessions = other
				}
			case "missing definition frontend":
				module.definitions = nil
			case "missing group frontend":
				module.groupView = nil
			case "bad site":
				siteID = 0
			}
			capability, ready := s.nativeAdminSettingsDesktopIdentityCapability(siteID, "actual+sid&value")
			if ready != (scenario == "ready") || !ready && (capability.Registered || capability.URL != "" || capability.IdentityOwner != nil) {
				t.Fatal("unqualified owner exposed an identity capability", scenario, ready)
			}
			if ready {
				u, err := url.Parse(capability.URL)
				if err != nil || u.Path != frontend.IdentityDefinitionsPath || len(u.Query()) != 4 || u.Query().Get("sid") != "actual+sid&value" || u.Query().Get("siteid") != "7" || u.Query().Get("classid") != "0" || u.Query().Get("systype") != "card" {
					t.Fatal("original desktop identity scope changed", capability.URL, err)
				}
			}
		})
	}
	var absent *NativeAdminSite
	if _, ready := absent.nativeAdminSettingsDesktopIdentityCapability(7, "sid"); ready {
		t.Fatal("nil site exposed capability")
	}
}

func TestNativeAdminSettingsIdentitiesDesktopUsesCompletedLoginSID(t *testing.T) {
	s, router, _, defaults, session := nativeAdminSiteTestFixture(t)
	nativeSettingsIdentityUnitRoutes(router, true, true)
	s.dependencies.IdentityDefinitions = nativeSettingsIdentityUnitModule(s, router)
	nativeAdminSiteTestLogin(t, router, session)
	actualSID, _ := session.GetString("Cache:SID")
	response, err := s.settingsTree(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, "/admin/sitebasetree.html?siteid=999&sid=untrusted", session.ID(), nil))
	if err != nil || response.Status != http.StatusOK || actualSID == "" {
		t.Fatal("ordinary authenticated settings did not render", response.Status, err)
	}
	target := nativeSettingsIdentityTestAnchor(t, string(response.Body))
	if target == nil || target.Path != frontend.IdentityDefinitionsPath || target.Query().Get("siteid") != "7" || target.Query().Get("sid") != actualSID || len(target.Query()) != 4 || strings.Contains(string(response.Body), "untrusted") || len(defaults.trace) != 0 {
		t.Fatal("desktop menu did not use the completed login's actual scope")
	}
	if strings.Count(string(response.Body), "data-settings-key=") != 27 {
		t.Fatal("identity wiring changed the original desktop inventory")
	}
}

func TestNativeAdminSettingsIdentitiesDesktopKeepsFreshRoleGate(t *testing.T) {
	for _, scenario := range []string{"anonymous", "POST", "forum role"} {
		t.Run(scenario, func(t *testing.T) {
			s, router, accounts, _, session := nativeAdminSiteTestFixture(t)
			nativeSettingsIdentityUnitRoutes(router, true, true)
			s.dependencies.IdentityDefinitions = nativeSettingsIdentityUnitModule(s, router)
			method, status := http.MethodGet, http.StatusFound
			if scenario == "POST" {
				method, status = http.MethodPost, http.StatusMethodNotAllowed
			}
			if scenario == "forum role" {
				accounts.account.Profile.ManagerLevel = "04"
				accounts.expectedSIDRole = "04"
				nativeAdminSiteTestLogin(t, router, session)
				status = http.StatusForbidden
			}
			response, err := s.settingsTree(context.Background(), nativeAdminSiteTestRequest(method, "/admin/sitebasetree.html", session.ID(), nil))
			if err != nil || response.Status != status || nativeSettingsIdentityTestAnchor(t, string(response.Body)) != nil {
				t.Fatal("identity menu bypassed existing identity/method/role gate", response.Status, status, err)
			}
		})
	}
}

func TestNativeAdminSettingsIdentitiesMobileUsesOriginalNoSIDQuery(t *testing.T) {
	owner, engine, mock := nativeMobileSettingsOwnerFixture(t)
	owner.admin.dependencies.Sessions = owner.provider.Class.Sessions
	nativeSettingsIdentityUnitRoutes(engine, true, true)
	owner.admin.dependencies.IdentityDefinitions = nativeSettingsIdentityUnitModule(owner.admin, engine)
	if err := owner.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	page := nativeAdminWAPGateTestPage()
	page.layout = nil
	page.envelope.Site = &auth.SiteInfo{SiteID: 1000}
	response, err := owner.mobileSettingsResponse(context.Background(), &NativeAdminWAPClassPageResult{Status: http.StatusOK, resolved: &page})
	if err != nil || response.Status != http.StatusOK {
		t.Fatal("ordinary mobile settings did not render", response.Status, err)
	}
	target := nativeSettingsIdentityTestAnchor(t, string(response.Body))
	if target == nil || target.Path != frontend.IdentityDefinitionsPath || len(target.Query()) != 2 || target.Query().Get("siteid") != "1000" || target.Query().Get("systype") != "card" || target.Query().Has("sid") || target.Query().Has("classid") {
		t.Fatal("mobile original identity line acquired SID/classid or lost site/systype")
	}
	owner.admin.dependencies.IdentityDefinitions.engine = gin.New()
	response, err = owner.mobileSettingsResponse(context.Background(), &NativeAdminWAPClassPageResult{Status: http.StatusOK, resolved: &page})
	if err != nil || nativeSettingsIdentityTestAnchor(t, string(response.Body)) != nil {
		t.Fatal("mobile identity link accepted another engine", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("navigation projection reached SQL", err)
	}
}
