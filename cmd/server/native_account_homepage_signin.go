package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

type nativeAccountHomepageSigninRegistrar struct {
	front  *frontend.SigninFrontend
	engine *gin.Engine
}

func newNativeAccountHomepageSigninRegistrar(front *frontend.SigninFrontend) (*nativeAccountHomepageSigninRegistrar, error) {
	if front == nil {
		return nil, errors.New("native homepage signin requires its actual frontend")
	}
	return &nativeAccountHomepageSigninRegistrar{front: front}, nil
}

func nativeAccountHomepageSigninPair(engine *gin.Engine) bool {
	if engine == nil {
		return false
	}
	get, post := 0, 0
	for _, route := range engine.Routes() {
		if route.Path != frontend.SigninPath {
			continue
		}
		switch route.Method {
		case http.MethodGet:
			get++
		case http.MethodPost:
			post++
		default:
			return false
		}
	}
	return get == 1 && post == 1
}

func nativeAccountHomepageSigninTree(engine *gin.Engine) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("native signin route tree preflight failed: %v", cause)
		}
	}()
	scratch := gin.New()
	for _, route := range engine.Routes() {
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	group := scratch.Group(engine.BasePath())
	noop := func(*gin.Context) {}
	group.GET(frontend.SigninPath, noop)
	group.POST(frontend.SigninPath, noop)
	return nil
}

func (r *nativeAccountHomepageSigninRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.front == nil || engine == nil || r.engine != nil {
		return errors.New("native homepage signin registrar is invalid or already installed")
	}
	for _, route := range engine.Routes() {
		if route.Path == frontend.SigninPath {
			return errors.New("native signin path already has a route owner")
		}
	}
	if err := nativeAccountHomepageSigninTree(engine); err != nil {
		return err
	}
	if err := registerNativeAccountFrontendFamily(engine, r.front); err != nil {
		return err
	}
	if !nativeAccountHomepageSigninPair(engine) {
		return errors.New("native signin GET/POST owners were not installed")
	}
	r.engine = engine
	return nil
}

func (r *nativeAccountHomepageSigninRegistrar) active() bool {
	return r != nil && r.engine != nil && nativeAccountHomepageSigninPair(r.engine)
}

func nativeAccountHomepageSigninPath(path string) bool {
	switch strings.ToLower(strings.TrimPrefix(path, "/")) {
	case "signin/index.aspx", "signin/index.html", "signin/signin.aspx", "signin/signin.html":
		return true
	}
	return false
}

func nativeAccountHomepageSigninSID(query url.Values, page frontend.PageContext) bool {
	value, exists := nativeAccountHomepageSigninValue(query, "sid")
	if !exists || value == "" {
		return true
	}
	if page.Navigation == nil {
		return false
	}
	return page.Navigation.State == frontend.NativeAccountMember && page.SID != "" && value == page.SID
}

// Request parameter names are case-insensitive in the original Values.Get.
// Keep actual key/value spellings but reject duplicate case aliases atomically.
func nativeAccountHomepageSigninQuery(query url.Values) bool {
	allowed := map[string]bool{"siteid": true, "classid": true, "sid": true, "action": true, "mod": true, "mod2": true, "id": true, "backurl": true, "page": true, "gettotal": true}
	seen := map[string]bool{}
	for key, values := range query {
		name := strings.ToLower(key)
		if !allowed[name] || len(values) != 1 || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}

func nativeAccountHomepageSigninValue(query url.Values, name string) (string, bool) {
	for key, values := range query {
		if strings.EqualFold(key, name) && len(values) == 1 {
			return values[0], true
		}
	}
	return "", false
}

func (r *nativeAccountHomepageSigninRegistrar) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	if ctx == nil || !r.active() {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.RawPath != "" ||
		strings.ContainsAny(raw, "\\\r\n\x00") || !nativeAccountHomepageSigninPath(u.Path) {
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
	if !nativeAccountHomepageSigninQuery(query) {
		return "", httpapp.ErrNativeHomepagePending
	}
	if value, exists := nativeAccountHomepageSigninValue(query, "siteid"); exists {
		if value != page.SiteID {
			return "", httpapp.ErrNativeHomepagePending
		}
	} else {
		query.Set("siteid", page.SiteID)
	}
	if value, exists := nativeAccountHomepageSigninValue(query, "classid"); exists {
		if value != page.ClassID {
			targetClass, err := strconv.ParseInt(value, 10, 64)
			if err != nil || targetClass <= 0 {
				return "", httpapp.ErrNativeHomepagePending
			}
		}
	} else {
		query.Set("classid", page.ClassID)
	}
	// An explicit stored destination class is not the current homepage class.
	// The actual Signin GET still resolves its real same-site class and permissions.
	if !nativeAccountHomepageSigninSID(query, page) {
		return "", httpapp.ErrNativeHomepagePending
	}
	if back, _ := nativeAccountHomepageSigninValue(query, "backurl"); back != "" {
		parsed, err := url.Parse(back)
		if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil || parsed.RawPath != "" || parsed.Fragment != "" ||
			(parsed.Path != "/" && parsed.Path != frontend.HomepagePath && parsed.Path != frontend.MyFilePath && parsed.Path != frontend.SigninPath) {
			return "", httpapp.ErrNativeHomepagePending
		}
		backQuery, err := url.ParseQuery(parsed.RawQuery)
		if err != nil {
			return "", httpapp.ErrNativeHomepagePending
		}
		if !nativeAccountHomepageSigninQuery(backQuery) {
			return "", httpapp.ErrNativeHomepagePending
		}
		for key := range backQuery {
			name := strings.ToLower(key)
			if name == "backurl" || parsed.Path != frontend.SigninPath && name != "siteid" && name != "classid" && name != "sid" {
				return "", httpapp.ErrNativeHomepagePending
			}
		}
		backSite, _ := nativeAccountHomepageSigninValue(backQuery, "siteid")
		if backSite != page.SiteID || !nativeAccountHomepageSigninSID(backQuery, page) {
			return "", httpapp.ErrNativeHomepagePending
		}
		if _, err := frontend.NativePageURL(back); err != nil {
			return "", err
		}
	}
	// Only the path changes from stored original naming. Action/Mod/Mod2/id,
	// source numeric spellings, return data and absent SID stay actual inputs.
	u.Path, u.RawPath, u.RawQuery = frontend.SigninPath, "", query.Encode()
	if _, err := frontend.NativePageURL(u.String()); err != nil {
		return "", err
	}
	return u.String(), nil
}

type nativeAccountCombinedHomepageTargets struct {
	RankRules *nativeAccountHomepageRankRulesRegistrar
	Signin    **nativeAccountHomepageSigninRegistrar
	Index     **nativeAccountHomepageIndexRegistrar
}

func (s nativeAccountCombinedHomepageTargets) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	if raw == "/wapindex-1000-910.html" {
		if s.Index == nil || *s.Index == nil {
			return "", httpapp.ErrNativeHomepagePending
		}
		return (*s.Index).ResolveNativeHomepageModuleTarget(ctx, raw, page)
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err == nil && nativeAccountHomepageSigninPath(u.Path) {
		if s.Signin == nil || *s.Signin == nil {
			return "", httpapp.ErrNativeHomepagePending
		}
		return (*s.Signin).ResolveNativeHomepageModuleTarget(ctx, raw, page)
	}
	// Rank/rules keeps its final GET-only posts and confirmed-member SID rules.
	return s.RankRules.ResolveNativeHomepageModuleTarget(ctx, raw, page)
}
