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

func (f WAPHomepageRuntime) ServeWAPLinkAdd(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	delay, err := f.WAPSettings.GetAppString(legacy.TextFromString("KL_CheckIPTime"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPLinkAddState(instance, delay)
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkAddHTTP(h, s))
}

func (f LegacyFlow) loadLinkAddHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkAddState) error {
	if s == nil {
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
			return auth.ErrWAPLinkPending
		}
		value, err := cookie.Value()
		if err != nil {
			return err
		}
		text := value.String()
		cookieValue = &text
	}
	session, emit, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	defer session.LockRequest()()
	if emit {
		header, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", header)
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
	if err := auth.LoadWAPLinkAdd(s, base, f.linkAddPageSteps(r.Context(), h, s, base, session)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	base = f.bindNativeWAPLinkChrome(base)
	chrome := f.bindBookAdminRender(r.Context(), &auth.WAPBookAdminState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookAdminRenderSteps{})
	err = render.RenderWAPLinkAddShell(s, render.WAPLinkAddShellSteps{
		Response: chrome.Response, Lang: chrome.GetLang, Top: chrome.Top, Down: chrome.Down, GetVS: chrome.GetVS,
		WML: func() (*auth.WAPWMLContext, error) { return s.WML, nil }, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		ClassNumber: func(m *auth.WAPClassModel, k string) (int64, error) {
			if m == nil {
				return 0, legacy.ErrCLRNullString
			}
			if k != "classid" {
				return 0, auth.ErrWAPLinkPending
			}
			return m.ClassID, nil
		},
		ClassText: func(m *auth.WAPClassModel, k string) (legacy.Text, error) {
			if m == nil {
				return nil, legacy.ErrCLRNullString
			}
			if k != "classname" {
				return nil, auth.ErrWAPLinkPending
			}
			return m.Name, nil
		},
	})
	if err != nil {
		if !h.ended && len(h.buffer) > 0 {
			return errors.Join(err, h.Complete())
		}
		return err
	}
	return h.Complete()
}

func (f LegacyFlow) linkAddPageSteps(ctx context.Context, h *WAPHomepageHTTP, s *auth.WAPLinkAddState, base auth.WAPHomepageSteps, session *ASPNETSession) auth.WAPLinkAddSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	p := auth.WAPLinkAddSteps{RequestValue: h.RequestValue, ModelText: base.Body.User.UserText, StartsWith: culture.StartsWith, Visit: base.Page.Visit,
		Host: func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("HTTP_HOST")) },
		NewClasses: func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil {
				return nil, auth.ErrWAPLinkPending
			}
			return f.WAPBLL.NewClassBLL(ctx, instance)
		},
		Classes: func(owner any, site int64, path legacy.Text) (*auth.WAPClassList, error) {
			b, ok := owner.(*repository.WAPClassBLL)
			if !ok || b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.GetFromPathList(site, path)
		},
		NewLink: func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil {
				return nil, auth.ErrWAPLinkPending
			}
			return f.WAPBLL.NewLinkBLL(instance)
		},
		Insert: func(owner any, m *auth.WAPLinkModel) (int32, error) {
			b, ok := owner.(*repository.WAPLinkBLL)
			if !ok || b == nil {
				return 0, legacy.ErrCLRNullString
			}
			return b.Add(ctx, m)
		},
		SessionGet: func(k legacy.Text) (any, error) {
			if session == nil {
				return nil, legacy.ErrCLRNullString
			}
			if k.String() != "content" {
				return nil, auth.ErrWAPLinkPending
			}
			v, ok := session.GetText("content")
			if !ok {
				return nil, nil
			}
			return v, nil
		},
		SessionSet: func(k, v legacy.Text) error {
			if session == nil {
				return legacy.ErrCLRNullString
			}
			if k.String() != "content" || !session.SetText("content", v) {
				return auth.ErrWAPLinkPending
			}
			return nil
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			if base.Body.Clock == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrWAPLinkPending
			}
			now, err := base.Body.Clock()
			if err != nil {
				return legacy.CLRDateTimeValue{}, err
			}
			return legacy.CLRBusinessDateTime(now, 0)
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original Add Exception.ToString/ErrorToString: %w", auth.ErrWAPLinkPending, err)
		},
		IsPending: func(err error) bool {
			return errors.Is(err, repository.ErrWAPClassPathPending) || errors.Is(err, auth.ErrWAPReplyGuardPending) || bookEndDownPending(err, auth.ErrWAPLinkPending, auth.ErrWAPLinkPending, nil)
		},
	}
	p.CheckIPTime = func(interval int64) (bool, error) {
		if f.WAPBLL == nil {
			return false, auth.ErrWAPLinkPending
		}
		return auth.IsWAPCheckIPTime(interval, auth.WAPCheckIPTimeSteps{MainBLL: func() (any, error) { return s.BLL, nil }, Text: func(key string) (legacy.Text, error) {
			switch key {
			case "siteid":
				return s.SiteID, nil
			case "userid":
				return s.UserID, nil
			case "IP":
				return s.IP, nil
			}
			return nil, auth.ErrWAPLinkPending
		}, UserActionTime: f.WAPBLL.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).Elapsed})
	}
	p.IsLockUser = func(site, user, class legacy.Text) (int64, error) {
		if f.WAPCache == nil {
			return 0, auth.ErrWAPReplyGuardPending
		}
		if err := f.WAPCache.Ensure(); err != nil {
			return 0, err
		}
		// This Add page is the F source: its lock helper always concatenates
		// the SQL. A reference presentation does not select S business rules.
		return auth.IsWAPLockUser(site, user, class, f.WAPCache.ReplyGuardSteps(ctx))
	}
	return p
}
