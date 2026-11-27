package httpapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func loginUserBLL(value any) (*repository.WAPUserBLL, error) {
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := value.(*repository.WAPUserBLL)
	if !ok {
		return nil, fmt.Errorf("%w: saved login BLL", auth.ErrWAPLoginPending)
	}
	return b, nil
}

func (f LegacyFlow) bindLoginPage(ctx context.Context, s *auth.WAPLoginState, h *WAPHomepageHTTP, session *ASPNETSession, base auth.WAPHomepageSteps, deployment func() (legacy.Text, error)) auth.WAPLoginPageSteps {
	user := auth.WAPLoginUserSteps{
		NewRandom: f.newWAPRandom,
		SetSID: func(saved any, site, id int64, digest legacy.Text) error {
			b, err := loginUserBLL(saved)
			if err != nil {
				return err
			}
			return b.SetLoginSID(ctx, site, id, digest)
		},
		NewUA: func(instance legacy.Text) (any, error) { return f.WAPBLL.NewMobileUABLL(instance) },
		FindUA: func(saved any, id int64) (*auth.MobileUA, error) {
			if saved == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := saved.(*repository.WAPMobileUABLL)
			if !ok {
				return nil, auth.ErrWAPLoginPending
			}
			return b.FindMobileUA(ctx, id)
		},
		Host: func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("HTTP_HOST")) },
		CookieValue: func(name, value legacy.Text) error {
			cookie, err := h.responseCookie(name)
			if err != nil {
				return err
			}
			return cookie.SetValue(value)
		},
		CookieExpires: func(name legacy.Text, value time.Time) error {
			if h.ended {
				return ErrWAPHomepageResponseEnded
			}
			if h.committed {
				return wapHomepageHTTPPending("login Cookie.Expires after Flush")
			}
			if _, err := h.responseCookie(name); err != nil {
				return err
			}
			for _, entry := range h.responseCookies {
				if strings.EqualFold(entry.state.Name.String(), name.String()) {
					entry.state.Expires = &value
					return nil
				}
			}
			return auth.ErrWAPLoginPending
		},
		SessionSID1: func(value legacy.Text) error {
			if session == nil || !session.SetText("sid1", value) {
				return auth.ErrWAPLoginPending
			}
			return nil
		},
		Now: base.Body.Clock,
	}
	return auth.WAPLoginPageSteps{
		Values: h.Values, RequestValue: h.RequestValue, DeploymentVersion: deployment,
		IsNumeric: func(value legacy.Text) (bool, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
		},
		FcountFlag: func(site, id, ip legacy.Text) (legacy.Text, error) { return f.homepageFcountFlag(ctx, site, id, ip) },
		UpdateSQL: func(saved any, source legacy.Text) (int64, error) {
			b, err := loginUserBLL(saved)
			if err != nil {
				return 0, err
			}
			return b.UpdateSQL(ctx, source)
		},
		NewUserBLL: func(instance legacy.Text) (any, error) { return f.WAPBLL.NewUserBLL(instance) },
		FindByID: func(saved any, site, id int64) (*auth.Account, error) {
			b, err := loginUserBLL(saved)
			if err != nil {
				return nil, err
			}
			return b.FindWAPByID(ctx, site, id)
		},
		FindByName: func(saved any, site int64, name legacy.Text) (*auth.Account, error) {
			b, err := loginUserBLL(saved)
			if err != nil {
				return nil, err
			}
			return b.FindWAPByName(ctx, site, name)
		},
		CheckUser: func(current *auth.WAPLoginState) error { return auth.LoadWAPLoginUser(current, user) },
		Visit:     base.Page.Visit,
	}
}

func (f WAPHomepageRuntime) ServeWAPLogin(c *gin.Context) error {
	s, err := auth.NewWAPLoginState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadLoginHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapLoginHTTPHooks struct {
	Load   func(*auth.WAPLoginState, auth.WAPHomepageSteps, auth.WAPLoginPageSteps) error
	Render func(*auth.WAPLoginState, render.WAPLoginRenderSteps) (bool, error)
}

func (f LegacyFlow) loadLoginHTTP(h *WAPHomepageHTTP, s *auth.WAPLoginState, hooks *wapLoginHTTPHooks) error {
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
			return wapHomepageHTTPPending("login Session Cookie.Value")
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
	selected := base.Completion.Deployment
	resolve := base.Completion.ResolveDeployment
	if selected == nil && resolve != nil {
		base.Completion.ResolveDeployment = func() (*auth.WAPSelfDeployment, error) {
			value, err := resolve()
			if err == nil {
				selected = value
			}
			return value, err
		}
	}
	page := f.bindLoginPage(r.Context(), s, h, session, base, func() (legacy.Text, error) { return selected.Version() })
	load := auth.LoadWAPLogin
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, page); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	write := render.RenderWAPLogin
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindLoginRender(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}
