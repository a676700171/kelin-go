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

// Normal storage needs its separately authorized real management acceptance.
const bookLockNormalFlowVerified = true

func (f WAPHomepageRuntime) ServeWAPBookLock(c *gin.Context) error {
	s, err := auth.NewWAPBookLockState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookLockHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s)
}

type wapBookLockHTTPHooks struct {
	Load   func(*auth.WAPBookLockState, auth.WAPHomepageSteps, auth.WAPBookLockPageSteps) error
	Render func(*auth.WAPBookLockState, render.WAPBookLockRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookLockHTTP(h *WAPHomepageHTTP, s *auth.WAPBookLockState) error {
	return f.loadBookLockHTTPWithHooks(h, s, nil)
}

func (f LegacyFlow) loadBookLockHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookLockState, hooks *wapBookLockHTTPHooks) error {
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
	session, emitCookie, err := f.Sessions.Open(cookieValue)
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
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	page := f.bindBookLockPage(r.Context(), s, h, base, auth.WAPBookLockPageSteps{})
	load := auth.LoadWAPBookLock
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, page); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	writePage := render.RenderWAPBookLock
	if hooks != nil && hooks.Render != nil {
		writePage = hooks.Render
	}
	steps := f.bindBookLockRender(r.Context(), s, h, base, render.WAPBookLockRenderSteps{})
	if _, err := writePage(s, steps); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindBookLockPage(ctx context.Context, s *auth.WAPBookLockState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookLockPageSteps) auth.WAPBookLockPageSteps {
	read := f.bindBookAdminPage(ctx, h, base, auth.WAPBookAdminPageSteps{})
	if p.RequestValue == nil {
		p.RequestValue = read.RequestValue
	}
	if p.NewBLL == nil {
		p.NewBLL = read.NewBLL
	}
	if p.GetModel == nil {
		p.GetModel = read.GetModel
	}
	if p.Lower == nil {
		p.Lower = read.Lower
	}
	if p.ShowTip == nil {
		p.ShowTip = read.ShowTip
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	if p.UserNumber == nil {
		p.UserNumber = base.Body.User.UserNumber
	}
	if p.CheckManager == nil {
		p.CheckManager = func(allow, admin, back legacy.Text) error {
			if s == nil || s.WAPLoadBodyState == nil {
				return legacy.ErrCLRNullString
			}
			culture := auth.NewWAPCultureSteps(f.Culture)
			password := f.wapPageAdminPassword(ctx, s.WAPLoadBodyState, h, base, p.RequestValue,
				func(site, user, ip legacy.Text) (legacy.Text, error) {
					return f.homepageFcountFlag(ctx, site, user, ip)
				}, culture.IndexOf)
			// The proven manager adapter uses only this same live base frame.
			return f.bookViewManagerAction(&auth.WAPBookViewState{WAPLoadBodyState: s.WAPLoadBodyState}, h, p.ShowTip, password)(allow, admin, back)
		}
	}
	if p.ClearCache == nil {
		p.ClearCache = func(key legacy.Text) error {
			if f.WAPCache == nil {
				return auth.ErrWAPBookLockPending
			}
			return f.WAPCache.ClearText(auth.SIDCacheBBS, key)
		}
	}
	if p.Now == nil {
		p.Now = func() (legacy.CLRDateTimeValue, error) {
			if base.Body.Clock == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrWAPBookLockPending
			}
			now, err := base.Body.Clock()
			if err != nil {
				return legacy.CLRDateTimeValue{}, err
			}
			return legacy.CLRBusinessDateTime(now, 0)
		}
	}
	if p.FormatShort == nil {
		p.FormatShort = func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
			return legacy.FormatCLRReplyDateZhCN(legacy.TextFromString("{0:MM-dd HH:mm}"), value)
		}
	}
	if p.FormatGeneral == nil {
		p.FormatGeneral = legacy.FormatCLRVisitGeneralDateZhCN
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			if !bookLockNormalFlowVerified {
				return fmt.Errorf("%w: normal management storage acceptance", auth.ErrWAPBookLockPending)
			}
			bll, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return repository.ErrWAPBookLockWritePending
			}
			_, err := bll.UpdateWAPBookLockSQL(ctx, source)
			return err
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original management exception: %w", auth.ErrWAPBookLockPending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPBookLockPending) || errors.Is(err, repository.ErrWAPBookLockWritePending) ||
			errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || wapHomepageMessagePending(err) ||
			prior != nil && prior(err)
	}
	return p
}

func (f LegacyFlow) bindBookLockRender(ctx context.Context, s *auth.WAPBookLockState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p render.WAPBookLockRenderSteps) render.WAPBookLockRenderSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	// Reuse chrome/Response adapters on the same frame, not the menu lifecycle
	// or its custom-template conversion/replacement order.
	chrome := f.bindBookAdminRender(ctx, &auth.WAPBookAdminState{WAPLoadBodyState: frame}, h, base, render.WAPBookAdminRenderSteps{})
	if p.GetLang == nil {
		p.GetLang = chrome.GetLang
	}
	if p.Top == nil {
		p.Top = chrome.Top
	}
	if p.Down == nil {
		p.Down = chrome.Down
	}
	if p.WEB == nil {
		p.WEB = chrome.WEB
	}
	if p.Convert == nil {
		p.Convert = chrome.Convert
	}
	if p.Response == nil {
		p.Response = chrome.Response
	}
	if p.Write == nil {
		p.Write = chrome.Write
	}
	if p.Clear == nil {
		p.Clear = chrome.Clear
	}
	if p.End == nil {
		p.End = chrome.End
	}
	return p
}
