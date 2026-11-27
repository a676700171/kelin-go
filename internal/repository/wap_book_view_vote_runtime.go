package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (r *WAPBLLRuntime) BindBookViewTail(ctx context.Context, p auth.WAPBookViewTailSteps) auth.WAPBookViewTailSteps {
	if p.NewVote == nil {
		p.NewVote = func(instance legacy.Text) (any, error) { return r.NewBBSVoteBLL(ctx, instance) }
	}
	if p.GetVoteListVo == nil {
		p.GetVoteListVo = func(saved any, size, index int32, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSVoteList, error) {
			if saved == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := saved.(*WAPBBSVoteBLL)
			if !ok {
				return nil, bbsVoteStoragePending("saved vote BLL type")
			}
			return b.GetListVo(size, index, where, fields, order, total, direction)
		}
	}
	return p
}
