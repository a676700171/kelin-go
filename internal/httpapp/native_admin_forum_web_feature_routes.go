package httpapp

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// This narrow registrar decorates the frozen content handler; it does not
// rewrite its source or mistake dependency/DB/crypto errors for authorization.
var ErrNativeAdminForumWebFeatureTimeout = errors.New("original native timeout presenter is not qualified")

type NativeAdminForumWebFeatureTimeoutPresentation struct {
	Type         int
	OriginalPath string
}

type NativeAdminForumWebFeatureTimeoutPresenter func(NativeAdminForumWebFeatureTimeoutPresentation) (string, error)

type NativeAdminForumWebContentFeatureRoutes struct {
	service *NativeAdminForumWebContentService
	timeout NativeAdminForumWebFeatureTimeoutPresenter
}

func NewNativeAdminForumWebContentFeatureRoutes(service *NativeAdminForumWebContentService, presenter NativeAdminForumWebFeatureTimeoutPresenter) (*NativeAdminForumWebContentFeatureRoutes, error) {
	if service == nil || service.registered || service.feature == nil {
		return nil, ErrNativeAdminForumWebContentFeature
	}
	if presenter == nil {
		return nil, ErrNativeAdminForumWebFeatureTimeout
	}
	return &NativeAdminForumWebContentFeatureRoutes{service: service, timeout: presenter}, nil
}

func (r *NativeAdminForumWebContentFeatureRoutes) Handle(ctx context.Context, request *http.Request) (Response, error) {
	if r == nil || r.service == nil {
		return Response{}, ErrNativeAdminForumWebContentFeature
	}
	response, err := r.service.Handle(ctx, request)
	code := 0
	if errors.Is(err, ErrNativeAdminForumWebFeatureDenied) {
		code = -1
	} else if errors.Is(err, ErrNativeAdminForumWebFeatureRegistration) {
		code = -2
	}
	if code == 0 {
		return response, err
	}
	if r.timeout == nil {
		return Response{}, errors.Join(err, ErrNativeAdminForumWebFeatureTimeout)
	}
	page, openErr := openNativeAdminGlobalForumPage(r.service.reads.dependencies.Sessions, request)
	if openErr != nil {
		return Response{}, errors.Join(err, openErr)
	}
	defer page.session.LockRequest()()
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	body, presentErr := r.timeout(NativeAdminForumWebFeatureTimeoutPresentation{Type: code, OriginalPath: request.URL.Path})
	if presentErr != nil || body == "" {
		return Response{}, errors.Join(presentErr, ErrNativeAdminForumWebFeatureTimeout)
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	// Server.Transfer renders the qualified timeout at the current browser URL.
	// A 302, self-HTTP fetch or the old generic timeout HTML is not equivalent.
	response = page.htmlResponse(body)
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}

func (r *NativeAdminForumWebContentFeatureRoutes) RegisterNativeRoutes(router *gin.Engine) error {
	if r == nil || r.service == nil || router == nil {
		return ErrNativeAdminForumWebContentFeature
	}
	s := r.service
	if s.registered || s.reads == nil || s.present == nil || s.feature == nil || r.timeout == nil || nativeMemberLoginMissing(s.store) {
		return ErrNativeAdminForumWebContentFeature
	}
	for _, route := range router.Routes() {
		if route.Path == NativeAdminGlobalForumWebContentPath || route.Path == NativeAdminScopedForumWebContentPath {
			return ErrNativeAdminForumWebContent
		}
	}
	for _, path := range []string{NativeAdminGlobalForumWebContentPath, NativeAdminScopedForumWebContentPath} {
		router.GET(path, nativeAdminResponseHandler(r.Handle))
		router.POST(path, nativeAdminResponseHandler(r.Handle))
	}
	s.registered = true
	return nil
}
