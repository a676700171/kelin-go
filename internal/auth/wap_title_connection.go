package auth

import (
	"context"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPTitleConnection interface {
	QueryTitle(context.Context, legacy.Text) (*WAPTitleDataset, error)
}

// GetTitle reads the shared _ConnStr at its ExecuteDataset boundary, not the
// mutable InstanceName and not a separate per-request/default Users database.
func (r *WAPCacheRuntime) QueryTitle(ctx context.Context, source legacy.Text) (*WAPTitleDataset, error) {
	connection, err := r.ConnectionHandle()
	if err != nil {
		return nil, err
	}
	title, ok := connection.(WAPTitleConnection)
	if !ok {
		return nil, fmt.Errorf("%w: GetTitle resolved _ConnStr", ErrWAPTitlePending)
	}
	return title.QueryTitle(ctx, source)
}
