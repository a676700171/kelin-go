package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

var errNativeAccountGuestbookFrontend = errors.New("native guestbook frontend requires the actual source and same-engine route owners")

// One object is the renderer and the final, assets-only registrar. Construction
// does not read a page or replay any guestbook, visit, notification or reward.
type nativeAccountMemberGuestbookFrontend struct{ engine *gin.Engine }

var _ httpapp.NativeMemberGuestbookRenderer = (*nativeAccountMemberGuestbookFrontend)(nil)
var _ httpapp.NativeRouteRegistrar = (*nativeAccountMemberGuestbookFrontend)(nil)

func nativeAccountMemberGuestbookFrontendRoutes() (httpapp.NativeMemberGuestbookRenderer, httpapp.NativeRouteRegistrar, error) {
	if frontend.MemberGuestbookPath != httpapp.NativeMemberGuestbookPath {
		return nil, nil, errNativeAccountGuestbookFrontend
	}
	adapter := &nativeAccountMemberGuestbookFrontend{}
	return adapter, adapter, nil
}

func nativeAccountGuestbookRoutePair(engine *gin.Engine, path string) bool {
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

func (r *nativeAccountMemberGuestbookFrontend) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.engine != nil || !nativeAccountGuestbookRoutePair(engine, frontend.HomepagePath) ||
		!nativeAccountGuestbookRoutePair(engine, frontend.MemberUserInfoPath) || !nativeAccountGuestbookRoutePair(engine, httpapp.NativeMemberGuestbookPath) {
		return errNativeAccountGuestbookFrontend
	}
	if err := frontend.RegisterMemberGuestbookAssets(engine); err != nil {
		return err
	}
	r.engine = engine
	return nil
}

func (r *nativeAccountMemberGuestbookFrontend) reward(source httpapp.NativeMemberGuestbookView) (frontend.MemberUserInfoView, error) {
	if source.Outcome != "REWARD_NOTICE" || source.Reward == nil || !nativeAccountGuestbookRoutePair(r.engine, frontend.HomepagePath) ||
		!nativeAccountGuestbookRoutePair(r.engine, frontend.MemberUserInfoPath) {
		return frontend.MemberUserInfoView{}, errNativeAccountGuestbookFrontend
	}
	// Use the already resolved member page, never a new identity or Parent.
	receipt := *source.Reward
	receipt.SourceReturnEmpty = source.RewardBackURL == ""
	home, err := frontend.NativePageURL(frontend.HomepagePath + "?siteid=" + url.QueryEscape(source.Page.SiteID))
	if err != nil {
		return frontend.MemberUserInfoView{}, err
	}
	out := frontend.MemberUserInfoView{PageContext: source.Page, Outcome: frontend.MemberUserInfoRewardNotice,
		RewardNotice: &receipt, Home: frontend.BookListLink{Key: "home", Label: "home", URL: home}}
	if !receipt.SourceReturnEmpty {
		target, err := frontend.NativePageURL(source.RewardBackURL)
		if err != nil {
			return frontend.MemberUserInfoView{}, err
		}
		out.ErrorReturn = frontend.BookListLink{Key: "source", Label: "source", URL: target}
	}
	return out, nil
}

func (r *nativeAccountMemberGuestbookFrontend) RenderNativeMemberGuestbook(ctx context.Context, source httpapp.NativeMemberGuestbookView) (httpapp.NativeMemberGuestbookRendered, error) {
	if r == nil || r.engine == nil || ctx == nil {
		return httpapp.NativeMemberGuestbookRendered{}, errNativeAccountGuestbookFrontend
	}
	if err := ctx.Err(); err != nil {
		return httpapp.NativeMemberGuestbookRendered{}, err
	}
	var body bytes.Buffer
	status := http.StatusOK
	if source.Outcome == "REWARD_NOTICE" || source.Reward != nil {
		view, err := r.reward(source)
		if err != nil {
			return httpapp.NativeMemberGuestbookRendered{}, err
		}
		if err := frontend.RenderMemberUserInfo(&body, view); err != nil {
			return httpapp.NativeMemberGuestbookRendered{}, err
		}
	} else {
		view, err := nativeAccountGuestbookView(source)
		if err != nil {
			return httpapp.NativeMemberGuestbookRendered{}, err
		}
		if err := frontend.RenderMemberGuestbook(&body, view); err != nil {
			return httpapp.NativeMemberGuestbookRendered{}, err
		}
		switch source.Outcome {
		case "DENIED":
			status = http.StatusForbidden
		case "PENDING":
			status = http.StatusServiceUnavailable
		}
	}
	return httpapp.NativeMemberGuestbookRendered{Status: status, ContentType: "text/html; charset=utf-8", Body: body.Bytes()}, nil
}
