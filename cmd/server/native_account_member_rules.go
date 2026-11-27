package main

import (
	"context"
	"errors"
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

type nativeAccountMemberRulesRegistrar struct {
	front      *frontend.MemberRulesFrontend
	engine     *gin.Engine
	handlers   map[string]uintptr
	formatting httpapp.NativeMemberRulesFormatting
}

func nativeAccountMemberRulesRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, users repository.Users, now func() time.Time) (*nativeAccountMemberRulesRegistrar, error) {
	if sessions == nil {
		return nil, errors.New("member rules require the actual session store")
	}
	formatting, err := httpapp.NewNativeMemberRulesFormatting(users, pages, now)
	if err != nil {
		return nil, err
	}
	r := &nativeAccountMemberRulesRegistrar{formatting: formatting}
	service := httpapp.NativeMemberRulesService{Pages: pages, Sessions: sessions,
		Store: repository.NativeMemberRulesRepository{Users: users}, Formatting: formatting, Capabilities: r}
	r.front, err = frontend.NewMemberRulesFrontend(service, service, service)
	if err != nil {
		return nil, err
	}
	return r, nil
}

var nativeAccountMemberRulesPaths = []string{frontend.MemberTimeRulesPath, frontend.MemberLevelRulesPath, frontend.MemberMedalRulesPath}

func (r *nativeAccountMemberRulesRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.front == nil || engine == nil || r.engine != nil {
		return errors.New("member rules require three real services and one final engine")
	}
	if err := registerNativeAccountFrontendFamily(engine, r.front); err != nil {
		return err
	}
	handlers := map[string]uintptr{}
	for _, path := range nativeAccountMemberRulesPaths {
		for _, route := range engine.Routes() {
			if route.Path != path {
				continue
			}
			if route.Method != http.MethodGet || route.HandlerFunc == nil || handlers[path] != 0 {
				return errors.New("member rules route ownership differs")
			}
			handlers[path] = reflect.ValueOf(route.HandlerFunc).Pointer()
		}
		if handlers[path] == 0 {
			return errors.New("member rules route was not installed")
		}
	}
	r.handlers, r.engine = handlers, engine
	return nil
}

func (r *nativeAccountMemberRulesRegistrar) active() bool {
	if r == nil || r.engine == nil || len(r.handlers) != 3 {
		return false
	}
	for _, path := range nativeAccountMemberRulesPaths {
		count := 0
		for _, route := range r.engine.Routes() {
			if route.Path != path {
				continue
			}
			if route.Method != http.MethodGet || route.HandlerFunc == nil || reflect.ValueOf(route.HandlerFunc).Pointer() != r.handlers[path] {
				return false
			}
			count++
		}
		if count != 1 {
			return false
		}
	}
	return true
}

func (r *nativeAccountMemberRulesRegistrar) NativeMemberRulesTargetInstalled(ctx context.Context, path string) (bool, error) {
	if ctx == nil {
		return false, httpapp.ErrNativeMemberRulesFormatting
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !r.active() {
		return false, nil
	}
	count := 0
	for _, route := range r.engine.Routes() {
		if route.Path == path && route.Method == http.MethodGet && route.HandlerFunc != nil {
			count++
		}
	}
	return count == 1, nil
}

func nativeAccountMemberRulePath(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimPrefix(raw, "/")) {
	case "bbs/totimeinfo.aspx", "bbs/totimeinfo.html":
		return frontend.MemberTimeRulesPath, true
	case "bbs/tolvlinfo.aspx", "bbs/tolvlinfo.html":
		return frontend.MemberLevelRulesPath, true
	case "bbs/toxunzhanginfo.aspx", "bbs/toxunzhanginfo.html":
		return frontend.MemberMedalRulesPath, true
	}
	return "", false
}

type nativeAccountMemberRulesHomepageTargets struct {
	Rules    **nativeAccountMemberRulesRegistrar
	Upstream httpapp.NativeHomepageModuleTargetSource
}

func (s nativeAccountMemberRulesHomepageTargets) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(raw, "\\\r\n\x00") {
		return "", httpapp.ErrNativeHomepagePending
	}
	path, owned := nativeAccountMemberRulePath(u.Path)
	if !owned {
		if s.Upstream == nil {
			return "", httpapp.ErrNativeHomepagePending
		}
		return s.Upstream.ResolveNativeHomepageModuleTarget(ctx, raw, page)
	}
	if ctx == nil || s.Rules == nil || *s.Rules == nil || !(*s.Rules).active() {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	site, err := strconv.ParseInt(page.SiteID, 10, 64)
	if err != nil || site <= 0 {
		return "", httpapp.ErrNativeHomepagePending
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", err
	}
	for key, values := range q {
		if len(values) != 1 || key != "siteid" && key != "classid" && key != "sid" && key != "backurl" {
			return "", httpapp.ErrNativeHomepagePending
		}
	}
	if q.Has("siteid") && q.Get("siteid") != page.SiteID || q.Has("classid") && q.Get("classid") != page.ClassID || q.Has("sid") && (page.SID == "" || q.Get("sid") != page.SID) {
		return "", httpapp.ErrNativeHomepagePending
	}
	q.Set("siteid", page.SiteID)
	u.Path, u.RawPath, u.RawQuery = path, "", q.Encode()
	if _, err := frontend.NativePageURL(u.String()); err != nil {
		return "", err
	}
	return u.String(), nil
}

type nativeAccountMemberRulesMyFileTargets struct {
	Rules    **nativeAccountMemberRulesRegistrar
	Upstream httpapp.NativeMyFileTargetSource
}

func (s nativeAccountMemberRulesMyFileTargets) ResolveNativeMyFileTarget(ctx context.Context, request httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	path := ""
	switch request.Key {
	case "level-rules":
		path = frontend.MemberLevelRulesPath
	case "medal-rules":
		path = frontend.MemberMedalRulesPath
	case "online-time":
		path = frontend.MemberTimeRulesPath
	default:
		if s.Upstream == nil {
			return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
		}
		return s.Upstream.ResolveNativeMyFileTarget(ctx, request)
	}
	if ctx == nil || request.SiteID <= 0 || request.UserID <= 0 || len(request.Parameters) != 1 || len(request.Parameters["siteid"]) != 1 || request.Parameters.Get("siteid") != strconv.FormatInt(request.SiteID, 10) {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	if err := ctx.Err(); err != nil {
		return httpapp.NativeMyFileResolvedTarget{}, err
	}
	if s.Rules == nil || *s.Rules == nil || !(*s.Rules).active() {
		return httpapp.NativeMyFileResolvedTarget{PendingReason: "member rules are not installed"}, nil
	}
	return httpapp.NativeMyFileResolvedTarget{URL: path + "?" + request.Parameters.Encode()}, nil
}

type nativeAccountMemberRulesMoneyService struct {
	Base  frontend.MoneyRulesPageService
	Rules **nativeAccountMemberRulesRegistrar
}

func nativeAccountHomepageRankRulesWithMemberRulesRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, rules **nativeAccountMemberRulesRegistrar) (*nativeAccountHomepageRankRulesRegistrar, error) {
	if sessions == nil || pool.ReadDB == nil || pool.CommandDB == nil || pool.Timeout <= 0 || rules == nil || *rules == nil {
		return nil, errors.New("rank/currency rules require configured pools and the real member-rule services")
	}
	base := httpapp.NativeHomepageRankRulesService{Pages: pages, Sessions: sessions, Ranking: repository.NativeBookRankRepository{Pool: pool}, ProfileRouteEnabled: true, PostsRouteEnabled: true, RepliesRouteEnabled: false}
	return newNativeAccountHomepageRankRulesRegistrar(base, nativeAccountMemberRulesMoneyService{Base: base, Rules: rules})
}

func (s nativeAccountMemberRulesMoneyService) LoadMoneyRulesPage(ctx context.Context, request *http.Request) (frontend.MoneyRulesResult, error) {
	if s.Base == nil {
		return frontend.MoneyRulesResult{}, httpapp.ErrNativeHomepageRankRules
	}
	result, err := s.Base.LoadMoneyRulesPage(ctx, request)
	if err != nil || result.RedirectURL != "" || result.View.Outcome != frontend.RankRulesReady || s.Rules == nil || *s.Rules == nil {
		return result, err
	}
	paths := map[string]string{"time": frontend.MemberTimeRulesPath, "level": frontend.MemberLevelRulesPath, "medals": frontend.MemberMedalRulesPath, "group": "/bbs/togroupinfo.html"}
	for i := range result.View.Related {
		link := &result.View.Related[i]
		installed, e := (*s.Rules).NativeMemberRulesTargetInstalled(ctx, paths[link.Key])
		if e != nil {
			return frontend.MoneyRulesResult{}, e
		}
		if installed {
			link.URL, link.PendingReason = paths[link.Key]+"?"+url.Values{"siteid": {result.View.SiteID}, "backurl": {result.View.Return.URL}}.Encode(), ""
		}
	}
	if err := frontend.ValidateMoneyRulesView(result.View); err != nil {
		return frontend.MoneyRulesResult{}, err
	}
	return result, nil
}
