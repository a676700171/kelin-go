package auth

import (
	"context"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPRolePassConnection interface {
	QueryRolePass(context.Context, int32, legacy.Text) (*WAPCountDataset, error)
}

// Resolve the saved _ConnStr only when the original leaf reaches its query.
// RolePass observes the row count, never a cell value or CurrentCulture text.
func (r *WAPCacheRuntime) IsUserRightPASS(ctx context.Context, user, class legacy.Text) (bool, error) {
	data := WAPCountDatasetSteps(nil)
	p := WAPRolePassSteps{
		Tables: data.Tables, Table: data.Table, Rows: data.Rows, Count: data.Count,
		Connection: func() (any, error) {
			if r == nil {
				return nil, fmt.Errorf("%w: saved WapTool connection", ErrWAPRolePassPending)
			}
			return r.ConnectionHandle()
		},
		ExecuteDataset: func(owner any, command int32, source legacy.Text) (any, error) {
			connection, ok := owner.(WAPRolePassConnection)
			if !ok {
				return nil, fmt.Errorf("%w: isUserRightPASS resolved _ConnStr", ErrWAPRolePassPending)
			}
			result, err := connection.QueryRolePass(ctx, command, source)
			if result == nil {
				return nil, err
			}
			return result, err
		},
	}
	return IsWAPUserRightPASS(user, class, p)
}
