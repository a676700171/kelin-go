package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Bind the already resolved BasePage field owner. Do not resolve InstanceName
// again during Page_Load or fall back to LegacyFlow.Users.
func adminLayoutTipStorageSteps(ctx context.Context, owner *repository.WAPBLLConnection) auth.AdminLayoutTipSteps {
	return auth.AdminLayoutTipSteps{
		Connection: func() (legacy.Text, error) {
			if owner == nil {
				return nil, auth.ErrAdminLayoutTipPending
			}
			if owner.Identity == nil {
				return nil, nil
			}
			return append(legacy.Text{}, owner.Identity...), nil
		},
		ExecuteDataset: func(source legacy.Text) (*auth.AdminLayoutTipDataset, error) {
			values, err := owner.QueryLayoutTip(ctx, source)
			if err != nil {
				return nil, err
			}
			rows := make([]map[string]*auth.AdminLayoutTipCell, len(values))
			for i, value := range values {
				cell := &auth.AdminLayoutTipCell{DBNull: !value.Valid}
				if value.Valid {
					cell.Text = legacy.TextFromString(value.String)
				}
				rows[i] = map[string]*auth.AdminLayoutTipCell{"topdata": cell}
			}
			return &auth.AdminLayoutTipDataset{Tables: [][]map[string]*auth.AdminLayoutTipCell{rows}}, nil
		},
		ExecuteNonQuery: func(source legacy.Text) (int64, error) {
			return owner.ExecLayoutTip(ctx, source)
		},
	}
}
