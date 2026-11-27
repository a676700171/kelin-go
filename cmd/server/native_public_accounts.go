package main

import (
	"errors"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Build all public-account registrars on the existing application's page,
// Session, Visit and identity dependencies. No old dispatcher or extra pool.
func nativeAccountPublicAccounts(users repository.Users, pool repository.NativeAdminDirectPool, pages httpapp.NativeMemberPages,
	visits *httpapp.NativeMemberVisitExecutor, accounts repository.NativeMemberLoginAccountsRepository,
	sessions *httpapp.ASPNETSessionStore, settings *legacy.AppSettings, matching auth.WAPCultureSteps, now func() time.Time,
	sms httpapp.NativeRegistrationSMSProvider) ([]httpapp.NativeRouteRegistrar, error) {
	if users.DB == nil || users.Timeout <= 0 || !database.RegistrationUsesBoundedIO(users.DB) ||
		pool.ReadDB != users.DB || pool.CommandDB == nil || pool.Timeout != users.Timeout ||
		!database.LegacyCommandUsesMatchedRows(pool.CommandDB) ||
		accounts.ReadDB != users.DB || accounts.CommandDB != pool.CommandDB || accounts.Timeout != users.Timeout ||
		pages.Settings != settings || pages.Prelude == nil || pages.Application == nil ||
		visits == nil || sessions == nil || settings == nil || now == nil || matching.IndexOf == nil || matching.StartsWith == nil {
		return nil, errors.New("native public accounts require the existing qualified dependency stack")
	}
	bitmap, err := httpapp.NewNativePublicCaptchaBitmap()
	if err != nil {
		return nil, err
	}
	images, err := httpapp.NewNativePublicCaptchaRequestImageService(sessions, bitmap)
	if err != nil {
		return nil, err
	}
	mailer, err := httpapp.NewNativeRegistrationSMTPMailer(settings, users.Timeout)
	if err != nil {
		return nil, err
	}
	nonce := httpapp.NativePasswordRecoveryNonce
	registration := httpapp.NativeRegistrationService{
		Pages: httpapp.NativeRegistrationPages{Pages: pages, Visits: visits}, Store: repository.NativeRegistrationDirectStore{Users: users},
		Sessions: sessions, Settings: settings, Matching: matching,
		Captcha: httpapp.NativeRegistrationCaptchaProvider{Nonce: nonce, Images: images, Arithmetic: auth.NativePublicCaptchaArithmetic},
		Mailer:  mailer, SIDStore: accounts, Activation: httpapp.NativeRegistrationActivationPresentation{}, SMS: sms, Nonce: nonce, Now: now,
	}
	registrationFront, err := frontend.NewRegistrationFrontend(registration)
	if err != nil {
		return nil, err
	}
	findID, err := httpapp.NewNativeFindIDService(pages, sessions, users)
	if err != nil {
		return nil, err
	}
	findIDFront, err := frontend.NewFindIDFrontend(findID)
	if err != nil {
		return nil, err
	}
	recoveryStore, err := repository.NewNativePasswordRecoveryRepository(pool, nonce)
	if err != nil {
		return nil, err
	}
	recovery := httpapp.NativePasswordRecoveryService{
		Pages: httpapp.NativePasswordRecoveryPages{Pages: pages}, Sessions: sessions, Storage: recoveryStore,
		Mail:  httpapp.NativePasswordRecoveryLatestSMTP{Transport: mailer.Mailer, Authentication: mailer.Authentication},
		Nonce: nonce, RegistrationReady: true, FindIDReady: true,
	}
	recoveryFront, err := frontend.NewPasswordRecoveryFrontend(recovery)
	if err != nil {
		return nil, err
	}
	return []httpapp.NativeRouteRegistrar{registrationFront, images, findIDFront, recoveryFront}, nil
}
