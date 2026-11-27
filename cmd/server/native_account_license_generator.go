package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAccountLicenseGeneratorRegistrar struct {
	front      *frontend.LicenseGeneratorFrontend
	registered bool
}

// Material must come from an admitted original signing reference, not a request
// or the unrelated ed25519 authority. Nil keeps the real form/error flow usable.
func nativeAccountLicenseGeneratorRoutes(storage *NativeAccountStoragePaths, siteRoot *os.Root, sessions *httpapp.ASPNETSessionStore, now func() time.Time, material *repository.NativeLicenseCryptographicMaterial) (*nativeAccountLicenseGeneratorRegistrar, error) {
	if storage == nil {
		return nil, nil
	}
	if siteRoot == nil || sessions == nil || now == nil || filepath.Clean(siteRoot.Name()) != storage.SiteRoot {
		return nil, auth.ErrNativeLicenseGenerationDependency
	}
	journal, err := repository.NewNativeLicenseFileJournal(storage.SiteRoot)
	if err != nil {
		return nil, err
	}
	var original repository.NativeLicenseCryptographicMaterial
	if material != nil {
		original = *material
	}
	service := nativeAccountLicenseGeneratorPageService{native: httpapp.NativeLicenseGeneratorService{
		Sessions: sessions,
		Generation: auth.NativeLicenseGenerationService{
			Provider: repository.NewNativeLicenseCryptographicProvider(original),
			Journal:  journal,
			Now:      func() time.Time { return now().In(legacy.Shanghai()) },
		},
	}}
	front, err := frontend.NewLicenseGeneratorFrontend(service)
	if err != nil {
		return nil, err
	}
	return &nativeAccountLicenseGeneratorRegistrar{front: front}, nil
}

type nativeAccountLicenseGeneratorPageService struct {
	native httpapp.NativeLicenseGeneratorService
}

func (s nativeAccountLicenseGeneratorPageService) LoadLicenseGeneratorPage(ctx context.Context, r *http.Request) (frontend.LicenseGeneratorResult, error) {
	result, err := s.native.LoadLicenseGeneratorPage(ctx, r)
	if !errors.Is(err, auth.ErrNativeLicenseGenerationDependency) || result.View.Form.ActionURL != frontend.LicenseGeneratorPath {
		return result, err
	}
	if frontend.ValidateLicenseGeneratorView(result.View) != nil {
		return result, err
	}
	// Keep the original parsed form. Missing material is never a generated result.
	result.Status = http.StatusServiceUnavailable
	result.View.Outcome = frontend.LicenseGeneratorError
	result.View.Receipt = nil
	result.View.Message = "\u539f\u6388\u6743\u7b7e\u53d1\u6750\u6599\u672a\u914d\u7f6e\uff08RSA\u79c1\u94a5\u3001DES\u5bc6\u94a5\u53ca\u4e24\u7c7b\u7248\u672c\u5bc6\u7801\uff09\uff1b\u672c\u6b21\u672a\u751f\u6210\u6388\u6743\u7801\u3002"
	return result, nil
}

func (s *nativeAccountLicenseGeneratorRegistrar) RegisterNativeRoutes(router *gin.Engine) error {
	if s == nil || s.front == nil || s.registered {
		return auth.ErrNativeLicenseGenerationDependency
	}
	if err := s.front.RegisterNativeRoutes(router); err != nil {
		return err
	}
	s.registered = true
	return nil
}

func nativeAccountLicenseModulePath(value string) bool {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.RawPath != "" || u.Fragment != "" || strings.ContainsAny(value, "\\\r\n\x00") {
		return false
	}
	switch strings.ToLower(strings.TrimPrefix(u.Path, "/")) {
	case "sms.aspx", "sms.html":
		return true
	}
	return false
}

type nativeAccountLicenseHomepageTargets struct {
	License  *nativeAccountLicenseGeneratorRegistrar
	Upstream httpapp.NativeHomepageModuleTargetSource
}

func (s nativeAccountLicenseHomepageTargets) ResolveNativeHomepageModuleTarget(ctx context.Context, path string, page frontend.PageContext) (string, error) {
	if ctx == nil || ctx.Err() != nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	if nativeAccountLicenseModulePath(path) {
		if s.License == nil || s.License.front == nil || !s.License.registered {
			return "", httpapp.ErrNativeHomepagePending
		}
		u, _ := url.Parse(strings.TrimSpace(path))
		u.Path = frontend.LicenseGeneratorPath
		return u.String(), nil
	}
	if s.Upstream != nil {
		return s.Upstream.ResolveNativeHomepageModuleTarget(ctx, path, page)
	}
	return "", httpapp.ErrNativeHomepagePending
}
