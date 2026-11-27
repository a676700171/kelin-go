package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

type nativeAccountGroupBuyRegistrar struct {
	routes     httpapp.NativeGroupBuyRoutes
	engine     *gin.Engine
	get, post  uintptr
	returnPage *nativeAccountGroupInfoRegistrar
}

func nativeAccountGroupBuyRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, visits *httpapp.NativeMemberVisitExecutor, pool repository.NativeAdminDirectPool, replies *httpapp.NativeForumReplyService, now func() time.Time, renderer func(context.Context, httpapp.NativeGroupBuyPageView) ([]byte, error)) (*nativeAccountGroupBuyRegistrar, error) {
	if renderer == nil {
		return nil, nil
	}
	if sessions == nil || visits == nil || now == nil || replies == nil || pages.Application == nil || pool.ReadDB == nil || pool.CommandDB == nil || pool.Timeout <= 0 {
		return nil, errors.New("native group purchase requires configured pages, session, Visit and pools")
	}
	elapsed, ok := replies.Storage.(repository.NativeForumReplyRepository)
	if !ok || elapsed.Pool.ReadDB != pool.ReadDB || elapsed.Pool.CommandDB != pool.CommandDB || elapsed.Pool.Binding != pool.Binding || elapsed.Pool.Timeout != pool.Timeout || len(elapsed.Schema) == 0 {
		return nil, errors.New("native group purchase requires the actual captured reply elapsed repository on the same pools")
	}
	service := httpapp.NativeGroupBuyService{Pages: pages, Sessions: sessions, Visits: visits, Now: now,
		Storage: repository.NativeGroupBuyRepository{Pool: pool, Elapsed: elapsed}}
	r := &nativeAccountGroupBuyRegistrar{routes: httpapp.NativeGroupBuyRoutes{Service: service}}
	r.routes.Render = func(ctx context.Context, view httpapp.NativeGroupBuyPageView) ([]byte, error) {
		return renderer(context.WithValue(ctx, nativeAccountGroupPresentationContextKey{}, nativeAccountGroupPresentationControls{purchase: r, info: r.returnPage}), view)
	}
	return r, nil
}

// Build the sealed registrar's real handlers first, then prove the entire route
// tree can accept both before modifying the final engine or publishing targets.
func nativeAccountGroupPurchasePreflight(engine *gin.Engine, routes httpapp.NativeRouteRegistrar, path string) (pair []gin.RouteInfo, err error) {
	if engine == nil || engine.BasePath() != "/" {
		return nil, errors.New("native group purchase requires the final root engine")
	}
	defer func() {
		if cause := recover(); cause != nil {
			pair = nil
			err = fmt.Errorf("native group purchase route preflight failed: %v", cause)
		}
	}()
	candidate := gin.New()
	if err = routes.RegisterNativeRoutes(candidate); err != nil {
		return nil, err
	}
	pair = candidate.Routes()
	if len(pair) != 2 {
		return nil, errors.New("native group purchase registrar must own exactly GET and POST")
	}
	scratch := gin.New()
	for _, route := range engine.Routes() {
		if route.Path == path {
			return nil, errors.New("native group purchase path already has a route owner")
		}
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	for _, route := range pair {
		if route.Path != path || route.HandlerFunc == nil || route.Method != http.MethodGet && route.Method != http.MethodPost {
			return nil, errors.New("native group purchase registrar installed an unexpected handler")
		}
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	return pair, nil
}

func (r *nativeAccountGroupBuyRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.engine != nil {
		return errors.New("native group purchase registrar is nil or already installed")
	}
	if r.returnPage == nil || !r.returnPage.active() || r.returnPage.engine != engine {
		return errors.New("native group purchase requires the real return GET/POST pair on the same engine")
	}
	pair, err := nativeAccountGroupPurchasePreflight(engine, r.routes, httpapp.NativeGroupBuyPath)
	if err != nil {
		return err
	}
	for _, route := range pair {
		engine.Handle(route.Method, route.Path, route.HandlerFunc)
		pointer := reflect.ValueOf(route.HandlerFunc).Pointer()
		if route.Method == http.MethodGet {
			r.get = pointer
		} else {
			r.post = pointer
		}
	}
	r.engine = engine
	if !r.active() {
		return errors.New("native group purchase real GET/POST pair was not installed")
	}
	return nil
}

func (r *nativeAccountGroupBuyRegistrar) active() bool {
	if r == nil || r.engine == nil || r.routes.Render == nil || r.get == 0 || r.post == 0 || r.returnPage == nil || !r.returnPage.active() || r.returnPage.engine != r.engine {
		return false
	}
	get, post := 0, 0
	for _, route := range r.engine.Routes() {
		if route.Path != httpapp.NativeGroupBuyPath {
			continue
		}
		if route.HandlerFunc == nil {
			return false
		}
		pointer := reflect.ValueOf(route.HandlerFunc).Pointer()
		switch route.Method {
		case http.MethodGet:
			if pointer != r.get {
				return false
			}
			get++
		case http.MethodPost:
			if pointer != r.post {
				return false
			}
			post++
		default:
			return false
		}
	}
	return get == 1 && post == 1
}

type nativeAccountGroupInfoRegistrar struct {
	routes       httpapp.NativeGroupInfoRoutes
	engine       *gin.Engine
	get, post    uintptr
	purchasePage *nativeAccountGroupBuyRegistrar
}

func nativeAccountGroupInfoRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, renderer func(context.Context, httpapp.NativeGroupInfoPageView) ([]byte, error)) (*nativeAccountGroupInfoRegistrar, error) {
	if renderer == nil {
		return nil, nil
	}
	if sessions == nil || pages.Application == nil || pool.ReadDB == nil || pool.Timeout <= 0 {
		return nil, errors.New("native group return requires configured pages, session and direct read pool")
	}
	service := httpapp.NativeGroupInfoService{Pages: pages, Sessions: sessions, Storage: repository.NativeGroupInfoRepository{Pool: pool}}
	r := &nativeAccountGroupInfoRegistrar{routes: httpapp.NativeGroupInfoRoutes{Service: service}}
	r.routes.Render = func(ctx context.Context, view httpapp.NativeGroupInfoPageView) ([]byte, error) {
		return renderer(context.WithValue(ctx, nativeAccountGroupPresentationContextKey{}, nativeAccountGroupPresentationControls{purchase: r.purchasePage, info: r}), view)
	}
	return r, nil
}

func (r *nativeAccountGroupInfoRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.engine != nil {
		return errors.New("native group return registrar is nil or already installed")
	}
	pair, err := nativeAccountGroupPurchasePreflight(engine, r.routes, httpapp.NativeGroupInfoPath)
	if err != nil {
		return err
	}
	for _, route := range pair {
		engine.Handle(route.Method, route.Path, route.HandlerFunc)
		pointer := reflect.ValueOf(route.HandlerFunc).Pointer()
		if route.Method == http.MethodGet {
			r.get = pointer
		} else {
			r.post = pointer
		}
	}
	r.engine = engine
	if !r.active() {
		return errors.New("native group return real GET/POST pair was not installed")
	}
	return nil
}

func (r *nativeAccountGroupInfoRegistrar) active() bool {
	if r == nil || r.engine == nil || r.routes.Render == nil || r.get == 0 || r.post == 0 {
		return false
	}
	get, post := 0, 0
	for _, route := range r.engine.Routes() {
		if route.Path != httpapp.NativeGroupInfoPath {
			continue
		}
		if route.HandlerFunc == nil {
			return false
		}
		pointer := reflect.ValueOf(route.HandlerFunc).Pointer()
		switch route.Method {
		case http.MethodGet:
			if pointer != r.get {
				return false
			}
			get++
		case http.MethodPost:
			if pointer != r.post {
				return false
			}
			post++
		default:
			return false
		}
	}
	return get == 1 && post == 1
}

type nativeAccountGroupPresentationContextKey struct{}
type nativeAccountGroupPresentationControls struct {
	purchase *nativeAccountGroupBuyRegistrar
	info     *nativeAccountGroupInfoRegistrar
}

// Presentation-only: authorization remains entirely in each real page service.
// The main registrar binds this context only while invoking its real renderer.
func nativeAccountGroupPresentationTargetInstalled(ctx context.Context, path string) bool {
	if ctx == nil {
		return false
	}
	control, ok := ctx.Value(nativeAccountGroupPresentationContextKey{}).(nativeAccountGroupPresentationControls)
	if !ok || control.info == nil || !control.info.active() {
		return false
	}
	switch path {
	case httpapp.NativeGroupBuyPath:
		return control.purchase != nil && control.purchase.active() && control.purchase.engine == control.info.engine
	case httpapp.NativeGroupInfoPath:
		return true
	}
	u, err := url.Parse(path)
	if err != nil || u.Path != path || !strings.HasPrefix(path, "/") || !strings.HasSuffix(path, ".html") || strings.ContainsAny(path, "\\\r\n\x00") {
		return false
	}
	get := 0
	for _, route := range control.info.engine.Routes() {
		if route.Path == path && route.Method == http.MethodGet && route.HandlerFunc != nil {
			get++
		}
	}
	return get == 1
}

func nativeAccountGroupBuyPath(path string) bool {
	switch strings.ToLower(strings.TrimPrefix(path, "/")) {
	case "bbs/togroupbuy.aspx", "bbs/togroupbuy.html":
		return true
	}
	return false
}

func (r *nativeAccountGroupBuyRegistrar) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	if ctx == nil || !r.active() {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(raw, "\\\r\n\x00") || !nativeAccountGroupBuyPath(u.Path) {
		return "", httpapp.ErrNativeHomepagePending
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	canonical := url.Values{}
	for key, values := range query {
		name := strings.ToLower(key)
		if len(values) != 1 || canonical.Has(name) || name != "siteid" && name != "classid" && name != "toid" && name != "sid" {
			return "", httpapp.ErrNativeHomepagePending
		}
		canonical[name] = []string{values[0]}
	}
	site, siteErr := strconv.ParseInt(page.SiteID, 10, 64)
	class, classErr := strconv.ParseInt(canonical.Get("classid"), 10, 64)
	if siteErr != nil || site <= 0 || canonical.Get("siteid") != page.SiteID || classErr != nil || class < 0 {
		return "", httpapp.ErrNativeHomepagePending
	}
	// Captured WML311 explicitly targets class 0 from homepage class 910.
	// Preserve that destination and the four stored IDs, never infer a class.
	switch canonical.Get("toid") {
	case "102", "104", "105", "106":
	default:
		return "", httpapp.ErrNativeHomepagePending
	}
	if sid := canonical.Get("sid"); sid != "" {
		if page.Navigation == nil || page.Navigation.State != frontend.NativeAccountMember || page.SID == "" || sid != page.SID {
			return "", httpapp.ErrNativeHomepagePending
		}
	} else {
		for key := range query {
			if strings.EqualFold(key, "sid") {
				delete(query, key)
			}
		}
	}
	u.Path, u.RawPath, u.RawQuery = httpapp.NativeGroupBuyPath, "", query.Encode()
	if _, err := frontend.NativePageURL(u.String()); err != nil {
		return "", err
	}
	return u.String(), nil
}

type nativeAccountCombinedPurchaseHomepageTargets struct {
	Upstream httpapp.NativeHomepageModuleTargetSource
	Purchase *nativeAccountGroupBuyRegistrar
}

func (s nativeAccountCombinedPurchaseHomepageTargets) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err == nil && nativeAccountGroupBuyPath(u.Path) {
		return s.Purchase.ResolveNativeHomepageModuleTarget(ctx, raw, page)
	}
	if s.Upstream == nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	return s.Upstream.ResolveNativeHomepageModuleTarget(ctx, raw, page)
}
