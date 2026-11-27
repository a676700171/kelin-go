package httpapp

import (
	"context"
	"net/http"

	"kelin-go/internal/legacy"
)

func nativeDomainDependenciesValid(d NativeAdminSiteDependencies) bool {
	if d.Domain == nil {
		return d.DomainApplication == nil && d.DomainLicenses == nil
	}
	return d.Domain.BoundTo(d.DomainApplication) && d.DomainLicenses != nil
}

func (s *NativeAdminSite) nativeDomainBound() bool {
	return s != nil && s.dependencies.Domain != nil && nativeDomainDependenciesValid(s.dependencies)
}

func (s *NativeAdminSite) domain(ctx context.Context, r *http.Request) (Response, error) {
	return serveNativeAdminDomainPage(ctx, r, func(ctx context.Context, siteID, userID int64, request *http.Request) (nativeAdminDomainServices, error) {
		if !s.nativeDomainBound() || s.factory == nil {
			return nativeAdminDomainServices{}, ErrNativeAdminSiteDependencies
		}
		services, err := s.factory(ctx, siteID, userID, request)
		if err != nil {
			return nativeAdminDomainServices{}, err
		}
		version := "0"
		if claims, activeErr := s.dependencies.DomainLicenses.Active(licenseHost(request), siteID, s.dependencies.Now()); activeErr == nil {
			version = claims.Version
		}
		return nativeAdminDomainServices{
			Backend: s.dependencies.Domain.Store(), Reset: s.dependencies.Domain.ResetDefaultDomain,
			Identity: services.Identity, Authorization: services.Authorization,
			RequestValue: services.SiteInfoRequestValue, IndexOf: s.dependencies.Matching.IndexOf, Version: version,
			Normalize: func(value legacy.Text) (legacy.Text, error) {
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				return legacy.CLRLowerZhCN(value.Trim())
			},
		}, nil
	}, s.open, true)
}
