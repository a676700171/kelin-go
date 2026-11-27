package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Retain the original saved advertisement provider and pending classification,
// while selecting the permitted new list DAL only for this explicit profile.
func (r *WAPBLLRuntime) BindBookListRe(ctx context.Context, p auth.WAPBookListReSteps) auth.WAPBookListReSteps {
	p.Common = r.BindBookListNew(ctx, p.Common)
	p.Common.NewBBS = func(instance legacy.Text) (any, error) { return r.NewBBSReBLL(ctx, instance) }
	forum := func(owner any) (*WAPBBSReBLL, error) {
		b, ok := owner.(*WAPBBSReBLL)
		if !ok {
			return nil, bbsListPending("saved reply-list BLL type")
		}
		return b, nil
	}
	p.Common.Count = func(owner any, where legacy.Text) (int32, error) {
		b, err := forum(owner)
		if err != nil {
			return 0, err
		}
		return b.GetListCount(where)
	}
	p.GetList = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPBBSReModel, error) {
		b, err := forum(owner)
		if err != nil {
			return nil, err
		}
		return b.GetListVo(size, page, where, fields, order, total, direction)
	}
	return p
}
