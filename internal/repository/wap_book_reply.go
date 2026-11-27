package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Book_Re uses the same original saved forum BLL/GetModel, without borrowing
// Book_View's click update, content gate, purchase or function check.
func (r *WAPBLLRuntime) BindBookReplyPage(ctx context.Context, p auth.WAPBookReplyPageSteps) auth.WAPBookReplyPageSteps {
	if p.NewBBSBLL == nil {
		p.NewBBSBLL = func(instance legacy.Text) (any, error) { return r.NewBBSListBLL(ctx, instance) }
	}
	if p.GetModel == nil {
		p.GetModel = func(owner any, id int64) (*auth.WAPBBSModel, error) {
			if owner == nil {
				return nil, legacy.ErrCLRNullString
			}
			bll, ok := owner.(*WAPBBSListBLL)
			if !ok {
				return nil, bbsListPending("saved Book_Re forum BLL type")
			}
			return bll.GetModel(id)
		}
	}
	return p
}
