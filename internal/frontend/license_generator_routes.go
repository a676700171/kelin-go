package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

type LicenseGeneratorFrontend struct{ service LicenseGeneratorPageService }

func NewLicenseGeneratorFrontend(service LicenseGeneratorPageService) (*LicenseGeneratorFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native license generator service is required")
	}
	return &LicenseGeneratorFrontend{service: service}, nil
}

// Standalone page: register only its own complete page/CSS/JS batch, never
// a second copy of the common Site assets or an ASPX compatibility route.
func (f *LicenseGeneratorFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native license generator engine and service are required")
	}
	routes := []nativeRoute{
		{http.MethodGet, LicenseGeneratorPath, f.page},
		{http.MethodPost, LicenseGeneratorPath, f.page},
		{http.MethodGet, LicenseGeneratorStylesheetPath, licenseGeneratorStylesheet},
		{http.MethodGet, LicenseGeneratorScriptPath, licenseGeneratorScript},
	}
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native license generator route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func licenseGeneratorStylesheet(c *gin.Context) {
	licenseGeneratorAsset(c, "assets/license-generator.css", "text/css; charset=utf-8")
}

func licenseGeneratorScript(c *gin.Context) {
	licenseGeneratorAsset(c, "assets/license-generator.js", "application/javascript; charset=utf-8")
}

func licenseGeneratorAsset(c *gin.Context, name, mime string) {
	data, err := licenseGeneratorAssets.ReadFile(name)
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, mime, data)
}

func (f *LicenseGeneratorFrontend) page(c *gin.Context) {
	// The real provider owns GET/POST dispatch and all original business effects.
	// Do not parse, store, log or echo txtAuthPassword in the frontend.
	result, err := f.service.LoadLicenseGeneratorPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	dependencyForm := result.Status == http.StatusServiceUnavailable && result.View.Outcome == LicenseGeneratorError && result.View.Receipt == nil
	if result.Status != http.StatusOK && !dependencyForm {
		unavailable(c, errors.New("original license generator display requires status 200 or its typed dependency error form"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderLicenseGenerator(w, result.View)
	})
}
