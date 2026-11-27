package httpapp

import (
	"context"
	"net/http"

	"kelin-go/internal/repository"
)

type NativeAdminRegistrationPolicyStore interface {
	Read(context.Context, int64) (repository.NativeAdminRegistrationPolicy, error)
	Save(context.Context, int64, repository.NativeAdminRegistrationPolicyInput) (repository.NativeAdminRegistrationPolicySaveResult, error)
}

func (s *NativeAdminSite) registrationPolicy(ctx context.Context, r *http.Request) (Response, error) {
	return serveNativeAdminRegistrationPolicySitePage(ctx, r, s.dependencies.RegistrationPolicy, s.factory, s.open)
}

func serveNativeAdminRegistrationPolicySitePage(ctx context.Context, r *http.Request, store NativeAdminRegistrationPolicyStore,
	factory nativeAdminOperationFactory, openPage func(*http.Request) (*adminPageContext, error)) (Response, error) {
	return serveNativeAdminRegistrationPolicyPage(ctx, r, func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminRegistrationPolicyServices, error) {
		if factory == nil || nativeMemberLoginMissing(store) {
			return nativeAdminRegistrationPolicyServices{}, ErrNativeAdminSiteDependencies
		}
		services, err := factory(ctx, siteID, userID, r)
		return nativeAdminRegistrationPolicyServices{Backend: store, Identity: services.Identity, Authorization: services.Authorization,
			Normalize: services.Normalize, RequestValue: services.SiteInfoRequestValue}, err
	}, openPage, true)
}
