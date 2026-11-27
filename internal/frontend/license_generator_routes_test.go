package frontend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type licenseGeneratorTestService struct {
	result  LicenseGeneratorResult
	err     error
	calls   int
	request *http.Request
}

func (s *licenseGeneratorTestService) LoadLicenseGeneratorPage(_ context.Context, request *http.Request) (LicenseGeneratorResult, error) {
	s.calls++
	s.request = request
	return s.result, s.err
}

func TestLicenseGeneratorNativeGETPOSTDelegateAndStandaloneAssets(t *testing.T) {
	service := &licenseGeneratorTestService{result: LicenseGeneratorResult{Status: 200, View: fixtureLicenseGeneratorView()}}
	frontend, err := NewLicenseGeneratorFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	engine.GET(StylesheetPath, func(c *gin.Context) { c.Status(204) })
	if err := frontend.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		request := httptest.NewRequest(method, LicenseGeneratorPath, strings.NewReader("txtAuthPassword=MOCK_POST_ONLY"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		if response.Code != 200 || service.request != request || strings.Contains(response.Body.String(), "MOCK_POST_ONLY") ||
			response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("GET/POST was not delegated unchanged or a submitted password leaked")
		}
	}
	if service.calls != 2 {
		t.Fatal("license page duplicated a provider call")
	}
	for _, asset := range []struct{ path, mime string }{
		{LicenseGeneratorStylesheetPath, "text/css; charset=utf-8"},
		{LicenseGeneratorScriptPath, "application/javascript; charset=utf-8"},
	} {
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, asset.path, nil))
		if response.Code != 200 || response.Header().Get("Content-Type") != asset.mime || response.Body.Len() == 0 {
			t.Fatal("standalone original asset was not served")
		}
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/sms.aspx", nil))
	if response.Code != 404 || service.calls != 2 {
		t.Fatal("legacy ASPX route was registered or invoked")
	}
}

func TestLicenseGeneratorEntireBatchCollisionAndTypedNilAreRejected(t *testing.T) {
	var missing *licenseGeneratorTestService
	if _, err := NewLicenseGeneratorFrontend(missing); err == nil {
		t.Fatal("typed nil license service was accepted")
	}
	for _, collision := range []struct{ method, path string }{
		{http.MethodGet, LicenseGeneratorPath}, {http.MethodPost, LicenseGeneratorPath},
		{http.MethodGet, LicenseGeneratorStylesheetPath}, {http.MethodGet, LicenseGeneratorScriptPath},
	} {
		engine := gin.New()
		engine.Handle(collision.method, collision.path, func(c *gin.Context) { c.Status(204) })
		frontend, err := NewLicenseGeneratorFrontend(&licenseGeneratorTestService{})
		if err != nil {
			t.Fatal(err)
		}
		if err := frontend.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 1 {
			t.Fatal("license route collision partially mutated the shared engine")
		}
	}
}

func TestLicenseGeneratorBusinessWarningsRemain200AndDependencyFailuresAreSanitized(t *testing.T) {
	for _, outcome := range []LicenseGeneratorOutcome{LicenseGeneratorWarning, LicenseGeneratorError} {
		view := fixtureLicenseGeneratorView()
		view.Outcome, view.Message = outcome, "MOCK_BUSINESS_MESSAGE"
		service := &licenseGeneratorTestService{result: LicenseGeneratorResult{Status: 200, View: view}}
		frontend, err := NewLicenseGeneratorFrontend(service)
		if err != nil {
			t.Fatal(err)
		}
		engine := gin.New()
		if err := frontend.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, LicenseGeneratorPath, nil))
		if response.Code != 200 || !strings.Contains(response.Body.String(), "MOCK_BUSINESS_MESSAGE") {
			t.Fatal("original business error was replaced with a transport failure")
		}
	}
	for _, service := range []*licenseGeneratorTestService{
		{err: errors.New("MOCK_PRIVATE_BACKEND_DETAIL")},
		{result: LicenseGeneratorResult{Status: 403, View: fixtureLicenseGeneratorView()}},
		{result: LicenseGeneratorResult{Status: 200, View: LicenseGeneratorView{}}},
		{result: LicenseGeneratorResult{Status: 200, View: fixtureLicenseGeneratorView(), SetCookies: []string{"bad\r\nline"}}},
	} {
		frontend, err := NewLicenseGeneratorFrontend(service)
		if err != nil {
			t.Fatal(err)
		}
		engine := gin.New()
		if err := frontend.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, LicenseGeneratorPath, nil))
		if response.Code != 503 || response.Body.String() != "FUNCTION_UNAVAILABLE\n" || response.Header().Get("Set-Cookie") != "" {
			t.Fatal("failed license dependency leaked private details or a partial page/cookie")
		}
	}
}

func TestLicenseGeneratorTypedDependency503KeepsOriginalFormWithoutAcceptingGenerated503(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		outcome LicenseGeneratorOutcome
		receipt bool
		invalid bool
		display bool
	}{
		{"typed-error-form", 503, LicenseGeneratorError, false, false, true},
		{"form-status", 503, LicenseGeneratorForm, false, false, false},
		{"warning-status", 503, LicenseGeneratorWarning, false, false, false},
		{"generated-status", 503, LicenseGeneratorGenerated, false, false, false},
		{"error-with-receipt", 503, LicenseGeneratorError, true, false, false},
		{"invalid-error-view", 503, LicenseGeneratorError, false, true, false},
		{"other-status", 400, LicenseGeneratorError, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := fixtureLicenseGeneratorView()
			view.Outcome, view.Message = tc.outcome, "ORIGINAL_MATERIAL_NOT_CONFIGURED"
			view.Form.Domain = "raw-domain-value"
			if tc.receipt {
				view.Receipt = &LicenseGeneratorReceipt{}
			}
			if tc.invalid {
				view.Form.ActionURL = "/not-the-original-form.html"
			}
			service := &licenseGeneratorTestService{result: LicenseGeneratorResult{Status: tc.status, View: view}}
			front, err := NewLicenseGeneratorFrontend(service)
			if err != nil {
				t.Fatal(err)
			}
			engine := gin.New()
			if err := front.RegisterNativeRoutes(engine); err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, LicenseGeneratorPath, strings.NewReader("txtAuthPassword=DO_NOT_ECHO_THIS_PASSWORD")))
			body := response.Body.String()
			if service.calls != 1 || strings.Contains(body, "DO_NOT_ECHO_THIS_PASSWORD") || response.Header().Get("Set-Cookie") != "" {
				t.Fatal("status seam repeated provider work or leaked a password/cookie", body)
			}
			if tc.display {
				if response.Code != 503 || !strings.Contains(body, `class="result error"`) || !strings.Contains(body, `name="txtAuthPassword"`) || !strings.Contains(body, `value="raw-domain-value"`) || strings.Contains(body, `class="result success"`) {
					t.Fatal("typed dependency form was discarded or shown as generated", response.Code, body)
				}
			} else if response.Code != 503 || body != "FUNCTION_UNAVAILABLE\n" {
				t.Fatal("non-admitted status/receipt or invalid late view acquired a partial form", response.Code, body)
			}
		})
	}
}
