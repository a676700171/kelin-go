package main

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

// This real constructor deliberately has no Login Visit or legacy Page/BLL
// dependency. Reached site/password branches still fail closed in Pages.
func configuredNativeLogoutHandler(users repository.Users, commands *sql.DB, settings *legacy.AppSettings, culture *clrculture.Engine, authority *licensing.Authority, sessions *httpapp.ASPNETSessionStore, now func() time.Time, manifest, resourceRoot string) (http.Handler, error) {
	if users.DB == nil || commands == nil || settings == nil || culture == nil || authority == nil || sessions == nil || now == nil {
		return nil, errors.New("native logout constructor requires real configured dependencies")
	}
	pages := httpapp.NativeMemberPages{
		Requests: httpapp.NativeMemberRequestResolver{Sites: users,
			Identities:  auth.NativeMemberIdentityService{Store: repository.NativeMemberIdentityRepository{ReadDB: users.DB, Timeout: users.Timeout}},
			Deployments: httpapp.NativeMemberDeploymentSource{Authority: authority, Settings: settings}, Now: now},
		Profiles: users, Classes: users, Domains: users, Templates: users, Settings: settings, Matching: auth.NewWAPCultureSteps(culture),
	}
	persistence := auth.NativeMemberLogoutService{Store: repository.NativeMemberLogoutRepository{DB: commands, Timeout: users.Timeout}}
	front, err := frontend.NewLogoutFrontend(httpapp.NativeLogoutService{Pages: pages, Persistence: persistence, Sessions: sessions})
	if err != nil {
		return nil, err
	}
	return configuredNativeSiteHandler([]httpapp.NativeRouteRegistrar{front}, nil, manifest, resourceRoot)
}
