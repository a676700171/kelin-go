package main

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// The parent calls this once with the existing Pages/Session/Application stack.
// No old WAP dispatcher, second session store or second Visit executor is built.
func nativeAccountMemberRelations(pages httpapp.NativeMemberPages, pool repository.NativeAdminDirectPool, sessions *httpapp.ASPNETSessionStore, now func() time.Time, messageRouteEnabled bool) (*frontend.MemberSocialFavoriteFrontend, *frontend.MemberFavoriteCategoryFrontend, error) {
	service := httpapp.NativeMemberRelationsService{Pages: pages, Sessions: sessions,
		Storage: repository.NativeMemberRelationsRepository{Pool: pool, Schema: repository.NativeMemberRelationsWitnessSchema()},
		Now:     now, SourceFriendAddGET: true, MessageRouteEnabled: messageRouteEnabled, CategoryRoutesEnabled: true}
	social, err := frontend.NewMemberSocialFavoriteFrontend(service, service)
	if err != nil {
		return nil, nil, err
	}
	categories, err := frontend.NewMemberFavoriteCategoryFrontend(service)
	if err != nil {
		return nil, nil, err
	}
	return social, categories, nil
}

// Compose with the parent's latest target source, preserving other families.
type nativeAccountMemberRelationsTargets struct {
	Upstream httpapp.NativeMyFileTargetSource
}

func (s nativeAccountMemberRelationsTargets) ResolveNativeMyFileTarget(ctx context.Context, request httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	if ctx == nil || request.SiteID <= 0 || request.UserID <= 0 || request.Key == "" {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	if err := ctx.Err(); err != nil {
		return httpapp.NativeMyFileResolvedTarget{}, err
	}
	path, kind := "", ""
	switch request.Key {
	case "friends":
		path, kind = "/bbs/friendlist.html", "0"
	case "pursuing":
		path, kind = "/bbs/friendlist.html", "2"
	case "pursuers":
		path, kind = "/bbs/friendlist.html", "4"
	case "blacklist":
		path, kind = "/bbs/friendlist.html", "1"
	case "favorites":
		path = "/bbs/myfav.html"
	}
	if path != "" {
		if request.Parameters.Get("siteid") != strconv.FormatInt(request.SiteID, 10) || kind != "" && request.Parameters.Get("friendtype") != kind {
			return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
		}
		values := url.Values{}
		for key, list := range request.Parameters {
			values[key] = append([]string(nil), list...)
		}
		return httpapp.NativeMyFileResolvedTarget{URL: path + "?" + values.Encode()}, nil
	}
	if s.Upstream == nil {
		return httpapp.NativeMyFileResolvedTarget{PendingReason: "\u6b64\u539f\u751f\u529f\u80fd\u5c1a\u672a\u63a5\u5165"}, nil
	}
	return s.Upstream.ResolveNativeMyFileTarget(ctx, request)
}
