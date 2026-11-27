package httpapp

import (
	"context"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f LegacyFlow) bindReferenceBookListPage(ctx context.Context, s *auth.WAPBookListState, frame *auth.WAPReferenceBookListPresentation, base auth.WAPHomepageSteps, p auth.WAPBookListPageSteps) (auth.WAPBookListPageSteps, error) {
	if frame == nil || frame.Page != s || s == nil {
		return p, auth.ErrWAPBookListPending
	}
	valid := func(current *auth.WAPBookListState) error {
		if current != s || frame.Page != s {
			return auth.ErrWAPBookListPending
		}
		return nil
	}
	steps := auth.WAPReferenceBookListPresentationSteps{
		SiteText: base.Body.User.UserText,
		SiteDefault: func(v legacy.Text, i int32) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPSiteDefault(v, i), nil
		},
		Numeric: legacy.CLRIsNumericZhCN,
		LoadUsers: func(owner any, where legacy.Text) ([]*auth.WAPUserModel, error) {
			b, ok := owner.(*repository.WAPUserBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPBookListPending
			}
			return b.GetReferenceBookListUsers(ctx, where)
		},
	}
	p.Presentation = &auth.WAPBookListPresentationLifecycle{
		Begin: func(current *auth.WAPBookListState) error {
			if err := valid(current); err != nil {
				return err
			}
			return frame.Begin(steps)
		},
		BeforeAction: func(current *auth.WAPBookListState) error {
			if err := valid(current); err != nil {
				return err
			}
			return frame.PrepareStyle(steps)
		},
		AfterPage: func(current *auth.WAPBookListState) error {
			if err := valid(current); err != nil {
				return err
			}
			if frame.ReplyRanking != nil {
				return frame.PrepareReUsers(steps)
			}
			return frame.PrepareUsers(steps)
		},
	}
	p.New.GetList = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSList, error) {
		b, ok := owner.(*repository.WAPBBSListBLL)
		if !ok || b == nil {
			return nil, auth.ErrWAPBookListPending
		}
		return b.GetReferenceListVo(size, page, where, fields, order, total, direction)
	}
	p.ClassSteps.GetTop = func(owner any, where legacy.Text) (*auth.WAPBBSList, error) {
		b, ok := owner.(*repository.WAPBBSListBLL)
		if !ok || b == nil {
			return nil, auth.ErrWAPBookListPending
		}
		return b.GetReferenceListVoTop(where)
	}
	p.ClassSteps.BBSCache = f.WAPCache.ReferenceBookListCache
	culture := auth.NewWAPCultureSteps(f.Culture)
	p.New = auth.BindWAPReferenceBookListPagination(s, p.New, auth.WAPReferenceBookListPaginationSteps{
		Rewrite: f.referenceBookRewrite,
		PageLink: func(in auth.WAPLayoutPaginationInput) (legacy.Text, error) {
			return auth.RenderWAPLayoutPagination(in, auth.WAPLayoutPaginationSteps{AppString: f.WAPSettings.GetAppString, IndexOf: culture.IndexOf})
		},
	})
	p.Re = func(current *auth.WAPBookListState) error {
		if err := valid(current); err != nil {
			return err
		}
		frame.ReplyRanking = &auth.WAPBookListReState{WAPBookListState: current}
		re := f.WAPBLL.BindBookListRe(ctx, auth.WAPBookListReSteps{Common: p.New})
		re.Rewrite = f.referenceBookRewrite
		re.PageLink = func(in auth.WAPLayoutPaginationInput) (legacy.Text, error) {
			return auth.RenderWAPLayoutPagination(in, auth.WAPLayoutPaginationSteps{AppString: f.WAPSettings.GetAppString, IndexOf: culture.IndexOf})
		}
		return auth.ShowWAPBookListRe(frame.ReplyRanking, re)
	}
	return p, nil
}

func (f LegacyFlow) referenceBookListTitle(ctx context.Context, site, value legacy.Text) (legacy.Text, error) {
	if err := f.WAPCache.Ensure(); err != nil {
		return nil, err
	}
	return auth.RenderWAPLayoutCharReplace(site, value, auth.WAPLayoutCharReplaceSteps{
		GetApplication: func(key legacy.Text) (any, error) {
			value, _, err := f.WAPApplication.Get(key)
			return value, err
		},
		SetApplication: func(key legacy.Text, value []*auth.WAPAdShowModel) error { return f.WAPApplication.Set(key, value) },
		NewAdBLL: func() (auth.WAPLayoutCharReplaceListReader, error) {
			instance, err := f.WAPCache.InstanceName()
			if err != nil {
				return nil, err
			}
			b, err := f.WAPBLL.NewAdShowBLL(ctx, instance)
			if err != nil {
				return nil, err
			}
			return b.GetReferenceBookListTitleRules, nil
		},
	})
}

func (f LegacyFlow) bindReferenceBookListRender(ctx context.Context, s *auth.WAPBookListState, frame *auth.WAPReferenceBookListPresentation, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) (auth.WAPReferenceBookListRenderSteps, error) {
	if s == nil || frame == nil || frame.Page != s || !frame.Begun || !frame.StylePrepared || !frame.UsersPrepared {
		return auth.WAPReferenceBookListRenderSteps{}, auth.ErrWAPBookListPending
	}
	p := auth.WAPReferenceBookListRenderSteps{Common: f.bindBookListRender(ctx, s, h, base, auth.WAPBookListRenderSteps{}), Hots: frame.Hots, TitleColor: frame.TitleColor}
	p.Rewrite = f.referenceBookRewrite
	p.Title = func(site, value legacy.Text) (legacy.Text, error) { return f.referenceBookListTitle(ctx, site, value) }
	p.ShowTime = func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
		if f.Now == nil {
			return nil, auth.ErrWAPBookListPending
		}
		now, err := legacy.CLRBusinessDateTime(f.Now(), 2)
		if err != nil {
			return nil, err
		}
		return auth.RenderWAPLayoutShowTime(value, now)
	}
	p.ArrayPart = func(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
		return auth.BasePageArrayPart(v, delimiter, index), nil
	}
	p.MarkSixWin = func(row *auth.WAPBBSModel) (int64, error) {
		for _, list := range []*auth.WAPBBSList{s.ListTop, s.List} {
			if list == nil {
				continue
			}
			for _, member := range list.Rows {
				if member != row {
					continue
				}
				data, err := auth.ReadWAPReferenceBookListData(list, row)
				if err != nil {
					return 0, err
				}
				return data.MarkSixWin, nil
			}
		}
		return 0, auth.ErrWAPBookListPending
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	p.Nickname = func(id int64, value legacy.Text) (legacy.Text, error) {
		if frame.Page != s || !frame.UsersPrepared {
			return nil, auth.ErrWAPBookListPending
		}
		// Same pure nickname overload as Book_View; only the existing base
		// pointer is shared. No new page load, user lookup or model copy.
		return referenceReplyNickname(&auth.WAPBookViewState{WAPLoadBodyState: s.WAPLoadBodyState}, legacy.TextFromString(strconv.FormatInt(id, 10)), value,
			func() ([]*auth.WAPUserModel, error) { return frame.Users, nil }, auth.WAPLayoutNicknameSteps{
				Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf, GetLang: auth.GetWAPLang,
				Now: func() (legacy.CLRDateTimeValue, error) {
					if f.Now == nil {
						return legacy.CLRDateTimeValue{}, auth.ErrWAPLayoutNicknamePending
					}
					return legacy.CLRBusinessDateTime(f.Now(), 2)
				}, FormatDays: legacy.FormatCLRMembershipDoubleZhCN,
			})
	}
	return p, nil
}
