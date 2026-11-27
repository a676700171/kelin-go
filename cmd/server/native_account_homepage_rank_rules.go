package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

type nativeAccountHomepageRankRulesRegistrar struct {
	rank   *frontend.BookRankFrontend
	rules  *frontend.MoneyRulesFrontend
	engine *gin.Engine
}

func nativeAccountHomepageRankRulesRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool) (*nativeAccountHomepageRankRulesRegistrar, error) {
	if sessions == nil || pool.ReadDB == nil || pool.CommandDB == nil || pool.Timeout <= 0 {
		return nil, errors.New("native homepage rank/rules require the configured session and direct pool")
	}
	service := httpapp.NativeHomepageRankRulesService{Pages: pages, Sessions: sessions,
		Ranking:             repository.NativeBookRankRepository{Pool: pool},
		ProfileRouteEnabled: true, PostsRouteEnabled: true, RepliesRouteEnabled: false}
	return newNativeAccountHomepageRankRulesRegistrar(service, service)
}

func newNativeAccountHomepageRankRulesRegistrar(rankService frontend.BookRankPageService, rulesService frontend.MoneyRulesPageService) (*nativeAccountHomepageRankRulesRegistrar, error) {
	rank, err := frontend.NewBookRankFrontend(rankService)
	if err != nil {
		return nil, err
	}
	rules, err := frontend.NewMoneyRulesFrontend(rulesService)
	if err != nil {
		return nil, err
	}
	return &nativeAccountHomepageRankRulesRegistrar{rank: rank, rules: rules}, nil
}

func (r *nativeAccountHomepageRankRulesRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.rank == nil || r.rules == nil || engine == nil || r.engine != nil ||
		!nativeAccountMessageRoutePair(engine, frontend.MemberUserInfoPath) ||
		!nativeAccountRankRulesGET(engine, frontend.BookListPath) {
		return errors.New("native rank/rules require the actual profile GET/POST pair and posts GET owner on the final engine")
	}
	if err := registerNativeAccountFrontendFamily(engine, r.rank); err != nil {
		return err
	}
	if err := registerNativeAccountFrontendFamily(engine, r.rules); err != nil {
		return err
	}
	if !nativeAccountRankRulesGET(engine, frontend.BookRankPath) || !nativeAccountRankRulesGET(engine, frontend.MoneyRulesPath) {
		return errors.New("native rank/rules GET routes were not installed")
	}
	// Publish capability only after both services' exact registration succeeds.
	r.engine = engine
	return nil
}

func nativeAccountRankRulesGET(engine *gin.Engine, path string) bool {
	if engine == nil {
		return false
	}
	count := 0
	for _, route := range engine.Routes() {
		if route.Path == path {
			if route.Method != http.MethodGet {
				return false
			}
			count++
		}
	}
	return count == 1
}

func (r *nativeAccountHomepageRankRulesRegistrar) active() bool {
	return r != nil && r.engine != nil && nativeAccountRankRulesGET(r.engine, frontend.BookRankPath) && nativeAccountRankRulesGET(r.engine, frontend.MoneyRulesPath)
}

func nativeAccountRankRulesPath(path string) (string, bool) {
	switch strings.ToLower(strings.TrimPrefix(path, "/")) {
	case "bbs/book_list_rank.aspx", "bbs/book_list_rank.html":
		return frontend.BookRankPath, true
	case "bbs/tomoneyinfo.aspx", "bbs/tomoneyinfo.html":
		return frontend.MoneyRulesPath, true
	}
	return "", false
}

func (r *nativeAccountHomepageRankRulesRegistrar) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	if ctx == nil || !r.active() {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(raw, "\\\r\n\x00") {
		return "", httpapp.ErrNativeHomepagePending
	}
	path, owned := nativeAccountRankRulesPath(u.Path)
	if !owned {
		return "", httpapp.ErrNativeHomepagePending
	}
	site, siteErr := strconv.ParseInt(page.SiteID, 10, 64)
	class, classErr := strconv.ParseInt(page.ClassID, 10, 64)
	if siteErr != nil || site <= 0 || classErr != nil || class < 0 {
		return "", httpapp.ErrNativeHomepagePending
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	allowed := map[string]bool{"siteid": true, "classid": true, "sid": true, "backurl": true}
	if path == frontend.BookRankPath {
		for _, key := range []string{"action", "stype", "getTotal", "page"} {
			allowed[key] = true
		}
	}
	for key, values := range query {
		if !allowed[key] || len(values) != 1 {
			return "", httpapp.ErrNativeHomepagePending
		}
	}
	for _, pair := range [][2]string{{"siteid", page.SiteID}, {"classid", page.ClassID}} {
		if values, exists := query[pair[0]]; exists && values[0] != pair[1] {
			return "", httpapp.ErrNativeHomepagePending
		}
		if _, exists := query[pair[0]]; !exists {
			query.Set(pair[0], pair[1])
		}
	}
	if values, exists := query["sid"]; exists && (page.Navigation == nil || page.Navigation.State != frontend.NativeAccountMember || page.SID == "" || values[0] != page.SID) {
		return "", httpapp.ErrNativeHomepagePending
	}
	if back := query.Get("backurl"); back != "" {
		parsed, err := url.Parse(back)
		if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil || parsed.Fragment != "" ||
			(parsed.Path != frontend.HomepagePath && parsed.Path != frontend.MyFilePath && parsed.Path != "/") {
			return "", httpapp.ErrNativeHomepagePending
		}
		backQuery, err := url.ParseQuery(parsed.RawQuery)
		if err != nil {
			return "", httpapp.ErrNativeHomepagePending
		}
		for key, values := range backQuery {
			if len(values) != 1 || (key != "siteid" && key != "classid" && key != "sid") {
				return "", httpapp.ErrNativeHomepagePending
			}
		}
		if backQuery.Get("siteid") != page.SiteID || backQuery.Has("sid") && (page.Navigation == nil || page.Navigation.State != frontend.NativeAccountMember || page.SID == "" || backQuery.Get("sid") != page.SID) {
			return "", httpapp.ErrNativeHomepagePending
		}
		if _, err := frontend.NativePageURL(back); err != nil {
			return "", err
		}
	}
	u.Path, u.RawPath, u.RawQuery = path, "", query.Encode()
	if _, err := frontend.NativePageURL(u.String()); err != nil {
		return "", err
	}
	return u.String(), nil
}

type nativeAccountHomepageRankRulesTargets struct {
	Owner    **nativeAccountHomepageRankRulesRegistrar
	Upstream httpapp.NativeMyFileTargetSource
}

func (s nativeAccountHomepageRankRulesTargets) ResolveNativeMyFileTarget(ctx context.Context, request httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	if request.Key != "money-rules" {
		if s.Upstream == nil {
			return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
		}
		return s.Upstream.ResolveNativeMyFileTarget(ctx, request)
	}
	if ctx == nil || request.SiteID <= 0 || request.UserID <= 0 {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	if err := ctx.Err(); err != nil {
		return httpapp.NativeMyFileResolvedTarget{}, err
	}
	if s.Owner == nil || *s.Owner == nil || !(*s.Owner).active() {
		return httpapp.NativeMyFileResolvedTarget{PendingReason: "native currency rules route is not installed"}, nil
	}
	if len(request.Parameters) != 1 || len(request.Parameters["siteid"]) != 1 || request.Parameters.Get("siteid") != strconv.FormatInt(request.SiteID, 10) {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	// Preserve the original money-rules menu's site-only query; no child/SID is invented.
	return httpapp.NativeMyFileResolvedTarget{URL: frontend.MoneyRulesPath + "?" + request.Parameters.Encode()}, nil
}
