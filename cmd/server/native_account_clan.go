package main

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

type nativeAccountClanRegistrar struct {
	service  *httpapp.NativeClanService
	games    *nativeAccountGamesDirectoryRegistrar
	engine   *gin.Engine
	handlers map[string]uintptr
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountClanRegistrar)(nil)
var _ httpapp.NativeGamesOriginalControlSource = (*nativeAccountClanRegistrar)(nil)

// Pins are normalized complete captured SHOW CREATE definitions, bound to the
// original application actor. Each lease still checks live definitions before
// reads and retains all original command permission/visibility guards.
func nativeAccountClanCapturedSchema(pool repository.NativeAdminDirectPool) (repository.NativeClanSchemaPins, error) {
	if pool.Binding != (repository.NativeMemberCommonEffectsBinding{
		ServerUUID: "9389647c-d2a4-11f1-92c6-e43a6e12ac2d",
		Schema:     "kelin_runtime_work_a996309d38784182af838919cb9d3ae6",
		Actor:      "kelin_actor_a996309d38784182@127.0.0.1",
	}) {
		return repository.NativeClanSchemaPins{}, httpapp.ErrNativeClanRuntime
	}
	observed := map[string]string{
		"wap_clan_setting":      "DE8758FFB61CE8B29745098D048DE54EB5ADC960E8347CCCC4F1215E49EA7D29",
		"wap_clan_list":         "1AA703854984AD0FB843842907D9AB6A0E42024CC717BC7B4D98F81F310B24DD",
		"wap_clan_user":         "6BA45579E41BA495C86BF9CABA8068216AAF9AC92477FA8AFDBEF69BDE49000E",
		"wap_clan_request":      "877B5CD35006297699457181F13567EDA6E1A4D369802277C055C362DAEB40E6",
		"wap_clan_user_view":    "6E5CD8A7AE08B23602C61A7C4769CA57A4480EB7444C64A5CBC482552992D4D8",
		"wap_clan_request_view": "77910E87F92860652AF4E7D1662C330F69768B0C06A86AD4DEB2EEB326AF927E",
		"wap_clan_pk":           "BF51BCEB30462379C1681853A9DC36380AC907ACD29EF775CDA8D9DAD41C2394",
		"wap_clan_pk_message":   "21D6F8562BA92C5CE3A0E29780349AAA1EB0A9884B00559142E9538BF1DF92B0",
		"wap2_games_config":     "2BB4F3D6A211FDC5E91E743051B9372A53E3A96DA4EC08AEA7B356EBB09E373A",
		"fcount":                "54F3446BDB7E587F8340AB6A772D4E9F4AE6CBB0E6D1B122DBACB307A4CA3A69",
	}
	pins := repository.NativeClanSchemaPins{Objects: map[string][32]byte{}}
	for name, encoded := range observed {
		decoded, err := hex.DecodeString(encoded)
		if err != nil || len(decoded) != 32 {
			return repository.NativeClanSchemaPins{}, errors.Join(httpapp.ErrNativeClanRuntime, err)
		}
		var pin [32]byte
		copy(pin[:], decoded)
		pins.Objects[name] = pin
	}
	// wap_clan_pk_view was actually absent (1146), not an empty known view.
	return pins, nil
}

func nativeAccountClanRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, users repository.Users, visits *httpapp.NativeMemberVisitExecutor, gate auth.NativeMemberPasswordGate, now func() time.Time, games *nativeAccountGamesDirectoryRegistrar) (*nativeAccountClanRegistrar, error) {
	if games == nil {
		return nil, nil
	}
	if games.service == nil || games.service.Presentation == nil || games.service.ModuleTargets == nil {
		return nil, httpapp.ErrNativeClanRuntime
	}
	pins, err := nativeAccountClanCapturedSchema(pool)
	if err != nil {
		return nil, err
	}
	owner := &nativeAccountClanRegistrar{games: games}
	service, err := httpapp.NewNativeClanServiceWithRuntime(httpapp.NativeClanRuntimeConfig{
		Pages: pages, Sessions: sessions, Pool: pool, Users: users, CapturedSchema: pins,
		Presentation: games.service.Presentation, Modules: games.service.ModuleTargets,
		Controls: owner, Visits: visits, Gate: gate, Now: now,
	})
	if err != nil {
		return nil, err
	}
	owner.service = service
	games.clan = owner
	return owner, nil
}

var nativeAccountClanPages = map[string]frontend.ClanPageKind{
	"index": frontend.ClanIndex, "info": frontend.ClanInfo, "main": frontend.ClanMain,
	"book_list": frontend.ClanList, "Book_List": frontend.ClanList, "my": frontend.ClanHome,
	"myinfo": frontend.ClanProfile, "rule": frontend.ClanRule, "app": frontend.ClanApp,
	"addclan": frontend.ClanCreate, "addClan": frontend.ClanCreate,
	"joinclan": frontend.ClanJoin, "joinClan": frontend.ClanJoin,
	"setclan": frontend.ClanSetup, "setClan": frontend.ClanSetup, "showadmin": frontend.ClanAdmins,
	"user_list": frontend.ClanMembers, "user_List": frontend.ClanMembers,
	"user_join_list": frontend.ClanRequests, "user_join_List": frontend.ClanRequests,
	"user_del": frontend.ClanDeleteMember, "user_del_clan": frontend.ClanDissolve, "user_out": frontend.ClanQuit,
	"user_pk_list": frontend.ClanArena, "user_pk_List": frontend.ClanArena,
	"user_pk_chat": frontend.ClanArenaChat, "chat_list": frontend.ClanChat,
	"chat_list_add": frontend.ClanPrivateChat, "chat_list_del": frontend.ClanDeleteChat,
	"attack": frontend.ClanAttack, "buymember": frontend.ClanBuyMembers, "buyMember": frontend.ClanBuyMembers,
	"buypower": frontend.ClanBuyPower, "buypoweradmin": frontend.ClanBuyAdminPower, "buyPowerAdmin": frontend.ClanBuyAdminPower,
	"classconfigall": frontend.ClanConfig, "ClassConfigAll": frontend.ClanConfig, "classconfigALL": frontend.ClanConfig,
}

func nativeAccountClanMethod(method, path string) bool {
	if !strings.HasPrefix(path, "/clan/") || !strings.HasSuffix(path, ".html") {
		return false
	}
	kind, exists := nativeAccountClanPages[strings.TrimSuffix(strings.TrimPrefix(path, "/clan/"), ".html")]
	if !exists {
		return false
	}
	if method == http.MethodGet {
		return true
	}
	if method != http.MethodPost {
		return false
	}
	switch kind {
	case frontend.ClanCreate, frontend.ClanJoin, frontend.ClanSetup, frontend.ClanDissolve,
		frontend.ClanDeleteMember, frontend.ClanQuit, frontend.ClanArenaChat, frontend.ClanChat,
		frontend.ClanPrivateChat, frontend.ClanBuyMembers, frontend.ClanBuyPower,
		frontend.ClanBuyAdminPower, frontend.ClanConfig:
		return true
	default:
		return false
	}
}

func (r *nativeAccountClanRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.service == nil || r.games == nil || engine == nil || engine.BasePath() != "/" || r.engine != nil || !r.games.active() || r.games.engine != engine {
		return httpapp.ErrNativeClanRuntime
	}
	front, err := frontend.NewClanFrontend(r.service)
	if err != nil {
		return err
	}
	scratch := gin.New()
	for _, route := range engine.Routes() {
		if strings.HasPrefix(route.Path, "/clan/") {
			return errors.New("Clan native HTML route already owned")
		}
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	if err = front.RegisterNativeRoutes(scratch); err != nil {
		return err
	}
	var batch []gin.RouteInfo
	for _, route := range scratch.Routes() {
		if strings.HasPrefix(route.Path, "/clan/") {
			if route.HandlerFunc == nil || !nativeAccountClanMethod(route.Method, route.Path) {
				return httpapp.ErrNativeClanRuntime
			}
			batch = append(batch, route)
		}
	}
	if len(batch) != 58 {
		return errors.New("Clan expected 38 original HTML GET and 20 continuation POST handlers")
	}
	for _, route := range batch {
		engine.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	r.engine, r.handlers = engine, map[string]uintptr{}
	for _, route := range engine.Routes() {
		if nativeAccountClanMethod(route.Method, route.Path) && route.HandlerFunc != nil {
			r.handlers[route.Method+" "+route.Path] = reflect.ValueOf(route.HandlerFunc).Pointer()
		}
	}
	if !r.active() {
		return httpapp.ErrNativeClanRuntime
	}
	return nil
}

func (r *nativeAccountClanRegistrar) active() bool {
	if r == nil || r.service == nil || r.engine == nil || len(r.handlers) != 58 || r.games == nil || !r.games.active() || r.games.engine != r.engine || r.games.clan != r || r.service.Controls != r {
		return false
	}
	found := 0
	for _, route := range r.engine.Routes() {
		if nativeAccountClanMethod(route.Method, route.Path) {
			if route.HandlerFunc == nil || r.handlers[route.Method+" "+route.Path] != reflect.ValueOf(route.HandlerFunc).Pointer() {
				return false
			}
			found++
		}
	}
	return found == 58
}

func (r *nativeAccountClanRegistrar) OriginalGamesControlInstalled(method, path string) bool {
	if !r.active() {
		return false
	}
	if strings.HasPrefix(path, "/clan/") {
		if !nativeAccountClanMethod(method, path) {
			return false
		}
		kind := nativeAccountClanPages[strings.TrimSuffix(strings.TrimPrefix(path, "/clan/"), ".html")]
		if (kind == frontend.ClanArena || kind == frontend.ClanAttack) && r.service.Store.Schema.Objects["wap_clan_pk_view"] == ([32]byte{}) {
			return false
		}
	}
	for _, route := range r.engine.Routes() {
		if route.Method == method && route.Path == path && route.HandlerFunc != nil {
			return true
		}
	}
	return false
}

type nativeAccountClanHomepageTargets struct {
	Owner    *nativeAccountClanRegistrar
	Upstream httpapp.NativeHomepageModuleTargetSource
}

func (s nativeAccountClanHomepageTargets) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	if ctx == nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(raw, "\\\r\n\x00") {
		return "", httpapp.ErrNativeHomepagePending
	}
	path := strings.ToLower(strings.TrimPrefix(u.Path, "/"))
	if path != "clan/index.aspx" && path != "clan/index.html" {
		if s.Upstream == nil {
			return "", httpapp.ErrNativeHomepagePending
		}
		return s.Upstream.ResolveNativeHomepageModuleTarget(ctx, raw, page)
	}
	if s.Owner == nil || !s.Owner.OriginalGamesControlInstalled(http.MethodGet, "/clan/index.html") {
		return "", httpapp.ErrNativeHomepagePending
	}
	query, err := nativeAccountGamesModuleQuery(u.RawQuery, page)
	if err != nil {
		return "", err
	}
	return frontend.NativePageURL("/clan/index.html?" + query.Encode())
}
