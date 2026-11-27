package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Created before shared Pages/Targets, configured once after the real gate and
// pools exist, and registered after the real profile family on the same engine.
type nativeAccountMemberMessageRegistrar struct {
	service    httpapp.NativeMemberMessageService
	engine     *gin.Engine
	configured bool
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountMemberMessageRegistrar)(nil)

func nativeAccountMessageClock(now func() time.Time) func() (time.Time, error) {
	return func() (time.Time, error) {
		if now == nil {
			return time.Time{}, auth.ErrNativeMemberMessage
		}
		at := now().In(legacy.Shanghai())
		if at.Year() < 1 || at.Year() > 9999 {
			return time.Time{}, auth.ErrNativeMemberMessage
		}
		return at, nil
	}
}

func (r *nativeAccountMemberMessageRegistrar) configure(ctx context.Context, pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, visits *httpapp.NativeMemberVisitExecutor, pool repository.NativeAdminDirectPool, gate auth.NativeMemberPasswordGate, siteRoot *os.Root, now func() time.Time) (repository.NativeMemberMessageOptionalSchema, error) {
	var optional repository.NativeMemberMessageOptionalSchema
	if r == nil || r.configured || r.engine != nil || ctx == nil || sessions == nil || visits == nil || now == nil ||
		pages.Profiles == nil || pages.Settings == nil || pages.Application == nil || pages.Prelude == nil ||
		gate.Now == nil || gate.CheckCode == nil || gate.PasswordPromptDisabled == nil {
		return optional, auth.ErrNativeMemberMessage
	}
	if err := ctx.Err(); err != nil {
		return optional, err
	}
	service := httpapp.NativeMemberMessageService{
		Pages: pages, Sessions: sessions, Visits: visits, PasswordGate: gate,
		StaticFiles: siteRoot, HTTPStart: legacy.TextFromString("/"), Now: nativeAccountMessageClock(now),
	}
	service, optional, err := bindNativeMemberMessageSources(ctx, service, pool)
	if err != nil {
		return optional, err
	}
	// StaticFiles may be nil for plain messages. Only an actual readhtm use
	// reaches the missing file-root dependency; the resource pack is not a root.
	r.service, r.configured = service, true
	return optional, nil
}

func nativeAccountMessageOptionalLog(optional repository.NativeMemberMessageOptionalSchema) {
	if optional.CodeError != nil {
		slog.Warn("native message optional code source unavailable", "error", optional.CodeError)
	}
	if optional.UAError != nil {
		slog.Warn("native message optional UA source unavailable", "error", optional.UAError)
	}
}

func nativeAccountMessageRoutePair(engine *gin.Engine, path string) bool {
	if engine == nil {
		return false
	}
	get, post := false, false
	for _, route := range engine.Routes() {
		if route.Path == path {
			get = get || route.Method == http.MethodGet
			post = post || route.Method == http.MethodPost
		}
	}
	return get && post
}

func (r *nativeAccountMemberMessageRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || !r.configured || r.engine != nil || engine == nil ||
		!nativeAccountMessageRoutePair(engine, frontend.MemberUserInfoPath) {
		return errors.New("native messages require the actual previously registered UserInfo GET/POST pair on the same engine")
	}
	service := r.service
	service.ProfileURL = func(site, actor, back string) (string, error) {
		return nativeAccountMessageProfileURL(engine, site, actor, back)
	}
	front, err := httpapp.NewNativeMemberMessageFrontend(service)
	if err != nil {
		return err
	}
	if err := registerNativeAccountFrontendFamily(engine, front); err != nil {
		return err
	}
	for _, path := range []string{frontend.MemberMessageListPath, frontend.MemberMessageComposePath, frontend.MemberMessageDetailPath, frontend.MemberMessageDeletePath} {
		if !nativeAccountMessageRoutePair(engine, path) {
			return auth.ErrNativeMemberMessage
		}
	}
	r.service, r.engine = service, engine
	return nil
}

func nativeAccountMessageProfileURL(engine *gin.Engine, site, actor, back string) (string, error) {
	if !nativeAccountMessageRoutePair(engine, frontend.MemberUserInfoPath) ||
		!frontend.MemberMessageNumber(site, false) || !frontend.MemberMessageNumber(actor, false) {
		return "", auth.ErrNativeMemberMessage
	}
	if _, err := frontend.NativePageURL(back); err != nil {
		return "", err
	}
	u, err := url.Parse(back)
	if err != nil {
		return "", err
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != site {
		return "", errors.Join(err, auth.ErrNativeMemberMessage)
	}
	// The message producer subsequently validates this complete URL against
	// its admitted PageContext, including nested SID and native path boundaries.
	return frontend.MemberUserInfoPath + "?" + url.Values{"siteid": {site}, "touserid": {actor}, "backurl": {back}}.Encode(), nil
}

type nativeAccountMemberMessageTargets struct {
	Upstream httpapp.NativeMyFileTargetSource
	Messages *nativeAccountMemberMessageRegistrar
}

func (s nativeAccountMemberMessageTargets) ResolveNativeMyFileTarget(ctx context.Context, request httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	if ctx == nil || request.SiteID <= 0 || request.UserID <= 0 || request.Key == "" {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	if err := ctx.Err(); err != nil {
		return httpapp.NativeMyFileResolvedTarget{}, err
	}
	if request.Key != "mail" {
		if s.Upstream == nil {
			return httpapp.NativeMyFileResolvedTarget{PendingReason: "native target is not installed"}, nil
		}
		return s.Upstream.ResolveNativeMyFileTarget(ctx, request)
	}
	if s.Messages == nil || !nativeAccountMessageRoutePair(s.Messages.engine, frontend.MemberMessageListPath) {
		return httpapp.NativeMyFileResolvedTarget{PendingReason: "native message routes are not installed"}, nil
	}
	query := url.Values{}
	for key, values := range request.Parameters {
		if len(values) != 1 || key != "siteid" && key != "classid" && key != "types" && key != "backurl" {
			return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
		}
		query[key] = append([]string(nil), values...)
	}
	if query.Get("siteid") != strconv.FormatInt(request.SiteID, 10) || query.Get("types") != "0" ||
		!frontend.MemberMessageNumber(query.Get("classid"), true) {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	if class := query.Get("classid"); class != "0" && class != request.ClassID {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	target := frontend.MemberMessageListPath + "?" + query.Encode()
	if err := frontend.MemberMessageURL(target, frontend.PageContext{SiteID: query.Get("siteid"), ClassID: query.Get("classid")}, frontend.MemberMessageListPath); err != nil {
		return httpapp.NativeMyFileResolvedTarget{}, err
	}
	return httpapp.NativeMyFileResolvedTarget{URL: target}, nil
}
