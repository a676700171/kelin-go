package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
	"kelin-go/internal/restoredassets"
)

type nativeAccountGamesResources struct {
	owner     *nativeAccountGamesDirectoryRegistrar
	installed http.Handler
}

func (s *nativeAccountGamesResources) PublicGETResource(requested string) (string, bool) {
	if s == nil || s.owner == nil || !s.owner.active() {
		return "", false
	}
	return restoredassets.PublicGETResource(s.installed, s.owner.engine, requested)
}

type nativeAccountGamesDirectoryRegistrar struct {
	service           *httpapp.NativeGamesDirectoryService
	resources         *nativeAccountGamesResources
	waBao             *nativeAccountWaBaoRegistrar
	memberRules       *nativeAccountMemberRulesRegistrar
	horse             *nativeAccountHorseRegistrar
	clan              *nativeAccountClanRegistrar
	engine            *gin.Engine
	handler, homepage uintptr
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountGamesDirectoryRegistrar)(nil)
var _ httpapp.NativeGamesDirectoryControls = (*nativeAccountGamesDirectoryRegistrar)(nil)

func nativeAccountGamesDirectoryRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, waBao *nativeAccountWaBaoRegistrar) (*nativeAccountGamesDirectoryRegistrar, error) {
	// The real waBao opt-in is the selected feature batch. Older callers keep
	// their old route set rather than obtaining an unbound directory service.
	if waBao == nil {
		return nil, nil
	}
	if pages.Application == nil || sessions == nil || pool.ReadDB == nil || pool.CommandDB == nil || pool.Timeout <= 0 || pool.Binding.ServerUUID == "" || pool.Binding.Schema == "" || pool.Binding.Actor == "" {
		return nil, errors.New("games directory requires the shared real member/context pools")
	}
	owner := &nativeAccountGamesDirectoryRegistrar{waBao: waBao}
	owner.resources = &nativeAccountGamesResources{owner: owner}
	owner.service = &httpapp.NativeGamesDirectoryService{Pages: pages, Sessions: sessions,
		Store: repository.NativeGamesDirectoryRepository{Pool: pool}, Resources: owner.resources, Controls: owner}
	return owner, nil
}

func (r *nativeAccountGamesDirectoryRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || engine == nil || engine.BasePath() != "/" || r.engine != nil || r.service == nil || r.resources == nil || r.waBao == nil || !r.waBao.active() || r.waBao.engine != engine {
		return errors.New("games directory must install after the real waBao batch on the same engine")
	}
	front, err := frontend.NewNativeGamesDirectoryFrontend(r.service)
	if err != nil {
		return err
	}
	var homepage uintptr
	scratch := gin.New()
	for _, route := range engine.Routes() {
		if route.Path == frontend.NativeGamesDirectoryPath {
			return errors.New("games directory path already has a route owner")
		}
		if route.Method == http.MethodGet && route.Path == frontend.HomepagePath && route.HandlerFunc != nil {
			homepage = reflect.ValueOf(route.HandlerFunc).Pointer()
		}
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	if homepage == 0 {
		return errors.New("games directory requires the actually installed shared homepage GET")
	}
	if err = front.RegisterNativeRoutes(scratch); err != nil {
		return err
	}
	var actual gin.HandlerFunc
	for _, route := range scratch.Routes() {
		if route.Method == http.MethodGet && route.Path == frontend.NativeGamesDirectoryPath {
			actual = route.HandlerFunc
		}
	}
	if actual == nil {
		return errors.New("games directory preflight did not supply its real GET handler")
	}
	engine.GET(frontend.NativeGamesDirectoryPath, actual)
	r.engine, r.handler, r.homepage = engine, reflect.ValueOf(actual).Pointer(), homepage
	if !r.active() {
		return errors.New("games directory actual handler was not installed")
	}
	return nil
}

func (r *nativeAccountGamesDirectoryRegistrar) active() bool {
	if r == nil || r.engine == nil || r.handler == 0 || r.homepage == 0 || r.service == nil || r.resources == nil || r.service.Controls != r || r.service.Resources != r.resources || r.resources.owner != r || r.waBao == nil || !r.waBao.active() || r.waBao.engine != r.engine || r.memberRules == nil || !r.memberRules.active() || r.memberRules.engine != r.engine || r.service.Presentation == nil {
		return false
	}
	var directory, homepage bool
	for _, route := range r.engine.Routes() {
		if route.Method == http.MethodGet && route.Path == frontend.NativeGamesDirectoryPath {
			directory = route.HandlerFunc != nil && reflect.ValueOf(route.HandlerFunc).Pointer() == r.handler
		}
		if route.Method == http.MethodGet && route.Path == frontend.HomepagePath {
			homepage = route.HandlerFunc != nil && reflect.ValueOf(route.HandlerFunc).Pointer() == r.homepage
		}
	}
	return directory && homepage
}

func (r *nativeAccountGamesDirectoryRegistrar) InstalledGamesControl(path string) bool {
	if !r.active() {
		return false
	}
	if path == frontend.NativeGamesDirectoryPath || path == frontend.HomepagePath {
		return true
	}
	if r.clan != nil && r.clan.OriginalGamesControlInstalled(http.MethodGet, path) {
		return true
	}
	if r.horse != nil && r.horse.installedControl(http.MethodGet, path) {
		return true
	}
	// Never promote the other twelve visible original modules merely because
	// their descriptor or GIF exists. They retain explicit pending controls.
	return r.waBao.installedControl(http.MethodGet, path)
}

func (r *nativeAccountGamesDirectoryRegistrar) bindPublicHandler(installed http.Handler) error {
	if !r.active() || installed == nil || r.resources.installed != nil {
		return errors.New("games public resource binding is absent or already set")
	}
	// All thirteen resources must be owned by this same installed outer GET
	// handler and exact inner engine. The underlying loader has already
	// checked membership, path containment, full bytes, SHA and content type.
	for _, image := range []string{"/games/waBao/wabao.gif", "/games/happyTen/10.gif", "/games/stone/st.gif", "/games/touzi/sz.gif", "/games/apple/apple.gif", "/games/quankun/qkb.gif", "/games/chuiNiu/dh.gif", "/games/war/jt.gif", "/games/lucky28/luck28.gif", "/games/shoot/ball.gif", "/games/horse/2.gif", "/games/egg/egg.gif", "/NetImages/jz.gif"} {
		if _, ok := restoredassets.PublicGETResource(installed, r.engine, image); !ok {
			return errors.New("games public GET resource is absent from this actual installed composition: " + image)
		}
	}
	r.resources.installed = installed
	return nil
}

func nativeAccountGamesModulePath(value string) bool {
	switch strings.ToLower(strings.TrimPrefix(value, "/")) {
	case "games/index.aspx", "games/gamesindex.aspx", "games/gamesindex.html":
		return true
	}
	return false
}

func (r *nativeAccountGamesDirectoryRegistrar) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	if ctx == nil || !r.active() || r.resources.installed == nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(raw, "\\\r\n\x00") || !nativeAccountGamesModulePath(u.Path) {
		return "", httpapp.ErrNativeHomepagePending
	}
	canonical, err := nativeAccountGamesModuleQuery(u.RawQuery, page)
	if err != nil {
		return "", err
	}
	target := frontend.NativeGamesDirectoryPath + "?" + canonical.Encode()
	return frontend.NativePageURL(target)
}

func nativeAccountGamesModuleQuery(rawQuery string, page frontend.PageContext) (url.Values, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return nil, httpapp.ErrNativeHomepagePending
	}
	canonical := url.Values{}
	for key, values := range query {
		name := strings.ToLower(key)
		if len(values) != 1 || canonical.Has(name) || name != "siteid" && name != "classid" && name != "sid" {
			return nil, httpapp.ErrNativeHomepagePending
		}
		canonical[name] = []string{values[0]}
	}
	if len(query) == 0 {
		canonical.Set("siteid", page.SiteID)
		canonical.Set("classid", page.ClassID)
		if page.SID != "" {
			canonical.Set("sid", page.SID)
		}
	}
	site, se := strconv.ParseInt(page.SiteID, 10, 64)
	class, ce := strconv.ParseInt(canonical.Get("classid"), 10, 64)
	if se != nil || site <= 0 || canonical.Get("siteid") != page.SiteID || ce != nil || class < 0 || strconv.FormatInt(class, 10) != canonical.Get("classid") {
		return nil, httpapp.ErrNativeHomepagePending
	}
	// WML299 intentionally stores sid= for this public menu. A request's
	// generated guest SID must not make that original empty descriptor invalid.
	if sid := canonical.Get("sid"); sid != "" && sid != page.SID {
		return nil, httpapp.ErrNativeHomepagePending
	}
	return canonical, nil
}

type nativeAccountCombinedGamesHomepageTargets struct {
	Upstream httpapp.NativeHomepageModuleTargetSource
	Games    *nativeAccountGamesDirectoryRegistrar
}

func (s nativeAccountCombinedGamesHomepageTargets) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	if _, recognized := httpapp.NativeGamesWaBaoModulePath(raw); recognized {
		return s.Games.ResolveNativeWaBaoModuleTarget(ctx, raw, page)
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err == nil && nativeAccountGamesModulePath(u.Path) {
		return s.Games.ResolveNativeHomepageModuleTarget(ctx, raw, page)
	}
	if s.Upstream == nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	return s.Upstream.ResolveNativeHomepageModuleTarget(ctx, raw, page)
}
