package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

func nativeAccountLicenseFixture(t *testing.T) (*nativeAccountLicenseGeneratorRegistrar, string) {
	t.Helper()
	root := t.TempDir()
	held, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	now := func() time.Time { return time.Date(2026, 11, 19, 1, 2, 3, 0, time.UTC) }
	sessions, err := httpapp.NewASPNETSessionStore(20*time.Minute, now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	routes, err := nativeAccountLicenseGeneratorRoutes(&NativeAccountStoragePaths{SiteRoot: root}, held, sessions, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	return routes, root
}

func TestNativeAccountLicenseFactoryCannotInventRootOrDependencies(t *testing.T) {
	if routes, err := nativeAccountLicenseGeneratorRoutes(nil, nil, nil, nil, nil); err != nil || routes != nil {
		t.Fatal("absent mapped root advertised a route", routes, err)
	}
	if _, err := nativeAccountLicenseGeneratorRoutes(&NativeAccountStoragePaths{SiteRoot: t.TempDir()}, nil, nil, time.Now, nil); err == nil {
		t.Fatal("unheld root/session admitted")
	}
	if err := (*nativeAccountLicenseGeneratorRegistrar)(nil).RegisterNativeRoutes(gin.New()); err == nil {
		t.Fatal("nil registrar admitted")
	}
}

func TestNativeAccountLicenseRealRegistrationAndStandaloneGET(t *testing.T) {
	routes, _ := nativeAccountLicenseFixture(t)
	targets := nativeAccountLicenseHomepageTargets{License: routes}
	if _, err := targets.ResolveNativeHomepageModuleTarget(context.Background(), "sms.aspx", frontend.PageContext{}); err == nil {
		t.Fatal("unregistered route advertised")
	}
	router := gin.New()
	if err := routes.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	if err := routes.RegisterNativeRoutes(router); err == nil {
		t.Fatal("duplicate registrar admitted")
	}
	for _, path := range []string{"sms.aspx", "/sms.html?siteid=1000&sid=inert", "/SMS.aspx"} {
		u, _ := url.Parse(path)
		u.Path = frontend.LicenseGeneratorPath
		if got, err := targets.ResolveNativeHomepageModuleTarget(context.Background(), path, frontend.PageContext{}); err != nil || got != u.String() {
			t.Fatal("actual standalone target changed", path, got, err)
		}
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/sms.html?txtDomain=ignored", nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, `name="txtDomain"`) || !strings.Contains(body, `name="txtAuthPassword"`) || !strings.Contains(body, `name="btnGenerate"`) || strings.Contains(body, `value="ignored"`) || response.Header().Get("Set-Cookie") != "" {
		t.Fatal("real standalone GET/form/query/session changed", response.Code, body)
	}
	for _, path := range []string{frontend.LicenseGeneratorStylesheetPath, frontend.LicenseGeneratorScriptPath} {
		response = httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || response.Body.Len() == 0 {
			t.Fatal("original page asset not actually registered", path, response.Code)
		}
	}
}

func TestNativeAccountLicenseMissingMaterialKeepsControlsAndNoJournalMutation(t *testing.T) {
	routes, root := nativeAccountLicenseFixture(t)
	router := gin.New()
	if err := routes.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"btnGenerate": {"generate"}, "txtDomain": {" original.test "}, "txtMachineCode": {" MACHINE "}, "ddlVersion": {"3"}, "txtLicenseId": {""}, "txtAuthPassword": {"NOT-A-REAL-SIGNING-PASSWORD"}, "hfGeneratedLicense": {"untrusted-code"}}
	post := func(values url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/sms.html", strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, r)
		return response
	}
	response := post(form)
	body := response.Body.String()
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(body, `class="result error"`) || strings.Contains(body, `class="result success"`) || strings.Contains(body, "NOT-A-REAL-SIGNING-PASSWORD") || !strings.Contains(body, `value=" original.test "`) {
		t.Fatal("missing material concealed the form or invented generation", response.Code, body)
	}
	for _, name := range []string{"txtDomain", "txtMachineCode", "ddlVersion", "txtLicenseId", "txtAuthPassword", "btnGenerate", "hfGeneratedLicense"} {
		if !strings.Contains(body, `name="`+name+`"`) {
			t.Fatal("original control hidden on dependency failure", name)
		}
	}
	form.Set("txtDomain", "")
	response = post(form)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `class="result warning"`) {
		t.Fatal("original validation did not precede material admission", response.Code, response.Body.String())
	}
	for _, name := range []string{"log.txt", "count.txt"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatal("missing material or validation mutated journal", name, err)
		}
	}
}

type nativeAccountLicenseUpstream struct{ calls int }

func (s *nativeAccountLicenseUpstream) ResolveNativeHomepageModuleTarget(context.Context, string, frontend.PageContext) (string, error) {
	s.calls++
	return "/prior.html", nil
}

func TestNativeAccountLicenseCapabilityCannotMapOtherOrExternalTargets(t *testing.T) {
	upstream := &nativeAccountLicenseUpstream{}
	targets := nativeAccountLicenseHomepageTargets{Upstream: upstream}
	for _, path := range []string{"https://example.test/sms.aspx", "//example.test/sms.html", "/%73ms.aspx", "/sms.html#fragment", "/other.html"} {
		if nativeAccountLicenseModulePath(path) {
			t.Fatal("foreign or encoded target captured", path)
		}
		if got, err := targets.ResolveNativeHomepageModuleTarget(context.Background(), path, frontend.PageContext{}); err != nil || got != "/prior.html" {
			t.Fatal("existing capability chain replaced", path, got, err)
		}
	}
	if upstream.calls != 5 {
		t.Fatal("upstream chain skipped", upstream.calls)
	}
	if _, err := targets.ResolveNativeHomepageModuleTarget(nil, "/sms.html", frontend.PageContext{}); err == nil {
		t.Fatal("nil context advertised a capability")
	}
}

func TestNativeAccountAuthorizationHomepageKeepsRawQueryInertWithoutInventingSID(t *testing.T) {
	routes, root := nativeAccountLicenseFixture(t)
	router := gin.New()
	if err := routes.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	targets := nativeAccountLicenseHomepageTargets{License: routes}
	raw := "/SMS.aspx?siteid=1000&classid=910&sid=&txtDomain=ignored&mode=Original%20Value"
	want := "/sms.html?siteid=1000&classid=910&sid=&txtDomain=ignored&mode=Original%20Value"
	got, err := targets.ResolveNativeHomepageModuleTarget(context.Background(), raw, frontend.PageContext{SiteID: "1000", SID: "current-style"})
	if err != nil || got != want {
		t.Fatal("only the original endpoint path may change", got, err)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, got, nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || response.Header().Get("Set-Cookie") != "" || strings.Contains(body, `value="ignored"`) || strings.Contains(body, `class="result success"`) || !strings.Contains(body, `name="txtAuthPassword"`) {
		t.Fatal("original anonymous GET acquired form data, SID or generated state", response.Code, body)
	}
	for _, name := range []string{"log.txt", "count.txt"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatal("menu resolution or GET issued a license", name, err)
		}
	}
}
