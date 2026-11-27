package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (r *WAPBLLRuntime) BindBookViewReplyList(ctx context.Context, p auth.WAPBookViewReplyListSteps) auth.WAPBookViewReplyListSteps {
	if p.NewReply == nil {
		p.NewReply = func(instance legacy.Text) (any, error) { return r.NewBBSReplyBLL(ctx, instance) }
	}
	if p.GetListVo == nil {
		p.GetListVo = func(saved any, size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSReplyList, error) {
			if saved == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := saved.(*WAPBBSReplyBLL)
			if !ok {
				return nil, bbsReplyStoragePending("saved reply BLL type")
			}
			return b.GetListVo(size, index, where, fields, order, total, direction)
		}
	}
	return p
}
