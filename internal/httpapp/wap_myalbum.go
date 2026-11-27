package httpapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type wapMyAlbumHTTPHooks struct {
	Load   func(*auth.WAPMyAlbumState, auth.WAPHomepageSteps, auth.WAPMyAlbumPageSteps) error
	Render func(*auth.WAPMyAlbumState, render.WAPMyAlbumRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ServeWAPMyAlbum(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPMyAlbumPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPMyAlbumState(instance)
	return f.dispatchReferenceLayoutTransfer(h, f.loadMyAlbumHTTP(h, s, nil))
}

func (f LegacyFlow) loadMyAlbumHTTP(h *WAPHomepageHTTP, s *auth.WAPMyAlbumState, hooks *wapMyAlbumHTTPHooks) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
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
		value, err := cookie.Value()
		if err != nil {
			return err
		}
		text := value.String()
		cookieValue = &text
	}
	session, emitCookie, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	defer session.LockRequest()()
	if emitCookie {
		value, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", value)
	}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	if f.ReferencePostTemplate {
		base = f.bindReferenceUserInfoViewer(r.Context(), &wapReferenceUserInfoFrame{}, base)
	}
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	var layout *wapReferenceLayoutFrame
	if f.ReferencePostTemplate {
		base, layout = f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	}
	p := f.bindMyAlbumPage(r.Context(), s, h, base)
	load := auth.LoadWAPMyAlbum
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, p); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	write := render.RenderWAPMyAlbum
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindMyAlbumRender(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindMyAlbumPage(ctx context.Context, s *auth.WAPMyAlbumState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPMyAlbumPageSteps {
	collection := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	return auth.WAPMyAlbumPageSteps{
		ReferenceTemplate: f.ReferencePostTemplate,
		RequestValue:      h.RequestValue, QueryValue: collection.QueryGet, FormValue: collection.FormGet,
		ToHtm: f.privateMessageToHtm(h, s.WAPLoadBodyState), URLDecode: collection.URLDecode, URLtoWAP: collection.URLtoWAP,
		UserNickname: func(user any) (legacy.Text, error) {
			if base.Body.User.UserText == nil {
				return nil, auth.ErrWAPMyAlbumPending
			}
			return base.Body.User.UserText(user, "nickname")
		},
		NicknameFromID: func(site, user legacy.Text) (legacy.Text, error) {
			b, ok := s.BLL.(*repository.WAPUserBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPMyAlbumPending
			}
			return b.MyAlbumNickname(ctx, site, user)
		},
		NewPhotos: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewMyAlbumBLL(instance, false, f.ReferencePostTemplate)
		},
		NewSubjects: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewMyAlbumBLL(instance, true, f.ReferencePostTemplate)
		},
		PhotoList: func(owner any, q auth.WAPMyAlbumQuery) ([]*auth.WAPMyAlbumPhoto, error) {
			b, ok := owner.(*repository.WAPMyAlbumBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPMyAlbumPending
			}
			return b.Photos(ctx, q)
		},
		SubjectList: func(owner any, q auth.WAPMyAlbumQuery) ([]*auth.WAPMyAlbumSubject, error) {
			b, ok := owner.(*repository.WAPMyAlbumBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPMyAlbumPending
			}
			return b.Subjects(ctx, q)
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured MyAlbum exception: %w", auth.ErrWAPMyAlbumPending, err)
		},
		ErrorToString: func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPMyAlbumPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		},
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPMyAlbumPending) || errors.Is(err, ErrWAPHomepageResponseEnded) ||
				wapHomepageVisitPending(err) || wapHomepageMessagePending(err)
		},
	}
}

func (f LegacyFlow) bindMyAlbumRender(ctx context.Context, s *auth.WAPMyAlbumState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPMyAlbumRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPMyAlbumRenderSteps{
		ReferenceTemplate:      f.ReferencePostTemplate,
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		URLEncode:              favoritesURLEncode,
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
	}
}
