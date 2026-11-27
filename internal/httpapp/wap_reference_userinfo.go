package httpapp

import (
	"context"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type wapReferenceUserInfoFrame struct {
	page   *auth.WAPReferenceUserInfoState
	viewer *auth.WAPReferenceUserInfoUser
}

type wapReferenceUserInfoHTTPHooks struct {
	Load   func(*auth.WAPReferenceUserInfoState, auth.WAPHomepageSteps, auth.WAPReferenceUserInfoPageSteps) error
	Render func(*auth.WAPReferenceUserInfoState, render.WAPReferenceUserInfoRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ReferenceUserInfoEnabled() bool { return f.ReferencePostTemplate }

func (f WAPHomepageRuntime) ServeWAPReferenceUserInfo(c *gin.Context) error {
	s, err := auth.NewWAPReferenceUserInfoState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.dispatchReferenceLayoutTransfer(h, f.loadReferenceUserInfoHTTP(h, s, nil))
}

func referenceUserInfoHTTPPending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPReferenceUserInfoPending, stage)
}

// The viewer's extra fields belong to the very same getUserInfo row snapshot.
// Return its embedded first-package model to retained base helpers instead of
// changing their model contract or querying tasks again after authentication.
func (f LegacyFlow) bindReferenceUserInfoViewer(ctx context.Context, frame *wapReferenceUserInfoFrame, base auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	priorText := base.Body.User.UserText
	base.Body.User.UserText = func(model any, property string) (legacy.Text, error) {
		if user, ok := model.(*auth.WAPUserModel); ok && frame != nil && frame.viewer != nil && frame.viewer.WAPUserModel == user && property == "nickname" {
			return auth.ReadWAPReferenceUserInfoNickname(&frame.viewer.Nickname)
		}
		if priorText == nil {
			return nil, referenceUserInfoHTTPPending("base user accessor")
		}
		return priorText(model, property)
	}
	base.Body.User.LookupUser = func(owner any, user, site legacy.Text) (any, error) {
		b, ok := owner.(*repository.WAPUserBLL)
		if !ok || b == nil || frame == nil {
			return nil, referenceUserInfoHTTPPending("viewer BLL")
		}
		value, err := b.GetReferenceUserInfo(ctx, user, site)
		if err != nil {
			return nil, err
		}
		frame.viewer = value
		if value == nil {
			return nil, nil
		}
		return value.WAPUserModel, nil
	}
	return base
}

func (f LegacyFlow) loadReferenceUserInfoHTTP(h *WAPHomepageHTTP, s *auth.WAPReferenceUserInfoState, hooks *wapReferenceUserInfoHTTPHooks) error {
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
	frame := &wapReferenceUserInfoFrame{page: s}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	base = f.bindReferenceUserInfoViewer(r.Context(), frame, base)
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	base, layout := f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	p := f.bindReferenceUserInfoPage(r.Context(), frame, h, base)
	load := auth.LoadWAPReferenceUserInfo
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
	write := render.RenderWAPReferenceUserInfo
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindReferenceUserInfoRender(r.Context(), s, h, session, base, p)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) referenceUserInfoNow() (time.Time, error) {
	if f.Now == nil {
		return time.Time{}, referenceUserInfoHTTPPending("DateTime.Now")
	}
	return f.Now(), nil
}

func (f LegacyFlow) referenceUserInfoConnection() (*repository.WAPBLLConnection, error) {
	if f.WAPCache == nil || f.WAPBLL == nil || f.WAPBLL.Resolve == nil {
		return nil, referenceUserInfoHTTPPending("WapTool saved connection")
	}
	instance, err := f.WAPCache.InstanceName()
	if err != nil {
		return nil, err
	}
	return f.WAPBLL.Resolve(instance)
}

func (f LegacyFlow) bindReferenceUserInfoPage(ctx context.Context, frame *wapReferenceUserInfoFrame, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPReferenceUserInfoPageSteps {
	s := frame.page
	collections := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	culture := auth.NewWAPCultureSteps(f.Culture)
	p := auth.WAPReferenceUserInfoPageSteps{
		Query: collections.QueryGet, Form: collections.FormGet, URLDecode: collections.URLDecode, URLtoWAP: collections.URLtoWAP,
		ToHtm: f.privateMessageToHtm(h, s.WAPLoadBodyState), LowerInvariant: legacy.CLRLowerInvariant,
		StartsWith: culture.StartsWith, IndexOf: culture.IndexOf,
		UserText: auth.WAPReferenceUserInfoUserText, UserNumber: auth.WAPReferenceUserInfoUserNumber,
		ShowTip: base.Body.ShowTip, Visit: base.Page.Visit,
		GetLang: func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) },
		SiteDefault: func(value legacy.Text, index int32) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPSiteDefault(value, index), nil
		},
		Left: func(value legacy.Text, count int32) (legacy.Text, error) { return referenceBookLeft(value, int(count)) },
		IsCheckManager: func(allow, admin legacy.Text) (bool, error) {
			return auth.IsWAPCheckManagerLevel(allow, admin, auth.WAPInputManagerFromState(s.WAPLoadBodyState, auth.WAPInputManagerSteps{IndexOf: culture.IndexOf}))
		},
		NewUser: func(instance legacy.Text) (any, error) { return f.WAPBLL.NewUserBLL(instance) },
		GetUser: func(owner any, user, site legacy.Text) (any, error) {
			b, ok := owner.(*repository.WAPUserBLL)
			if !ok || b == nil {
				return nil, referenceUserInfoHTTPPending("target BLL")
			}
			return b.GetReferenceUserInfo(ctx, user, site)
		},
		NewFriends: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewReferenceUserInfoBLL("wap_friends", instance)
		},
		GetFriend: func(owner any, site, user int64, kind int32, target int64) (any, error) {
			b, ok := owner.(*repository.WAPReferenceUserInfoBLL)
			if !ok || b == nil {
				return nil, referenceUserInfoHTTPPending("friend BLL")
			}
			return b.Friend(ctx, site, user, kind, target)
		},
		FriendUsername: func(owner any) (legacy.Text, error) {
			v, ok := owner.(*repository.WAPReferenceUserInfoFriend)
			if !ok || v == nil {
				return nil, legacy.ErrCLRNullString
			}
			return v.FriendUsername, nil
		},
		IDName: func(site, user, manager, lang legacy.Text) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.GetWAPIDName(site, user, manager, lang, f.personalClassAdmin(ctx))
		},
		ClassAdmin: func(start, sid, site, user legacy.Text) (legacy.Text, error) {
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return nil, err
			}
			return c.ReferenceUserInfoClassAdmin(ctx, start, sid, site, user)
		},
		FcountFlag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			return f.homepageFcountFlag(ctx, site, user, ip)
		},
	}
	p.LoadSummary = func(current *auth.WAPReferenceUserInfoState, site, target int64) error {
		if current != s {
			return legacy.ErrCLRNullString
		}
		return auth.LoadWAPReferenceUserInfoSummary(s, site, target, auth.WAPReferenceUserInfoSummarySteps{
			CacheGet: func(key legacy.Text) (any, error) {
				now, err := f.referenceUserInfoNow()
				if err != nil {
					return nil, err
				}
				return f.WAPReferenceUserInfo.getPublic(key, now)
			},
			CacheInsert: f.WAPReferenceUserInfo.insertPublic,
			UTCNow:      func() (time.Time, error) { now, err := f.referenceUserInfoNow(); return now.UTC(), err },
			NewBLL: func(kind string, instance legacy.Text) (any, error) {
				return f.WAPBLL.NewReferenceUserInfoBLL(kind, instance)
			},
			Count: func(owner any, where legacy.Text) (int64, error) {
				b, ok := owner.(*repository.WAPReferenceUserInfoBLL)
				if !ok || b == nil {
					return 0, referenceUserInfoHTTPPending("summary BLL")
				}
				return b.Count(ctx, where)
			},
			List: func(owner any, q auth.WAPReferenceUserInfoListQuery) ([]auth.WAPReferenceUserInfoItem, error) {
				b, ok := owner.(*repository.WAPReferenceUserInfoBLL)
				if !ok || b == nil {
					return nil, referenceUserInfoHTTPPending("summary BLL")
				}
				return b.List(ctx, q)
			},
			ClanHTML: func() (legacy.Text, error) {
				c, err := f.referenceUserInfoConnection()
				if err != nil {
					return nil, err
				}
				rows, err := c.ReferenceUserInfoClan(ctx, site, target)
				if err != nil {
					return nil, err
				}
				return referenceUserInfoClanHTML(s, rows, p.ToHtm)
			},
		})
	}
	// Signed writes are bound separately; missing dependencies fail at their
	// actual source call, never as a successful empty callback.
	return f.bindReferenceUserInfoMember(ctx, frame, p)
}

func referenceUserInfoClanHTML(s *auth.WAPReferenceUserInfoState, rows [][2]legacy.Text, html func(legacy.Text) (legacy.Text, error)) (legacy.Text, error) {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return nil, legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	cat := func(parts ...legacy.Text) legacy.Text {
		out := legacy.Text{}
		for _, part := range parts {
			out = append(out, part...)
		}
		return out
	}
	if len(rows) == 0 {
		return cat(t("<a href=\""), s.HTTPStart, t("clan/main.aspx?siteid="), s.SiteID, t("&amp;classid=0\">\u8fd8\u6ca1\u6709(\u53bb\u770b\u770b)</a><br/>")), nil
	}
	out := legacy.Text{}
	for _, row := range rows {
		if html == nil {
			return nil, referenceUserInfoHTTPPending("HtmlText(clan)")
		}
		id, err := html(row[0])
		if err != nil {
			return nil, err
		}
		name, err := html(row[1])
		if err != nil {
			return nil, err
		}
		out = append(out, cat(t("<a href=\""), s.HTTPStart, t("clan/my.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;action=clanInfo&amp;id="), id, t("\">"), name, t("</a><br/>"))...)
	}
	return out, nil
}
