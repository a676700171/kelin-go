package httpapp

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type wapReferenceGuestbookEditHooks struct {
	Load   func(*auth.WAPReferenceGuestbookEditState, auth.WAPHomepageSteps, auth.WAPReferenceGuestbookEditSteps) error
	Render func(*auth.WAPReferenceGuestbookEditState, render.WAPReferenceGuestbookEditRenderSteps) (bool, error)
}

// The router exposes these original URLs only under the reference profile.
func (f WAPHomepageRuntime) ServeWAPReferenceGuestbookReply(c *gin.Context) error {
	return f.serveReferenceGuestbookEdit(c, "reply")
}
func (f WAPHomepageRuntime) ServeWAPReferenceGuestbookDelete(c *gin.Context) error {
	return f.serveReferenceGuestbookEdit(c, "delete")
}
func (f WAPHomepageRuntime) ServeWAPReferenceGuestbookFace(c *gin.Context) error {
	return f.serveReferenceGuestbookEdit(c, "face")
}

func (f WAPHomepageRuntime) serveReferenceGuestbookEdit(c *gin.Context, kind string) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPReferenceGuestbookPending
	}
	t := legacy.TextFromString
	instance, err := f.WAPSettings.GetAppString(t("InstanceName"))
	if err != nil {
		return err
	}
	ip := t("")
	if kind == "reply" {
		ip, err = f.WAPSettings.GetAppString(t("KL_CheckIPTime"))
		if err != nil {
			return err
		}
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPReferenceGuestbookEditState(instance, ip)
	return f.dispatchReferenceLayoutTransfer(h, f.loadReferenceGuestbookEditHTTP(h, s, kind, nil))
}

func (f LegacyFlow) loadReferenceGuestbookEditHTTP(h *WAPHomepageHTTP, s *auth.WAPReferenceGuestbookEditState, kind string, hooks *wapReferenceGuestbookEditHooks) error {
	if s == nil || s.WAPReferenceGuestbookState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if kind != "reply" && kind != "delete" && kind != "face" {
		return auth.ErrWAPReferenceGuestbookPending
	}
	r, err := h.incoming()
	if err != nil {
		return err
	}
	cookie, err := h.RequestCookie(legacy.TextFromString(ASPNETSessionCookieName))
	if err != nil {
		return err
	}
	var value *string
	if cookie != nil {
		if cookie.Value == nil {
			return wapHomepageHTTPPending("Session Cookie.Value")
		}
		v, err := cookie.Value()
		if err != nil {
			return err
		}
		raw := v.String()
		value = &raw
	}
	session, emitCookie, err := f.openReferenceLayoutSession(h, value, true)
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
	frame := &wapReferenceUserInfoFrame{page: &auth.WAPReferenceUserInfoState{WAPLoadBodyState: s.WAPLoadBodyState}}
	base = f.bindReferenceUserInfoViewer(r.Context(), frame, base)
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	base, layout := f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	p := f.bindReferenceGuestbookEdit(r.Context(), s, h, base, session, frame)
	load := auth.LoadWAPReferenceGuestbookReply
	write := render.RenderWAPReferenceGuestbookReply
	switch kind {
	case "delete":
		load, write = auth.LoadWAPReferenceGuestbookDelete, render.RenderWAPReferenceGuestbookDelete
	case "face":
		load = func(s *auth.WAPReferenceGuestbookEditState, b auth.WAPHomepageSteps, p auth.WAPReferenceGuestbookEditSteps) error {
			return auth.LoadWAPReferenceGuestbookFace(s, b, p.Request)
		}
		write = render.RenderWAPReferenceGuestbookFace
	}
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, p); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	renderSteps := render.WAPReferenceGuestbookEditRenderSteps{
		WAPReferenceGuestbookRenderSteps: f.bindReferenceGuestbookRender(r.Context(), s.WAPReferenceGuestbookState, h, base, session),
		GetReplyActionToken: func() (legacy.Text, error) {
			return auth.GetWAPReferenceActionToken(legacy.TextFromString("bbs_guestbook_reply"), auth.WAPReferenceGuestbookEditActionObject(s), wapReferenceActionTokenSteps(session))
		},
		GetDeleteActionToken: func() (legacy.Text, error) {
			return auth.GetWAPReferenceActionToken(legacy.TextFromString("bbs_guestbook_delete"), auth.WAPReferenceGuestbookEditActionObject(s), wapReferenceActionTokenSteps(session))
		},
	}
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, renderSteps); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindReferenceGuestbookEdit(ctx context.Context, s *auth.WAPReferenceGuestbookEditState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession, frame *wapReferenceUserInfoFrame) auth.WAPReferenceGuestbookEditSteps {
	q := f.bindReferenceGuestbookPage(ctx, s.WAPReferenceGuestbookState, h, base)
	prior := q.IsPending
	q.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPIsCheckUserManagerPending) || errors.Is(err, auth.ErrWAPIsUserManagerPending) || (prior != nil && prior(err))
	}
	add := f.bindReferenceGuestbookAdd(ctx, s.WAPReferenceGuestbookState, h, base, session, frame, q)
	culture := auth.NewWAPCultureSteps(f.Culture)
	password := f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
	return auth.WAPReferenceGuestbookEditSteps{WAPReferenceGuestbookAddSteps: add,
		ClassText: func(model any, field string) (legacy.Text, error) {
			class, ok := model.(*auth.WAPClassModel)
			if !ok || class == nil {
				return nil, legacy.ErrCLRNullString
			}
			return referenceLayoutClassText(class, field)
		},
		CheckManager: func(user, level, admins, back legacy.Text) error {
			return auth.IsWAPCheckUserManager(user, level, admins, back, auth.WAPCheckUserManagerSteps{IsLogin: add.IsLogin, IndexOf: culture.IndexOf, GetLang: func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, s.Lang) }, ShowTip: base.Body.ShowTip, NeedPasswordToAdmin: password})
		},
		GetModel: func(owner any, id int64) (*auth.WAPReferenceGuestbookItem, error) {
			b, ok := owner.(*repository.WAPReferenceGuestbookBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPReferenceGuestbookPending
			}
			return b.GetModel(ctx, id)
		},
		Update: func(owner any, item *auth.WAPReferenceGuestbookItem) error {
			b, ok := owner.(*repository.WAPReferenceGuestbookBLL)
			if !ok || b == nil {
				return auth.ErrWAPReferenceGuestbookPending
			}
			return b.Update(ctx, item)
		},
		Delete: func(site, id, user int64) error {
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return err
			}
			return c.DeleteReferenceGuestbook(ctx, site, id, user)
		},
	}
}
