package main

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// This registrar is appended after the actual native admin settings registrar.
// Merely constructing it does not advertise an absent settings return route.
type nativeAccountAdminOwnerRenameRoutes struct {
	front         *frontend.AdminOwnerRenameFrontend
	settingsReady bool
}

func (r *nativeAccountAdminOwnerRenameRoutes) NativeAdminOwnerRenameSettingsURL(siteID int64) (string, bool) {
	if r == nil || !r.settingsReady || siteID != 1000 {
		return "", false
	}
	return "/admin/siteinfo.html?" + url.Values{"siteid": {strconv.FormatInt(siteID, 10)}}.Encode(), true
}

func (r *nativeAccountAdminOwnerRenameRoutes) NativeAdminOwnerRenameURL(siteID, actorID int64) (string, bool) {
	// The original editor always links to this real route. The handler, not
	// navigation availability, enforces the owner/site/version authorization.
	if r == nil || !r.settingsReady || siteID <= 0 || actorID <= 0 {
		return "", false
	}
	return frontend.AdminOwnerRenamePath + "?" + url.Values{"siteid": {strconv.FormatInt(siteID, 10)}}.Encode(), true
}

func (r *nativeAccountAdminOwnerRenameRoutes) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.front == nil || engine == nil || r.settingsReady {
		return repository.ErrNativeAdminOwnerRenameStorage
	}
	methods := map[string]bool{}
	for _, route := range engine.Routes() {
		if route.Path == "/admin/siteinfo.html" {
			methods[route.Method] = true
		}
	}
	if !methods[http.MethodGet] || !methods[http.MethodPost] {
		return repository.ErrNativeAdminOwnerRenameStorage
	}
	if err := r.front.RegisterNativeRoutes(engine); err != nil {
		return err
	}
	r.settingsReady = true
	return nil
}

func nativeAccountAdminOwnerRenameFactory(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, now func() time.Time) (*nativeAccountAdminOwnerRenameRoutes, error) {
	if sessions == nil || now == nil || pages.Settings == nil || pages.Application == nil || pages.Prelude == nil || pages.Matching.IndexOf == nil || pages.Matching.StartsWith == nil || pages.Requests.Now == nil || pages.Requests.Deployment != nil {
		return nil, repository.ErrNativeAdminOwnerRenameStorage
	}
	// Prove the member resolver, profile read, common lifecycle and command
	// repository belong to the same actual configured data set.
	sites, sitesOK := pages.Requests.Sites.(repository.Users)
	profiles, profilesOK := pages.Profiles.(repository.Users)
	classes, classesOK := pages.Classes.(repository.Users)
	domains, domainsOK := pages.Domains.(*repository.NativeAdminDirectDomainOwner)
	templates, templatesOK := pages.Templates.(repository.Users)
	identities, identityOK := pages.Requests.Identities.Store.(repository.NativeMemberIdentityRepository)
	deployment, deploymentOK := pages.Requests.Deployments.(httpapp.NativeMemberDeploymentSource)
	common, commonOK := pages.Prelude.Store.(httpapp.NativeMemberCommonEffectsAdapter)
	if !sitesOK || !profilesOK || !classesOK || !domainsOK || !templatesOK || !identityOK || !deploymentOK || !commonOK || !repository.NativeAdminOwnerRenameDomainBinding(domains, pages.Application, pool) || sites.DB != pool.ReadDB || profiles.DB != pool.ReadDB || classes.DB != pool.ReadDB || templates.DB != pool.ReadDB || identities.ReadDB != pool.ReadDB || sites.Timeout != pool.Timeout || profiles.Timeout != pool.Timeout || classes.Timeout != pool.Timeout || templates.Timeout != pool.Timeout || identities.Timeout != pool.Timeout || deployment.Settings != pages.Settings || deployment.Authority == nil || common.Repository.DB != pool.CommandDB || common.Repository.Timeout != pool.Timeout || common.Repository.Binding != pool.Binding || pages.Prelude.Binding != (httpapp.NativeMemberCommonBinding{ServerUUID: pool.Binding.ServerUUID, Schema: pool.Binding.Schema, Actor: pool.Binding.Actor}) {
		return nil, repository.ErrNativeAdminOwnerRenameStorage
	}
	store, err := repository.NewNativeAdminOwnerRenameRepository(pool)
	if err != nil {
		return nil, err
	}
	code, err := pages.Settings.GetAppString(legacy.TextFromString("KL_CHECKCODE"))
	if err != nil {
		return nil, err
	}
	disabled, err := pages.Settings.GetAppString(legacy.TextFromString("KL_WAPAdmin_NeedPassWord"))
	if err != nil {
		return nil, err
	}
	routes := &nativeAccountAdminOwnerRenameRoutes{}
	service := &httpapp.NativeAdminOwnerRenameService{Pages: pages, Sessions: sessions, Storage: store, SettingsNavigation: routes,
		Gate: auth.NativeMemberPasswordGate{CheckCode: code, PasswordPromptDisabled: disabled, Now: func() (time.Time, error) { return now().In(legacy.Shanghai()), nil }}}
	routes.front, err = frontend.NewAdminOwnerRenameFrontend(service, service)
	if err != nil {
		return nil, err
	}
	return routes, nil
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountAdminOwnerRenameRoutes)(nil)
var _ httpapp.NativeAdminOwnerRenameSettingsNavigation = (*nativeAccountAdminOwnerRenameRoutes)(nil)
