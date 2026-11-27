package httpapp

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeClanRuntime = errors.New("native Clan runtime source binding is unavailable")

type NativeClanRuntimeConfig struct {
	Pages          NativeMemberPages
	Sessions       *ASPNETSessionStore
	Users          repository.Users
	Pool           repository.NativeAdminDirectPool
	CapturedSchema repository.NativeClanSchemaPins
	Presentation   *NativeGamesPagePresentation
	Visits         *NativeMemberVisitExecutor
	Gate           auth.NativeMemberPasswordGate
	Modules        NativeHomepageModuleTargetSource
	Controls       NativeGamesOriginalControlSource
	Now            func() time.Time
}

type NativeClanRuntime struct {
	service     *NativeClanService
	users       repository.Users
	bll         *repository.WAPBLLRuntime
	cache       *auth.WAPCacheRuntime
	initializer *NativeClanPresentationInitializer
	now         func() time.Time
}

type nativeClanRuntimeRequestKey struct{}
type nativeClanRuntimeRequest struct {
	owner          *NativeClanRuntime
	request        *http.Request
	page           nativeMemberResolvedPage
	values         legacy.RequestValues
	class          auth.ClassInfo
	kind           frontend.ClanPageKind
	path           string
	session        *ASPNETSession
	wml            *auth.WAPWMLContext
	terminal       frontend.ClanTerminalKind
	top, web, down bool
	selected       legacy.Text
	refresh        string
	expected       *frontend.ClanTerminalDocument
	presentation   *nativeClanInitializedPresentation
	migrated       bool
	failed         error
}

var _ NativeClanTerminalRuntime = (*NativeClanRuntime)(nil)
var _ NativeClanRemainingStageSource = (*NativeClanRuntime)(nil)

// CapturedSchema is mandatory observed metadata. It does not create, infer or
// qualify missing views. Construction performs no SQL, HTTP or business calls.
func NewNativeClanServiceWithRuntime(c NativeClanRuntimeConfig) (*NativeClanService, error) {
	if c.Pages.Settings == nil || c.Pages.Application == nil || c.Pages.Matching.IndexOf == nil || c.Sessions == nil || c.Users.DB == nil || c.Users.DB != c.Pool.ReadDB || c.Pool.CommandDB == nil || c.Users.Timeout <= 0 || c.Presentation == nil || c.Visits == nil || c.Now == nil || c.Gate.Now == nil || c.Gate.CheckCode == nil || c.Gate.PasswordPromptDisabled == nil || nativeMemberLoginMissing(c.Controls) || nativeMemberLoginMissing(c.Modules) {
		return nil, ErrNativeClanRuntime
	}
	siteSource, ok := c.Presentation.siteStore.(repository.NativeMemberRulesRepository)
	if !ok || siteSource.Users.DB != c.Users.DB || c.Presentation.pages.Settings != c.Pages.Settings || c.Presentation.formatting.WML == nil || c.Presentation.formatting.StepBuilder == nil || c.Pages.Matching.StartsWith == nil || nativeMemberLoginMissing(c.Pages.Chrome) || c.Pool.Timeout <= 0 {
		return nil, ErrNativeClanRuntime
	}
	b := c.Pool.Binding
	if b.ServerUUID == "" || b.Schema == "" || b.Actor == "" || c.Visits.binding != (NativeMemberVisitBinding{ServerUUID: b.ServerUUID, Schema: b.Schema, Actor: b.Actor}) || nativeMemberLoginMissing(c.Visits.count) || nativeMemberLoginMissing(c.Visits.online) || c.Visits.now == nil {
		return nil, ErrNativeClanRuntime
	}
	pins, err := nativeClanRuntimeSchema(c.CapturedSchema)
	if err != nil {
		return nil, err
	}
	s := &NativeClanService{Pages: c.Pages, Sessions: c.Sessions, Store: repository.NativeClanRepository{Pool: c.Pool, Schema: repository.NativeClanSchemaPins{Objects: pins}}, Presentation: c.Presentation, ModuleTargets: c.Modules, Controls: c.Controls, Now: c.Now, Gate: c.Gate, Visits: c.Visits}
	r := &NativeClanRuntime{service: s, users: c.Users, now: c.Now}
	r.bll = &repository.WAPBLLRuntime{Now: c.Now, Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		configured, err := c.Pages.setting("InstanceName")
		if err != nil || instance == nil || !slices.Equal(configured, instance) {
			return nil, errors.Join(ErrNativeClanRuntime, err)
		}
		return &repository.WAPBLLConnection{Users: c.Users, Identity: slices.Clone(instance), CommandDB: c.Pool.CommandDB}, nil
	}}
	r.cache = &auth.WAPCacheRuntime{Config: c.Pages.Settings.GetAppString, Clock: func() (time.Time, error) { return c.Now(), nil }, IndexOf: c.Pages.Matching.IndexOf, Connection: func(instance legacy.Text) (auth.WAPToolConnection, error) { return r.bll.Resolve(instance) }}
	initializer, err := newNativeClanPresentationInitializer(c.Pages, r.cache, c.Now)
	if err != nil {
		return nil, err
	}
	r.initializer = initializer
	s.Runtime, s.Terminals, s.RemainingStages = r, r, r
	return s, nil
}

func (r *NativeClanRuntime) bindRequest(ctx context.Context, request *http.Request, page nativeMemberResolvedPage, values legacy.RequestValues, class auth.ClassInfo, session *ASPNETSession, kind frontend.ClanPageKind) error {
	if r == nil || r.service == nil || ctx == nil || request == nil || request.URL == nil || session == nil || page.envelope.Site == nil || !nativeClanPathMatches(kind, request.URL.Path) {
		return ErrNativeClanRuntime
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if request.Context().Value(nativeClanRuntimeRequestKey{}) != nil {
		return ErrNativeClanRuntime
	}
	state := &nativeClanRuntimeRequest{owner: r, request: request, page: page, values: values, class: class, session: session, kind: kind, path: request.URL.Path}
	*request = *request.WithContext(context.WithValue(request.Context(), nativeClanRuntimeRequestKey{}, state))
	return nil
}

func (r *NativeClanRuntime) request(ctx context.Context, request *http.Request) (*nativeClanRuntimeRequest, error) {
	if r == nil || ctx == nil || request == nil || request.URL == nil {
		return nil, ErrNativeClanRuntime
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	state, ok := request.Context().Value(nativeClanRuntimeRequestKey{}).(*nativeClanRuntimeRequest)
	if !ok || state.owner != r || state.request != request || request.URL.Path != state.path || !nativeClanPathMatches(state.kind, request.URL.Path) {
		return nil, ErrNativeClanRuntime
	}
	if state.failed != nil {
		return nil, errors.Join(ErrNativeClanRuntime, state.failed)
	}
	return state, nil
}

func (r *NativeClanRuntime) LoginContinuation(ctx context.Context, request *http.Request, kind frontend.ClanPageKind, page frontend.PageContext) (legacy.Text, error) {
	s, err := r.request(ctx, request)
	if err != nil {
		return nil, err
	}
	if kind != s.kind || !reflect.DeepEqual(page, s.page.context) {
		return nil, ErrNativeClanRuntime
	}
	value, err := legacy.WAPPageURLWithCultureIndexOf(legacy.TextFromString(request.URL.Path), s.values, legacy.TextFromString(page.SiteID), r.service.Pages.Matching.IndexOf)
	if err != nil {
		return nil, err
	}
	// Native homepage spelling replaces only the original default fallback.
	return value.Replace("wapindex.aspx?", "wapindex.html?"), nil
}

func (r *NativeClanRuntime) AttackRandom(ctx context.Context, request *http.Request, min, max int32) (int32, error) {
	s, err := r.request(ctx, request)
	if err != nil {
		return 0, err
	}
	if s.kind != frontend.ClanAttack {
		return 0, ErrNativeClanRuntime
	}
	random, err := legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
	if err != nil {
		return 0, err
	}
	value, err := random.NextRange(int(min), int(max))
	return int32(value), err
}
