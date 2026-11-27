package repository

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Bind without constructing a BLL or opening a connection. Every operation
// uses the original constructor's saved owner, never the runtime's latest one.
func (r *WAPBLLRuntime) BindBookViewBody(ctx context.Context, p auth.WAPBookViewBodySteps) auth.WAPBookViewBodySteps {
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPBBSListStoragePending) || errors.Is(err, ErrWAPAdShowStoragePending) ||
			errors.Is(err, ErrWAPBBSReplyStoragePending) || errors.Is(err, auth.ErrWAPBBSReplyListPending) ||
			errors.Is(err, ErrWAPBBSVoteStoragePending) || errors.Is(err, auth.ErrWAPBBSVoteListPending) ||
			errors.Is(err, ErrWAPAttachmentStoragePending) || errors.Is(err, auth.ErrWAPAttachmentListPending) ||
			errors.Is(err, auth.ErrWAPBootstrapPending) || errors.Is(err, auth.ErrWAPAdShowDatasetPending) || errors.Is(err, auth.ErrWAPCounterMapperPending) ||
			errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, legacy.ErrCLRMembershipFormatPending) ||
			errors.Is(err, auth.ErrWAPBBSPreNextPending) ||
			prior != nil && prior(err)
	}
	if p.NewBBS == nil {
		p.NewBBS = func(instance legacy.Text) (any, error) { return r.NewBBSListBLL(ctx, instance) }
	}
	forum := func(owner any) (*WAPBBSListBLL, error) {
		if owner == nil {
			return nil, legacy.ErrCLRNullString
		}
		b, ok := owner.(*WAPBBSListBLL)
		if !ok {
			return nil, bbsListPending("saved detail forum BLL type")
		}
		return b, nil
	}
	if p.GetModel == nil {
		p.GetModel = func(owner any, id int64) (*auth.WAPBBSModel, error) {
			b, err := forum(owner)
			if err != nil {
				return nil, err
			}
			return b.GetModel(id)
		}
	}
	if p.UpdateXiNuHan == nil {
		p.UpdateXiNuHan = func(owner any, site, id, typ legacy.Text) error {
			b, err := forum(owner)
			if err != nil {
				return err
			}
			return b.UpdateXiNuHan(site, id, typ)
		}
	}
	if p.UpdateSQL == nil {
		update := r.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).UpdateSQL
		p.UpdateSQL = func(owner any, sql legacy.Text) error {
			_, err := update(owner, sql)
			return err
		}
	}
	p.TitleAuthor = r.BindBookViewTitleAuthor(ctx, p.TitleAuthor)
	if p.Navigation.GetPreNextTitle == nil {
		p.Navigation.GetPreNextTitle = r.bookViewPreNext
	}
	p.Navigation.ReplyList = r.BindBookViewReplyList(ctx, p.Navigation.ReplyList)
	p.Navigation.Tail = r.BindBookViewTail(ctx, p.Navigation.Tail)
	return p
}

func (r *WAPBLLRuntime) BindBookViewTitleAuthor(ctx context.Context, p auth.WAPBookViewTitleAuthorSteps) auth.WAPBookViewTitleAuthorSteps {
	if p.NewUser == nil {
		p.NewUser = func(instance legacy.Text) (any, error) { return r.NewUserBLL(instance) }
	}
	if p.UserInfo == nil {
		p.UserInfo = func(owner any, user, site legacy.Text) (any, error) {
			if owner == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := owner.(*WAPUserBLL)
			if !ok {
				return nil, bllPending("saved detail author BLL type")
			}
			model, err := b.GetUserInfo(ctx, user, site)
			if model == nil {
				return nil, err
			}
			return model, err
		}
	}
	if p.NewAd == nil {
		p.NewAd = func(instance legacy.Text) (any, error) { return r.NewAdShowBLL(ctx, instance) }
	}
	if p.AdModel == nil {
		p.AdModel = func(owner any, where legacy.Text) (*auth.WAPAdShowModel, error) {
			if owner == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := owner.(*WAPAdShowBLL)
			if !ok {
				return nil, adShowPending("saved detail advertisement BLL type")
			}
			return b.GetModelBySQL(where)
		}
	}
	return p
}
