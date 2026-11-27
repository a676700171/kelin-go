package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const nativeAlipayWAPPublicBaseEnvironment = "KELIN_ALIPAY_WEB_PUBLIC_BASE_URL"
const nativeAlipayWAPSettlementEnvironment = "KELIN_ALIPAY_WEB_VERIFIED_SETTLEMENT"

type nativeAccountAlipayWAPRegistrar struct {
	entry   *frontend.NativeAlipayWAPEntryFrontend
	service httpapp.NativeAlipayWAPService
	engine  *gin.Engine
}

func nativeAccountAlipayWAPOptions(base, enabled string) (string, bool, error) {
	if enabled != "" && enabled != "0" && enabled != "1" {
		return "", false, errors.New("native alipay WEB settlement flag must be explicitly 0 or 1")
	}
	if base == "" {
		if enabled == "1" {
			return "", false, errors.New("native alipay WEB requires a trusted configured public base URL before payment admission")
		}
		return "", false, nil
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
		u.Path != "/" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(base, "\\\r\n\t\x00 ") {
		return "", false, errors.New("native alipay WEB public base URL must be one configured canonical origin with trailing slash")
	}
	return base, enabled == "1", nil
}

func nativeAccountAlipayWAPProvider(store repository.NativeAlipayWAPRepository) auth.NativeAlipayWAPProvider {
	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 10 * time.Second,
		IdleConnTimeout: 30 * time.Second, ExpectContinueTimeout: time.Second,
		MaxIdleConns: 8, MaxIdleConnsPerHost: 2, MaxConnsPerHost: 2, MaxResponseHeaderBytes: 16 * 1024,
	}
	return auth.NativeAlipayWAPProvider{
		Credentials: store.AlipayWAPCredentials,
		Client: &http.Client{Transport: transport, Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		GatewayURL: "https://mapi.alipay.com/gateway.do", NotifyVerifyURL: "https://mapi.alipay.com/gateway.do",
	}
}

func nativeAccountAlipayWAPContent(pages httpapp.NativeMemberPages, now func() time.Time) func(context.Context, httpapp.NativeMemberAlbumContent) (string, error) {
	return func(ctx context.Context, in httpapp.NativeMemberAlbumContent) (string, error) {
		if ctx == nil || in.Site == nil || pages.Settings == nil || now == nil {
			return "", auth.ErrNativeAlipayWAP
		}
		filters := make([]legacy.Text, 3)
		for i, key := range []string{"KL_URL_FILTER", "KL_IMG_FILTER", "KL_Filter_All"} {
			value, err := pages.Settings.GetAppString(legacy.TextFromString(key))
			if err != nil {
				return "", err
			}
			filters[i] = value
		}
		parent := "0"
		if in.Class != nil {
			parent = strconv.FormatInt(in.Class.ParentID, 10)
		}
		language := ""
		parts := strings.Split(in.Site.Version, "|")
		if len(parts) > 1 {
			language = parts[1]
		}
		return httpapp.NativeMemberMessageOrdinaryContent(ctx, httpapp.NativeMemberMessageContentInput{
			Content: in.Content, SiteID: in.Context.SiteID, ClassID: in.Context.ClassID, ParentID: parent,
			SID: in.Context.SID, Ver: in.Ver, Lang: in.Context.Lang, DefaultLang: language,
			Path: in.Path, UserID: in.UserID, SiteVIP: in.Site.SiteVIP,
			URLFilter: filters[0], ImageFilter: filters[1], AllFilter: filters[2],
			Now: func() (time.Time, error) { return now().In(legacy.Shanghai()), nil },
		})
	}
}

func nativeAccountAlipayWAPRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, now func() time.Time) (*nativeAccountAlipayWAPRegistrar, error) {
	if sessions == nil || now == nil || pages.Settings == nil || pages.Application == nil || pages.Prelude == nil {
		return nil, auth.ErrNativeAlipayWAP
	}
	store := repository.NativeAlipayWAPRepository{Pool: pool}
	if err := store.ValidateNativeAlipayWAPConfiguration(); err != nil {
		return nil, err
	}
	base, settlement, err := nativeAccountAlipayWAPOptions(os.Getenv(nativeAlipayWAPPublicBaseEnvironment), os.Getenv(nativeAlipayWAPSettlementEnvironment))
	if err != nil {
		return nil, err
	}
	service := httpapp.NativeAlipayWAPService{Pages: pages, Sessions: sessions, Store: store,
		Provider: nativeAccountAlipayWAPProvider(store), PublicBaseURL: base, Now: now,
		Content: nativeAccountAlipayWAPContent(pages, now), VerifiedSettlementEnabled: settlement}
	entry, err := frontend.NewNativeAlipayWAPEntryFrontend(service)
	if err != nil {
		return nil, err
	}
	return &nativeAccountAlipayWAPRegistrar{entry: entry, service: service}, nil
}

func (r *nativeAccountAlipayWAPRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.entry == nil || engine == nil || r.engine != nil ||
		!nativeAccountMessageRoutePair(engine, frontend.LoginPath) || !nativeAccountMessageRoutePair(engine, frontend.MyFilePath) {
		return errors.New("native alipay WEB requires actual member login and myfile GET/POST owners on the final engine")
	}
	for _, path := range []string{frontend.NativeAlipayWAPEntryPath, frontend.NativeAlipayWAPEntryStylesheetPath, frontend.NativeAlipayWAPProcessingPath, httpapp.NativeAlipayWAPReturnResultPath} {
		for _, route := range engine.Routes() {
			if route.Path == path {
				return errors.New("native alipay WEB route already has an owner")
			}
		}
	}
	if err := registerNativeAccountFrontendFamily(engine, r.entry); err != nil {
		return err
	}
	if err := httpapp.RegisterNativeAlipayWAPBackendRoutes(engine, r.service); err != nil {
		return err
	}
	for _, path := range []string{frontend.NativeAlipayWAPEntryPath, frontend.NativeAlipayWAPEntryStylesheetPath, frontend.NativeAlipayWAPProcessingPath, httpapp.NativeAlipayWAPReturnResultPath} {
		if !nativeAccountRankRulesGET(engine, path) {
			return errors.New("native alipay WEB exact GET family did not register")
		}
	}
	r.engine = engine
	return nil
}

func (r *nativeAccountAlipayWAPRegistrar) active() bool {
	return r != nil && r.entry != nil && r.engine != nil && nativeAccountRankRulesGET(r.engine, frontend.NativeAlipayWAPEntryPath) && nativeAccountRankRulesGET(r.engine, frontend.NativeAlipayWAPEntryStylesheetPath) &&
		nativeAccountRankRulesGET(r.engine, frontend.NativeAlipayWAPProcessingPath) && nativeAccountRankRulesGET(r.engine, httpapp.NativeAlipayWAPReturnResultPath)
}

type nativeAccountAlipayWAPHomepageTargets struct {
	Routes   *nativeAccountAlipayWAPRegistrar
	Upstream httpapp.NativeHomepageModuleTargetSource
}

func (s nativeAccountAlipayWAPHomepageTargets) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if ctx == nil || err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || strings.ContainsAny(raw, "\\\r\n\x00") {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path := strings.ToLower(strings.TrimPrefix(u.Path, "/"))
	if path != "chinabank_wap/alipay_wap_web.aspx" && path != "chinabank_wap/alipay_wap_web.html" {
		if s.Upstream == nil {
			return "", httpapp.ErrNativeHomepagePending
		}
		return s.Upstream.ResolveNativeHomepageModuleTarget(ctx, raw, page)
	}
	if !s.Routes.active() {
		return "", httpapp.ErrNativeHomepagePending
	}
	site, err := strconv.ParseInt(page.SiteID, 10, 64)
	if err != nil || site <= 0 {
		return "", httpapp.ErrNativeHomepagePending
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	for key, values := range query {
		if len(values) != 1 || key != "siteid" || values[0] != page.SiteID {
			return "", httpapp.ErrNativeHomepagePending
		}
	}
	query.Set("siteid", page.SiteID)
	return frontend.NativeAlipayWAPEntryPath + "?" + query.Encode(), nil
}
