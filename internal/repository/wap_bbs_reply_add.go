package repository

import (
	"context"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Only the independently accepted typed no-trigger success domain is enabled;
// data-error identity allocation and unsupported provider domains stay pending.
func (c *WAPBLLConnection) ExecuteWAPBBSReplyAdd(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
	return executeWAPBBSReplyAddTyped(ctx, c, command, source, parameters)
}

func (b *WAPBBSReplyBLL) AddControlled(model *auth.WAPBBSReplyModel, p auth.WAPBBSReplyAddSteps) (int64, error) {
	if b == nil || b.dal == nil {
		return 0, legacy.ErrCLRNullString
	}
	p.Connection = func() (any, error) { return b.dal.connection, nil }
	if p.ExecuteScalar == nil {
		p.ExecuteScalar = func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, fmt.Errorf("%w: saved reply command provider", auth.ErrWAPBBSReplyAddPending)
			}
			return connection.ExecuteWAPBBSReplyAdd(b.ctx, command, source, parameters)
		}
	}
	return auth.WAPBBSReplyAdd(model, p)
}
