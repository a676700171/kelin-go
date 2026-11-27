package repository

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Binding is lazy. Each original constructor keeps its own DAL/provider;
// forum methods never borrow PageWap's user BLL or the latest static instance.
func (r *WAPBLLRuntime) BindBookListNew(ctx context.Context, p auth.WAPBookListNewSteps) auth.WAPBookListNewSteps {
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPBBSListStoragePending) || errors.Is(err, ErrWAPAdShowStoragePending) ||
			errors.Is(err, auth.ErrWAPCounterMapperPending) || errors.Is(err, auth.ErrWAPAdShowDatasetPending) ||
			errors.Is(err, legacy.ErrCLRMembershipFormatPending) || prior != nil && prior(err)
	}
	p.NewBBS = func(instance legacy.Text) (any, error) { return r.NewBBSListBLL(ctx, instance) }
	forum := func(owner any) (*WAPBBSListBLL, error) {
		b, ok := owner.(*WAPBBSListBLL)
		if !ok {
			return nil, bbsListPending("saved forum BLL type")
		}
		return b, nil
	}
	p.Count = func(owner any, where legacy.Text) (int32, error) {
		b, err := forum(owner)
		if err != nil {
			return 0, err
		}
		return b.GetListCount(where)
	}
	p.GetList = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSList, error) {
		b, err := forum(owner)
		if err != nil {
			return nil, err
		}
		rows, err := b.GetListVo(size, page, where, fields, order, total, direction)
		if rows == nil || err != nil {
			return nil, err
		}
		return &auth.WAPBBSList{Rows: rows}, nil
	}
	p.NewAd = func(instance legacy.Text) (any, error) { return r.NewAdShowBLL(ctx, instance) }
	p.AdModel = func(owner any, where legacy.Text) (*auth.WAPAdShowModel, error) {
		b, ok := owner.(*WAPAdShowBLL)
		if !ok {
			return nil, adShowPending("saved advertisement BLL type")
		}
		return b.GetModelBySQL(where)
	}
	return p
}
