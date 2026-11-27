package httpapp

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func favoriteDetailBLL(owner any) (*repository.WAPFavoriteDetailBLL, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := owner.(*repository.WAPFavoriteDetailBLL)
	if !ok {
		return nil, repository.ErrWAPFavoritesStoragePending
	}
	return b, nil
}

func favoriteSubjectBLL(owner any) (*repository.WAPFavoriteSubjectBLL, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := owner.(*repository.WAPFavoriteSubjectBLL)
	if !ok {
		return nil, repository.ErrWAPFavoritesStoragePending
	}
	return b, nil
}

func favoritesURLEncode(value legacy.Text) (legacy.Text, error) {
	return legacy.TextFromString(legacy.URLEncode(value)), nil
}

func (f LegacyFlow) bindMyFavoritesPage(ctx context.Context, s *auth.WAPMyFavoritesState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPMyFavoritesPageSteps) auth.WAPMyFavoritesPageSteps {
	collection := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.QueryValue == nil {
		p.QueryValue = collection.QueryGet
	}
	if p.FormValue == nil {
		p.FormValue = collection.FormGet
	}
	if p.URLDecode == nil {
		p.URLDecode = collection.URLDecode
	}
	if p.URLtoWAP == nil {
		p.URLtoWAP = collection.URLtoWAP
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.NewDetails == nil {
		p.NewDetails = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewFavoriteDetailBLL(ctx, instance) }
	}
	if p.NewSubjects == nil {
		p.NewSubjects = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewFavoriteSubjectBLL(ctx, instance) }
	}
	if p.DetailList == nil {
		p.DetailList = func(owner any, query auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteDetail, error) {
			b, err := favoriteDetailBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetListVo(query)
		}
	}
	if p.SubjectList == nil {
		p.SubjectList = func(owner any, query auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteSubject, error) {
			b, err := favoriteSubjectBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetListVo(query)
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured favorites Exception.ToString: %w", auth.ErrWAPFavoritesPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPFavoritesPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPFavoritesPending) || errors.Is(err, repository.ErrWAPFavoritesStoragePending) ||
			errors.Is(err, auth.ErrWAPLoginWapPending) || errors.Is(err, auth.ErrWAPRequestValuePending) ||
			errors.Is(err, repository.ErrWAPUserPersonalWritePending) || errors.Is(err, ErrWAPHomepageResponseEnded) ||
			wapHomepageVisitPending(err) || wapHomepageMessagePending(err) || prior != nil && prior(err)
	}
	return p
}

func favoriteSubjectModel(owner any, id int64) (*auth.WAPFavoriteSubject, error) {
	b, err := favoriteSubjectBLL(owner)
	if err != nil {
		return nil, err
	}
	return b.GetModel(id)
}

func (f LegacyFlow) bindFavoritesListPage(ctx context.Context, s *auth.WAPFavoritesListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPFavoritesListPageSteps) auth.WAPFavoritesListPageSteps {
	if p.ExceptionText == nil {
		p.ExceptionText = auth.WAPFavoritesListExceptionText
	}
	p.WAPMyFavoritesPageSteps = f.bindMyFavoritesPage(ctx, s.WAPMyFavoritesState, h, base, p.WAPMyFavoritesPageSteps)
	if p.SiteNumber == nil {
		p.SiteNumber = base.Body.User.UserNumber
	}
	if p.Count == nil {
		p.Count = func(owner any, where legacy.Text) (int32, error) {
			b, err := favoriteDetailBLL(owner)
			if err != nil {
				return 0, err
			}
			return b.GetListCount(where)
		}
	}
	if p.CheckCurrentPage == nil {
		p.CheckCurrentPage = auth.WAPCheckCurrentPage
	}
	if p.URLEncode == nil {
		p.URLEncode = favoritesURLEncode
	}
	if p.PageLinkTOP == nil {
		p.PageLinkTOP = auth.WAPGetPageLinkShowTOP
	}
	if p.PageLink == nil {
		p.PageLink = auth.WAPGetPageLink
	}
	if p.Subject == nil {
		p.Subject = favoriteSubjectModel
	}
	return p
}

func (f LegacyFlow) bindFavoritesAddPage(ctx context.Context, s *auth.WAPFavoritesAddState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPFavoritesAddPageSteps) auth.WAPFavoritesAddPageSteps {
	p.WAPMyFavoritesPageSteps = f.bindMyFavoritesPage(ctx, s.WAPMyFavoritesState, h, base, p.WAPMyFavoritesPageSteps)
	if p.Now == nil {
		p.Now = func() (legacy.CLRDateTimeValue, error) {
			if base.Body.Clock == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrWAPFavoritesPending
			}
			now, err := base.Body.Clock()
			if err != nil {
				return legacy.CLRDateTimeValue{}, err
			}
			return legacy.CLRBusinessDateTime(now, 0)
		}
	}
	if p.Add == nil {
		p.Add = func(owner any, model *auth.WAPFavoriteDetail) (int32, error) {
			b, err := favoriteDetailBLL(owner)
			if err != nil {
				return 0, err
			}
			return b.Add(model)
		}
	}
	return p
}

func (f LegacyFlow) bindFavoritesChangePage(ctx context.Context, s *auth.WAPFavoritesChangeState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPFavoritesChangePageSteps) auth.WAPFavoritesChangePageSteps {
	// Binding a callback does not invoke it: this original leaf has no IsLogin.
	p.WAPMyFavoritesPageSteps = f.bindMyFavoritesPage(ctx, s.WAPMyFavoritesState, h, base, p.WAPMyFavoritesPageSteps)
	if p.Detail == nil {
		p.Detail = func(owner any, id int64) (*auth.WAPFavoriteDetail, error) {
			b, err := favoriteDetailBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetModel(id)
		}
	}
	if p.Update == nil {
		p.Update = func(owner any, model *auth.WAPFavoriteDetail) error {
			b, err := favoriteDetailBLL(owner)
			if err != nil {
				return err
			}
			return b.Update(model)
		}
	}
	return p
}

func (f LegacyFlow) bindFavoritesDeletePage(ctx context.Context, s *auth.WAPFavoritesDeleteState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPFavoritesDeletePageSteps) auth.WAPFavoritesDeletePageSteps {
	p.WAPMyFavoritesPageSteps = f.bindMyFavoritesPage(ctx, s.WAPMyFavoritesState, h, base, p.WAPMyFavoritesPageSteps)
	if p.IsNumeric == nil {
		p.IsNumeric = legacy.CLRIsNumericZhCN
	}
	if p.MainBLL == nil {
		p.MainBLL = func() (any, error) { return s.BLL, nil }
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			b, err := personalUserBLL(owner)
			if err != nil {
				return err
			}
			return b.UpdateSQLFavorites(ctx, source)
		}
	}
	return p
}

func (f LegacyFlow) bindFavoritesAdminPage(ctx context.Context, s *auth.WAPFavoritesAdminState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPFavoritesAdminPageSteps) auth.WAPFavoritesAdminPageSteps {
	p.WAPMyFavoritesPageSteps = f.bindMyFavoritesPage(ctx, s.WAPMyFavoritesState, h, base, p.WAPMyFavoritesPageSteps)
	if p.IsNumeric == nil {
		p.IsNumeric = legacy.CLRIsNumericZhCN
	}
	if p.Add == nil {
		p.Add = func(owner any, model *auth.WAPFavoriteSubject) (int64, error) {
			b, err := favoriteSubjectBLL(owner)
			if err != nil {
				return 0, err
			}
			return b.Add(model)
		}
	}
	return p
}

func (f LegacyFlow) bindFavoritesAdminModPage(ctx context.Context, s *auth.WAPFavoritesAdminModState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPFavoritesAdminModPageSteps) auth.WAPFavoritesAdminModPageSteps {
	p.WAPMyFavoritesPageSteps = f.bindMyFavoritesPage(ctx, s.WAPMyFavoritesState, h, base, p.WAPMyFavoritesPageSteps)
	if p.IsNumeric == nil {
		p.IsNumeric = legacy.CLRIsNumericZhCN
	}
	if p.Subject == nil {
		p.Subject = favoriteSubjectModel
	}
	if p.Update == nil {
		p.Update = func(owner any, model *auth.WAPFavoriteSubject) error {
			b, err := favoriteSubjectBLL(owner)
			if err != nil {
				return err
			}
			return b.Update(model)
		}
	}
	if p.End == nil {
		p.End = h.End
	}
	return p
}
