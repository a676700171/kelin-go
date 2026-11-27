package repository

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Install the opt-in queries before the retained binder fills its defaults.
// Constructors and every later call still use the same saved DAL receiver.
func (r *WAPBLLRuntime) BindReferenceBookViewBody(ctx context.Context, p auth.WAPBookViewBodySteps, store func(*auth.WAPReferenceBookModel) error) auth.WAPBookViewBodySteps {
	if p.GetModel == nil {
		p.GetModel = func(saved any, id int64) (*auth.WAPBBSModel, error) {
			if saved == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := saved.(*WAPBBSListBLL)
			if !ok {
				return nil, bbsListPending("saved reference book BLL type")
			}
			if store == nil {
				return nil, auth.ErrWAPBookViewPending
			}
			model, err := b.GetReferenceModel(id)
			if err != nil {
				return nil, err
			}
			if err := store(model); err != nil {
				return nil, err
			}
			if model == nil {
				return nil, nil
			}
			return model.Model, nil
		}
	}
	if p.Navigation.ReplyList.GetListVo == nil {
		p.Navigation.ReplyList.GetListVo = func(saved any, size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSReplyList, error) {
			if saved == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := saved.(*WAPBBSReplyBLL)
			if !ok {
				return nil, bbsReplyStoragePending("saved reference reply BLL type")
			}
			return b.GetReferenceListVo(size, index, where, fields, order, total, direction)
		}
	}
	p = r.BindBookViewBody(ctx, p)
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPBookViewPending) || prior != nil && prior(err)
	}
	return p
}
