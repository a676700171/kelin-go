package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (r *WAPBLLRuntime) BindBookListClass(ctx context.Context, p auth.WAPBookListClassSteps) auth.WAPBookListClassSteps {
	// The owner already retains its constructor's request context and DAL.
	// Never substitute the runtime's latest BLL/provider for the captured one.
	if p.GetTop == nil {
		p.GetTop = func(owner any, where legacy.Text) (*auth.WAPBBSList, error) {
			b, ok := owner.(*WAPBBSListBLL)
			if !ok {
				return nil, bbsListPending("captured forum BLL type")
			}
			rows, err := b.GetListVoTop(where)
			if rows == nil || err != nil {
				return nil, err
			}
			return &auth.WAPBBSList{Rows: rows}, nil
		}
	}
	return p
}
