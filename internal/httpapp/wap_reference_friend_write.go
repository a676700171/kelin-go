package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type wapReferenceFriendDeleteHTTPHooks struct {
	Load   func(*auth.WAPReferenceFriendDeleteState, auth.WAPHomepageSteps, auth.WAPReferenceFriendDeletePageSteps) error
	Render func(*auth.WAPReferenceFriendDeleteState, render.WAPReferenceFriendDeleteRenderSteps) (bool, error)
}
type wapReferenceFriendModifyHTTPHooks struct {
	Load   func(*auth.WAPReferenceFriendModifyState, auth.WAPHomepageSteps, auth.WAPReferenceFriendModifyPageSteps) error
	Render func(*auth.WAPReferenceFriendModifyState, render.WAPReferenceFriendModifyRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ReferenceFriendWriteEnabled() bool { return f.ReferencePostTemplate }

func (f WAPHomepageRuntime) ServeWAPReferenceFriendDelete(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPReferenceFriendListPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.dispatchReferenceLayoutTransfer(h, f.loadReferenceFriendDeleteHTTP(h, auth.NewWAPReferenceFriendDeleteState(instance), nil))
}

func (f WAPHomepageRuntime) ServeWAPReferenceFriendModify(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPReferenceFriendListPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.dispatchReferenceLayoutTransfer(h, f.loadReferenceFriendModifyHTTP(h, auth.NewWAPReferenceFriendModifyState(instance), nil))
}

// Only the common PageWap lifecycle is shared. Neither page visits a user space.
func (f LegacyFlow) loadReferenceFriendWriteHTTP(h *WAPHomepageHTTP, s *auth.WAPLoadBodyState, load func(context.Context, auth.WAPHomepageSteps, *ASPNETSession) error, write func(context.Context, auth.WAPHomepageSteps, *ASPNETSession) error) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, err := h.incoming()
	if err != nil {
		return err
	}
	cookie, err := h.RequestCookie(legacy.TextFromString(ASPNETSessionCookieName))
	if err != nil {
		return err
	}
	var cookieValue *string
	if cookie != nil {
		if cookie.Value == nil {
			return wapHomepageHTTPPending("Session Cookie.Value")
		}
		v, err := cookie.Value()
		if err != nil {
			return err
		}
		text := v.String()
		cookieValue = &text
	}
	session, emitCookie, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	defer session.LockRequest()()
	if emitCookie {
		v, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", v)
	}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	base = f.bindReferenceUserInfoViewer(r.Context(), &wapReferenceUserInfoFrame{}, base)
	base = f.bindHomepageRequest(base, s, h, session)
	base, layout := f.bindReferenceLayout(r.Context(), s, h, base)
	if err = load(r.Context(), base, session); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	base = f.bindReferencePageChrome(r.Context(), s, base, false, layout)
	if err = write(r.Context(), base, session); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) loadReferenceFriendDeleteHTTP(h *WAPHomepageHTTP, s *auth.WAPReferenceFriendDeleteState, hooks *wapReferenceFriendDeleteHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadReferenceFriendWriteHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps, session *ASPNETSession) error {
		load := auth.LoadWAPReferenceFriendDelete
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindReferenceFriendDeletePage(ctx, s, h, base, session))
	}, func(ctx context.Context, base auth.WAPHomepageSteps, session *ASPNETSession) error {
		write := render.RenderWAPReferenceFriendDelete
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindReferenceFriendDeleteRender(ctx, s, h, base, session))
		return err
	})
}

func (f LegacyFlow) loadReferenceFriendModifyHTTP(h *WAPHomepageHTTP, s *auth.WAPReferenceFriendModifyState, hooks *wapReferenceFriendModifyHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadReferenceFriendWriteHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps, session *ASPNETSession) error {
		load := auth.LoadWAPReferenceFriendModify
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindReferenceFriendModifyPage(ctx, s, h, base, session))
	}, func(ctx context.Context, base auth.WAPHomepageSteps, session *ASPNETSession) error {
		write := render.RenderWAPReferenceFriendModify
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindReferenceFriendModifyRender(ctx, s, h, base, session))
		return err
	})
}

func (f LegacyFlow) bindReferenceFriendDeletePage(ctx context.Context, s *auth.WAPReferenceFriendDeleteState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession) auth.WAPReferenceFriendDeletePageSteps {
	q := f.bindReferenceFriendListPage(ctx, &auth.WAPReferenceFriendListState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base)
	return auth.WAPReferenceFriendDeletePageSteps{WAPReferenceFriendWriteSteps: bindReferenceFriendWriteMethods(h, session, q),
		Delete: func(site, user, id int64, all bool) error {
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return err
			}
			return c.DeleteReferenceFriend(ctx, site, user, id, all)
		},
	}
}

func (f LegacyFlow) bindReferenceFriendModifyPage(ctx context.Context, s *auth.WAPReferenceFriendModifyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession) auth.WAPReferenceFriendModifyPageSteps {
	q := f.bindReferenceFriendListPage(ctx, &auth.WAPReferenceFriendListState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base)
	return auth.WAPReferenceFriendModifyPageSteps{WAPReferenceFriendWriteSteps: bindReferenceFriendWriteMethods(h, session, q), ModelNumber: base.Body.User.UserNumber, Left: referenceBookLeft, ShowTip: base.Body.ShowTip,
		GetModel: func(owner any, id int64) (*auth.WAPReferenceFriendListItem, error) {
			b, ok := owner.(*repository.WAPReferenceFriendListBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPReferenceFriendListPending
			}
			return b.GetModel(ctx, id)
		},
		GetModelByFriend: func(owner any, site, user int64, kind int32, target int64) (*auth.WAPReferenceFriendListItem, error) {
			b, ok := owner.(*repository.WAPReferenceFriendListBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPReferenceFriendListPending
			}
			return b.GetModelByFriend(ctx, site, user, kind, target)
		},
		Update: func(owner any, book *auth.WAPReferenceFriendListItem) error {
			b, ok := owner.(*repository.WAPReferenceFriendListBLL)
			if !ok || b == nil {
				return auth.ErrWAPReferenceFriendListPending
			}
			return b.Update(ctx, book)
		},
	}
}

func (f LegacyFlow) bindReferenceFriendDeleteRender(ctx context.Context, s *auth.WAPReferenceFriendDeleteState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession) render.WAPReferenceFriendDeleteRenderSteps {
	common := f.bindReferenceFriendListRender(ctx, &auth.WAPReferenceFriendListState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, session)
	return render.WAPReferenceFriendDeleteRenderSteps{WAPBookLockRenderSteps: common.WAPBookLockRenderSteps, HTMLText: common.HTMLText, URLEncode: common.URLEncode, GetVS: common.GetVS,
		GetDeleteActionToken: func(action legacy.Text) (legacy.Text, error) {
			return auth.GetWAPReferenceActionToken(legacy.TextFromString("bbs_friend_delete"), auth.WAPReferenceFriendDeleteObject(s, action), wapReferenceActionTokenSteps(session))
		},
	}
}

func (f LegacyFlow) bindReferenceFriendModifyRender(ctx context.Context, s *auth.WAPReferenceFriendModifyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession) render.WAPReferenceFriendModifyRenderSteps {
	common := f.bindReferenceFriendListRender(ctx, &auth.WAPReferenceFriendListState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, session)
	return render.WAPReferenceFriendModifyRenderSteps{WAPBookLockRenderSteps: common.WAPBookLockRenderSteps, HTMLText: common.HTMLText, URLEncode: common.URLEncode, GetVS: common.GetVS,
		GetModifyActionToken: func() (legacy.Text, error) {
			return auth.GetWAPReferenceActionToken(legacy.TextFromString("bbs_friend_modify"), auth.WAPReferenceFriendModifyObject(s), wapReferenceActionTokenSteps(session))
		},
	}
}
