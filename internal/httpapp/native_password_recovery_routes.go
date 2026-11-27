package httpapp

import (
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativePasswordRecoveryConfig struct {
	Pages    NativeMemberPages
	Sessions *ASPNETSessionStore
	Pool     repository.NativeAdminDirectPool
	SMTP     legacy.SMTPMailer
	Nonce    func() (int, error)
	// Set only after the parent has constructed the actual registration service
	// and validated its complete native route/resource batch in the same Site.
	RegistrationReady bool
}

func NativePasswordRecoveryNonce() (int, error) {
	random, err := legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
	if err != nil {
		return 0, err
	}
	return random.NextRange(5000, 99999)
}

// The frontend owns its existing complete five-route batch. This constructor
// binds real native source, qualified direct store and Go SMTP, not a dispatcher.
func NewNativePasswordRecoveryFrontend(config NativePasswordRecoveryConfig) (*frontend.PasswordRecoveryFrontend, error) {
	pages := config.Pages
	if config.Sessions == nil || config.Nonce == nil || pages.Prelude == nil || pages.Application == nil || pages.Settings == nil ||
		nativeMemberLoginMissing(pages.Requests.Sites) || pages.Requests.Identities.Store == nil || pages.Requests.Now == nil ||
		nativeMemberLoginMissing(pages.Profiles) || nativeMemberLoginMissing(pages.Classes) || nativeMemberLoginMissing(pages.Templates) ||
		pages.Matching.IndexOf == nil || pages.Matching.StartsWith == nil ||
		pages.Requests.Deployment == nil && nativeMemberLoginMissing(pages.Requests.Deployments) ||
		pages.Requests.Deployment != nil && !nativeMemberLoginMissing(pages.Requests.Deployments) {
		return nil, ErrNativePasswordRecoveryDependencies
	}
	store, err := repository.NewNativePasswordRecoveryRepository(config.Pool, config.Nonce)
	if err != nil {
		return nil, err
	}
	service := NativePasswordRecoveryService{Pages: NativePasswordRecoveryPages{Pages: pages}, Sessions: config.Sessions, Storage: store,
		Mail: NativePasswordRecoveryLatestSMTP{Transport: config.SMTP}, Nonce: config.Nonce, RegistrationReady: config.RegistrationReady}
	return frontend.NewPasswordRecoveryFrontend(service)
}
