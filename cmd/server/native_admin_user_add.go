package main

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAccountAdminUserAddRegistrar struct {
	frontend httpapp.NativeRouteRegistrar
	ready    bool
}

func (r *nativeAccountAdminUserAddRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.frontend == nil || r.ready || engine == nil {
		return errors.New("native admin add registrar unavailable")
	}
	if err := r.frontend.RegisterNativeRoutes(engine); err != nil {
		return err
	}
	wanted := map[string]bool{
		http.MethodGet + " " + frontend.AdminUserAddPath:        false,
		http.MethodPost + " " + frontend.AdminUserAddPath:       false,
		http.MethodGet + " " + frontend.AdminUserEditorsCSSPath: false,
		http.MethodGet + " " + frontend.AdminUserEditorsJSPath:  false,
	}
	for _, route := range engine.Routes() {
		key := route.Method + " " + route.Path
		if _, exists := wanted[key]; exists {
			wanted[key] = true
		}
	}
	for _, found := range wanted {
		if !found {
			return errors.New("native admin add complete route batch missing")
		}
	}
	r.ready = true
	return nil
}

func (r *nativeAccountAdminUserAddRegistrar) NativeAdminUserAddURL(siteID int64) (string, bool) {
	if r == nil || !r.ready || siteID <= 0 {
		return "", false
	}
	return frontend.AdminUserAddPath + "?" + url.Values{"siteid": {strconv.FormatInt(siteID, 10)}, "classid": {"0"}}.Encode(), true
}

func nativeAccountAdminUserAddPassword(page frontend.PageContext, custom *frontend.NativePageLayout, prompt *frontend.MemberPasswordPrompt, rejected bool) (frontend.AdminUserAddResult, error) {
	outcome, status := frontend.AdminUserAddOutcome("PASSWORD_REQUIRED"), http.StatusOK
	if rejected {
		outcome, status = frontend.AdminUserAddOutcome("PASSWORD_REJECTED"), http.StatusForbidden
	}
	view := frontend.AdminUserAddView{PageContext: frontend.ClonePageContext(page), Outcome: outcome, PasswordPrompt: prompt, CustomLayout: custom}
	if err := frontend.ValidateAdminUserAddView(view); err != nil {
		return frontend.AdminUserAddResult{}, err
	}
	return frontend.AdminUserAddResult{Status: status, View: view}, nil
}

// Reuse the already registered image service and the actual configured SMTP
// dispatcher. This does not create another pool, image route or old dispatcher.
func nativeAccountAdminUserAddRoutes(pages httpapp.NativeMemberPages, pool repository.NativeAdminDirectPool,
	sessions *httpapp.ASPNETSessionStore, settings *legacy.AppSettings, matching auth.WAPCultureSteps,
	gate auth.NativeMemberPasswordGate, publicAccounts []httpapp.NativeRouteRegistrar) (*nativeAccountAdminUserAddRegistrar, error) {
	// The read connector has bounded socket I/O. The separate matched-row
	// command connector deliberately uses operation-specific CLR deadlines.
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 ||
		pool.Binding.ServerUUID == "" || pool.Binding.Schema == "" || pool.Binding.Actor == "" ||
		!database.RegistrationUsesBoundedIO(pool.ReadDB) ||
		!database.LegacyCommandUsesMatchedRows(pool.CommandDB) || sessions == nil || settings == nil ||
		pages.Settings != settings || pages.Prelude == nil || pages.Application == nil || matching.IndexOf == nil || gate.Now == nil {
		return nil, errors.New("native admin add requires the existing qualified native stack")
	}
	var images *httpapp.NativePublicCaptchaRequestImageService
	for _, registrar := range publicAccounts {
		if image, ok := registrar.(*httpapp.NativePublicCaptchaRequestImageService); ok {
			if images != nil || image == nil || image.Sessions != sessions || !image.RegistrationImageReady(0) {
				return nil, errors.New("native admin add image owner differs")
			}
			images = image
		}
	}
	if images == nil {
		return nil, errors.New("native admin add has no registered native image owner")
	}
	mail, err := httpapp.NewNativeRegistrationSMTPMailer(settings, pool.Timeout)
	if err != nil {
		return nil, err
	}
	service := httpapp.NativeAdminUserAddService{Pages: pages, Store: repository.NativeAdminUserAddRepository{Pool: pool},
		Sessions: sessions, Settings: settings, Matching: matching, Gate: gate, TickCount: legacy.EnvironmentTickCount,
		SendEmail: mail.Mailer.SendEmail, CaptchaImage: images.CaptchaImage, PasswordPresentation: nativeAccountAdminUserAddPassword}
	add, err := frontend.NewAdminUserAddFrontend(service)
	if err != nil {
		return nil, err
	}
	return &nativeAccountAdminUserAddRegistrar{frontend: add}, nil
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountAdminUserAddRegistrar)(nil)
var _ httpapp.NativeAdminUserAddNavigation = (*nativeAccountAdminUserAddRegistrar)(nil)
