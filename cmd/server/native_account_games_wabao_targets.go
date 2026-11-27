package main

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

func nativeAccountWaBaoModuleQuery(raw string, page frontend.PageContext) (url.Values, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, httpapp.ErrNativeHomepagePending
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, httpapp.ErrNativeHomepagePending
	}
	canonical := url.Values{}
	for key, values := range query {
		name := strings.ToLower(key)
		if len(values) != 1 || canonical.Has(name) {
			return nil, httpapp.ErrNativeHomepagePending
		}
		switch name {
		case "siteid", "classid", "sid", "action", "nid", "id", "lpage", "page", "gettotal", "touserid", "tostate", "toyear", "toyears", "content", "type", "typeid", "r", "mywabao", "backurl":
		default:
			return nil, httpapp.ErrNativeHomepagePending
		}
		canonical[name] = []string{values[0]}
	}
	if !canonical.Has("siteid") {
		canonical.Set("siteid", page.SiteID)
	}
	if !canonical.Has("classid") {
		canonical.Set("classid", page.ClassID)
	}
	if !canonical.Has("sid") && page.SID != "" {
		canonical.Set("sid", page.SID)
	}
	site, se := strconv.ParseInt(page.SiteID, 10, 64)
	class, ce := strconv.ParseInt(canonical.Get("classid"), 10, 64)
	if se != nil || site <= 0 || strconv.FormatInt(site, 10) != page.SiteID || canonical.Get("siteid") != page.SiteID || ce != nil || class < 0 || strconv.FormatInt(class, 10) != canonical.Get("classid") {
		return nil, httpapp.ErrNativeHomepagePending
	}
	if canonical.Has("sid") && canonical.Get("sid") != page.SID {
		return nil, httpapp.ErrNativeHomepagePending
	}
	return canonical, nil
}

func (r *nativeAccountGamesDirectoryRegistrar) ResolveNativeWaBaoModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	if ctx == nil || !r.active() || r.resources.installed == nil {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path, recognized := httpapp.NativeGamesWaBaoModulePath(raw)
	if !recognized || !r.waBao.installedControl(http.MethodGet, path) {
		return "", httpapp.ErrNativeHomepagePending
	}
	query, err := nativeAccountWaBaoModuleQuery(raw, page)
	if err != nil {
		return "", err
	}
	return frontend.NativePageURL(path + "?" + query.Encode())
}
