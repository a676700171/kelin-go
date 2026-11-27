package main

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

// Private to the composition package: each real child registrar must identify
// its own exact path and final engine, not a payment flag or arbitrary Gin route.
type nativeAccountSelBankWAPChildOwner interface {
	nativeSelBankWAPOwns(*gin.Engine, string) bool
}

type nativeAccountSelBankWAPRegistrar struct {
	front    *frontend.NativeSelBankWAPFrontend
	engine   *gin.Engine
	children []nativeAccountSelBankWAPChildOwner
}

func nativeAccountSelBankWAPRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, children ...nativeAccountSelBankWAPChildOwner) (*nativeAccountSelBankWAPRegistrar, error) {
	if sessions == nil || pages.Settings == nil || pages.Application == nil || pages.Prelude == nil {
		return nil, httpapp.ErrNativeSelBankWAPSource
	}
	r := &nativeAccountSelBankWAPRegistrar{children: slices.Clone(children)}
	front, err := frontend.NewNativeSelBankWAPFrontend(httpapp.NativeSelBankWAPService{Pages: pages, Sessions: sessions, Children: r})
	if err != nil {
		return nil, err
	}
	r.front = front
	return r, nil
}

func (r *nativeAccountSelBankWAPRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.front == nil || engine == nil || r.engine != nil ||
		!nativeAccountMessageRoutePair(engine, frontend.LoginPath) || !nativeAccountMessageRoutePair(engine, frontend.MyFilePath) {
		return errors.New("native selbank requires the real login and myfile owners on the final engine")
	}
	if err := r.front.RegisterNativeRoutes(engine); err != nil {
		return err
	}
	if !nativeAccountMessageRoutePair(engine, frontend.NativeSelBankWAPPath) || !nativeAccountRankRulesGET(engine, frontend.NativeSelBankWAPStylesheetPath) {
		return errors.New("native selbank exact route family did not register")
	}
	r.engine = engine
	return nil
}

func (r *nativeAccountSelBankWAPRegistrar) active() bool {
	return r != nil && r.front != nil && r.engine != nil &&
		nativeAccountMessageRoutePair(r.engine, frontend.NativeSelBankWAPPath) && nativeAccountRankRulesGET(r.engine, frontend.NativeSelBankWAPStylesheetPath)
}

func (r *nativeAccountSelBankWAPRegistrar) NativeSelBankWAPChildMounted(ctx context.Context, path string) (bool, error) {
	if ctx == nil {
		return false, httpapp.ErrNativeSelBankWAPSource
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	switch path {
	case "/chinabank_wap/alipay_wap_web.html", "/chinabank_wap/alipay_wap.html", "/chinabank_wap/myinfo.html", "/chinabank_wap/selfpay_wap.html":
	default:
		return false, httpapp.ErrNativeSelBankWAPSource
	}
	if !r.active() {
		return false, nil
	}
	for _, owner := range r.children {
		if owner != nil && owner.nativeSelBankWAPOwns(r.engine, path) && nativeAccountRankRulesGET(r.engine, path) {
			return true, nil
		}
	}
	return false, nil
}

type nativeAccountSelBankWAPMyFileTargets struct {
	Owner    **nativeAccountSelBankWAPRegistrar
	Upstream httpapp.NativeMyFileTargetSource
}

func (s nativeAccountSelBankWAPMyFileTargets) ResolveNativeMyFileTarget(ctx context.Context, request httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	if request.Key != "rmb-recharge" {
		if s.Upstream == nil {
			return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
		}
		return s.Upstream.ResolveNativeMyFileTarget(ctx, request)
	}
	if ctx == nil || request.SiteID <= 0 || request.UserID <= 0 || len(request.Parameters) != 1 ||
		len(request.Parameters["siteid"]) != 1 || request.Parameters.Get("siteid") != strconv.FormatInt(request.SiteID, 10) {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	if err := ctx.Err(); err != nil {
		return httpapp.NativeMyFileResolvedTarget{}, err
	}
	if s.Owner == nil || *s.Owner == nil || !(*s.Owner).active() {
		return httpapp.NativeMyFileResolvedTarget{PendingReason: "native recharge selector is not installed"}, nil
	}
	return httpapp.NativeMyFileResolvedTarget{URL: frontend.NativeSelBankWAPPath + "?" + request.Parameters.Encode()}, nil
}

type nativeAccountSelBankWAPHomepageTargets struct {
	Owner    **nativeAccountSelBankWAPRegistrar
	Upstream httpapp.NativeHomepageModuleTargetSource
}

func (s nativeAccountSelBankWAPHomepageTargets) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if ctx == nil || err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" ||
		u.RawPath != "" || u.Fragment != "" || u.ForceQuery || strings.ContainsAny(raw, "\\\r\n\x00") {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path := strings.ToLower(strings.TrimPrefix(u.Path, "/"))
	// This migrates stored source navigation only; no ASPX route is registered.
	if path != "chinabank_wap/selbank_wap.aspx" && path != "chinabank_wap/selbank_wap.html" {
		if s.Upstream == nil {
			return "", httpapp.ErrNativeHomepagePending
		}
		return s.Upstream.ResolveNativeHomepageModuleTarget(ctx, raw, page)
	}
	site, err := strconv.ParseInt(page.SiteID, 10, 64)
	if err != nil || site <= 0 || strconv.FormatInt(site, 10) != page.SiteID || s.Owner == nil || *s.Owner == nil || !(*s.Owner).active() {
		return "", httpapp.ErrNativeHomepagePending
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	for key, values := range query {
		if key != "siteid" || len(values) != 1 || values[0] != page.SiteID {
			return "", httpapp.ErrNativeHomepagePending
		}
	}
	query.Set("siteid", page.SiteID)
	return frontend.NativeSelBankWAPPath + "?" + query.Encode(), nil
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountSelBankWAPRegistrar)(nil)
var _ httpapp.NativeSelBankWAPChildSource = (*nativeAccountSelBankWAPRegistrar)(nil)
var _ httpapp.NativeMyFileTargetSource = nativeAccountSelBankWAPMyFileTargets{}
var _ httpapp.NativeHomepageModuleTargetSource = nativeAccountSelBankWAPHomepageTargets{}
