package auth

import (
	"context"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPBBSReplyConnection interface {
	QueryWAPBBSHasReply(context.Context, int32, legacy.Text) (*WAPBBSReplyDataset, error)
}

// The leaf reads _ConnStr before parsing its numeric arguments. Preserve that
// saved owner through ExecuteDataset rather than resolving the cache again.
func (r *WAPCacheRuntime) BBSAccessSteps(ctx context.Context) WAPBBSAccessSteps {
	return WAPBBSAccessSteps{
		Connection: func() (any, error) {
			if r == nil {
				return nil, fmt.Errorf("%w: saved WapTool connection", ErrWAPBBSAccessPending)
			}
			return r.ConnectionHandle()
		},
		ExecuteDataset: func(owner any, command int32, sql legacy.Text) (*WAPBBSReplyDataset, error) {
			connection, ok := owner.(WAPBBSReplyConnection)
			if !ok {
				return nil, fmt.Errorf("%w: isHasReply resolved _ConnStr", ErrWAPBBSAccessPending)
			}
			return connection.QueryWAPBBSHasReply(ctx, command, sql)
		},
	}
}
