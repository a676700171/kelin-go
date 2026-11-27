package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type wapReferenceUserInfoMoreHTTPHooks struct {
	Load   func(*auth.WAPReferenceUserInfoMoreState, auth.WAPHomepageSteps, auth.WAPReferenceUserInfoMorePageSteps) error
	Render func(*auth.WAPReferenceUserInfoMoreState, render.WAPReferenceUserInfoMoreRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ReferenceUserInfoMoreEnabled() bool { return f.ReferencePostTemplate }

func (f WAPHomepageRuntime) ServeWAPReferenceUserInfoMore(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPReferenceUserInfoMorePending
	}
	s, err := auth.NewWAPReferenceUserInfoMoreState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.dispatchReferenceLayoutTransfer(h, f.loadReferenceUserInfoMoreHTTP(h, s, nil))
}

func (f LegacyFlow) loadReferenceUserInfoMoreHTTP(h *WAPHomepageHTTP, s *auth.WAPReferenceUserInfoMoreState, hooks *wapReferenceUserInfoMoreHTTPHooks) error {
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
	base = f.bindReferenceUserInfoViewer(r.Context(), &wapReferenceUserInfoFrame{}, base)
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	base, layout := f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	p := f.bindReferenceUserInfoMorePage(r.Context(), s, h, base)
	load := auth.LoadWAPReferenceUserInfoMore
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
	write := render.RenderWAPReferenceUserInfoMore
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindReferenceUserInfoMoreRender(r.Context(), s, h, base, p)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindReferenceUserInfoMorePage(ctx context.Context, s *auth.WAPReferenceUserInfoMoreState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPReferenceUserInfoMorePageSteps {
	collections := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	culture := auth.NewWAPCultureSteps(f.Culture)
	return auth.WAPReferenceUserInfoMorePageSteps{
		WAPReferenceUserInfoPageSteps: auth.WAPReferenceUserInfoPageSteps{
			Query: collections.QueryGet, Form: collections.FormGet, URLDecode: collections.URLDecode, URLtoWAP: collections.URLtoWAP,
			ToHtm: f.privateMessageToHtm(h, s.WAPLoadBodyState), LowerInvariant: legacy.CLRLowerInvariant,
			StartsWith: culture.StartsWith, IndexOf: culture.IndexOf,
			UserText: auth.WAPReferenceUserInfoUserText, UserNumber: auth.WAPReferenceUserInfoUserNumber,
			ShowTip: base.Body.ShowTip,
			GetLang: func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) },
			SiteDefault: func(value legacy.Text, index int32) (legacy.Text, error) {
				if err := f.WAPCache.Ensure(); err != nil {
					return nil, err
				}
				return legacy.WAPSiteDefault(value, index), nil
			},
			IsCheckManager: func(allow, admin legacy.Text) (bool, error) {
				return auth.IsWAPCheckManagerLevel(allow, admin, auth.WAPInputManagerFromState(s.WAPLoadBodyState, auth.WAPInputManagerSteps{IndexOf: culture.IndexOf}))
			},
			NewUser: func(instance legacy.Text) (any, error) { return f.WAPBLL.NewUserBLL(instance) },
			GetUser: func(owner any, user, site legacy.Text) (any, error) {
				b, ok := owner.(*repository.WAPUserBLL)
				if !ok || b == nil {
					return nil, auth.ErrWAPReferenceUserInfoMorePending
				}
				return b.GetReferenceUserInfo(ctx, user, site)
			},
			IDName: func(site, user, manager, lang legacy.Text) (legacy.Text, error) {
				if err := f.WAPCache.Ensure(); err != nil {
					return nil, err
				}
				return auth.GetWAPIDName(site, user, manager, lang, f.personalClassAdmin(ctx))
			},
		},
		Mobile: func(id, lang legacy.Text) (legacy.Text, error) {
			// Preserve WapTool's early numeric return before resolving the query.
			numeric, err := auth.IsWAPReferenceMobileID(id)
			if err != nil || !numeric {
				return legacy.Text{}, err
			}
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return nil, err
			}
			return c.ReferenceUserInfoMobile(ctx, id, lang)
		},
	}
}

func referenceUserInfoMoreBaseModel(model any) any {
	if m, ok := model.(*auth.WAPReferenceUserInfoUser); ok && m != nil {
		return m.WAPUserModel
	}
	return model
}

func (f LegacyFlow) bindReferenceUserInfoMoreRender(ctx context.Context, s *auth.WAPReferenceUserInfoMoreState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPReferenceUserInfoMorePageSteps) render.WAPReferenceUserInfoMoreRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPReferenceUserInfoMoreRenderSteps{
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		UserText:               auth.WAPReferenceUserInfoUserText, UserNumber: auth.WAPReferenceUserInfoUserNumber,
		UserDate: func(model any, property string) (legacy.CLRDateTimeValue, error) {
			return personalModelDate(referenceUserInfoMoreBaseModel(model), property)
		},
		SetUserText: func(model any, property string, value legacy.Text) error {
			return auth.WAPUserModelAccessors().SetText(referenceUserInfoMoreBaseModel(model), property, value)
		},
		DisplayNickname: func() (legacy.Text, error) { return auth.WAPReferenceUserInfoMoreDisplayNickname(s, p) },
		MoneyText:       func() (legacy.Text, error) { return auth.WAPReferenceUserInfoMoreMoneyText(s, p) },
		AgeText:         func() (legacy.Text, error) { return auth.WAPReferenceUserInfoMoreAgeText(s, p) },
		HTMLText:        p.ToHtm,
		QQText:          func(v legacy.Text) (legacy.Text, error) { return auth.WAPReferenceUserInfoMoreQQText(s, v, p) },
		MobileText:      func(v legacy.Text) (legacy.Text, error) { return auth.WAPReferenceUserInfoMoreMobileText(s, v, p) },
		EmailText:       func(v legacy.Text) (legacy.Text, error) { return auth.WAPReferenceUserInfoMoreEmailText(s, v, p) },
		HeadImage: func(start, value legacy.Text) (legacy.Text, error) {
			url, err := auth.RenderWAPReferenceHeadImage(start, value, auth.WAPReferenceHeadImageSteps{IndexOf: culture.IndexOf, StartsWith: culture.StartsWith, OrdinalIgnoreCaseStartsWith: referenceHeadOrdinalPrefix})
			if err != nil {
				return nil, err
			}
			return referenceUserInfoHeadHTML(url), nil
		},
		MyID: func(id, lang legacy.Text) (legacy.Text, error) {
			return auth.GetWAPReferenceUserInfoMoreID(id, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf})
		},
		Medal: func(names, start legacy.Text) (legacy.Text, error) {
			return auth.GetWAPProfileMedal(names, start, auth.WAPProfileMedalSteps{IndexOf: culture.IndexOf})
		},
		SiteMoneyName: auth.WAPSiteMoneyName,
		OLTimePic: func(start, levels legacy.Text, times int64) (legacy.Text, error) {
			return auth.GetWAPProfileOLTimePic(start, levels, times, auth.WAPProfileOnlineSteps{})
		},
		Level: auth.GetWAPProfileLevel, Handle: auth.GetWAPProfileHandle,
		SiteDefault: p.SiteDefault, IsCheckManager: p.IsCheckManager, IndexOf: culture.IndexOf,
		Online: auth.GetWAPProfileOnline, DurationText: auth.WAPReferenceDateSecondsText,
		DateText: legacy.FormatCLRVisitGeneralDateZhCN,
		IDDays: func(site, user int64, end legacy.CLRDateTimeValue) (int64, error) {
			return auth.ShowWAPIDEndTime(site, user, end, f.wapMembershipSteps(base.Body.Clock))
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString(legacy.URLEncode(value)), nil
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
	}
}
