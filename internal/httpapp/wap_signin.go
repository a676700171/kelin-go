package httpapp

import (
	"context"
	"errors"
	"slices"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type wapSigninRandom struct{ random *legacy.FrameworkRandom }

func (r *wapSigninRandom) Next(min, max int32) (int32, error) {
	value, err := r.random.NextRange(int(min), int(max))
	return int32(value), err
}

func (f WAPHomepageRuntime) ServeWAPSignin(c *gin.Context) error {
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	if f.WAPSettings == nil || f.Now == nil {
		return auth.ErrWAPSigninPrefixPending
	}
	now := func() (legacy.CLRDateTimeValue, error) {
		return legacy.CLRBusinessDateTime(f.Now().In(legacy.Shanghai()), 2)
	}
	s, err := auth.NewWAPSigninRequestState(f.WAPSettings.GetAppString, now)
	if err != nil {
		return err
	}
	return f.dispatchReferenceLayoutTransfer(h, f.loadSigninHTTP(h, s, now))
}

func (f LegacyFlow) loadSigninHTTP(h *WAPHomepageHTTP, s *auth.WAPSigninRequestState, now func() (legacy.CLRDateTimeValue, error)) error {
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
			return auth.ErrWAPSigninPrefixPending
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
	continued, err := auth.LoadWAPSigninLifecycle(s.WAPLoadBodyState, base)
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	if !continued || h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	err = f.loadSigninPageHTTP(r.Context(), h, s, base, now)
	// Response.Write is buffered by the shared System.Web transport. Finish
	// reached fragments even on a later page failure; do not replace the head
	// with the Router's generic unavailable page or suppress the actual error.
	if err != nil && !h.ended && len(h.buffer) > 0 {
		err = errors.Join(err, h.Complete())
	}
	return err
}

func signinStringConcat(parts []legacy.Text) (legacy.Text, error) {
	out := legacy.Text{}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out, nil
}

func (f LegacyFlow) loadSigninPageHTTP(ctx context.Context, h *WAPHomepageHTTP, s *auth.WAPSigninRequestState, base auth.WAPHomepageSteps, now func() (legacy.CLRDateTimeValue, error)) error {
	if f.WAPBLL == nil {
		return auth.ErrWAPSigninPrefixPending
	}
	request := func(name string) (legacy.Text, error) { return h.RequestValue(legacy.TextFromString(name)) }
	server := func(name string) (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString(name)) }
	write := func(ctx context.Context, owner any, source legacy.Text) (int64, error) {
		b, ok := owner.(*repository.WAPUserBLL)
		if !ok || b == nil {
			return 0, legacy.ErrCLRNullString
		}
		return b.UpdateWAPSigninSQL(ctx, source)
	}
	read := auth.WAPSigninPrefixQueryOptions{
		Read:          auth.WAPSigninReadQueryOptions{Dataset: auth.WAPSigninSparseDatasetOptions{Formatting: auth.WAPBBSListFormattingZhCN()}},
		ConfigDataset: auth.WAPSigninConfigDatasetOptions{Formatting: auth.WAPCounterFormattingZhCN()},
		Now:           now, DatePart: auth.WAPSigninDatePart, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
	}
	list := auth.WAPSigninListOptionsZhCN()
	list.Dataset.Formatting = auth.WAPBBSListFormattingZhCN()
	var saved *repository.WAPSigninBLL
	prefix, err := auth.LoadWAPSigninPrefix(ctx, auth.WAPSigninPrefixSteps{
		SiteID: func() legacy.Text { return s.SiteID }, SID: func() legacy.Text { return s.SID },
		UserID: func() legacy.Text { return s.UserID }, Instance: func() legacy.Text { return s.Instance },
		GetRequestValue: request, ParseInt64: legacy.ParseCLRInt64ZhCN, ServerVariable: server,
		Now: now, DatePart: auth.WAPSigninDatePart, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
		DateText: legacy.FormatCLRVisitGeneralDateZhCN,
		NewRandom: func() (auth.WAPSigninPrefixRandom, error) {
			r, err := f.newDefaultRandom()
			if err != nil {
				return nil, err
			}
			return &wapSigninRandom{random: r}, nil
		},
		NewBLL: func(instance legacy.Text) (*auth.WAPSigninPrefixBLL, error) {
			var err error
			saved, err = f.WAPBLL.NewSigninBLL(instance)
			if err != nil {
				return nil, err
			}
			return saved.PrefixCalls(read, list), nil
		},
		UpdateSQL: func(ctx context.Context, source legacy.Text) (int64, error) { return write(ctx, s.BLL, source) },
	})
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	isHome := slices.Equal(prefix.Action, legacy.TextFromString("index"))
	isPage := slices.Equal(prefix.Action, legacy.TextFromString("Page"))
	isRules := slices.Equal(prefix.Action, legacy.TextFromString("Rules"))
	isAdmin := slices.Equal(prefix.Action, legacy.TextFromString("Admin"))
	if !isHome && !isPage && !isRules && !isAdmin {
		return auth.ErrWAPSigninPagePending
	}
	var home *auth.WAPSigninHomeState
	if isHome {
		submit, err := auth.LoadWAPSigninSubmit(ctx, prefix, auth.WAPSigninSubmitSteps{
			UserID: func() legacy.Text { return s.UserID }, ClassID: func() legacy.Text { return s.ClassID },
			MainOwner: func() any { return s.BLL }, Response: h.Response,
			FormGet: func(name string) (legacy.Text, error) {
				values, err := h.Values()
				if err != nil {
					return nil, err
				}
				return values.Form.Get(name), nil
			}, ToHtm: f.privateMessageToHtm(h, s.WAPLoadBodyState), ParseInt64: legacy.ParseCLRInt64ZhCN,
			Now: now, DateText: legacy.FormatCLRVisitGeneralDateZhCN, DatePart: auth.WAPSigninDatePart,
			StringConcat: signinStringConcat, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
			DoTodaySign: func(ctx context.Context, id int64) (*auth.WAPSigninModel, error) {
				return saved.DoTodaySign(ctx, id, read)
			},
			Duser: func(ctx context.Context, id int64) (*auth.WAPSigninUserModel, error) {
				return saved.Duser(ctx, id, read.Read)
			},
			UpdateSQL: func(ctx context.Context, owner any, source legacy.Text) (int64, error) {
				b, ok := owner.(*repository.WAPUserBLL)
				if !ok || b == nil {
					return 0, legacy.ErrCLRNullString
				}
				return b.UpdateWAPSigninSubmitSQL(ctx, source)
			},
			ToDoubleText: auth.WAPSigninRatioDoubleCLR2ZhCN, ToDoubleInt64: auth.WAPSigninLongDoubleCLR2X64,
			DoubleMultiply: auth.WAPSigninDoubleMultiplyCLR2X64, DoubleToInt64: auth.WAPSigninDoubleToLongCLR2X64,
		})
		if err != nil {
			return bookViewHTTPError(h, err)
		}
		if !submit.Continued || h.ended {
			return nil
		}
		homeSteps := saved.BindRender(auth.WAPSigninRenderSteps{
			StringConcat: signinStringConcat, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN, ImgUBB: auth.WAPSigninImgUBB,
			ListCount: func(v []*auth.WAPSigninModel) (int32, error) { return int32(len(v)), nil },
			ListItem: func(v []*auth.WAPSigninModel, i int32) (*auth.WAPSigninModel, error) {
				if i < 0 || int64(i) >= int64(len(v)) {
					return nil, auth.ErrWAPSigninRenderPending
				}
				return v[i], nil
			},
		}, read.Read)
		home, err = auth.LoadWAPSigninHome(ctx, prefix, homeSteps)
		if err != nil {
			return bookViewHTTPError(h, err)
		}
		home.ErrorText = submit.ErrorText
	}
	_, err = auth.LoadWAPSigninNewDispatch(ctx, prefix, auth.WAPSigninNewDispatchSteps{
		GetRequestValue: request, MainBLL: func() any { return s.BLL }, ParseInt64: legacy.ParseCLRInt64ZhCN,
		ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN, UpdateSQL: write,
	})
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	rows := &auth.WAPSigninRenderState{Rows: legacy.Text{}, Pager: legacy.Text{}}
	newPage := isPage && slices.Equal(prefix.Mod, legacy.TextFromString("New"))
	fengPage := isPage && slices.Equal(prefix.Mod, legacy.TextFromString("FengYun"))
	if newPage || fengPage {
		if base.Body.User.UserNumber == nil {
			return auth.ErrWAPSigninPagePending
		}
		size, err := base.Body.User.UserNumber(s.Site, "MaxPerPage_Default")
		if err != nil {
			return bookViewHTTPError(h, err)
		}
		p := saved.BindPage(auth.WAPSigninPageSteps{GetRequestValue: request, ParseInt64: legacy.ParseCLRInt64ZhCN,
			FormGet: func(name string) (legacy.Text, error) {
				values, err := h.Values()
				if err != nil {
					return nil, err
				}
				return values.Form.Get(name), nil
			}, ToHtm: f.privateMessageToHtm(h, s.WAPLoadBodyState), CheckCurrpage: auth.WAPCheckCurrentPage,
		}, list)
		load, renderPage := auth.LoadWAPSigninNewPage, auth.RenderWAPSigninNewPage
		if fengPage {
			load, renderPage = auth.LoadWAPSigninFengYunPage, auth.RenderWAPSigninFengYunPage
		}
		page, err := load(ctx, auth.WAPSigninPageInput{SiteID: prefix.SiteID, Size: size}, p)
		if err != nil {
			return bookViewHTTPError(h, err)
		}
		renderSteps := saved.BindRender(auth.WAPSigninRenderSteps{
			ManagerLevel: func() (legacy.Text, error) { return base.Body.User.UserText(s.User, "managerlvl") },
			Version:      func() (legacy.Text, error) { return s.Ver, nil }, ImgUBB: auth.WAPSigninImgUBB,
			Int64Text: legacy.FormatCLRMembershipInt64ZhCN, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
			StringConcat: signinStringConcat, PageCount: auth.WAPSigninPageCountCLR2X64,
			ListCount: func(v []*auth.WAPSigninModel) (int32, error) { return int32(len(v)), nil },
			ListItem: func(v []*auth.WAPSigninModel, i int32) (*auth.WAPSigninModel, error) {
				if i < 0 || int64(i) >= int64(len(v)) {
					return nil, auth.ErrWAPSigninRenderPending
				}
				return v[i], nil
			},
		}, read.Read)
		rows, err = renderPage(ctx, auth.WAPSigninRenderInput{SiteID: prefix.SiteID, SID: prefix.SID,
			Action: prefix.Action, Mod: prefix.Mod, Page: page.Page, Total: page.Total, Size: page.Size,
			Models: page.Models, Rows: rows.Rows, Pager: rows.Pager}, renderSteps)
		if err != nil {
			return bookViewHTTPError(h, err)
		}
	}
	chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
	response := func() (func(legacy.Text) error, error) {
		r, err := h.Response()
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, nil
		}
		return r.Write, nil
	}
	wml := func() (*auth.WAPWMLContext, error) { return s.WML, nil }
	common, err := auth.LoadWAPSigninCommonPage(ctx, prefix, auth.WAPSigninCommonPageSteps{
		Now: now, ServerVariable: server, Response: response, WML: wml, Top: chrome.Top,
		DayStar: func() *auth.WAPSigninModel { return prefix.TheDayStar },
		Duser: func(ctx context.Context, id int64) (*auth.WAPSigninUserModel, error) {
			return saved.Duser(ctx, id, read.Read)
		},
		StringConcat: signinStringConcat, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
	})
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	var admin *auth.WAPSigninAdminState
	if isAdmin {
		// F's common countdown/header/DayStar Duser precede Admin's saves.
		admin, err = auth.LoadWAPSigninAdmin(ctx, prefix, auth.WAPSigninAdminSteps{
			ManagerLevel: func() (legacy.Text, error) { return base.Body.User.UserText(s.User, "managerlvl") },
			FormGet: func(name string) (legacy.Text, error) {
				values, err := h.Values()
				if err != nil {
					return nil, err
				}
				return values.Form.Get(name), nil
			},
			UserID: func() legacy.Text { return s.UserID }, MainOwner: func() any { return s.BLL },
			ParseInt64: legacy.ParseCLRInt64ZhCN, MD5: legacy.MD5Text, Lower: legacy.CLRLowerZhCN,
			ToHtm: f.privateMessageToHtm(h, s.WAPLoadBodyState), StringConcat: signinStringConcat,
			Duser: func(ctx context.Context, id int64) (*auth.WAPSigninUserModel, error) {
				return saved.Duser(ctx, id, read.Read)
			},
			UpdateSQL: func(ctx context.Context, owner any, source legacy.Text) (int64, error) {
				b, ok := owner.(*repository.WAPUserBLL)
				if !ok || b == nil {
					return 0, legacy.ErrCLRNullString
				}
				return b.UpdateWAPSigninAdminSQL(ctx, source)
			},
		})
		if err != nil {
			return bookViewHTTPError(h, err)
		}
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	shellSteps := render.WAPSigninPageShellSteps{
		Response: response, Version: func() (legacy.Text, error) { return s.Ver, nil },
		ManagerLevel: func() (legacy.Text, error) { return base.Body.User.UserText(s.User, "managerlvl") },
		WML:          wml, StringConcat: signinStringConcat, Down: chrome.Down,
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
	}
	if isHome {
		err = render.RenderWAPSigninHomeShell(prefix, home, common, render.WAPSigninHomeShellSteps{WAPSigninPageShellSteps: shellSteps, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN})
	} else if isRules {
		err = render.RenderWAPSigninRulesShell(prefix, render.WAPSigninRulesShellSteps{WAPSigninPageShellSteps: shellSteps, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN})
	} else if isAdmin {
		err = render.RenderWAPSigninAdminShell(prefix, admin, render.WAPSigninAdminShellSteps{WAPSigninPageShellSteps: shellSteps, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN})
	} else {
		err = render.RenderWAPSigninPageShell(prefix, rows, shellSteps)
	}
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	return h.Complete()
}
