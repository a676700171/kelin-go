package repository

import (
	"context"

	"kelin-go/internal/auth"
)

// Reuse only the verified saved BLL leaves; Book_Re retains its independent
// condition, direction, paging, cache and merge state machine.
func (r *WAPBLLRuntime) BindBookReplyShowClass(ctx context.Context, p auth.WAPBookReplyShowClassSteps) auth.WAPBookReplyShowClassSteps {
	leaves := r.BindBookViewReplyList(ctx, auth.WAPBookViewReplyListSteps{NewReply: p.NewReply, GetListVo: p.GetListVo})
	p.NewReply, p.GetListVo = leaves.NewReply, leaves.GetListVo
	return p
}
