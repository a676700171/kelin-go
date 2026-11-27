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

const (
	bookEndNormalFlowVerified  = false
	bookDownNormalFlowVerified = true
)

func (f WAPHomepageRuntime) ServeWAPBookEnd(c *gin.Context) error {
	s, err := auth.NewWAPBookEndState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookEndHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPBookDown(c *gin.Context) error {
	s, err := auth.NewWAPBookDownState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookDownHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBookEndHTTPHooks struct {
	Load   func(*auth.WAPBookEndState, auth.WAPHomepageSteps, auth.WAPBookEndPageSteps) error
	Render func(*auth.WAPBookEndState, render.WAPBookEndRenderSteps) (bool, error)
}

type wapBookDownHTTPHooks struct {
	Load   func(*auth.WAPBookDownState, auth.WAPHomepageSteps, auth.WAPBookDownPageSteps) error
	Render func(*auth.WAPBookDownState, render.WAPBookDownRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookEndHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookEndState, hooks *wapBookEndHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookEnd
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookEndPage(ctx, s, h, base, auth.WAPBookEndPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookEnd
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, chrome)
		return err
	})
}

func (f LegacyFlow) loadBookDownHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookDownState, hooks *wapBookDownHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookDown
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookDownPage(ctx, s, h, base, auth.WAPBookDownPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookDown
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, chrome)
		return err
	})
}

// Only HTTP ownership is shared. Each page retains its own original loader and
// renderer, and both execute under the same request lock and live base frame.
func (f LegacyFlow) loadBookEndDownHTTP(h *WAPHomepageHTTP, frame *auth.WAPLoadBodyState, load, write func(context.Context, auth.WAPHomepageSteps) error) error {
	if frame == nil || frame.SIDReadState == nil {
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
	base = f.bindHomepageRequest(base, frame, h, session)
	if err := load(r.Context(), base); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if err := write(r.Context(), base); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func bookEndDownPending(err error, page, storage error, prior func(error) bool) bool {
	return errors.Is(err, page) || errors.Is(err, storage) || errors.Is(err, ErrWAPHomepageResponseEnded) ||
		wapHomepageVisitPending(err) || wapHomepageMessagePending(err) || prior != nil && prior(err)
}

func (f LegacyFlow) bindBookEndPage(ctx context.Context, s *auth.WAPBookEndState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookEndPageSteps) auth.WAPBookEndPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			if !bookEndNormalFlowVerified {
				return fmt.Errorf("%w: normal end storage acceptance", auth.ErrWAPBookEndPending)
			}
			bll, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return repository.ErrWAPBookEndWritePending
			}
			_, err := bll.UpdateWAPBookEndSQL(ctx, source)
			return err
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original end exception: %w", auth.ErrWAPBookEndPending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return bookEndDownPending(err, auth.ErrWAPBookEndPending, repository.ErrWAPBookEndWritePending, prior)
	}
	common := f.bindBookLockPage(ctx, &auth.WAPBookLockState{WAPLoadBodyState: frame}, h, base, auth.WAPBookLockPageSteps{
		RequestValue: p.RequestValue, NewBLL: p.NewBLL, GetModel: p.GetModel, Lower: p.Lower, ShowTip: p.ShowTip,
		CheckManager: p.CheckManager, ClearCache: p.ClearCache, UpdateSQL: p.UpdateSQL, Now: p.Now,
		FormatShort: p.FormatShort, FormatGeneral: p.FormatGeneral, UserText: p.UserText, UserNumber: p.UserNumber,
		ExceptionText: p.ExceptionText, IsPending: p.IsPending, ClassText: p.ClassText, BookText: p.BookText, BookNumber: p.BookNumber,
	})
	p.RequestValue, p.NewBLL, p.GetModel, p.Lower, p.ShowTip = common.RequestValue, common.NewBLL, common.GetModel, common.Lower, common.ShowTip
	p.CheckManager, p.ClearCache, p.Now = common.CheckManager, common.ClearCache, common.Now
	p.IsPending = common.IsPending
	p.FormatShort, p.FormatGeneral, p.UserText, p.UserNumber = common.FormatShort, common.FormatGeneral, common.UserText, common.UserNumber
	if p.IsLogin == nil {
		p.IsLogin = func(user, back legacy.Text) error {
			return auth.RequireWAPLogin(frame, user, back, auth.WAPRequireLoginSteps{Response: h.Response, URLEncode: func(value legacy.Text) (legacy.Text, error) {
				return legacy.TextFromString(legacy.URLEncode(value)), nil
			}})
		}
	}
	if p.NeedPassWordToAdmin == nil {
		p.NeedPassWordToAdmin = func() error {
			culture := auth.NewWAPCultureSteps(f.Culture)
			return f.wapPageAdminPassword(ctx, frame, h, base, p.RequestValue, func(site, user, ip legacy.Text) (legacy.Text, error) {
				return f.homepageFcountFlag(ctx, site, user, ip)
			}, culture.IndexOf)()
		}
	}
	return p
}

func (f LegacyFlow) bindBookDownPage(ctx context.Context, s *auth.WAPBookDownState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookDownPageSteps) auth.WAPBookDownPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			if !bookDownNormalFlowVerified {
				return fmt.Errorf("%w: normal down storage acceptance", auth.ErrWAPBookDownPending)
			}
			bll, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return repository.ErrWAPBookDownWritePending
			}
			_, err := bll.UpdateWAPBookDownSQL(ctx, source)
			return err
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original down exception: %w", auth.ErrWAPBookDownPending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return bookEndDownPending(err, auth.ErrWAPBookDownPending, repository.ErrWAPBookDownWritePending, prior)
	}
	common := f.bindBookLockPage(ctx, &auth.WAPBookLockState{WAPLoadBodyState: frame}, h, base, auth.WAPBookLockPageSteps{
		RequestValue: p.RequestValue, NewBLL: p.NewBLL, GetModel: p.GetModel, Lower: p.Lower, ShowTip: p.ShowTip,
		CheckManager: p.CheckManager, ClearCache: p.ClearCache, UpdateSQL: p.UpdateSQL, Now: p.Now,
		FormatShort: p.FormatShort, FormatGeneral: p.FormatGeneral, UserText: p.UserText, UserNumber: p.UserNumber,
		ExceptionText: p.ExceptionText, IsPending: p.IsPending, ClassText: p.ClassText, BookText: p.BookText, BookNumber: p.BookNumber,
	})
	p.RequestValue, p.NewBLL, p.GetModel, p.Lower, p.ShowTip = common.RequestValue, common.NewBLL, common.GetModel, common.Lower, common.ShowTip
	p.CheckManager, p.ClearCache, p.Now = common.CheckManager, common.ClearCache, common.Now
	p.IsPending = common.IsPending
	p.FormatShort, p.FormatGeneral, p.UserText, p.UserNumber = common.FormatShort, common.FormatGeneral, common.UserText, common.UserNumber
	return p
}
